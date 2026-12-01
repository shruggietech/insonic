//go:build system_ladybug

// SPDX-License-Identifier: Apache-2.0
package graph

import (
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/workspace"
)

func TestProvisionedLadybugOwnerReassignmentIsExactAndEmpty(t *testing.T) {
	for _, name := range []string{"empty", "foreign-owner", "checkpoint", "extra-table"} {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			w, e := workspace.Init(t.TempDir(), "Graph ownership fixture")
			if e != nil {
				t.Fatal(e)
			}
			former := w.Config.WorkspaceID
			g, e := Initialize(ctx, w, nil, nil)
			if e != nil {
				t.Fatal(e)
			}
			switch name {
			case "checkpoint":
				e = g.FenceGeneration(ctx, former, contracts.ID(), 1)
			case "extra-table":
				tx, err := g.(*adapter).engine.Begin(ctx, false)
				if err != nil {
					g.Close()
					t.Fatal(err)
				}
				_, e = tx.Query(ctx, true, "CREATE NODE TABLE OtherData(id STRING PRIMARY KEY)", nil)
				if e == nil {
					e = tx.Commit(ctx)
				}
				tx.Rollback(ctx)
			}
			g.Close()
			if e != nil {
				t.Fatal(e)
			}
			prior := *w
			w.Config.WorkspaceID = contracts.ID()
			predecessor := former
			if name == "foreign-owner" {
				predecessor = contracts.ID()
			}
			if strict, err := Initialize(ctx, w, nil, nil); contracts.SafeError(err).Code != "workspace_mismatch" {
				if strict != nil {
					strict.Close()
				}
				t.Fatalf("ordinary binding accepted a foreign owner: %v", err)
			}
			g, e = ReassignProvisionedLadybug(ctx, w, predecessor)
			if name != "empty" {
				if g != nil {
					g.Close()
				}
				if contracts.SafeError(e).Code != "workspace_mismatch" {
					t.Fatalf("unsafe graph was accepted: %v", e)
				}
				g, e = Initialize(ctx, &prior, nil, nil)
				if e != nil {
					t.Fatalf("refused graph lost its original owner: %v", e)
				}
				g.Close()
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			g.Close()
			for range 2 {
				g, e = ReassignProvisionedLadybug(ctx, w, predecessor)
				if e != nil {
					t.Fatalf("already repaired graph could not be reopened: %v", e)
				}
				g.Close()
			}
		})
	}
}
