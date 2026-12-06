// SPDX-License-Identifier: Apache-2.0
package app

import (
	"encoding/json"

	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
)

const (
	defaultBiographyPageSize = 25
	maximumBiographyPageSize = 100
	biographyListBytes       = biography.MaxEntryBytes + 2
	biographyViewBytes       = 768 << 10
)

type biographyImportInput struct {
	ExpectedRevision *int64          `json:"expected_revision"`
	SourceNamespace  string          `json:"source_namespace"`
	SourceID         string          `json:"source_id"`
	Biography        json.RawMessage `json:"biography"`
}

type biographyPageInput struct {
	ExpectedRevision int64 `json:"expected_revision,omitempty"`
	FactOffset       int   `json:"fact_offset,omitempty"`
	SourceOffset     int   `json:"source_offset,omitempty"`
	Limit            int   `json:"limit,omitempty"`
}

type biographyIdentity struct {
	SpeakerID       string `json:"speaker_id"`
	Revision        int64  `json:"revision"`
	SourceNamespace string `json:"source_namespace"`
	SourceID        string `json:"source_id"`
}

type biographyPage struct {
	biographyIdentity
	Biography        map[string]json.RawMessage `json:"biography"`
	FactTotal        int                        `json:"fact_total"`
	SourceTotal      int                        `json:"source_total"`
	NextFactOffset   *int                       `json:"next_fact_offset,omitempty"`
	NextSourceOffset *int                       `json:"next_source_offset,omitempty"`
}

func speakerBiographyIdentity(row catalog.SpeakerBiography) biographyIdentity {
	return biographyIdentity{SpeakerID: row.ID, Revision: row.Revision, SourceNamespace: row.SourceNamespace, SourceID: row.SourceID}
}

func (a *App) importSpeakerBiography(req contracts.Request) (any, error) {
	var input biographyImportInput
	if strictPayload(req.Data, &input) != nil || input.ExpectedRevision == nil || *input.ExpectedRevision < 0 {
		return nil, contracts.Fail("invalid_request")
	}
	row, err := a.Catalog.PutSpeakerBiography(a.ctx, req.RequestID, *input.ExpectedRevision, catalog.SpeakerBiography{
		ID: req.ItemID, SourceNamespace: input.SourceNamespace, SourceID: input.SourceID, Biography: input.Biography,
	})
	if err != nil {
		return nil, err
	}
	return struct {
		biographyIdentity
		State string `json:"state"`
	}{speakerBiographyIdentity(row), "accepted"}, nil
}

func (a *App) readSpeakerBiography(req contracts.Request) (any, error) {
	var input biographyPageInput
	if len(req.Data) > 0 && strictPayload(req.Data, &input) != nil ||
		input.ExpectedRevision < 0 || input.FactOffset < 0 || input.SourceOffset < 0 || input.Limit < 0 || input.Limit > maximumBiographyPageSize ||
		input.ExpectedRevision == 0 && (input.FactOffset != 0 || input.SourceOffset != 0) {
		return nil, contracts.Fail("invalid_request")
	}
	if input.Limit == 0 {
		input.Limit = defaultBiographyPageSize
	}
	row, err := a.Catalog.SpeakerBiography(a.ctx, req.ItemID)
	if err != nil {
		return nil, err
	}
	if input.ExpectedRevision != 0 && input.ExpectedRevision != row.Revision {
		return nil, contracts.Condition("conflict", "revision_stale")
	}
	return pageSpeakerBiography(row, input)
}

func pageSpeakerBiography(row catalog.SpeakerBiography, input biographyPageInput) (biographyPage, error) {
	page := biographyPage{biographyIdentity: speakerBiographyIdentity(row)}
	if json.Unmarshal(row.Biography, &page.Biography) != nil || page.Biography == nil {
		return page, contracts.Fail("conflict")
	}
	var err error
	page.Biography["facts"], page.FactTotal, page.NextFactOffset, err = biographyListPage(page.Biography["facts"], input.FactOffset, input.Limit)
	if err != nil {
		return page, err
	}
	page.Biography["sources"], page.SourceTotal, page.NextSourceOffset, err = biographyListPage(page.Biography["sources"], input.SourceOffset, input.Limit)
	if err != nil {
		return page, err
	}
	encoded, err := json.Marshal(page)
	if err != nil || len(encoded) > biographyViewBytes {
		return page, contracts.Fail("output_limit")
	}
	return page, nil
}

func biographyListPage(raw json.RawMessage, offset, limit int) (json.RawMessage, int, *int, error) {
	var values []json.RawMessage
	if json.Unmarshal(raw, &values) != nil || values == nil {
		return nil, 0, nil, contracts.Fail("conflict")
	}
	if offset > len(values) {
		return nil, 0, nil, contracts.Fail("invalid_request")
	}
	end, used := offset, 2 // Array brackets, plus one comma between items.
	for end < len(values) && end-offset < limit {
		size := len(values[end])
		if end > offset {
			size++
		}
		if used+size > biographyListBytes {
			break
		}
		used += size
		end++
	}
	if end == offset && end < len(values) {
		return nil, 0, nil, contracts.Fail("output_limit")
	}
	encoded, err := json.Marshal(values[offset:end])
	if err != nil || len(encoded) > biographyListBytes {
		return nil, 0, nil, contracts.Fail("output_limit")
	}
	var next *int
	if end < len(values) {
		next = &end
	}
	return encoded, len(values), next, nil
}
