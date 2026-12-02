// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/mattn/go-sqlite3"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/workspace"
)

func TestSQLiteSharedRestoreKeepsOriginalFenceAcrossWriter(t *testing.T) {
	for _, cancelled := range []bool{false, true} {
		name := "commit"
		if cancelled {
			name = "cancel"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			source := localStore(t, contracts.ID())
			snap, err := source.Export(ctx)
			if err != nil {
				t.Fatal(err)
			}
			original := localStore(t, contracts.ID())
			selected, err := OpenSQLite(ctx, original.sqlitePath, source.workspace)
			if err != nil {
				t.Fatal(err)
			}
			defer selected.Close()
			lease, err := original.BeginTransfer(ctx, contracts.ID(), time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			competing := sqliteURL(original.sqlitePath)
			competing.RawQuery = "_txlock=immediate&_busy_timeout=0"
			other, err := sql.Open("sqlite3", competing.String())
			if err != nil {
				t.Fatal(err)
			}
			defer other.Close()
			work, cancel := context.WithCancel(ctx)
			defer cancel()
			paused, resumed := false, false
			work = WithSQLiteRestoreTransfer(work, original, lease, func(context.Context) (func(bool), error) {
				paused = true
				return func(replaced bool) { resumed = !replaced }, nil
			})
			entered := false
			importErr := selected.restoreSnapshot(work, snap, nil, true, func(tx *sql.Tx) error {
				// An independent connection is immediately busy here. This is
				// also where a separate heartbeat would block the import.
				writer, err := other.BeginTx(work, nil)
				var busy sqlite3.Error
				if err == nil {
					writer.Rollback()
					return errors.New("independent SQLite writer entered the restore transaction")
				}
				if !errors.As(err, &busy) || busy.Code != sqlite3.ErrBusy {
					return err
				}
				if !paused || resumed {
					return errors.New("renewal was not paused during the selected writer")
				}
				// Model a long transaction passing the preexisting wall-clock
				// expiry without a timed sleep or a second connection.
				if _, err = original.exec(work, tx, "UPDATE workspace_lease SET lease_until=1 WHERE workspace_id=? AND role='portable-transfer'", original.workspace); err != nil {
					return err
				}
				entered = true
				if cancelled {
					cancel()
				}
				return nil
			})
			if !entered || !resumed {
				t.Fatalf("restore did not enter the writer and release the renewal gate: %v", importErr)
			}
			if cancelled {
				revision, err := selected.Revision(ctx)
				if importErr == nil || err != nil || revision != 0 {
					t.Fatalf("cancelled transfer admitted catalog state: %d, %v, %v", revision, importErr, err)
				}
				return
			}
			if importErr != nil {
				t.Fatal(importErr)
			}
			var owner string
			var generation, until int64
			if err := original.db.QueryRowContext(ctx, "SELECT owner_id,generation,lease_until FROM workspace_lease WHERE workspace_id=? AND role='portable-transfer'", original.workspace).Scan(&owner, &generation, &until); err != nil {
				t.Fatal(err)
			}
			if owner != lease.OwnerID || generation != lease.Generation || until <= time.Now().UnixNano() {
				t.Fatal("the original fence was not renewed atomically with the imported scope")
			}
			if _, err := original.PutNamedSetting(ctx, contracts.ID(), "competing-writer", 0, json.RawMessage(`{}`)); contracts.SafeError(err).Code != "conflict" {
				t.Fatalf("ordinary write entered the original scope after import: %v", err)
			}
		})
	}
}

func TestSQLiteSharedRestoreHandsOffSameScopeHeartbeat(t *testing.T) {
	ctx := t.Context()
	destination, err := workspace.Init(t.TempDir(), "SQLite restore destination")
	if err != nil {
		t.Fatal(err)
	}
	source := localStore(t, destination.Config.WorkspaceID)
	snap, err := source.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	original := localStore(t, destination.Config.WorkspaceID)
	selected, err := OpenSQLite(ctx, original.sqlitePath, original.workspace)
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	lease, err := original.BeginTransfer(ctx, contracts.ID(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	pauses, handoff := 0, false
	owned := WithSQLiteRestoreTransfer(WithTransfer(ctx, lease), original, lease, func(context.Context) (func(bool), error) {
		pauses++
		return func(replaced bool) { handoff = replaced }, nil
	})
	wrong := snap
	wrong.Revision++
	if _, err := selected.RestorePortableFenced(owned, wrong, destination, nil); err == nil || pauses != 0 {
		t.Fatalf("invalid snapshot paused renewal before validation: %v", err)
	}
	activation, err := selected.RestorePortableFenced(owned, snap, destination, nil)
	if err != nil || pauses != 1 || !handoff || activation.Generation != lease.Generation+1 || activation.OwnerID == lease.OwnerID {
		t.Fatalf("activation did not replace the original renewal generation: %+v, %v", activation, err)
	}
	if err := original.RenewTransfer(ctx, lease, time.Minute); contracts.SafeError(err).Code != "conflict" {
		t.Fatalf("replaced heartbeat could renew: %v", err)
	}
	if _, err := selected.PutNamedSetting(ctx, contracts.ID(), "pending", 0, json.RawMessage(`{}`)); contracts.SafeError(err).Code != "conflict" {
		t.Fatalf("pending activation admitted a competing write: %v", err)
	}
	if err := selected.CompletePortableActivation(ctx, activation, snap.Digest, destination); err != nil {
		t.Fatal(err)
	}
	if err := selected.EndTransfer(ctx, activation); err != nil {
		t.Fatal(err)
	}
	if _, err := selected.PutNamedSetting(ctx, contracts.ID(), "activated", 0, json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
}
