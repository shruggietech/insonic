// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"sort"
	"strconv"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
)

const (
	extractionCheckpointProofs = "extraction_checkpoint_proofs"
	maxCheckpointBodyBytes     = 512 << 10
	maxCheckpointTokens        = 1<<31 - 1
)

// ExtractionChunkCheckpoint records one immutable chunk and the requests
// reserved for it, including requests whose outcome could not be recovered.
type ExtractionChunkCheckpoint struct {
	ID           string          `json:"id"`
	WorkID       string          `json:"work_id"`
	MediaID      string          `json:"media_id"`
	PlanDigest   string          `json:"plan_digest"`
	ChunkDigest  string          `json:"chunk_digest"`
	Index        int64           `json:"chunk_index"`
	Total        int64           `json:"chunk_total"`
	MaxCalls     int64           `json:"max_calls"`
	Attempts     int64           `json:"attempts"`
	Generation   int64           `json:"generation"`
	State        string          `json:"state"`
	BodyBytes    int64           `json:"body_bytes"`
	Assertions   json.RawMessage `json:"assertions"`
	InputTokens  *int64          `json:"input_tokens,omitempty"`
	OutputTokens *int64          `json:"output_tokens,omitempty"`
}

type extractionCheckpointElection struct {
	MediaID string `json:"media_id"`
	Input   struct {
		Revision      int64           `json:"expected_revision"`
		Digest        string          `json:"document_digest"`
		Configuration evidence.Config `json:"configuration"`
	} `json:"input"`
	Hosted *struct {
		PriorRevision int64  `json:"expected_extraction_revision"`
		PlanDigest    string `json:"plan_digest"`
		Total         int64  `json:"total_chunks"`
	} `json:"hosted"`
}

func checkpointElection(w Work) (v extractionCheckpointElection, err error) {
	if w.Kind != "evidence.extract" || strict(w.Payload, &v) != nil || v.Hosted == nil ||
		!contracts.ValidID(v.MediaID) || v.Input.Revision <= 0 || !digestPattern.MatchString(v.Input.Digest) ||
		v.Hosted.PriorRevision < 0 || !digestPattern.MatchString(v.Hosted.PlanDigest) ||
		v.Hosted.Total < 1 || v.Hosted.Total > int64(v.Input.Configuration.MaxCalls) {
		return v, contracts.Fail("invalid_request")
	}
	configuration, err := evidence.Normalize(v.Input.Configuration)
	if err != nil || configuration.Adapter != evidence.OpenAIResponses || configuration != v.Input.Configuration {
		return v, contracts.Fail("invalid_request")
	}
	return v, nil
}

func (v extractionCheckpointElection) matches(c ExtractionChunkCheckpoint) bool {
	return v.MediaID == c.MediaID && v.Hosted.PlanDigest == c.PlanDigest &&
		v.Hosted.Total == c.Total && int64(v.Input.Configuration.MaxCalls) == c.MaxCalls
}

func extractionCheckpointID(workID string, index int64) string {
	return operationID("extraction-chunk", workID, strconv.FormatInt(index, 10))
}

func validExtractionCheckpoint(c ExtractionChunkCheckpoint) bool {
	if !contracts.ValidID(c.WorkID) || !contracts.ValidID(c.MediaID) ||
		c.ID != extractionCheckpointID(c.WorkID, c.Index) || !digestPattern.MatchString(c.PlanDigest) ||
		!digestPattern.MatchString(c.ChunkDigest) || c.Index < 0 || c.Index >= c.Total ||
		c.Total > c.MaxCalls || c.MaxCalls > evidence.MaximumHostedCalls ||
		c.Attempts < 1 || c.Attempts > c.MaxCalls || c.Generation < c.Attempts {
		return false
	}
	if c.State == "reserved" || c.State == "limited" {
		return c.BodyBytes == 0 && bytes.Equal(c.Assertions, []byte("null")) && c.InputTokens == nil && c.OutputTokens == nil
	}
	if c.State != "accepted" || c.BodyBytes != int64(len(c.Assertions)) || c.BodyBytes > maxCheckpointBodyBytes ||
		!validCheckpointUsage(c.InputTokens, c.OutputTokens) {
		return false
	}
	_, err := checkpointAssertions(c.Assertions)
	return err == nil
}

