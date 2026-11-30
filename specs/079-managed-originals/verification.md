# S079 verification

## Published baseline

The retained Windows v1.3.1 CLI ZIP and its published inventory were verified
before use. The runs used a disposable library and local engines.

- Direct legacy AMR admission returned `timing_unavailable`. A WAV
  decoded with the pinned FFmpeg from that authorized local sample admitted
  the supplied Cueson with its cue identity, timing and wording preserved.
  Subtitle export, scoped search and playback-lease readback passed for the
  decoded input.
- Submitting a renamed exact copy skipped the import, returned the existing
  media ID and left the two library entries and accepted Cueson unchanged.
  It returned no occurrence and both original-management commands were
  unknown to the shipped CLI.
- The independent untranscribed 84-second recording admitted and selected
  three processing windows. Stock auto failed before any window completed.
  Explicit CPU also failed, reporting `invalid_embedding`. The 32-second
  diagnostic reconstruction produced 69 finite Pyannote embeddings. Zero
  passed the pinned VBx clean-activity filter. VBx returned an all-NaN
  centroid from its empty mean and four fallback turns.
- A separate CUDA Whisper diagnostic saw one optional word start 260 ms
  before its enclosing segment. This observation does not identify a
  hardware failure. CPU recognition on the same diagnostic window returned
  five segments.

## Candidate and automated checks

- Original retention is independent of the canonical audio publication.
  Native regressions exercise renamed duplicates, raw inputs with identical
  canonical audio, matching storage destinations, interruption, exact
  publication reuse, and changed-source or corrupt-candidate rejection.
- Schema 12 catalogs and snapshots remain readable. Schema 13 retains
  occurrence records and original and intake-report references. Backup
  restore and publication lookup work after relocating storage.
- The checked local backend matrix used disposable pinned PostgreSQL 18.6
  and S3Mock 5.2.3 services. The matrix includes the four storage/catalog
  combinations, 32 portable backup combinations and exact S3 multipart
  resume. Managed HTTP backup additionally proved the source URL need not
  be reachable at restore. A repeat after the intake-date correction
  passed the same combinations and the focused refresh regression.
- The corrected worker on the 32-second diagnostic input returned
  `speaker_clustering_unresolved` on CPU and CUDA with zero assignments
  and `no_speech:false`. Segments with unusable cluster grouping retain
  recognition without inventing a speaker. The 29 deterministic worker
  tests and native Go checks cover the bounded decision.
- The root integrity and schema checks, 223 root maintainer tests, 18 site
  tests and maintained Windows native CLI qualification passed. Two
  documentation build attempts generated 291 Next.js pages and then exited
  with the dependency's `SecurityFatalError` before the project post-build
  public and offline checks. Site dependencies were left at their pinned
  versions.

## Real-media follow-up

The native candidate retained exact originals, replayed a renamed occurrence
without creating a second publication, and exported originals from a
verified self-contained restore. The restored supplied cue digest and
source intervals matched. A separate actual local Ollama request on the
supplied recording completed with a typed citation that matched the
accepted cue, quotation, source time and revision. The owned service used
the verified qwen2.5:14b manifest.

Two earlier candidate CPU attempts verified cancel and retry across a saved
first window, reached two of three completed windows, and failed in the
last window. Isolated CPU recognition and diarization succeeded on the
same last-window reconstruction. A controlled Windows subprocess
reproduced the host failure with a successful child exit and deliberate
stdout backpressure. The stream supervisor now drains stdout under its
caller context before waiting for the child.

The updated Windows candidate (`e2b44dd5c0f4…`, worker
`67b1ecb486cc…`) accepted all three windows on the 84-second recording
using local CPU recognition and diarization. Real cancellation preserved
the first checkpoint, and the completed run reports the same checkpoint
identifier and output digest on retry. The resulting transcript contains
10 current timed cues. Scoped phrase search, SRT export and playback
under a verified lease passed. Five cues carried assignments to two
anonymous voices, and the CLI resolved a current assigned segment.
Diarization reported unresolved cluster evidence in the first window,
preserving its recognized text.

The same-batch self-contained backup passed verification and restored two
exact original publications, all three occurrences, and both current
Cueson documents. With both expected input folders temporarily unavailable,
the handoff binary (`d3ee327382e2…`) listed all three restored occurrences,
exported both byte-identical originals, and repeated both phrase searches,
subtitle export and playback from restored storage. The final intake test
also reproduced metadata refresh before a duplicate re-import. That
occurrence retains embedded evidence from the original report, with the
new intake's own time zone, file modification observation and explicit
owner date.

## Local answer synthesis

With two prepared cues from distinct source families, local Qwen3 8B
selected both exact evidence IDs and quoted both visible extracts.
Its generated workspace and source interval fields diverged from the
catalog, so the old contract rejected those citations. The native
Ollama contract now takes the selected evidence ID and verbatim quote,
resolves each full reference against the retained package, and rechecks
current catalog authority. The external HTTP generation contract and
older frozen Ollama elections retain their full-reference wire format.
The regression rejects an unknown evidence ID or invented quote and
accepts the verified reference after a bounded repair.

A two-cue preparation with sufficient item allowance was complete and
contained two current source families, with zero omissions or conflicts.
The compact-wire Windows candidate (`b487c3d16ac4…`) then used the
verified Qwen2.5 14B model through an owned local Ollama service.
It accepted a complete, current answer on the first response, with one
supported verbatim quote from each independent recording. Both citations
matched the visible evidence ID, canonical source interval and current
document. The CLI `answers validate` command accepted the retained answer.

The final Windows candidate (`37c609ebe1b4…`) required the citations
array in the native response schema and kept the existing rule that
supported claims require at least one citation. Verified Qwen3 8B on
local Ollama 0.40.19 returned a complete, current answer on the first
response with two supported exact quotes and two recognized evidence IDs.
Insonic supplied the current canonical references and `answers validate`
passed. For each citation, the CLI reopened the exact recording revision
and Cueson cue, matched both source timestamps in microseconds, and
opened the corresponding playback lease. Verified FFmpeg decoded audio
at each cited position after applying the lease timeline offset. Both
lease digests matched and both leases were closed.

## Review corrections

An exact HTTP duplicate retains the new acquisition's retrieval time,
declared MIME type and allowed publisher metadata alongside reused raw
extraction evidence. A later local occurrence does not inherit HTTP
acquisition facts. The regression compares two URLs serving equal bytes
with distinct response metadata and checks the local occurrence separately.

A failed source recheck or admission retires any available, unaccepted
original through the reference-aware cleanup. An interrupted original
upload remains resumable. Native fault tests cover rejection before
commit, an accepted commit with a lost response, failed duplicate
acceptance, and preservation of an original already held by an occurrence.
