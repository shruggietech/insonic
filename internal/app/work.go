// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/library"
	"github.com/shruggietech/insonic/internal/models"
	"github.com/shruggietech/insonic/internal/processing"
	"github.com/shruggietech/insonic/internal/subtitles"
	"github.com/shruggietech/insonic/internal/voicemodels"
)

type realWorker struct {
	claim  catalog.Work
	cancel context.CancelFunc
}

func strictPayload(raw []byte, out any) error {
	return contracts.DecodeInput(raw, out)
}

// Catalog operations and retirement consume stored authority and artifacts,
// not media executables. Keep discovery at the operations that use tools.
func (a *App) libraryCatalogService() (*library.Service, error) {
	artifacts, e := a.artifactService()
	if e != nil {
		return nil, e
	}
	return library.NewService(artifacts, a.Catalog, a.secrets, library.Tools{}), nil
}

func (a *App) libraryService() (*library.Service, error) {
	service, e := a.libraryCatalogService()
	if e != nil {
		return nil, e
	}
	tools, e := ReadMediaTools(a.Workspace)
	if e != nil {
		return nil, e
	}
	service.Tools = tools
	service.AfterAdmission = a.queueImportProcessing
	service.NativeIngest = func(ctx context.Context, data []byte, format string) (json.RawMessage, error) {
		config, err := ReadProcessingTools(a.Workspace)
		if err != nil {
			return nil, err
		}
		driver, err := subtitles.New(config.Cueson)
		if err != nil {
			return nil, err
		}
		return driver.Ingest(ctx, data, format)
	}
	service.DiarizeWithPolicy = func(ctx context.Context, entry catalog.LibraryEntry, document json.RawMessage, model, digest, device string) (library.DiarizationResult, error) {
		result := library.DiarizationResult{Admission: subtitles.Admission{Document: document, OriginalVersion: subtitles.SchemaVersion, AttributionBasis: []subtitles.Observation{}}}
		if !contracts.ValidID(model) {
			return result, contracts.Fail("invalid_request")
		}
		if digest != "" {
			install, err := a.Catalog.BaseModel(ctx, model)
			if err != nil {
				return result, err
			}
			if install.Digest != digest {
				return result, contracts.Fail("conflict")
			}
			service, err := a.modelService()
			if err != nil {
				return result, err
			}
			if err = service.Verify(ctx, model); err != nil {
				return result, err
			}
		}
		executor, err := a.recordingExecutor()
		if err != nil {
			return result, err
		}
		session, err := executor.Prepare(ctx, entry, processing.AudioOptions{})
		if err != nil {
			return result, err
		}
		defer session.Close()
		diarization, err := session.Diarize(ctx, model, processing.DiarizationOptions{ExpectedModelDigest: digest, Device: device})
		if err != nil {
			return result, err
		}
		turns, err := localTurns(entry.ID, library.DerivedID(entry.ID, documentHash(document)), diarization.Turns)
		if err != nil {
			return result, err
		}
		assembly, err := executor.Subtitles.Assemble(ctx, document, nil, turns, nil)
		if err != nil {
			return result, err
		}
		var before, after map[string]json.RawMessage
		json.Unmarshal(document, &before)
		json.Unmarshal(assembly.Document, &after)
		if timing, ok := before["media_timing"]; ok {
			after["media_timing"] = timing
		} else {
			delete(after, "media_timing")
		}
		result.Document, _ = json.Marshal(after)
		if err = subtitles.ValidateDocument(result.Document); err != nil {
			return result, err
		}
		result.Provenance, _ = json.Marshal(map[string]any{"mode": "supplied-text;explicit-diarization;recognition-bypassed", "audio": session.Provenance, "source_map": session.SourceMap, "diarization": diarization.Provenance, "diagnostics": flattenDiagnostics([]any{session.Diagnostics, diarization.Diagnostics, assembly.Diagnostics})})
		result.Notices = processing.DeviceProvenanceNotices(diarization.Provenance)
		return result, nil
	}
	service.DiarizePinned = func(ctx context.Context, entry catalog.LibraryEntry, document json.RawMessage, model, digest string) (subtitles.Admission, json.RawMessage, error) {
		result, err := service.DiarizeWithPolicy(ctx, entry, document, model, digest, "")
		return result.Admission, result.Provenance, err
	}
	return service, nil
}
func (a *App) modelService() (*models.Service, error) {
	artifacts, e := a.artifactService()
	if e != nil {
		return nil, e
	}
	return models.NewService(artifacts, a.Catalog, a.secrets), nil
}

