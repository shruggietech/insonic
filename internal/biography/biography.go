// SPDX-License-Identifier: Apache-2.0
package biography

import (
	"encoding/json"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/schemas"
)

const (
	MaxBytes       = 4 << 20
	MaxHeaderBytes = 128 << 10
	MaxEntryBytes  = 256 << 10
)

// Header carries saved person context independently of the catalog's recording
// identity or operational aliases.
type Header struct {
	CanonicalName  string         `json:"canonical_name"`
	Aliases        []string       `json:"aliases"`
	Summary        string         `json:"summary"`
	Roles          []string       `json:"roles"`
	FieldAuthority FieldAuthority `json:"field_authority"`
	UpdatedAt      string         `json:"updated_at"`
}

type Document struct {
	Header
	Facts   []Fact   `json:"facts"`
	Sources []Source `json:"sources"`
}

type FieldAuthority struct {
	CanonicalName string `json:"canonical_name"`
	Aliases       string `json:"aliases"`
	Summary       string `json:"summary"`
	Roles         string `json:"roles"`
}

type Fact struct {
	ID            string     `json:"id"`
	Category      string     `json:"category"`
	Text          string     `json:"text"`
	RelatedPerson *string    `json:"related_person"`
	Scope         string     `json:"scope"`
	Dates         *DateRange `json:"dates"`
	Authority     string     `json:"authority"`
	Method        string     `json:"method"`
	Verification  string     `json:"verification"`
	Active        bool       `json:"active"`
	Evidence      []Evidence `json:"evidence"`
}

type DateRange struct {
	Earliest  string `json:"earliest"`
	Latest    string `json:"latest"`
	Precision string `json:"precision"`
}

type Evidence struct {
	SourceID string  `json:"source_id"`
	Quote    *string `json:"quote"`
}

type Source struct {
	ID            string   `json:"id"`
	URL           string   `json:"url"`
	Title         string   `json:"title"`
	Kind          string   `json:"kind"`
	RetrievedAt   *string  `json:"retrieved_at"`
	ContentSHA256 *string  `json:"content_sha256"`
	Excerpts      []string `json:"excerpts"`
}

// Parse checks the packaged shape, portable reference identities and response
// sizing. It preserves the supplied authority, date precision and text.
func Parse(raw []byte) (Document, error) {
	var document Document
	if len(raw) > MaxBytes {
		return document, contracts.Fail("input_limit")
	}
	if err := schemas.ValidateSpeakerBiography(raw); err != nil {
		return document, err
	}
	if err := json.Unmarshal(raw, &document); err != nil {
		return document, contracts.Fail("invalid_request")
	}
	header, _ := json.Marshal(document.Header)
	if len(header) > MaxHeaderBytes {
		return document, contracts.Fail("input_limit")
	}
	sources := make(map[string]bool, len(document.Sources))
	for _, source := range document.Sources {
		if sources[source.ID] {
			return document, contracts.Fail("invalid_request")
		}
		sources[source.ID] = true
		raw, _ := json.Marshal(source)
		if len(raw) > MaxEntryBytes {
			return document, contracts.Fail("input_limit")
		}
	}
	facts := make(map[string]bool, len(document.Facts))
	for _, fact := range document.Facts {
		if facts[fact.ID] || (fact.Dates != nil && fact.Dates.Earliest > fact.Dates.Latest) {
			return document, contracts.Fail("invalid_request")
		}
		facts[fact.ID] = true
		for _, evidence := range fact.Evidence {
			if !sources[evidence.SourceID] {
				return document, contracts.Fail("invalid_request")
			}
		}
		raw, _ := json.Marshal(fact)
		if len(raw) > MaxEntryBytes {
			return document, contracts.Fail("input_limit")
		}
	}
	return document, nil
}
