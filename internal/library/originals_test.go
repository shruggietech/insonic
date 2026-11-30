// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"context"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"github.com/shruggietech/insonic/internal/artifact"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

func TestNativeRetainedOriginalsAndRenamedDuplicates(t *testing.T) {
	tools := nativeTools(t)
	s, db := libraryFixture(t)
	s.Tools = tools
	s.legacyFixture = false
	ctx := context.Background()

	source := wavFixture(t)
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	renamed := filepath.Join(t.TempDir(), "renamed.wav")
	other := filepath.Join(t.TempDir(), filepath.Base(source))
	changed := bytes.Clone(raw)
	changed[len(changed)-1] = 1
	for path, data := range map[string][]byte{renamed: raw, other: changed} {
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	transcript, _ := transcriptFixture(t)
	request := ImportRequest{Defaults: Options{Timezone: "UTC", Attribution: "off"}, Items: []Item{
		{Source: source, Transcript: transcript, Options: Options{OriginatedOn: "2026-10-06"}},
		{Source: renamed, Transcript: transcript, Options: Options{OriginatedOn: "2026-10-07"}},
		{Source: other},
		{Source: filepath.Join(t.TempDir(), "missing.wav")},
	}}
	work := claimLibraryWork(t, db, "media.import", request)
	value, err := s.Execute(ctx, work)
	if err != nil {
		t.Fatal(err)
	}
	out := value.(ImportResult)
	if !out.Partial || len(out.Items) != 4 {
		t.Fatalf("unexpected batch result %+v", out)
	}
	first, alias, second, failed := out.Items[0], out.Items[1], out.Items[2], out.Items[3]
	if first.State != "admitted" || alias.State != "skipped" || second.State != "admitted" || failed.State != "failed" {
		t.Fatalf("unexpected item states %+v", out)
	}
	if first.MediaID != alias.MediaID || first.MediaID == second.MediaID || alias.DocumentDigest != first.DocumentDigest ||
		first.OriginalPreservation != "verified" || alias.OriginalPreservation != "verified" || second.OriginalPreservation != "verified" || failed.OriginalOccurrenceID != "" {
		t.Fatalf("incorrect identity or original receipt %+v", out)
	}
	original, err := db.OriginalOccurrence(ctx, first.OriginalOccurrenceID)
	if err != nil {
		t.Fatal(err)
	}
	duplicate, err := db.OriginalOccurrence(ctx, alias.OriginalOccurrenceID)
	if err != nil {
		t.Fatal(err)
	}
	otherOccurrence, err := db.OriginalOccurrence(ctx, second.OriginalOccurrenceID)
	duplicateDate := decodeDates(duplicate.Dates).Selected
	if err != nil || original.PublicationID != duplicate.PublicationID || original.ID == duplicate.ID ||
		otherOccurrence.PublicationID == original.PublicationID || duplicate.Filename != filepath.Base(renamed) ||
		original.Filename != otherOccurrence.Filename || duplicateDate == nil || duplicateDate.Literal != "2026-10-07" {
		t.Fatalf("incorrect occurrence history %v", err)
	}
	for id, want := range map[string][]byte{original.PublicationID: raw, otherOccurrence.PublicationID: changed} {
		copy, err := s.Artifacts.Materialize(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(copy.Path)
		s.Artifacts.Release(ctx, id, copy.Lease.ID)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("original changed %s: %v", id, err)
		}
	}
	view, err := db.Library(ctx, first.MediaID)
	if err != nil || view.OriginalPublicationID == nil || *view.OriginalPublicationID == original.PublicationID ||
		decodeDates(view.Dates).Selected.Literal != "2026-10-06" {
		t.Fatal("current canonical authority changed", err)
	}
	// Accepted work reads receipt authority after the input paths disappear.
	for _, path := range []string{source, renamed, other, transcript} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	replay, err := s.Execute(ctx, work)
	if err != nil || replay.(ImportResult).Items[1].OriginalOccurrenceID != alias.OriginalOccurrenceID {
		t.Fatalf("replay changed alias %v", err)
	}
	snapshot, err := db.Export(ctx)
	if err != nil || len(snapshot.Records.OriginalOccurrences) != 3 {
		t.Fatalf("missing portable occurrences %v", err)
	}
	reports, err := catalog.PublicationIDs(original.ReportPublicationIDs)
	if err != nil || len(reports) != 1 {
		t.Fatal("original lost its intake report", err)
	}
	if _, err := s.Artifacts.RetireCurrent(ctx, original.PublicationID); err == nil {
		t.Fatal("retirement released the shared original")
	}
	if _, err := s.Artifacts.RetireCurrent(ctx, reports[0]); err == nil {
		t.Fatal("retirement released the intake report")
	}
}

func TestNativeDistinctOriginalsCanShareCanonicalBytes(t *testing.T) {
	tools := nativeTools(t)
	s, db := libraryFixture(t)
	s.Tools = tools
	s.legacyFixture = false
	ctx := context.Background()
	first := wavFixture(t)
	raw, err := os.ReadFile(first)
	if err != nil {
		t.Fatal(err)
	}
	// A RIFF filler changes the original bytes without changing its audio.
	secondRaw := append(raw, []byte{'J', 'U', 'N', 'K', 4, 0, 0, 0, 1, 2, 3, 4}...)
	binary.LittleEndian.PutUint32(secondRaw[4:8], uint32(len(secondRaw)-8))
	second := filepath.Join(t.TempDir(), "second.wav")
	repeat := filepath.Join(t.TempDir(), "retitled-second.wav")
	for _, path := range []string{second, repeat} {
		if err = os.WriteFile(path, secondRaw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	request := ImportRequest{Items: []Item{{Source: first}, {Source: second}, {Source: repeat}}}
	value, err := s.Execute(ctx, claimLibraryWork(t, db, "media.import", request))
	if err != nil {
		t.Fatal(err)
	}
	items := value.(ImportResult).Items
	if len(items) != 3 || items[0].State != "admitted" || items[1].State != "admitted" || items[2].State != "skipped" ||
		items[0].Digest != items[1].Digest || items[0].MediaID == items[1].MediaID || items[1].MediaID != items[2].MediaID {
		t.Fatalf("source identity collapsed into canonical identity %+v", items)
	}
}

type interruptedOriginalStore struct {
	artifact.Store
	failedPublication string
}

func (s *interruptedOriginalStore) PublishImmutable(ctx context.Context, p catalog.Publication, source *os.File, checkpoint func(catalog.Publication) (catalog.Publication, error)) (catalog.Publication, error) {
	if p.Kind == originalSourceKind && s.failedPublication == "" {
		s.failedPublication = p.ID
		return p, contracts.Fail("unavailable")
	}
	return s.Store.PublishImmutable(ctx, p, source, checkpoint)
}

func TestRetainedOriginalReusesInterruptedPublication(t *testing.T) {
	s, db := libraryFixture(t)
	ctx := context.Background()
	input := wavFixture(t)
	file, digest, size, err := s.Artifacts.Stage(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	stage := file.Name()
	file.Close()
	defer os.Remove(stage)
	store := &interruptedOriginalStore{Store: s.Artifacts.Store}
	s.Artifacts.Store = store
	source := stagedOriginal{input: input, staged: stage, filename: filepath.Base(input), digest: digest, size: size}
	if _, err = s.preserveOriginal(ctx, source); code(err) != "unavailable" {
		t.Fatalf("original interruption not observed: %v", err)
	}
	pending, err := db.Publication(ctx, store.failedPublication)
	if err != nil || pending.State != "pending" {
		t.Fatalf("original retry journal missing: %v", err)
	}
	p, err := s.preserveOriginal(ctx, source)
	if err != nil || p.ID != pending.ID || p.Key != pending.Key || p.State != "available" ||
		p.Digest != digest || p.Size != size {
		t.Fatalf("retry did not reconcile the original publication: %v", err)
	}
	if err := s.Artifacts.Verify(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
}
