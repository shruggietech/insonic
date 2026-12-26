# S096 Modernize the desktop interface

Deliver [#303](https://github.com/shruggietech/insonic/issues/303) under
[#295](https://github.com/shruggietech/insonic/issues/295).

## Journeys

1. Choose or reopen a library. Identify the selected library and view at a
   glance, with room for the current task at the minimum window size.
2. Browse counts or a timeline range, open the matching recording, play it,
   and return to the same selection.
3. Start at an entity in Relationships, inspect a typed connection through
   the graph or list, play the cited interval, and return to the evidence.
4. Find a passage, review an answer, check a job, or change a setting using
   the same heading, navigation, actions, and state patterns.

## Requirements

- **FR-01** Compare paired current and proposed layouts for the chooser,
  Overview, Timeline, recordings and inspector, Relationships, Find, Ask,
  Jobs, and Settings. Capture normal and minimum sizes, both themes, 200%
  text, and representative loading, empty, disabled, and failure states.
- **FR-02** Use the delivered interface kit for type, spacing, colors,
  radii, controls, and focus. Show the current destination and section,
  emphasize the task action, and keep secondary controls close to their
  subject. Give the work area at least two-thirds of the minimum-height
  viewport at 200% text in the tested layouts.
- **FR-03** Keep chart, graph, and table views usable with a keyboard.
  Provide comparable list or table actions, preserve selected scope and
  focus, and keep clipping within deliberate scroll regions.
- **FR-04** Show each visual click-through on the real desktop, including
  source playback and return. Compare layout and renderer choices with
  the bounded graph and paginated catalog used by a larger library.
- **FR-05** Use repeatable #296 task prompts in a controlled before/after
  comparison. Record time to first correct action and incorrect actions
  with the observation method and its limits.
- **FR-06** Verify the updated surfaces and both visual journeys on packaged
  Windows and Linux. The cross-view assistive-technology audit remains
  tracked in #304.

## Clarifications

- The approved view hierarchy, runtime operations, model and credential
  contracts, and native menu remain authoritative. This slice changes the
  presentation and grouping of existing work.
- Controlled interface observations measure the fixture and procedure.
  Use the #296 replay for independent new and returning operator outcomes.
