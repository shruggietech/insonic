// SPDX-License-Identifier: Apache-2.0
package library

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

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
	sourceDigest, sourceSize := identityBytes(raw)
	request := ImportRequest{Defaults: Options{Timezone: "UTC", Attribution: "off"}, Items: []Item{
		{Source: source, SourceSHA256: sourceDigest, SourceSize: &sourceSize, Transcript: transcript, Options: Options{OriginatedOn: "2026-10-06"}},
		{Source: renamed, SourceFilename: "archived-name.wav", Transcript: transcript, Options: Options{OriginatedOn: "2026-10-07"}},
		{Source: other},
		{Source: filepath.Join(t.TempDir(), "missing.wav")},
		{Source: other, SourceSHA256: sourceDigest, SourceSize: &sourceSize},
	}}
	work := claimLibraryWork(t, db, "media.import", request)
	value, err := s.Execute(ctx, work)
	if err != nil {
		t.Fatal(err)
	}
	out := value.(ImportResult)
	if !out.Partial || len(out.Items) != 5 {
		t.Fatalf("unexpected batch result %+v", out)
	}
	first, alias, second, failed := out.Items[0], out.Items[1], out.Items[2], out.Items[3]
	if first.State != "admitted" || alias.State != "skipped" || second.State != "admitted" || failed.State != "failed" ||
		out.Items[4].State != "failed" || out.Items[4].Error != "conflict" || out.Items[4].OriginalOccurrenceID != "" {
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
		otherOccurrence.PublicationID == original.PublicationID || duplicate.Filename != "archived-name.wav" ||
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

func TestDuplicateOriginalDatesUseRetainedIntakeReportAfterRefresh(t *testing.T) {
	s, db := libraryFixture(t)
	ctx := context.Background()
	input := wavFixture(t)
	request := ImportRequest{Items: []Item{{Source: input}}}
	value, err := s.Execute(ctx, claimLibraryWork(t, db, "media.import", request))
	if err != nil || value.(ImportResult).Items[0].State != "admitted" {
		t.Fatalf("legacy admission: %+v %v", value, err)
	}
	entry, err := db.Library(ctx, value.(ImportResult).Items[0].MediaID)
	if err != nil {
		t.Fatal(err)
	}
	source := stagedOriginal{input: input, staged: input, filename: filepath.Base(input), digest: entry.Digest, size: entry.Size}
	publication, err := s.preserveOriginal(ctx, source)
	if err != nil {
		t.Fatal(err)
	}
	const embeddedLiteral = "2020:06:04 08:09:10"
	intake := captureBundle{SourceDigest: source.digest, SourceSize: source.size, Metadata: Metadata{
		CaptureState: "captured", Observations: []Observation{{Tag: "DateTimeOriginal", Raw: marshal(embeddedLiteral)}},
	}, Facts: Facts{FilesystemModified: "2021-01-01T00:00:00Z"}}
	reportID := contracts.ID()
	if err := s.publishBundle(ctx, reportID, intake, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	prior := catalog.OriginalOccurrence{ID: contracts.ID(), MediaID: entry.ID, PublicationID: publication.ID,
		Filename: source.filename, ReportPublicationIDs: marshal([]string{reportID}),
		Dates: marshal(s.dates(intake, Options{Timezone: "UTC", OriginatedOn: "2022-03-04"}, nil))}
	if _, err := s.skipAdmission(ctx, claimLibraryWork(t, db, "media.import", request), 0, entry, &prior, nil); err != nil {
		t.Fatal(err)
	}
	refresh := RefreshRequest{MediaID: entry.ID}
	refreshed, err := s.Refresh(ctx, claimLibraryWork(t, db, "media.refresh", refresh), refresh)
	if err != nil || bytes.Equal(refreshed.ReportPublicationIDs, prior.ReportPublicationIDs) || len(decodeDates(refreshed.Dates).Observations) == 0 {
		t.Fatal("refresh did not establish distinct current metadata authority", err)
	}
	alias := filepath.Join(t.TempDir(), "renamed.wav")
	data, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(alias, data, 0600); err != nil {
		t.Fatal(err)
	}
	modified := time.Date(2024, 2, 3, 4, 5, 6, 0, time.UTC)
	if err := os.Chtimes(alias, modified, modified); err != nil {
		t.Fatal(err)
	}
	s.legacyFixture = false
	request = ImportRequest{Items: []Item{{Source: alias, Options: Options{Timezone: "America/New_York", OriginatedOn: "2025-04-05"}}}}
	value, err = s.Execute(ctx, claimLibraryWork(t, db, "media.import", request))
	if err != nil {
		t.Fatal(err)
	}
	item := value.(ImportResult).Items[0]
	if item.State != "skipped" || item.OriginalPreservation != "verified" || item.MediaID != entry.ID {
		t.Fatalf("duplicate intake: %+v", item)
	}
	current, err := db.OriginalOccurrence(ctx, item.OriginalOccurrenceID)
	if err != nil || current.PublicationID != prior.PublicationID || !bytes.Equal(current.ReportPublicationIDs, prior.ReportPublicationIDs) {
		t.Fatal("duplicate did not reuse the original and its exact retained intake report", err)
	}
	dates := decodeDates(current.Dates)
	byBasis := map[string]Date{}
	for _, observed := range dates.Observations {
		byBasis[observed.Basis] = observed
	}
	embedded := byBasis["embedded-import-zone"]
	if embedded.Literal != embeddedLiteral || embedded.Zone != "America/New_York" || embedded.Resolved == nil || embedded.Resolved.ISO != "2020-06-04T12:09:10Z" {
		t.Fatalf("duplicate lost its intake embedded date or new timezone election: %+v", embedded)
	}
	if byBasis["filesystem-modified"].Literal != modified.Format(time.RFC3339Nano) || dates.Selected == nil || dates.Selected.Literal != "2025-04-05" {
		t.Fatalf("duplicate did not retain its own file time and owner selection: %+v", dates)
	}
	entryAfter, err := db.Library(ctx, entry.ID)
	if err != nil || entryAfter.Revision != refreshed.Revision || !bytes.Equal(entryAfter.Dates, refreshed.Dates) {
		t.Fatal("duplicate changed the current recording's dates", err)
	}
}

type changedOriginalStore struct {
	artifact.Store
	source      string
	publishedID string
}

func (s *changedOriginalStore) PublishImmutable(ctx context.Context, p catalog.Publication, source *os.File, checkpoint func(catalog.Publication) (catalog.Publication, error)) (catalog.Publication, error) {
	result, err := s.Store.PublishImmutable(ctx, p, source, checkpoint)
	if err != nil || p.Kind != originalSourceKind {
		return result, err
	}
	s.publishedID = result.ID
	data, err := os.ReadFile(s.source)
	if err != nil {
		return result, err
	}
	data[len(data)-1] ^= 1
	return result, os.WriteFile(s.source, data, 0600)
}

func TestNativeOriginalSourceRecheckFollowsPublication(t *testing.T) {
	s, db := libraryFixture(t)
	s.Tools = nativeTools(t)
	s.legacyFixture = false
	source := wavFixture(t)
	store := &changedOriginalStore{Store: s.Artifacts.Store, source: source}
	s.Artifacts.Store = store
	ctx := context.Background()
	request := ImportRequest{Items: []Item{{Source: source}}}
	value, err := s.Execute(ctx, claimLibraryWork(t, db, "media.import", request))
	if err != nil {
		t.Fatal(err)
	}
	result := value.(ImportResult).Items[0]
	if result.State != "failed" || result.Error != "conflict" || result.OriginalOccurrenceID != "" {
		t.Fatalf("changed source gained a preservation receipt %+v", result)
	}
	entries, err := db.Libraries(ctx)
	if err != nil || len(entries) != 0 {
		t.Fatal("changed input admitted a recording", err)
	}
	requireCandidateRetired(t, s, db, store.publishedID)
}

type rejectedDuplicateReceipt struct {
	catalog.Catalog
	originalID string
}

func (f *rejectedDuplicateReceipt) SkipAdmissionWithOriginal(_ context.Context, _ catalog.Work, _ int, _ json.RawMessage, original catalog.OriginalOccurrence) error {
	f.originalID = original.PublicationID
	return contracts.Fail("unavailable")
}

func TestNativeRejectedDuplicateRetiresNewOriginalOnly(t *testing.T) {
	s, db := libraryFixture(t)
	ctx := context.Background()
	input := wavFixture(t)
	request := ImportRequest{Items: []Item{{Source: input}}}
	result, err := s.Execute(ctx, claimLibraryWork(t, db, "media.import", request))
	if err != nil || result.(ImportResult).Items[0].State != "admitted" {
		t.Fatal("failed to admit legacy input", err)
	}
	mediaID := result.(ImportResult).Items[0].MediaID
	s.Tools = nativeTools(t)
	s.legacyFixture = false
	fault := &rejectedDuplicateReceipt{Catalog: db}
	s.Catalog = fault
	work := claimLibraryWork(t, db, "media.import", request)
	result, err = s.Execute(ctx, work)
	if err != nil || result.(ImportResult).Items[0].State != "failed" || fault.originalID == "" {
		t.Fatal("duplicate receipt failure not observed", result, err)
	}
	requireCandidateRetired(t, s, db, fault.originalID)
	s.Catalog = db
	result, err = s.Execute(ctx, work)
	if err != nil || result.(ImportResult).Items[0].State != "skipped" {
		t.Fatal("duplicate receipt could not retry", result, err)
	}
	occurrences, err := db.OriginalOccurrences(ctx, mediaID)
	if err != nil || len(occurrences) != 1 || occurrences[0].PublicationID == fault.originalID {
		t.Fatal("retry did not attach a new verified original", occurrences, err)
	}
	s.Catalog = fault
	result, err = s.Execute(ctx, claimLibraryWork(t, db, "media.import", request))
	if err != nil || result.(ImportResult).Items[0].State != "failed" || fault.originalID != occurrences[0].PublicationID {
		t.Fatal("shared duplicate receipt failure not observed", result, err)
	}
	if err := s.Artifacts.Verify(ctx, fault.originalID); err != nil {
		t.Fatal("existing occurrence lost its original", err)
	}
}
