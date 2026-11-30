// SPDX-License-Identifier: Apache-2.0
package schemas

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/shruggietech/insonic/internal/contracts"
)

func TestAnswerSynthesisSchemaIsCompleteAndStrict(t *testing.T) {
	id := contracts.ID()
	raw, err := AnswerSynthesisSchemaBytes(id)
	if err != nil || bytes.Contains(raw, []byte("\"$ref\"")) {
		t.Fatal("incomplete schema", err)
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertFormat()
	compiler.UseLoader(offlineLoader{})
	if err = compiler.AddResource("urn:answer:test", doc); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile("urn:answer:test")
	if err != nil {
		t.Fatal(err)
	}
	valid := map[string]any{"version": contracts.Version, "package_id": id, "state": "insufficient", "claims": []any{map[string]any{"id": "one", "kind": "paraphrase", "text": "Unknown.", "support": "unsupported", "uncertainty": "No evidence."}}, "limitations": []any{"No evidence."}}
	if err = schema.Validate(valid); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"version", "package", "limitations", "kind", "uncertainty", "state", "reference", "excessive"} {
		t.Run(mode, func(t *testing.T) {
			clone, _ := json.Marshal(valid)
			var bad map[string]any
			json.Unmarshal(clone, &bad)
			claim := bad["claims"].([]any)[0].(map[string]any)
			switch mode {
			case "version":
				bad["version"] = "1"
			case "package":
				bad["package_id"] = contracts.ID()
			case "limitations":
				bad["limitations"] = []any{map[string]any{"text": "private-sentinel"}}
			case "kind":
				delete(claim, "kind")
			case "uncertainty":
				claim["uncertainty"] = nil
			case "state":
				bad["state"] = "cancelled"
			case "reference":
				claim["citations"] = []any{map[string]any{"evidence_id": "one", "reference": "source:private-sentinel", "quote": "Monday"}}
			case "excessive":
				claims := make([]any, 129)
				for i := range claims {
					claims[i] = claim
				}
				bad["claims"] = claims
			}
			if schema.Validate(bad) == nil {
				t.Fatal("invalid generation shape accepted")
			}
			if mode != "package" {
				body, _ := json.Marshal(bad)
				e := ValidateAnswerSynthesis(body)
				if e == nil {
					t.Fatal("runtime accepted invalid generation shape")
				}
				safe, _ := json.Marshal(contracts.SafeError(e))
				if strings.Contains(string(safe), "private-sentinel") {
					t.Fatal("provider value leaked")
				}
			}
		})
	}
}

func TestOllamaAnswerSynthesisRequiresCompactCitations(t *testing.T) {
	id := contracts.ID()
	digest := strings.Repeat("a", 64)
	body := fmt.Sprintf(`{"version":%q,"package_id":%q,"state":"complete","claims":[
		{"id":"one","kind":"quote","text":"Monday","support":"supported",
		"citations":[{"evidence_id":"e-1","quote":"Monday"}]}
	]}`, contracts.Version, id)
	if err := ValidateOllamaAnswerSynthesis([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if ValidateAnswerSynthesis([]byte(body)) == nil {
		t.Fatal("HTTP synthesis accepted a citation without its reference")
	}
	reference := fmt.Sprintf(`"reference":{"workspace_id":%q,"recording_id":%q,
		"recording_revision":"1","document_digest":%q,"source_digest":%q,
		"source_map_digest":%q,"identity_digest":%q,"cue_id":"one","ordinal":"0"},`,
		contracts.ID(), contracts.ID(), digest, digest, digest, digest)
	full := strings.Replace(body, `"evidence_id":`, reference+`"evidence_id":`, 1)
	if err := ValidateAnswerSynthesis([]byte(full)); err != nil {
		t.Fatal(err)
	}
	unsupported := fmt.Sprintf(`{"version":%q,"package_id":%q,"state":"insufficient","claims":[
		{"id":"one","kind":"paraphrase","text":"Unknown","support":"unsupported",
		"uncertainty":"No matching evidence.","citations":[]}
	]}`, contracts.Version, id)
	if err := ValidateOllamaAnswerSynthesis([]byte(unsupported)); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ name, body string }{
		{"full reference", full},
		{"null reference", strings.Replace(body, `"evidence_id":`, `"reference":null,"evidence_id":`, 1)},
		{"null evidence id", strings.Replace(body, `"evidence_id":"e-1"`, `"evidence_id":null`, 1)},
		{"missing quote", strings.Replace(body, `,"quote":"Monday"`, "", 1)},
		{"missing kind", strings.Replace(body, `"kind":"quote",`, "", 1)},
		{"null claim", strings.Replace(body, `"claims":[`, `"claims":[null,`, 1)},
		{"no supported citations", strings.Replace(body, `[{"evidence_id":"e-1","quote":"Monday"}]`, "[]", 1)},
		{"missing citations array for unsupported claim", strings.Replace(unsupported, `,"citations":[]`, "", 1)},
		{"cancelled state", strings.Replace(body, `"state":"complete"`, `"state":"cancelled"`, 1)},
		{"wrong limitations type", strings.Replace(body, `"claims":[`, `"limitations":null,"claims":[`, 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if ValidateOllamaAnswerSynthesis([]byte(tc.body)) == nil {
				t.Fatal("invalid native generation shape accepted")
			}
		})
	}

	schema, err := compileSynthesisSchema(func(string) ([]byte, error) {
		return OllamaAnswerSynthesisSchemaBytes(id)
	})
	if err != nil {
		t.Fatal(err)
	}
	mismatching := strings.Replace(body, id, contracts.ID(), 1)
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(mismatching))
	if err != nil {
		t.Fatal(err)
	}
	if schema.Validate(doc) == nil {
		t.Fatal("native request schema accepted another package identity")
	}
}
