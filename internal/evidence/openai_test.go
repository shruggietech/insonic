// SPDX-License-Identifier: Apache-2.0
package evidence

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
)

func hostedConfig() Config {
	return Config{Adapter: OpenAIResponses, Model: "fixture-gpt", CredentialID: contracts.ID()}
}

func TestOpenAIElectionRequiresExplicitModelAndCredential(t *testing.T) {
	cfg, err := Normalize(hostedConfig())
	if err != nil || cfg.Endpoint != openAIResponsesURL || cfg.MaxCalls != DefaultHostedCalls {
		t.Fatal(cfg, err)
	}
	for name, edit := range map[string]func(*Config){
		"no model":      func(c *Config) { c.Model = "" },
		"no credential": func(c *Config) { c.CredentialID = "" },
		"remote HTTP":   func(c *Config) { c.Endpoint = "http://provider.invalid/v1/responses" },
		"large budget":  func(c *Config) { c.MaxCalls = MaximumHostedCalls + 1 },
		"local budget": func(c *Config) {
			c.Adapter, c.Model, c.CredentialID, c.MaxCalls = "cue-statement", "", "", 1
		},
	} {
		t.Run(name, func(t *testing.T) {
			cfg := hostedConfig()
			edit(&cfg)
			if _, err := Normalize(cfg); err == nil {
				t.Fatal("accepted invalid election")
			}
		})
	}
}

func TestHostedPlanFitsFullRequestAndSeparatesWholeCues(t *testing.T) {
	cfg := hostedConfig()
	cfg.WindowCues, cfg.OverlapCues = 1, 2
	text := strings.Repeat("Quote \"a\" <tag> \\ 東京\tline\n", 10)
	cues := []Cue{{ID: "one", Text: text}, {ID: "two", Text: "nearby"}, {ID: "six", Text: text}}
	maximum, err := openAIRequest(HostedChunk{Targets: cues[2:], Context: cues[1:2]}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxChunkBytes = len(maximum)
	chunks, err := PlanHosted(cues, cfg)
	if err != nil || len(chunks) != 3 {
		t.Fatal(chunks, err)
	}
	for index, chunk := range chunks {
		if chunk.Index != index || len(chunk.Targets) != 1 ||
			chunk.Targets[0].ID != cues[index].ID || chunk.Targets[0].Text != cues[index].Text {
			t.Fatalf("modified targets for chunk %d: %+v", index, chunk.Targets)
		}
		body, err := openAIRequest(chunk, cfg)
		if err != nil || len(body) != chunk.RequestBytes || len(body) > cfg.MaxChunkBytes || hostedDigest(body) != chunk.RequestDigest {
			t.Fatal(chunk, err)
		}
	}
	last := chunks[2]
	if len(last.Context) != 1 || last.Context[0].ID != "two" || last.RequestBytes != cfg.MaxChunkBytes {
		t.Fatal("did not retain exactly the closest fitting context", last)
	}
	cfg.MaxCalls = 2
	if _, err := PlanHosted(cues, cfg); err == nil {
		t.Fatal("accepted a plan larger than the entire call allowance")
	}
	single, err := openAIRequest(HostedChunk{Targets: cues[:1]}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	cfg.MaxChunkBytes = len(single) - 1
	if _, err := PlanHosted(cues[:1], cfg); err == nil {
		t.Fatal("accepted a complete cue whose request would exceed its budget")
	}
}

type openAITestTransport func(*http.Request) (*http.Response, error)

func (f openAITestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type openAITestSecret struct{}

func (openAITestSecret) Resolve(context.Context, string) ([]byte, error) {
	return []byte("synthetic-test-credential"), nil
}
func (openAITestSecret) Status(context.Context, string) (string, error) { return "available", nil }

type openAIRejectedTestSecret struct{}

func (openAIRejectedTestSecret) Resolve(context.Context, string) ([]byte, error) {
	return []byte("malformed bearer\r\nvalue"), nil
}
func (openAIRejectedTestSecret) Status(context.Context, string) (string, error) {
	return "available", nil
}

const openAITestAssertion = `{"subject":"courier","relation":"placed","object":"copper key","polarity":"positive","modality":"asserted","conditions":[],"cue_ids":["target"]}`

func openAITestResponse(status, contentType, text string) []byte {
	raw, _ := json.Marshal(map[string]any{
		"status": status, "usage": map[string]any{"input_tokens": 71, "output_tokens": 23},
		"output": []any{
			map[string]any{"type": "reasoning", "summary": []any{}},
			map[string]any{"type": "message", "role": "assistant", "status": "completed",
				"content": []any{map[string]any{"type": contentType, "text": text}}},
		},
	})
	return raw
}

func TestOpenAIAdapterUsesBoundedElectedTransport(t *testing.T) {
	cfg := hostedConfig()
	cfg.Endpoint = "http://127.0.0.1:4567/v1/responses"
	cfg.WindowCues, cfg.OverlapCues = 1, 1
	chunks, err := PlanHosted([]Cue{
		{ID: "context", Text: "The courier arrived."},
		{ID: "target", Text: "He placed the copper key inside.", Timed: true, StartMS: 1000, EndMS: 2000, Voices: []string{"local-voice"}},
	}, cfg)
	if err != nil || len(chunks) != 2 {
		t.Fatal(chunks, err)
	}
	var sent int
	provider := OpenAIAdapter{Secrets: openAITestSecret{}, Client: &http.Client{Transport: openAITestTransport(func(req *http.Request) (*http.Response, error) {
		sent++
		if req.Method != http.MethodPost || req.URL.String() != cfg.Endpoint || req.Header.Get("Authorization") != "Bearer synthetic-test-credential" {
			t.Fatal("unexpected request routing")
		}
		var wire struct {
			Input           string `json:"input"`
			Model           string `json:"model"`
			MaxOutputTokens int    `json:"max_output_tokens"`
			Store           *bool  `json:"store"`
			Truncation      string `json:"truncation"`
			Text            struct {
				Format struct {
					Type   string `json:"type"`
					Strict bool   `json:"strict"`
				} `json:"format"`
			} `json:"text"`
		}
		raw, err := io.ReadAll(req.Body)
		if err != nil || json.Unmarshal(raw, &wire) != nil {
			t.Fatal("malformed request")
		}
		if hostedDigest(raw) != chunks[1].RequestDigest || len(raw) != chunks[1].RequestBytes ||
			wire.Model != cfg.Model || wire.MaxOutputTokens != OpenAIOutputTokens ||
			wire.Store == nil || *wire.Store || wire.Truncation != "disabled" ||
			wire.Text.Format.Type != "json_schema" || !wire.Text.Format.Strict {
			t.Fatal("request differs from its elected settings")
		}
		const expectedInput = `{"target_cues":[{"id":"target","text":"He placed the copper key inside."}],"context_cues":[{"id":"context","text":"The courier arrived."}]}`
		if wire.Input != expectedInput {
			t.Fatalf("unexpected source fields: %s", wire.Input)
		}
		response := openAITestResponse("completed", "output_text", `{"assertions":[`+openAITestAssertion+"]}")
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(response)))}, nil
	})}}

	result, err := provider.Extract(context.Background(), chunks[1], cfg)
	if err != nil || sent != 1 || result.RequestBytes != chunks[1].RequestBytes || result.ResponseBytes == 0 ||
		result.Usage == nil || *result.Usage != (HostedUsage{InputTokens: 71, OutputTokens: 23}) ||
		len(result.Assertions) != 1 || len(result.Assertions[0].CueIDs) != 1 || result.Assertions[0].CueIDs[0] != "target" {
		t.Fatal(result, err, sent)
	}
	changed := cfg
	changed.Model = "other-model"
	if _, err := provider.Extract(context.Background(), chunks[1], changed); err == nil || sent != 1 {
		t.Fatal("sent a modified request", err, sent)
	}
}

