// SPDX-License-Identifier: Apache-2.0
package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/schemas"
)

func TestOriginalCLIRequests(t *testing.T) {
	mediaID, occurrenceID := contracts.ID(), contracts.ID()
	for _, args := range [][]string{
		{"media", "originals", mediaID},
		{"media", "originals", mediaID, "--after", occurrenceID},
		{"media", "originals", mediaID, "--limit", "12"},
		{"media", "export-original", occurrenceID, "exported original.wav"},
	} {
		invocation, err := parseInvocation(args)
		if err != nil {
			t.Fatal(args, err)
		}
		op, item, data, err := parseDomain(invocation.Args)
		if err != nil {
			t.Fatal(args, err)
		}
		request, err := json.Marshal(contracts.Request{Kind: "runtime-request", Version: contracts.Version,
			Operation: op, ItemID: item, Data: data, WorkspaceID: contracts.ID(), RequestID: contracts.ID()})
		if err != nil || schemas.ValidateRequest(request) != nil {
			t.Fatal(args, err, string(request), schemas.ValidateRequest(request))
		}
		if op == "media.export-original" {
			var fields map[string]string
			if err := json.Unmarshal(data, &fields); err != nil || !filepath.IsAbs(fields["destination"]) {
				t.Fatal(args, err, fields)
			}
		}
	}
}

func TestOriginalHumanOutputs(t *testing.T) {
	old := operatorContext
	t.Cleanup(func() { operatorContext = old })
	operatorContext.Path = []string{"media", "originals"}
	id := contracts.ID()
	text, err := renderHuman(contracts.Response{Result: map[string]any{
		"items": []any{map[string]any{"id": id, "filename": "录音.wav", "size_bytes": 9}}, "original_preservation": "available",
	}})
	if err != nil || !strings.Contains(text, "录音.wav") || !strings.Contains(text, "media export-original "+id) {
		t.Fatal(text, err)
	}
	text, err = renderHuman(contracts.Response{Result: map[string]any{"items": []any{}, "original_preservation": "unavailable"}})
	if err != nil || !strings.Contains(text, "No retained original is available") {
		t.Fatal(text, err)
	}
}
