# S101 implementation plan

## Summary

Reflow the active library name in the desktop header. Keep it tied to the
existing workspace selection and test it at the compact text boundary.

## Technical context

The desktop frontend uses React, TypeScript, CSS and the Wails WebView
host. Work is confined to header presentation, desktop layout
qualification and the existing Unreleased changelog. No new data model
or external interface is needed.

## Constitution check

The desktop uses the existing workspace display name and identifier. The
change preserves CLI and runtime behavior, data ownership and selection
authority. Reuse the existing package lanes and qualification budgets.

## Design

- Give the library row the available compact width. Let its label wrap
  and group the compact navigation, history and help on the following
  row. Keep button order consistent with DOM order.
- Render the library name as the visible identity next to Change library.
  The header provides context without consuming label width on a generic
  prefix. Keep the path tooltip and identifier fallback.
- Add computed layout assertions to the existing browser and WebView
  observers so in-DOM text alone cannot satisfy the check.
- Use the existing native switching fixture for cancellation, rejection,
  a successful switch and return. Temporarily size its WebView for the
  720 × 600 and 200% scenario and restore the ordinary presentation for
  the remaining checks. On Linux, reveal the GTK window inside the
  runner's existing Xvfb display only for the compact check and restore
  its hidden state afterward.

## Validation

Run the repository and frontend checks, the controlled Chromium layout
replay, and packaged Windows and Linux WebView qualification. Verify the
PR gate, review threads and exact head before requesting a squash merge.
