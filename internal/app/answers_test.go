// SPDX-License-Identifier: Apache-2.0
package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/shruggietech/insonic/internal/answers"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

// Preparing an answer must never regress to the existing whole-library query
// hydration path. Other catalog methods remain the real backend implementation.
type answerNoExport struct{ catalog.Catalog }

func (answerNoExport) Export(context.Context) (catalog.Snapshot, error) {
	panic("unbounded answer catalog export")
}

func TestReadRetainedV170AnswerWithCurrentCueAuthority(t *testing.T) {
	const previous = "1.7.0"
	a, p, _ := answerSynthesisApp(t)
	ctx := context.Background()
	p.ID, p.Version, p.Request.Version = contracts.ID(), previous, previous
	store, err := a.artifactServiceContext(ctx)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "retained-context.json")
	if err := os.WriteFile(file, encoded, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.PublishVerified(ctx, p.ID, file, answerArtifactKind, documentHash(encoded), int64(len(encoded))); err != nil {
		t.Fatal(err)
	}
	item := p.Items[0]
	answer := answers.Grounded{
		Kind: answers.GroundedKind, Version: previous, ID: contracts.ID(), WorkID: contracts.ID(),
		WorkspaceID: p.WorkspaceID, PackageID: p.ID, SourceEpoch: p.Observation.SourceEpoch,
		Provider: p.Request.Provider, Route: "local", IndependentFamilies: p.IndependentFamilies,
		EvidenceCount: len(p.Items), Attempts: []answers.Attempt{}, Diagnostics: []string{},
		Validation: "current-source-citation-authority;semantic-entailment-not-evaluated",
		Answer: answers.Envelope{Version: previous, PackageID: p.ID, State: "partial", Claims: []answers.Claim{{
			ID: "claim", Kind: "quote", Text: item.Text, Support: "supported",
			Citations: []answers.Citation{{EvidenceID: item.ID, Reference: item.Reference, Quote: item.Text}},
		}}},
	}
	decode := func(value answers.Grounded) (answers.Grounded, error) {
		t.Helper()
		raw, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		return a.decodeGroundedAnswer(ctx, value.ID, documentHash(raw), int64(len(raw)), raw)
	}
	retained, err := decode(answer)
	if err != nil || retained.Version != previous || len(retained.Answer.Claims) != 1 ||
		len(retained.Answer.Claims[0].Citations) != 1 || !reflect.DeepEqual(retained.Answer.Claims[0].Citations[0].Reference, item.Reference) {
		t.Fatalf("retained answer did not preserve its source: %v", err)
	}
	if _, err := answers.Normalize(p.Request); err == nil {
		t.Fatal("retained version was accepted as a new request")
	}
	answer.Version, answer.Answer.Version = contracts.Version, contracts.Version
	if _, err := decode(answer); err == nil {
		t.Fatal("accepted a current answer containing a previous-version package")
	}
	answer.Version, answer.Answer.Version = previous, previous
	answer.Answer.Claims[0].Citations[0].Quote = "fabricated source text"
	if _, err := decode(answer); err == nil {
		t.Fatal("accepted an altered historical quote")
	}
}

