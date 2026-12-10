// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"testing"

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