func validCheckpointUsage(inputTokens, outputTokens *int64) bool {
	if inputTokens == nil || outputTokens == nil {
		return inputTokens == nil && outputTokens == nil
	}
	return *inputTokens >= 0 && *inputTokens <= maxCheckpointTokens &&
		*outputTokens >= 0 && *outputTokens <= maxCheckpointTokens
}

func checkpointAssertions(raw json.RawMessage) ([]evidence.Assertion, error) {
	var assertions []evidence.Assertion
	if len(raw) > maxCheckpointBodyBytes {
		return nil, contracts.Fail("output_limit")
	}
	if strict(raw, &assertions) != nil || assertions == nil {
		return nil, contracts.Fail("invalid_request")
	}
	for _, assertion := range assertions {
		if assertion.SourceID != "" || assertion.SourceText != "" || assertion.SourceModality != "" {
			return nil, contracts.Fail("invalid_request")
		}
	}
	return assertions, nil
}

func (s *Store) checkpointSourceCurrent(ctx context.Context, tx *sql.Tx, v extractionCheckpointElection) error {
	var revision int64
	var digest string
	err := s.row(ctx, tx, "SELECT revision,document_digest FROM current_recording WHERE workspace_id=? AND id=?",
		s.workspace, v.MediaID).Scan(&revision, &digest)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if revision != v.Input.Revision || digest != v.Input.Digest {
		return contracts.Fail("conflict")
	}
	err = s.row(ctx, tx, "SELECT COALESCE(MAX(revision),0) FROM current_extraction WHERE workspace_id=? AND id=?",
		s.workspace, v.MediaID).Scan(&revision)
	if err != nil {
		return err
	}
	if revision != v.Hosted.PriorRevision {
		return contracts.Fail("conflict")
	}
	return nil
}

func (s *Store) ExtractionCheckpoints(ctx context.Context, workID string) ([]ExtractionChunkCheckpoint, error) {
	if !contracts.ValidID(workID) {
		return nil, contracts.Fail("invalid_request")
	}
	rows, err := s.extractionCheckpointRows(ctx, s.db, workID)
	return rows, sanitize(err)
}

func (s *Store) extractionCheckpointRows(ctx context.Context, reader recordReader, workID string) ([]ExtractionChunkCheckpoint, error) {
	records, err := s.readRecords(ctx, reader, "ExtractionCheckpoints", "work_id", workID)
	if err != nil {
		return nil, err
	}
	rows := records.ExtractionCheckpoints
	sort.Slice(rows, func(i, j int) bool { return rows[i].Index < rows[j].Index })
	return rows, nil
}

