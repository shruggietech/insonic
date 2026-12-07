// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/shruggietech/insonic/internal/answers"
	"github.com/shruggietech/insonic/internal/assistance"
	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/biography/context"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	sd "github.com/shruggietech/insonic/internal/speakerdiscovery"
	"github.com/shruggietech/insonic/schemas"
)

func contextFixtureSpeaker(t *testing.T, a *App, name string) string {
	t.Helper()
	id := contracts.ID()
	if _, err := a.Catalog.PutSpeaker(a.ctx, contracts.ID(), 0, catalog.SpeakerIdentity{Speaker: catalog.Speaker{ID: id, Name: name, State: "active"}}); err != nil {
		t.Fatal(err)
	}
	return id
}

func contextFixtureBiography(t *testing.T, a *App, id, name, text string, expected int64) catalog.SpeakerBiography {
	t.Helper()
	var input biographyImportInput
	var doc biography.Document
	fixture, _ := schemas.InputHelp("speakers.biography-import")
	if json.Unmarshal(fixture, &input) != nil || json.Unmarshal(input.Biography, &doc) != nil || len(doc.Facts) != 1 || len(doc.Sources) != 1 {
		t.Fatal("invalid built-in biography fixture")
	}
	doc.CanonicalName = name
	doc.Facts[0].Text = text
	doc.Facts[0].Dates = &biography.DateRange{Earliest: "1961-01-01", Latest: "1961-12-31", Precision: "year"}
	doc.Sources[0].URL = "https://example.invalid/never-forward-this-location"
	inactive := doc.Facts[0]
	inactive.ID = "inactive-claim"
	inactive.Active = false
	inactive.Text = "Never forward inactive wording."
	doc.Facts = append(doc.Facts, inactive)
	row, err := a.Catalog.PutSpeakerBiography(a.ctx, contracts.ID(), expected, catalog.SpeakerBiography{ID: id, SourceNamespace: "reuse-fixture", SourceID: id, Biography: searchFixtureJSON(t, doc)})
	if err != nil {
		t.Fatal(err)
	}
	return row
}

