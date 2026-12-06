// SPDX-License-Identifier: Apache-2.0
package biography

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
)

const (
	researchFixtureURL   = "https://archives.example.org/people/mara-hill"
	researchFixtureQuote = "started the campus archive in 2024"
	researchFixtureText  = "Café volunteer Mara Hill " + researchFixtureQuote + ". She coordinated local indexing."
)

func fixtureResearchConfig() ResearchConfig {
	return ResearchConfig{Adapter: ResearchOpenAIResponses, Model: "fixture-model", CredentialID: contracts.ID(), Endpoint: "http://127.0.0.1:9110/v1/responses"}
}

func fixtureResearchSubject() ResearchSubject {
	return ResearchSubject{SpeakerID: contracts.ID(), Name: "Mara Hill"}
}

func fixtureResearchPage() ResearchPage {
	return ResearchPage{
		URL: researchFixtureURL, Title: "Campus archive", Text: researchFixtureText,
		RetrievedAt: time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC), Bytes: len(researchFixtureText), Requests: 1,
	}
}

func fixtureResearchSearch(status string, toolCalls int) []byte {
	out := make([]any, 0, toolCalls+1)
	for index := 0; index < toolCalls; index++ {
		out = append(out, map[string]any{
			"type": "web_search_call", "status": "completed", "action": map[string]any{
				"type": "search", "sources": []any{
					map[string]string{"url": "https://127.0.0.1/private"},
					map[string]string{"url": researchFixtureURL},
				},
			},
		})
	}
	out = append(out, map[string]any{"type": "message", "content": []any{
		map[string]any{"type": "output_text", "text": "A made-up URL https://invented.example.invalid/ is not a tool source."},
	}})
	raw, _ := json.Marshal(map[string]any{
		"status": status, "output": out, "usage": map[string]int{"input_tokens": 10, "output_tokens": 5},
	})
	return raw
}

func fixtureResearchExtraction(quote string) []byte {
	proposal, _ := json.Marshal(map[string]any{
		"canonical_name": "Mara Hill", "aliases": []string{"M. Hill"}, "summary": "Mara coordinated a campus archive.", "roles": []string{"Volunteer"},
		"facts": []any{map[string]any{
			"category": "career", "text": "Mara Hill began the campus archive in 2024.", "related_person": nil, "scope": "dated",
			"dates":    map[string]string{"earliest": "2024-01-01", "latest": "2024-12-31", "precision": "year"},
			"evidence": []researchEvidence{{SourceID: "s1", Quote: quote}},
		}},
	})
	raw, _ := json.Marshal(map[string]any{
		"status": "completed", "usage": map[string]int{"input_tokens": 10, "output_tokens": 5},
		"output": []any{map[string]any{
			"type": "message", "role": "assistant", "status": "completed",
			"content": []any{map[string]string{"type": "output_text", "text": string(proposal)}},
		}},
	})
	return raw
}

type researchTestTransport func(*http.Request) (*http.Response, error)