func (s *Store) ReserveExtractionChunk(ctx context.Context, claim Work, planDigest, chunkDigest string, index, total, maxCalls int) (ExtractionChunkCheckpoint, error) {
	var out ExtractionChunkCheckpoint
	if !digestPattern.MatchString(planDigest) || !digestPattern.MatchString(chunkDigest) ||
		index < 0 || index >= total || total > maxCalls || maxCalls > evidence.MaximumHostedCalls {
		return out, contracts.Fail("invalid_request")
	}
	id := extractionCheckpointID(claim.ID, int64(index))
	err := s.write(ctx, func(tx *sql.Tx, rev int64) error {
		w, err := s.workAuthority(ctx, tx, claim)
		if err != nil {
			return err
		}
		v, err := checkpointElection(w)
		if err != nil {
			return err
		}
		next := ExtractionChunkCheckpoint{
			ID: id, WorkID: w.ID, MediaID: v.MediaID, PlanDigest: planDigest, ChunkDigest: chunkDigest,
			Index: int64(index), Total: int64(total), MaxCalls: int64(maxCalls), Attempts: 1,
			Generation: w.Generation, State: "reserved", Assertions: json.RawMessage("null"),
		}
		if !v.matches(next) {
			return contracts.Fail("conflict")
		}
		if err = s.checkpointSourceCurrent(ctx, tx, v); err != nil {
			return err
		}
		var attempts, accepted, limited int64
		err = s.row(ctx, tx, `SELECT COALESCE(SUM(attempts),0), COALESCE(SUM(CASE WHEN state='accepted' THEN 1 ELSE 0 END),0),
			COALESCE(MAX(CASE WHEN state='limited' THEN 1 ELSE 0 END),0)
			FROM extraction_chunk_checkpoint WHERE workspace_id=? AND work_id=?`, s.workspace, w.ID).Scan(&attempts, &accepted, &limited)
		if err != nil {
			return err
		}
		if limited != 0 {
			return contracts.Condition("output_limit", "hosted_findings_limit")
		}
		var prior ExtractionChunkCheckpoint
		err = s.domainTx(ctx, tx, "ExtractionCheckpoints", id, &prior)
		switch {
		case err == nil:
			if !v.matches(prior) || prior.ChunkDigest != next.ChunkDigest || prior.Generation > w.Generation {
				return contracts.Fail("conflict")
			}
			if prior.State == "accepted" {
				out = prior
				return nil
			}
			if prior.Generation == w.Generation {
				return contracts.Fail("conflict")
			}
			next.Attempts = prior.Attempts + 1
		case err != sql.ErrNoRows:
			return err
		}
		if attempts+next.Total-accepted > next.MaxCalls {
			return contracts.Fail("input_limit")
		}
		out = next
		return s.recordExtractionCheckpoint(ctx, tx, next, rev)
	})
	return out, err
}

func (s *Store) CompleteExtractionChunk(ctx context.Context, claim Work, reserved ExtractionChunkCheckpoint, raw json.RawMessage, inputTokens, outputTokens *int64) (ExtractionChunkCheckpoint, error) {
	var out ExtractionChunkCheckpoint
	if reserved.WorkID != claim.ID || reserved.Generation != claim.Generation || reserved.State != "reserved" ||
		!validExtractionCheckpoint(reserved) || !validCheckpointUsage(inputTokens, outputTokens) {
		return out, contracts.Fail("invalid_request")
	}
	var body json.RawMessage
	if len(raw) <= maxCheckpointBodyBytes {
		items, err := checkpointAssertions(raw)
		if err != nil {
			return out, err
		}
		body, err = json.Marshal(items)
		if err != nil {
			return out, err
		}
	}
	next := reserved
	next.State, next.Assertions, next.BodyBytes = "accepted", body, int64(len(body))
	next.InputTokens, next.OutputTokens = inputTokens, outputTokens
	err := s.write(ctx, func(tx *sql.Tx, rev int64) error {
		w, err := s.workAuthority(ctx, tx, claim)
		if err != nil {
			return err
		}
		v, err := checkpointElection(w)
		if err != nil {
			return err
		}
		if !v.matches(next) {
			return contracts.Fail("conflict")
		}
		if err = s.checkpointSourceCurrent(ctx, tx, v); err != nil {
			return err
		}
		var prior ExtractionChunkCheckpoint
		if err = s.domainTx(ctx, tx, "ExtractionCheckpoints", next.ID, &prior); err != nil {
			return err
		}
		if !v.matches(prior) || prior.ChunkDigest != next.ChunkDigest || prior.Attempts != next.Attempts || prior.Generation != next.Generation {
			return contracts.Fail("conflict")
		}
		if prior.State == "limited" {
			out = prior
			return nil
		}
		if prior.State == "accepted" {
			priorProof, _ := intent(prior)
			nextProof, _ := intent(next)
			if priorProof != nextProof {
				return contracts.Fail("conflict")
			}
			out = prior
			return nil
		}
		var bytes int64
		err = s.row(ctx, tx, "SELECT COALESCE(SUM(body_bytes),0) FROM extraction_chunk_checkpoint WHERE workspace_id=? AND work_id=?",
			s.workspace, w.ID).Scan(&bytes)
		if err != nil {
			return err
		}
		if body == nil || bytes+next.BodyBytes > maxCheckpointBodyBytes {
			limited := reserved
			limited.State = "limited"
			out = limited
			return s.recordExtractionCheckpoint(ctx, tx, limited, rev)
		}
		out = next
		return s.recordExtractionCheckpoint(ctx, tx, next, rev)
	})
	if err == nil && out.State == "limited" {
		err = contracts.Condition("output_limit", "hosted_findings_limit")
	}
	return out, err
}

