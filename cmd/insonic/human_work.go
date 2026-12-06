// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"strings"

	"github.com/shruggietech/insonic/internal/contracts"
)

// Durable work has a known envelope. Show its outcome without recursively
// dumping model/configuration internals; read-only query columns remain intact.
func humanWorkSummary(b *humanBuffer, root map[string]any, errorShown bool) bool {
	if !strings.HasPrefix(strings.Join(operatorContext.Path, " "), "work ") && root["kind"] != "answers.request" && root["kind"] != "speakers.run" && root["kind"] != "speakers.biography-research" {
		return false
	}
	id, _ := root["id"].(string)
	state, _ := root["state"].(string)
	if !contracts.ValidID(id) || state == "" {
		return false
	}
	b.line("Work: %s", id)
	if kind, ok := root["kind"].(string); ok && kind != "" {
		b.line("Operation: %s", kind)
	}
	b.line("State: %s", humanLabel(state))
	if phase, ok := root["phase"].(string); ok && phase != "" && (state == "pending" || state == "running") {
		b.line("Phase: %s", phase)
	}
	result, _ := root["result"].(map[string]any)
	if root["kind"] == "answers.request" {
		humanAnswerWork(b, root, result)
	}
	if completed, ok := windowProgressCount(result["completed_windows"]); ok {
		if total, valid := windowProgressCount(result["total_windows"]); valid && completed <= total {
			b.line("Windows complete: %d of %d", completed, total)
		} else if state == "succeeded" {
			b.line("Windows complete: %d", completed)
		}
	}
	if recordingID, _ := result["recording_id"].(string); contracts.ValidID(recordingID) {
		switch outcome, _ := result["state"].(string); outcome {
		case "ready", "no-speech", "no-timed-subtitles":
			b.line("Outcome: %s", humanLabel(outcome))
		}
	}
	for _, field := range [][2]string{{"recording_id", "Recording ID"}, {"media_id", "Media ID"}, {"model_id", "Model ID"}, {"version_id", "Model version ID"}, {"dataset_id", "Dataset ID"}, {"speaker_id", "Speaker ID"}} {
		if value, ok := result[field[0]].(string); ok && contracts.ValidID(value) {
			b.line("%s: %s", field[1], value)
		}
	}
	if !errorShown {
		var failure *contracts.Error
		if cause, ok := result["cause"].(map[string]any); ok {
			raw, err := json.Marshal(cause)
			var typed contracts.Error
			if err == nil && json.Unmarshal(raw, &typed) == nil {
				failure = contracts.SafeError(&typed)
			}
		}
		if failure == nil {
			if code, ok := root["error"].(string); ok && code != "" {
				failure = contracts.Fail(code)
			}
		}
		if failure != nil {
			b.line("Error: %s: %s", failure.Code, failure.Message)
			humanDeviceAttempt(b, failure)
		}
	}
	if root["kind"] == "speakers.run" {
		humanSpeakerWorkflow(b, result)
	}
	if root["kind"] == "speakers.biography-research" {
		if election, ok := root["research"].(map[string]any); ok {
			humanBiographyPlan(b, election, false)
		}
		humanBiographyPeople(b, result)
	}
	if root["kind"] == "media.import" {
		if follow, _ := result["biography_work_id"].(string); contracts.ValidID(follow) {
			b.line("Biography research: %s", commandFor("work show "+follow))
		}
		if outcome, _ := result["biography_state"].(string); outcome != "" {
			b.line("Biography follow-up: %s", humanLabel(outcome))
		}
		items, _ := result["items"].([]any)
		for _, raw := range items[:min(len(items), 8)] {
			item, _ := raw.(map[string]any)
			id, _ := item["original_occurrence_id"].(string)
			if contracts.ValidID(id) && item["original_preservation"] == "verified" {
				b.line("Original preserved for media %s (occurrence %s).", humanValue(item["media_id"]), id)
			}
		}
	}
	humanRepairSummary(b, result)
	humanWorkerProbe(b, result)
	return true
}

func humanBiographyPlan(b *humanBuffer, result map[string]any, showPeople bool) bool {
	mode, ok := result["mode"].(string)
	if !ok {
		return false
	}
	b.line("Biography mode: %s", humanLabel(mode))
	if limits, ok := result["configuration"].(map[string]any); ok {
		b.line("Provider: %s (%s)", humanValue(limits["adapter"]), humanValue(limits["model"]))
		b.line("Run limits: %s requests, %s milliseconds", humanValue(result["max_run_calls"]), humanValue(result["max_run_ms"]))
		b.line("Speaker attempt: %s requests, %s web searches, %s page fetches", humanValue(limits["max_provider_calls"]), humanValue(limits["max_tool_calls"]), humanValue(limits["max_fetch_attempts"]))
	}
	if showPeople {
		humanBiographyPeople(b, result)
	}
	return true
}

func humanBiographyPeople(b *humanBuffer, result map[string]any) {
	items, _ := result["items"].([]any)
	for _, raw := range items {
		item, _ := raw.(map[string]any)
		id, _ := item["speaker_id"].(string)
		if !contracts.ValidID(id) {
			continue
		}
		b.line("Speaker %s: %s", id, humanLabel(humanValue(item["state"])))
	}
}

// Attempt observations are separate from successful execution provenance.
func humanDeviceAttempt(b *humanBuffer, failure *contracts.Error) {
	attempt := contracts.SafeError(failure).DeviceAttempt
	if attempt == nil {
		return
	}
	b.line("Requested device: %s", attempt.RequestedDevice)
	b.line("Attempted devices: %s", strings.Join(attempt.AttemptedDevices, " -> "))
	for _, adjustment := range attempt.ResourceAdjustments {
		b.line("Resource adjustment: batch %d -> %d (%s)", adjustment.PreviousBatchSize, adjustment.BatchSize, adjustment.Reason)
	}
	if attempt.FallbackReason != "" {
		b.line("Fallback cause: %s: %s", attempt.FallbackReason, contracts.Fail(attempt.FallbackReason).Message)
	}
}

func windowProgressCount(value any) (int64, bool) {
	raw, err := json.Marshal(value)
	var count int64
	if err != nil || value == nil || json.Unmarshal(raw, &count) != nil || count < 0 || count > 16384 {
		return 0, false
	}
	return count, true
}