func contextFixtureWAV(firstSample uint16) []byte {
	const pcmBytes = 64000 // 2 seconds of mono 16-bit PCM at 16 kHz.
	raw := make([]byte, 44+pcmBytes)
	copy(raw, "RIFF")
	binary.LittleEndian.PutUint32(raw[4:], uint32(len(raw)-8))
	copy(raw[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(raw[16:], 16)
	binary.LittleEndian.PutUint16(raw[20:], 1)
	binary.LittleEndian.PutUint16(raw[22:], 1)
	binary.LittleEndian.PutUint32(raw[24:], 16000)
	binary.LittleEndian.PutUint32(raw[28:], 32000)
	binary.LittleEndian.PutUint16(raw[32:], 2)
	binary.LittleEndian.PutUint16(raw[34:], 16)
	copy(raw[36:], "data")
	binary.LittleEndian.PutUint32(raw[40:], pcmBytes)
	binary.LittleEndian.PutUint16(raw[44:], firstSample)
	return raw
}

func TestSavedBiographyDiscoveryScopeAndRetry(t *testing.T) {
	a, recording, cfg := discoveryApp(t)
	person := contextFixtureSpeaker(t, a, "Alex")
	other := contextFixtureSpeaker(t, a, "Unrelated operator")
	first := contextFixtureBiography(t, a, person, "Biography-only nickname", "Original background.", 0)
	contextFixtureBiography(t, a, other, "Unrelated biography", "Never share unrelated background.", 0)
	if _, err := a.Catalog.MutateRoster(a.ctx, contracts.ID(), recording.ID, 0, "replace", []string{person}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int64
	a.DiscoveryFixture = func(ctx context.Context, request assistance.Request, _ assistance.Config) (assistance.Generated, error) {
		var input sd.Context
		if err := json.Unmarshal(request.Context, &input); err != nil {
			return assistance.Generated{}, err
		}
		if calls.Add(1) == 1 {
			if input.SavedBiography != nil {
				t.Error("default discovery read saved biographies")
			}
			return discoveryResponse(request)
		}
		if saved := input.SavedBiography; saved == nil || len(saved.Entries) != 1 || saved.Entries[0].CanonicalName != "Biography-only nickname" || saved.Entries[0].SpeakerID != person {
			t.Error("discovery passed unrelated or refreshed context", saved)
		}
		if calls.Load() == 2 {
			raw := fmt.Sprintf(`{"version":1,"observations":[{"class":"self-identification","name":"Biography-only nickname","voice_id":%q,"references":[{"cue_id":%q,"quote":%q}],"uncertain":false}]}`, input.Cues[0].Voices[0], input.Cues[0].ID, input.Cues[0].Text)
			return assistance.Generated{Raw: []byte(raw), ObservedRoute: "local"}, nil
		}
		return discoveryResponse(request)
	}
	request := contracts.Request{RequestID: contracts.ID(), ItemID: recording.ID, Data: searchFixtureJSON(t, DiscoveryInput{Configuration: &cfg})}
	work, err := a.requestSpeakerDiscovery(a.ctx, request)
	if err != nil || awaitWork(t, a, work.ID).State != "succeeded" {
		t.Fatal(work, err)
	}
	request.RequestID = contracts.ID()
	request.Data = searchFixtureJSON(t, DiscoveryInput{Configuration: &cfg, UseSavedBiography: true})
	work, err = a.requestSpeakerDiscovery(a.ctx, request)
	if err != nil || awaitWork(t, a, work.ID).State != "failed" {
		t.Fatal("biography-only introduction was accepted", work, err)
	}
	contextFixtureBiography(t, a, person, "Changed saved nickname", "Changed background.", first.Revision)
	if response := realRequest(a, "work.retry", work.ID, nil); response.Error != nil {
		t.Fatal(response.Error)
	}
	if done := awaitWork(t, a, work.ID); done.State != "succeeded" || calls.Load() != 3 {
		t.Fatal(done, calls.Load())
	}
	accepted, err := a.Catalog.SpeakerDiscovery(a.ctx, recording.ID)
	var aggregate sd.Aggregate
	if err != nil || json.Unmarshal(accepted.Aggregate, &aggregate) != nil || len(aggregate.Hypotheses) != 1 || aggregate.Hypotheses[0].Name != "Alex" || len(aggregate.Hypotheses[0].Roots) != 1 || aggregate.Provenance.SavedBiography == nil || aggregate.Provenance.SavedBiography.Entries[0].Revision != first.Revision {
		t.Fatal("context changed recording identity, roots or provenance", aggregate, err)
	}
	wire := searchFixtureJSON(t, map[string]any{"schema_version": contracts.Version, "kind": "speaker-discovery", "workspace_id": a.Workspace.Config.WorkspaceID, "discovery": accepted})
	if err = schemas.ValidateSpeakerDiscovery(wire); err != nil {
		t.Fatal("discovery provenance did not match its published shape", err)
	}
}

func TestSavedBiographyAnswerKeepsCitationsAndFrozenContext(t *testing.T) {
	a := configuredApp(t)
	a.Workspace.Config.Profiles.Graph.Adapter = "unavailable"
	person := contextFixtureSpeaker(t, a, "Alex")
	other := contextFixtureSpeaker(t, a, "Unrelated operator")
	first := contextFixtureBiography(t, a, person, "Saved name", "First accepted background fact.", 0)
	contextFixtureBiography(t, a, other, "Unrelated biography", "Never share unrelated background.", 0)
	var biographyDocument biography.Document
	if json.Unmarshal(first.Biography, &biographyDocument) != nil {
		t.Fatal("fixture lost accepted biography provenance")
	}
	biographyCitation := biographyDocument.Sources[0].ID
	for i, firstSample := range []uint16{1000, 2000, 1000} {
		source := filepath.Join(t.TempDir(), fmt.Sprintf("recording-%d.wav", i))
		if err := os.WriteFile(source, contextFixtureWAV(firstSample), 0600); err != nil {
			t.Fatal(err)
		}
		entry := desktopMediaFrom(t, a, false, source)
		phrase := "Alex checked the reading room."
		if i == 1 {
			phrase = "Alex reported that the reading room is open."
		}
		recording := desktopRecording(t, a, entry, 0, searchFixtureDocument(t, 1, phrase))
		if _, err := a.Catalog.SetSpeakerMapping(a.ctx, contracts.ID(), recording.Revision, catalog.SpeakerMapping{RecordingID: recording.ID, LocalSpeakerID: searchFixtureVoice, SpeakerID: person, DocumentDigest: recording.DocumentDigest}); err != nil {
			t.Fatal(err)
		}
	}
	cfg := assistance.DefaultConfig()
	cfg.Enabled, cfg.Endpoint, cfg.Model = true, "http://127.0.0.1:1", "fixture"
	config := assistance.SynthesisConfig{Provider: cfg}
	var calls atomic.Int64
	var baseline []answers.ProviderEvidence
	a.AnswerFixture = func(ctx context.Context, request assistance.Request, _ assistance.Config) (assistance.Generated, error) {
		var input answers.SynthesisRequest
		if err := json.Unmarshal(request.Context, &input); err != nil {
			return assistance.Generated{}, err
		}
		call := calls.Add(1)
		if call == 1 {
			if input.SavedBiography != nil {
				t.Error("default answer received biography context")
			}
			baseline = input.Evidence
		} else {
			var selected []answers.ProviderEvidence
			for _, evidence := range input.Evidence {
				if !reflect.DeepEqual(evidence.SpeakerIDs, []string{person}) {
					t.Error("visible cue lacked its selected speaker", evidence)
				}
				evidence.SpeakerIDs = nil
				selected = append(selected, evidence)
			}
			if !reflect.DeepEqual(selected, baseline) {
				t.Error("biography replaced recording evidence, family or timestamp", selected, baseline)
			}
			if saved := input.SavedBiography; saved == nil || len(saved.Entries) != 1 || saved.Entries[0].SpeakerID != person || len(saved.Entries[0].Facts) != 1 || saved.Entries[0].Facts[0].Text != "First accepted background fact." || saved.Entries[0].Facts[0].Dates == nil || saved.Entries[0].Facts[0].Dates.Precision != "year" {
				t.Error("missing or out-of-scope saved provenance", saved)
			}
			for _, forbidden := range []string{"never-forward-this-location", "inactive wording", "unrelated background", "Changed background", `"source_ids"`, `"source_namespace"`} {
				if strings.Contains(string(request.Context), forbidden) {
					t.Errorf("unexpected biography text %q", forbidden)
				}
			}
		}
		if call == 2 {
			return assistance.Generated{}, contracts.Condition("unavailable", "provider_busy")
		}
		envelope := answers.Envelope{Version: contracts.Version, PackageID: input.PackageID, State: "partial", Claims: []answers.Claim{}, Limitations: []string{}}
		seen := map[string]bool{}
		for _, item := range input.Evidence {
			if seen[item.Family] {
				continue
			}
			seen[item.Family] = true
			citation := answers.Citation{EvidenceID: item.ID, Reference: item.Reference, Quote: item.Text}
			if call == 3 {
				citation.EvidenceID = biographyCitation
			}
			envelope.Claims = append(envelope.Claims, answers.Claim{ID: fmt.Sprint(len(seen)), Kind: "quote", Text: item.Text, Support: "supported", Citations: []answers.Citation{citation}})
		}
		return assistance.Generated{Raw: searchFixtureJSON(t, envelope), ObservedRoute: "local"}, nil
	}
	election := AnswerWorkflowRequest{Request: answers.Request{Version: contracts.Version, Question: "What did Alex report about the reading room?"}, Configuration: &config}
	request := contracts.Request{RequestID: contracts.ID(), Data: searchFixtureJSON(t, election)}
	work, err := a.requestAnswer(a.ctx, request)
	if err != nil || awaitWork(t, a, work.ID).State != "succeeded" {
		t.Fatal(work, err)
	}
	election.UseSavedBiography = true
	request.RequestID, request.Data = contracts.ID(), searchFixtureJSON(t, election)
	work, err = a.requestAnswer(a.ctx, request)
	if err != nil || awaitWork(t, a, work.ID).State != "failed" {
		t.Fatal(work, err)
	}
	contextFixtureBiography(t, a, person, "Changed name", "Changed background.", first.Revision)
	work, err = a.retryAnswer(a.ctx, contracts.ID(), work.ID)
	if err != nil {
		t.Fatal(err)
	}
	terminal := awaitWork(t, a, work.ID)
	var progress answerProgress
	if terminal.State != "succeeded" || json.Unmarshal(terminal.Result, &progress) != nil || len(progress.BiographyCheckpoint) != 0 || calls.Load() != 4 {
		t.Fatal("retry, repair or accepted checkpoint failed", terminal, calls.Load())
	}
	view, err := a.inspectGroundedAnswer(a.ctx, progress.AnswerID)
	saved := view.Answer.SavedBiography
	if err != nil || !view.Accepted || view.Freshness != "current" || view.Answer.IndependentFamilies != 2 || len(view.Answer.Answer.Claims) != 2 || len(view.Answer.Attempts) != 2 || view.Answer.Attempts[0].Outcome != "rejected" || saved == nil || len(saved.Entries) != 1 || len(saved.Entries[0].Facts) != 1 || len(saved.Entries[0].Sources) != 1 || saved.Entries[0].Facts[0].Text != "First accepted background fact." {
		t.Fatal("retained answer changed cue authority or lost biography provenance", view, err)
	}
	for _, claim := range view.Answer.Answer.Claims {
		reference := claim.Citations[0].Reference
		if reference.Source == nil || reference.Source.StartUS != "0" || reference.Source.EndUS != "1400000" {
			t.Fatal("citation lost playback span", reference)
		}
		entry, err := a.Catalog.Library(a.ctx, reference.RecordingID)
		if err != nil {
			t.Fatal(err)
		}
		recordingRevision, ok := answers.Decimal(reference.RecordingRevision, 1)
		if !ok {
			t.Fatal("citation lost recording revision", reference)
		}
		playback := realRequest(a, "media.playback", reference.RecordingID, map[string]any{"revision": entry.Revision, "recording_revision": recordingRevision, "document_digest": reference.DocumentDigest})
		if playback.Error != nil {
			t.Fatal(playback.Error)
		}
		descriptor := playback.Result.(PlaybackDescriptor)
		raw, err := os.ReadFile(descriptor.Path)
		if err != nil || descriptor.MIME != "audio/wav" || documentHash(raw) != reference.SourceDigest {
			t.Fatal("citation did not open its WAV source", descriptor, err)
		}
		if closed := realRequest(a, "media.playback-close", reference.RecordingID, map[string]any{"playback_id": descriptor.PlaybackID}); closed.Error != nil {
			t.Fatal(closed.Error)
		}
	}
	var frozen biographycontext.Saved
	if json.Unmarshal(searchFixtureJSON(t, saved), &frozen) != nil || !frozen.Valid() {
		t.Fatal("persisted frozen context is not reusable as display data")
	}
	election.Request.Filters.Text = "no current recording contains this phrase"
	request.RequestID, request.Data = contracts.ID(), searchFixtureJSON(t, election)
	work, err = a.requestAnswer(a.ctx, request)
	if err != nil {
		t.Fatal(err)
	}
	terminal = awaitWork(t, a, work.ID)
	progress = answerProgress{}
	if terminal.State != "succeeded" || json.Unmarshal(terminal.Result, &progress) != nil || calls.Load() != 4 {
		t.Fatal("background without matching recording evidence triggered inference", terminal, calls.Load())
	}
	view, err = a.inspectGroundedAnswer(a.ctx, progress.AnswerID)
	if err != nil || view.Answer.Answer.State != "insufficient" || view.Answer.SavedBiography == nil || len(view.Answer.SavedBiography.Entries) != 0 {
		t.Fatal("background without matching recording evidence produced an answer", view, err)
	}
}
