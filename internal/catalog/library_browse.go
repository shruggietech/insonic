// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/shruggietech/insonic/internal/contracts"
)

// LibraryBrowseEntry is the projection used to browse accepted library entries.
// Large metadata captures, documents, and the graph are outside this read.
type LibraryBrowseEntry struct {
	ID, Title, Class, Transcript string
	Dates                        json.RawMessage
}

func (s *Store) VisitLibrary(ctx context.Context, expected *int64, visit func(LibraryBrowseEntry) error) (int64, error) {
	options := &sql.TxOptions{ReadOnly: true}
	if s.backend == "postgresql" {
		options.Isolation = sql.LevelRepeatableRead
	}
	tx, err := s.db.BeginTx(ctx, options)
	if err != nil {
		return 0, sanitize(err)
	}
	defer tx.Rollback()

	var revision int64
	if err = s.row(ctx, tx, "SELECT revision FROM workspace WHERE id=?", s.workspace).Scan(&revision); err != nil {
		return 0, sanitize(err)
	}
	if expected != nil && *expected != revision {
		return 0, contracts.Fail("conflict")
	}
	rows, err := tx.QueryContext(ctx, s.query(`
		SELECT l.id,l.title,l.class,l.dates,COALESCE(r.state,'missing')
		FROM library_entry l
		LEFT JOIN current_recording r ON r.workspace_id=l.workspace_id AND r.id=l.id
		WHERE l.workspace_id=? ORDER BY l.id`), s.workspace)
	if err != nil {
		return 0, sanitize(err)
	}
	defer rows.Close()
	for rows.Next() {
		var entry LibraryBrowseEntry
		var dates string
		if err = rows.Scan(&entry.ID, &entry.Title, &entry.Class, &dates, &entry.Transcript); err != nil {
			return 0, sanitize(err)
		}
		entry.Dates = json.RawMessage(dates)
		if err = visit(entry); err != nil {
			return 0, err
		}
	}
	if err = rows.Err(); err != nil {
		return 0, sanitize(err)
	}
	return revision, sanitize(tx.Commit())
}
