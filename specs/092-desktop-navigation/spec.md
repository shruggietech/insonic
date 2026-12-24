# S092 Desktop navigation and library switching

**Issues** [#297](https://github.com/shruggietech/insonic/issues/297) and
[#298](https://github.com/shruggietech/insonic/issues/298) under
[#295](https://github.com/shruggietech/insonic/issues/295).

## User stories

1. Open an existing library directly or start a new library with optional
   setup. Reopen a recent library and understand which archive is active.
2. Move through the app using the view navigation, native menus, or keyboard.
   Return to an earlier logical location with its valid context and focus.
3. Cancel or recover from a failed library switch. Keep existing work,
   and never display another archive's results, playback, or job selection.

## Requirements

- **FR-01** Provide Library, Explore, People & Terms, and Jobs navigation.
  Settings and Help are utility destinations. Keep existing actions reachable.
- **FR-02** Use one workspace-scoped navigation history for the shell and
  subsection transitions. Preserve valid location, context, and keyboard focus.
- **FR-03** Provide File, Edit, View, Window, and Help native commands on
  Windows and Linux. Open and offline help work from the chooser.
- **FR-04** Distinguish open from new, list recent libraries, and restore the
  last usable view on return. Use the existing setup and workspace contracts.
- **FR-05** Handle cancellation and distinct missing, inaccessible, and
  incompatible outcomes. A successful switch fences old requests and playback.
- **FR-06** Verify library switching and both visual journeys on the packaged
  Windows and Linux builds, including keyboard navigation and native menus.
