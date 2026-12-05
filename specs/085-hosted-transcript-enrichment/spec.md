# S085 Resumable GPT transcript enrichment

**Approved** 2026-12-04 · [Issue #281](https://github.com/shruggietech/insonic/issues/281) · [Milestone 61](https://github.com/shruggietech/insonic/milestone/61)

## User scenarios

1. An operator selects a GPT model and request budget for an accepted transcript. The job extracts structured findings with references to the actual cues. Search and playback continue to use the library's source timing.
2. An operator stops a long extraction after a chunk has been accepted. Retry resumes the same job and sends only unresolved chunks. The work details show the elected limits and provider usage.
3. A refreshed extraction fails or the recording changes. An incomplete or stale job cannot replace previously accepted findings. Owner-supplied evidence keeps its original wording and identity.

## Requirements

- **FR-001** Elect the OpenAI Responses route, model, credential reference and limits explicitly in the existing evidence extraction workflow. Send whole target cues and separately identified nearby context. The serialized request must fit its byte limit. Requests contain only the selected transcript text and required cue references.
- **FR-002** Validate structured results against target cue IDs before accepting a checkpoint. Derive citation text, times and local attribution from the accepted transcript. Keep provider output, credentials and external request IDs out of operator diagnostics unless a bounded safe usage field requires them.
- **FR-003** Persist validated chunks and provider request counts in the selected catalog. Cancellation, restart and backup/restore preserve compatible acceptance. Retry keeps the same source, configuration and request budget and cannot resubmit a committed chunk. Requests interrupted before acceptance may have reached the provider and count toward the job limit.
- **FR-004** Commit the complete set against the current recording and prior extraction. Preserve accepted findings during partial work and retain compatible owner-imported evidence. Retire duplicate checkpoint bodies after publication.
- **FR-005** Expose total chunks, accepted chunks, request limits and observed usage through the normal CLI work and evidence records. The existing graph, search and playback remain the entry points for accepted findings.

## Success criteria

- **SC-001** A generated long transcript exercises multiple bounded requests, one interruption after acceptance, and retry with only unresolved chunks. A previous accepted finding remains visible until the replacement commits, and one new citation retrieves exact text and playable source audio.
- **SC-002** Invalid citations, failed calls, changed sources and competing extraction revisions cannot overwrite current results. Credential values and raw submitted prompts stay outside durable checkpoint and status records.
- **SC-003** SQLite and PostgreSQL run the same durable contract, including migration and compatible portable state. The Responses route uses deterministic local protocol fixtures for the repeatable checks. Evaluate provider output quality and long-context synthesis independently from this workflow.

## Scope

Text enrichment uses the accepted transcript and an explicitly selected provider. Existing literal and generic HTTP extraction contracts continue to work. Qualification uses generated recordings and a disposable workspace. Production archive and backup access are outside the slice. The product candidate prepares the next versioned contract. Release publication follows separate release authority.
