// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/shruggietech/insonic/internal/contracts"
)

// Frozen DDL marker from the published schema-12 catalog.
const historicalV12Digest = "a944103dea19b2bbfdda8011f8d1ac9db06e54647f28f4c3e2ca18af2a6eb3b4"

var originalOccurrenceIndexes = []string{
	"CREATE INDEX IF NOT EXISTS original_occurrence_media ON original_occurrence(workspace_id,media_id,id)",
	"CREATE INDEX IF NOT EXISTS original_occurrence_publication ON original_occurrence(workspace_id,publication_id)",
	"CREATE INDEX IF NOT EXISTS artifact_original_digest ON artifact(workspace_id,kind,digest,size)",
}

type originalSourceIdentity struct {
	Digest string `json:"source_digest"`
	Size   int64  `json:"source_size"`
}

func canonicalOriginalIdentity(facts json.RawMessage) (*originalSourceIdentity, error) {
	var source struct {
		Canonical *originalSourceIdentity `json:"canonical"`
	}
	err := json.Unmarshal(facts, &source)
	return source.Canonical, err
}

func validOriginalOccurrence(o OriginalOccurrence) bool {
	if !contracts.ValidID(o.ID) || !contracts.ValidID(o.MediaID) || !contracts.ValidID(o.PublicationID) ||
		!contracts.ValidTextLength(o.Filename, 1, 1024) || strings.ContainsAny(o.Filename, "/\\\r\n\x00") || o.Filename == "." || o.Filename == ".." {
		return false
	}
	if o.SourceLocator != "" {
		location, err := contracts.SourceURL(o.SourceLocator)
		if err != nil || location.Scheme == "" || location.String() != o.SourceLocator {
			return false
		}
	}
	reports, err := PublicationIDs(o.ReportPublicationIDs)
	if err != nil || len(reports) == 0 {
		return false
	}
	var dates map[string]json.RawMessage
	return referenceMetadata(o.Dates) && strict(o.Dates, &dates) == nil && dates != nil
}

func (s *Store) OriginalOccurrences(ctx context.Context, mediaID string) ([]OriginalOccurrence, error) {
	if _, err := s.Library(ctx, mediaID); err != nil {
		return nil, err
	}
	records, err := s.readRecords(ctx, s.db, "OriginalOccurrences", "media_id", mediaID)
	if err != nil {
		return nil, sanitize(err)
	}
	if records.OriginalOccurrences == nil {
		return []OriginalOccurrence{}, nil
	}
	return records.OriginalOccurrences, nil
}

func (s *Store) OriginalOccurrence(ctx context.Context, id string) (OriginalOccurrence, error) {
	var out OriginalOccurrence
	err := s.readOne(ctx, "OriginalOccurrences", id, &out)
	return out, err
}

// FindRetainedOriginal uses the active location's elected route. A portable
// restore can move an original while retaining its publication identity.
func (s *Store) FindRetainedOriginal(ctx context.Context, profileID string, profileRevision int64, digest string, size int64) (Publication, bool, error) {
	if !contracts.ValidID(profileID) || profileRevision < 1 || !digestPattern.MatchString(digest) || size < 0 {
		return Publication{}, false, contracts.Fail("invalid_request")
	}
	query := `SELECT p.data,l.id FROM artifact a
		JOIN artifact_location l ON l.workspace_id=a.workspace_id AND l.artifact_id=a.id
		JOIN artifact_publication p ON p.workspace_id=a.workspace_id AND p.artifact_id=a.id
		WHERE a.workspace_id=? AND a.kind='original-source' AND a.digest=? AND a.size=?
		AND l.profile_id=? AND l.profile_revision=? AND l.state='available'
		AND EXISTS (SELECT 1 FROM original_occurrence o WHERE o.workspace_id=p.workspace_id AND o.publication_id=p.id)
		ORDER BY p.id,l.id`
	rows, err := s.db.QueryContext(ctx, s.query(query), s.workspace, digest, size, profileID, profileRevision)
	if err != nil {
		return Publication{}, false, sanitize(err)
	}
	defer rows.Close()
	for rows.Next() {
		var raw, locationID string
		if err = rows.Scan(&raw, &locationID); err != nil {
			return Publication{}, false, sanitize(err)
		}
		p, err := decodePublication(raw)
		if err != nil {
			return Publication{}, false, err
		}
		if p.LocationID != locationID {
			continue
		}
		if p.State != "available" || p.ProfileID != profileID || p.ProfileRevision != profileRevision || p.Kind != "original-source" || p.Digest != digest || p.Size != size {
			return Publication{}, false, contracts.Fail("unavailable")
		}
		return p, true, nil
	}
	return Publication{}, false, sanitize(rows.Err())
}