// Real work has bounded parallelism and separate renewable durable authority.
// Recovery reconciles accepted bytes and checkpoints before executing effects.
func (a *App) recoverWork() {
	a.workMu.Lock()
	defer a.workMu.Unlock()
	if a.ctx.Err() != nil {
		return
	}
	for id, w := range a.workers {
		claim, e := a.Catalog.RenewWork(a.ctx, w.claim, leaseTTL)
		if e != nil {
			w.cancel()
			delete(a.workers, id)
		} else {
			w.claim = claim
		}
	}
	if len(a.workers) >= 4 {
		return
	}
	list, e := a.Catalog.Works(a.ctx)
	if e != nil {
		return
	}
	for _, item := range list {
		if item.Kind == "recordings.assemble" {
			continue
		}
		if len(a.workers) >= 4 {
			break
		}
		if a.workers[item.ID] != nil {
			continue
		}
		if item.State != "pending" && item.State != "interrupted" && item.State != "running" {
			continue
		}
		if !a.speakerWorkflowReady(item) {
			continue
		}
		acceptedRepair := false
		if item.Kind == "recordings.repair" {
			var p recordingPayload
			if json.Unmarshal(item.Payload, &p) == nil && contracts.ValidID(p.MediaID) {
				_, accepted, err := a.Catalog.RecordingRepairDecision(a.ctx, item.ID, p.MediaID)
				acceptedRepair = err == nil && accepted
			}
		}
		invocation := item.Payload
		var invocationError error
		if !acceptedRepair {
			invocation, invocationError = a.portableInvocation(item)
		}
		if invocationError != nil {
			// A missing destination tool binding is recoverable configuration.
			// Keep the elected work queued and retry automatically on the next tick.
			continue
		}
		ready := true
		var dependencyError error
		if !acceptedRepair {
			ready, dependencyError = a.dependenciesReady(item)
		}
		if !ready && dependencyError == nil {
			continue
		}
		claim, e := a.Catalog.ClaimWork(a.ctx, item.ID, a.Session, leaseTTL)
		if e != nil {
			continue
		}
		claim.Payload = invocation
		if dependencyError != nil {
			code := "model_acquisition_failed"
			if typed, ok := dependencyError.(*contracts.Error); ok {
				code = typed.Code
			}
			_, dependencies, _ := frozenModelDependencies(item)
			raw, _ := json.Marshal(map[string]any{"state": "failed", "error": code, "acquisition_ids": dependencies})
			_, _ = a.Catalog.CheckpointWorkFailure(a.ctx, claim, "model-acquisition-failed", raw, leaseTTL, code)
			continue
		}
		ctx, cancel := context.WithCancel(a.ctx)
		worker := &realWorker{claim: claim, cancel: cancel}
		a.workers[item.ID] = worker
		a.wg.Add(1)
		go a.executeWork(ctx, worker, claim)
	}
}
func (a *App) executeWork(ctx context.Context, worker *realWorker, claim catalog.Work) {
	defer a.wg.Done()
	var result any
	var e error
	if claim.Kind == "speakers.run" {
		result, e = a.processSpeakerWorkflow(ctx, claim)
	} else if claim.Kind == "speakers.discover" {
		result, e = a.processSpeakerDiscovery(ctx, claim)
	} else if claim.Kind == biographyWork {
		result, e = a.processBiographyResearch(ctx, claim)
	} else if claim.Kind == "answers.request" {
		result, e = a.processAnswer(ctx, claim)
	} else if claim.Kind == "workers.setup" {
		result, e = a.executeWorkerSetup(ctx, claim)
	} else if claim.Kind == "evidence.extract" {
		result, e = a.processEvidence(ctx, claim)
	} else if claim.Kind == "evidence.import" {
		result, e = a.processEvidenceImport(ctx, claim)
	} else if claim.Kind == "models.ensure" {
		selected, _, err := frozenModelDependencies(claim)
		e = err
		if e == nil {
			e = a.verifyElectedModels(ctx, selected)
		}
		if e == nil && len(selected) == 1 {
			result = map[string]any{"model_id": selected[0].Target.ID, "state": "available", "manifest_digest": selected[0].Digest}
		} else if e == nil {
			e = contracts.Fail("invalid_request")
		}
	} else if claim.Kind == "recordings.repair" {
		result, e = a.processRecordingRepair(ctx, claim)
	} else if claim.Kind == "recordings.process" {
		result, e = a.processRecording(ctx, claim)
	} else if claim.Kind == "models.train" || claim.Kind == "recordings.match" {
		selected, _, err := frozenModelDependencies(claim)
		e = err
		if e == nil {
			e = a.verifyElectedModels(ctx, selected)
		}
		if e == nil {
			tools, err := speakerPayloadTools(claim)
			e = err
			var service *voicemodels.Service
			if e == nil {
				service, err = a.speakerModelServiceWithTools(tools)
			}
			e = err
			if e == nil && claim.Kind == "models.train" {
				if original, readErr := a.Catalog.Work(ctx, claim.ID); readErr == nil {
					_, service.PortableAdapterDigest, _ = a.Catalog.PortableWorkInput(ctx, original)
				}
				result, e = service.ExecuteTrain(ctx, claim)
			}
			if e == nil && claim.Kind == "recordings.match" {
				result, e = service.ExecuteMatch(ctx, claim)
			}
		}
	} else if strings.HasPrefix(claim.Kind, "models.") {
		var s *models.Service
		s, e = a.modelService()
		if e == nil {
			result, e = s.Execute(ctx, claim)
		}
	} else {
		var s *library.Service
		s, e = a.libraryService()
		if e == nil {
			result, e = s.Execute(ctx, claim)
		}
	}
	// Refresh exposes a full entry to direct callers, but journals hold references.
	if imported, ok := result.(library.ImportResult); ok && e == nil && (claim.Kind == "media.import" || claim.Kind == "library.import") {
		result = a.enqueueImportBiographies(ctx, claim, imported)
	}
	if entry, ok := result.(catalog.LibraryEntry); ok {
		result = map[string]any{"media_id": entry.ID, "revision": entry.Revision, "state": "admitted"}
	}
	a.workMu.Lock()
	defer a.workMu.Unlock()
	if a.workers[claim.ID] != worker {
		return
	}
	defer delete(a.workers, claim.ID)
	defer worker.cancel()
	if ctx.Err() != nil || errors.Is(e, errSpeakerWorkflowYield) {
		return
	}
	state := "succeeded"
	phase := "complete"
	cause := ""
	if imported, ok := result.(library.ImportResult); ok && e == nil {
		for _, item := range imported.Items {
			if item.State == "failed" {
				state, phase = "failed", "completed-with-failures"
				if cause == "" {
					cause = contracts.Fail(item.Error).Code
				} else if cause != contracts.Fail(item.Error).Code {
					cause = "mixed_item_failure"
				}
			}
		}
	}
	if e != nil {
		state = "failed"
		phase = "operation-failed"
		code := "operation_failed"
		var typed *contracts.Error
		if errors.As(e, &typed) {
			code = typed.Code
		}
		cause = code
		failure := map[string]any{"state": "failed", "error": code, "cause": contracts.SafeError(e)}
		if claim.Kind == "answers.request" || claim.Kind == "speakers.run" || claim.Kind == biographyWork {
			raw, _ := json.Marshal(result)
			var detail map[string]any
			if json.Unmarshal(raw, &detail) == nil {
				for k, v := range detail {
					failure[k] = v
				}
			}
		}
		if claim.Kind == "recordings.process" || claim.Kind == "recordings.repair" {
			if current, readErr := a.Catalog.Work(ctx, claim.ID); readErr == nil && current.Generation == claim.Generation {
				var progress struct {
					PlanDigest string `json:"plan_digest"`
					Completed  int    `json:"completed_windows"`
					Total      int    `json:"total_windows"`
					Active     string `json:"active_window_id"`
				}
				if json.Unmarshal(current.Result, &progress) == nil && len(progress.PlanDigest) == 64 && progress.Completed >= 0 && progress.Total > 0 && progress.Total <= 16384 && progress.Completed <= progress.Total {
					failure["plan_digest"], failure["completed_windows"], failure["total_windows"] = progress.PlanDigest, progress.Completed, progress.Total
					if contracts.ValidID(progress.Active) {
						failure["active_window_id"] = progress.Active
					}
				}
			}
		}
		if claim.Kind == "recordings.repair" {
			if attempts, err := a.Catalog.RepairWindowAttempts(ctx, claim.ID); err == nil {
				failure["attempts"] = attempts
			}
		}
		if claim.Kind == "workers.setup" {
			if facts := workerProbeFailureFacts(result); facts != nil {
				failure["worker_probe"] = facts
			}
		}
		result = failure
	}
	raw, _ := json.Marshal(result)
	if state == "failed" {
		_, _ = a.Catalog.CheckpointWorkFailure(ctx, worker.claim, phase, raw, leaseTTL, cause)
	} else {
		_, _ = a.Catalog.CheckpointWork(ctx, worker.claim, phase, state, raw, leaseTTL)
	}
}

