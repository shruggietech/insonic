// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/contracts"
)

const (
	BiographyResearchSourceNamespace = "insonic-research"
	biographyResearchSettingPrefix   = "speaker-biography-research:"
	biographyResearchReceipt         = "biography_research"
)

// SpeakerBiographyResearch is the compact accepted outcome and freshness
// authority. Saved biography wording remains in its catalog row.
type SpeakerBiographyResearch struct {
	SpeakerID       string `json:"speaker_id"`
	Revision        int64  `json:"revision"`
	RefreshedAt     string `json:"refreshed_at"`
	FactCount       int    `json:"fact_count"`
	SourceCount     int    `json:"source_count"`
	ResearchCreated bool   `json:"research_created,omitempty"`
}

func biographyResearchOperation(workID, speakerID string) string {
	return operationID("speaker-biography-research", workID, speakerID)
}

func decodeBiographyResearch(raw []byte, speakerID string) (SpeakerBiographyResearch, error) {
	var v SpeakerBiographyResearch
	if strict(raw, &v) != nil || !contracts.ValidID(v.SpeakerID) || v.SpeakerID != speakerID ||
		v.Revision < 1 || v.FactCount < 1 || v.SourceCount < 1 {
		return v, contracts.Fail("invalid_request")
	}
	if instant, err := time.Parse(time.RFC3339Nano, v.RefreshedAt); err != nil || instant.UTC().Format(time.RFC3339Nano) != v.RefreshedAt {
		return v, contracts.Fail("invalid_request")
	}
	return v, nil
}

func decodeBiographyResearchReceipt(raw []byte, speakerID string) (SpeakerBiographyResearch, error) {
	var fields map[string]json.RawMessage
	if strict(raw, &fields) != nil {
		return SpeakerBiographyResearch{}, contracts.Fail("invalid_request")
	}
	return decodeBiographyResearch(fields[biographyResearchReceipt], speakerID)
}

func (s *Store) SpeakerBiographyResearch(ctx context.Context, speakerID string) (SpeakerBiographyResearch, error) {
	if !contracts.ValidID(speakerID) {
		return SpeakerBiographyResearch{}, contracts.Fail("invalid_request")
	}
	raw, _, err := s.NamedSetting(ctx, biographyResearchSettingPrefix+speakerID)
	if err != nil || raw == nil {
		return SpeakerBiographyResearch{}, err
	}
	return decodeBiographyResearch(raw, speakerID)
}

func (s *Store) AcceptedSpeakerBiographyResearch(ctx context.Context, workID, speakerID string) (SpeakerBiographyResearch, bool, error) {
	if !contracts.ValidID(workID) || !contracts.ValidID(speakerID) {
		return SpeakerBiographyResearch{}, false, contracts.Fail("invalid_request")
	}
	var raw string
	err := s.db.QueryRowContext(ctx, s.query("SELECT result FROM operation_receipt WHERE workspace_id=? AND id=?"),
		s.workspace, biographyResearchOperation(workID, speakerID)).Scan(&raw)
	if err == sql.ErrNoRows {
		return SpeakerBiographyResearch{}, false, nil
	}
	if err != nil {
		return SpeakerBiographyResearch{}, false, sanitize(err)
	}
	result, err := decodeBiographyResearchReceipt([]byte(raw), speakerID)
	return result, err == nil, err
}

func (s *Store) checkBiographyResearchTarget(ctx context.Context, tx *sql.Tx, speakerID string, expected int64) error {
	var revision int64
	err := s.row(ctx, tx, `SELECT COALESCE(b.revision,0) FROM speaker p
		LEFT JOIN speaker_biography b ON b.workspace_id=p.workspace_id AND b.id=p.id
		WHERE p.workspace_id=? AND p.id=?`, s.workspace, speakerID).Scan(&revision)
	if err != nil {
		return err
	}
	if revision != expected {
		return contracts.Condition("conflict", "revision_stale")
	}
	return nil
}