func TestOpenAIRejectsIncompleteOrUncitableOutput(t *testing.T) {
	targets := []Cue{{ID: "target", Timed: true, StartMS: 1, EndMS: 2}}
	for name, raw := range map[string][]byte{
		"incomplete":       openAITestResponse("incomplete", "output_text", `{"assertions":[]}`),
		"refused":          openAITestResponse("completed", "refusal", `{"assertions":[]}`),
		"foreign citation": openAITestResponse("completed", "output_text", `{"assertions":[`+strings.Replace(openAITestAssertion, `["target"]`, `["context"]`, 1)+"]}"),
		"supplied clock":   openAITestResponse("completed", "output_text", `{"assertions":[`+strings.Replace(openAITestAssertion, "{", `{"start_milliseconds":42,`, 1)+"]}"),
		"null items":       openAITestResponse("completed", "output_text", `{"assertions":null}`),
		"combined enum":    openAITestResponse("completed", "output_text", `{"assertions":[`+strings.Replace(openAITestAssertion, `"positive"`, `"positive|negative"`, 1)+"]}"),
		"duplicate key":    openAITestResponse("completed", "output_text", `{"assertions":[],"assertions":[]}`),
	} {
		t.Run(name, func(t *testing.T) {
			out, usage, err := parseOpenAIResponse(raw, targets)
			if err == nil || out != nil || usage == nil || usage.InputTokens != 71 {
				t.Fatal("accepted invalid output or lost provider usage", out, usage, err)
			}
		})
	}
	empty := []byte(`{"status":"completed","output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"{\"assertions\":[]}"}]}]}`)
	out, usage, err := parseOpenAIResponse(empty, targets)
	if err != nil || out == nil || len(out) != 0 || usage != nil {
		t.Fatal("explicit no findings with unreported usage should be accepted", out, usage, err)
	}
}

