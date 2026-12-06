// SPDX-License-Identifier: Apache-2.0
package biography

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
)

const (
	ResearchOpenAIResponses = "openai-responses"
	researchEndpoint        = "https://api.openai.com/v1/responses"
	researchPageBytes       = 1 << 20
	researchPageTextBytes   = 30 << 10
	researchRedirects       = 3
)

type ResearchConfig struct {
	Adapter          string `json:"adapter"`
	Endpoint         string `json:"endpoint,omitempty"`
	Model            string `json:"model"`
	CredentialID     string `json:"credential_id"`
	TimeoutMS        int    `json:"timeout_ms,omitempty"`
	TotalTimeoutMS   int    `json:"total_timeout_ms,omitempty"`
	MaxProviderCalls int    `json:"max_provider_calls,omitempty"`
	MaxToolCalls     int    `json:"max_tool_calls,omitempty"`
	MaxRequestBytes  int    `json:"max_request_bytes,omitempty"`
	MaxResponseBytes int    `json:"max_response_bytes,omitempty"`
	MaxSources       int    `json:"max_sources,omitempty"`
	MaxFetchAttempts int    `json:"max_fetch_attempts,omitempty"`
	MaxFetchBytes    int    `json:"max_fetch_bytes,omitempty"`
}

func NormalizeResearchConfig(cfg ResearchConfig) (ResearchConfig, error) {
	if cfg.Adapter == "" {
		cfg.Adapter = ResearchOpenAIResponses
	}
	if cfg.Endpoint == "" {
		cfg.Endpoint = researchEndpoint
	}
	if cfg.Adapter != ResearchOpenAIResponses || cfg.Model != strings.TrimSpace(cfg.Model) ||
		!contracts.ValidTextLength(cfg.Model, 1, 256) || !contracts.ValidID(cfg.CredentialID) {
		return cfg, contracts.Fail("invalid_request")
	}
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return cfg, contracts.Fail("invalid_request")
	}
	// The only real research destination is OpenAI. Literal loopback also
	// permits a disposable end-to-end protocol fixture with an elected token.
	ip := net.ParseIP(u.Hostname())
	loopback := ip != nil && ip.IsLoopback() && (u.Scheme == "http" || u.Scheme == "https")
	if u.String() != researchEndpoint && !loopback {
		return cfg, contracts.Fail("invalid_request")
	}
	for _, limit := range []struct {
		value                  *int
		defaultValue, min, max int
	}{
		{&cfg.TimeoutMS, 30000, 1, 600000},
		{&cfg.TotalTimeoutMS, 120000, 1, 600000},
		{&cfg.MaxProviderCalls, 3, 2, 3},
		{&cfg.MaxToolCalls, 2, 1, 16},
		{&cfg.MaxRequestBytes, 128 << 10, 1, 1 << 20},
		{&cfg.MaxResponseBytes, 512 << 10, 1, 1 << 20},
		{&cfg.MaxSources, 3, 1, 12},
		{&cfg.MaxFetchAttempts, 9, 1, 12},
		{&cfg.MaxFetchBytes, 4 << 20, 1, 16 << 20},
	} {
		if *limit.value == 0 {
			*limit.value = limit.defaultValue
		}
		if *limit.value < limit.min || *limit.value > limit.max {
			return cfg, contracts.Fail("invalid_request")
		}
	}
	return cfg, nil
}

// ResearchSubject keeps the local speaker ID out of provider inputs. Optional
// known public links are leads to independently fetch, never grounding alone.
type ResearchSubject struct {
	SpeakerID  string
	Name       string
	SourceURLs []string
}

type ResearchPage struct {
	URL         string
	Title       string
	Text        string
	RetrievedAt time.Time
	Bytes       int
	Requests    int
}

type ResearchCall struct {
	Stage        string
	RequestBytes int
	MaxToolCalls int
}

type ResearchUsage struct {
	ProviderCalls int   `json:"provider_calls"`
	WebToolCalls  int   `json:"web_tool_calls"`
	FetchAttempts int   `json:"fetch_attempts"`
	FetchRequests int   `json:"fetch_requests"`
	FetchBytes    int   `json:"fetch_bytes"`
	RequestBytes  int   `json:"request_bytes"`
	ResponseBytes int   `json:"response_bytes"`
	UsageCalls    int   `json:"usage_calls"`
	InputTokens   int64 `json:"input_tokens,omitempty"`
	OutputTokens  int64 `json:"output_tokens,omitempty"`
}

type ResearchResult struct {
	Document Document
	Usage    ResearchUsage
}

type Researcher struct {
	// The caller lends the resolved key and remains responsible for wiping it.
	Token       []byte
	Client      *http.Client
	FetchSource func(context.Context, string, int) (ResearchPage, error)
	// BeforeCall records the paid request reservation after local preparation.
	BeforeCall func(context.Context, ResearchCall) error
}

