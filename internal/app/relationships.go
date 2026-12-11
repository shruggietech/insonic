// SPDX-License-Identifier: Apache-2.0
package app

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/shruggietech/insonic/internal/answers"
	"github.com/shruggietech/insonic/internal/catalog"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/evidence"
	"github.com/shruggietech/insonic/internal/explore"
	"github.com/shruggietech/insonic/internal/graph"
)

type relationshipNode struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"`
	Label string `json:"label"`
}

type relationshipCitation struct {
	MediaID           string `json:"media_id"`
	MediaRevision     int64  `json:"media_revision"`
	RecordingRevision int64  `json:"recording_revision"`
	DocumentDigest    string `json:"document_digest"`
	SourceDigest      string `json:"source_digest"`
	StreamIndex       *int   `json:"stream_index,omitempty"`
	CueID             string `json:"cue_id"`
	Quote             string `json:"quote"`
	StartUS           string `json:"start_us,omitempty"`
	EndUS             string `json:"end_us,omitempty"`
}

type relationshipEdge struct {
	graph.Edge
	Citation *relationshipCitation `json:"citation,omitempty"`
}

type relationshipPage struct {
	GraphState string             `json:"graph_state"`
	Adapter    string             `json:"adapter"`
	Basis      string             `json:"basis,omitempty"`
	Root       relationshipNode   `json:"root"`
	Nodes      []relationshipNode `json:"nodes"`
	Edges      []relationshipEdge `json:"edges"`
	Next       string             `json:"next_cursor,omitempty"`
}

type relationshipCursor struct {
	Basis, Node, After string
}

func relationshipGraphCurrent(status map[string]int64, cp graph.Checkpoint) bool {
	return cp.Sequence > 0 && status["pending_events"] == 0 &&
		status["checkpoint"] == cp.Sequence && status["generation"] == cp.Generation &&
		status["projection_ready"] == 1
}

func (a *App) relationshipNeighborhood(req contracts.Request) (any, error) {
	var input struct {
		Node   string `json:"node"`
		Cursor string `json:"cursor,omitempty"`
		Basis  string `json:"basis,omitempty"`
	}
	if strictPayload(req.Data, &input) != nil || !contracts.ValidTextLength(input.Node, 3, 1024) ||
		!strings.Contains(input.Node, ":") || len(input.Cursor) > 3072 || len(input.Basis) > 256 {
		return nil, contracts.Fail("invalid_request")
	}
	var cursor relationshipCursor
	if input.Cursor != "" {
		raw, err := base64.RawURLEncoding.DecodeString(input.Cursor)
		if err != nil || strictPayload(raw, &cursor) != nil || input.Node != cursor.Node || cursor.Basis == "" ||
			!contracts.ValidTextLength(cursor.After, 1, 1024) || input.Basis != cursor.Basis {
			return nil, contracts.Fail("invalid_request")
		}
	}

	a.graphMu.Lock()
	defer a.graphMu.Unlock()
	ctx := a.ctx
	reader := relationshipReader{ctx: ctx, catalog: a.Catalog, cues: map[string]*answers.Item{},
		terms: map[string]catalog.Term{}, references: map[string]graph.Node{}, labels: map[string]string{},
		speakers: map[string]catalog.SpeakerIdentity{}, assertions: map[string]evidence.Assertion{}}
	out := relationshipPage{
		GraphState: "unavailable", Adapter: a.Workspace.Config.Profiles.Graph.Adapter,
		Root: reader.node(input.Node), Nodes: []relationshipNode{}, Edges: []relationshipEdge{},
	}
	g, err := a.openGraph(ctx)
	if err != nil {
		return out, nil
	}
	cp, err := g.ReadCheckpoint(ctx, req.WorkspaceID, a.Catalog.GraphTarget())
	if err != nil {
		return out, nil
	}
	status, err := a.Catalog.GraphStatus(ctx)
	if err != nil {
		return nil, err
	}
	if !relationshipGraphCurrent(status, cp) {
		if status["next_sequence"] == 0 && cp.Sequence == 0 {
			out.GraphState = "current"
			return out, nil
		}
		out.GraphState = "lagging"
		return out, nil
	}
	basis := req.WorkspaceID + "/" + strconv.FormatInt(cp.Generation, 10) + "/" +
		strconv.FormatInt(cp.Sequence, 10) + "/" + strconv.FormatInt(cp.CatalogRevision, 10)
	if input.Basis != "" && input.Basis != basis {
		return nil, contracts.Condition("conflict", "graph_checkpoint_changed")
	}
	const pageSize = 12
	page, err := g.Neighborhood(ctx, graph.NeighborhoodRequest{
		Workspace: req.WorkspaceID, Target: a.Catalog.GraphTarget(), Checkpoint: cp,
		Node: input.Node, Direction: "both", After: cursor.After, Limit: pageSize + 1,
		MaxBytes: 512 << 10, IncludeNodes: true,
	})
	if err != nil {
		return nil, err
	}
	after := ""
	if len(page.Edges) > pageSize {
		after = page.Edges[pageSize-1].ID
		page.Edges = page.Edges[:pageSize]
	}
	for _, node := range page.Nodes {
		reader.references[node.ID] = node
	}
	for _, edge := range page.Edges {
		reader.readConnectedLabel(edge)
	}
	out.Root = reader.node(input.Node)
	seen := map[string]bool{input.Node: true}
	for _, edge := range page.Edges {
		for _, id := range []string{edge.From, edge.To} {
			if !seen[id] {
				out.Nodes = append(out.Nodes, reader.node(id))
				seen[id] = true
			}
		}
		out.Edges = append(out.Edges, relationshipEdge{Edge: edge, Citation: reader.citation(edge)})
	}
	status, err = a.Catalog.GraphStatus(ctx)
	if err != nil {
		return nil, err
	}
	if !relationshipGraphCurrent(status, cp) {
		return nil, contracts.Condition("conflict", "graph_checkpoint_changed")
	}
	out.GraphState = "current"
	out.Basis = basis
	if after != "" {
		raw, _ := json.Marshal(relationshipCursor{Basis: basis, Node: input.Node, After: after})
		out.Next = base64.RawURLEncoding.EncodeToString(raw)
	}
	return out, nil
}

