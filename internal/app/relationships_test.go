// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
	"github.com/shruggietech/insonic/internal/explore"
	"github.com/shruggietech/insonic/internal/graph"
)

type relationshipFixtureCatalog struct {
	answerGraphCatalog
	ready int64
}

type relationshipLabelCatalog struct {
	catalog.Catalog
	person catalog.SpeakerIdentity
	source catalog.Extraction
}

func (c relationshipLabelCatalog) Speaker(context.Context, string) (catalog.SpeakerIdentity, error) {
	return c.person, nil
}

func (c relationshipLabelCatalog) Extraction(context.Context, string) (catalog.Extraction, error) {
	return c.source, nil
}

func TestRelationshipLabelsUseCurrentAliasAndAssertionText(t *testing.T) {
	speaker, alias, media := contracts.ID(), contracts.ID(), contracts.ID()
	digest := strings.Repeat("b", 64)
	statement := evidence.Assertion{ID: "assertion-one", Subject: "Research team", Relation: "selected", Object: "the final design"}
	raw, _ := json.Marshal([]evidence.Assertion{statement})
	store := relationshipLabelCatalog{
		person: catalog.SpeakerIdentity{Speaker: catalog.Speaker{ID: speaker, Name: "Alex"},
			Aliases: []catalog.SpeakerAlias{{ID: alias, SpeakerID: speaker, Text: "Alexandra"}}},
		source: catalog.Extraction{ID: media, DocumentDigest: digest, Assertions: raw},
	}
	reader := relationshipReader{ctx: context.Background(), catalog: store, labels: map[string]string{},
		speakers: map[string]catalog.SpeakerIdentity{}, assertions: map[string]evidence.Assertion{}}

	aliasID := "alias:" + alias
	reader.readConnectedLabel(graph.Edge{From: "speaker:" + speaker, To: aliasID, Kind: "has-alias"})
	if got := reader.node(aliasID).Label; got != "Alexandra" {
		t.Fatalf("alias label %q", got)
	}
	assertionID := "assertion:" + media + ":" + digest + ":" + statement.ID
	for kind, text := range map[string]string{"subject": statement.Subject, "relation": statement.Relation, "object": statement.Object} {
		concept := "concept:" + explore.StableID(kind, text)
		reader.readConnectedLabel(graph.Edge{From: assertionID, To: concept, Kind: kind})
		if got := reader.node(concept).Label; got != text {
			t.Fatalf("%s label %q", kind, got)
		}
	}
}

func (c relationshipFixtureCatalog) GraphStatus(ctx context.Context) (map[string]int64, error) {
	status, err := c.answerGraphCatalog.GraphStatus(ctx)
	status["projection_ready"] = c.ready
	return status, err
}

func TestRelationshipsPagePinsProjectionAndChecksCurrentCue(t *testing.T) {
	a := configuredApp(t)
	w := a.Workspace.Config.WorkspaceID
	document, err := os.ReadFile("../subtitles/testdata/source.cueson.json")
	if err != nil {
		t.Fatal(err)
	}
	entry := desktopMedia(t, a, false)
	record := desktopRecording(t, a, entry, 0, document)
	cue := "cue:" + entry.ID + ":" + record.DocumentDigest + ":cue-000000"
	obsolete := "cue:" + entry.ID + ":" + strings.Repeat("a", 64) + ":cue-000000"
	term, err := a.Catalog.PutTerm(a.ctx, contracts.ID(), 0, catalog.Term{
		ID: contracts.ID(), Canonical: "Research source", State: "active", Variants: json.RawMessage("[]"),
	})
	if err != nil {
		t.Fatal(err)
	}
	seed := "term:" + term.ID
	cp := graph.Checkpoint{Generation: 1, Sequence: 2, CatalogRevision: 3}
	g := &answerFixtureGraph{checkpoint: cp, edges: []graph.Edge{
		{ID: "01", From: cue, To: seed, Kind: "mentions-term"},
		{ID: "02", From: obsolete, To: seed, Kind: "mentions-term"},
		{ID: "03", From: "speaker:" + contracts.ID(), To: seed, Kind: "uses-term"},
	}}
	for n := 4; n <= 15; n++ {
		g.edges = append(g.edges, graph.Edge{ID: fmt.Sprintf("%02d", n), From: "speaker:" + contracts.ID(), To: seed, Kind: "uses-term"})
	}
	c := relationshipFixtureCatalog{answerGraphCatalog: answerGraphCatalog{Catalog: a.Catalog, checkpoint: cp}, ready: 1}
	a.graphMu.Lock()
	a.Graph, a.Catalog = g, c
	a.graphMu.Unlock()

	read := func(node, basis, cursor string) (relationshipPage, error) {
		t.Helper()
		in, _ := json.Marshal(map[string]string{"node": node, "basis": basis, "cursor": cursor})
		out, err := a.relationshipNeighborhood(contracts.Request{WorkspaceID: w, Data: in})
		if err != nil {
			return relationshipPage{}, err
		}
		return out.(relationshipPage), nil
	}
	first, err := read(seed, "", "")
	if err != nil || first.GraphState != "current" || len(first.Edges) != 12 || first.Next == "" {
		t.Fatalf("first page %#v, %v", first, err)
	}
	cite := first.Edges[0].Citation
	if cite == nil || cite.MediaID != entry.ID || cite.RecordingRevision != record.Revision ||
		cite.DocumentDigest != record.DocumentDigest || cite.StartUS == "" || cite.EndUS == "" ||
		first.Edges[1].Citation != nil || first.Edges[2].Citation != nil {
		t.Fatalf("incorrect scope or source authority in %#v", first.Edges[:3])
	}
	next, err := read(seed, first.Basis, first.Next)
	if err != nil || len(next.Edges) != 3 || next.Edges[0].ID != "13" {
		t.Fatalf("continuation %#v, %v", next, err)
	}
	if _, err = read(cue, first.Basis, first.Next); err == nil {
		t.Fatal("cursor was reused for a different node")
	}
	a.graphMu.Lock()
	g.checkpoint.Sequence++
	c.checkpoint = g.checkpoint
	a.Catalog = c
	a.graphMu.Unlock()
	if _, err = read(seed, first.Basis, first.Next); err == nil || contracts.SafeError(err).Code != "conflict" {
		t.Fatalf("old cursor accepted a changed projection: %v", err)
	}
	a.graphMu.Lock()
	c.ready = 0
	a.Catalog = c
	a.graphMu.Unlock()
	lag, err := read(seed, "", "")
	if err != nil || lag.GraphState != "lagging" || len(lag.Edges) != 0 {
		t.Fatalf("an acknowledged invalidation appeared current: %#v, %v", lag, err)
	}
	a.graphMu.Lock()
	a.Catalog = c.Catalog
	a.Graph = nil
	a.graphMu.Unlock()
}
