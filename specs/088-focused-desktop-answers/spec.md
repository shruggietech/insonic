# S088 · Put the real archive to work

Approved 2026-12-07.

Run released v1.7.0 on a local SQLite copy of a small archive sample. Reuse
accepted transcripts and keep source files read-only. A renamed exact copy
must retain a separate filename and reuse the verified original. An exact
request replay retains the same occurrence, while a new submission can
record its own occurrence. Export one original byte-for-byte.

## User story

An operator can locate and play a phrase in Find, identify relevant passages
across searches, and use them as evidence for a question in Ask. The answer
keeps exact citations to independent recordings and uses the elected local
model. Unscoped questions continue to use ordinary library retrieval.

## Observed blocker

The broad desktop request retrieved both source families, but neither of
two local models produced an answer that passed citation validation. The
same question with two specifically identified source passages produced a
current answer with two exact, playable citations through the existing CLI.
The desktop needs a way to give Ask that same evidence scope.

## Acceptance

- Select current cues in Find across multiple searches and use the selection
  in Ask. The operator can remove a passage or clear the scope.
- Resolve selected cues through the existing answer request. Keep workspace,
  recording, document and cue identity, and use the existing source checks
  and provider election. A changed source cannot silently stand in for a
  selected document. Preserve the ordinary unscoped Ask request.
- Exercise the real local question, exact duplicate intake and original
  export. Compare a known local re-encode when available. Record the scope
  and execution evidence independently from the UI fixture.
- Keep the live S4 archive and backup outside this work.
