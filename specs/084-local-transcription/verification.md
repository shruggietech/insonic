# S084 qualification

## Prototype decisions

The Recordings pilot restored optional GPU minibatching after observing low
GPU utilization in the previous run. It selected 64 as a pilot value and
retained smaller successful batches after CUDA memory pressure. Its paired
7.26-second check had the same words and took about 13 seconds at both
settings. A later 36.90-second AMR file produced a cue 90 ms past the
decoded end at batch 64 and recovered with sequential decoding. See
Recordings S000 owner decisions, S006 research and verification, and S008
verification. Facet reused a loaded Faster-Whisper model and exposed
minibatch size, speech detection and pre-inference gain. Its hosted text
fragment concurrency and hierarchical synthesis are separate from local
audio inference.

## Fixture and baseline

- Released Windows x64 v1.5.0 CLI, revision
  `97f6583d7aa18a6e373e8ede770ebb9f45a695d1` and ZIP SHA-256
  `0727e9bbe31566271ce5ce5730a762c60fd8034ed5134b2b31329a8856a536bb`.
  The retained archive, package inventory and executable were verified
  against the published release.
- CUDA recognition with Faster-Whisper 1.2.1, CTranslate2 4.8.2 and
  Systran Large v3 at `edaa852ec7e145841d8ffdb056a99866b5f0a478`;
  CUDA diarization with pyannote.audio 4.0.7 and Community-1 at
  `3533c8cf8e369892e6b79ff1bf80f7b0286a54ee`. Processing used local
  verified model bytes, generated audio, filesystem storage and SQLite.
- Short fixture, 145.076 seconds, 16 authored turns, two synthetic speakers.
  Controlled comparisons use the same 16 kHz mono signed PCM WAV,
  SHA-256 `a9ef0ef184f06847d6ee93d0d3f9b2833c5d9aab96e5755d8874f3bd843eebbf`.
- Held-out fixture, 1,980 seconds, 120 authored turns, two recurring
  synthetic speakers, controlled gaps, music without speech, a phrase
  spanning the 30-minute mark and quiet name/number anchors. SHA-256
  `f4da0d4fcb1197b4a7d05bd0db3ac0de5e12cb2830b1ea258a5ba66b6b846815`.

The released short workflow on the original generated input committed the
first of five 30-second windows after 65.34 seconds. A cancel/retry retained
its checkpoint digest and completed in 322.45 seconds including interruption.
Reported stage totals were 132.878 seconds for recognition and 103.337 for
diarization. It exported the exact original and SRT, retained all ten
authored anchors and the single boundary phrase, and returned a phrase hit
after mapping the timed local token to a known speaker.

On the normalized input, the released CLI with a 180-second core, 2-second
context and concurrency one completed in 80.437 seconds without interruption.
Recognition took 34.341 seconds and diarization took 24.501 seconds. The
profile produced 14 literal word errors in 304 reference words and retained
all ten anchors. Two labels dominated the 16 turns. One further label
covered a fragment. Of the 56 authored same-speaker pairs, all shared
a dominant label. None of the 64 different-speaker pairs shared it. The
baseline on the original short input had 20 literal word errors, ten
dominant labels, and 0 of 50 same-speaker pairs linked across 30-second
cores. Since the elapsed baseline included interruption and mixed input
encodings, use the same-normalized-input comparison for the throughput
claim. The 180-second short fixture fits a single core and supplies no
cross-core continuity evidence by itself.

## Pending candidate evidence

The same-audio default comparison, direct prototype controls, held-out
long comparison and packaged candidate acceptance are in progress.