// Research runs one elected search, then one source-grounded extraction.
// A rejected structured result may permit a single repair on the same pages.
// Every return includes the observed bounds and usage accumulated so far.
func (r Researcher) Research(parent context.Context, config ResearchConfig, subject ResearchSubject) (ResearchResult, error) {
	var result ResearchResult
	cfg, err := NormalizeResearchConfig(config)
	if err != nil || !contracts.ValidID(subject.SpeakerID) ||
		!contracts.ValidTextLength(subject.Name, 1, 512) || strings.TrimSpace(subject.Name) != subject.Name {
		return result, contracts.Fail("invalid_request")
	}
	if !validResearchToken(r.Token) {
		return result, contracts.Condition("unavailable", "provider_auth")
	}
	ctx, cancel := context.WithTimeout(parent, time.Duration(cfg.TotalTimeoutMS)*time.Millisecond)
	defer cancel()
	usage := &result.Usage
	search, err := r.sendResearch(ctx, cfg, "search", cfg.MaxToolCalls, searchRequest(cfg, subject.Name), usage)
	if err != nil {
		return result, err
	}
	urls, err := search.sourceURLs(cfg.MaxFetchAttempts)
	if err != nil {
		return result, err
	}
	pages, err := r.fetchResearchPages(ctx, cfg, [][]string{urls, subject.SourceURLs}, usage)
	if err != nil {
		return result, err
	}
	input, pages, err := planResearchExtraction(cfg, subject.Name, pages)
	if err != nil {
		return result, err
	}
	response, err := r.sendResearch(ctx, cfg, "extract", 0, extractionRequest(cfg, input, false), usage)
	if err != nil {
		return result, err
	}
	result.Document, err = response.biography(subject, pages)
	if err == nil || cfg.MaxProviderCalls < 3 {
		return result, err
	}
	response, err = r.sendResearch(ctx, cfg, "repair", 0, extractionRequest(cfg, input, true), usage)
	if err != nil {
		return result, err
	}
	result.Document, err = response.biography(subject, pages)
	return result, err
}

func validResearchToken(token []byte) bool {
	value := bytes.TrimRight(token, "=")
	return len(value) > 0 && bytes.IndexFunc(value, func(r rune) bool {
		return !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || strings.ContainsRune("-._~+/", r))
	}) == -1
}

func (r Researcher) fetchResearchPages(ctx context.Context, cfg ResearchConfig, candidates [][]string, usage *ResearchUsage) ([]ResearchPage, error) {
	fetch := r.FetchSource
	if fetch == nil {
		fetch = fetchResearchSource
	}
	pages := make([]ResearchPage, 0, cfg.MaxSources)
	attempted := map[string]bool{}
	accepted := map[string]bool{}
fetch:
	for _, urls := range candidates {
		for _, source := range urls {
			if len(pages) == cfg.MaxSources || usage.FetchAttempts >= cfg.MaxFetchAttempts || usage.FetchBytes >= cfg.MaxFetchBytes {
				break fetch
			}
			if err := researchContextError(ctx); err != nil {
				return nil, err
			}
			u, err := validateResearchURL(source)
			if err != nil || attempted[u.String()] {
				continue
			}
			attempted[u.String()] = true
			usage.FetchAttempts++
			remaining := min(researchPageBytes, cfg.MaxFetchBytes-usage.FetchBytes)
			fetchCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.TimeoutMS)*time.Millisecond)
			page, err := fetch(fetchCtx, u.String(), remaining)
			cancel()
			if page.Bytes < 0 || page.Bytes > remaining || page.Requests < 0 || page.Requests > researchRedirects+1 {
				return nil, contracts.Fail("operation_failed")
			}
			usage.FetchBytes += page.Bytes
			usage.FetchRequests += page.Requests
			if err != nil {
				continue
			}
			page.Text = normalizeResearchText(page.Text)
			target, targetErr := validateResearchURL(page.URL)
			if targetErr != nil || accepted[target.String()] || !contracts.ValidTextLength(page.Title, 1, 512) ||
				page.RetrievedAt.IsZero() || !contracts.ValidTextLength(page.Text, 40, researchPageTextBytes) {
				continue
			}
			page.URL = target.String()
			accepted[page.URL] = true
			pages = append(pages, page)
		}
	}
	if err := researchContextError(ctx); err != nil {
		return nil, err
	}
	if len(pages) == 0 {
		return nil, contracts.Fail("unavailable")
	}
	return pages, nil
}

func researchContextError(ctx context.Context) error {
	switch ctx.Err() {
	case nil:
		return nil
	case context.DeadlineExceeded:
		return contracts.Condition("unavailable", "provider_timeout")
	default:
		return contracts.Fail("cancelled")
	}
}
