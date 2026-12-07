// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/library"
	"github.com/shruggietech/insonic/schemas"
)

func putResearchSpeaker(t *testing.T, a *App, name string) string {
	t.Helper()
	id := contracts.ID()
	if _, err := a.Catalog.PutSpeaker(a.ctx, contracts.ID(), 0, catalog.SpeakerIdentity{
		Speaker: catalog.Speaker{ID: id, Name: name, State: "active"},
	}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestBiographyResearchElectionsAndRetry(t *testing.T) {
	a := configuredApp(t)
	first := putResearchSpeaker(t, a, "Alex Example")
	second := putResearchSpeaker(t, a, "Casey Example")
	outside := putResearchSpeaker(t, a, "Outside Example")
	entry := desktopMedia(t, a, false)
	desktopRecording(t, a, entry, 0, hostedFixtureDocument(t))
	if _, err := a.Catalog.MutateRoster(a.ctx, contracts.ID(), entry.ID, 0, "replace", []string{first, second}); err != nil {
		t.Fatal(err)
	}
	raw, _ := schemas.InputHelp("speakers.biography-import")
	var adopted biographyImportInput
	if err := json.Unmarshal(raw, &adopted); err != nil {
		t.Fatal(err)
	}
	if out := realRequest(a, "speakers.biography-import", first, adopted); out.Error != nil {
		t.Fatal(out.Error)
	}
	const pageURL = "https://example.org/archive"
	const pageText = "The campus archive opened in 2024. This page describes the first year."
	var mu sync.Mutex
	searches, extracts := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		var body struct {
			Input string            `json:"input"`
			Tools []json.RawMessage `json:"tools"`
		}
		if json.NewDecoder(req.Body).Decode(&body) != nil || strings.Contains(body.Input, "Outside Example") {
			t.Error("unexpected provider context")
			w.WriteHeader(400)
			return
		}
		if len(body.Tools) != 0 {
			searches++
			if searches == 2 {
				w.WriteHeader(503)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed", "output": []any{
				map[string]any{"type": "web_search_call", "status": "completed", "action": map[string]any{
					"type": "search", "sources": []any{map[string]string{"url": pageURL}},
				}},
			}})
			return
		}
		extracts++
		if !strings.Contains(body.Input, pageText) {
			t.Error("source excerpt not supplied")
		}
		name := "Alex Example"
		if strings.Contains(body.Input, "Casey Example") {
			name = "Casey Example"
		}
		proposal := fmt.Sprintf(`{"canonical_name":%q,"aliases":[],"summary":"A campus archive fixture.","roles":["Archivist"],"facts":[{"category":"career","text":"The archive opened in 2024.","related_person":null,"scope":"general","dates":null,"evidence":[{"source_id":"s1","quote":"The campus archive opened in 2024."}]}]}`, name)
		message := map[string]any{"type": "message", "role": "assistant", "status": "completed",
			"content": []any{map[string]string{"type": "output_text", "text": proposal}}}
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "completed", "output": []any{message}})
	}))
	defer server.Close()
	a.biographyFetch = func(_ context.Context, url string, _ int) (biography.ResearchPage, error) {
		if url != pageURL {
			t.Error("unexpected source", url)
		}
		return biography.ResearchPage{URL: pageURL, Title: "Campus archive", Text: pageText, Bytes: len(pageText), Requests: 1, RetrievedAt: time.Now().UTC()}, nil
	}
	secret := contracts.ID()
	a.secrets = discoverySecrets{ID: secret}
	plan := func(mode string) biographyElection {
		t.Helper()
		res := realRequest(a, "speakers.biography-plan", "", biographySelection{RecordingID: entry.ID, Mode: mode})
		if res.Error != nil {
			t.Fatal(res.Error)
		}
		return res.Result.(biographyElection)
	}
	if off := plan(""); off.Mode != "off" || len(off.Subjects) != 0 {
		t.Fatal(off)
	}
	if saved := plan("saved-only"); len(saved.Subjects) != 0 || len(saved.Items) != 2 {
		t.Fatal(saved)
	}
	var zero int64
	conf := biography.ResearchConfig{Endpoint: server.URL + "/v1/responses", Model: "fixture-model", CredentialID: secret, MaxProviderCalls: 2}
	if out := realRequest(a, "speakers.biography-policy", "", biographyPolicyInput{Expected: &zero, Mode: "missing-or-stale", Calls: 8, Config: &conf}); out.Error != nil {
		t.Fatal(out.Error)
	}
	if out := realRequest(a, "speakers.biography-policy", entry.ID, biographyPolicyInput{Expected: &zero, Mode: "off"}); out.Error != nil {
		t.Fatal(out.Error)
	}
	if overridden := plan(""); overridden.Mode != "off" || len(overridden.Subjects) != 0 {
		t.Fatal(overridden)
	}
	preview := plan("refresh")
	if len(preview.Subjects) != 2 || len(preview.PlanDigest) != 64 {
		t.Fatal(preview)
	}
	if out := realRequest(a, biographyWork, "", biographySelection{RecordingID: entry.ID, Mode: "refresh", ExpectedPlan: strings.Repeat("a", 64)}); out.Error == nil || out.Error.Code != "conflict" {
		t.Fatal(out)
	}
	result := realRequest(a, biographyWork, "", biographySelection{RecordingID: entry.ID, Mode: "refresh", ExpectedPlan: preview.PlanDigest})
	if result.Error != nil {
		t.Fatal(result.Error)
	}
	id := result.Result.(map[string]any)["work_id"].(string)
	if failed := awaitWork(t, a, id); failed.State != "failed" {
		t.Fatal(failed.State, string(failed.Result))
	}
	if out := realRequest(a, "work.retry", id, nil); out.Error != nil {
		t.Fatal(out.Error)
	}
	if retried := awaitWork(t, a, id); retried.State != "succeeded" {
		t.Fatal(retried.State, string(retried.Result))
	}
	mu.Lock()
	defer mu.Unlock()
	if searches != 3 || extracts != 2 {
		t.Fatal("research replayed a completed person", searches, extracts)
	}
	if out, err := a.Catalog.SpeakerBiography(a.ctx, first); err != nil || !strings.Contains(string(out.Biography), "Coordinated the community workshop.") || !strings.Contains(string(out.Biography), "The campus archive opened in 2024.") {
		t.Fatal("accepted owner content and public source excerpt did not coexist", err)
	}
	if _, err := a.Catalog.SpeakerBiography(a.ctx, outside); err == nil || contracts.SafeError(err).Code != "not_found" {
		t.Fatal("unselected speaker changed", err)
	}
}

