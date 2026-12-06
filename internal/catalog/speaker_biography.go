// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"regexp"

	"github.com/shruggietech/insonic/internal/biography"
	"github.com/shruggietech/insonic/internal/contracts"
)

const speakerBiographyProofs = "speaker_biography_proofs"

var biographyNamespace = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{0,127}$`)

// SpeakerBiography attaches a saved biography to an explicitly mapped native
// speaker. Its source identity and revision are independent of voice models.
type SpeakerBiography struct {
	ID              string          `json:"id"`
	Revision        int64           `json:"revision"`
	SourceNamespace string          `json:"source_namespace"`
	SourceID        string          `json:"source_id"`
	Biography       json.RawMessage `json:"biography"`
}

func validateSpeakerBiography(v SpeakerBiography) error {
	if !contracts.ValidID(v.ID) || !biographyNamespace.MatchString(v.SourceNamespace) || !identityText(v.SourceID, 512) {
		return contracts.Fail("invalid_request")
	}
	_, err := biography.Parse(v.Biography)
	return err
}

func (s *Store) SpeakerBiography(ctx context.Context, id string) (v SpeakerBiography, err error) {
	err = s.readOne(ctx, "SpeakerBiographies", id, &v)
	return
}

// PutSpeakerBiography elects a speaker and source pair once. A replacement
// requires the current biography revision and the same source pair.
func (s *Store) PutSpeakerBiography(ctx context.Context, op string, expected int64, v SpeakerBiography) (SpeakerBiography, error) {
	if !validIdentityMutation(op, expected) {
		return SpeakerBiography{}, contracts.Fail("invalid_request")
	}
	v.Revision = 0
	if err := validateSpeakerBiography(v); err != nil {
		return SpeakerBiography{}, err
	}
	var err error
	v.Biography, err = canonical(v.Biography)
	if err != nil {
		return SpeakerBiography{}, err
	}
	if len(v.Biography) > biography.MaxBytes {
		return SpeakerBiography{}, contracts.Fail("input_limit")
	}
	digest, err := intent([]any{"speaker-biography", expected, v})
	if err != nil {
		return SpeakerBiography{}, err
	}
	contentDigest := hash(v.Biography)
	var result SpeakerBiography
	err = s.write(ctx, func(tx *sql.Tx, revision int64) error {
		receipt, found, err := s.replay(ctx, tx, op, digest)
		if err != nil {
			return err
		}
		if found {
			var accepted struct {
				Revision int64 `json:"biography_revision"`
			}
			if json.Unmarshal(receipt.Result, &accepted) != nil || accepted.Revision < 1 {
				return contracts.Fail("invalid_request")
			}
			result = v
			result.Revision = accepted.Revision
			return nil
		}
		var speakerID string
		if err = s.row(ctx, tx, "SELECT id FROM speaker WHERE workspace_id=? AND id=?", s.workspace, v.ID).Scan(&speakerID); err != nil {
			return err
		}
		var current SpeakerBiography
		err = s.domainTx(ctx, tx, "SpeakerBiographies", v.ID, &current)
		if err != nil && err != sql.ErrNoRows {
			return err
		}
		if current.Revision != 0 {
			if current.SourceNamespace != v.SourceNamespace || current.SourceID != v.SourceID {
				return contracts.Fail("conflict")
			}
			currentDigest, err := intent(current.Biography)
			if err != nil {
				return err
			}
			if currentDigest == contentDigest {
				result = current
				_, err = s.accept(ctx, tx, op, digest, revision, map[string]any{"biography_revision": current.Revision})
				return err
			}
		}
		if current.Revision != expected {
			return contracts.Condition("conflict", "revision_stale")
		}
		// The schema's unique source pair rejects a source already mapped to
		// another native speaker in both supported engines.
		result = v
		result.Revision = revision + 1
		if err = s.putDomain(ctx, tx, "SpeakerBiographies", result); err != nil {
			return err
		}
		proof, err := intent(result)
		if err != nil {
			return err
		}
		_, err = s.accept(ctx, tx, op, digest, revision, map[string]any{
			"biography_revision": result.Revision, speakerBiographyProofs: map[string]string{result.ID: proof},
		})
		return err
	})
	if err != nil {
		return SpeakerBiography{}, err
	}
	return result, nil
}