func TestAnswerPreparationCacheAndCurrentAuthority(t *testing.T) {
	a := configuredApp(t)
	doc, err := os.ReadFile("../subtitles/testdata/source.cueson.json")
	if err != nil {
		t.Fatal(err)
	}
	entry := desktopMedia(t, a, false)
	recording := desktopRecording(t, a, entry, 0, doc)
	second := desktopMedia(t, a, false)
	desktopRecording(t, a, second, 0, doc)
	a.Workspace.Config.Profiles.Graph.Adapter = "unavailable"
	a.Catalog = answerNoExport{a.Catalog}
	r := answers.Request{Version: contracts.Version, Question: "What did the recordings say?"}
	first, err := a.prepareAnswer(context.Background(), r)
	if err != nil || first.Package.ID == "" || len(first.Package.Items) < 2 || first.CacheHit || first.Freshness != "current" {
		t.Fatal(first, err)
	}
	next, err := a.prepareAnswer(context.Background(), r)
	if err != nil || !next.CacheHit || next.Package.ID != first.Package.ID {
		t.Fatal("compatible cache miss", next, err)
	}
	if first.Package.Observation.GraphState != "unavailable" || first.Package.State != "partial" {
		t.Fatal("graph absence hidden", first.Package)
	}
	shown, err := a.inspectAnswer(context.Background(), first.Package.ID)
	if err != nil || shown.Freshness != "current" {
		t.Fatal(shown, err)
	}
	if shown.Usage.SourceBytes == 0 || shown.Usage.Rows == 0 || shown.Usage.Rounds < 2 {
		t.Fatal("inspection omitted actual work", shown.Usage)
	}
	item := first.Package.Items[0]
	e := answers.Envelope{Version: contracts.Version, PackageID: first.Package.ID, State: "partial", Claims: []answers.Claim{{ID: "claim", Text: item.Text, Support: "supported", Citations: []answers.Citation{{EvidenceID: item.ID, Reference: item.Reference, Quote: item.Text}}}}}
	if err = a.validateAnswer(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	before, err := a.Catalog.Recording(context.Background(), entry.ID)
	if err != nil || before.Revision != recording.Revision || before.DocumentDigest != recording.DocumentDigest {
		t.Fatal("preparation mutated source", err)
	}
	desktopRecording(t, a, entry, recording.Revision, doc)
	stale, err := a.inspectAnswer(context.Background(), first.Package.ID)
	if err != nil || stale.Freshness != "stale" || stale.Package.ID != first.Package.ID {
		t.Fatal("historical package lost", stale, err)
	}
	if err = a.validateAnswer(context.Background(), e); err == nil {
		t.Fatal("stale answer citations accepted")
	}
	changed, err := a.prepareAnswer(context.Background(), r)
	if err != nil || changed.CacheHit || changed.Package.ID == first.Package.ID {
		t.Fatal("source replacement reused cache", changed, err)
	}
	r.Provider.Model = "other-model"
	model, err := a.prepareAnswer(context.Background(), r)
	if err != nil || model.CacheHit || model.Package.Key == changed.Package.Key {
		t.Fatal("model identity reused cache", model, err)
	}
	// A malformed pointer is a diagnosed miss, not a successful package read.
	name := "answer-context:" + model.Package.Key
	_, revision, err := a.Catalog.NamedSetting(context.Background(), name)
	if err != nil {
		t.Fatal(err)
	}
	_, err = a.Catalog.PutNamedSetting(context.Background(), contracts.ID(), name, revision, json.RawMessage(`{"invalid":true}`))
	if err != nil {
		t.Fatal(err)
	}
	repaired, err := a.prepareAnswer(context.Background(), r)
	if err != nil || repaired.CacheHit || repaired.Package.ID == model.Package.ID {
		t.Fatal("corrupt index reused", repaired, err)
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	stopped, err := a.prepareAnswer(cancelled, r)
	if err == nil || contracts.SafeError(err).Code != "cancelled" || stopped.Package.State != "cancelled" || stopped.Package.ID != "" {
		t.Fatal("cancelled preparation represented as complete", stopped, err)
	}
}

type cancelAnswerEpoch struct {
	catalog.Catalog
	calls  int
	cancel context.CancelFunc
}

func (s *cancelAnswerEpoch) AnswerEpoch(ctx context.Context, ids []string, rows, bytes int) (catalog.AnswerEpoch, error) {
	s.calls++
	if s.calls == 3 {
		s.cancel()
	}
	return s.Catalog.AnswerEpoch(ctx, ids, rows, bytes)
}
func TestAnswerCancellationAfterPublicationReturnsFailureAndHistoricalPackage(t *testing.T) {
	a := configuredApp(t)
	a.Workspace.Config.Profiles.Graph.Adapter = "unavailable"
	doc, _ := os.ReadFile("../subtitles/testdata/source.cueson.json")
	desktopRecording(t, a, desktopMedia(t, a, false), 0, doc)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a.Catalog = &cancelAnswerEpoch{Catalog: a.Catalog, cancel: cancel}
	out, err := a.prepareAnswer(ctx, answers.Request{Version: contracts.Version, Question: "What was said?"})
	if err == nil || contracts.SafeError(err).Code != "cancelled" || out.Package.ID == "" || out.Freshness != "unknown" || !slices.Contains(out.Diagnostics, "cancelled") {
		t.Fatal(out, err)
	}
	if _, err := a.inspectAnswer(context.Background(), out.Package.ID); err != nil {
		t.Fatal("retained package lost after cancellation", err)
	}
}

func TestAnswerAggregateBudgetAndUnmatchedContinuation(t *testing.T) {
	a := configuredApp(t)
	a.Workspace.Config.Profiles.Graph.Adapter = "unavailable"
	doc, _ := os.ReadFile("../subtitles/testdata/source.cueson.json")
	for range 3 {
		entry := desktopMedia(t, a, false)
		desktopRecording(t, a, entry, 0, doc)
	}
	r := answers.Request{Version: contracts.Version, Question: "missing", Filters: answers.Filters{Text: "no-cue-contains-this"}, Budget: answers.Budget{Rows: 32, Rounds: 12}}
	out, err := a.prepareAnswer(context.Background(), r)
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Package.Items) != 0 || out.Package.Usage.Rows > 32 || out.Package.Usage.Rounds > 12 || out.Package.State == "complete" {
		t.Fatal("budget/empty state", out)
	}
	r.Budget.Rows = 1
	out, err = a.prepareAnswer(context.Background(), r)
	if err != nil || out.Package.State != "partial" || out.Package.Usage.Rows > 1 {
		t.Fatal("thin identity scan escaped budget", out, err)
	}
}

func TestAnswerResolvesSelectedCueBeyondCatalogScanPrefix(t *testing.T) {
	a := configuredApp(t)
	a.Workspace.Config.Profiles.Graph.Adapter = "unavailable"
	fixture, err := os.ReadFile("../subtitles/testdata/source.cueson.json")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	decoder := json.NewDecoder(bytes.NewReader(fixture))
	decoder.UseNumber()
	if err := decoder.Decode(&document); err != nil {
		t.Fatal(err)
	}
	const count = 1200
	prototype := document["cues"].([]any)[0].(map[string]any)
	cues := make([]map[string]any, count)
	for i := range cues {
		cue := maps.Clone(prototype)
		cue["id"] = fmt.Sprintf("cue-%06d", i)
		cue["ordinal"], cue["source_order"] = i, i
		cues[i] = cue
	}
	document["cues"] = cues
	document["document"].(map[string]any)["cue_count"] = count
	document["stats"].(map[string]any)["cue_count"] = count
	doc, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	entry := desktopMedia(t, a, false)
	recording := desktopRecording(t, a, entry, 0, doc)
	late := fmt.Sprintf("cue-%06d", count-1)
	exact := "cue:" + entry.ID + ":" + recording.DocumentDigest + ":" + late
	stale := "cue:" + entry.ID + ":" + strings.Repeat("0", 64) + ":" + late
	neighbor := 0
	result, err := a.prepareAnswer(context.Background(), answers.Request{
		Version: contracts.Version, Question: "What does the selected passage say?",
		Filters:   answers.Filters{MediaIDs: []string{entry.ID}, EntityIDs: []string{exact, stale}},
		Budget:    answers.Budget{NeighborCues: &neighbor},
		Traversal: &contracts.QueryTraversal{Direction: "both", MaxDepth: 1, RelationshipTypes: []string{"contains-cue"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	pack := result.Package
	if len(pack.Items) != 1 || pack.Items[0].ID != exact || pack.Items[0].Reference.CueID != late {
		t.Fatalf("exact late cue was not retained: items=%d diagnostics=%v", len(pack.Items), pack.Diagnostics)
	}
	if pack.Next != "" || slices.Contains(pack.Diagnostics, "catalog_scan_incomplete") {
		t.Fatalf("exact cue selection required broad continuation: %v", pack.Diagnostics)
	}
	if !slices.ContainsFunc(pack.Exclusions, func(exclusion answers.Exclusion) bool {
		return exclusion.EvidenceID == stale && exclusion.Reason == "stale-or-missing-catalog-cue"
	}) {
		t.Fatal("stale document selection was not diagnosed")
	}
}

func TestAnswerImportedPackageCannotAuthorizeInventedQuote(t *testing.T) {
	a := configuredApp(t)
	a.Workspace.Config.Profiles.Graph.Adapter = "unavailable"
	doc, _ := os.ReadFile("../subtitles/testdata/source.cueson.json")
	entry := desktopMedia(t, a, false)
	desktopRecording(t, a, entry, 0, doc)
	r := answers.Request{Version: contracts.Version, Question: "What was said?"}
	view, err := a.prepareAnswer(context.Background(), r)
	if err != nil || len(view.Package.Items) == 0 {
		t.Fatal(view, err)
	}
	fake := view.Package
	fake.ID = contracts.ID()
	original := fake.Items[0].Text
	fake.Items[0].Text = original + " invented sentence"
	fake.Context, err = answers.BuildContext(fake.Request, fake.Items)
	if err != nil {
		t.Fatal(err)
	}
	if err = a.saveAnswerPackage(context.Background(), fake, 0); err != nil {
		t.Fatal(err)
	}
	item := fake.Items[0]
	e := answers.Envelope{Version: contracts.Version, PackageID: fake.ID, State: "partial", Claims: []answers.Claim{{ID: "first", Text: original, Support: "supported", Citations: []answers.Citation{{EvidenceID: item.ID, Reference: item.Reference, Quote: original}}}, {ID: "second", Text: "invented sentence", Support: "supported", Citations: []answers.Citation{{EvidenceID: item.ID, Reference: item.Reference, Quote: "invented sentence"}}}}}
	if err = a.validateAnswer(context.Background(), e); err == nil {
		t.Fatal("second quote bypassed current-source validation")
	}
}

func TestAnswerContinuationVisitsEveryRecordingWithoutDuplicateEvidence(t *testing.T) {
	a := configuredApp(t)
	a.Workspace.Config.Profiles.Graph.Adapter = "unavailable"
	doc, _ := os.ReadFile("../subtitles/testdata/source.cueson.json")
	for range 4 {
		entry := desktopMedia(t, a, false)
		desktopRecording(t, a, entry, 0, doc)
	}
	r := answers.Request{Version: contracts.Version, Question: "Research", Budget: answers.Budget{Items: 1}}
	seen := map[string]bool{}
	for page := 0; page < 10; page++ {
		out, err := a.prepareAnswer(context.Background(), r)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range out.Package.Items {
			if seen[item.ID] {
				t.Fatal("duplicate continuation", item.ID)
			}
			seen[item.ID] = true
		}
		if out.Usage.Rows > out.Package.Request.Budget.Rows || out.Usage.SourceBytes > out.Package.Request.Budget.SourceBytes || out.Usage.Rounds > out.Package.Request.Budget.Rounds {
			t.Fatal("continuation budget", out.Usage)
		}
		if out.Package.Next == "" {
			break
		}
		r.Cursor = out.Package.Next
	}
	if len(seen) != 4 {
		t.Fatal("continuation lost recordings", len(seen))
	}
	r.Question = "changed scope"
	if _, err := a.prepareAnswer(context.Background(), r); err == nil {
		t.Fatal("cursor reused across changed request")
	}
}
