// SPDX-License-Identifier: Apache-2.0
package graph

import (
	"context"
	"os"

	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/workspace"
)

// ReassignProvisionedLadybug changes only the owner marker of an empty graph.
// Callers must hold the catalog proof for this exact workspace transition.
func ReassignProvisionedLadybug(ctx context.Context, w *workspace.Workspace, predecessor string) (Adapter, error) {
	target := w.Config.WorkspaceID
	if w.Config.Profiles.Graph.Adapter != "ladybugdb" || !contracts.ValidID(predecessor) ||
		!contracts.ValidID(target) || predecessor == target {
		return nil, contracts.Fail("workspace_mismatch")
	}
	path, e := ladybugProfilePath(w)
	if e != nil {
		return nil, e
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() {
		return nil, contracts.Fail("workspace_mismatch")
	}
	g, e := OpenLadybug(path)
	if e != nil {
		return nil, e
	}
	a, ok := g.(*adapter)
	if !ok {
		g.Close()
		return nil, contracts.Fail("unsupported_capability")
	}
	if expected := w.Config.Profiles.Graph.ExpectedBackendVersion; expected != "" && expected != a.version {
		g.Close()
		return nil, contracts.Fail("incompatible_version")
	}
	if e = a.reassignEmptyLadybug(ctx, predecessor, target); e != nil {
		g.Close()
		return nil, e
	}
	return g, nil
}

func (a *adapter) reassignEmptyLadybug(ctx context.Context, predecessor, target string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	tx, e := a.engine.Begin(ctx, false)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	owners, e := tx.Query(ctx, false, "MATCH (o:GraphOwner) RETURN o.id AS id,o.workspace AS workspace LIMIT 2", nil)
	if e != nil {
		return e
	}
	if len(owners) != 1 || owners[0]["id"] != "owner" {
		return contracts.Fail("workspace_mismatch")
	}
	if owners[0]["workspace"] == target {
		return nil // Another retry already completed the same handoff.
	}
	if owners[0]["workspace"] != predecessor {
		return contracts.Fail("workspace_mismatch")
	}
	tables, e := tx.Query(ctx, false, "CALL SHOW_TABLES() RETURN name LIMIT 6", nil)
	if e != nil {
		return e
	}
	expected := map[string]bool{"Entity": true, "EvidenceLink": true, "GraphCheckpoint": true, "GraphOwner": true, "GraphReceipt": true}
	for _, row := range tables {
		name, ok := row["name"].(string)
		if !ok || !expected[name] {
			return contracts.Fail("workspace_mismatch")
		}
		delete(expected, name)
	}
	if len(expected) != 0 {
		return contracts.Fail("workspace_mismatch")
	}
	for _, query := range []string{
		"MATCH (n:Entity) RETURN n.id AS id LIMIT 1",
		"MATCH (:Entity)-[r:EvidenceLink]->(:Entity) RETURN r.id AS id LIMIT 1",
		"MATCH (n:GraphCheckpoint) RETURN n.id AS id LIMIT 1",
		"MATCH (n:GraphReceipt) RETURN n.id AS id LIMIT 1",
	} {
		rows, e := tx.Query(ctx, false, query, nil)
		if e != nil {
			return e
		}
		if len(rows) != 0 {
			return contracts.Fail("workspace_mismatch")
		}
	}
	if _, e = tx.Query(ctx, true, "MATCH (o:GraphOwner) WHERE o.id=$id SET o.workspace=$workspace",
		map[string]any{"id": "owner", "workspace": target}); e != nil {
		return e
	}
	return tx.Commit(ctx)
}
