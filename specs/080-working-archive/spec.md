# S080 Make Insonic the working archive

**Status** Approved 2026-11-30 · [Issue #269](https://github.com/shruggietech/insonic/issues/269)

## User scenarios

1. An operator transfers two archive snapshots into one configured library. Exact file copies reuse the original object and keep distinct source occurrences. Every source record can be traced to its destination or a pending result with a concrete cause. A restart resumes completed work by its durable identity.
2. The operator finds accepted transcript text, speaker corrections and imported claims by their real source references. A cited passage opens the intended time in the recording. The operator can export the exact original, including a supported legacy input whose playback uses a derivative.
3. The operator opens the Windows package, imports fresh dialogue, and runs a saved speech and speaker preset. An interruption retains verified progress. A separate hosted text preset demonstrates bounded context and cue citations on generated dialogue.
4. The operator restores a verified self-contained backup in a clean workspace with both source archives unavailable. The current operator guide explains storage placement, day-to-day use and recovery with an annotated diagram and screenshots.

## Requirements

- **FR-001** Open the legacy sources read-only. Carry accepted data as accepted. Reconcile identities, bytes, fields and references without repeating inference over accepted text or claims. Keep a checksummed original-format migration record for source data that cannot be represented exactly in current fields.
- **FR-002** Use normal archive admission and the configured storage profile. Preserve original bytes, source occurrence labels and available date precision. Scope exact deduplication to the elected bin and retain each source occurrence. Preserve original media time when establishing a supported derivative for a legacy container or codec.
- **FR-003** Apply accepted speaker identities and mappings to matching current cues. Import accepted evidence with stable source IDs and resolved current document, speaker, cue and source-time references. Reject a stale or mismatched target with an actionable item result, preserving accepted destination authority. Reuse a completed request on replay without duplicating the record or its evidence.
- **FR-004** Process the approved inventory in bounded batches. Persist successes and pending results independently. Include source/destination identities, statuses and source-field retention in the portable reconciliation record. Confirm the representative proving batch before the full run.
- **FR-005** Save a tested local recognition and speaker preset using exact tools, models and device policy. Compare representative fresh output against the tuned baseline for phrase accuracy, names/numbers, timing, speaker continuity and boundary defects. Run one explicitly configured hosted text stage only on generated input, preserving context bounds and citation provenance.
- **FR-006** Exercise the documented daily Windows workflow and durable recovery. Use local SQLite and the configured object store on the operating workspace. Keep both credential and explicitly elected environment authentication available. Retain source evidence needed by the portable archive and confirm lookup, playback and exports against the restored destination. The full backup uses a self-contained `s3://BUCKET/PREFIX` bundle. Restore from that backup into an empty local SQLite workspace with its own S3 working prefix.

## Acceptance

- **SC-001** The representative live batch includes a renamed duplicate, a legacy input needing a usable playback clock, and an imported source citation. The full run reports totals for all approved source snapshot items. Every accepted exact original and unresolved item has a portable receipt. Replaying a completed batch adds no duplicate occurrence or accepted evidence.
- **SC-002** The Windows workflow exercises import, work wait, interruption and resume, phrase and speaker lookup, subtitle and original export, and one grounded answer with playable citations to two independent recordings. Imported accepted text and claims are assessed for transfer fidelity. Model quality comparison uses fresh output.
- **SC-003** Independent restore passes bundle verification and reads the expected ledger, accepted text, citations and exported bytes with both prototype sources unavailable. Actual live, generated, and automated results are recorded separately.
- **SC-004** The current operator manual reflects the verified package. Repository, affected Go, native and package verification passes. The tracking issue and product-only pull request contain sanitized evidence.