func TestOpenAIAdapterDoesNotFollowRedirectOrRetry(t *testing.T) {
	cfg := hostedConfig()
	cfg.Endpoint = "http://127.0.0.1:4567/v1/responses"
	chunks, err := PlanHosted([]Cue{{ID: "target", Text: "Generated."}}, cfg)
	if err != nil || len(chunks) != 1 {
		t.Fatal(chunks, err)
	}
	for _, tc := range []struct {
		name   string
		status int
		reason string
	}{
		{"redirect", http.StatusTemporaryRedirect, "provider_redirect"},
		{"busy", http.StatusTooManyRequests, "provider_busy"},
		{"over limit", http.StatusOK, "provider_response_limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := cfg
			cfg.MaxResponseBytes = 256
			calls := 0
			provider := OpenAIAdapter{Secrets: openAITestSecret{}, Client: &http.Client{
				Transport: openAITestTransport(func(req *http.Request) (*http.Response, error) {
					calls++
					if req.URL.String() != cfg.Endpoint {
						t.Fatal("followed provider redirect")
					}
					return &http.Response{
						StatusCode: tc.status, Header: http.Header{"Location": {"https://other.invalid/"}},
						Body: io.NopCloser(strings.NewReader(strings.Repeat("x", 257))),
					}, nil
				}),
			}}
			_, err := provider.Extract(context.Background(), chunks[0], cfg)
			var failure *contracts.Error
			if !errors.As(err, &failure) || failure.Reason != tc.reason || calls != 1 {
				t.Fatal(calls, err)
			}
		})
	}
}

func TestOpenAIAdapterPreparesBeforeReservationAndTimeout(t *testing.T) {
	cfg := hostedConfig()
	cfg.TimeoutMS = 1000
	chunks, err := PlanHosted([]Cue{{ID: "target", Text: "Generated."}}, cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	callbackError := contracts.Fail("conflict")
	var reserved, sent int
	adapter := OpenAIAdapter{Secrets: openAITestSecret{},
		BeforeSend: func(callbackContext context.Context) error {
			if callbackContext != ctx {
				t.Fatal("reservation did not receive the original job context")
			}
			reserved++
			if reserved == 1 {
				return callbackError
			}
			return nil
		},
		Client: &http.Client{Transport: openAITestTransport(func(req *http.Request) (*http.Response, error) {
			if _, ok := req.Context().Deadline(); !ok || reserved != 2 {
				t.Fatal("dispatch started before reservation or without a timeout")
			}
			sent++
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(
				openAITestResponse("completed", "output_text", `{"assertions":[]}`))))}, nil
		})},
	}
	invalid := adapter
	invalid.Secrets = openAIRejectedTestSecret{}
	if _, err := invalid.Extract(ctx, chunks[0], cfg); err == nil || reserved != 0 || sent != 0 {
		t.Fatal("malformed bearer credential used a request slot", reserved, sent, err)
	}
	if _, err := adapter.Extract(ctx, chunks[0], cfg); err != callbackError || reserved != 1 || sent != 0 {
		t.Fatal("reservation failure was not returned directly or vetoed transport", reserved, sent, err)
	}
	if _, err := adapter.Extract(ctx, chunks[0], cfg); err != nil || reserved != 2 || sent != 1 {
		t.Fatal("did not dispatch after reservation", reserved, sent, err)
	}
}

func TestOpenAIResponseUsageMustFitCheckpoint(t *testing.T) {
	const valid = `{"status":"completed","usage":{"input_tokens":2147483647,"output_tokens":0},"output":[{"type":"message","role":"assistant","content":[{"type":"output_text","text":"{\"assertions\":[]}"}]}]}`
	_, usage, err := parseOpenAIResponse([]byte(valid), nil)
	if err != nil || usage == nil || usage.InputTokens != 2147483647 || usage.OutputTokens != 0 {
		t.Fatal("valid boundary usage was lost", usage, err)
	}
	for _, invalidCount := range []string{"2147483648", "9223372036854775808", "-1", `"unknown"`} {
		invalid := strings.Replace(valid, "2147483647", invalidCount, 1)
		assertions, usage, err := parseOpenAIResponse([]byte(invalid), nil)
		if err != nil || usage != nil || assertions == nil {
			t.Fatal("invalid telemetry spoiled accepted assertions", assertions, usage, err)
		}
	}
}
