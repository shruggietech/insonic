# S097 Packaged desktop accessibility and usability replay

Deliver [#304](https://github.com/shruggietech/insonic/issues/304) and the
remaining replay in [#296](https://github.com/shruggietech/insonic/issues/296)
under [#295](https://github.com/shruggietech/insonic/issues/295).

## Journeys

1. Reopen a populated library, narrow the recordings using Overview and
   Timeline, play a matching recording, then return to the list and filter.
2. Start Relationships from a recording, speaker, or term, expand and
   inspect a labeled connection in the graph and its equivalent list, play
   the cited interval, then return to the same evidence and initiating view.
3. As a first-time or returning operator, work through the original task
   outcomes, including a failed operation. Show that the active library,
   current destination, progress, and available recovery are discoverable.

## Requirements

- **FR-01** On Windows WebView2 and Linux WebKitGTK packages, verify primary
  view and subsection selection, control names and roles, visible and
  predictable keyboard focus, return focus, menus, dialogs and Help. Verify
  both visual journeys with keyboard-only input and with a native screen
  reader, including media controls, timed playback and recovery.
- **FR-02** Give the timeline and relationship list equivalent data and
  actions. Make each connection distinguishable by its type and endpoints.
  Announce completed results, failures and stale or unavailable evidence.
  Keep recovery available if the graph fails.
- **FR-03** At 1200 × 800 and 720 × 600, verify supported scaling, 200%
  text, light and dark themes, high contrast, reduced motion and long
  labels. Preserve reachable controls and visible focus. Allow horizontal
  scrolling inside intentionally bounded tables and graphs.
- **FR-04** Replay the original #296 outcomes on the packaged candidate
  with independent first-time and returning operators. Give prompts without
  control names. Record unassisted or assisted completion, elapsed time,
  wrong turns, help and recovery. Include known counts across multiple
  pages, dated, approximate and undated cases, and typed timed evidence.
- **FR-05** Maintain an evidence matrix that distinguishes browser,
  packaged automation, native screen reader and independent operator
  observations. Record exact build, platform, settings, input mode,
  fixture and limitations. Link findings to #296 and #304. Both required
  journeys must pass on both package platforms before #295 closes.

## Clarifications

- Preserve the approved view hierarchy and shared runtime contracts.
  Fix reproduced accessibility blockers in the affected paths.
- Page-level assertions, accessibility-tree snapshots, and synthetic
  keyboard events are regression evidence. Native screen-reader and
  independent operator outcomes each require actual observations.
- Independent participants are currently unavailable. Prepare the
  candidate, fixture, prompts, and evidence sheet. Record those rows as
  pending until independent participants run the tasks.
