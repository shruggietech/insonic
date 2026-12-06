# S086 Bring saved biographies into speaker details

Approved 2026-12-06. [Issue #282](https://github.com/shruggietech/insonic/issues/282).

## User scenarios

1. An operator has a retained Facet biography export and an explicit mapping to existing Insonic speakers. The private transfer carries accepted text, source references, and authority to the intended speakers. It reports unmatched or ambiguous source identities and imports the independent mapped entries.
2. An operator opens a speaker in the desktop or CLI and can read the accepted biography, including its source references and the authority attached to its fields. Recording attribution keeps its existing source of truth.
3. An operator replays the transfer or restores its destination library without the original export. The saved biography remains readable and replay introduces no duplicate facts or sources.

## Requirements

- FR-001. Read a retained export and explicit identity mapping through a one-time local handoff. Use stable source and native IDs. Preserve literal values, date precision, source and fact IDs, excerpts, evidence links, authority and inactive facts.
- FR-002. Store one revisioned biography per mapped speaker in SQLite or PostgreSQL. Exact replays reuse the accepted revision. Changed data requires the current biography revision. Missing identities and conflicting mappings leave current records intact.
- FR-003. Read the saved biography and source evidence in the native CLI and desktop speaker detail. Page lists within the existing IPC response bound and fence continuations to the biography revision.
- FR-004. Carry the saved biography in portable backups. Prove migration from a released catalog, replay, and a clean restore using generated fixtures.
- FR-005. Adopt saved values without model, provider, or search requests. Use biography aliases as displayed context. Biographies do not change names, attribution aliases, mappings or time evidence in the recording pipeline.

## Acceptance

- The generated transfer reports an unresolved identity and publishes a separate explicitly mapped biography with literal Unicode text, mixed authority, dates and saved source evidence.
- Repeating the transfer produces one biography with the same revision. An incompatible mapping or changed data at the wrong revision leaves the accepted record readable.
- CLI and desktop show the same saved facts and sources after a clean restore. The source fixture is unavailable during readback.

Research, refresh, or election of these records for discovery and answers follow under #283. Live S4 and production source data are outside qualification.