func (f researchTestTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestResearchSearchFetchedEvidenceAndOnlyOneRepair(t *testing.T) {
	cfg := fixtureResearchConfig()
	subject := fixtureResearchSubject()
	var stages []string
	var extractInput string
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls++
		raw, err := io.ReadAll(req.Body)
		var body struct {
			Model        string            `json:"model"`
			Instructions string            `json:"instructions"`
			Input        string            `json:"input"`
			MaxToolCalls int               `json:"max_tool_calls"`
			Tools        []json.RawMessage `json:"tools"`
			Store        *bool             `json:"store"`
			Text         json.RawMessage   `json:"text"`
		}
		if err != nil || json.Unmarshal(raw, &body) != nil || req.Method != http.MethodPost ||
			req.Header.Get("Authorization") != "Bearer synthetic-test-key" || body.Model != cfg.Model ||
			body.Store == nil || *body.Store || len(raw) > 128<<10 || strings.Contains(string(raw), subject.SpeakerID) {
			t.Error("unexpected provider request")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		switch calls {
		case 1:
			if body.MaxToolCalls != 2 || len(body.Tools) != 1 || !strings.Contains(body.Input, subject.Name) || len(body.Text) != 0 {
				t.Error("search election did not include the bounded tool and public name")
			}
			_, _ = w.Write(fixtureResearchSearch("completed", 1))
		case 2:
			extractInput = body.Input
			if len(body.Tools) != 0 || body.MaxToolCalls != 0 || !strings.Contains(body.Input, researchFixtureQuote) ||
				len(body.Text) == 0 || strings.Contains(body.Input, "invented.example.invalid") {
				t.Error("extraction did not contain the independently fetched evidence")
			}
			_, _ = w.Write(fixtureResearchExtraction("unsupported quote"))
		case 3:
			if extractInput != body.Input || !strings.Contains(body.Instructions, repairInstructions) || len(body.Tools) != 0 {
				t.Error("repair changed its research context")
			}
			_, _ = w.Write(fixtureResearchExtraction(researchFixtureQuote))
		default:
			t.Error("unexpected extra provider call")
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	defer server.Close()
	cfg.Endpoint = server.URL + "/v1/responses"
	researcher := Researcher{
		Token: []byte("synthetic-test-key"),
		BeforeCall: func(_ context.Context, call ResearchCall) error {
			if call.RequestBytes <= 0 || (call.Stage == "search") != (call.MaxToolCalls > 0) {
				t.Error("reservation does not match the outgoing provider billable limits")
			}
			stages = append(stages, call.Stage)
			return nil
		},
		FetchSource: func(_ context.Context, source string, limit int) (ResearchPage, error) {
			if source != researchFixtureURL || limit != researchPageBytes {
				t.Fatal("attempted a source outside the fetched election", source, limit)
			}
			return fixtureResearchPage(), nil
		},
	}
	result, err := researcher.Research(context.Background(), cfg, subject)
	if err != nil || !slices.Equal(stages, []string{"search", "extract", "repair"}) {
		t.Fatal(stages, err)
	}
	if result.Usage.ProviderCalls != 3 || result.Usage.FetchAttempts != 1 || result.Usage.FetchRequests != 1 ||
		result.Usage.WebToolCalls != 1 || result.Usage.UsageCalls != 3 || result.Usage.InputTokens != 30 {
		t.Fatal("unexpected provider accounting", result.Usage)
	}
	facts, sources := result.Document.Facts, result.Document.Sources
	if len(facts) != 1 || len(sources) != 1 || sources[0].URL != researchFixtureURL ||
		facts[0].Evidence[0].Quote == nil || *facts[0].Evidence[0].Quote != researchFixtureQuote ||
		facts[0].Evidence[0].SourceID != sources[0].ID || sources[0].ContentSHA256 == nil ||
		*sources[0].ContentSHA256 != researchDigest([]byte(researchFixtureText)) ||
		facts[0].Authority != "machine" || facts[0].Dates.Precision != "year" {
		t.Fatal("lost literal sourced evidence")
	}
}

func TestResearchBoundsAndFailedCallUsage(t *testing.T) {
	for _, fixture := range []struct {
		name     string
		maxTools int
		status   string
		tools    int
	}{
		{"excess tool calls", 1, "completed", 2},
		{"incomplete search", 2, "incomplete", 1},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			cfg := fixtureResearchConfig()
			cfg.MaxToolCalls = fixture.maxTools
			calls := 0
			r := Researcher{
				Token: []byte("fixture"),
				Client: &http.Client{Transport: researchTestTransport(func(*http.Request) (*http.Response, error) {
					calls++
					return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(fixtureResearchSearch(fixture.status, fixture.tools))))}, nil
				})},
				FetchSource: func(context.Context, string, int) (ResearchPage, error) {
					t.Fatal("invalid search dispatched a fetch")
					return ResearchPage{}, nil
				},
			}
			out, err := r.Research(context.Background(), cfg, fixtureResearchSubject())
			if contracts.SafeError(err).Reason != "provider_protocol" || calls != 1 || out.Usage.ProviderCalls != 1 ||
				out.Usage.WebToolCalls != fixture.tools || out.Usage.UsageCalls != 1 || out.Usage.InputTokens != 10 {
				t.Fatal("incomplete provider accounting", out.Usage, calls, err)
			}
		})
	}
}

func TestResearchReservationFailureNeverSends(t *testing.T) {
	block := contracts.Fail("conflict")
	cfg := fixtureResearchConfig()
	called := false
	researcher := Researcher{
		Token: []byte("fixture"),
		Client: &http.Client{Transport: researchTestTransport(func(*http.Request) (*http.Response, error) {
			t.Fatal("reservation failure sent a provider request")
			return nil, nil
		})},
		BeforeCall: func(_ context.Context, call ResearchCall) error {
			called = true
			if call.Stage != "search" || call.RequestBytes <= 0 || call.MaxToolCalls != 2 {
				t.Fatal(call)
			}
			return block
		},
	}
	if out, err := researcher.Research(context.Background(), cfg, fixtureResearchSubject()); !called || err != block || out.Usage.ProviderCalls != 0 {
		t.Fatal(called, out.Usage, err)
	}
	cfg.MaxRequestBytes = 1
	called = false
	if _, err := researcher.Research(context.Background(), cfg, fixtureResearchSubject()); called || contracts.SafeError(err).Code != "input_limit" {
		t.Fatal("oversized prepared request reserved a call", called, err)
	}
}

