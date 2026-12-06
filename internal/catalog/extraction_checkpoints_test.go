// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
)

func TestSQLiteExtractionCheckpoints(t *testing.T) {
	extractionCheckpointSuite(t, localStore(t, contracts.ID()))
}

func TestSQLiteExtractionCheckpointMigration(t *testing.T) {
	ctx := context.Background()
	id := contracts.ID()
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	previous, err := OpenSQLite(ctx, path, id)
	if err != nil {
		t.Fatal(err)
	}
	defer previous.Close()
	work := extractionTestClaim(t, previous, "evidence.extract", json.RawMessage(`{}`))
	preexistingRevision, err := previous.Revision(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = previous.db.ExecContext(ctx, "DROP TABLE extraction_chunk_checkpoint"); err != nil {
		t.Fatal(err)
	}
	if _, err = previous.db.ExecContext(ctx, "UPDATE catalog_schema SET version=13,digest=?", historicalV13Digest); err != nil {
		t.Fatal(err)
	}
	if _, err = previous.db.ExecContext(ctx, "UPDATE workspace SET schema_version=13"); err != nil {
		t.Fatal(err)
	}
	if err = previous.Close(); err != nil {
		t.Fatal(err)
	}
	current, err := OpenSQLite(ctx, path, id)
	if err != nil {
		t.Fatal(err)
	}
	defer current.Close()
	if revision, err := current.Revision(ctx); err != nil || revision != preexistingRevision {
		t.Fatal("migration altered the catalog revision", err)
	}
	if reopened, err := current.Work(ctx, work.ID); err != nil || reopened.Generation != work.Generation {
		t.Fatal("migration lost existing work", err)
	}
	if rows, err := current.ExtractionCheckpoints(ctx, work.ID); err != nil || len(rows) != 0 {
		t.Fatal("migration did not create an empty checkpoint table", err)
	}
}

func extractionCheckpointSuite(t *testing.T, store *Store) {
	ctx := context.Background()
	processing, _, recording := recordingFixture(t, store)
	body, err := os.ReadFile("../subtitles/testdata/source.cueson.json")
	if err != nil {
		t.Fatal(err)
	}
	var document bytes.Buffer
	if err = json.Compact(&document, body); err != nil {
		t.Fatal(err)
	}
	recording.State, recording.Document, recording.DocumentDigest = "ready", document.Bytes(), hash(document.Bytes())
	recording, err = store.CommitRecording(ctx, processing, 0, recording)
	if err != nil {
		t.Fatal(err)
	}
	assertion := evidence.Assertion{Subject: "speaker", Relation: "discusses", Object: "research", Polarity: "positive",
		Modality: "asserted", CueIDs: []string{"cue-000000"}}
	ownerAssertion := assertion
	ownerAssertion.SourceID, ownerAssertion.SourceText = "owner-record-1", "Owner-supplied assertion"
	ownerAssertions, _ := json.Marshal(evidence.Deduplicate([]evidence.Assertion{ownerAssertion}))
	generated, _ := json.Marshal(evidence.Deduplicate([]evidence.Assertion{assertion}))
	proposed := Extraction{ID: recording.ID, RecordingRevision: recording.Revision, DocumentDigest: recording.DocumentDigest,
		Assertions: ownerAssertions, Provenance: json.RawMessage(`{}`), Diagnostics: json.RawMessage(`[]`)}
	ownerImport := extractionTestClaim(t, store, "evidence.import", json.RawMessage(`{}`))
	incumbent, err := store.CommitImportedExtraction(ctx, ownerImport, proposed, 0)
	if err != nil {
		t.Fatal(err)
	}
	firstDigest, secondDigest := hash([]byte("first chunk")), hash([]byte("second chunk"))
	plan := hash([]byte("example plan"))
	options, err := evidence.Normalize(evidence.Config{Adapter: evidence.OpenAIResponses, CredentialID: contracts.ID(), Model: "fixture-model", MaxCalls: 3})
	if err != nil {
		t.Fatal(err)
	}
	frozen, err := json.Marshal(map[string]any{
		"media_id": recording.ID, "input": map[string]any{
			"expected_revision": recording.Revision, "document_digest": recording.DocumentDigest, "configuration": options,
		},
		"hosted": map[string]any{"expected_extraction_revision": incumbent.Revision, "plan_digest": plan, "total_chunks": 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	claim := extractionTestClaim(t, store, "evidence.extract", frozen)
	reserved, err := store.ReserveExtractionChunk(ctx, claim, plan, firstDigest, 0, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.ReserveExtractionChunk(ctx, claim, plan, firstDigest, 0, 2, 3)
	requireCheckpointError(t, err, "conflict")
	inputTokens, outputTokens := int64(21), int64(7)
	first, err := store.CompleteExtractionChunk(ctx, claim, reserved, generated, &inputTokens, &outputTokens)
	if err != nil {
		t.Fatal(err)
	}
	same, err := store.CompleteExtractionChunk(ctx, claim, reserved, generated, &inputTokens, &outputTokens)
	if err != nil || same.Attempts != 1 {
		t.Fatal("completion was not idempotent", err)
	}
	_, err = store.ReserveExtractionChunk(ctx, claim, plan, secondDigest, 0, 2, 3)
	requireCheckpointError(t, err, "conflict")
	ambiguous, err := store.ReserveExtractionChunk(ctx, claim, plan, secondDigest, 1, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	proposed.Assertions = generated
	_, err = store.CommitCheckpointedExtraction(ctx, claim, proposed, incumbent.Revision, plan, 2)
	requireCheckpointError(t, err, "conflict")
	if got, err := store.Extraction(ctx, recording.ID); err != nil || got.Revision != incumbent.Revision {
		t.Fatal("partial work replaced the accepted extraction", err)
	}
	snapshot, err := store.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tampered := snapshot
	tampered.Records.ExtractionCheckpoints = []ExtractionChunkCheckpoint{first}
	tampered.Digest, _ = tampered.digest()
	if err = localStore(t, store.workspace).Restore(ctx, tampered); err == nil {
		t.Fatal("restore accepted a dropped request reservation")
	}
	restored := localStore(t, store.workspace)
	published, err := v14ExtractionSnapshot(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	if err = restored.Restore(ctx, published); err != nil {
		t.Fatal(err)
	}
	_, err = restored.CompleteExtractionChunk(ctx, claim, ambiguous, json.RawMessage("[]"), nil, nil)
	requireCheckpointError(t, err, "conflict")
	budget := localStore(t, store.workspace)
	if err = budget.Restore(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	budgetClaim := reclaimExtractionTestClaim(t, budget, claim.ID)
	if _, err = budget.ReserveExtractionChunk(ctx, budgetClaim, plan, secondDigest, 1, 2, 3); err != nil {
		t.Fatal(err)
	}
	if _, err = budget.CancelWork(ctx, contracts.ID(), claim.ID); err != nil {
		t.Fatal(err)
	}
	budgetClaim = retryExtractionTestClaim(t, budget, claim.ID)
	_, err = budget.ReserveExtractionChunk(ctx, budgetClaim, plan, secondDigest, 1, 2, 3)
	requireCheckpointError(t, err, "input_limit")
	testExtractionBudgetPreservesRemainingSlots(t, budget, frozen, plan, firstDigest)
	testExtractionFindingsLimit(t, budget, frozen, plan, firstDigest, secondDigest, assertion)

	// Exercise both the writer's backend and the restored local catalog.
	_, err = store.CancelWork(ctx, contracts.ID(), claim.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, fixture := range []*Store{store, restored} {
		var newClaim Work
		if fixture == store {
			newClaim = retryExtractionTestClaim(t, fixture, claim.ID)
		} else {
			newClaim = reclaimExtractionTestClaim(t, fixture, claim.ID)
		}
		reused, err := fixture.ReserveExtractionChunk(ctx, newClaim, plan, firstDigest, 0, 2, 3)
		if err != nil || reused.State != "accepted" || reused.Attempts != 1 {
			t.Fatal("accepted chunk not reused", err)
		}
		retried, err := fixture.ReserveExtractionChunk(ctx, newClaim, plan, secondDigest, 1, 2, 3)
		if err != nil || retried.Attempts != 2 || retried.Generation != newClaim.Generation {
			t.Fatal("ambiguous request not counted across attempts", err)
		}
		_, err = fixture.CompleteExtractionChunk(ctx, claim, ambiguous, json.RawMessage("[]"), nil, nil)
		requireCheckpointError(t, err, "conflict")
		if _, err = fixture.CompleteExtractionChunk(ctx, newClaim, retried, json.RawMessage("[]"), nil, nil); err != nil {
			t.Fatal(err)
		}
		wrong := proposed
		wrong.Assertions = json.RawMessage("[]")
		_, err = fixture.CommitCheckpointedExtraction(ctx, newClaim, wrong, incumbent.Revision, plan, 2)
		requireCheckpointError(t, err, "conflict")
		saved, err := fixture.CommitCheckpointedExtraction(ctx, newClaim, proposed, incumbent.Revision, plan, 2)
		if err != nil || !strings.Contains(string(saved.Assertions), ownerAssertion.SourceID) {
			t.Fatal("complete result lost the owner import", err)
		}
		replayed, err := fixture.CommitCheckpointedExtraction(ctx, newClaim, proposed, incumbent.Revision, plan, 2)
		if err != nil || replayed.Revision != saved.Revision {
			t.Fatal("publication was not idempotent", err)
		}
		checkpointRows, err := fixture.ExtractionCheckpoints(ctx, newClaim.ID)
		if err != nil || len(checkpointRows) != 0 {
			t.Fatal("published result retained staging rows", err)
		}
		receiptRaw, ok, err := fixture.AcceptedExtractionWork(ctx, newClaim.ID, recording.ID)
		var receipt struct {
			Revision int64              `json:"revision"`
			Count    int                `json:"assertion_count"`
			Progress ExtractionProgress `json:"hosted_progress"`
		}
		if err != nil || !ok || json.Unmarshal(receiptRaw, &receipt) != nil || receipt.Revision != saved.Revision ||
			receipt.Count != 2 || receipt.Progress.ProviderRequests != 3 || receipt.Progress.AcceptedChunks != 2 ||
			receipt.Progress.UsageChunks != 1 || receipt.Progress.InputTokens == nil || *receipt.Progress.InputTokens != inputTokens ||
			strings.Contains(string(receiptRaw), ownerAssertion.SourceText) {
			t.Fatal("wrong durable acceptance receipt", string(receiptRaw), err)
		}
		finalSnapshot, err := fixture.Export(ctx)
		if err != nil {
			t.Fatal(err)
		}
		publishedFinal, err := v14ExtractionSnapshot(finalSnapshot)
		if err != nil {
			t.Fatal(err)
		}
		if err = localStore(t, store.workspace).Restore(ctx, publishedFinal); err != nil {
			t.Fatal("accepted extraction restore", err)
		}
	}

	stale := extractionTestClaim(t, store, "evidence.extract", frozen)
	_, err = store.ReserveExtractionChunk(ctx, stale, plan, firstDigest, 0, 2, 3)
	requireCheckpointError(t, err, "conflict")
	testExtractionChangedRecording(t, store, recording, frozen, plan, firstDigest)
}

func v14ExtractionSnapshot(snapshot Snapshot) (Snapshot, error) {
	snapshot.CatalogSchema = 14
	snapshot.Version = "1.6.0"
	var err error
	snapshot.Digest, err = snapshot.digest()
	if err != nil {
		return Snapshot{}, err
	}
	raw, err := json.Marshal(snapshot)
	if err != nil {
		return Snapshot{}, err
	}
	return ReadSnapshot(raw)
}

func testExtractionChangedRecording(t *testing.T, store *Store, recording Recording, frozen json.RawMessage, plan, chunkDigest string) {
	t.Helper()
	ctx := context.Background()
	current, err := store.Extraction(ctx, recording.ID)
	if err != nil {
		t.Fatal(err)
	}
	var election extractionCheckpointElection
	if err = strict(frozen, &election); err != nil {
		t.Fatal(err)
	}
	election.Hosted.PriorRevision = current.Revision
	payload, err := json.Marshal(election)
	if err != nil {
		t.Fatal(err)
	}
	work := extractionTestClaim(t, store, "evidence.extract", payload)
	reserved, err := store.ReserveExtractionChunk(ctx, work, plan, chunkDigest, 0, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	replacement := extractionTestClaim(t, store, "recording.process", json.RawMessage(`{"media_id":"fixture"}`))
	recording.State, recording.Document, recording.DocumentDigest = "no-timed-subtitles", json.RawMessage("null"), ""
	if _, err = store.CommitRecording(ctx, replacement, recording.Revision, recording); err != nil {
		t.Fatal(err)
	}
	_, err = store.CompleteExtractionChunk(ctx, work, reserved, json.RawMessage("[]"), nil, nil)
	requireCheckpointError(t, err, "conflict")
	_, err = store.Extraction(ctx, recording.ID)
	requireCheckpointError(t, err, "not_found")
	if _, accepted, err := store.AcceptedExtractionWork(ctx, work.ID, recording.ID); err != nil || accepted {
		t.Fatal("replaced transcript admitted old hosted findings", err)
	}
}

func testExtractionBudgetPreservesRemainingSlots(t *testing.T, store *Store, frozen json.RawMessage, plan, chunk string) {
	t.Helper()
	ctx := context.Background()
	var election extractionCheckpointElection
	if err := strict(frozen, &election); err != nil {
		t.Fatal(err)
	}
	election.Input.Configuration.MaxCalls = 2
	payload, err := json.Marshal(election)
	if err != nil {
		t.Fatal(err)
	}
	work := extractionTestClaim(t, store, "evidence.extract", payload)
	if _, err = store.ReserveExtractionChunk(ctx, work, plan, chunk, 0, 2, 2); err != nil {
		t.Fatal(err)
	}
	if _, err = store.CancelWork(ctx, contracts.ID(), work.ID); err != nil {
		t.Fatal(err)
	}
	work = retryExtractionTestClaim(t, store, work.ID)
	_, err = store.ReserveExtractionChunk(ctx, work, plan, chunk, 0, 2, 2)
	requireCheckpointError(t, err, "input_limit")
}

func testExtractionFindingsLimit(t *testing.T, store *Store, frozen json.RawMessage, plan, firstDigest, secondDigest string, assertion evidence.Assertion) {
	t.Helper()
	ctx := context.Background()
	work := extractionTestClaim(t, store, "evidence.extract", frozen)
	parts := make([]evidence.Assertion, 78)
	assertion.Object = strings.Repeat("x", 3500)
	for i := range parts {
		parts[i] = assertion
	}
	body, err := json.Marshal(parts)
	if err != nil || len(body) <= maxCheckpointBodyBytes/2 || len(body) > maxCheckpointBodyBytes {
		t.Fatal("aggregate limit fixture", err)
	}
	first, err := store.ReserveExtractionChunk(ctx, work, plan, firstDigest, 0, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = store.CompleteExtractionChunk(ctx, work, first, body, nil, nil); err != nil {
		t.Fatal(err)
	}
	second, err := store.ReserveExtractionChunk(ctx, work, plan, secondDigest, 1, 2, 3)
	if err != nil {
		t.Fatal(err)
	}
	limited, err := store.CompleteExtractionChunk(ctx, work, second, body, nil, nil)
	requireCheckpointError(t, err, "output_limit")
	if contracts.SafeError(err).Reason != "hosted_findings_limit" {
		t.Fatal("local findings limit reason missing", err)
	}
	if limited.State != "limited" || limited.BodyBytes != 0 {
		t.Fatal("aggregate overflow stored the response body")
	}
	snapshot, err := store.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	restored := localStore(t, store.workspace)
	if err = restored.Restore(ctx, snapshot); err != nil {
		t.Fatal(err)
	}
	work = reclaimExtractionTestClaim(t, restored, work.ID)
	_, err = restored.ReserveExtractionChunk(ctx, work, plan, secondDigest, 1, 2, 3)
	requireCheckpointError(t, err, "output_limit")
	if contracts.SafeError(err).Reason != "hosted_findings_limit" {
		t.Fatal("restored findings limit reason missing", err)
	}
}

func extractionTestClaim(t *testing.T, store *Store, kind string, payload json.RawMessage) Work {
	t.Helper()
	ctx := context.Background()
	work, err := store.EnqueueWork(ctx, contracts.ID(), kind, payload)
	if err != nil {
		t.Fatal(err)
	}
	work, err = store.ClaimWork(ctx, work.ID, contracts.ID(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return work
}

func retryExtractionTestClaim(t *testing.T, store *Store, workID string) Work {
	t.Helper()
	ctx := context.Background()
	if _, err := store.RetryWork(ctx, contracts.ID(), workID); err != nil {
		t.Fatal(err)
	}
	return reclaimExtractionTestClaim(t, store, workID)
}

func reclaimExtractionTestClaim(t *testing.T, store *Store, workID string) Work {
	t.Helper()
	ctx := context.Background()
	work, err := store.ClaimWork(ctx, workID, contracts.ID(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return work
}

func requireCheckpointError(t *testing.T, err error, code string) {
	t.Helper()
	if err == nil || contracts.SafeError(err).Code != code {
		t.Fatalf("wanted %s, got %v", code, err)
	}
}
