// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
)

type hostedExtractionElection struct {
	ExpectedExtractionRevision int64  `json:"expected_extraction_revision"`
	PlanDigest                 string `json:"plan_digest"`
	TotalChunks                int    `json:"total_chunks"`
}

func planHostedExtraction(rec catalog.Recording, in extractionInput) ([]evidence.HostedChunk, string, error) {
	if rec.DocumentDigest == "" || rec.Revision != in.ExpectedRevision || rec.DocumentDigest != in.DocumentDigest {
		return nil, "", contracts.Fail("conflict")
	}
	cues, err := evidence.ParseCues(rec.Document)
	if err != nil {
		return nil, "", err
	}
	chunks, err := evidence.PlanHosted(cues, in.Config)
	if err != nil {
		return nil, "", err
	}
	if len(chunks) == 0 {
		return nil, "", contracts.Fail("invalid_request")
	}
	digests := make([]string, len(chunks))
	for i, chunk := range chunks {
		digests[i] = chunk.RequestDigest
	}
	identity := struct {
		MediaID string
		Input   extractionInput
		Chunks  []string
	}{rec.ID, in, digests}
	return chunks, digestJSON(identity), nil
}

func (a *App) submitHostedExtraction(req contracts.Request, in extractionInput) (any, error) {
	if prior, err := a.Catalog.Work(a.ctx, req.RequestID); err == nil {
		var payload extractionPayload
		if prior.Kind != "evidence.extract" || strictPayload(prior.Payload, &payload) != nil ||
			payload.Hosted == nil || payload.MediaID != req.ItemID || payload.Input != in {
			return nil, contracts.Fail("conflict")
		}
		return workView(prior), nil
	} else if contracts.SafeError(err).Code != "not_found" {
		return nil, err
	}
	rec, err := a.Catalog.Recording(a.ctx, req.ItemID)
	if err != nil {
		return nil, err
	}
	chunks, digest, err := planHostedExtraction(rec, in)
	if err != nil {
		return nil, err
	}
	previous, err := a.Catalog.Extraction(a.ctx, req.ItemID)
	if err != nil && contracts.SafeError(err).Code != "not_found" {
		return nil, err
	}
	raw, err := json.Marshal(extractionPayload{MediaID: req.ItemID, Input: in, Hosted: &hostedExtractionElection{
		ExpectedExtractionRevision: previous.Revision, PlanDigest: digest, TotalChunks: len(chunks),
	}})
	if err != nil {
		return nil, err
	}
	work, err := a.Catalog.EnqueueWork(a.ctx, req.RequestID, "evidence.extract", raw)
	if err == nil {
		a.recoverWork()
	}
	return workView(work), err
}

func (a *App) hostedWorkView(w catalog.Work) (any, error) {
	var payload extractionPayload
	if strictPayload(w.Payload, &payload) != nil || payload.Hosted == nil {
		return w, nil
	}
	view := workView(w).(map[string]any)
	var result struct {
		Progress *catalog.ExtractionProgress `json:"hosted_progress"`
	}
	if w.State == "succeeded" && json.Unmarshal(w.Result, &result) == nil && result.Progress != nil {
		view["hosted_progress"] = result.Progress
		return view, nil
	}
	rows, err := a.Catalog.ExtractionCheckpoints(a.ctx, w.ID)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		receipt, accepted, err := a.Catalog.AcceptedExtractionWork(a.ctx, w.ID, payload.MediaID)
		if err != nil {
			return nil, err
		}
		if accepted {
			if json.Unmarshal(receipt, &result) != nil || result.Progress == nil {
				return nil, contracts.Fail("conflict")
			}
			view["hosted_progress"] = result.Progress
			return view, nil
		}
	}
	view["hosted_progress"] = catalog.HostedExtractionProgress(payload.Input.Config, payload.Hosted.PlanDigest, int64(payload.Hosted.TotalChunks), rows)
	return view, nil
}

