// SPDX-License-Identifier: Apache-2.0
package biography

import (
	"slices"

	"github.com/shruggietech/insonic/internal/biography/context"
	"github.com/shruggietech/insonic/internal/contracts"
)

// ProjectContext keeps bounded literal fields and active facts with their
// sources. Full dossiers, URLs, quotes and inactive facts stay in the catalog.
func ProjectContext(entry biographycontext.Entry, doc Document) biographycontext.Entry {
	if contracts.ValidTextLength(doc.CanonicalName, 1, 160) {
		entry.CanonicalName = doc.CanonicalName
	}
	for _, role := range doc.Roles {
		if contracts.ValidTextLength(role, 1, 96) {
			entry.Roles = append(entry.Roles, role)
			if len(entry.Roles) == biographycontext.MaxRoles {
				break
			}
		}
	}
	sources := make(map[string]biographycontext.Source, len(doc.Sources))
	for _, source := range doc.Sources {
		if contracts.ValidTextLength(source.ID, 1, 160) && contracts.ValidTextLength(source.Title, 1, 160) && contracts.ValidTextLength(source.Kind, 1, 128) {
			sources[source.ID] = biographycontext.Source{ID: source.ID, Title: source.Title, Kind: source.Kind}
		}
	}
facts:
	for _, fact := range doc.Facts {
		if !fact.Active || !contracts.ValidTextLength(fact.ID, 1, 160) || !contracts.ValidTextLength(fact.Text, 1, 384) || len(fact.Evidence) > 4 {
			continue
		}
		selected := biographycontext.Fact{ID: fact.ID, Text: fact.Text, Authority: fact.Authority}
		if fact.Dates != nil {
			dates := biographycontext.DateRange(*fact.Dates)
			selected.Dates = &dates
		}
		candidate := entry
		candidate.Sources = slices.Clone(entry.Sources)
		for _, evidence := range fact.Evidence {
			source, ok := sources[evidence.SourceID]
			if !ok {
				continue facts
			}
			if !slices.Contains(selected.SourceIDs, source.ID) {
				selected.SourceIDs = append(selected.SourceIDs, source.ID)
			}
			if !slices.ContainsFunc(candidate.Sources, func(current biographycontext.Source) bool { return current.ID == source.ID }) {
				candidate.Sources = append(candidate.Sources, source)
			}
		}
		candidate.Facts = append(slices.Clone(entry.Facts), selected)
		candidate = candidate.WithDigest()
		if biographycontext.Bytes(candidate) <= biographycontext.MaxEntryBytes {
			entry = candidate
		}
		if len(entry.Facts) == biographycontext.MaxFacts {
			break
		}
	}
	entry = entry.WithDigest()
	if biographycontext.Bytes(entry) > biographycontext.MaxEntryBytes || (entry.CanonicalName == "" && len(entry.Roles) == 0 && len(entry.Facts) == 0) {
		return biographycontext.Entry{}
	}
	return entry
}
