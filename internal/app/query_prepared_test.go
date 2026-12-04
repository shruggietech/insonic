// SPDX-License-Identifier: Apache-2.0
package app

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
	"github.com/shruggietech/insonic/internal/explore"
	"github.com/shruggietech/insonic/internal/library"
)

func TestPreparedSearchMatchesUncachedRowsAndContinuation(t *testing.T) {
	a := configuredApp(t)
	entry := desktopMedia(t, a, false)
	const instant = "1961-01-21T23:42:00-05:00"
	changed := realRequest(a, "media.set-origin", entry.ID, map[string]any{
		"revision": entry.Revision, "options": library.Options{OriginatedAt: instant},
	})
	if changed.Error != nil {
		t.Fatal(changed.Error)
	}
	entry, err := a.Catalog.Library(a.ctx, entry.ID)
	if err != nil {
		t.Fatal(err)
	}
	record := desktopRecording(t, a, entry, 0, searchFixtureDocument(t, 3, searchPhrase))
	person, err := a.Catalog.PutSpeaker(a.ctx, contracts.ID(), 0, catalog.SpeakerIdentity{Speaker: catalog.Speaker{ID: contracts.ID(), Name: "Mara Bell"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Catalog.SetSpeakerMapping(a.ctx, contracts.ID(), record.Revision, catalog.SpeakerMapping{
		RecordingID: record.ID, LocalSpeakerID: searchFixtureVoice, SpeakerID: person.Speaker.ID, DocumentDigest: record.DocumentDigest,
	}); err != nil {
		t.Fatal(err)
	}
	job, err := a.Catalog.EnqueueWork(a.ctx, contracts.ID(), "evidence.extract", json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	claim, err := a.Catalog.ClaimWork(a.ctx, job.ID, contracts.ID(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	assertions := evidence.Deduplicate([]evidence.Assertion{{
		Subject: "Volunteers", Relation: "reopen", Object: "the east reading room",
		Polarity: "positive", Modality: "asserted", Conditions: []string{},
		CueIDs: []string{"cue-000000", "cue-000002"}, LocalSpeakerID: searchFixtureVoice,
	}})
	if _, err = a.Catalog.CommitExtraction(a.ctx, claim, catalog.Extraction{
		ID: record.ID, RecordingRevision: record.Revision, DocumentDigest: record.DocumentDigest,
		Assertions: searchFixtureJSON(t, assertions), Provenance: json.RawMessage(`{}`), Diagnostics: json.RawMessage(`[]`),
	}); err != nil {
		t.Fatal(err)
	}

	uncached := func(t *testing.T, q contracts.QueryInput) explore.Result {
		t.Helper()
		revision, records, err := a.Catalog.ExplorationRecords(a.ctx)
		if err != nil {
			t.Fatal(err)
		}
		corpus, err := explore.Build(catalog.Snapshot{Records: records, Revision: revision})
		if err != nil {
			t.Fatal(err)
		}
		result, err := explore.Query(corpus, corpus.Refs, q)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	for _, sample := range []struct {
		name   string
		filter contracts.QueryFilter
		rows   int
	}{
		{"phrase", contracts.QueryFilter{Text: searchPhrase}, 2},
		{"known-speaker", contracts.QueryFilter{SpeakerIDs: []string{person.Speaker.ID}}, 3},
	} {
		t.Run(sample.name, func(t *testing.T) {
			q := searchRequest(sample.filter)
			q.Definition.OrderBy = []contracts.QueryOrder{{Field: "source_start_us", Direction: "asc"}}
			q.Definition.Pagination.Limit = 1
			for page := range sample.rows {
				want := uncached(t, q)
				got := acceptedSearch(t, a, q)
				if expected, actual := searchFixtureJSON(t, want), searchFixtureJSON(t, got); string(expected) != string(actual) {
					t.Fatalf("page %d differs from fresh evaluator\nwant %s\n got %s", page+1, expected, actual)
				}
				if got.Total != sample.rows || got.TotalEdges != sample.rows-1 || len(got.Rows) != 1 ||
					(got.NextCursor != "") != (page+1 < sample.rows) {
					t.Fatalf("invalid results or continuation %+v", got)
				}
				row := got.Rows[0]
				if row.RecordingDate != "1961-01-22" || row.MediaTitle != entry.Title || !slices.Equal(row.SpeakerNames, []string{"Mara Bell"}) ||
					row.DocumentDigest != record.DocumentDigest || row.SeekSeconds == nil {
					t.Fatalf("lost formatted date, names, or playback authority %+v", row)
				}
				if page+1 < sample.rows && (len(got.Edges) != 1 || got.Edges[0].Kind != "supported-by") {
					t.Fatalf("returned no evidence edge %+v", got)
				}
				// Consume the cursor emitted by the fresh evaluator in the prepared path.
				q.Definition.Pagination.Cursor = want.NextCursor
			}
		})
	}

	// An explicit timezone uses the regular evaluator without contaminating the
	// cached UTC search dates already tested above.
	calendar := searchRequest(contracts.QueryFilter{Text: searchPhrase, RecordingDates: &contracts.CalendarFilter{
		From: "1961-01-21", Through: "1961-01-21", Timezone: "America/New_York",
	}})
	local := acceptedSearch(t, a, calendar)
	if want, got := searchFixtureJSON(t, uncached(t, calendar)), searchFixtureJSON(t, local); string(want) != string(got) ||
		len(local.Rows) != 2 || local.Rows[0].RecordingDate != "1961-01-21" {
		t.Fatalf("explicit timezone changed search semantics\nwant %s\n got %s", want, got)
	}
	if utc := acceptedSearch(t, a, searchRequest(contracts.QueryFilter{Text: searchPhrase})); len(utc.Rows) != 2 || utc.Rows[0].RecordingDate != "1961-01-22" {
		t.Fatalf("explicit timezone contaminated prepared UTC search %+v", utc)
	}
}