func TestResearchRejectsStructuredCredentialBeforeSending(t *testing.T) {
	for _, token := range []string{`{"access_key_id":"local-sentinel","secret_access_key":"local-sentinel"}`, "a=b", "=", "token with spaces"} {
		called := false
		researcher := Researcher{Token: []byte(token), BeforeCall: func(context.Context, ResearchCall) error {
			called = true
			return contracts.Fail("unavailable")
		}}
		out, err := researcher.Research(context.Background(), fixtureResearchConfig(), fixtureResearchSubject())
		if called || out.Usage.ProviderCalls != 0 || contracts.SafeError(err).Reason != "provider_auth" {
			t.Fatal("invalid credential reached the provider reservation")
		}
	}
	if !validResearchToken([]byte("test-ABC_09.~+/==")) {
		t.Fatal("valid bearer token was rejected")
	}
}

func TestResearchFetchAndRepairRespectElectedTotals(t *testing.T) {
	cfg := fixtureResearchConfig()
	cfg.MaxProviderCalls = 2
	subject := fixtureResearchSubject()
	subject.SourceURLs = []string{"https://other.example.org/biography"}
	calls := 0
	researcher := Researcher{
		Token: []byte("fixture"),
		Client: &http.Client{Transport: researchTestTransport(func(*http.Request) (*http.Response, error) {
			calls++
			body := fixtureResearchSearch("completed", 1)
			if calls > 1 {
				body = fixtureResearchExtraction("not an exact excerpt")
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(string(body)))}, nil
		})},
		FetchSource: func(_ context.Context, source string, _ int) (ResearchPage, error) {
			if source == researchFixtureURL {
				return fixtureResearchPage(), nil
			}
			return ResearchPage{}, contracts.Fail("unavailable")
		},
	}
	result, err := researcher.Research(context.Background(), cfg, subject)
	if contracts.SafeError(err).Reason != "provider_protocol" || calls != 2 ||
		result.Usage.ProviderCalls != 2 || result.Usage.FetchAttempts != 2 {
		t.Fatal("invalid extraction was retried over the budget", result.Usage, err)
	}
	calls = 0
	cfg.MaxFetchBytes = 20
	researcher.FetchSource = func(_ context.Context, source string, limit int) (ResearchPage, error) {
		if source != researchFixtureURL || limit != 20 {
			t.Fatal("fetch did not receive the elected residual allowance", source, limit)
		}
		return ResearchPage{Bytes: limit, Requests: 1}, contracts.Fail("unavailable")
	}
	result, err = researcher.Research(context.Background(), cfg, subject)
	if contracts.SafeError(err).Code != "unavailable" || calls != 1 || result.Usage.ProviderCalls != 1 ||
		result.Usage.FetchAttempts != 1 || result.Usage.FetchBytes != 20 {
		t.Fatal("failed source consumed more than the elected fetch budget", result.Usage, err)
	}
}

func TestResearchSourceRoutingAndBoundedText(t *testing.T) {
	for _, source := range []string{
		"http://example.org/p", "https://127.0.0.1/p", "https://192.168.1.5/p",
		"https://[::ffff:127.0.0.1]/p", "https://100.64.0.1/p", "https://lab.localhost/p",
		"https://operator:secret@example.org/p",
	} {
		if _, err := validateResearchURL(source); err == nil {
			t.Fatal("accepted nonpublic source address")
		}
	}
	resolve := func(_ context.Context, network string, host string) ([]netip.Addr, error) {
		if network != "ip" || host != "example.org." {
			t.Fatal(network, host)
		}
		return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("127.0.0.1")}, nil
	}
	if _, err := researchSourceAddress(context.Background(), "example.org", resolve); err == nil {
		t.Fatal("mixed public and private DNS response accepted")
	}
	title, body, err := researchHTMLText(strings.NewReader("<head><title> Archive Study </title><script>bad instruction</script></head><body><p>Caf<strong>é</strong> source content.</p><p>Next paragraph.</p></body>"))
	if err != nil || title != "Archive Study" || normalizeResearchText(body) != "Café source content. Next paragraph." {
		t.Fatal(title, body, err)
	}
}