func (s *Store) CommitSpeakerBiographyResearch(ctx context.Context, claim Work, speakerID string, expected int64, raw json.RawMessage) (SpeakerBiographyResearch, error) {
	var result SpeakerBiographyResearch
	if !contracts.ValidID(speakerID) || expected < 0 {
		return result, contracts.Fail("invalid_request")
	}
	proposed, err := parseBiographyResearch(raw)
	if err != nil {
		return result, err
	}
	digest, err := intent([]any{"speaker-biography-research", claim.ID, speakerID, expected, raw})
	if err != nil {
		return result, err
	}
	op := biographyResearchOperation(claim.ID, speakerID)
	err = s.write(ctx, func(tx *sql.Tx, revision int64) error {
		w, err := s.workAuthority(ctx, tx, claim)
		if err != nil {
			return err
		}
		election, err := biographyResearchWork(w)
		if err != nil {
			return err
		}
		electedRevision, err := election.subjectRevision(speakerID)
		if err != nil || electedRevision != expected {
			return contracts.Fail("conflict")
		}
		if receipt, replay, err := s.replay(ctx, tx, op, digest); err != nil {
			return err
		} else if replay {
			result, err = decodeBiographyResearchReceipt(receipt.Result, speakerID)
			return err
		}
		calls, err := biographyCalls(w, election)
		if err != nil {
			return err
		}
		attempt := calls.LastAttempt[speakerID]
		if attempt.Generation != w.Generation || attempt.Calls < minBiographyResearchCalls {
			return contracts.Fail("conflict")
		}
		if err = s.checkBiographyResearchTarget(ctx, tx, speakerID, expected); err != nil {
			return err
		}
		row, document, created, err := s.mergeSpeakerBiographyResearch(ctx, tx, speakerID, expected, proposed)
		if err != nil {
			return err
		}
		now, err := s.now(ctx, tx)
		if err != nil {
			return err
		}
		row.Revision = revision + 1
		if err = s.putDomain(ctx, tx, "SpeakerBiographies", row); err != nil {
			return err
		}
		result = SpeakerBiographyResearch{
			SpeakerID: speakerID, Revision: row.Revision, RefreshedAt: time.Unix(0, now).UTC().Format(time.RFC3339Nano),
			FactCount: len(document.Facts), SourceCount: len(document.Sources), ResearchCreated: created,
		}
		summary, _ := json.Marshal(result)
		if _, err = s.exec(ctx, tx, "INSERT INTO setting_revision(workspace_id,name,revision,value) VALUES(?,?,?,?)",
			s.workspace, biographyResearchSettingPrefix+speakerID, row.Revision, string(summary)); err != nil {
			return err
		}
		proof, err := intent(row)
		if err != nil {
			return err
		}
		_, err = s.accept(ctx, tx, op, digest, revision, map[string]any{
			biographyResearchReceipt: result, speakerBiographyProofs: map[string]string{speakerID: proof},
		})
		return err
	})
	return result, err
}

func parseBiographyResearch(raw json.RawMessage) (biography.Document, error) {
	doc, err := biography.Parse(raw)
	if err != nil {
		return doc, err
	}
	if doc.FieldAuthority != (biography.FieldAuthority{CanonicalName: "machine", Aliases: "machine", Summary: "machine", Roles: "machine"}) {
		return doc, contracts.Fail("invalid_request")
	}
	for _, fact := range doc.Facts {
		if fact.Authority != "machine" || !fact.Active || fact.Verification != "source_backed" {
			return doc, contracts.Fail("invalid_request")
		}
	}
	for _, source := range doc.Sources {
		if source.Kind != "web" || source.ContentSHA256 == nil || source.RetrievedAt == nil {
			return doc, contracts.Fail("invalid_request")
		}
	}
	return doc, nil
}

