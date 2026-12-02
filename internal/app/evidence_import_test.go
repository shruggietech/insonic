// SPDX-License-Identifier: Apache-2.0
package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
	"github.com/shruggietech/insonic/schemas"
)

func TestEvidenceImportResultsPageExactSourceIDs(t *testing.T) {
	a := configuredApp(t)
	entry := desktopMedia(t, a, false)
	doc, err := os.ReadFile("../subtitles/testdata/source.cueson.json")
	if err != nil {
		t.Fatal(err)
	}
	rec := desktopRecording(t, a, entry, 0, doc)
	cues, err := evidence.ParseCues(rec.Document)
	if err != nil || len(cues) == 0 {
		t.Fatal("missing fixture cue", err)
	}
	input := evidenceImportInput{ExpectedRevision: rec.Revision, DocumentDigest: rec.DocumentDigest}
	for ordinal := range 200 {
		input.Assertions = append(input.Assertions, evidence.Assertion{
			Subject: "speaker", Relation: "stated", Object: "candidate color", Polarity: "positive",
			Modality: "asserted", Conditions: []string{}, CueIDs: []string{cues[0].ID},
			SourceID: fmt.Sprintf("portable-source-statement-%03d", ordinal), SourceText: "Exact source wording.",
		})
	}
	response := realRequest(a, "evidence.import", entry.ID, input)
	if response.Error != nil {
		t.Fatal(response.Error)
	}
	id := response.Result.(map[string]any)["work_id"].(string)
	if done := awaitWork(t, a, id); done.State != "succeeded" || len(done.Result) <= 16<<10 {
		t.Fatal("expected a completed import with a paged result", done.State, done.Error, len(done.Result))
	}
	want := evidence.Deduplicate(input.Assertions)
	after := 0
	for {
		response = realRequest(a, "work.results", id, map[string]int{"after_ordinal": after, "limit": 73})
		if response.Error != nil {
			t.Fatal(response.Error)
		}
		raw, _ := json.Marshal(response.Result)
		var page struct {
			Result evidenceImportResult `json:"result"`
			Next   *int                 `json:"next_ordinal"`
		}
		if json.Unmarshal(raw, &page) != nil || page.Result.AssertionCount != len(want) ||
			page.Result.MediaID != entry.ID || len(page.Result.AssertionIDs) != min(73, len(want)-after) {
			t.Fatal("wrong bounded import page", after)
		}
		for i, ref := range page.Result.AssertionIDs {
			if ref.SourceID != want[after+i].SourceID || ref.AssertionID != want[after+i].ID {
				t.Fatal("import result lost or reordered an exact source mapping", after+i)
			}
		}
		after += len(page.Result.AssertionIDs)
		if page.Next == nil {
			break
		}
		if *page.Next != after {
			t.Fatal("wrong continuation offset", *page.Next, after)
		}
	}
	if after != len(want) {
		t.Fatal("import result omitted source mappings", after)
	}
}

func TestEvidenceImportPreservesAcceptedStatementAndCue(t *testing.T) {
	a := configuredApp(t)
	entry := desktopMedia(t, a, false)
	doc, err := os.ReadFile("../subtitles/testdata/source.cueson.json")
	if err != nil {
		t.Fatal(err)
	}
	rec := desktopRecording(t, a, entry, 0, doc)
	cues, err := evidence.ParseCues(rec.Document)
	if err != nil || len(cues) == 0 {
		t.Fatal("missing fixture cue", err)
	}
	statement := evidence.Assertion{
		Subject: "Speaker", Relation: "recommended", Object: "candidate colors", Polarity: "positive",
		Modality: "asserted", Conditions: []string{}, CueIDs: []string{cues[0].ID},
		SourceID: "legacy-assertion-1", SourceText: "Keep the exact original wording.",
		SourceModality: "advice", QuotedAttribution: "a reported source",
	}
	input := evidenceImportInput{ExpectedRevision: rec.Revision, DocumentDigest: rec.DocumentDigest, Assertions: []evidence.Assertion{statement}}
	requestID := contracts.ID()
	raw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	req := contracts.Request{Kind: "runtime-request", Version: contracts.Version, WorkspaceID: a.Workspace.Config.WorkspaceID,
		RequestID: requestID, Operation: "evidence.import", ItemID: entry.ID, Data: raw}
	encoded, _ := json.Marshal(req)
	if err := schemas.ValidateRequest(encoded); err != nil {
		t.Fatal(err)
	}
	if response := a.Dispatch(req); response.Error != nil {
		t.Fatal(response.Error)
	}
	done := awaitWork(t, a, requestID)
	if done.State != "succeeded" || !strings.Contains(string(done.Result), statement.SourceID) {
		t.Fatal(done)
	}
	if response := a.Dispatch(req); response.Error != nil {
		t.Fatal("replay failed", response.Error)
	}
	retained, err := a.Catalog.Extraction(a.ctx, entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	var assertions []evidence.Assertion
	if err := json.Unmarshal(retained.Assertions, &assertions); err != nil || len(assertions) != 1 {
		t.Fatal("unexpected accepted statements", err)
	}
	if assertions[0].ID == "" || assertions[0].Label() != statement.SourceText ||
		assertions[0].SourceID != statement.SourceID || assertions[0].SourceModality != statement.SourceModality ||
		assertions[0].QuotedAttribution != statement.QuotedAttribution || assertions[0].CueIDs[0] != cues[0].ID {
		t.Fatal("import changed accepted source identity, wording, or evidence", assertions)
	}

	conflict := realRequest(a, "evidence.import", entry.ID, input)
	if conflict.Error != nil {
		t.Fatal(conflict.Error)
	}
	conflictWork := awaitWork(t, a, conflict.Result.(map[string]any)["work_id"].(string))
	if conflictWork.State != "failed" || conflictWork.Error != "conflict" {
		t.Fatal("unexpected replacement without accepted extraction revision", conflictWork)
	}
	stillCurrent, err := a.Catalog.Extraction(a.ctx, entry.ID)
	if err != nil || stillCurrent.Revision != retained.Revision {
		t.Fatal("conflicting request changed accepted evidence", err)
	}

	input.ExpectedExtractionRevision = retained.Revision
	input.Assertions[0].CueIDs = []string{"absent-in-current-source"}
	unsupported := realRequest(a, "evidence.import", entry.ID, input)
	if unsupported.Error != nil {
		t.Fatal(unsupported.Error)
	}
	unsupportedWork := awaitWork(t, a, unsupported.Result.(map[string]any)["work_id"].(string))
	if unsupportedWork.State != "failed" || unsupportedWork.Error != "invalid_request" {
		t.Fatal("unexpected acceptance of missing cue", unsupportedWork)
	}
}
