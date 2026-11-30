# S079 verification

## Published baseline

The retained Windows v1.3.1 CLI ZIP and its published inventory were verified
before use. The runs used a disposable library and local engines.

- Direct legacy AMR admission returned `timing_unavailable`. A WAV
  decoded with the pinned FFmpeg from that authorized local sample admitted
  the supplied Cueson with its cue identity, timing and wording preserved.
  Subtitle export, scoped search and playback-lease readback passed for the
  decoded input.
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
  be reachable at restore.
- The corrected worker on the 32-second diagnostic input returned
  `speaker_clustering_unresolved` on CPU and CUDA with zero assignments
  and `no_speech:false`. Segments with unusable cluster grouping retain
  recognition without inventing a speaker. The 28 deterministic worker
  tests and native Go checks cover the bounded decision.
- The root integrity and schema checks, 223 root maintainer tests, 18 site
  tests and maintained Windows native CLI qualification passed. Two
  documentation build attempts generated 291 Next.js pages and then exited
  with the dependency's `SecurityFatalError` before the project post-build
  public and offline checks. Site dependencies were left at their pinned
  versions.
