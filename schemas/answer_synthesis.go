// SPDX-License-Identifier: Apache-2.0
package schemas

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/shruggietech/insonic/internal/contracts"
)

// AnswerSynthesisSchemaBytes specializes the packaged answer contract for one
// generation. It contains no remote or dangling references. Public historical
// answer envelopes retain their separate compatibility rules.
func AnswerSynthesisSchemaBytes(packageID string) ([]byte, error) {
	return answerSynthesisSchemaBytes(packageID, false)
}

// OllamaAnswerSynthesisSchemaBytes specializes the generation shape so native
// Ollama returns evidence IDs and quotes. Insonic supplies each full reference.
func OllamaAnswerSynthesisSchemaBytes(packageID string) ([]byte, error) {
	return answerSynthesisSchemaBytes(packageID, true)
}

func answerSynthesisSchemaBytes(packageID string, compactCitations bool) ([]byte, error) {
	raw, err := registry.ReadFile("v" + contracts.Version + "/answer-evidence.schema.json")
	if err != nil {
		return nil, err
	}
	var doc map[string]any
	if err = json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	defs := doc["$defs"].(map[string]any)
	envelope := defs["envelope"].(map[string]any)
	properties := envelope["properties"].(map[string]any)
	if packageID != "" {
		properties["package_id"].(map[string]any)["const"] = packageID
	}
	properties["state"].(map[string]any)["enum"] = []string{"complete", "partial", "insufficient"}
	properties["claims"].(map[string]any)["maxItems"] = 128
	claim := defs["claim"].(map[string]any)
	claim["required"] = append(claim["required"].([]any), "kind")
	if compactCitations {
		claim["required"] = append(claim["required"].([]any), "citations")
		citation := defs["citation"].(map[string]any)
		delete(citation["properties"].(map[string]any), "reference")
		citation["required"] = slices.DeleteFunc(citation["required"].([]any), func(field any) bool {
			return field == "reference"
		})
		citation["description"] = "A retained evidence member and exact source quote. Insonic resolves the full citation reference."
	}
	var expand func(any, int) (any, error)
	expand = func(value any, depth int) (any, error) {
		if depth > 32 {
			return nil, errors.New("answer schema reference depth exceeded")
		}
		switch n := value.(type) {
		case map[string]any:
			out := map[string]any{}
			if ref, ok := n["$ref"].(string); ok {
				if !strings.HasPrefix(ref, "#/$defs/") {
					return nil, errors.New("answer schema reference is not local")
				}
				target, ok := defs[strings.TrimPrefix(ref, "#/$defs/")]
				if !ok {
					return nil, errors.New("answer schema reference is missing")
				}
				expanded, err := expand(target, depth+1)
				if err != nil {
					return nil, err
				}
				out = expanded.(map[string]any)
			}
			for key, child := range n {
				if key == "$ref" || key == "examples" {
					continue
				}
				expanded, err := expand(child, depth+1)
				if err != nil {
					return nil, err
				}
				out[key] = expanded
			}
			return out, nil
		case []any:
			out := make([]any, len(n))
			for i, child := range n {
				expanded, err := expand(child, depth+1)
				if err != nil {
					return nil, err
				}
				out[i] = expanded
			}
			return out, nil
		default:
			return value, nil
		}
	}
	expanded, err := expand(envelope, 0)
	if err != nil {
		return nil, err
	}
	return json.Marshal(expanded)
}

var synthesisSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileSynthesisSchema(AnswerSynthesisSchemaBytes)
})

var ollamaSynthesisSchema = sync.OnceValues(func() (*jsonschema.Schema, error) {
	return compileSynthesisSchema(OllamaAnswerSynthesisSchemaBytes)
})

func compileSynthesisSchema(schemaBytes func(string) ([]byte, error)) (*jsonschema.Schema, error) {
	raw, err := schemaBytes("")
	if err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	compiler.UseLoader(offlineLoader{})
	const resource = "urn:insonic:answer-synthesis"
	if err = compiler.AddResource(resource, doc); err != nil {
		return nil, err
	}
	return compiler.Compile(resource)
}

// ValidateAnswerSynthesis checks raw types before Go decoding can erase nulls.
// Package identity and citation semantics are checked against current authority
// by the answer validator, independently of this generation shape.
func ValidateAnswerSynthesis(data []byte) error {
	return validateSynthesis(data, synthesisSchema)
}

// ValidateOllamaAnswerSynthesis checks the native generation shape before
// Insonic attaches source references and validates their citation semantics.
func ValidateOllamaAnswerSynthesis(data []byte) error {
	return validateSynthesis(data, ollamaSynthesisSchema)
}

func validateSynthesis(data []byte, loadSchema func() (*jsonschema.Schema, error)) error {
	schema, err := loadSchema()
	if err != nil {
		return contracts.Fail("operation_failed")
	}
	if err := contracts.ValidateJSON(data); err != nil {
		return err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return inputError(err)
	}
	return inputError(schema.Validate(doc))
}
