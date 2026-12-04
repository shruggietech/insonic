# S084 tasks

## Phase 1 · Baseline and comparison

- [x] T001 Read the prototype decisions and identify independently tunable layers. FR-001, FR-002
- [x] T002 Compare real-model settings on pinned generated speech and measure the v1.5.0 Windows baseline. FR-001, FR-002
- [x] T003 Record the elected settings and the rejected alternatives with numbers. FR-002

## Phase 2 · Product and qualification

- [x] T004 Implement the elected local preset through the maintained CLI and shared processing paths as needed. FR-002, FR-003
- [x] T005 Cover changed behavior and backward compatibility with deterministic checks. FR-002, FR-003
- [x] T006 Qualify the Windows CLI on held-out long input with real recognition and diarization. Exercise interruption, retry, supplied transcripts, byte-exact original export, phrase search, timed playback, and speaker association. FR-003, FR-004
- [x] T007 Publish the non-sensitive evidence in this slice and record the product change under Unreleased. FR-001–FR-004

## Phase 3 · Delivery

- [x] T008 Run the affected project checks and open the PR.

Review dispositions and final CI are tracked on [PR #285](https://github.com/shruggietech/insonic/pull/285).
