// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/contracts"
)

func TestSQLiteSpeakerBiographyResearch(t *testing.T) {
	speakerBiographyResearchSuite(t, localStore(t, contracts.ID()))
}

func speakerBiographyResearchSuite(t *testing.T, store *Store) {
	ctx := context.Background()
	adoptedID := biographySpeakerFixture(t, store, "Adopted person").Speaker.ID
	newID := biographySpeakerFixture(t, store, "Additional person").Speaker.ID
	adopted, err := store.PutSpeakerBiography(ctx, contracts.ID(), 0, SpeakerBiography{
		ID: adoptedID, SourceNamespace: "retained-fixture", SourceID: "fixture-person", Biography: biographyFixture(),
	})
	if err != nil {
		t.Fatal(err)
	}
	proposed := researchBiographyFixture(t, "first")
	claim := researchBiographyClaim(t, store, 3, 6, map[string]int64{adoptedID: adopted.Revision, newID: 0})
	_, err = store.ReserveSpeakerBiographyCall(ctx, claim, adoptedID, 3, 7)
	requireCheckpointError(t, err, "conflict")
	_, err = store.CommitSpeakerBiographyResearch(ctx, claim, adoptedID, adopted.Revision, proposed)
	requireCheckpointError(t, err, "conflict")
	reserveResearchCalls(t, store, claim, adoptedID, 3, 6, 2)
	accepted, err := store.CommitSpeakerBiographyResearch(ctx, claim, adoptedID, adopted.Revision, proposed)
	if err != nil || accepted.ResearchCreated || accepted.FactCount != 2 || accepted.SourceCount != 2 {
		t.Fatal("accepted research did not extend the adopted biography", accepted, err)
	}
	row, err := store.SpeakerBiography(ctx, adoptedID)
	if err != nil || row.SourceID != adopted.SourceID || row.SourceNamespace != adopted.SourceNamespace {
		t.Fatal("research altered the adopted source identity", err)
	}
	want, _ := biography.Parse(adopted.Biography)
	got, err := biography.Parse(row.Biography)
	if err != nil || !reflect.DeepEqual(got.Header, want.Header) || !reflect.DeepEqual(got.Facts[:1], want.Facts) ||
		!reflect.DeepEqual(got.Sources[:1], want.Sources) {
		t.Fatal("research changed accepted source values", err)
	}
	if fresh, err := store.SpeakerBiographyResearch(ctx, adoptedID); err != nil || fresh != accepted {
		t.Fatal("freshness did not use the accepted research receipt", fresh, err)
	}
	if replay, ok, err := store.AcceptedSpeakerBiographyResearch(ctx, claim.ID, adoptedID); err != nil || !ok || replay != accepted {
		t.Fatal("completed person's receipt was not durable", replay, err)
	}
	reserveResearchCalls(t, store, claim, newID, 3, 6, 2)
	_, err = store.CheckpointWorkFailure(ctx, claim, "failed", json.RawMessage(`{"biography_call_counts":{"run_calls":0}}`), time.Minute, "unavailable")
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.SpeakerBiography(ctx, newID)
	requireCheckpointError(t, err, "not_found")
	exported, err := store.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	restored := localStore(t, store.workspace)
	if err = restored.Restore(ctx, exported); err != nil {
		t.Fatal("research progress restore", err)
	}
	for _, fixture := range []*Store{store, restored} {
		retried := retryExtractionTestClaim(t, fixture, claim.ID)
		_, err = fixture.ReserveSpeakerBiographyCall(ctx, claim, newID, 3, 6)
		requireCheckpointError(t, err, "conflict")
		_, err = fixture.ReserveSpeakerBiographyCall(ctx, retried, adoptedID, 3, 6)
		requireCheckpointError(t, err, "conflict")
		if counts, err := fixture.SpeakerBiographyCallCounts(ctx, retried, newID); err != nil || counts.SpeakerCalls != 2 || counts.RunCalls != 4 {
			t.Fatal("retry lost provider requests from an earlier generation", counts, err)
		}
		_, err = fixture.CommitSpeakerBiographyResearch(ctx, retried, newID, 0, proposed)
		requireCheckpointError(t, err, "conflict")
		reserveResearchCalls(t, fixture, retried, newID, 3, 6, 2)
		_, err = fixture.ReserveSpeakerBiographyCall(ctx, retried, newID, 3, 6)
		requireCheckpointError(t, err, "input_limit")
		created, err := fixture.CommitSpeakerBiographyResearch(ctx, retried, newID, 0, proposed)
		if err != nil || !created.ResearchCreated {
			t.Fatal("bounded retry did not publish the unfinished person", created, err)
		}
		if saved, err := fixture.SpeakerBiography(ctx, newID); err != nil || saved.SourceNamespace != BiographyResearchSourceNamespace || saved.SourceID != newID {
			t.Fatal("native research origin differs from its stable speaker identity", err)
		}
	}
	checkNativeBiographyResearchRefresh(t, store, newID)

	tampered := exported
	tampered.State = append([]TableData{}, exported.State...)
	for i, table := range tampered.State {
		if table.Name == "setting_revision" {
			tampered.State[i].Rows = nil
		}
	}
	tampered.Digest, _ = tampered.digest()
	if err = localStore(t, store.workspace).Restore(ctx, tampered); err == nil {
		t.Fatal("restore accepted a missing research freshness setting")
	}
}

