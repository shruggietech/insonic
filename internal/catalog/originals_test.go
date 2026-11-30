// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/workspace"
)

func TestRetainedOriginalOccurrences(t *testing.T) {
	originalOccurrencesSuite(t, localStore(t, contracts.ID()), func(id string) *Store { return localStore(t, id) })
}

func TestSchema12BeforeRetainedOriginals(t *testing.T) {
	ctx := context.Background()
	s := localStore(t, contracts.ID())
	claim, entry := entryFixture(t, s)
	current, err := s.CommitLibrary(ctx, claim, entry)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := s.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	snapshot.CatalogSchema = 12
	snapshot.Digest, _ = snapshot.digest()
	if err = localStore(t, s.workspace).Restore(ctx, snapshot); err != nil {
		t.Fatal("read schema-12 snapshot", err)
	}
	for _, query := range []string{"DROP TABLE original_occurrence", "DROP INDEX artifact_original_digest", "UPDATE workspace SET schema_version=12"} {
		if _, err = s.db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.db.ExecContext(ctx, "UPDATE catalog_schema SET version=12,digest=?", historicalV12Digest); err != nil {
		t.Fatal(err)
	}
	if err = s.migrate(ctx); err != nil {
		t.Fatal("migrate schema-12 catalog", err)
	}
	if after, err := s.Library(ctx, entry.ID); err != nil || after.Revision != current.Revision || after.Digest != current.Digest {
		t.Fatal("historical media changed during migration", after, err)
	}
	if occurrences, err := s.OriginalOccurrences(ctx, entry.ID); err != nil || len(occurrences) != 0 {
		t.Fatal("migration invented retained originals", occurrences, err)
	}
}

func originalOccurrencesSuite(t *testing.T, s *Store, newStore func(string) *Store) {
	t.Helper()
	ctx := context.Background()
	profile := Profile{ID: contracts.ID(), Revision: 1, Role: "storage", Adapter: "filesystem", Version: contracts.Version, Configuration: json.RawMessage(`{"root":"artifacts"}`)}
	if _, err := s.Commit(ctx, Mutation{OperationID: contracts.ID(), Records: Records{Profiles: []Profile{profile}}}); err != nil {
		t.Fatal(err)
	}
	publish := func(kind, contents string) Publication {
		t.Helper()
		p := Publication{ID: contracts.ID(), ArtifactID: contracts.ID(), LocationID: contracts.ID(), ProfileID: profile.ID,
			ProfileRevision: profile.Revision, Digest: hash([]byte(contents)), Size: int64(len(contents)), Kind: kind,
			Key: "objects/" + contracts.ID(), Owner: contracts.ID()}
		p, err := s.BeginPublication(ctx, p, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		p.Verification = "sha256-readback"
		p, err = s.AdmitPublication(ctx, p)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	claim, entry := entryFixture(t, s)
	original := publish("original-source", "exact original")
	canonical := publish("canonical-audio", "canonical audio")
	initialReport := publish("media-metadata-report", "initial report")
	duplicateReport := publish("media-metadata-report", "duplicate report")
	entry.Mode, entry.SourceLocator = "copy", ""
	entry.AssetID, entry.Digest, entry.Size, entry.OriginalPublicationID = canonical.ArtifactID, canonical.Digest, canonical.Size, &canonical.ID
	entry.Facts, _ = json.Marshal(map[string]any{"canonical": map[string]any{"source_digest": original.Digest, "source_size": original.Size}})
	entry.ReportPublicationIDs = publicationList(&initialReport.ID)
	occurrence := OriginalOccurrence{ID: contracts.ID(), MediaID: entry.ID, PublicationID: original.ID,
		Filename: "first recording.wav", ReportPublicationIDs: entry.ReportPublicationIDs, Dates: json.RawMessage(`{"selected":null}`)}
	wrong := occurrence
	wrong.PublicationID = canonical.ID
	if _, _, err := s.CommitElectedAdmission(ctx, claim, 0, 0, entry, nil, AdmissionElection{Original: &wrong}); err == nil {
		t.Fatal("accepted canonical audio as the retained input")
	}
	current, _, err := s.CommitElectedAdmission(ctx, claim, 0, 0, entry, nil, AdmissionElection{Original: &occurrence})
	if err != nil {
		t.Fatal(err)
	}
	duplicate := occurrence
	duplicate.ID, duplicate.Filename = contracts.ID(), "renamed recording.wav"
	duplicate.ReportPublicationIDs = publicationList(&duplicateReport.ID)
	result, _ := json.Marshal(map[string]string{"state": "skipped", "media_id": entry.ID})
	for range 2 {
		if err := s.SkipAdmissionWithOriginal(ctx, claim, 1, result, duplicate); err != nil {
			t.Fatal("duplicate or receipt replay", err)
		}
	}
	if unchanged, err := s.Library(ctx, entry.ID); err != nil || unchanged.Revision != current.Revision {
		t.Fatal("duplicate changed current authority", unchanged.Revision, err)
	}
	entries, err := s.OriginalOccurrences(ctx, entry.ID)
	if err != nil || len(entries) != 2 || entries[0].PublicationID != original.ID || entries[1].PublicationID != original.ID {
		t.Fatal("occurrence readback", entries, err)
	}
	if p, found, err := s.FindRetainedOriginal(ctx, profile.ID, profile.Revision, original.Digest, original.Size); err != nil || !found || p.ID != original.ID {
		t.Fatal("scoped original lookup", p.ID, found, err)
	}
	if _, found, err := s.FindRetainedOriginal(ctx, profile.ID, profile.Revision+1, original.Digest, original.Size); err != nil || found {
		t.Fatal("deduplicated across profile revisions", found, err)
	}
	for _, p := range []Publication{original, initialReport, duplicateReport} {
		if _, err := s.ClaimRetirement(ctx, p.ID, contracts.ID(), 0, time.Minute); !errors.Is(err, ErrRetirementDeferred) {
			t.Fatal("retained input or report could retire", p.ID, err)
		}
	}
	replacementReport := publish("media-metadata-report", "new current report")
	current.ReportPublicationIDs = publicationList(&replacementReport.ID)
	if _, err := s.UpdateLibrary(ctx, contracts.ID(), current.Revision, current); err != nil {
		t.Fatal(err)
	}
	if cleanups, err := s.Cleanups(ctx); err != nil || len(cleanups) != 0 {
		t.Fatal("queued a retained intake report for retirement", cleanups, err)
	}
	snapshot, err := s.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	objects, err := BackupPublications(snapshot)
	if err != nil || len(objects) != 5 {
		t.Fatal("backup omitted retained input or evidence", len(objects), err)
	}
	restored := newStore(s.workspace)
	if err = restored.Restore(ctx, snapshot); err != nil {
		t.Fatal("restore original occurrences", err)
	}
	if got, err := restored.OriginalOccurrence(ctx, duplicate.ID); err != nil || got.Filename != duplicate.Filename || got.PublicationID != original.ID {
		t.Fatal("restore occurrence readback", got, err)
	}
	destination, err := workspace.Init(t.TempDir(), "Restored originals")
	if err != nil {
		t.Fatal(err)
	}
	destination.Config.WorkspaceID = s.workspace
	storage := destination.Config.Profiles.Storage
	for i := range objects {
		objects[i].ProfileID = storage.ID
		objects[i].ProfileRevision = storage.Revision
		objects[i].Key = "objects/restored/" + objects[i].ID
	}
	portable := newStore(s.workspace)
	if err = portable.RestorePortable(ctx, snapshot, destination, objects, false); err != nil {
		t.Fatal("restore into a new storage bin", err)
	}
	if p, found, err := portable.FindRetainedOriginal(ctx, storage.ID, storage.Revision, original.Digest, original.Size); err != nil || !found || p.ID != original.ID {
		t.Fatal("restored original did not resolve at its relocated storage bin", p.ID, found, err)
	}
	if _, found, err := portable.FindRetainedOriginal(ctx, profile.ID, profile.Revision, original.Digest, original.Size); err != nil || found {
		t.Fatal("restored original still resolves at its old storage bin", found, err)
	}
	snapshot.Records.OriginalOccurrences[0].Filename = "unproved.wav"
	snapshot.Digest, _ = snapshot.digest()
	if err = newStore(s.workspace).Restore(ctx, snapshot); err == nil {
		t.Fatal("restored changed occurrence without an admission proof")
	}
}
