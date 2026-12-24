// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"
	"github.com/shruggietech/insonic/internal/backendsetup"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/explore"
	"github.com/shruggietech/insonic/internal/graph"
	"time"
)

func (a *App) openGraph(ctx context.Context) (graph.Adapter, error) {
	if a.Graph != nil {
		return a.Graph, nil
	}
	g, e := graph.Initialize(ctx, a.Workspace, a.secrets, nil)
	if e != nil {
		if contracts.SafeError(e).Code != "workspace_mismatch" || a.Workspace.Config.Profiles.Graph.Adapter != "ladybugdb" {
			return nil, e
		}
		prior, proofErr := backendsetup.RestoredGraphPredecessor(a.Workspace)
		if proofErr != nil {
			return nil, e
		}
		repairErr := a.Catalog.WithRestoredGraphProof(ctx, a.Workspace, prior, func() error {
			var reassignErr error
			g, reassignErr = graph.ReassignProvisionedLadybug(ctx, a.Workspace, prior.Config.WorkspaceID)
			return reassignErr
		})
		if repairErr != nil {
			switch contracts.SafeError(repairErr).Code {
			case "workspace_mismatch", "not_found", "conflict", "invalid_request":
				return nil, e
			default:
				return nil, repairErr
			}
		}
	}
	a.Graph = g
	return g, nil
}
func (a *App) drainGraph(ctx context.Context, g graph.Adapter) error {
	for {
		status, e := a.Catalog.GraphStatus(ctx)
		if e != nil {
			return e
		}
		if status["pending_events"] == 0 {
			return nil
		}
		claim, e := a.Catalog.ClaimOutbox(ctx, a.Catalog.GraphTarget(), a.Session, leaseTTL)
		if e != nil {
			return e
		}
		if e = a.applyOutbox(ctx, g, claim, false); e != nil {
			return e
		}
	}
}
func (a *App) applyOutbox(ctx context.Context, g graph.Adapter, claim catalog.OutboxClaim, rebuild bool) error {
	if !rebuild {
		if e := g.FenceGeneration(ctx, claim.WorkspaceID, claim.Target, claim.Generation); e != nil {
			return e
		}
	}
	// Database work can outlive one catalog lease. Renewal runs independently,
	// cancels stale publication and joins before acknowledgement.
	call, cancel := context.WithCancel(ctx)
	done := make(chan error, 1)
	stop := make(chan struct{})
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for {
			select {
			case <-stop:
				done <- nil
				return
			case <-call.Done():
				done <- call.Err()
				return
			case <-tick.C:
				if _, e := a.Catalog.RenewOutbox(call, claim, leaseTTL); e != nil {
					cancel()
					done <- e
					return
				}
			}
		}
	}()
	var e error
	if rebuild {
		e = g.Rebuild(call, claim)
	} else {
		e = g.ApplyRevision(call, claim)
	}
	close(stop)
	renewal := <-done
	cancel()
	if e != nil {
		return e
	}
	if renewal != nil {
		return renewal
	}
	return a.Catalog.AcknowledgeOutbox(ctx, claim)
}
func (a *App) publishGraph(ctx context.Context) (graph.Adapter, explore.Corpus, error) {
	g, e := a.openGraph(ctx)
	if e != nil {
		return nil, explore.Corpus{}, e
	}
	if e = a.drainGraph(ctx, g); e != nil {
		return g, explore.Corpus{}, e
	}
	for attempt := 0; attempt < 3; attempt++ {
		revision, records, e := a.Catalog.ExplorationRecords(ctx)
		if e != nil {
			return g, explore.Corpus{}, e
		}
		workspaceID := a.Workspace.Config.WorkspaceID
		c, e := explore.Build(catalog.Snapshot{WorkspaceID: workspaceID, Revision: revision, Records: records})
		if e != nil {
			return g, c, e
		}
		if !contracts.GraphSnapshotWithinRowLimits(len(c.Refs.Nodes), len(c.Refs.Edges)) {
			return g, c, contracts.Fail("input_limit")
		}
		existing, e := g.ReadRefs(ctx, workspaceID)
		if e != nil {
			return g, c, e
		}
		old, _ := json.Marshal(existing)
		current, _ := json.Marshal(c.Refs)
		status, e := a.Catalog.GraphStatus(ctx)
		if e != nil {
			return g, c, e
		}
		if string(old) == string(current) && (status["projection_ready"] == 1 || status["checkpoint"] == 0) {
			return g, c, nil
		}
		event, _ := json.Marshal(graph.Change{Kind: "refresh", CatalogRevision: revision, Nodes: c.Refs.Nodes, Edges: c.Refs.Edges})
		_, e = a.Catalog.EnqueueGraphRefresh(ctx, contracts.ID(), revision, event)
		if typed, ok := e.(*contracts.Error); ok && typed.Code == "conflict" {
			continue
		}
		if e != nil {
			return g, c, e
		}
		if e = a.drainGraph(ctx, g); e != nil {
			return g, c, e
		}
		// Re-read facts after publication, because another writer can invalidate it.
		status, e = a.Catalog.GraphStatus(ctx)
		if e != nil {
			return g, c, e
		}
		if status["pending_events"] != 0 {
			continue
		}
		return g, c, nil
	}
	return g, explore.Corpus{}, contracts.Fail("conflict")
}
func (a *App) graphState(ctx context.Context) (any, error) {
	status, e := a.Catalog.GraphStatus(ctx)
	if e != nil {
		return nil, e
	}
	out := map[string]any{"adapter_id": a.Workspace.Config.Profiles.Graph.Adapter, "outbox": status, "state": "configured"}
	if a.Graph != nil {
		cp, e := a.Graph.ReadCheckpoint(ctx, a.Workspace.Config.WorkspaceID, a.Catalog.GraphTarget())
		if e != nil {
			return nil, e
		}
		out["checkpoint"] = cp
		out["state"] = "available"
		out["fresh"] = status["pending_events"] == 0
	}
	return out, nil
}
func (a *App) maintainGraph(ctx context.Context) {
	defer a.wg.Done()
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			a.graphMu.Lock()
			if a.Graph != nil {
				status, e := a.Catalog.GraphStatus(ctx)
				if e == nil && (status["pending_events"] > 0 ||
					(status["checkpoint"] > 0 && status["projection_ready"] == 0)) {
					_, _, _ = a.publishGraph(ctx)
				}
			}
			a.graphMu.Unlock()
		}
	}
}

var _ catalog.OutboxClaim