type relationshipReader struct {
	ctx        context.Context
	catalog    catalog.Catalog
	cues       map[string]*answers.Item
	terms      map[string]catalog.Term
	references map[string]graph.Node
	labels     map[string]string
	speakers   map[string]catalog.SpeakerIdentity
	assertions map[string]evidence.Assertion
}

func (r relationshipReader) cue(id string) *answers.Item {
	if item, exists := r.cues[id]; exists {
		return item
	}
	r.cues[id] = nil
	parts := strings.SplitN(id, ":", 4)
	if len(parts) != 4 || parts[0] != "cue" || !contracts.ValidID(parts[1]) || !answers.ValidDigest(parts[2]) {
		return nil
	}
	page, err := r.catalog.AnswerCandidates(r.ctx, catalog.AnswerPageRequest{
		RecordingID: parts[1], CueID: parts[3], Limit: 1, MaxBytes: 512 << 10,
	})
	if err != nil || len(page.Items) != 1 || page.Items[0].ID != id {
		return nil
	}
	item := &page.Items[0]
	r.cues[id] = item
	return item
}

func (r relationshipReader) node(id string) relationshipNode {
	kind, value, _ := strings.Cut(id, ":")
	out := relationshipNode{ID: id, Kind: kind, Label: r.labels[id]}
	switch kind {
	case "media":
		if entry, err := r.catalog.Library(r.ctx, value); err == nil {
			out.Label = entry.Title
		}
	case "speaker":
		out.Label = r.speaker(value).Speaker.Name
	case "term":
		out.Label = r.term(value).Canonical
	case "cue":
		if cue := r.cue(id); cue != nil {
			out.Label = cue.Text
		}
	case "document":
		media, _, _ := strings.Cut(value, ":")
		if entry, err := r.catalog.Library(r.ctx, media); err == nil {
			out.Label = entry.Title + " transcript"
		}
	case "assertion":
		if statement, ok := r.assertion(id); ok {
			out.Label = statement.Label()
		}
	case "voice":
		var voice struct {
			MediaID        string `json:"media_id"`
			Document       string `json:"document_digest"`
			LocalSpeakerID string `json:"local_speaker_id"`
		}
		if json.Unmarshal(r.references[id].Reference, &voice) == nil &&
			explore.LocalVoiceID(voice.MediaID, voice.Document, voice.LocalSpeakerID) == id {
			out.Kind = "local-voice"
			out.Label = voice.LocalSpeakerID
			if entry, err := r.catalog.Library(r.ctx, voice.MediaID); err == nil {
				out.Label = entry.Title + " · " + voice.LocalSpeakerID
			}
		}
	}
	out.Label = excerpt(out.Label, 160)
	return out
}