func (s *Store) recordExtractionCheckpoint(ctx context.Context, tx *sql.Tx, c ExtractionChunkCheckpoint, rev int64) error {
	if !validExtractionCheckpoint(c) {
		return contracts.Fail("invalid_request")
	}
	if err := s.putDomain(ctx, tx, "ExtractionCheckpoints", c); err != nil {
		return err
	}
	proof, err := intent(c)
	if err != nil {
		return err
	}
	op := operationID(c.ID, c.State, strconv.FormatInt(c.Attempts, 10))
	_, err = s.accept(ctx, tx, op, proof, rev, map[string]any{
		"extraction_checkpoint_work": c.WorkID, extractionCheckpointProofs: map[string]string{c.ID: proof},
	})
	return err
}

type ExtractionProgress struct {
	PlanDigest       string `json:"plan_digest"`
	Adapter          string `json:"adapter"`
	Model            string `json:"model"`
	TotalChunks      int64  `json:"total_chunks"`
	AcceptedChunks   int64  `json:"accepted_chunks"`
	ProviderRequests int64  `json:"provider_requests"`
	MaxCalls         int    `json:"max_calls"`
	MaxChunkBytes    int    `json:"max_chunk_bytes"`
	MaxResponseBytes int    `json:"max_response_bytes"`
	MaxOutputTokens  int    `json:"max_output_tokens"`
	TimeoutMS        int    `json:"timeout_ms"`
	UsageChunks      int64  `json:"usage_chunks"`
	InputTokens      *int64 `json:"input_tokens,omitempty"`
	OutputTokens     *int64 `json:"output_tokens,omitempty"`
}

// CommitCheckpointedExtraction publishes the result and retires staging in
// one transaction. An interrupted job leaves the preceding result visible.
func (s *Store) CommitCheckpointedExtraction(ctx context.Context, claim Work, proposed Extraction, expectedPrior int64, planDigest string, total int) (Extraction, error) {
	var saved Extraction
	proposed.Revision = 0
	digest, err := intent([]any{proposed, expectedPrior, planDigest, total})
	if err != nil {
		return saved, err
	}
	op := operationID("extraction-current", claim.ID, proposed.ID)
	err = s.write(ctx, func(tx *sql.Tx, rev int64) error {
		w, err := s.workAuthority(ctx, tx, claim)
		if err != nil {
			return err
		}
		v, err := checkpointElection(w)
		if err != nil {
			return err
		}
		if v.MediaID != proposed.ID || v.Input.Revision != proposed.RecordingRevision || v.Input.Digest != proposed.DocumentDigest ||
			v.Hosted.PriorRevision != expectedPrior || v.Hosted.PlanDigest != planDigest || v.Hosted.Total != int64(total) {
			return contracts.Fail("conflict")
		}
		receipt, replay, err := s.replay(ctx, tx, op, digest)
		if err != nil {
			return err
		}
		if replay {
			if err = s.domainTx(ctx, tx, "Extractions", proposed.ID, &saved); err != nil {
				return err
			}
			if saved.Revision != receipt.Revision {
				return contracts.Fail("conflict")
			}
			return nil
		}
		if err = s.checkpointSourceCurrent(ctx, tx, v); err != nil {
			return err
		}
		rows, err := s.extractionCheckpointRows(ctx, tx, w.ID)
		if err != nil {
			return err
		}
		if len(rows) != total {
			return contracts.Fail("conflict")
		}
		items, err := acceptedCheckpointResults(rows, w.Generation, v)
		if err != nil {
			return err
		}
		progress := HostedExtractionProgress(v.Input.Configuration, v.Hosted.PlanDigest, v.Hosted.Total, rows)
		generated := evidence.Deduplicate(items)
		generatedDigest, _ := intent(generated)
		proposedDigest, _ := intent(proposed.Assertions)
		if generatedDigest != proposedDigest {
			return contracts.Fail("conflict")
		}
		saved, err = s.assembleCheckpointedExtraction(ctx, tx, proposed, generated, expectedPrior, progress, rev+1)
		if err != nil {
			return err
		}
		if err = s.putDomain(ctx, tx, "Extractions", saved); err != nil {
			return err
		}
		if _, err = s.exec(ctx, tx, "DELETE FROM extraction_chunk_checkpoint WHERE workspace_id=? AND work_id=?", s.workspace, w.ID); err != nil {
			return err
		}
		proof, _ := intent(saved)
		var assertions []json.RawMessage
		_ = json.Unmarshal(saved.Assertions, &assertions)
		_, err = s.accept(ctx, tx, op, digest, rev, map[string]any{
			"state": "accepted", "revision": saved.Revision, "assertion_count": len(assertions),
			"hosted_progress": progress, "extraction_proofs": map[string]string{saved.ID: proof},
			"extraction_checkpoint_retired": w.ID,
		})
		return err
	})
	return saved, err
}

