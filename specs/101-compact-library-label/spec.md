# S101 Compact desktop library identity

**Feature branch**: `codex/s101-compact-library-label`
**Created**: 2027-01-01
**Source**: [#317](https://github.com/shruggietech/insonic/issues/317)

## User scenarios and testing

### Identify the current library at a compact size

An operator using enlarged text can tell which library is active while
working in the Library, Explore, Jobs, or Settings views.

1. Given two libraries with similar display names, the header shows the
   name of the active one at 720 × 600 with 200% text. The operator can
   distinguish them without a pointer or opening the chooser.
2. At that size, a longer multiword or unbroken display name can wrap
   without making Change library or navigation unreachable. Normal
   text and wider layouts still identify the active library.

### Track the result of changing libraries

1. After a successful switch, the header shows the new library.
2. Cancelling the folder picker or rejecting a missing library leaves
   the active name and existing workspace selection in place.
3. Returning through Recent libraries shows the original name and view.

## Requirements

- **FR-001** Keep the selected library name readable at 720 × 600 with
  200% text and at the existing normal desktop sizes. The existing
  identifier fallback applies when a display name is absent.
- **FR-002** Let the label reflow while preserving keyboard access to
  Change library and navigation, with workspace content still reachable.
- **FR-003** Derive the visible name from the committed active library.
  Success, cancellation, rejection, and return use existing library
  selection and focus behavior.
- **FR-004** Verify the layout and switch outcomes in packaged Windows
  and Linux native WebViews. Keep the browser layout check as a
  complementary control.

## Success criteria

- **SC-001** At 720 × 600 and 200% text, a measured layout check finds
  the expected name inside its available bounds and no horizontal
  document overflow.
- **SC-002** Tests prove the header follows successful selection and
  preserves the current name when selection is cancelled or rejected.
- **SC-003** The normal package qualification reports pass on both
  platforms for the PR revision.

## Clarifications

- The reproduction uses a 720 × 600 content viewport with doubled text.
  The test applies this condition in each packaged WebView.
- Scope covers the desktop header and its qualification for #317.
  Library storage, runtime APIs, and #318 are outside this slice.
