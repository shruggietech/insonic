// SPDX-License-Identifier: Apache-2.0
package explore

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"github.com/shruggietech/insonic/internal/contracts"
	"github.com/shruggietech/insonic/internal/graph"
	"slices"
	"sort"
	"strconv"
	"strings"
)

type Result struct {
	Rows            []Row        `json:"items"`
	Edges           []graph.Edge `json:"edges"`
	Total           int          `json:"total"`
	Omitted         int          `json:"omitted"`
	NextCursor      string       `json:"next_cursor,omitempty"`
	CatalogRevision int64        `json:"catalog_revision"`
	Basis           string       `json:"basis"`
	TotalEdges      int          `json:"total_edges"`
	OmittedEdges    int          `json:"omitted_edges"`
	GraphError      string       `json:"graph_error,omitempty"`
}
type cursor struct {
	Digest     string `json:"digest"`
	Offset     int    `json:"offset"`
	EdgeOffset int    `json:"edge_offset"`
}

func Query(c Corpus, refs graph.References, q contracts.QueryInput) (Result, error) {
	out := Result{Rows: []Row{}, Edges: []graph.Edge{}, CatalogRevision: c.Revision, Basis: "current-catalog-references"}
	if e := q.Validate(); e != nil {
		return out, e
	}
	if q.Definition.Mode != "normalized" {
		return out, contracts.Fail("unsupported_capability")
	}
	// Copy hydrated rows: viewport filtering must never mutate a shared corpus.
	rows := map[string]Row{}
	for id, r := range c.Rows {
		// Hydration may append speaker relationships. Keep those writes out
		// of the shared immutable rows even when the slice has spare capacity.
		r.SpeakerIDs = slices.Clip(r.SpeakerIDs)
		rows[id] = r
	}
	c.Rows = rows
	if e := applyDates(&c, q.Definition.Filters.RecordingDates); e != nil {
		return out, e
	}
	current := map[string]bool{}
	for _, n := range c.Refs.Nodes {
		current[n.ID] = true
	}
	available := map[string]bool{}
	for _, n := range refs.Nodes {
		if current[n.ID] {
			available[n.ID] = true
		}
	}
	edges := []graph.Edge{}
	for _, e := range refs.Edges {
		if available[e.From] && available[e.To] {
			edges = append(edges, e)
		}
	}
	hydrateLineage(c.Rows, edges)
	return evaluateQuery(c, available, edges, q)
}

// PrepareCatalogSearch hydrates a privately owned current-catalog corpus
// before publication to concurrent readers. Explicit calendar filters still
// use Query, which applies their timezone and scope before hydration.
func PrepareCatalogSearch(c *Corpus) error {
	if err := applyDates(c, nil); err != nil {
		return err
	}
	hydrateLineage(c.Rows, c.Refs.Edges)
	return nil
}

func SearchPreparedCatalog(c Corpus, q contracts.QueryInput) (Result, error) {
	if err := q.Validate(); err != nil {
		return Result{}, err
	}
	if q.Definition.Mode != "normalized" || q.Definition.Operation != "text-search" || q.Definition.Filters.RecordingDates != nil {
		return Result{}, contracts.Fail("unsupported_capability")
	}
	// Every node in this snapshot came directly from the current catalog.
	return evaluateQuery(c, nil, c.Refs.Edges, q)
}

func hydrateLineage(rows map[string]Row, edges []graph.Edge) {
	// Resolve assertion source ownership from current cited cues, and lineage filters
	// through relationships rather than storing another speaker-assignment array.
	for pass := 0; pass < 4; pass++ {
		for _, e := range edges {
			from, ok := rows[e.From]
			to, tok := rows[e.To]
			if !ok || !tok {
				continue
			}
			if e.Kind == "supported-by" || e.Kind == "has-version" || e.Kind == "contains-segment" {
				for _, id := range to.SpeakerIDs {
					if !contains(from.SpeakerIDs, id) {
						from.SpeakerIDs = append(from.SpeakerIDs, id)
					}
				}
				for _, id := range from.SpeakerIDs {
					if e.Kind == "has-version" && !contains(to.SpeakerIDs, id) {
						to.SpeakerIDs = append(to.SpeakerIDs, id)
					}
				}
				if e.Kind == "supported-by" && from.StartUS == "" {
					from.StartUS = to.StartUS
					from.EndUS = to.EndUS
					from.SeekSeconds = to.SeekSeconds
					from.CueID = to.CueID
				}
				if e.Kind == "has-version" {
					from.ModelKind = to.ModelKind
				}
				rows[e.From] = from
				rows[e.To] = to
			}
		}
	}
}

