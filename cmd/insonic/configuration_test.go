// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/schemas"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSpeakerBiographyCLIUsesSharedInputs(t *testing.T) {
	id := contracts.ID()
	read := []string{"speakers", "biography", id}
	if op, item, data, err := parseConfiguration(read); err != nil || op != "speakers.biography" || item != id || data != nil {
		t.Fatalf("unexpected biography read %q, %q, %s, %v", op, item, data, err)
	}
	if _, err := parseInvocation([]string{"speakers", "biography-import", id}); err == nil {
		t.Fatal("biography import accepted no input file")
	}
	inputPath := filepath.Join(t.TempDir(), "biography.json")
	importExample, _ := schemas.InputHelp("speakers.biography-import")
	for _, one := range []struct {
		action string
		input  json.RawMessage
	}{
		{"biography", json.RawMessage(`{"expected_revision":5,"fact_offset":2,"source_offset":1,"limit":1}`)},
		{"biography-import", importExample},
	} {
		if err := os.WriteFile(inputPath, one.input, 0600); err != nil {
			t.Fatal(err)
		}
		args := []string{"speakers", one.action, id, "--input", inputPath}
		if _, err := parseInvocation(args); err != nil {
			t.Fatal(err)
		}
		op, item, data, err := parseConfiguration(args)
		if err != nil || op != "speakers."+one.action || item != id || string(data) != string(one.input) {
			t.Fatalf("unexpected biography command %q, %q, %s, %v", op, item, data, err)
		}
	}
}

func TestBiographyHumanPagingUsesObservedRevisionAndBothOffsets(t *testing.T) {
	previous := operatorContext
	defer func() { operatorContext = previous }()
	id := contracts.ID()
	operatorContext = invocation{Path: []string{"speakers", "biography"}, Args: []string{"speakers", "biography", id}}
	result := map[string]any{"speaker_id": id, "revision": 7, "next_fact_offset": 1, "fact_total": 2, "source_total": 3,
		"biography": map[string]any{"summary": "Saved café biography", "sources": []any{map[string]any{"title": "Printed notes"}}}}
	output, err := renderHuman(contracts.Response{Result: result})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`{"expected_revision":7,"fact_offset":1,"source_offset":3}`, "speakers biography " + id + " --input", "Complete JSON", "Saved café biography", "Printed notes"} {
		if !strings.Contains(output, want) {
			t.Fatalf("biography output omitted %q: %s", want, output)
		}
	}
}

func TestConfigurationCLIReadAndMutationShapes(t *testing.T) {
	id := contracts.ID()
	for _, family := range []string{"pipelines", "speakers", "terms"} {
		for _, args := range [][]string{{family, "list"}, {family, "show", id}} {
			op, item, raw, err := parseConfiguration(args)
			if err != nil || op != family+"."+args[1] || len(raw) != 0 || (args[1] == "show" && item != id) {
				t.Fatalf("%v: %s %s %s %v", args, op, item, raw, err)
			}
		}
		for _, args := range [][]string{{family, "set", id}, {family, "show"}, {family, "list", id}, {family, "unknown", id}} {
			if _, _, _, err := parseConfiguration(args); err == nil {
				t.Fatalf("invalid arguments admitted: %v", args)
			}
		}
	}
	path := filepath.Join(t.TempDir(), "input.json")
	write := func(raw string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(`{"max_hint_bytes":200,"speaker_ids":[]}`)
	op, item, raw, err := parseConfiguration([]string{"terms", "compile", "--input", path})
	if err != nil || op != "terms.compile" || item != "" || !json.Valid(raw) {
		t.Fatal(op, item, string(raw), err)
	}
	if _, _, _, err := parseConfiguration([]string{"terms", "compile", id, "--input", path}); err == nil {
		t.Fatal("compile accepted item identity")
	}
	write(`{"max_hint_bytes":200,"max_hint_bytes":500}`)
	if _, _, _, err := parseConfiguration([]string{"terms", "compile", "--input", path}); err == nil {
		t.Fatal("duplicate input keys admitted")
	}
	write(`{"expected_revision":0,"speaker":{"id":"` + id + `","name":"Example Person"},"aliases":[]}`)
	if _, _, _, err := parseConfiguration([]string{"speakers", "set", id, "--input", path}); err != nil {
		t.Fatal(err)
	}
	write(`{"expected_revision":0,"speaker":{"id":"` + id + `","name":"Example Person"},"aliases":[],"unexpected":true}`)
	if _, _, _, err := parseConfiguration([]string{"speakers", "set", id, "--input", path}); err == nil {
		t.Fatal("unknown mutation data admitted")
	}
}
