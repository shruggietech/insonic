# S091 Explore relationships and play their evidence

**Issue** [#301](https://github.com/shruggietech/insonic/issues/301)
**Epic** [#295](https://github.com/shruggietech/insonic/issues/295)
**Approved** 2026-12-10

## User stories

1. From the View menu or a recording, speaker, or term, open Relationships.
   Expand one connection at a time, inspect a labeled connection in a graph
   or list, and play its source in the Library recording inspector. Return to
   the selected connection with the same expansion, view and focus.
2. Run two searches and select a passage from each. Ask using the selected
   passages or explicitly choose the whole library. Follow an answer citation
   or visit Jobs and return to the original Find or Ask context.
3. Browse while the graph is lagging or unavailable. See why expansion or
   playback is unavailable, retain usable catalog navigation, and recover when
   the sources are current. Switching workspaces clears incompatible context.

## Requirements

- **FR-01** Explore opens at Find and also exposes Relationships, Ask and
  Saved Queries. Advanced query controls remain available in Saved Queries.
  Library owns the Timeline.
- **FR-02** Relationship reads have bounded pages and identify the graph basis
  and freshness. A connection states its direction and meaning. Graph and
  list expose equivalent expansion and evidence actions.
- **FR-03** Timed playback uses current catalog identity and the exact source
  interval. An obsolete citation offers recovery. Structural or untimed
  relationships have an explanation and no invented playback target.
- **FR-04** The desktop retains search input, filters, results, passages,
  question and focus through navigation. Selected and whole-library answer
  scopes are explicit. Provider failure retains the question and valid
  evidence. Workspace changes clear or revalidate retained context.
- **FR-05** Exact-head Windows and Linux packaged qualification exercises
  the interaction through source playback and return. Cover late citations,
  changed transcripts, graph degradation, empty and paged results,
  workspace changes, and keyboard and list semantics.
