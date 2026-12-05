// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
	"github.com/shruggietech/insonic/schemas"
	"os"
	"path/filepath"
	"testing"
)

func TestExtractionHelpTemplateElectsBuiltInAdapter(t *testing.T) {
	template, _ := schemas.InputHelp("evidence.extract")
	var input struct {
		Configuration evidence.Config `json:"configuration"`
	}
	if err := json.Unmarshal(template, &input); err != nil {
		t.Fatal(err)
	}
	if input.Configuration.Adapter != "cue-statement" {
		t.Fatal("help must explicitly elect the built-in extraction adapter")
	}
	if _, err := evidence.Normalize(input.Configuration); err != nil {
		t.Fatal("default help configuration fails runtime normalization", err)
	}
	request, err := json.Marshal(contracts.Request{
		Kind: "runtime-request", Version: contracts.Version, WorkspaceID: contracts.ID(), RequestID: contracts.ID(),
		Operation: "evidence.extract", ItemID: contracts.ID(), Data: template,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := schemas.ValidateRequest(request); err != nil {
		t.Fatal(err)
	}
}

func TestExploreCLIContracts(t *testing.T) {
	p := filepath.Join(t.TempDir(), "query.json")
	if e := os.WriteFile(p, []byte(`{"definition":{"mode":"normalized","operation":"text-search","filters":{"text":"source"}}}`), 0600); e != nil {
		t.Fatal(e)
	}
	cases := [][]string{{"query", "run", "--input", p}, {"timeline", "calendar"}, {"graph", "status"}, {"query", "run", "--saved", contracts.ID()}, {"query", "show", contracts.ID()}}
	for _, args := range cases {
		op, id, data, e := parseExplore(args)
		if e != nil {
			t.Fatal(args, e)
		}
		r := contracts.Request{Kind: "runtime-request", Version: contracts.Version, WorkspaceID: contracts.ID(), RequestID: contracts.ID(), Operation: op, ItemID: id, Data: data}
		raw, _ := json.Marshal(r)
		if !contracts.ExploreRequestValid(r) || schemas.ValidateRequest(raw) != nil {
			t.Fatal(args, string(raw))
		}
	}
	_, _, _, e := parseExploreAlias([]string{"search", "phrase", "--speaker", contracts.ID()})
	if e != nil {
		t.Fatal(e)
	}
	for _, args := range [][]string{{"graph", "status", "--input"}, {"query", "run", "--saved", "bad"}, {"search", "phrase", "--unsupported", "yes"}} {
		_, _, _, e := parseExplore(args)
		if args[0] == "search" {
			_, _, _, e = parseExploreAlias(args)
		}
		if e == nil {
			t.Fatal("invalid CLI accepted", args)
		}
	}
}

func TestAssistanceCLIContracts(t *testing.T) {
	p := filepath.Join(t.TempDir(), "assist.json")
	if e := os.WriteFile(p, []byte(`{"prompt":"List media","mode":"suggest"}`), 0600); e != nil {
		t.Fatal(e)
	}
	for _, args := range [][]string{{"query", "assist", "--input", p}, {"query", "assistance-show"}} {
		op, id, data, e := parseExplore(args)
		if e != nil {
			t.Fatal(e)
		}
		raw, _ := json.Marshal(contracts.Request{Kind: "runtime-request", Version: contracts.Version, WorkspaceID: contracts.ID(), RequestID: contracts.ID(), Operation: op, ItemID: id, Data: data})
		if e := schemas.ValidateRequest(raw); e != nil {
			t.Fatal(e)
		}
	}
}
