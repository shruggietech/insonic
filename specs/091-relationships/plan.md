# S091 implementation plan

## Clarified decisions

Use the existing authorized app menu and shared Library playback. Preserve
desktop context within the active workspace selection. A graph edge can
authorize a timed citation only when its relationship semantics and current
catalog evidence support it. The renderer remains an implementation choice.

## Sequence

1. Add the Explore subsection routes, semantic entry points and a source
   playback route through the shared Library inspector.
2. Use the portable one-hop graph read with an explicit catalog authority
   check. Expose bounded selection, expansion and inspection in graph and
   list views. Keep catalog navigation available during graph failures.
3. Preserve Find and Ask state and focus through subsections, Jobs and
   recordings. Exercise stale citations and unavailable providers.
4. Qualify the packaged Windows and Linux journey with owned fixtures,
   record evidence, and resolve PR reviews.

## Constitution check

The CLI and desktop share runtime reads. The existing catalog and graph
adapters remain supported, as do revision checks and source-clock playback.
No catalog mutation or new permission gate is required to browse. Public
documentation describes product behavior. Release publication is separate.
