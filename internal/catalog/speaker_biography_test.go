// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/contracts"
)

func TestSQLiteSpeakerBiographies(t *testing.T) {
	speakerBiographySuite(t, localStore(t, contracts.ID()))
}

func speakerBiographySuite(t *testing.T, store *Store) {
	ctx := context.Background()
	first := biographySpeakerFixture(t, store, "Same name")
	second := biographySpeakerFixture(t, store, "Same name")
	original := SpeakerBiography{
		ID: first.Speaker.ID, SourceNamespace: "retained-fixture", SourceID: "person-001",
		Biography: biographyFixture(),
	}
	bad := original
	bad.Biography = json.RawMessage(strings.Replace(string(bad.Biography), `"source_id":"source-1"`, `"source_id":"missing"`, 1))
	if _, err := store.PutSpeakerBiography(ctx, contracts.ID(), 0, bad); err == nil {
		t.Fatal("accepted evidence dangling from its saved source")
	}
	bad.Biography = json.RawMessage(strings.Replace(string(original.Biography), "2020-01-01", "2021-01-01", 1))
	if _, err := store.PutSpeakerBiography(ctx, contracts.ID(), 0, bad); err == nil {
		t.Fatal("accepted a reversed source date range")
	}
	bad = original
	bad.ID = contracts.ID()
	_, err := store.PutSpeakerBiography(ctx, contracts.ID(), 0, bad)
	requireCheckpointError(t, err, "not_found")

	initialOp := contracts.ID()
	stored, err := store.PutSpeakerBiography(ctx, initialOp, 0, original)
	if err != nil || stored.Revision < 1 {
		t.Fatal("create", err)
	}
	freshReplayOp := contracts.ID()
	for _, op := range []string{initialOp, freshReplayOp, freshReplayOp} {
		replayed, err := store.PutSpeakerBiography(ctx, op, 0, original)
		if err != nil || replayed.Revision != stored.Revision {
			t.Fatal("exact replay changed the saved revision", err)
		}
	}
	bad = original
	bad.ID = second.Speaker.ID
	_, err = store.PutSpeakerBiography(ctx, contracts.ID(), 0, bad)
	requireCheckpointError(t, err, "conflict")
	bad = original
	bad.SourceID = "person-002"
	_, err = store.PutSpeakerBiography(ctx, contracts.ID(), stored.Revision, bad)
	requireCheckpointError(t, err, "conflict")
	changed := original
	changed.Biography = json.RawMessage(strings.Replace(string(original.Biography), "First line", "Changed line", 1))
	_, err = store.PutSpeakerBiography(ctx, freshReplayOp, stored.Revision, changed)
	requireCheckpointError(t, err, "conflict")
	_, err = store.PutSpeakerBiography(ctx, contracts.ID(), 0, changed)
	requireCheckpointError(t, err, "conflict")
	if afterConflict, err := store.SpeakerBiography(ctx, first.Speaker.ID); err != nil || !reflect.DeepEqual(afterConflict, stored) {
		t.Fatal("failed imports changed the accepted biography", err)
	}
	_, err = store.SpeakerBiography(ctx, second.Speaker.ID)
	requireCheckpointError(t, err, "not_found")
	updated, err := store.PutSpeakerBiography(ctx, contracts.ID(), stored.Revision, changed)
	if err != nil || updated.Revision <= stored.Revision {
		t.Fatal("explicit replacement", err)
	}
	if got, err := store.Speaker(ctx, first.Speaker.ID); err != nil || !reflect.DeepEqual(got, first) {
		t.Fatal("saved biography changed the recording identity or aliases", err)
	}

	snapshot, err := store.Export(ctx)
	if err != nil || len(snapshot.Records.SpeakerBiographies) != 1 {
		t.Fatal("export", err)
	}
	portable, err := PortableSnapshot(ctx, snapshot)
	if err != nil {
		t.Fatal("portable snapshot", err)
	}
	bytes, err := json.Marshal(portable)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = ReadSnapshot(bytes)
	if err != nil {
		t.Fatal("decode portable snapshot", err)
	}
	restored := localStore(t, store.workspace)
	if err = restored.Restore(ctx, snapshot); err != nil {
		t.Fatal("restore", err)
	}
	got, err := restored.SpeakerBiography(ctx, first.Speaker.ID)
	if err != nil || !reflect.DeepEqual(got, updated) {
		t.Fatal("restored biography changed", err)
	}
	document, err := biography.Parse(got.Biography)
	if err != nil || document.CanonicalName != "Anaïs 夏" || document.Summary != "Changed line\nSecond & last line." ||
		document.FieldAuthority.Summary != "human" || document.FieldAuthority.Roles != "machine" ||
		len(document.Facts) != 1 || document.Facts[0].Active || document.Facts[0].Dates.Precision != "year" ||
		*document.Facts[0].Evidence[0].Quote != "Quoted Café text." || document.Sources[0].RetrievedAt != nil {
		t.Fatal("saved values were changed or lost", err)
	}
	if replayed, err := restored.PutSpeakerBiography(ctx, contracts.ID(), 0, changed); err != nil || replayed.Revision != got.Revision {
		t.Fatal("replay after restore", err)
	}
	oldSchema := snapshot
	oldSchema.CatalogSchema = 14
	oldSchema.Digest, _ = oldSchema.digest()
	if err = localStore(t, store.workspace).Restore(ctx, oldSchema); err == nil {
		t.Fatal("pre-biography snapshot schema accepted biography rows")
	}
	forged := snapshot
	forged.Records.SpeakerBiographies = []SpeakerBiography{stored}
	forged.Digest, _ = forged.digest()
	if err = localStore(t, store.workspace).Restore(ctx, forged); err == nil {
		t.Fatal("restore accepted an older superseded biography")
	}
}

