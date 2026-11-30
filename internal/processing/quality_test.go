// SPDX-License-Identifier: Apache-2.0
package processing

import (
	"strings"
	"testing"
)

func TestQualitySweepsVoicesInsteadOfCountingDuplicateIntervals(t *testing.T) {
	turns := []Turn{{"A", 0, 500000}, {"A", 250000, 750000}, {"B", 500000, 1000000}, {"C", 1000000, 1100000}}
	diagnostics, err := Quality(turns, 2000000, QualityConfig{})
	if err != nil {
		t.Fatal(err)
	}
	metrics := map[string]float64{}
	counts := map[string]int64{}
	for _, d := range diagnostics {
		if d.Value != nil {
			metrics[d.Code] = *d.Value
		}
		counts[d.Code] = d.Count
	}
	if metrics["speech_coverage_fraction"] != 0.55 || metrics["overlap_fraction"] != 0.125 || counts["short_turns"] != 1 {
		t.Fatalf("quality metrics: %+v %+v", metrics, counts)
	}
	disabled := false
	if ds, err := Quality(turns, 2000000, QualityConfig{Enabled: &disabled}); err != nil || len(ds) != 0 {
		t.Fatal("disabled quality still emitted diagnostics")
	}
	if _, err := Quality([]Turn{{"A", -1, 1}}, 2000000, QualityConfig{Enabled: &disabled}); err == nil {
		t.Fatal("quality disabling bypassed timing integrity")
	}
}

func TestUnresolvedDiarizationDoesNotInferSilenceOrCoverage(t *testing.T) {
	marker := Diagnostic{Code: "speaker_clustering_unresolved", Count: 1}
	zero, threshold := float64(0), float64(0.5)
	for _, enabled := range []bool{false, true} {
		result, err := ApplyDiarizationQuality(DiarizationResult{Diagnostics: []Diagnostic{
			marker, {Code: "no_speech", Count: 1}, {Code: "speech_coverage_fraction", Value: &zero},
		}}, 1000000, &QualityConfig{Enabled: &enabled, MinSpeechCoverage: &threshold})
		if err != nil || result.NoSpeech || len(result.Turns) != 0 || len(result.Diagnostics) != 1 || result.Diagnostics[0] != marker {
			t.Fatalf("unresolved clustering became a measured condition: %+v %v", result, err)
		}
	}
	for _, result := range []DiarizationResult{
		{NoSpeech: true, Diagnostics: []Diagnostic{marker}},
		{Turns: []Turn{{"fallback", 0, 1000000}}, Diagnostics: []Diagnostic{marker}},
		{Diagnostics: []Diagnostic{marker, marker}},
		{Diagnostics: []Diagnostic{{Code: "speaker_clustering_unresolved", Count: 2}}},
	} {
		if _, err := ApplyDiarizationQuality(result, 1000000, nil); err == nil {
			t.Fatalf("contradictory unresolved-clustering result accepted: %+v", result)
		}
	}
}

func TestRecognitionProjectionAndHints(t *testing.T) {
	mapping := SourceMap{StartNumerator: "1", StartDenominator: "3", SampleRate: 16000, SampleCount: 16000}
	r, err := RecognitionFromSegments([]RecognitionSegment{{StartUS: 0, EndUS: 500000, Text: "hello"}}, false, mapping)
	if err != nil || !strings.Contains(string(r.SRT), "00:00:00,334 --> 00:00:00,833") {
		t.Fatal("source clock not projected conservatively")
	}
	if _, err := RecognitionFromSegments([]RecognitionSegment{{StartUS: 0, EndUS: 1000001, Text: "hello"}}, false, mapping); err == nil {
		t.Fatal("out of range segment accepted")
	}
	if _, err := ValidateRecognitionOptions(RecognitionOptions{Hints: []string{strings.Repeat("x", 201)}}, 200); err == nil {
		t.Fatal("hint truncation accepted silently")
	}
	if _, err := ValidateRecognitionOptions(RecognitionOptions{Hints: []string{"name"}, ContextDigest: strings.Repeat("0", 64)}, 200); err == nil {
		t.Fatal("mismatched frozen context accepted")
	}
	if opts, err := ValidateRecognitionOptions(RecognitionOptions{Hints: []string{"name"}}, 200); err != nil || opts.ContextDigest != HintsDigest([]string{"name"}) {
		t.Fatal("hint digest not normalized")
	}
}
