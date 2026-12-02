# S080 implementation plan

## Technical context

Use the packaged Windows CLI, the existing durable media import, a configured S3-compatible store and local SQLite and LadybugDB. Use the established Windows native media tools and local speech workers. Keep one-time source readers, transfer manifests and receipts outside Git. Keep generic runtime code and generated fixtures in the repository.

## Constitution check

- The legacy files and databases are read-only. The transfer owns its private receipts and writes through Insonic's normal workspace owner.
- Keep exact originals and use the established capture, deduplication, attribution, work and backup contracts. Preserve source ambiguity explicitly. The configured bin remains generic and credentials remain outside persisted job data.
- Carry transferred text, corrections and claims as accepted content. Bind references to current document digests without another semantic review. Elect one hosted text route for generated data only. New archive transcription uses the saved local profile.
- Exercise normal packaged entry points, maintain current operator documentation and apply the existing exact-head CI and owner merge boundary.

## Phase 0 · Resolve source and target contracts

Verify snapshot authorities and source inventory before the first transfer. Distinguish original bytes, source occurrences, current timed documents, historical documents, explicit no-text results and separately stored metadata. Confirm destination quota and enforce an isolated proving batch before the operational copy. The workstation retains the chosen library and bundle placement. The isolated restore is independently sized.

The ordinary ingest adapter has a dependency on a valid source clock. For raw AMR without timestamps use the elementary stream start only with the matching verified format. Unreadable inputs preserve exact bytes and source observations as retained attachments with an explicit unavailable playback result. Recognize missing or mismatched accepted cue identity as a reconciliation result. Preserve original-format values without implying supported current projection.

## Phase 1 · Implementation

1. Bind source IDs, original checksums, occurrence descriptors, selected time maps and versioned documents in private staged manifests. Preserve archive-level documents and unmatched legacy evidence as digest-verified portable artifacts. Reuse normal admission and the ordinary speaker identity/mapping operations.
2. Add a generic accepted-evidence input under the existing evidence work service. Pin the target document and revision, verify source cue references, preserve accepted assertion identity and literal legacy values, and reuse the existing durable graph publication transaction. Replaying the same request reconciles the committed result.
3. Carry the tested S3 environment credential pair through the packaged build. Prove a representative legacy-format and citation batch, then continue through both inventoried snapshots. Keep transfers resumable with bounded batches and consolidated outcomes.
4. Configure a pinned local speech/speaker preset. Compare fresh speech output, durations, known phrases and speaker boundaries against the tuned recipe, including interruption and resume. Exercise one bounded hosted text stage on generated evidence through the elected adapter.
5. Verify a self-contained backup and independent restore, show day-to-day Windows use, and align the current manual and annotated visuals with that package. Report automated, generated and private operational results separately.

## Deliverable boundary

CI receives source-neutral interfaces, generated cases and sanitized receipts. The private workspace, transfer tooling and receipts carry the elected archive locations and data. Pin package and evidence identities before the normal two-round review and green CI handoff.