func checkNativeBiographyResearchRefresh(t *testing.T, store *Store, speakerID string) {
	t.Helper()
	ctx := context.Background()
	initial, err := store.SpeakerBiography(ctx, speakerID)
	if err != nil {
		t.Fatal(err)
	}
	native := researchBiographyClaim(t, store, 2, 2, map[string]int64{speakerID: initial.Revision})
	reserveResearchCalls(t, store, native, speakerID, 2, 2, 2)
	firstRefresh := researchBiographyFixture(t, "before-owner")
	accepted, err := store.CommitSpeakerBiographyResearch(ctx, native, speakerID, initial.Revision, firstRefresh)
	if err != nil || !accepted.ResearchCreated || accepted.FactCount != 1 || accepted.SourceCount != 1 {
		t.Fatal("native research did not replace earlier native findings", accepted, err)
	}
	initial, err = store.SpeakerBiography(ctx, speakerID)
	if err != nil {
		t.Fatal(err)
	}
	stale := researchBiographyClaim(t, store, 2, 2, map[string]int64{speakerID: initial.Revision})
	reserveResearchCalls(t, store, stale, speakerID, 2, 2, 2)
	editable, err := biography.Parse(initial.Biography)
	if err != nil {
		t.Fatal(err)
	}
	editable.Summary, editable.FieldAuthority.Summary = "Owner's wording", "human"
	editable.Facts[0].Text, editable.Facts[0].Authority = "Owner's fact", "human"
	editable.Sources = append(editable.Sources,
		biography.Source{ID: "owner-web", Kind: "web", URL: "https://example.invalid/saved",
			Title: "Unreferenced owner source", Excerpts: []string{"Saved literal excerpt."}},
		biography.Source{ID: "legacy-source", Kind: "legacy_reference", URL: "local:record",
			Title: "Retained older source", Excerpts: []string{}},
	)
	editable.Facts = append(editable.Facts, biography.Fact{
		ID: "legacy-fact", Category: "role", Text: "Accepted legacy fact", Scope: "general",
		Authority: "machine", Method: "legacy transfer", Verification: "legacy_import", Active: false,
		Evidence: []biography.Evidence{{SourceID: "legacy-source"}},
	})
	initial.Biography, _ = json.Marshal(editable)
	edited, err := store.PutSpeakerBiography(ctx, contracts.ID(), initial.Revision, initial)
	if err != nil {
		t.Fatal(err)
	}
	proposed := researchBiographyFixture(t, "refresh")
	_, err = store.CommitSpeakerBiographyResearch(ctx, stale, speakerID, initial.Revision, proposed)
	requireCheckpointError(t, err, "conflict")
	if unchanged, err := store.SpeakerBiography(ctx, speakerID); err != nil || !reflect.DeepEqual(edited, unchanged) {
		t.Fatal("racing refresh replaced a human revision", err)
	}
	next := researchBiographyClaim(t, store, 2, 3, map[string]int64{speakerID: edited.Revision})
	reserveResearchCalls(t, store, next, speakerID, 2, 3, 2)
	_, err = store.ReserveSpeakerBiographyCall(ctx, next, speakerID, 2, 3)
	requireCheckpointError(t, err, "input_limit")
	accepted, err = store.CommitSpeakerBiographyResearch(ctx, next, speakerID, edited.Revision, proposed)
	if err != nil || accepted.ResearchCreated {
		t.Fatal("manual revision did not change research to append-only", accepted, err)
	}
	current, err := store.SpeakerBiography(ctx, speakerID)
	if err != nil {
		t.Fatal(err)
	}
	body, err := biography.Parse(current.Biography)
	if err != nil || !reflect.DeepEqual(body.Header, editable.Header) ||
		len(body.Facts) != len(editable.Facts)+1 || len(body.Sources) != len(editable.Sources)+1 ||
		!reflect.DeepEqual(body.Facts[:len(editable.Facts)], editable.Facts) ||
		!reflect.DeepEqual(body.Sources[:len(editable.Sources)], editable.Sources) {
		t.Fatal("refresh lost owner-accepted material", err)
	}
	again := researchBiographyClaim(t, store, 2, 2, map[string]int64{speakerID: current.Revision})
	reserveResearchCalls(t, store, again, speakerID, 2, 2, 2)
	later := researchBiographyFixture(t, "after-owner")
	accepted, err = store.CommitSpeakerBiographyResearch(ctx, again, speakerID, current.Revision, later)
	if err != nil || accepted.ResearchCreated {
		t.Fatal("a later refresh restored research-only replacement", accepted, err)
	}
	updated, err := store.SpeakerBiography(ctx, speakerID)
	if err != nil {
		t.Fatal(err)
	}
	after, err := biography.Parse(updated.Biography)
	if err != nil || !reflect.DeepEqual(after.Header, body.Header) ||
		len(after.Facts) != len(body.Facts)+1 || len(after.Sources) != len(body.Sources)+1 ||
		!reflect.DeepEqual(after.Facts[:len(body.Facts)], body.Facts) ||
		!reflect.DeepEqual(after.Sources[:len(body.Sources)], body.Sources) {
		t.Fatal("later refresh lost previously accepted records", err)
	}
}

