# S079 Managed originals and a usable CLI

## User scenarios

1. Import two independent recordings and a renamed exact copy. The destination
   contains two verified original objects and three occurrences. The duplicate
   leaves the accepted recording and its processing election intact.
2. List a recording's source occurrences and write the chosen original to a
   fresh destination. Repeat after a self-contained backup and restore with the
   original input paths unavailable.
3. Reuse one supplied Cueson document and process a fresh dialogue longer than
   30 seconds. Interrupt and resume that work, search the result, export
   subtitles, and validate a useful local-model answer with playable source
   times from both independent recordings.

## Requirements

- FR-001 Preserve the exact input for new ordinary imports in the elected
  storage bin. Verify hash and length before accepting a reference. Reuse the
  already-verified content on the same route, with original names and source
  occurrences independent of stored bytes.
- FR-002 Commit the occurrence, source publication, and metadata and date
  evidence under the existing admission receipt. Retry without creating a
  duplicate occurrence. Record an occurrence on the existing logical duplicate
  path too. Keep source files immutable and keep current canonical audio and
  subtitle semantics.
- FR-003 List occurrences and export original bytes through the CLI. Refuse to
  overwrite a destination. Report older entries with no retained exact copy
  and allow verified re-presentation against their known source identity.
- FR-004 Preserve original and intake report references through edits and
  self-contained backup and restore. Maintain SQLite and PostgreSQL plus
  filesystem and generic S3 behavior.
- FR-005 Compare the published Windows baseline and a source candidate on the
  same small local corpus. Record actual acoustic and cited-answer outcomes
  separately from fixture and backend evidence.

## Acceptance

- SC-001 Two source byte identities, three durable occurrences, and exact
  original readbacks. A retry and an ordinary duplicate cause no redundant
  inference. A changed source, interrupted write, or corrupt target cannot
  establish accepted preservation.
- SC-002 Reopen and restore into an empty library, verify original bytes,
  history and lookup with the original input folder unavailable.
- SC-003 Show a useful cross-recording answer with checked quotes, speaker
  lookup, exported subtitle and source-timed playback. The duplicate supplies
  no independently corroborating source.
- SC-004 Root checks and tests, affected Go and native/package checks, and
  disposable backend integrations retain their existing qualification rules.

One workspace owns the elected bin. Bulk prototype conversion, archive-wide
answer scalability, new desktop controls and source retirement follow S079.
