// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
)

func libraryBrowseSnapshotSuite(t *testing.T, store *Store) {
	t.Helper()
	ctx := context.Background()
	claim, entry, recording := recordingFixture(t, store)
	read := func(expected *int64) (int64, []LibraryBrowseEntry, error) {
		var rows []LibraryBrowseEntry
		rev, err := store.VisitLibrary(ctx, expected, func(row LibraryBrowseEntry) error {
			rows = append(rows, row)
			return nil
		})
		return rev, rows, err
	}
	revision, rows, err := read(nil)
	if err != nil || len(rows) != 1 || rows[0].ID != entry.ID || rows[0].Transcript != "missing" ||
		rows[0].Title != entry.Title || rows[0].Class != entry.Class || string(rows[0].Dates) != string(entry.Dates) {
		t.Fatalf("unprocessed library projection: %+v, %v", rows, err)
	}
	if _, err = store.CommitRecording(ctx, claim, 0, recording); err != nil {
		t.Fatal(err)
	}
	if _, rows, err = read(&revision); err == nil || contracts.SafeError(err).Code != "conflict" || len(rows) != 0 {
		t.Fatalf("stale library projection: %+v, %v", rows, err)
	}
	next, rows, err := read(nil)
	if err != nil || next <= revision || len(rows) != 1 || rows[0].Transcript != "no-speech" {
		t.Fatalf("updated library projection: %+v, %v", rows, err)
	}
}

func TestSQLiteLibraryBrowseSnapshot(t *testing.T) {
	libraryBrowseSnapshotSuite(t, localStore(t, contracts.ID()))
}

func TestSQLiteLibraryBrowseWhileWriterHoldsTransaction(t *testing.T) {
	ctx := context.Background()
	store := localStore(t, contracts.ID())
	_, entry, _ := recordingFixture(t, store)
	writer, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Rollback()
	if _, err = store.exec(ctx, writer, "UPDATE library_entry SET title=? WHERE workspace_id=? AND id=?",
		"Uncommitted update", store.workspace, entry.ID); err != nil {
		t.Fatal(err)
	}
	bounded, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var titles []string
	_, err = store.VisitLibrary(bounded, nil, func(row LibraryBrowseEntry) error {
		titles = append(titles, row.Title)
		return nil
	})
	if err != nil || len(titles) != 1 || titles[0] != entry.Title {
		t.Fatalf("browse did not coexist with the WAL writer: %v, %v", titles, err)
	}
}