func (s *Store) originalOccurrencePublication(ctx context.Context, tx *sql.Tx, o OriginalOccurrence) (Publication, error) {
	if !validOriginalOccurrence(o) {
		return Publication{}, contracts.Fail("invalid_request")
	}
	p, err := s.publicationTx(ctx, tx, o.PublicationID)
	if err != nil {
		return Publication{}, err
	}
	if p.State != "available" || p.Kind != "original-source" {
		return Publication{}, contracts.Fail("conflict")
	}
	reports, _ := PublicationIDs(o.ReportPublicationIDs)
	for _, id := range reports {
		report, err := s.publicationTx(ctx, tx, id)
		if err != nil {
			return Publication{}, err
		}
		if report.State != "available" || report.Kind != "media-metadata-report" {
			return Publication{}, contracts.Fail("conflict")
		}
	}
	return p, nil
}

func (s *Store) saveOriginalOccurrence(ctx context.Context, tx *sql.Tx, entry LibraryEntry, o OriginalOccurrence, result map[string]any) error {
	if o.MediaID != entry.ID || entry.Mode != "copy" {
		return contracts.Fail("invalid_request")
	}
	p, err := s.originalOccurrencePublication(ctx, tx, o)
	if err != nil {
		return err
	}
	canonical, err := canonicalOriginalIdentity(entry.Facts)
	if err != nil {
		return contracts.Fail("conflict")
	}
	sourceDigest, sourceSize := entry.Digest, entry.Size
	if canonical != nil {
		sourceDigest, sourceSize = canonical.Digest, canonical.Size
	} else {
		// Older copied entries retained the input itself rather than canonical audio.
		if entry.OriginalPublicationID == nil {
			return contracts.Fail("conflict")
		}
		legacy, err := s.publicationTx(ctx, tx, *entry.OriginalPublicationID)
		if err != nil {
			return err
		}
		if legacy.State != "available" || legacy.Kind != "original-media" || legacy.Digest != sourceDigest || legacy.Size != sourceSize {
			return contracts.Fail("conflict")
		}
	}
	if p.Digest != sourceDigest || p.Size != sourceSize {
		return contracts.Fail("conflict")
	}
	if err = s.insertRecords(ctx, tx, Records{OriginalOccurrences: []OriginalOccurrence{o}}); err != nil {
		return err
	}
	digest, err := intent(o)
	if err != nil {
		return err
	}
	result["original_occurrence_proofs"] = map[string]string{o.ID: digest}
	return nil
}

func (s *Store) originalOccurrenceReferenceSQL(publication string) string {
	reports := "json_each(o.report_publication_ids) AS refs"
	if s.backend == "postgresql" {
		reports = "jsonb_array_elements_text(CAST(o.report_publication_ids AS jsonb)) AS refs(value)"
	}
	return "EXISTS (SELECT 1 FROM original_occurrence o WHERE o.workspace_id=p.workspace_id AND " +
		"(o.publication_id=" + publication + " OR EXISTS (SELECT 1 FROM " + reports + " WHERE refs.value=" + publication + ")))"
}

func (s *Store) originalOccurrenceUsesPublication(ctx context.Context, tx *sql.Tx, publicationID string) (bool, error) {
	query := "SELECT EXISTS (SELECT 1 FROM artifact_publication p WHERE p.workspace_id=? AND p.id=? AND " + s.originalOccurrenceReferenceSQL("p.id") + ")"
	var retained bool
	err := s.row(ctx, tx, query, s.workspace, publicationID).Scan(&retained)
	return retained, err
}
