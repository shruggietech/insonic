// SPDX-License-Identifier: Apache-2.0
package evidence

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/shruggietech/insonic/internal/contracts"
)

const (
	OpenAIResponses    = "openai-responses"
	OpenAIOutputTokens = 4096
	DefaultHostedCalls = 256
	MaximumHostedCalls = 4096
	openAIResponsesURL = "https://api.openai.com/v1/responses"
)

// HostedChunk references the original cues. The exact request bytes are
// recomputed for dispatch so a recording-wide duplicate buffer is unnecessary.
type HostedChunk struct {
	Index         int
	Targets       []Cue
	Context       []Cue
	RequestBytes  int
	RequestDigest string
}

func normalizeOpenAI(cfg Config) (Config, error) {
	if cfg.Endpoint == "" {
		cfg.Endpoint = openAIResponsesURL
	}
	if cfg.MaxCalls == 0 {
		cfg.MaxCalls = DefaultHostedCalls
	}
	if cfg.MaxCalls < 1 || cfg.MaxCalls > MaximumHostedCalls || strings.TrimSpace(cfg.Model) == "" || cfg.Model != strings.TrimSpace(cfg.Model) || !contracts.ValidID(cfg.CredentialID) {
		return cfg, contracts.Fail("invalid_request")
	}
	return cfg, ValidateHTTP(cfg)
}

// PlanHosted elects one disjoint set of target cues per request. The closest
// preceding cues provide context within the remaining byte and cue allowance.
func PlanHosted(cues []Cue, cfg Config) ([]HostedChunk, error) {
	cfg, err := Normalize(cfg)
	if err != nil || cfg.Adapter != OpenAIResponses {
		return nil, contracts.Fail("invalid_request")
	}
	base, err := openAIRequest(HostedChunk{}, cfg)
	if err != nil {
		return nil, err
	}
	available := cfg.MaxChunkBytes - len(base)
	sizes := make([]int, len(cues))
	seen := make(map[string]bool, len(cues))
	for index, cue := range cues {
		if cue.ID == "" || seen[cue.ID] || !utf8.ValidString(cue.ID) || !utf8.ValidString(cue.Text) {
			return nil, contracts.Fail("invalid_request")
		}
		seen[cue.ID] = true
		// A complete target has at least its literal bytes on the wire.
		if len(cue.Text)+len(cue.ID) > available {
			return nil, contracts.Fail("input_limit")
		}
		encoded, err := json.Marshal(openAICue{ID: cue.ID, Text: cue.Text})
		if err != nil {
			return nil, contracts.Fail("invalid_request")
		}
		// The cue object is escaped again as part of the request's input string.
		quoted, err := json.Marshal(string(encoded))
		if err != nil {
			return nil, contracts.Fail("invalid_request")
		}
		sizes[index] = len(quoted) - 2
	}
	chunks := []HostedChunk{}
	for start := 0; start < len(cues); {
		if len(chunks) == cfg.MaxCalls {
			return nil, contracts.Fail("input_limit")
		}
		size, end := len(base), start
		for end < len(cues) && end-start < cfg.WindowCues {
			next := sizes[end]
			if end > start {
				next++
			}
			if size+next > cfg.MaxChunkBytes {
				break
			}
			size += next
			end++
		}
		if end == start {
			return nil, contracts.Fail("input_limit")
		}
		firstContext := start
		for firstContext > 0 && start-firstContext < cfg.OverlapCues {
			next := sizes[firstContext-1]
			if firstContext < start {
				next++
			}
			if size+next > cfg.MaxChunkBytes {
				break
			}
			size += next
			firstContext--
		}
		chunk := HostedChunk{
			Index:   len(chunks),
			Targets: cues[start:end:end],
			Context: cues[firstContext:start:start],
		}
		raw, err := openAIRequest(chunk, cfg)
		if err != nil {
			return nil, err
		}
		if len(raw) > cfg.MaxChunkBytes {
			return nil, contracts.Fail("input_limit")
		}
		chunk.RequestBytes = len(raw)
		chunk.RequestDigest = hostedDigest(raw)
		chunks = append(chunks, chunk)
		start = end
	}
	return chunks, nil
}

func hostedDigest(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
