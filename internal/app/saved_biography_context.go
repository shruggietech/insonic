// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/biography/context"
	"github.com/shruggietech/insonic/internal/contracts"
	sd "github.com/shruggietech/insonic/internal/speakerdiscovery"
)

const maxSavedBiographyLookups = 16

func discoveryBiographySpeakers(current sd.Context) []string {
	owners := map[string]bool{}
	for _, person := range current.Owners {
		owners[person] = true
	}
	var elected []string
	for _, person := range current.Identities {
		if owners[person.ID] {
			elected = append(elected, person.ID)
		}
	}
	for _, person := range current.Identities {
		if person.Roster && !owners[person.ID] {
			elected = append(elected, person.ID)
		}
	}
	return elected
}

func biographyScopeMatches(saved *biographycontext.Saved, elected []string) bool {
	if saved == nil {
		return true
	}
	if !saved.Valid() {
		return false
	}
	for _, entry := range saved.Entries {
		if !slices.Contains(elected, entry.SpeakerID) {
			return false
		}
	}
	return true
}

func (a *App) freezeSavedBiography(ctx context.Context, elected []string) (*biographycontext.Saved, error) {
	saved := &biographycontext.Saved{Eligible: len(elected), Entries: []biographycontext.Entry{}}
	for _, id := range elected[:min(len(elected), maxSavedBiographyLookups)] {
		row, err := a.Catalog.SpeakerBiography(ctx, id)
		if err != nil {
			if contracts.SafeError(err).Code == "not_found" {
				continue
			}
			return nil, err
		}
		// Accepted biographies have already passed the catalog import contract.
		var document biography.Document
		if row.ID != id || json.Unmarshal(row.Biography, &document) != nil {
			return nil, contracts.Fail("conflict")
		}
		entry := biography.ProjectContext(biographycontext.Entry{SpeakerID: id, Revision: row.Revision, SourceNamespace: row.SourceNamespace, SourceID: row.SourceID}, document)
		if entry.SpeakerID == "" {
			continue
		}
		saved.Entries = append(saved.Entries, entry)
		if biographycontext.Bytes(saved) > biographycontext.MaxBytes {
			saved.Entries = saved.Entries[:len(saved.Entries)-1]
			break
		}
		if len(saved.Entries) == biographycontext.MaxEntries {
			break
		}
	}
	if !saved.Valid() {
		return nil, contracts.Fail("conflict")
	}
	return saved, nil
}
