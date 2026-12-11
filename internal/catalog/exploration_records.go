// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"database/sql"

	"github.com/shruggietech/insonic/internal/contracts"
)

var explorationFields = map[string]bool{
	"Aliases": true, "Artifacts": true, "Assets": true, "BaseModels": true,
	"Dates": true, "DateSelections": true, "Datasets": true, "Extractions": true,
	"Library": true, "Media": true, "MediaAssets": true, "Members": true,
	"Metadata": true, "ModelAliases": true, "ModelAssociations": true, "Models": true,
	"ModelSources": true, "Observations": true, "RosterMembers": true,
	"Rosters": true, "Runs": true, "Segments": true, "SpeakerMappings": true,
	"SpeakerOutputs": true, "SpeakerProfiles": true, "Speakers": true, "Terms": true,
	"Versions": true,
}

func (s *Store) beginReadSnapshot(ctx context.Context) (*sql.Tx, func(), error) {
	db := s.db
	closeDB := func() {}
	if s.backend == "sqlite" {
		// Catalog writes use BEGIN IMMEDIATE. Read through a deferred, read-only
		// connection so scanning transcripts leaves the WAL writer available.
		u := sqliteURL(s.sqlitePath)
		u.RawQuery = "mode=ro"
		readDB, err := sql.Open("sqlite3", u.String())
		if err != nil {
			return nil, nil, sanitize(err)
		}
		db = readDB
		closeDB = func() { readDB.Close() }
	}
	options := &sql.TxOptions{ReadOnly: true}
	if s.backend == "postgresql" {
		options.Isolation = sql.LevelRepeatableRead
	}
	tx, err := db.BeginTx(ctx, options)
	if err != nil {
		closeDB()
		return nil, nil, sanitize(err)
	}
	return tx, func() {
		tx.Rollback()
		closeDB()
	}, nil
}

// ExplorationRecords reads current graph facts at the same catalog revision.
func (s *Store) ExplorationRecords(ctx context.Context) (int64, Records, error) {
	tx, done, err := s.beginReadSnapshot(ctx)
	if err != nil {
		return 0, Records{}, err
	}
	defer done()
	var revision int64
	if err = s.row(ctx, tx, "SELECT revision FROM workspace WHERE id=?", s.workspace).Scan(&revision); err != nil {
		return 0, Records{}, sanitize(err)
	}
	records, err := s.readRecordFields(ctx, tx, explorationFields)
	if err != nil {
		return 0, Records{}, sanitize(err)
	}
	records.Recordings, err = s.explorationRecordings(ctx, tx)
	if err != nil {
		return 0, Records{}, sanitize(err)
	}
	return revision, records, sanitize(tx.Commit())
}

func (s *Store) explorationRecordings(ctx context.Context, tx *sql.Tx) ([]Recording, error) {
	rows, err := tx.QueryContext(ctx, s.query(`SELECT id,revision,document_digest,document
		FROM current_recording WHERE workspace_id=? AND document_digest<>'' ORDER BY id`), s.workspace)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var recordings []Recording
	for rows.Next() {
		var r Recording
		var document []byte
		if err = rows.Scan(&r.ID, &r.Revision, &r.DocumentDigest, &document); err != nil {
			return nil, err
		}
		// Admission validated the complete Cue JSON. Bind the accepted bytes
		// before the exploration evaluator decodes its cue fields.
		if hash(document) != r.DocumentDigest {
			return nil, contracts.Fail("checksum_mismatch")
		}
		r.Document = document
		recordings = append(recordings, r)
	}
	return recordings, rows.Err()
}
