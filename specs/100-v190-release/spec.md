# S100 · Prepare the v1.9.0 desktop and installer release

Approved 2026-12-26. This release brings the completed desktop usability work
in [#295](https://github.com/shruggietech/insonic/issues/295) and the Windows
installer work in [PR #314](https://github.com/shruggietech/insonic/pull/314)
to users of the current public v1.8.0 release.

[Release tracking issue #315](https://github.com/shruggietech/insonic/issues/315) ·
[Release milestone](https://github.com/shruggietech/insonic/milestone/65)

## User scenarios

1. Upgrade from the official v1.8.0 Windows Setup or Linux desktop archive.
   Reopen the existing library and read matching recording identifiers,
   metadata and original audio without reimport.
2. In the installed candidate, drill from the visual Library into a playable
   source and return to the same results. Explore relationships in both graph
   and list, play cited evidence and return to the same connection.
3. On Windows, recover from a failed Setup replacement and confirm that
   default removal leaves an existing library available after reinstall.

## Requirements and success criteria

- **FR-01** Advance product, packages, documentation and schema contracts to
  v1.9.0. Keep historical release routes and contract compatibility.
- **FR-02** Validate a library created and populated with checksum-verified
  v1.8.0 release tools on each platform. The v1.9.0 candidate must reopen the
  same catalog, preserve its recording metadata and export the original bytes.
- **FR-03** The packaged Windows WebView2 and Linux WebKitGTK replays must
  pass both visual journeys, including source playback and return state.
- **FR-04** The exact candidate installer must pass Windows rollback and
  default retention, including a managed recording reopened after reinstall.
- **FR-05** Retain the complete publishable candidate and its matching
  documentation from the reviewed main revision. Record the candidate run,
  version, verification receipts and promotion inputs before requesting
  authorization to publish.

## Clarifications

Use a synthetic, isolated library. Run packaged visual journeys and the old
catalog comparison as separate assertions against the same candidate assets.
Use the established native failure fixture for deliberate rollback. The owner
retains the squash merge and publication decisions.
