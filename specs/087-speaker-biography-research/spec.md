# S087 Optional speaker biography research and reuse

Approved 2026-12-06. [Issue #283](https://github.com/shruggietech/insonic/issues/283).

## User scenarios and testing

1. An operator can read saved biographies without starting research. They can elect research for one person, selected people, or a recording’s declared roster. With workspace research enabled, an operator can override it for a recording. A preview shows who would be researched, the provider, request limits and elapsed-time limit.
2. An elected refresh can acquire new public facts and their sources. A failure leaves the existing biography readable. Retry continues unfinished people and keeps finished people and operator edits.
3. The operator can separately elect saved biography context for discovery or answers. They can see where that background came from. Voice assignment and playable citations retain their recording evidence.

## Requirements

- FR-001. Default ordinary imports to Off and expose Off, Saved only, Research missing or stale, and Refresh now through shared CLI and desktop controls. Apply the recording override ahead of the inherited workspace choice. Use a declared roster or explicit stable speaker IDs. Read and preview operations make zero research requests.
- FR-002. Freeze the selected people, current biography revisions, provider and limits in durable work. Cap provider requests, searches, public-source fetches, bytes and elapsed time. Preserve source URLs, access dates and literal excerpts for newly researched facts.
- FR-003. Commit each person independently. Preserve already accepted input, human-authored material and previous revisions on failed attempts. A retry skips completed people. Concurrent operator edits take precedence. No external service is elected on an operator’s behalf.
- FR-004. Separate the discovery and answer elections. Limit saved context to the people in the elected recording or visible answer evidence. Preserve biography revision and provenance separately from recording evidence and playback. A biography does not identify a voice or substitute for a recording citation.
- FR-005. Keep ordinary import successful when optional research is unavailable. Report researcher results and any omitted or failed people in operator-readable output.

## Assumptions

The default freshness window is 180 days once missing-or-stale research is elected. Research is bounded to selected existing native people. A new recording with no declared roster has no elected research target. Existing accepted histories need no rechecking.

## Success criteria

- Off, Saved only and an Off recording override each cause zero research requests in a generated workspace.
- A bounded fixture publishes one new bibliography record while a failed person retains prior content. A retry sends zero requests for completed people; a later explicit refresh preserves human edits and every retained source reference.
- Two independent recordings and a renamed duplicate retain the same independent evidence and playback times with saved context enabled. Biography text alone cannot justify a voice assignment or a playable citation.
- A clean local restore retains researched facts, source provenance and usable saved context. Qualification uses generated fixtures with no operations on live archive storage.