// HostedExtractionProgress projects the staged results and reserved calls
// without exposing any request data or provider output.
func HostedExtractionProgress(config evidence.Config, planDigest string, total int64, rows []ExtractionChunkCheckpoint) ExtractionProgress {
	p := ExtractionProgress{
		PlanDigest: planDigest, Adapter: config.Adapter, Model: config.Model,
		TotalChunks: total, MaxCalls: config.MaxCalls, MaxChunkBytes: config.MaxChunkBytes,
		MaxResponseBytes: config.MaxResponseBytes, MaxOutputTokens: evidence.OpenAIOutputTokens, TimeoutMS: config.TimeoutMS,
	}
	var inputTokens, outputTokens int64
	for _, row := range rows {
		p.ProviderRequests += row.Attempts
		if row.State != "accepted" {
			continue
		}
		p.AcceptedChunks++
		if row.InputTokens != nil && row.OutputTokens != nil {
			inputTokens += *row.InputTokens
			outputTokens += *row.OutputTokens
			p.UsageChunks++
		}
	}
	if p.UsageChunks > 0 {
		p.InputTokens, p.OutputTokens = &inputTokens, &outputTokens
	}
	return p
}

func acceptedCheckpointResults(rows []ExtractionChunkCheckpoint, generation int64, v extractionCheckpointElection) ([]evidence.Assertion, error) {
	var bodyBytes, attempts int64
	items := []evidence.Assertion{}
	for index, row := range rows {
		if row.Index != int64(index) || row.State != "accepted" || row.Generation > generation || !v.matches(row) {
			return nil, contracts.Fail("conflict")
		}
		if row.BodyBytes != int64(len(row.Assertions)) || !validCheckpointUsage(row.InputTokens, row.OutputTokens) {
			return nil, contracts.Fail("invalid_request")
		}
		bodyBytes += row.BodyBytes
		attempts += row.Attempts
		if bodyBytes > maxCheckpointBodyBytes || attempts > row.MaxCalls {
			return nil, contracts.Fail("conflict")
		}
		assertions, err := checkpointAssertions(row.Assertions)
		if err != nil {
			return nil, err
		}
		items = append(items, assertions...)
	}
	return items, nil
}

