// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"os"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/models"
	"github.com/shruggietech/insonic/internal/pipeline"
	"github.com/shruggietech/insonic/internal/processing"
)

type pipelineTemplateMutation struct {
	ExpectedRevision int64            `json:"expected_revision"`
	Pipeline         catalog.Pipeline `json:"pipeline"`
}

func pipelineTemplateCommand(name, recognition, diarization string, machine bool) int {
	if name != "local-dialogue" {
		return output(nil, argumentError("Choose the local-dialogue pipeline template."), machine)
	}
	if !models.ValidateReference(recognition) {
		return output(nil, argumentError("Provide a valid recognition model reference."), machine)
	}
	if !models.ValidateReference(diarization) {
		return output(nil, argumentError("Provide a valid diarization model reference."), machine)
	}
	mutation, err := localDialogueTemplate(recognition, diarization)
	if err != nil || machine {
		return output(mutation, err, machine)
	}
	encoded, err := json.MarshalIndent(mutation, "", "  ")
	if err != nil {
		return output(nil, err, false)
	}
	return writeHuman(string(encoded)+"\n", os.Stdout)
}

func localDialogueTemplate(recognition, diarization string) (pipelineTemplateMutation, error) {
	const coreUS = 180_000_000
	contextUS := int64(2_000_000)
	const diarizationBatch = 1
	definition := pipeline.Definition{
		Windows: &processing.WindowOptions{CoreUS: coreUS, ContextUS: &contextUS, Concurrency: 1},
		Recognition: pipeline.Stage{
			Adapter: "faster-whisper", Version: "1", Mode: "local", ModelID: recognition,
			Recognition: processing.RecognitionOptions{Device: "auto"},
		},
		Diarization: pipeline.Stage{
			Adapter: "pyannote", Version: "1", Mode: "local", ModelID: diarization,
			Diarization: processing.DiarizationOptions{Device: "auto", BatchSize: diarizationBatch},
		},
	}
	configuration, err := json.Marshal(definition)
	if err != nil {
		return pipelineTemplateMutation{}, err
	}
	return pipelineTemplateMutation{Pipeline: catalog.Pipeline{
		ID: contracts.ID(), Name: "Local dialogue", Preset: "local", Configuration: configuration,
	}}, nil
}
