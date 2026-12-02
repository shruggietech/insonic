// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/workspace"
)

func TestPortableRestoreIntoFreshProvisionedCatalog(t *testing.T) {
	ctx := context.Background()
	workspaceID := contracts.ID()
	source := localStore(t, workspaceID)
	if _, err := source.PutNamedSetting(ctx, contracts.ID(), "restore.fixture", 0, json.RawMessage(`{"from_backup":true}`)); err != nil {
		t.Fatal(err)
	}
	snapshot, err := source.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	destination, err := workspace.Init(t.TempDir(), "Provisioned restore")
	if err != nil {
		t.Fatal(err)
	}
	destination.Config.WorkspaceID = workspaceID
	destination.Config.Profiles.Storage.Adapter = "s3"
	destination.Config.Profiles.Storage.Configuration = map[string]any{
		"endpoint": "https://s3.example.test", "bucket": "recovery-fixture", "prefix": "restored", "region": "us-east-1",
		"authentication": "environment", "addressing_style": "path",
	}
	for _, tc := range []struct {
		name string
		edit func(t *testing.T, store *Store)
	}{
		{name: "exact provisioning"},
		{name: "user's accepted setting", edit: func(t *testing.T, store *Store) {
			if _, err := store.PutNamedSetting(ctx, contracts.ID(), "owner.fixture", 0, json.RawMessage(`true`)); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "wrong registration receipt", edit: func(t *testing.T, store *Store) {
			if _, err := store.db.ExecContext(ctx, "UPDATE operation_receipt SET result=? WHERE workspace_id=?", `{"profiles_admitted":2}`, workspaceID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "extra catalog record", edit: func(t *testing.T, store *Store) {
			if _, err := store.db.ExecContext(ctx, "INSERT INTO setting_revision(workspace_id,name,revision,value) VALUES(?,?,1,'true')", workspaceID, "owner.fixture"); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := localStore(t, workspaceID)
			if err := store.RegisterWorkspace(ctx, destination); err != nil {
				t.Fatal(err)
			}
			if err := store.Empty(ctx); err == nil || contracts.SafeError(err).Code != "conflict" {
				t.Fatalf("ordinary empty check accepted a registered catalog: %v", err)
			}
			if err := store.Restore(ctx, snapshot); err == nil || contracts.SafeError(err).Code != "conflict" {
				t.Fatalf("ordinary snapshot restore accepted a registered catalog: %v", err)
			}
			wrongDestination := *destination
			wrongDestination.Config.Profiles.Storage.ExpectedBackendVersion = "changed-profile-version"
			if err := store.EmptyForRestore(ctx, &wrongDestination); err == nil || contracts.SafeError(err).Code != "conflict" {
				t.Fatalf("changed destination was treated as the provisioned configuration: %v", err)
			}
			if tc.edit != nil {
				tc.edit(t, store)
				if err := store.EmptyForRestore(ctx, destination); err == nil || contracts.SafeError(err).Code != "conflict" {
					t.Fatalf("non-provisioning state admitted during precheck: %v", err)
				}
				if _, err := store.RestorePortableFenced(ctx, snapshot, destination, nil); err == nil || contracts.SafeError(err).Code != "conflict" {
					t.Fatalf("non-provisioning state admitted during restore: %v", err)
				}
				return
			}
			if err := store.EmptyForRestore(ctx, destination); err != nil {
				t.Fatal(err)
			}
			if _, err := store.RestorePortableFenced(ctx, snapshot, destination, nil); err != nil {
				t.Fatal(err)
			}
			value, _, err := store.NamedSetting(ctx, "restore.fixture")
			if err != nil || string(value) != `{"from_backup":true}` {
				t.Fatalf("source authority was not restored: %v", err)
			}
			p, err := store.Profile(ctx, destination.Config.Profiles.Storage.ID, destination.Config.Profiles.Storage.Revision)
			if err != nil || p.Adapter != "s3" {
				t.Fatalf("selected destination profile was not restored: %v", err)
			}
		})
	}
}
