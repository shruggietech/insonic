# S094 Operation feedback and Jobs recovery

Deliver [#299](https://github.com/shruggietech/insonic/issues/299) under
[#295](https://github.com/shruggietech/insonic/issues/295).

## User stories

1. After importing, processing, indexing, acquiring a model, or asking a
   question, understand what was accepted, what has completed, and what needs
   attention. Locate the corresponding job and return to the initiating task.
2. Inspect Jobs by state across the whole library. After a disconnect or app
   restart, recover the last known outcome and use the appropriate next action.
3. Interpret scoped loading, empty, stale, incomplete, or unavailable results
   while browsing the library and its relationships. Use a keyboard to recover.

## Requirements

- **FR-01** Announce actionable feedback next to the originating task. Preserve
  accepted and committed outcomes when later status or results reads fail.
- **FR-02** Jobs lists stable identities and appropriate stage, input, outcome,
  and actions in Active, Needs attention, and History. Apply grouping before
  pagination. Open and return from the exact job through existing routes.
- **FR-03** Cancel or retry through runtime authority. Keep the accepted job
  identity and use its persisted state across reconnect and restart. Replaying
  an uncertain action must not duplicate a job or accepted effects.
- **FR-04** Retain entered values after local validation, focus the correction,
  and distinguish unavailable relationship data from catalog availability.
- **FR-05** Verify mixed import, connection and restart recovery, cancel and
  retry, keyboard feedback, and both visual journeys on packaged Windows and
  Linux. Record which checks use native automation and which use assistive tech.