func (a *App) processHostedExtraction(ctx context.Context, claim catalog.Work, p extractionPayload) (any, error) {
	if p.Hosted == nil || p.Input.Config.Adapter != evidence.OpenAIResponses || p.Hosted.ExpectedExtractionRevision < 0 {
		return nil, contracts.Fail("invalid_request")
	}
	raw, accepted, err := a.Catalog.AcceptedExtractionWork(ctx, claim.ID, p.MediaID)
	if err != nil {
		return nil, err
	}
	if accepted {
		var receipt struct {
			Progress       *catalog.ExtractionProgress `json:"hosted_progress"`
			Revision       int64                       `json:"revision"`
			AssertionCount int                         `json:"assertion_count"`
		}
		if json.Unmarshal(raw, &receipt) != nil || receipt.Progress == nil {
			return nil, contracts.Fail("conflict")
		}
		return hostedExtractionResult(p.MediaID, receipt.Revision, receipt.AssertionCount, *receipt.Progress), nil
	}
	rec, err := a.Catalog.Recording(ctx, p.MediaID)
	if err != nil {
		return nil, err
	}
	chunks, planDigest, err := planHostedExtraction(rec, p.Input)
	if err != nil {
		return nil, err
	}
	if planDigest != p.Hosted.PlanDigest || len(chunks) != p.Hosted.TotalChunks {
		return nil, contracts.Fail("conflict")
	}
	previous, err := a.Catalog.Extraction(ctx, p.MediaID)
	if err != nil && contracts.SafeError(err).Code != "not_found" {
		return nil, err
	}
	if previous.Revision != p.Hosted.ExpectedExtractionRevision {
		return nil, contracts.Fail("conflict")
	}
	rows, err := a.Catalog.ExtractionCheckpoints(ctx, claim.ID)
	if err != nil {
		return nil, err
	}
	byIndex := make(map[int]catalog.ExtractionChunkCheckpoint, len(rows))
	for _, row := range rows {
		if row.Index < 0 || row.Index >= int64(len(chunks)) || row.PlanDigest != planDigest ||
			row.ChunkDigest != chunks[row.Index].RequestDigest || row.Total != int64(len(chunks)) || row.MaxCalls != int64(p.Input.Config.MaxCalls) {
			return nil, contracts.Fail("conflict")
		}
		byIndex[int(row.Index)] = row
	}

	adapter := evidence.OpenAIAdapter{Secrets: a.secrets}
	assertions := []evidence.Assertion{}
	completed := make([]catalog.ExtractionChunkCheckpoint, 0, len(chunks))
	for _, chunk := range chunks {
		row := byIndex[chunk.Index]
		if row.State != "accepted" {
			row, err = a.runHostedChunk(ctx, claim, p, chunk, adapter)
			if err != nil {
				return nil, err
			}
		}
		var items []evidence.Assertion
		if strictPayload(row.Assertions, &items) != nil || items == nil || evidence.ValidateAssertions(items, chunk.Targets) != nil {
			return nil, contracts.Fail("conflict")
		}
		assertions = append(assertions, items...)
		completed = append(completed, row)
	}
	encoded, err := json.Marshal(evidence.Deduplicate(assertions))
	if err != nil {
		return nil, err
	}
	progress := catalog.HostedExtractionProgress(p.Input.Config, planDigest, int64(len(chunks)), completed)
	provenance, _ := json.Marshal(map[string]any{
		"configuration": p.Input.Config, "chunks": len(chunks), "work_id": claim.ID, "hosted_progress": progress,
	})
	saved, err := a.Catalog.CommitCheckpointedExtraction(ctx, claim, catalog.Extraction{
		ID: rec.ID, RecordingRevision: rec.Revision, DocumentDigest: rec.DocumentDigest,
		Assertions: encoded, Provenance: provenance, Diagnostics: json.RawMessage("[]"),
	}, p.Hosted.ExpectedExtractionRevision, planDigest, len(chunks))
	if err != nil {
		return nil, err
	}
	var acceptedAssertions []json.RawMessage
	if err = json.Unmarshal(saved.Assertions, &acceptedAssertions); err != nil {
		return nil, err
	}
	return hostedExtractionResult(rec.ID, saved.Revision, len(acceptedAssertions), progress), nil
}

func (a *App) runHostedChunk(ctx context.Context, claim catalog.Work, p extractionPayload, chunk evidence.HostedChunk, adapter evidence.OpenAIAdapter) (catalog.ExtractionChunkCheckpoint, error) {
	var reserved catalog.ExtractionChunkCheckpoint
	adapter.BeforeSend = func(ctx context.Context) error {
		var err error
		reserved, err = a.Catalog.ReserveExtractionChunk(ctx, claim, p.Hosted.PlanDigest, chunk.RequestDigest,
			chunk.Index, p.Hosted.TotalChunks, p.Input.Config.MaxCalls)
		if err == nil && reserved.State == "accepted" {
			return contracts.Fail("conflict")
		}
		return err
	}
	result, err := adapter.Extract(ctx, chunk, p.Input.Config)
	if reserved.State == "accepted" {
		return reserved, nil
	}
	if err != nil {
		return reserved, err
	}
	raw, err := json.Marshal(result.Assertions)
	if err != nil {
		return reserved, err
	}
	var inputTokens, outputTokens *int64
	if result.Usage != nil {
		inputTokens, outputTokens = &result.Usage.InputTokens, &result.Usage.OutputTokens
	}
	return a.Catalog.CompleteExtractionChunk(ctx, claim, reserved, raw, inputTokens, outputTokens)
}

func hostedExtractionResult(mediaID string, revision int64, count int, progress catalog.ExtractionProgress) map[string]any {
	return map[string]any{"media_id": mediaID, "revision": revision, "assertion_count": count, "state": "accepted", "hosted_progress": progress}
}