func TestBiographyImportFollowupUsesOnlyEnabledDeclaredRoster(t *testing.T) {
	a := configuredApp(t)
	speaker := putResearchSpeaker(t, a, "Native roster person")
	entry := desktopMedia(t, a, false)
	desktopRecording(t, a, entry, 0, hostedFixtureDocument(t))
	_, err := a.Catalog.MutateRoster(a.ctx, contracts.ID(), entry.ID, 0, "replace", []string{speaker})
	if err != nil {
		t.Fatal(err)
	}
	claim := catalog.Work{ID: contracts.ID()}
	imported := library.ImportResult{Items: []library.ItemResult{{MediaID: entry.ID, State: "replaced"}}}
	if out := a.enqueueImportBiographies(a.ctx, claim, imported); out.BiographyWorkID != "" {
		t.Fatal(out)
	}
	var zero int64
	conf := biography.ResearchConfig{Model: "fixture-model", CredentialID: contracts.ID()}
	if out := realRequest(a, "speakers.biography-policy", "", biographyPolicyInput{Expected: &zero, Mode: "missing-or-stale", Config: &conf}); out.Error != nil {
		t.Fatal(out.Error)
	}
	if out := realRequest(a, "speakers.biography-policy", entry.ID, biographyPolicyInput{Expected: &zero, Mode: "off"}); out.Error != nil {
		t.Fatal(out.Error)
	}
	if out := a.enqueueImportBiographies(a.ctx, claim, imported); out.BiographyWorkID != "" {
		t.Fatal(out)
	}
	_, _, rev, err := a.biographyPolicy(a.ctx, entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	if out := realRequest(a, "speakers.biography-policy", entry.ID, biographyPolicyInput{Expected: &rev, Mode: "inherit"}); out.Error != nil {
		t.Fatal(out.Error)
	}
	first := a.enqueueImportBiographies(a.ctx, claim, imported)
	second := a.enqueueImportBiographies(a.ctx, claim, imported)
	if first.BiographyWorkID == "" || first.BiographyWorkID != second.BiographyWorkID {
		t.Fatal(first, second)
	}
}