func evaluateQuery(c Corpus, available map[string]bool, edges []graph.Edge, q contracts.QueryInput) (Result, error) {
	out := Result{Rows: []Row{}, Edges: []graph.Edge{}, CatalogRevision: c.Revision, Basis: "current-catalog-references"}
	f := q.Definition.Filters
	texts := []string{strings.ToLower(f.Text)}
	speakerText := map[string]bool{}
	if f.Text != "" {
		for _, t := range c.Records.Terms {
			if t.State != "active" {
				continue
			}
			terms := []string{t.Canonical}
			var variants []string
			_ = json.Unmarshal(t.Variants, &variants)
			terms = append(terms, variants...)
			match := false
			for _, v := range terms {
				if strings.EqualFold(v, f.Text) {
					match = true
				}
			}
			if match {
				for _, v := range terms {
					texts = append(texts, strings.ToLower(v))
				}
			}
		}
		for _, a := range c.Records.Aliases {
			if a.State == "active" && strings.Contains(strings.ToLower(a.Text), texts[0]) {
				speakerText[a.SpeakerID] = true
			}
		}
		for _, s := range c.Records.Speakers {
			if strings.Contains(strings.ToLower(s.Name), texts[0]) {
				speakerText[s.ID] = true
			}
		}
	}
	matches := func(r Row) bool {
		if len(f.EntityIDs) > 0 && !contains(f.EntityIDs, r.ID) {
			return false
		}
		if len(f.MediaIDs) > 0 && !contains(f.MediaIDs, r.MediaID) {
			return false
		}
		if len(f.SpeakerIDs) > 0 {
			found := false
			for _, id := range r.SpeakerIDs {
				if contains(f.SpeakerIDs, id) {
					found = true
				}
			}
			if !found {
				return false
			}
		}
		if f.ModelKind != "" && r.ModelKind != f.ModelKind {
			return false
		}
		if f.SourceInterval != nil {
			lo, hi, ok := sourceTime(r)
			matched := ok && hi > f.SourceInterval.StartUS && lo < f.SourceInterval.EndUS
			if len(r.SourceSpans) > 0 {
				matched = false
				for _, span := range r.SourceSpans {
					x, xe := strconv.ParseInt(span.StartUS, 10, 64)
					y, ye := strconv.ParseInt(span.EndUS, 10, 64)
					if xe == nil && ye == nil && y > f.SourceInterval.StartUS && x < f.SourceInterval.EndUS {
						matched = true
					}
				}
			}
			if !matched {
				return false
			}
		}
		if len(f.ConceptIDs) > 0 && !contains(f.ConceptIDs, strings.TrimPrefix(r.ID, "concept:")) {
			return false
		}
		if f.Text != "" {
			found := false
			hay := strings.ToLower(r.Label + " " + r.Text)
			for _, word := range texts {
				if strings.Contains(hay, word) {
					found = true
				}
			}
			for _, id := range r.SpeakerIDs {
				if speakerText[id] {
					found = true
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	op := q.Definition.Operation
	selected := map[string]bool{}
	for id, r := range c.Rows {
		if available != nil && !available[id] {
			continue
		}
		kindOK := op == "graph-view" || op == "evidence-traverse" || (op == "media-list" && r.Kind == "media") || (op == "speaker-search" && r.Kind == "speaker") || (op == "model-list" && (r.Kind == "model" || r.Kind == "model-version" || r.Kind == "base-model")) || ((op == "text-search" || op == "time-range") && (r.Kind == "cue" || r.Kind == "assertion" || r.Kind == "segment"))
		if kindOK && matches(r) {
			selected[id] = true
		}
	}
	if tr := q.Definition.Traversal; tr != nil && (op == "graph-view" || op == "evidence-traverse") {
		frontier := map[string]bool{}
		for id := range selected {
			frontier[id] = true
		}
		for depth := 0; depth < tr.MaxDepth; depth++ {
			next := map[string]bool{}
			for _, e := range edges {
				if len(tr.RelationshipTypes) > 0 && !contains(tr.RelationshipTypes, e.Kind) {
					continue
				}
				visit := func(from, to string) {
					if frontier[from] && !selected[to] {
						if _, ok := c.Rows[to]; ok {
							selected[to] = true
							next[to] = true
						}
					}
				}
				if tr.Direction != "in" {
					visit(e.From, e.To)
				}
				if tr.Direction != "out" {
					visit(e.To, e.From)
				}
			}
			frontier = next
			if len(frontier) == 0 {
				break
			}
		}
	}
	ordered := []Row{}
	for id := range selected {
		row := c.Rows[id]
		if op == "text-search" {
			row.MediaTitle = c.Rows["media:"+row.MediaID].Label
			for _, speakerID := range row.SpeakerIDs {
				if name := c.Rows["speaker:"+speakerID].Label; name != "" {
					row.SpeakerNames = append(row.SpeakerNames, name)
				}
			}
		}
		ordered = append(ordered, row)
	}
	value := func(r Row, field string) string {
		field = mapOrderField(field)
		switch field {
		case "title":
			return r.Label
		case "recording_date":
			return r.RecordingDate
		case "source_start_us":
			return r.StartUS
		case "speaker_name":
			for _, id := range r.SpeakerIDs {
				if s, ok := c.Rows["speaker:"+id]; ok {
					return s.Label
				}
			}
		case "relevance":
			return "1"
		}
		return r.ID
	}
	sort.Slice(ordered, func(i, j int) bool {
		for _, o := range q.Definition.OrderBy {
			a, b := value(ordered[i], o.Field), value(ordered[j], o.Field)
			cmp := strings.Compare(a, b)
			if mapOrderField(o.Field) == "source_start_us" {
				x, xe := strconv.ParseInt(a, 10, 64)
				y, ye := strconv.ParseInt(b, 10, 64)
				if xe == nil && ye == nil {
					cmp = 0
					if x < y {
						cmp = -1
					} else if x > y {
						cmp = 1
					}
				}
			}
			if cmp != 0 {
				if o.Direction == "desc" {
					return cmp > 0
				}
				return cmp < 0
			}
		}
		return ordered[i].ID < ordered[j].ID
	})
	limit := 100
	if q.Definition.Pagination != nil {
		limit = q.Definition.Pagination.Limit
	}
	pageDigest := func() string {
		digestInput := q
		digestInput.Definition.Pagination = &contracts.QueryPagination{Limit: limit}
		// Bind the pagination policy as well as values; pre-policy cursors conflict.
		raw, _ := json.Marshal([]any{"rows-and-edges-v2", digestInput, ordered, edges})
		sum := sha256.Sum256(raw)
		return hex.EncodeToString(sum[:])
	}
	selectedEdges := []graph.Edge{}
	for _, e := range edges {
		if selected[e.From] && selected[e.To] {
			selectedEdges = append(selectedEdges, e)
		}
	}
	offset, edgeOffset := 0, 0
	var digest string
	if p := q.Definition.Pagination; p != nil {
		if p.Cursor != "" {
			b, e := base64.RawURLEncoding.DecodeString(p.Cursor)
			var cur cursor
			if e != nil || contracts.DecodeExplore(b, &cur) != nil {
				return out, contracts.Fail("invalid_request")
			}
			digest = pageDigest()
			if cur.Digest != digest {
				return out, contracts.Fail("conflict")
			}
			if cur.Offset < 0 || cur.Offset > len(ordered) || cur.EdgeOffset < 0 || cur.EdgeOffset > len(selectedEdges) {
				return out, contracts.Fail("invalid_request")
			}
			offset, edgeOffset = cur.Offset, cur.EdgeOffset
		}
	}
	// Page both streams independently. A dense hub must not strand relationships
	// behind a node page that cannot fit the response budget.
	out.Total, out.TotalEdges = len(ordered), len(selectedEdges)
	out.Omitted, out.OmittedEdges = out.Total, out.TotalEdges
	base, _ := json.Marshal(out)
	// Reserve envelope/cursor growth before adding exact encoded entry sizes.
	remaining := (512 << 10) - 2048 - len(base)
	end, edgeEnd := offset, edgeOffset
	for end < min(offset+limit, len(ordered)) {
		encoded, _ := json.Marshal(ordered[end])
		if len(encoded)+1 > remaining {
			break
		}
		out.Rows = append(out.Rows, ordered[end])
		remaining -= len(encoded) + 1
		end++
	}
	for edgeEnd < min(edgeOffset+limit, len(selectedEdges)) {
		encoded, _ := json.Marshal(selectedEdges[edgeEnd])
		if len(encoded)+1 > remaining {
			break
		}
		out.Edges = append(out.Edges, selectedEdges[edgeEnd])
		remaining -= len(encoded) + 1
		edgeEnd++
	}
	out.Omitted, out.OmittedEdges = out.Total-len(out.Rows), out.TotalEdges-len(out.Edges)
	if end < len(ordered) || edgeEnd < len(selectedEdges) {
		if end == offset && edgeEnd == edgeOffset {
			return Result{}, contracts.Fail("output_limit")
		}
		if digest == "" {
			digest = pageDigest()
		}
		b, _ := json.Marshal(cursor{Digest: digest, Offset: end, EdgeOffset: edgeEnd})
		out.NextCursor = base64.RawURLEncoding.EncodeToString(b)
	}
	output, _ := json.Marshal(out)
	if len(output) > 512<<10 {
		return Result{}, contracts.Fail("output_limit")
	}
	return out, nil
}
