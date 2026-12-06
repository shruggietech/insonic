// SPDX-License-Identifier: Apache-2.0
package biography

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
)

type researchExtractInput struct {
	Person string              `json:"person"`
	Pages  []researchInputPage `json:"pages"`
}

type researchInputPage struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

func planResearchExtraction(cfg ResearchConfig, name string, pages []ResearchPage) (string, []ResearchPage, error) {
	input := researchExtractInput{Person: name, Pages: []researchInputPage{}}
	var planned string
	for index, page := range pages {
		input.Pages = append(input.Pages, researchInputPage{ID: researchPageID(index), Text: page.Text})
		data, _ := json.Marshal(input)
		// Reserve space for the same set of pages during the elected repair.
		request, _ := json.Marshal(extractionRequest(cfg, string(data), cfg.MaxProviderCalls > 2))
		if len(request) > cfg.MaxRequestBytes {
			pages = pages[:index]
			break
		}
		planned = string(data)
	}
	if planned == "" {
		return "", nil, contracts.Fail("input_limit")
	}
	return planned, pages, nil
}

func researchPageID(index int) string {
	return "s" + strconv.Itoa(index+1)
}

type researchProposal struct {
	CanonicalName string         `json:"canonical_name"`
	Aliases       []string       `json:"aliases"`
	Summary       string         `json:"summary"`
	Roles         []string       `json:"roles"`
	Facts         []researchFact `json:"facts"`
}

type researchFact struct {
	Category      string             `json:"category"`
	Text          string             `json:"text"`
	RelatedPerson json.RawMessage    `json:"related_person"`
	Scope         string             `json:"scope"`
	Dates         json.RawMessage    `json:"dates"`
	Evidence      []researchEvidence `json:"evidence"`
}

type researchEvidence struct {
	SourceID string `json:"source_id"`
	Quote    string `json:"quote"`
}

func (r researchResponse) biography(subject ResearchSubject, pages []ResearchPage) (Document, error) {
	text, err := r.outputText()
	if err != nil {
		return Document{}, err
	}
	var proposal researchProposal
	if err := contracts.DecodeInput(text, &proposal); err != nil || !researchNamesMatch(subject.Name, proposal) ||
		proposal.Aliases == nil || proposal.Roles == nil || len(proposal.Facts) < 1 || len(proposal.Facts) > 12 {
		return Document{}, researchProtocolError()
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	doc := Document{Header: Header{
		CanonicalName: proposal.CanonicalName, Aliases: proposal.Aliases, Roles: proposal.Roles,
		Summary: proposal.Summary, UpdatedAt: now, FieldAuthority: FieldAuthority{
			CanonicalName: "machine", Aliases: "machine", Summary: "machine", Roles: "machine",
		},
	}, Facts: []Fact{}, Sources: []Source{}}
	byID := make(map[string]*researchSourceEvidence, len(pages))
	for index, page := range pages {
		byID[researchPageID(index)] = &researchSourceEvidence{page: page}
	}
	seen := map[string]bool{}
	for _, proposed := range proposal.Facts {
		fact, err := makeResearchFact(subject.SpeakerID, proposed, byID)
		if err != nil {
			return Document{}, err
		}
		if seen[fact.ID] {
			return Document{}, researchProtocolError()
		}
		seen[fact.ID] = true
		doc.Facts = append(doc.Facts, fact)
	}
	for index := range pages {
		capture := byID[researchPageID(index)]
		if capture.id == "" {
			continue
		}
		retrievedAt := capture.page.RetrievedAt.UTC().Format(time.RFC3339Nano)
		doc.Sources = append(doc.Sources, Source{
			ID: capture.id, URL: capture.page.URL, Title: capture.page.Title, Kind: "web",
			RetrievedAt: &retrievedAt, ContentSHA256: &capture.digest, Excerpts: capture.excerpts,
		})
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return Document{}, researchProtocolError()
	}
	verified, err := Parse(raw)
	if err != nil {
		return Document{}, researchProtocolError()
	}
	return verified, nil
}

func researchNamesMatch(name string, proposal researchProposal) bool {
	if strings.EqualFold(name, proposal.CanonicalName) {
		return true
	}
	for _, alias := range proposal.Aliases {
		if strings.EqualFold(name, alias) {
			return true
		}
	}
	return false
}

type researchSourceEvidence struct {
	page       ResearchPage
	id, digest string
	quoteWords int
	excerpts   []string
}

func (s *researchSourceEvidence) acceptQuote(quote string) bool {
	if !contracts.ValidTextLength(quote, 1, 800) || strings.TrimSpace(quote) != quote || !strings.Contains(s.page.Text, quote) {
		return false
	}
	for _, previous := range s.excerpts {
		if previous == quote {
			return true
		}
	}
	words := len(strings.Fields(quote))
	if s.quoteWords+words > 25 {
		return false
	}
	if s.id == "" {
		s.digest = researchDigest([]byte(s.page.Text))
		s.id = "source-" + researchDigest([]byte(s.page.URL + "\n" + s.digest))[:24]
	}
	s.excerpts = append(s.excerpts, quote)
	s.quoteWords += words
	return true
}

func makeResearchFact(speakerID string, proposed researchFact, sources map[string]*researchSourceEvidence) (Fact, error) {
	fact := Fact{
		Category: proposed.Category, Text: proposed.Text, Scope: proposed.Scope,
		Authority: "machine", Method: "openai-responses-source-research", Verification: "source_backed",
		Active: true, Evidence: []Evidence{},
	}
	if len(proposed.Evidence) == 0 || len(proposed.Evidence) > 64 ||
		contracts.DecodeInput(proposed.RelatedPerson, &fact.RelatedPerson) != nil ||
		contracts.DecodeInput(proposed.Dates, &fact.Dates) != nil {
		return Fact{}, researchProtocolError()
	}
	seen := map[researchEvidence]bool{}
	for _, proposedEvidence := range proposed.Evidence {
		capture := sources[proposedEvidence.SourceID]
		if capture == nil || seen[proposedEvidence] || !capture.acceptQuote(proposedEvidence.Quote) {
			return Fact{}, researchProtocolError()
		}
		seen[proposedEvidence] = true
		quote := proposedEvidence.Quote
		fact.Evidence = append(fact.Evidence, Evidence{SourceID: capture.id, Quote: &quote})
	}
	identity, _ := json.Marshal([]any{speakerID, fact.Category, fact.Text, fact.RelatedPerson, fact.Scope, fact.Dates})
	fact.ID = "fact-" + researchDigest(identity)[:24]
	return fact, nil
}

func researchDigest(raw []byte) string {
	digest := sha256.Sum256(raw)
	return hex.EncodeToString(digest[:])
}
