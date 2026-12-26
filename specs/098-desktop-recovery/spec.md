# S098 Desktop recovery announcements and packaged replay

Resolve the remaining Relationships feedback in [#304](https://github.com/shruggietech/insonic/issues/304).
Record the packaged replay in [#296](https://github.com/shruggietech/insonic/issues/296)
under [#295](https://github.com/shruggietech/insonic/issues/295).

## Journeys

1. Open Relationships for an entity with no matches. Hear the empty result
   and reach Refresh neighborhood and Browse Library by keyboard.
2. Open Relationships when the graph is unavailable. Hear the problem and
   the recovery instructions. Browse Library while the graph is down.
   Restore the graph and refresh the neighborhood. Hear the current
   result and inspect and play its evidence.
3. On the packaged Windows and Linux desktops, replay visual Library
   browsing and Relationships through playback and return with the
   native keyboard and screen reader.

## Requirements

- **FR-01** Announce each completed Relationships result through the
  native screen reader. Distinguish empty, catching-up, unavailable, and
  failed requests. Repeating a refresh can announce the same result once.
- **FR-02** Keep status visible and recovery controls keyboard reachable.
  Browse Library places focus on the Library heading. Preserve the existing
  focus transfer on successful loads. An announcement must not itself move
  focus. Suppress speech from cancelled or hidden loads and duplicate
  speech from graph/list toggles or unrelated rerenders.
- **FR-03** Verify on actual Ubuntu and Windows candidate archives with
  Orca and NVDA. Compare the visible status and speech, exercise both
  recovery controls, then verify Library and Relationships playback,
  citation timing and focus return.
- **FR-04** Record before-and-after evidence in #296, identifying build,
  archive, operating system, reader, fixture, input and limitations.

## Clarifications

S097 verified that the packaged Linux renderer exposed the two status
messages in AT-SPI without Orca speaking them. Library count announcements
already use GTK's native accessibility transport on that platform.
Independent operator sessions were removed in the S097 owner decision.
