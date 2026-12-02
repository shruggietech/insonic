// SPDX-License-Identifier: Apache-2.0
package graph

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/shruggietech/insonic/internal/contracts"
)

func TestGraphSnapshotProjectionLimits(t *testing.T) {
	if !contracts.GraphSnapshotWithinRowLimits(contracts.MaxGraphSnapshotNodes, contracts.MaxGraphSnapshotEdges) ||
		contracts.GraphSnapshotWithinRowLimits(contracts.MaxGraphSnapshotNodes+1, 0) ||
		contracts.GraphSnapshotWithinRowLimits(0, contracts.MaxGraphSnapshotEdges+1) {
		t.Fatal("snapshot row ceilings did not preserve their inclusive limits")
	}
	change := Change{Kind: "refresh", CatalogRevision: 1, Nodes: make([]Node, 100001), Edges: make([]Edge, 200001)}
	for i := range change.Nodes {
		change.Nodes[i] = Node{ID: strconv.Itoa(i), Kind: "cue", Reference: json.RawMessage(`{}`)}
	}
	for i := range change.Edges {
		change.Edges[i] = Edge{ID: strconv.Itoa(i), From: "0", To: "1", Kind: "contains-cue"}
	}
	if _, err := validateChange(testClaim(contracts.ID(), contracts.ID(), 1, 1, change)); err != nil {
		t.Fatal("valid projection above the former row ceilings was rejected", err)
	}
}