func researchBiographyClaim(t *testing.T, store *Store, perSpeaker, run int, subjects map[string]int64) Work {
	t.Helper()
	selected := make([]map[string]any, 0, len(subjects))
	for id, revision := range subjects {
		selected = append(selected, map[string]any{"speaker_id": id, "expected_biography_revision": revision})
	}
	input, _ := json.Marshal(map[string]any{
		"subjects": selected, "configuration": map[string]int{"max_provider_calls": perSpeaker}, "max_run_calls": run,
	})
	return extractionTestClaim(t, store, biographyResearchWorkKind, input)
}

func reserveResearchCalls(t *testing.T, store *Store, claim Work, speakerID string, perSpeaker, run, count int) {
	t.Helper()
	for range count {
		if _, err := store.ReserveSpeakerBiographyCall(context.Background(), claim, speakerID, perSpeaker, run); err != nil {
			t.Fatal("research request reservation", err)
		}
	}
}

func researchBiographyFixture(t *testing.T, tag string) json.RawMessage {
	t.Helper()
	stamp, digest, excerpt := "2026-12-06T18:20:00Z", hash([]byte(tag)), "Locally generated evidence."
	document := biography.Document{
		Header: biography.Header{
			CanonicalName: "Generated name", Summary: "Generated background " + tag, Aliases: []string{}, Roles: []string{},
			FieldAuthority: biography.FieldAuthority{CanonicalName: "machine", Aliases: "machine", Summary: "machine", Roles: "machine"},
			UpdatedAt:      stamp,
		},
		Facts: []biography.Fact{{
			ID: "generated-fact-" + tag, Category: "role", Text: excerpt, Authority: "machine", Scope: "general",
			Method: "fixture research", Verification: "source_backed", Active: true,
			Evidence: []biography.Evidence{{SourceID: "generated-source-" + tag, Quote: &excerpt}},
		}},
		Sources: []biography.Source{{
			ID: "generated-source-" + tag, URL: "https://example.invalid/" + tag, Title: "Fixture source", Kind: "web",
			RetrievedAt: &stamp, ContentSHA256: &digest, Excerpts: []string{excerpt},
		}},
	}
	raw, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}
