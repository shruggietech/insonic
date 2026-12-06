// SPDX-License-Identifier: Apache-2.0
package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
	"github.com/shruggietech/insonic/internal/qualificationtiming"
	"github.com/shruggietech/insonic/schemas"
)

func hostedFixtureDocument(t *testing.T) json.RawMessage {
	t.Helper()
	fixture, err := os.ReadFile("../subtitles/testdata/source.cueson.json")
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	decoder := json.NewDecoder(bytes.NewReader(fixture))
	decoder.UseNumber()
	if err = decoder.Decode(&document); err != nil {
		t.Fatal(err)
	}
	metadata := document["document"].(map[string]any)
	metadata["cue_count"], metadata["media_end_milliseconds"], metadata["media_span_milliseconds"] = 3, 3000, 3000
	stats := document["stats"].(map[string]any)
	stats["cue_count"], stats["media_span_milliseconds"] = 3, 3000
	cues := make([]map[string]any, 0, 3)
	for i, text := range []string{"The courier left a copper key.", "The key went into locker five.", "Inspection finished at noon."} {
		timing := map[string]int{"start_milliseconds": i * 1000, "end_milliseconds": (i + 1) * 1000, "duration_milliseconds": 1000}
		sequence := fmt.Sprint(i + 1)
		cues = append(cues, map[string]any{"id": fmt.Sprintf("cue-%06d", i), "ordinal": i, "source_order": i,
			"source_identifier": sequence, "timing": timing, "payload": map[string]any{"raw_text": text, "plain_text": text, "lines": []string{text}},
			"speakers": []any{}, "tokens": []any{}, "ocr_observations": []any{}, "placement": nil,
			"format_data": map[string]any{"subrip": map[string]string{"sequence_line_raw": sequence,
				"timing_line_raw": fmt.Sprintf("00:00:%02d,000 --> 00:00:%02d,000", i, i+1)}}})
	}
	document["cues"] = cues
	encoded, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func waitHostedWork(t *testing.T, a *App, id, expected string) catalog.Work {
	t.Helper()
	deadline := time.Now().Add(qualificationtiming.Duration("durable_work_seconds"))
	for time.Now().Before(deadline) {
		work, err := a.Catalog.Work(a.ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if work.State == expected {
			return work
		}
		if work.State == "succeeded" || work.State == "failed" || work.State == "cancelled" || work.State == "interrupted" {
			t.Fatalf("work ended as %s (%s), expected %s: %s", work.State, work.Error, expected, work.Result)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("hosted fixture did not reach", expected)
	return catalog.Work{}
}

func TestHostedExtractionResumesAcceptedChunksAndPreservesOwnerEvidence(t *testing.T) {
	a := configuredApp(t)
	entry := desktopMedia(t, a, false)
	rec := desktopRecording(t, a, entry, 0, hostedFixtureDocument(t))
	owner := evidence.Assertion{Subject: "operator", Relation: "confirmed", Object: "locker inventory",
		Polarity: "positive", Modality: "asserted", Conditions: []string{}, CueIDs: []string{"cue-000001"},
		SourceID: "fixture-owner-assertion", SourceText: "Owner confirmed locker inventory."}
	started := realRequest(a, "evidence.import", entry.ID, evidenceImportInput{
		ExpectedRevision: rec.Revision, DocumentDigest: rec.DocumentDigest, Assertions: []evidence.Assertion{owner},
	})
	if started.Error != nil {
		t.Fatal(started.Error)
	}
	waitHostedWork(t, a, started.Result.(map[string]any)["work_id"].(string), "succeeded")
	prior, err := a.Catalog.Extraction(a.ctx, entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	secretID := contracts.ID()
	a.secrets = discoverySecrets{ID: secretID}
	var mu sync.Mutex
	var calls []string
	secondStarted := make(chan struct{})
	stopFixture := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Input string `json:"input"`
		}
		var input struct {
			Targets []struct{ ID string } `json:"target_cues"`
			Context []struct{ ID string } `json:"context_cues"`
		}
		if r.Method != http.MethodPost || json.NewDecoder(r.Body).Decode(&request) != nil ||
			json.Unmarshal([]byte(request.Input), &input) != nil || len(input.Targets) != 1 {
			t.Error("provider did not receive a single whole target cue")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		id := input.Targets[0].ID
		mu.Lock()
		calls = append(calls, id)
		attempt := 0
		for _, observed := range calls {
			if observed == id {
				attempt++
			}
		}
		mu.Unlock()
		if id == "cue-000001" && attempt == 1 {
			close(secondStarted)
			select {
			case <-r.Context().Done():
			case <-stopFixture:
			}
			return
		}
		citation := id
		if id == "cue-000001" && attempt == 2 {
			if len(input.Context) == 0 {
				t.Error("fixture did not receive separately marked context")
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			citation = input.Context[0].ID
		}
		assertions := []evidence.Assertion{}
		if id != "cue-000002" {
			assertions = append(assertions, evidence.Assertion{Subject: "courier", Relation: "reports", Object: "fixture finding",
				CueIDs: []string{citation}, Polarity: "positive", Modality: "asserted", Conditions: []string{}})
		}
		raw, _ := json.Marshal(map[string]any{"assertions": assertions})
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "completed", "usage": map[string]int{"input_tokens": 50, "output_tokens": 12},
			"output": []any{map[string]any{"type": "message", "role": "assistant", "status": "completed",
				"content": []any{map[string]any{"type": "output_text", "text": string(raw)}}}},
		})
	}))
	defer server.Close()
	defer close(stopFixture)
	cfg := evidence.Config{Adapter: evidence.OpenAIResponses, ContractVersion: "1", Model: "fixture-gpt",
		Endpoint: server.URL, CredentialID: secretID, WindowCues: 1, OverlapCues: 1, MaxCalls: 5}
	data, _ := json.Marshal(extractionInput{ExpectedRevision: rec.Revision, DocumentDigest: rec.DocumentDigest, Config: cfg})
	request := contracts.Request{Kind: "runtime-request", Version: contracts.Version, WorkspaceID: a.Workspace.Config.WorkspaceID,
		RequestID: contracts.ID(), Operation: "evidence.extract", ItemID: entry.ID, Data: data}
	encoded, _ := json.Marshal(request)
	if err = schemas.ValidateRequest(encoded); err != nil {
		t.Fatal(err)
	}
	if response := a.Dispatch(request); response.Error != nil {
		t.Fatal(response.Error)
	}
	select {
	case <-secondStarted:
	case <-time.After(qualificationtiming.Duration("durable_work_seconds")):
		t.Fatal("second request did not start")
	}
	checkProgress := func(accepted, requests int64) {
		t.Helper()
		status := realRequest(a, "work.show", request.RequestID, nil)
		if status.Error != nil {
			t.Fatal(status.Error)
		}
		raw, _ := json.Marshal(status.Result.(map[string]any)["hosted_progress"])
		var p catalog.ExtractionProgress
		if json.Unmarshal(raw, &p) != nil || p.TotalChunks != 3 || p.AcceptedChunks != accepted || p.ProviderRequests != requests {
			t.Fatalf("unexpected work progress: %s", raw)
		}
	}
	samePrior := func() {
		t.Helper()
		current, err := a.Catalog.Extraction(a.ctx, entry.ID)
		if err != nil || current.Revision != prior.Revision || string(current.Assertions) != string(prior.Assertions) {
			t.Fatal("incomplete refresh changed the current findings", current, err)
		}
	}
	checkProgress(1, 2)
	if response := realRequest(a, "work.cancel", request.RequestID, nil); response.Error != nil {
		t.Fatal(response.Error)
	}
	samePrior()
	for _, state := range []string{"failed", "succeeded"} {
		if response := realRequest(a, "work.retry", request.RequestID, nil); response.Error != nil {
			t.Fatal(response.Error)
		}
		waitHostedWork(t, a, request.RequestID, state)
		if state == "failed" {
			checkProgress(1, 3)
			samePrior()
		}
	}
	checkProgress(3, 5)
	current, err := a.Catalog.Extraction(a.ctx, entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	var assertions []evidence.Assertion
	if json.Unmarshal(current.Assertions, &assertions) != nil || len(assertions) != 3 ||
		!slices.ContainsFunc(assertions, func(a evidence.Assertion) bool {
			return a.SourceID == owner.SourceID && a.SourceText == owner.SourceText
		}) {
		t.Fatalf("unexpected published findings: %s", current.Assertions)
	}
	if response := a.Dispatch(request); response.Error != nil {
		t.Fatal("completed submission should replay", response.Error)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(calls, []string{"cue-000000", "cue-000001", "cue-000001", "cue-000001", "cue-000002"}) {
		t.Fatal("provider received duplicate accepted work", calls)
	}
}
