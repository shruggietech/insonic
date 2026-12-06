// SPDX-License-Identifier: Apache-2.0
package app

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/schemas"
)

func TestSpeakerBiographyReadFencesPagesAndLeavesSpeakerIdentity(t *testing.T) {
	a := configuredApp(t)
	id := contracts.ID()
	actor := catalog.SpeakerIdentity{Speaker: catalog.Speaker{ID: id, Name: "Playback identity", State: "active"},
		Aliases: []catalog.SpeakerAlias{{ID: contracts.ID(), SpeakerID: id, Text: "Playback alias", State: "active"}}}
	if _, err := a.Catalog.PutSpeaker(a.ctx, contracts.ID(), 0, actor); err != nil {
		t.Fatal(err)
	}
	prior, err := a.Catalog.Speaker(a.ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if missing := realRequest(a, "speakers.biography", id, nil).Error; missing == nil || missing.Code != "not_found" {
		t.Fatal("missing biography should be reported independently", missing)
	}
	fixture, _ := schemas.InputHelp("speakers.biography-import")
	var input biographyImportInput
	if err = json.Unmarshal(fixture, &input); err != nil {
		t.Fatal(err)
	}
	var body map[string]json.RawMessage
	if err = json.Unmarshal(input.Biography, &body); err != nil {
		t.Fatal(err)
	}
	var facts []map[string]json.RawMessage
	if err = json.Unmarshal(body["facts"], &facts); err != nil || len(facts) != 1 {
		t.Fatal("invalid built-in biography example", err)
	}
	secondFact := make(map[string]json.RawMessage, len(facts[0]))
	for key, value := range facts[0] {
		secondFact[key] = value
	}
	secondFact["id"], secondFact["text"] = json.RawMessage(`"fact-2"`), json.RawMessage(`"Saved second wording."`)
	body["facts"], _ = json.Marshal(append(facts, secondFact))
	input.Biography, _ = json.Marshal(body)
	if adopted := realRequest(a, "speakers.biography-import", id, input); adopted.Error != nil {
		t.Fatal(adopted.Error)
	}
	firstResponse := realRequest(a, "speakers.biography", id, biographyPageInput{Limit: 1})
	first, ok := firstResponse.Result.(biographyPage)
	if firstResponse.Error != nil || !ok || first.NextFactOffset == nil || *first.NextFactOffset != 1 || first.FactTotal != 2 || first.SourceTotal != 1 {
		t.Fatal("first page omitted saved counts or continuation", firstResponse)
	}
	continuation := biographyPageInput{ExpectedRevision: first.Revision, FactOffset: *first.NextFactOffset, SourceOffset: first.SourceTotal}
	lastResponse := realRequest(a, "speakers.biography", id, continuation)
	last, ok := lastResponse.Result.(biographyPage)
	if lastResponse.Error != nil || !ok || last.NextFactOffset != nil || string(last.Biography["sources"]) != "[]" ||
		!strings.Contains(string(last.Biography["facts"]), "Saved second wording.") {
		t.Fatal("page continuation did not bind the intended evidence", lastResponse)
	}
	if missing := realRequest(a, "speakers.biography", id, biographyPageInput{FactOffset: 1}).Error; missing == nil || missing.Code != "invalid_request" {
		t.Fatal("an offset without a biography revision must fail", missing)
	}
	body["summary"] = json.RawMessage(`"A corrected saved summary."`)
	input.Biography, _ = json.Marshal(body)
	input.ExpectedRevision = &first.Revision
	if replacement := realRequest(a, "speakers.biography-import", id, input); replacement.Error != nil {
		t.Fatal(replacement.Error)
	}
	if stale := realRequest(a, "speakers.biography", id, continuation).Error; stale == nil || stale.Code != "conflict" {
		t.Fatal("old page crossed a replacement", stale)
	}
	current, err := a.Catalog.Speaker(a.ctx, id)
	wantIdentity, _ := json.Marshal(prior)
	gotIdentity, _ := json.Marshal(current)
	if err != nil || string(gotIdentity) != string(wantIdentity) {
		t.Fatal("biography changed the independent speaker identity", err)
	}
}

func TestBiographyListPageRetainsWholeLargeEntries(t *testing.T) {
	entry, _ := json.Marshal(strings.Repeat("a", biographyListBytes*3/4))
	raw, _ := json.Marshal([]json.RawMessage{entry, entry})
	first, total, next, err := biographyListPage(raw, 0, 25)
	if err != nil || total != 2 || next == nil || *next != 1 || string(first) != "["+string(entry)+"]" {
		t.Fatal("byte boundary cut or skipped a saved entry", total, next, err)
	}
	last, _, next, err := biographyListPage(raw, 1, 25)
	if err != nil || next != nil || string(last) != string(first) {
		t.Fatal("whole entry was lost on the continuation", next, err)
	}
}
