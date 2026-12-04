// SPDX-License-Identifier: Apache-2.0
package app

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/explore"
	"github.com/shruggietech/insonic/internal/subtitles"
	"github.com/shruggietech/insonic/internal/workspace"
)

const (
	searchFixtureVoice = "fixture-a"
	searchPhrase       = "reopen the east reading room"
)

func searchFixtureJSON(t testing.TB, value any) json.RawMessage {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func searchFixtureDocument(t testing.TB, count int, phrase string) json.RawMessage {
	t.Helper()
	template, err := os.ReadFile("../subtitles/testdata/source.cueson.json")
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err = json.Unmarshal(template, &fields); err != nil {
		t.Fatal(err)
	}
	var transcript strings.Builder
	var cues []map[string]any
	var end int64
	for i := range count {
		text := fmt.Sprintf("Then we compared shelf plans and checked access for the next volunteer shift, item %d.", i+1)
		if i == 0 && phrase != "" {
			text = phrase
		}
		start := int64(i) * 2000
		end = start + 1400
		clock := time.UnixMilli(start).UTC().Format("15:04:05,000") + " --> " + time.UnixMilli(end).UTC().Format("15:04:05,000")
		sequence := fmt.Sprint(i + 1)
		fmt.Fprintf(&transcript, "%s\n%s\n%s\n\n", sequence, clock, text)
		voice := searchFixtureVoice
		if i%2 != 0 {
			voice = "fixture-b"
		}
		cues = append(cues, map[string]any{
			"id": fmt.Sprintf("cue-%06d", i), "ordinal": i, "source_order": i, "source_identifier": sequence,
			"timing":               map[string]any{"start_milliseconds": start, "end_milliseconds": end, "duration_milliseconds": end - start},
			"payload":              map[string]any{"raw_text": text, "plain_text": text, "lines": []string{text}},
			"speaker_attributions": []map[string]any{{"speaker_id": voice, "start_milliseconds": start, "end_milliseconds": end}},
			"speakers":             []any{}, "tokens": []any{}, "ocr_observations": []any{}, "placement": nil,
			"format_data": map[string]any{"subrip": map[string]string{"sequence_line_raw": sequence, "timing_line_raw": clock}},
		})
	}
	var source struct {
		Primary string                       `json:"primary_asset_id"`
		Assets  []map[string]json.RawMessage `json:"assets"`
	}
	if err = json.Unmarshal(fields["source"], &source); err != nil || len(source.Assets) != 1 {
		t.Fatal("invalid Cue JSON fixture source", err)
	}
	srt := []byte(transcript.String())
	asset := source.Assets[0]
	asset["data_base64"] = searchFixtureJSON(t, base64.StdEncoding.EncodeToString(srt))
	asset["hashes"] = searchFixtureJSON(t, map[string]string{"sha256": documentHash(srt)})
	asset["size"] = searchFixtureJSON(t, map[string]any{"bytes": len(srt), "text": nil})
	fields["source"] = searchFixtureJSON(t, source)
	fields["cues"] = searchFixtureJSON(t, cues)
	fields["document"] = searchFixtureJSON(t, map[string]any{"cue_count": count, "media_start_milliseconds": 0,
		"media_end_milliseconds": end, "media_span_milliseconds": end, "has_word_level_timing": false})
	fields["stats"] = searchFixtureJSON(t, map[string]any{"cue_count": count, "media_span_milliseconds": end,
		"has_word_level_timing": false, "diagnostic_count": 0, "warning_count": 0, "error_count": 0})
	document := searchFixtureJSON(t, fields)
	if err = subtitles.ValidateDocument(document); err != nil {
		t.Fatal("invalid generated Cue JSON", err)
	}
	return document
}

func searchRequest(filter contracts.QueryFilter) contracts.QueryInput {
	return contracts.QueryInput{Definition: contracts.QueryDefinition{
		Mode: "normalized", Operation: "text-search", Filters: filter,
		Pagination: &contracts.QueryPagination{Limit: 50},
	}}
}

func acceptedSearch(t testing.TB, a *App, q contracts.QueryInput) explore.Result {
	t.Helper()
	response := realRequest(a, "query.run", "", q)
	if response.Error != nil {
		t.Fatal(response.Error)
	}
	return response.Result.(explore.Result)
}

func TestDesktopSearchRefreshesCachedPhraseAndSpeakerEvidence(t *testing.T) {
	a := configuredApp(t)
	document := searchFixtureDocument(t, 2, searchPhrase)
	entry := desktopMedia(t, a, false)
	record := desktopRecording(t, a, entry, 0, document)
	person, err := a.Catalog.PutSpeaker(a.ctx, contracts.ID(), 0, catalog.SpeakerIdentity{Speaker: catalog.Speaker{ID: contracts.ID(), Name: "Mara Ellison"}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = a.Catalog.SetSpeakerMapping(a.ctx, contracts.ID(), record.Revision, catalog.SpeakerMapping{
		RecordingID: record.ID, LocalSpeakerID: searchFixtureVoice, SpeakerID: person.Speaker.ID, DocumentDigest: record.DocumentDigest,
	}); err != nil {
		t.Fatal(err)
	}
	phrase := searchRequest(contracts.QueryFilter{Text: searchPhrase})
	bySpeaker := searchRequest(contracts.QueryFilter{SpeakerIDs: []string{person.Speaker.ID}})
	wantID := "cue:" + record.ID + ":" + record.DocumentDigest + ":cue-000000"
	assertRow := func(result explore.Result, speaker string) {
		t.Helper()
		if result.Total != 1 || len(result.Rows) != 1 {
			t.Fatalf("expected one current cue, got %+v", result)
		}
		row := result.Rows[0]
		if row.ID != wantID || row.MediaID != entry.ID || row.MediaTitle != entry.Title || row.MediaRevision != entry.Revision ||
			row.RecordingRevision != record.Revision || row.DocumentDigest != record.DocumentDigest || row.Text != searchPhrase ||
			row.StartUS != "0" || row.EndUS != "1400000" || row.SeekSeconds == nil || *row.SeekSeconds != 0 ||
			!slices.Equal(row.SpeakerIDs, []string{person.Speaker.ID}) || !slices.Equal(row.SpeakerNames, []string{speaker}) {
			t.Fatalf("wrong passage or speaker authority %+v", row)
		}
	}
	assertRow(acceptedSearch(t, a, phrase), "Mara Ellison")
	cached := a.searchCorpus
	assertRow(acceptedSearch(t, a, bySpeaker), "Mara Ellison")
	assertRow(acceptedSearch(t, a, searchRequest(contracts.QueryFilter{Text: "mara ellison"})), "Mara Ellison")
	if cached == nil || a.searchCorpus != cached {
		t.Fatal("unchanged catalog did not reuse its search corpus")
	}
	person.Speaker.Name = "Mara Bell"
	if _, err = a.Catalog.PutSpeaker(a.ctx, contracts.ID(), person.Speaker.Revision, person); err != nil {
		t.Fatal(err)
	}
	assertRow(acceptedSearch(t, a, bySpeaker), "Mara Bell")
	if a.searchCorpus == cached || a.searchCorpus.Revision <= cached.Revision ||
		acceptedSearch(t, a, searchRequest(contracts.QueryFilter{Text: "mara ellison"})).Total != 0 {
		t.Fatal("speaker edit left the previous search corpus or name current")
	}

	second := desktopMedia(t, a, false)
	secondRecording := desktopRecording(t, a, second, 0, document)
	if found := acceptedSearch(t, a, phrase); found.Total != 2 || len(found.Rows) != 2 || found.Rows[0].ID == found.Rows[1].ID || found.Rows[0].MediaID == found.Rows[1].MediaID {
		t.Fatalf("new recording with same text did not preserve both identities %+v", found)
	}
	assertRow(acceptedSearch(t, a, searchRequest(contracts.QueryFilter{Text: searchPhrase, SpeakerIDs: []string{person.Speaker.ID}})), "Mara Bell")
	const correctedPhrase = "schedule a second reading room inspection"
	updated := desktopRecording(t, a, second, secondRecording.Revision, searchFixtureDocument(t, 2, correctedPhrase))
	assertRow(acceptedSearch(t, a, phrase), "Mara Bell")
	current := acceptedSearch(t, a, searchRequest(contracts.QueryFilter{Text: correctedPhrase}))
	if current.Total != 1 || len(current.Rows) != 1 || current.Rows[0].MediaID != second.ID || current.Rows[0].DocumentDigest != updated.DocumentDigest ||
		current.Rows[0].RecordingRevision != updated.Revision || len(current.Rows[0].SpeakerNames) != 0 {
		t.Fatalf("replacement did not expose current authority or leaked a speaker mapping %+v", current)
	}
}

// BenchmarkDesktopSearchCapacity compares reusable and per-request corpora
// in the same executable. The SQLite file and its OS cache are shared.
// Run with -run '^$' -bench '^BenchmarkDesktopSearchCapacity$' -benchtime 20x.
func BenchmarkDesktopSearchCapacity(b *testing.B) {
	const recordings, cuesPerRecording, people = 3200, 32, 32
	a, speakerID := seedSearchCapacity(b, recordings, cuesPerRecording, people)
	b.Logf("SQLite fixture: %d recordings, %d timed cues, %d named speakers, one known and one unmapped voice per recording", recordings, recordings*cuesPerRecording, people)
	for _, sample := range []struct {
		name   string
		filter contracts.QueryFilter
		total  int
	}{
		{"phrase", contracts.QueryFilter{Text: searchPhrase}, recordings / 10},
		{"speaker", contracts.QueryFilter{SpeakerIDs: []string{speakerID}}, recordings / people * cuesPerRecording / 2},
	} {
		query := searchRequest(sample.filter)
		for _, mode := range []string{"rebuild", "warm"} {
			b.Run(sample.name+"/"+mode, func(b *testing.B) {
				clear := func() {
					a.searchMu.Lock()
					a.searchCorpus = nil
					a.searchMu.Unlock()
				}
				measure := func() time.Duration {
					start := time.Now()
					found := acceptedSearch(b, a, query)
					elapsed := time.Since(start)
					if found.Total != sample.total || len(found.Rows) != 50 || found.NextCursor == "" {
						b.Fatalf("fixture search returned %d results and %d rows", found.Total, len(found.Rows))
					}
					return elapsed
				}
				clear()
				first := measure()
				observations := make([]time.Duration, b.N)
				b.ResetTimer()
				for i := range observations {
					if mode == "rebuild" {
						clear()
					}
					observations[i] = measure()
				}
				b.StopTimer()
				slices.Sort(observations)
				const milliseconds = float64(time.Millisecond)
				b.ReportMetric(float64(first)/milliseconds, "first-ms")
				b.ReportMetric(float64(observations[(95*len(observations)+99)/100-1])/milliseconds, "p95-ms")
			})
		}
	}
}

func seedSearchCapacity(b *testing.B, recordingCount, cueCount, people int) (*App, string) {
	b.Helper()
	w, err := workspace.Init(b.TempDir(), "Desktop search capacity")
	if err != nil {
		b.Fatal(err)
	}
	a, err := New(w)
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(a.Close)
	path := filepath.ToSlash(filepath.Join(w.Control, "catalog.sqlite"))
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	libraryDB := url.URL{Scheme: "file", Path: path, RawQuery: "mode=rw&_foreign_keys=on&_busy_timeout=5000&_txlock=immediate"}
	db, err := sql.Open("sqlite3", libraryDB.String())
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	tx, err := db.BeginTx(a.ctx, nil)
	if err != nil {
		b.Fatal(err)
	}
	defer tx.Rollback()
	// Search does not open audio. Seed its ordinary SQLite read model in one
	// transaction with legal rows, validated cue documents and foreign keys on.
	workspaceID := w.Config.WorkspaceID
	exec := func(statement string, values ...any) {
		b.Helper()
		if _, err := tx.ExecContext(a.ctx, statement, append([]any{workspaceID}, values...)...); err != nil {
			b.Fatal(statement, err)
		}
	}
	personIDs := make([]string, people)
	for i := range personIDs {
		personIDs[i] = contracts.ID()
		exec("INSERT INTO speaker(workspace_id,id,name,revision,state) VALUES(?,?,?,1,'active')", personIDs[i], fmt.Sprintf("Fixture speaker %02d", i))
	}
	plain := string(searchFixtureDocument(b, cueCount, ""))
	target := string(searchFixtureDocument(b, cueCount, searchPhrase))
	plainDigest, targetDigest := documentHash([]byte(plain)), documentHash([]byte(target))
	duration := int64(cueCount*2000) * 1000
	for i := range recordingCount {
		id, asset, artifactID := contracts.ID(), contracts.ID(), contracts.ID()
		audioDigest := documentHash([]byte(id))
		title := fmt.Sprintf("Archive search subject %04d", i+1)
		exec("INSERT INTO artifact(workspace_id,id,digest,size,kind) VALUES(?,?,?,64044,'original')", artifactID, audioDigest)
		exec("INSERT INTO media_entry(workspace_id,id,title,class) VALUES(?,?,?,'audio')", id, title)
		exec("INSERT INTO media_asset(workspace_id,id,artifact_id,role,duration_us) VALUES(?,?,?,'original',?)", asset, artifactID, duration)
		exec("INSERT INTO media_entry_asset(workspace_id,id,media_id,asset_id,role) VALUES(?,?,?,?,'original')", contracts.ID(), id, asset)
		exec(`INSERT INTO library_entry(workspace_id,id,asset_id,title,class,mode,source_locator,digest,size,duration_us,facts,metadata,dates,report_publication_ids,revision)
		VALUES(?,?,?,?,'audio','reference',?,?,64044,?,'{"extension":"wav"}','{"capture_state":"failed"}','{}','[]',1)`,
			id, asset, title, filepath.Join(w.Root, title+".wav"), audioDigest, duration)
		doc, digest := plain, plainDigest
		if i%10 == 0 {
			doc, digest = target, targetDigest
		}
		exec(`INSERT INTO current_recording(workspace_id,id,revision,source_digest,source_revision,state,document,document_digest,source_map,provenance,diagnostics)
		VALUES(?,?,1,?,1,'ready',?,?,'{}','{}','[]')`, id, audioDigest, doc, digest)
		exec(`INSERT INTO speaker_mapping(workspace_id,id,recording_id,local_speaker_id,speaker_id,document_digest,revision,origin,provenance)
		VALUES(?,?,?,?,?,?,1,'manual','{}')`, contracts.ID(), id, searchFixtureVoice, personIDs[i%people], digest)
	}
	if _, err = tx.ExecContext(a.ctx, "UPDATE workspace SET revision=revision+? WHERE id=?", recordingCount+people, workspaceID); err != nil {
		b.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		b.Fatal(err)
	}
	return a, personIDs[0]
}
