// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/pipeline"
)

func TestPipelineTemplateProducesNewLocalPipelineSetInput(t *testing.T) {
	recognition := "base:" + contracts.ID()
	diarization := "source:models/diarization"
	directory := t.TempDir()
	args := []string{"pipelines", "template", "local-dialogue", recognition, diarization,
		"--workspace", filepath.Join(directory, "missing"), "--log-file", filepath.Join(directory, "log.jsonl")}
	code, raw := invokePipelineTemplate(t, false, args...)
	if code != 0 {
		t.Fatalf("generate pipeline exit %d: %s", code, raw)
	}
	var mutation pipelineTemplateMutation
	if err := json.Unmarshal(raw, &mutation); err != nil {
		t.Fatal(err)
	}
	if mutation.ExpectedRevision != 0 || mutation.Pipeline.Revision != 0 || mutation.Pipeline.Preset != "local" || !contracts.ValidID(mutation.Pipeline.ID) {
		t.Fatalf("template did not generate a new local pipeline: %s", raw)
	}
	if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
		t.Fatalf("template wrote files: %v, %v", entries, err)
	}
	input := filepath.Join(directory, "pipeline.json")
	if err := os.WriteFile(input, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	operation, item, _, err := parseConfiguration([]string{"pipelines", "set", mutation.Pipeline.ID, "--input", input})
	if err != nil || operation != "pipelines.set" || item != mutation.Pipeline.ID {
		t.Fatalf("pipelines set rejected generated mutation: %q, %q, %v", operation, item, err)
	}
	var definition pipeline.Definition
	if err := json.Unmarshal(mutation.Pipeline.Configuration, &definition); err != nil {
		t.Fatal(err)
	}
	if err := pipeline.Validate(mutation.Pipeline.Preset, definition); err != nil {
		t.Fatalf("pipeline runtime rejected generated configuration: %v", err)
	}
	if definition.Recognition.ModelID != recognition || definition.Recognition.Recognition.Device != "auto" ||
		definition.Diarization.ModelID != diarization || definition.Diarization.Diarization.Device != "auto" ||
		definition.Diarization.Diarization.BatchSize != 1 || definition.Windows == nil || definition.Windows.CoreUS != 180_000_000 ||
		definition.Windows.ContextUS == nil || *definition.Windows.ContextUS != 2_000_000 || definition.Windows.Concurrency != 1 {
		t.Fatalf("incorrect pipeline settings: %s", mutation.Pipeline.Configuration)
	}
	requestID := contracts.ID()
	code, raw = invokePipelineTemplate(t, false, append(args, "--json", "--request-id", requestID)...)
	var response struct {
		Kind        string                   `json:"kind"`
		Version     string                   `json:"schema_version"`
		RequestID   string                   `json:"request_id"`
		WorkspaceID string                   `json:"workspace_id"`
		Result      pipelineTemplateMutation `json:"result"`
	}
	if err := json.Unmarshal(raw, &response); err != nil || code != 0 || response.Kind != "runtime-response" ||
		response.Version != contracts.Version || response.RequestID != requestID || response.WorkspaceID != "" ||
		!contracts.ValidID(response.Result.Pipeline.ID) || mutation.Pipeline.ID == response.Result.Pipeline.ID {
		t.Fatalf("incorrect machine response, exit %d: %s, %v", code, raw, err)
	}
}

func TestPipelineTemplateRejectsUnknownNamesAndInvalidReferences(t *testing.T) {
	for _, test := range []struct {
		args []string
		want string
	}{
		{[]string{"unknown", "recognition-model", "diarization-model"}, "local-dialogue"},
		{[]string{"local-dialogue", "base:invalid", "diarization-model"}, "recognition model reference"},
		{[]string{"local-dialogue", "recognition-model", "bad reference"}, "diarization model reference"},
	} {
		code, raw := invokePipelineTemplate(t, true, append([]string{"--json", "pipelines", "template"}, test.args...)...)
		var response contracts.Response
		if err := json.Unmarshal(raw, &response); err != nil || code != 2 || response.Result != nil || response.Error == nil ||
			response.Error.Code != "invalid_request" || !strings.Contains(response.Error.Message, test.want) {
			t.Fatalf("invalid input exit %d: %s, %v", code, raw, err)
		}
	}
}

func invokePipelineTemplate(t *testing.T, captureError bool, args ...string) (int, []byte) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	descriptor := &os.Stdout
	if captureError {
		descriptor = &os.Stderr
	}
	previous := *descriptor
	*descriptor = writer
	defer func() {
		*descriptor = previous
		reader.Close()
		writer.Close()
	}()
	code := execute(args)
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return code, raw
}