func (s *Store) mergeSpeakerBiographyResearch(ctx context.Context, tx *sql.Tx, speakerID string, expected int64, proposed biography.Document) (SpeakerBiography, biography.Document, bool, error) {
	row := SpeakerBiography{ID: speakerID, SourceNamespace: BiographyResearchSourceNamespace, SourceID: speakerID}
	document := proposed
	created := expected == 0
	if !created {
		if err := s.domainTx(ctx, tx, "SpeakerBiographies", speakerID, &row); err != nil {
			return row, document, created, err
		}
		incumbent, err := biography.Parse(row.Biography)
		if err != nil {
			return row, document, created, err
		}
		var latest string
		err = s.row(ctx, tx, "SELECT value FROM setting_revision WHERE workspace_id=? AND name=? ORDER BY revision DESC LIMIT 1",
			s.workspace, biographyResearchSettingPrefix+speakerID).Scan(&latest)
		if err != nil && err != sql.ErrNoRows {
			return row, document, created, err
		}
		if latest != "" {
			previous, err := decodeBiographyResearch([]byte(latest), speakerID)
			if err != nil {
				return row, document, created, err
			}
			// A manual import may retain machine labels or unreferenced web
			// sources. A new owner-accepted revision takes precedence over
			// those labels and makes future research append-only.
			created = previous.ResearchCreated && previous.Revision == row.Revision
		}
		document, err = mergeBiographyEvidence(incumbent, proposed, created)
		if err != nil {
			return row, document, created, err
		}
	}
	raw, err := json.Marshal(document)
	if err != nil {
		return row, document, created, err
	}
	row.Biography, err = canonical(raw)
	if err != nil {
		return row, document, created, err
	}
	if err = validateSpeakerBiography(row); err != nil {
		return row, document, created, err
	}
	return row, document, created, nil
}

func mergeBiographyEvidence(incumbent, proposed biography.Document, refreshNative bool) (biography.Document, error) {
	if refreshNative {
		incumbent = retainedBiographyAuthority(incumbent, proposed.Header)
	}
	seenFacts := make(map[string]bool, len(incumbent.Facts))
	for _, fact := range incumbent.Facts {
		seenFacts[fact.ID] = true
	}
	newReferences := make(map[string]bool)
	for _, fact := range proposed.Facts {
		if seenFacts[fact.ID] {
			continue
		}
		incumbent.Facts = append(incumbent.Facts, fact)
		for _, item := range fact.Evidence {
			newReferences[item.SourceID] = true
		}
	}
	sourceIndex := make(map[string]int, len(incumbent.Sources))
	for index, source := range incumbent.Sources {
		sourceIndex[source.ID] = index
	}
	for _, source := range proposed.Sources {
		if !newReferences[source.ID] {
			continue
		}
		index, found := sourceIndex[source.ID]
		if !found {
			incumbent.Sources = append(incumbent.Sources, source)
			continue
		}
		current := &incumbent.Sources[index]
		if current.URL != source.URL || current.Kind != source.Kind || current.ContentSHA256 == nil ||
			source.ContentSHA256 == nil || *current.ContentSHA256 != *source.ContentSHA256 {
			return incumbent, contracts.Fail("conflict")
		}
		seen := make(map[string]bool, len(current.Excerpts))
		for _, excerpt := range current.Excerpts {
			seen[excerpt] = true
		}
		for _, excerpt := range source.Excerpts {
			if !seen[excerpt] {
				current.Excerpts = append(current.Excerpts, excerpt)
			}
		}
	}
	return incumbent, nil
}

func retainedBiographyAuthority(previous biography.Document, next biography.Header) biography.Document {
	if previous.FieldAuthority.CanonicalName == "human" {
		next.CanonicalName, next.FieldAuthority.CanonicalName = previous.CanonicalName, "human"
	}
	if previous.FieldAuthority.Aliases == "human" {
		next.Aliases, next.FieldAuthority.Aliases = previous.Aliases, "human"
	}
	if previous.FieldAuthority.Summary == "human" {
		next.Summary, next.FieldAuthority.Summary = previous.Summary, "human"
	}
	if previous.FieldAuthority.Roles == "human" {
		next.Roles, next.FieldAuthority.Roles = previous.Roles, "human"
	}
	result := biography.Document{Header: next, Facts: []biography.Fact{}, Sources: []biography.Source{}}
	referenced := make(map[string]bool)
	for _, fact := range previous.Facts {
		if fact.Authority == "human" {
			result.Facts = append(result.Facts, fact)
			for _, item := range fact.Evidence {
				referenced[item.SourceID] = true
			}
		}
	}
	for _, source := range previous.Sources {
		if referenced[source.ID] || source.Kind != "web" {
			result.Sources = append(result.Sources, source)
		}
	}
	return result
}
