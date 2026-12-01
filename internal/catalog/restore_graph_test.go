// SPDX-License-Identifier: Apache-2.0
package catalog

import (
	"testing"
	"time"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/workspace"
)

func TestRestoredGraphProofRequiresCompletedActivationAndExactDestination(t *testing.T) {
	ctx := t.Context()
	prior, err := workspace.Init(t.TempDir(), "Provisioned restore graph")
	if err != nil {
		t.Fatal(err)
	}
	old := localStore(t, prior.Config.WorkspaceID)
	if err = old.RegisterWorkspace(ctx, prior); err != nil {
		t.Fatal(err)
	}
	active := *prior
	active.Config = prior.Config
	active.Config.WorkspaceID = contracts.ID()
	active.Config.CredentialNamespaceID = prior.CredentialNamespace()
	source := localStore(t, active.Config.WorkspaceID)
	snapshot, err := source.Export(ctx)
	if err != nil {
		t.Fatal(err)
	}
	selected, err := OpenSQLite(ctx, old.sqlitePath, active.Config.WorkspaceID)
	if err != nil {
		t.Fatal(err)
	}
	defer selected.Close()
	lease, err := selected.RestorePortableFenced(ctx, snapshot, &active, nil)
	if err != nil {
		t.Fatal(err)
	}
	changed := false
	update := func() error { changed = true; return nil }
	if err = selected.WithRestoredGraphProof(ctx, &active, prior, update); err == nil || changed {
		t.Fatal("pending activation allowed graph ownership to change")
	}
	if err = selected.CompletePortableActivation(ctx, lease, snapshot.Digest, &active); err != nil {
		t.Fatal(err)
	}
	wrong := active
	wrong.Config.Profiles.Graph.ID = contracts.ID()
	if err = selected.WithRestoredGraphProof(ctx, &wrong, prior, update); err == nil || changed {
		t.Fatal("edited destination profile passed portable proof")
	}
	wrongPrior := *prior
	wrongPrior.Config.WorkspaceID = contracts.ID()
	if err = selected.WithRestoredGraphProof(ctx, &active, &wrongPrior, update); err == nil || changed {
		t.Fatal("unprovisioned predecessor passed catalog proof")
	}
	concurrent, err := old.BeginTransfer(ctx, contracts.ID(), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if err = selected.WithRestoredGraphProof(ctx, &active, prior, update); err == nil || changed {
		t.Fatal("another transfer's predecessor was taken over")
	}
	if err = old.EndTransfer(ctx, concurrent); err != nil {
		t.Fatal(err)
	}
	if err = selected.WithRestoredGraphProof(ctx, &active, prior, update); err != nil || !changed {
		t.Fatalf("complete exact graph transition was rejected: %v", err)
	}
}
