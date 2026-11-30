// SPDX-License-Identifier: Apache-2.0
package main

import "strings"

func humanOriginalSummary(b *humanBuffer, result map[string]any) bool {
	switch strings.Join(operatorContext.Path, " ") {
	case "media originals":
		if result["original_preservation"] == "unavailable" {
			b.line("No retained original is available for this recording.")
			return true
		}
		items, ok := result["items"].([]any)
		if !ok {
			return false
		}
		b.line("Original occurrences in this page: %d", len(items))
		for i, raw := range items {
			if i >= 12 {
				b.line("Complete occurrence page: %s", invocationJSONCommand())
				break
			}
			item, _ := raw.(map[string]any)
			id := humanValue(item["id"])
			b.line("%s | %s | %s bytes", id, humanValue(item["filename"]), humanValue(item["size_bytes"]))
			if i == 0 {
				b.line("Export: %s", commandFor("media export-original "+id+" "+quoteCLI("DESTINATION_FILE")))
			}
		}
		humanOrdinaryPaging(b, result)
		return true
	case "media export-original":
		humanExactField(b, "destination", result["destination"])
		humanExactField(b, "occurrence_id", result["occurrence_id"])
		humanExactField(b, "sha256", result["sha256"])
		humanExactField(b, "size_bytes", result["size_bytes"])
		return true
	}
	return false
}
