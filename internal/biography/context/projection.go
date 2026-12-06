// SPDX-License-Identifier: Apache-2.0
// Package biographycontext describes saved person background supplied alongside
// evidence in elected model requests.
package biographycontext

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"

	"github.com/shruggietech/insonic/internal/contracts"
)

const (
	MaxBytes      = 8 << 10
	MaxEntries    = 8
	MaxEntryBytes = 2 << 10
	MaxFacts      = 6
	MaxRoles      = 4
	maxSources    = 4 * MaxFacts
)

type Saved struct {
	Eligible int     `json:"eligible"`
	Entries  []Entry `json:"entries"`
}

type Entry struct {
	SpeakerID       string   `json:"speaker_id"`
	Revision        int64    `json:"revision"`
	SourceNamespace string   `json:"source_namespace"`
	SourceID        string   `json:"source_id"`
	Digest          string   `json:"digest,omitempty"`
	CanonicalName   string   `json:"canonical_name,omitempty"`
	Roles           []string `json:"roles,omitempty"`
	Facts           []Fact   `json:"facts,omitempty"`
	Sources         []Source `json:"sources,omitempty"`
}

type Fact struct {
	ID        string     `json:"id"`
	Text      string     `json:"text"`
	Authority string     `json:"authority"`
	Dates     *DateRange `json:"dates,omitempty"`
	SourceIDs []string   `json:"source_ids,omitempty"`
}

type DateRange struct {
	Earliest  string `json:"earliest"`
	Latest    string `json:"latest"`
	Precision string `json:"precision"`
}

type Source struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Kind  string `json:"kind"`
}

// ProviderContext contains only the background needed by the elected task.
// Saved source identifiers and titles stay in the library's retained provenance.
type ProviderContext struct {
	Entries []ProviderEntry `json:"entries"`
}

type ProviderEntry struct {
	SpeakerID     string         `json:"speaker_id"`
	CanonicalName string         `json:"canonical_name,omitempty"`
	Roles         []string       `json:"roles,omitempty"`
	Facts         []ProviderFact `json:"facts,omitempty"`
}

type ProviderFact struct {
	Text  string     `json:"text"`
	Dates *DateRange `json:"dates,omitempty"`
}

func (saved Saved) Provider() *ProviderContext {
	if len(saved.Entries) == 0 {
		return nil
	}
	context := &ProviderContext{Entries: make([]ProviderEntry, 0, len(saved.Entries))}
	for _, entry := range saved.Entries {
		hint := ProviderEntry{SpeakerID: entry.SpeakerID, CanonicalName: entry.CanonicalName, Roles: entry.Roles}
		for _, fact := range entry.Facts {
			hint.Facts = append(hint.Facts, ProviderFact{Text: fact.Text, Dates: fact.Dates})
		}
		context.Entries = append(context.Entries, hint)
	}
	return context
}

func Bytes(value any) int {
	raw, _ := json.Marshal(value)
	return len(raw)
}

func (entry Entry) WithDigest() Entry {
	entry.Digest = ""
	raw, _ := json.Marshal(entry)
	digest := sha256.Sum256(raw)
	entry.Digest = hex.EncodeToString(digest[:])
	return entry
}

// Prefix has independent backing for deterministic byte-budget selection.
func (saved Saved) Prefix(count int) *Saved {
	return &Saved{Eligible: saved.Eligible, Entries: slices.Clone(saved.Entries[:count])}
}

func (saved Saved) Valid() bool {
	if saved.Entries == nil || len(saved.Entries) > MaxEntries || saved.Eligible < len(saved.Entries) || Bytes(saved) > MaxBytes {
		return false
	}
	speakers := make(map[string]bool, len(saved.Entries))
	for _, entry := range saved.Entries {
		if !contracts.ValidID(entry.SpeakerID) || speakers[entry.SpeakerID] || entry.Revision <= 0 || !contracts.ValidTextLength(entry.SourceNamespace, 1, 128) || !contracts.ValidTextLength(entry.SourceID, 1, 512) || entry.Digest != entry.WithDigest().Digest || Bytes(entry) > MaxEntryBytes || len(entry.Facts) > MaxFacts || len(entry.Roles) > MaxRoles || len(entry.Sources) > maxSources {
			return false
		}
		speakers[entry.SpeakerID] = true
	}
	return true
}
