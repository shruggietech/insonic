//go:build system_ladybug

// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/shruggietech/insonic/internal/backendsetup"
	"github.com/shruggietech/insonic/internal/backup"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/graph"
	"github.com/shruggietech/insonic/internal/workspace"
)

func TestProvisionedNativeGraphRebuildAfterPortableRestore(t *testing.T) {
	ctx := context.Background()
	source, err := workspace.Init(t.TempDir(), "Source library")
	if err != nil {
		t.Fatal(err)
	}
	db, err := catalog.OpenWorkspace(ctx, source, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.RegisterWorkspace(ctx, source); err != nil {
		t.Fatal(err)
	}
	speakerID := contracts.ID()
	speaker := catalog.SpeakerIdentity{Speaker: catalog.Speaker{ID: speakerID, Name: "Restored speaker"}}
	if _, err := db.PutSpeaker(ctx, contracts.ID(), 0, speaker); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(t.TempDir(), "backup")
	if _, err := backup.Create(ctx, source, db, nil, backup.CreateOptions{ID: contracts.ID(), Directory: bundle, Mode: "self-contained"}); err != nil {
		t.Fatal(err)
	}

	plan, err := backendsetup.Build([]byte(`{"display_name":"Restored library"}`))
	if err != nil {
		t.Fatal(err)
	}
	target, err := backendsetup.ProvisionMode(ctx, t.TempDir(), plan, nil, "session")
	if err != nil {
		t.Fatal(err)
	}
	provisionalID := target.Config.WorkspaceID
	restoredID := source.Config.WorkspaceID
	if provisionalID == restoredID {
		t.Fatal("fixture requires different workspace IDs")
	}
	graphPath := filepath.Join(target.Root, "graph", "library.lbug")
	readOwnedGraph := func(owner, foreign string) graph.References {
		t.Helper()
		g, err := graph.OpenLadybug(graphPath)
		if err != nil {
			t.Fatal(err)
		}
		defer g.Close()
		if err := g.BindWorkspace(ctx, foreign); err == nil || contracts.SafeError(err).Code != "workspace_mismatch" {
			t.Fatalf("graph binding for foreign workspace %s: %v", foreign, err)
		}
		if err := g.BindWorkspace(ctx, owner); err != nil {
			t.Fatalf("graph binding for current owner %s: %v", owner, err)
		}
		refs, err := g.ReadRefs(ctx, owner)
		if err != nil {
			t.Fatal(err)
		}
		return refs
	}
	readOwnedGraph(provisionalID, restoredID)
	if _, err := backup.RestoreWorkspace(ctx, target, nil, bundle); err != nil {
		t.Fatal(err)
	}
	active, err := workspace.Open(target.Root)
	if err != nil {
		t.Fatal(err)
	}
	if active.Config.WorkspaceID != restoredID {
		t.Fatalf("activated workspace ID = %s, want %s", active.Config.WorkspaceID, restoredID)
	}
	readOwnedGraph(provisionalID, restoredID)

	a, err := New(active)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	response := realRequest(a, "graph.rebuild", "", nil)
	if response.Error != nil {
		t.Fatal("rebuild restored graph", response.Error)
	}
	state := response.Result.(map[string]any)
	if state["state"] != "available" || state["fresh"] != true || state["outbox"].(map[string]int64)["pending_events"] != 0 {
		t.Fatalf("restored graph is not current: %+v", state)
	}
	a.Close()

	refs := readOwnedGraph(restoredID, provisionalID)
	for _, node := range refs.Nodes {
		if node.Kind == "speaker" && node.ID == "speaker:"+speakerID {
			return
		}
	}
	t.Fatal("restored speaker is missing from the rebuilt native graph")
}