func TestSQLiteSpeakerBiographyMigration(t *testing.T) {
	ctx := context.Background()
	id := contracts.ID()
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	previous, err := OpenSQLite(ctx, path, id)
	if err != nil {
		t.Fatal(err)
	}
	defer previous.Close()
	speaker := biographySpeakerFixture(t, previous, "A retained identity")
	setV14BiographyFixture(t, previous)
	if err = previous.Close(); err != nil {
		t.Fatal(err)
	}
	migrated, err := OpenSQLite(ctx, path, id)
	if err != nil {
		t.Fatal(err)
	}
	defer migrated.Close()
	if got, err := migrated.Speaker(ctx, speaker.Speaker.ID); err != nil || !reflect.DeepEqual(got, speaker) {
		t.Fatal("v14 speaker changed during migration", err)
	}
	_, err = migrated.SpeakerBiography(ctx, speaker.Speaker.ID)
	requireCheckpointError(t, err, "not_found")
	if _, err = migrated.PutSpeakerBiography(ctx, contracts.ID(), 0, SpeakerBiography{
		ID: speaker.Speaker.ID, SourceNamespace: "retained-fixture", SourceID: "person-001", Biography: biographyFixture(),
	}); err != nil {
		t.Fatal("v15 biography table did not admit first row", err)
	}
}

func setV14BiographyFixture(t *testing.T, store *Store) {
	t.Helper()
	ctx := context.Background()
	if _, err := store.db.ExecContext(ctx, "DROP TABLE speaker_biography"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, store.query("UPDATE catalog_schema SET version=14,digest=?"), historicalV14Digest); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.ExecContext(ctx, "UPDATE workspace SET schema_version=14"); err != nil {
		t.Fatal(err)
	}
}

func biographySpeakerFixture(t *testing.T, store *Store, name string) SpeakerIdentity {
	t.Helper()
	speakerID := contracts.ID()
	identity, err := store.PutSpeaker(context.Background(), contracts.ID(), 0, SpeakerIdentity{
		Speaker: Speaker{ID: speakerID, Name: name, State: "active"},
		Aliases: []SpeakerAlias{{ID: contracts.ID(), SpeakerID: speakerID, Text: "Operational alias", State: "active"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return identity
}

func biographyFixture() json.RawMessage {
	return json.RawMessage(`{
		"canonical_name":"Anaïs 夏",
		"aliases":["Ane\u0308","夏"],
		"summary":"First line\nSecond & last line.",
		"roles":["archivist"],
		"field_authority":{"canonical_name":"human","aliases":"human","summary":"human","roles":"machine"},
		"facts":[{"id":"fact-1","category":"career","text":"Preserved fact.","related_person":null,"scope":"dated",
			"dates":{"earliest":"2020-01-01","latest":"2020-12-31","precision":"year"},"authority":"human",
			"method":"owner annotation","verification":"human_supplied","active":false,
			"evidence":[{"source_id":"source-1","quote":"Quoted Café text."}]}],
		"sources":[{"id":"source-1","url":"Saved local reference","title":"Reference","kind":"legacy_reference",
			"retrieved_at":null,"content_sha256":null,"excerpts":["Quoted Café text."]}],
		"updated_at":"2021-02-03T04:50:00-05:00"
	}`)
}
