# S082 Make the Windows archive usable every day

**Approved** 2026-12-03

[Tracking issue #273](https://github.com/shruggietech/insonic/issues/273) ·
[Desktop milestone](https://github.com/shruggietech/insonic/milestone/16)

## User outcomes

1. In an existing library, find a timed passage by phrase and known speaker,
   then play the matching part of the recording.
2. Ask the configured answer model a question, read a grounded result, and
   play citations at their current source timestamps. Two distinct recordings
   can corroborate an answer. An exact copy adds no independent support.
3. See the imported names and availability of a recording's originals. Save
   one to a fresh file and recover the exact bytes when available.
4. Import a fresh recording, follow admission and local processing, recover
   after an interruption, and find its transcript in the same desktop.

## Requirements

- **FR-001** Use ordinary desktop controls for phrase and speaker-name
  search. Results show the recording, known speaker, passage, and source
  time. Current evidence, pagination, and search filters remain authoritative.
- **FR-002** Repeated seeks in one verified recording revision and track
  reuse an active playback copy. Workspace, revision, track, and transcript
  changes invalidate reuse. Existing verified-byte and playback leases apply.
- **FR-003** Use shared answer work and configured model routing, show its
  state, and carry current source authority to the player. Preserve answer
  provenance, source families, cancellation, retry, and insufficient answers.
- **FR-004** List and export originals through the existing shared runtime.
  Show legacy unavailable originals and never overwrite an existing output.
- **FR-005** Show import outcomes and connect them to durable processing
  jobs and the accepted recording. Preserve supplied transcripts and chosen
  processing presets. Use existing speaker-mapping controls.
- **FR-006** Use disposable fixtures and the existing recovery evidence.
  Qualification has no access to the live S4 archive, backups, or recordings.

## Acceptance

- **SC-001** Measure first and repeated phrase and speaker queries on a
  disposable catalog of around 3,200 recordings. Target a warm p95 of two
  seconds. Updated accepted evidence is visible after import or correction.
- **SC-002** A local S3-compatible fixture records one materialization for
  the selected media and zero additional audio bytes for repeated or
  concurrent same-source seeks. Playback writes no remote objects.
- **SC-003** The packaged Windows desktop can open a restored fixture, play
  a search result and two distinct sources of one answer, and export the
  exact selected original. An unavailable original and stale sources are
  reported plainly. An exact copy adds no independent answer evidence.
- **SC-004** A representative longer multi-speaker fixture passes managed
  import, interrupted local processing and resume, timed cue lookup, and
  speaker mapping. Record stage timings and remaining quality limitations.

## Scope

Use the existing SQLite and configured storage profiles and CLI-first
contracts. Broader acoustic deduplication, pipeline model retuning, hosted
frontier processing, and archive migration are outside the approved slice.

## Release follow-up

**Approved** 2026-12-04. This extends S082 after its desktop implementation
merged in [PR #274](https://github.com/shruggietech/insonic/pull/274).
[Follow-up issue #275](https://github.com/shruggietech/insonic/issues/275)
tracks the release preparation and transition.

### User outcomes

1. Install v1.5.0, open an existing v1.4.0 library, and use Find, Ask,
   playback, and original export. Follow a new import through processing.
2. Keep the public website and historical documentation and schema links
   available while moving publication to a workflow on `main`.
3. Return the repository to one standing branch between deliberate work.
   Continue receiving dependency security alerts.

### Requirements and acceptance

- **FR-007 / SC-005** The release preparation synchronizes executable,
  package, documentation, and schema versions. Qualify Windows and Linux
  packages through existing lanes. Reopen a disposable v1.4.0 library
  through the new shared runtime and retain its accepted data and exact
  original. Exercise the S082 UI path through the maintained packaged
  desktop qualification. Keep published version snapshots intact.
- **FR-008 / SC-006** Use exact verified release or website exports and
  deploy from trusted `main`. Keep the domain, HTTPS, historical routes,
  schema bytes, and exact published asset verification. Failed qualification
  or deployment leaves evidence for diagnosis and permits recovery. Retire
  `gh-pages` only after the new deployment and historical URL parity pass.
- **FR-009 / SC-007** Keep routine dependency changes in deliberate batches.
  Account for the four current update PRs, verify elected updates on the
  current base, and retire their heads after disposition. Keep security
  alerts active and apply the existing review and merge process.
- **FR-010 / SC-008** Use owned fixtures and retained recovery evidence.
  Stop with the reviewed, green PR for the owner's squash merge. Official
  release, live Pages cutover, and retirement of serving refs follow the
  merge. The live S4 archive and backup are outside this slice's work.