func (s *Store) assembleCheckpointedExtraction(ctx context.Context, tx *sql.Tx, proposed Extraction, generated []evidence.Assertion, expectedPrior int64, progress ExtractionProgress, revision int64) (Extraction, error) {
	var current Recording
	if err := s.domainTx(ctx, tx, "Recordings", proposed.ID, &current); err != nil {
		return proposed, err
	}
	if expectedPrior != 0 {
		var previous Extraction
		if err := s.domainTx(ctx, tx, "Extractions", proposed.ID, &previous); err != nil {
			return proposed, err
		}
		if previous.RecordingRevision != current.Revision || previous.DocumentDigest != current.DocumentDigest {
			return proposed, contracts.Fail("conflict")
		}
		var assertions []evidence.Assertion
		if strict(previous.Assertions, &assertions) != nil {
			return proposed, contracts.Fail("invalid_request")
		}
		for _, assertion := range assertions {
			if assertion.SourceID != "" {
				generated = append(generated, assertion)
			}
		}
	}
	var provenance map[string]json.RawMessage
	if strict(proposed.Provenance, &provenance) != nil || provenance == nil {
		return proposed, contracts.Fail("invalid_request")
	}
	provenance["hosted_progress"], _ = json.Marshal(progress)
	proposed.Provenance, _ = json.Marshal(provenance)
	proposed.Assertions, _ = json.Marshal(evidence.Deduplicate(generated))
	proposed.Revision = revision
	if len(proposed.Assertions) > maxCheckpointBodyBytes {
		return proposed, contracts.Condition("output_limit", "hosted_findings_limit")
	}
	if !validExtraction(proposed) || validateExtractionCues(proposed, current) != nil {
		return proposed, contracts.Fail("invalid_request")
	}
	return proposed, nil
}

func collectExtractionCheckpointProofs(receipt map[string]json.RawMessage, expected map[string]map[string]string) error {
	if raw, ok := receipt["extraction_checkpoint_retired"]; ok {
		var workID string
		if strict(raw, &workID) != nil || !contracts.ValidID(workID) || len(expected[workID]) == 0 {
			return contracts.Fail("invalid_request")
		}
		delete(expected, workID)
	}
	if raw, ok := receipt[extractionCheckpointProofs]; ok {
		var workID string
		var proofs map[string]string
		if strict(receipt["extraction_checkpoint_work"], &workID) != nil || !contracts.ValidID(workID) ||
			strict(raw, &proofs) != nil || len(proofs) != 1 {
			return contracts.Fail("invalid_request")
		}
		if expected[workID] == nil {
			expected[workID] = map[string]string{}
		}
		for id, digest := range proofs {
			if !contracts.ValidID(id) || !digestPattern.MatchString(digest) {
				return contracts.Fail("invalid_request")
			}
			expected[workID][id] = digest
		}
	}
	return nil
}

func validateExtractionCheckpoints(records Records, expected map[string]map[string]string) error {
	works := make(map[string]Work, len(expected))
	for _, work := range records.Works {
		if len(expected[work.ID]) > 0 {
			works[work.ID] = work
		}
	}
	type checkpointGroup struct {
		election  extractionCheckpointElection
		attempts  int64
		bodyBytes int64
	}
	groups := make(map[string]*checkpointGroup, len(expected))
	for _, row := range records.ExtractionCheckpoints {
		group := groups[row.WorkID]
		work := works[row.WorkID]
		if group == nil {
			v, err := checkpointElection(work)
			if err != nil || work.State == "succeeded" {
				return contracts.Fail("invalid_request")
			}
			group = &checkpointGroup{election: v}
			groups[row.WorkID] = group
		}
		if !validExtractionCheckpoint(row) || !group.election.matches(row) || row.Generation > work.Generation {
			return contracts.Fail("invalid_request")
		}
		group.attempts += row.Attempts
		group.bodyBytes += row.BodyBytes
		proof, err := intent(row)
		if err != nil || group.attempts > row.MaxCalls || group.bodyBytes > maxCheckpointBodyBytes || proof != expected[row.WorkID][row.ID] {
			return contracts.Fail("invalid_request")
		}
		delete(expected[row.WorkID], row.ID)
		if len(expected[row.WorkID]) == 0 {
			delete(expected, row.WorkID)
		}
	}
	if len(expected) > 0 {
		return contracts.Fail("invalid_request")
	}
	return nil
}