func domainRequestValid(req contracts.Request) bool {
	if workerOperation(req.Operation) {
		return workerRequestValid(req)
	}
	if speakerWorkOperation(req.Operation) {
		return speakerWorkRequestValid(req)
	}
	if modelReferenceOperation(req.Operation) {
		return modelReferenceRequestValid(req)
	}
	if contracts.ExploreOperation(req.Operation) {
		return contracts.ExploreRequestValid(req)
	}
	if contracts.DesktopOperation(req.Operation) {
		return contracts.DesktopRequestValid(req)
	}
	if configuredOperation(req.Operation) {
		return configuredRequestValid(req)
	}
	if strings.HasPrefix(req.Operation, "recordings.") {
		return recordingRequestValid(req)
	}
	isDomain := strings.HasPrefix(req.Operation, "media.") || strings.HasPrefix(req.Operation, "models.") || strings.HasPrefix(req.Operation, "work.") || strings.HasPrefix(req.Operation, "credentials.")
	if !isDomain {
		return req.ItemID == "" && len(req.Data) == 0
	}
	if req.JobID != "" || req.DurationMS != 0 || req.AfterGeneration != 0 {
		return false
	}
	if req.Operation == "media.originals" || req.Operation == "media.export-original" {
		return contracts.ValidID(req.ItemID) && (req.Operation == "media.originals" || len(req.Data) > 0)
	}
	list := req.Operation == "media.list" || req.Operation == "models.list" || req.Operation == "work.list"
	input := req.Operation == "media.import" || req.Operation == "models.register" || req.Operation == "models.acquire" || strings.HasPrefix(req.Operation, "credentials.")
	update := req.Operation == "media.refresh" || req.Operation == "media.set-origin" || req.Operation == "media.relocate"
	return (list && req.ItemID == "") || (req.Operation == "work.results" && contracts.ValidID(req.ItemID)) || (input && req.ItemID == "" && len(req.Data) > 0) || (update && contracts.ValidID(req.ItemID) && len(req.Data) > 0) || (!list && !input && !update && contracts.ValidID(req.ItemID) && len(req.Data) == 0)
}
func (a *App) domainDispatch(req contracts.Request) (result any, err error) {
	if speakerWorkOperation(req.Operation) {
		return a.speakerWorkDispatch(req)
	}
	if modelReferenceOperation(req.Operation) {
		return a.modelReferenceDispatch(req)
	}
	if configuredOperation(req.Operation) {
		return a.configuredDispatch(req)
	}
	defer func() {
		if w, ok := result.(catalog.Work); ok {
			if err != nil && w.ID == "" {
				result = nil
				return
			}
			result = a.modelWorkView(w)
		}
		if entry, ok := result.(catalog.LibraryEntry); ok {
			raw, _ := json.Marshal(entry)
			if len(raw) > 512<<10 {
				result = map[string]any{"media_id": entry.ID, "revision": entry.Revision, "metadata_inline": false, "report_publication_ids": entry.ReportPublicationIDs}
			}
		}
	}()
	if strings.HasPrefix(req.Operation, "recordings.") {
		if strings.HasPrefix(req.Operation, "recordings.roster.") {
			return a.rosterOperation(req)
		}
		return a.recordingDispatch(req)
	}
	switch req.Operation {
	case "work.list":
		p, group, e := workPageInput(req.Data)
		if e != nil {
			return nil, e
		}
		all, e := a.Catalog.Works(a.ctx)
		if e != nil {
			return nil, e
		}
		if group != "" {
			all = slices.DeleteFunc(all, func(w catalog.Work) bool { return workGroup(w.State) != group })
		}
		return pageViews(all, p, func(w catalog.Work) string { return w.ID }, func(w catalog.Work) any {
			view := a.modelWorkView(w).(map[string]any)
			delete(view, "result")
			return view
		}), nil
	case "work.results":
		return a.workResults(req)
	case "work.show":
		work, err := a.Catalog.Work(a.ctx, req.ItemID)
		if err == nil && work.Kind == biographyWork {
			return biographyWorkView(work), nil
		}
		if err == nil && work.Kind == "evidence.extract" {
			return a.hostedWorkView(work)
		}
		return work, err
	case "work.cancel":
		a.workMu.Lock()
		defer a.workMu.Unlock()
		out, e := a.Catalog.CancelWork(a.ctx, req.RequestID, req.ItemID)
		// A cancellation replay returns the current record. A later retry may
		// already own a new worker that the old request must leave running.
		if w := a.workers[req.ItemID]; w != nil && e == nil &&
			out.State == "cancelled" && out.JournalReceiptID == req.RequestID {
			w.cancel()
		}
		return out, e
	case "work.retry":
		current, e := a.Catalog.Work(a.ctx, req.ItemID)
		if e != nil {
			return nil, e
		}
		if current.Kind == "answers.request" {
			next, err := a.retryAnswer(a.ctx, req.RequestID, req.ItemID)
			if err != nil {
				return nil, err
			}
			return workView(next), nil
		}
		if current.Kind == "recordings.assemble" {
			return nil, &contracts.Error{Code: "invalid_request", Message: "Resubmit the assembly inputs through recordings.assemble to retry this job."}
		}
		// Catalog resets terminal frozen dependencies atomically with retry;
		// its replay path retains idempotency after execution finishes again.
		out, e := a.Catalog.RetryWork(a.ctx, req.RequestID, req.ItemID)
		if e == nil {
			a.recoverWork()
		}
		return out, e
	case "models.register", "models.acquire":
		var input models.Request
		if strictPayload(req.Data, &input) != nil || input.Manifest.Validate() != nil {
			return nil, contracts.Fail("invalid_request")
		}
		if input.LocalDirectory != "" && (req.Operation != "models.acquire" || !filepath.IsAbs(input.LocalDirectory)) {
			return nil, contracts.Fail("invalid_request")
		}
		var out catalog.Work
		var e error
		if req.Operation == "models.acquire" {
			requestDigest := documentHash(configurationBytes(input))
			if prior, err := a.Catalog.Work(a.ctx, req.RequestID); err == nil {
				var p recordingPayload
				if prior.Kind != "models.ensure" || strictPayload(prior.Payload, &p) != nil || p.RequestDigest != requestDigest {
					return nil, contracts.Fail("conflict")
				}
				return a.modelWorkView(prior), nil
			} else if typed, ok := err.(*contracts.Error); !ok || typed.Code != "not_found" {
				return nil, err
			}
			selected, err := models.ResolveManifest(input.Manifest, "")
			if err != nil {
				return nil, err
			}
			acquisition, err := a.queueModelSelection(a.ctx, selected, input.LocalDirectory)
			if err != nil {
				return nil, err
			}
			raw, _ := json.Marshal(recordingPayload{RequestDigest: requestDigest, ModelSelections: []models.Resolution{selected}, ModelDependencies: []string{acquisition.ID}})
			out, e = a.Catalog.EnqueueWork(a.ctx, req.RequestID, "models.ensure", raw)
		} else {
			out, e = a.Catalog.EnqueueWork(a.ctx, req.RequestID, req.Operation, req.Data)
		}
		if e == nil {
			a.recoverWork()
		}
		return out, e
	case "models.list":
		p, e := pageInput(req.Data)
		if e != nil {
			return nil, e
		}
		all, e := a.Catalog.BaseModels(a.ctx)
		if e != nil {
			return nil, e
		}
		return pageViews(all, p, func(w catalog.BaseModelInstall) string { return w.ID }, modelSummary), nil
	case "models.show":
		return a.modelReadiness(req.ItemID)
	case "models.verify", "models.materialize":
		return a.inspectModel(req)
	case "media.import":
		var input library.ImportRequest
		if strictPayload(req.Data, &input) != nil {
			return nil, contracts.Fail("invalid_request")
		}
		if len(input.ModelSelections) != 0 || len(input.ModelDependencies) != 0 || input.Defaults.DiarizationModelDigest != "" {
			return nil, contracts.Fail("invalid_request")
		}
		for _, item := range input.Items {
			if item.DiarizationModelDigest != "" {
				return nil, contracts.Fail("invalid_request")
			}
		}
		if len(input.Selections) > 0 || len(input.Elections) > 0 || input.RequestDigest != "" || input.Overrides.DiarizationModelDigest != "" {
			return nil, contracts.Fail("invalid_request")
		}
		requestDigest := documentHash(configurationBytes(input))
		if prior, err := a.Catalog.Work(a.ctx, req.RequestID); err == nil {
			var frozen library.ImportRequest
			if prior.Kind != req.Operation || strictPayload(prior.Payload, &frozen) != nil || frozen.RequestDigest != requestDigest {
				return nil, contracts.Fail("conflict")
			}
			return a.modelWorkView(prior), nil
		} else if contracts.SafeError(err).Code != "not_found" {
			return nil, err
		}
		for _, item := range input.Items {
			if item.AcceptedReceipt != "" || item.TargetError != "" || len(item.ResolvedSpeakerIDs) > 0 {
				return nil, contracts.Fail("invalid_request")
			}
		}
		prepared, e := a.resolveImportChoices(input)
		if e != nil {
			return nil, e
		}
		prepared = library.FreezeTargets(a.ctx, a.Catalog, prepared)
		prepared, e = a.freezeImportModels(prepared)
		if e != nil {
			return nil, e
		}
		// Keep post-resolution model IDs/digests in immutable ordinal options.
		elections := map[string]library.ImportSelection{}
		for i := range prepared.Items {
			key := prepared.Selections[i]
			selection := prepared.Elections[key]
			selection.Options = library.MergeOptions(prepared.Defaults, prepared.Items[i].Options)
			next := documentHash(configurationBytes(selection))
			prepared.Selections[i] = next
			elections[next] = selection
		}
		prepared.Elections = elections
		prepared.RequestDigest = requestDigest
		raw, _ := json.Marshal(prepared)
		out, e := a.Catalog.EnqueueWork(a.ctx, req.RequestID, req.Operation, raw)
		if e == nil {
			a.recoverWork()
		}
		if e != nil {
			return nil, e
		}
		return a.modelWorkView(out), nil
	case "media.refresh":
		var input library.Options
		if strictPayload(req.Data, &input) != nil || input.DiarizationModelDigest != "" {
			return nil, contracts.Fail("invalid_request")
		}
		digest := documentHash(configurationBytes([]any{req.ItemID, input}))
		if old, err := a.Catalog.Work(a.ctx, req.RequestID); err == nil {
			var frozen library.RefreshRequest
			if old.Kind != req.Operation || strictPayload(old.Payload, &frozen) != nil || frozen.RequestDigest != digest {
				return nil, contracts.Fail("conflict")
			}
			return a.modelWorkView(old), nil
		} else if contracts.SafeError(err).Code != "not_found" {
			return nil, err
		}
		selection, e := a.freezeImportSelection(library.Options{}, input, library.Options{}, a.importHasTranscript(req.ItemID))
		if e != nil {
			return nil, e
		}
		if selection.Options.Timezone != "" || selection.Options.OriginatedAt != "" || selection.Options.OriginatedOn != "" || selection.Options.OriginatedEarliest != nil || selection.Options.OriginatedLatest != nil {
			selection.Options = library.CaptureDateOptions(selection.Options)
		}
		raw, _ := json.Marshal(library.RefreshRequest{MediaID: req.ItemID, Options: selection.Options, Selection: &selection, RequestDigest: digest})
		out, e := a.Catalog.EnqueueWork(a.ctx, req.RequestID, req.Operation, raw)
		if e == nil {
			a.recoverWork()
		}
		if e != nil {
			return nil, e
		}
		return a.modelWorkView(out), nil
	case "media.list", "media.show", "media.metadata", "media.raw", "media.set-origin", "media.relocate":
		s, e := a.libraryCatalogService()
		if e != nil {
			return nil, e
		}
		switch req.Operation {
		case "media.list":
			p, e := pageInput(req.Data)
			if e != nil {
				return nil, e
			}
			all, e := a.Catalog.Libraries(a.ctx)
			if e != nil {
				return nil, e
			}
			return pageViews(all, p, func(w catalog.LibraryEntry) string { return w.ID }, func(w catalog.LibraryEntry) any {
				v, e := s.Show(a.ctx, w.ID)
				if e != nil {
					return map[string]any{"media_id": w.ID, "availability": "unavailable"}
				}
				return mediaSummary(v)
			}), nil
		case "media.show":
			v, e := s.Show(a.ctx, req.ItemID)
			if e != nil {
				return nil, e
			}
			raw, _ := json.Marshal(v)
			if len(raw) > 512<<10 {
				view := mediaSummary(v).(map[string]any)
				view["metadata_inline"] = false
				view["report_publication_ids"] = v.ReportPublicationIDs
				return view, nil
			}
			return v, nil
		case "media.metadata":
			v, e := s.Metadata(a.ctx, req.ItemID)
			if e != nil {
				return nil, e
			}
			raw, _ := json.Marshal(v)
			if len(raw) > 512<<10 {
				req.Operation = "media.raw"
				reports, e := a.domainDispatch(req)
				return map[string]any{"encoding": "capture-bundle", "metadata_inline": false, "reports": reports}, e
			}
			return v, nil
		case "media.raw":
			entry, e := a.Catalog.Library(a.ctx, req.ItemID)
			if e != nil {
				return nil, e
			}
			ids, e := catalog.PublicationIDs(entry.ReportPublicationIDs)
			if e != nil {
				return nil, e
			}
			out := []any{}
			for _, id := range ids {
				m, e := s.Artifacts.MaterializeBound(a.ctx, id, 64<<20)
				if e != nil {
					return nil, e
				}
				out = append(out, m)
			}
			return out, nil
		case "media.set-origin":
			var input struct {
				Revision int64           `json:"revision"`
				Options  library.Options `json:"options"`
			}
			if strictPayload(req.Data, &input) != nil {
				return nil, contracts.Fail("invalid_request")
			}
			return s.SetOrigin(a.ctx, req.RequestID, req.ItemID, input.Revision, input.Options)
		case "media.relocate":
			var input struct {
				Revision int64  `json:"revision"`
				Path     string `json:"path"`
			}
			if strictPayload(req.Data, &input) != nil {
				return nil, contracts.Fail("invalid_request")
			}
			return s.Relocate(a.ctx, req.RequestID, req.ItemID, input.Revision, input.Path)
		}
	}
	return nil, contracts.Fail("invalid_request")
}
