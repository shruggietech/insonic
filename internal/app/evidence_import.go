// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
)

type evidenceImportInput struct {
	ExpectedRevision           int64                `json:"expected_revision"`
	ExpectedExtractionRevision int64                `json:"expected_extraction_revision,omitempty"`
	DocumentDigest             string               `json:"document_digest"`
	Assertions                 []evidence.Assertion `json:"assertions"`
}

type evidenceImportWork struct {
	MediaID string              `json:"media_id"`
	Input   evidenceImportInput `json:"input"`
}

func (a *App) submitEvidenceImport(req contracts.Request) (any, error) {
	var in evidenceImportInput
	if len(req.Data) > 512<<10 {
		return nil, contracts.Fail("input_limit")
	}
	if strictPayload(req.Data, &in) != nil || in.ExpectedRevision < 1 ||
		in.ExpectedExtractionRevision < 0 || len(in.Assertions) == 0 {
		return nil, contracts.Fail("invalid_request")
	}
	rec, err := a.Catalog.Recording(a.ctx, req.ItemID)
	if err != nil {
		return nil, err
	}
	if rec.DocumentDigest == "" || rec.Revision != in.ExpectedRevision || rec.DocumentDigest != in.DocumentDigest {
		return nil, contracts.Fail("conflict")
	}
	raw, err := json.Marshal(evidenceImportWork{req.ItemID, in})
	if err != nil {
		return nil, err
	}
	work, err := a.Catalog.EnqueueWork(a.ctx, req.RequestID, "evidence.import", raw)
	if err == nil {
		a.recoverWork()
	}
	return workView(work), err
}

func (a *App) processEvidenceImport(ctx context.Context, claim catalog.Work) (any, error) {
	var work evidenceImportWork
	if strictPayload(claim.Payload, &work) != nil || work.Input.ExpectedRevision < 1 ||
		work.Input.ExpectedExtractionRevision < 0 || len(work.Input.Assertions) == 0 {
		return nil, contracts.Fail("invalid_request")
	}
	seen := make(map[string]bool, len(work.Input.Assertions))
	for _, assertion := range work.Input.Assertions {
		if assertion.ID != "" || assertion.SourceID == "" {
			return nil, contracts.Fail("invalid_request")
		}
		if seen[assertion.SourceID] {
			return nil, contracts.Fail("invalid_request")
		}
		seen[assertion.SourceID] = true
	}
	assertions := evidence.Deduplicate(work.Input.Assertions)
	ids := make([]map[string]string, 0, len(assertions))
	for _, assertion := range assertions {
		ids = append(ids, map[string]string{"source_id": assertion.SourceID, "assertion_id": assertion.ID})
	}
	result := map[string]any{"media_id": work.MediaID, "state": "accepted", "assertion_count": len(assertions), "assertion_ids": ids}
	if _, accepted, err := a.Catalog.AcceptedExtractionWork(ctx, claim.ID, work.MediaID); err != nil {
		return nil, err
	} else if accepted {
		return result, nil
	}
	rec, err := a.Catalog.Recording(ctx, work.MediaID)
	if err != nil {
		return nil, err
	}
	if rec.DocumentDigest == "" || rec.Revision != work.Input.ExpectedRevision || rec.DocumentDigest != work.Input.DocumentDigest {
		return nil, contracts.Fail("conflict")
	}
	cues, err := evidence.ParseCues(rec.Document)
	if err != nil {
		return nil, err
	}
	if err = evidence.ValidateAssertions(assertions, cues); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(assertions)
	if err != nil {
		return nil, err
	}
	if len(encoded) > 512<<10 {
		return nil, contracts.Fail("input_limit")
	}
	provenance, _ := json.Marshal(map[string]any{"origin": "accepted-import", "work_id": claim.ID})
	_, err = a.Catalog.CommitImportedExtraction(ctx, claim, catalog.Extraction{
		ID: work.MediaID, RecordingRevision: rec.Revision, DocumentDigest: rec.DocumentDigest,
		Assertions: encoded, Provenance: provenance, Diagnostics: json.RawMessage("[]"),
	}, work.Input.ExpectedExtractionRevision)
	return result, err
}