func (r relationshipReader) readConnectedLabel(edge graph.Edge) {
	switch edge.Kind {
	case "has-alias":
		speakerID, ok := strings.CutPrefix(edge.From, "speaker:")
		if !ok {
			return
		}
		for _, alias := range r.speaker(speakerID).Aliases {
			if edge.To == "alias:"+alias.ID {
				r.labels[edge.To] = alias.Text
				return
			}
		}
	case "subject", "relation", "object":
		assertion, ok := r.assertion(edge.From)
		if !ok {
			return
		}
		text := map[string]string{
			"subject": assertion.Subject, "relation": assertion.Relation, "object": assertion.Object,
		}[edge.Kind]
		if edge.To == "concept:"+explore.StableID(edge.Kind, text) {
			r.labels[edge.To] = text
		}
	}
}

func (r relationshipReader) speaker(id string) catalog.SpeakerIdentity {
	if speaker, exists := r.speakers[id]; exists {
		return speaker
	}
	speaker, err := r.catalog.Speaker(r.ctx, id)
	if err != nil {
		speaker = catalog.SpeakerIdentity{}
	}
	r.speakers[id] = speaker
	return speaker
}

func (r relationshipReader) term(id string) catalog.Term {
	if term, exists := r.terms[id]; exists {
		return term
	}
	term, err := r.catalog.Term(r.ctx, id)
	if err != nil {
		term = catalog.Term{}
	}
	r.terms[id] = term
	return term
}

func (r relationshipReader) assertion(id string) (evidence.Assertion, bool) {
	if statement, exists := r.assertions[id]; exists {
		return statement, statement.ID != ""
	}
	r.assertions[id] = evidence.Assertion{}
	parts := strings.SplitN(id, ":", 4)
	if len(parts) != 4 || parts[0] != "assertion" {
		return evidence.Assertion{}, false
	}
	extraction, err := r.catalog.Extraction(r.ctx, parts[1])
	if err != nil || extraction.DocumentDigest != parts[2] {
		return evidence.Assertion{}, false
	}
	var statements []evidence.Assertion
	if json.Unmarshal(extraction.Assertions, &statements) == nil {
		for _, statement := range statements {
			if statement.ID == parts[3] {
				r.assertions[id] = statement
				return statement, true
			}
		}
	}
	return evidence.Assertion{}, false
}

func (r relationshipReader) citation(edge graph.Edge) *relationshipCitation {
	var cueID string
	switch edge.Kind {
	case "contains-cue", "supported-by":
		cueID = edge.To
	case "mentions-term", "attributes-to":
		cueID = edge.From
	default:
		return nil
	}
	cue := r.cue(cueID)
	if cue == nil {
		return nil
	}
	ref := cue.Reference
	if !r.cueSupports(edge, *cue) {
		return nil
	}
	entry, err := r.catalog.Library(r.ctx, ref.RecordingID)
	revision, valid := answers.Decimal(ref.RecordingRevision, 1)
	if err != nil || !valid || entry.Digest != ref.SourceDigest {
		return nil
	}
	result := &relationshipCitation{
		MediaID: entry.ID, MediaRevision: entry.Revision, RecordingRevision: revision,
		DocumentDigest: ref.DocumentDigest, SourceDigest: ref.SourceDigest, CueID: ref.CueID,
		Quote: excerpt(cue.Text, 1024), StreamIndex: ref.StreamIndex,
	}
	if ref.Source != nil {
		result.StartUS = ref.Source.StartUS
		result.EndUS = ref.Source.EndUS
	}
	return result
}

func (r relationshipReader) cueSupports(edge graph.Edge, item answers.Item) bool {
	ref := item.Reference
	switch edge.Kind {
	case "contains-cue":
		return edge.From == "document:"+ref.RecordingID+":"+ref.DocumentDigest
	case "supported-by":
		for _, assertion := range item.Statements {
			if edge.From == "assertion:"+ref.RecordingID+":"+ref.DocumentDigest+":"+assertion.ID {
				return true
			}
		}
	case "mentions-term":
		termID, ok := strings.CutPrefix(edge.To, "term:")
		return ok && explore.MentionsTerm(item.Text, r.term(termID))
	case "attributes-to":
		for _, voice := range item.LocalSpeakerIDs {
			if edge.To == explore.LocalVoiceID(ref.RecordingID, ref.DocumentDigest, voice) {
				return true
			}
		}
	}
	return false
}

func excerpt(s string, maxRunes int) string {
	for index := range s {
		if maxRunes == 0 {
			return s[:index] + "…"
		}
		maxRunes--
	}
	return s
}
