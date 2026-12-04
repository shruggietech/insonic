# S084 qualification

## Prototype decisions

An earlier local pilot restored optional GPU minibatching after observing
low GPU utilization. It selected 64 and retained smaller successful
batches after CUDA memory pressure. Its paired 7.26-second check produced
the same words in about 13 seconds at batch one and batch 64. A later
36.90-second AMR file produced a cue 90 ms past the decoded end at
batch 64 and recovered with sequential decoding. Another prior workflow
reused a loaded Faster-Whisper model and exposed batch size, speech detection
and pre-inference gain. The current comparison measures those controls
independently of the window size and hosted text fragment concurrency.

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

The following runs used the identical normalized input and released CLI,
the same local models, two seconds of context per edge and one active window.
Neither run included interruption.

| Measurement | Default 30 seconds | Tuned 180 seconds |
| --- | ---: | ---: |
| Wall time | 331.125 s | 80.437 s |
| Recognition worker total | 136.395 s | 34.341 s |
| Diarization worker total | 104.935 s | 24.501 s |
| Completed windows | 5 | 1 |
| Literal word errors | 20 / 304 | 14 / 304 |
| Authored anchors | 10 / 10 | 10 / 10 |
| Reference turns with text | 16 / 16 | 16 / 16 |
| Timed labels / dominant labels | 11 / 10 | 3 / 2 |
| Same-voice pairs sharing dominant labels | 6 / 56 | 56 / 56 |
| False links between distinct voices | 0 / 64 | 0 / 64 |

Elapsed time was 4.12 times faster. No default same-speaker pair across
cores shared a label (0 of 50). The tuned short input fits a single core,
so its labels do not measure cross-core continuity. A label dominates
a turn when it uniquely covers at least half the authored interval after
unioning overlapping assignments. Authored clip times bound the evidence
but include leading and trailing synthesis padding.

## Controlled recognition experiments

These test-only runs used the same 16 kHz short PCM, model and CUDA
execution. Compare wall times within this table. The measurements exclude
the CLI's model-file preparation, worker launch, canonical audio, diarization
and document acceptance.

| Direct experiment | Elapsed | Model loads | Literal word errors |
| --- | ---: | ---: | ---: |
| Five 30-second clips, reload model | 25.317 s | 5 (13.635 s) | 17 / 304 |
| Same clips, resident model | 13.309 s | 1 (2.636 s) | 17 / 304 |
| Whole input, sequential | 12.679 s | 1 | 14 / 304 |
| Whole input, speech detection | 12.251 s | 1 | 14 / 304 |
| Whole input, elected gain of 0 dB | 12.850 s | 1 | 14 / 304 |
| Whole input, speech detection and elected gain | 13.126 s | 1 | 14 / 304 |
| Whole input, plus decoder silence threshold | 12.555 s | 1 | 14 / 304 |
| Whole input, batched decoder at 8 | 5.481 s | 1 | 14 / 304 |
| Whole input, batched decoder at 64 | 5.760 s | 1 | 14 / 304 |

The whole-input cases retained all ten anchors and the seam phrase once,
and emitted no raw segment end beyond the media bounds. The batched
decoder also changes how speech windows are formed and how sequential
decoder options apply, so these are measured configurations. The
same-window resident measurement isolates the model lifetime better than
the whole-input configurations. The production election reduces launches
and model loads by enlarging checkpoint cores and retains sequential
recognition. The short gain election was zero, which leaves the effect of a
nonzero boost open.

The two earlier recognition implementations ran on this same PCM and
engine. Using their sequential and batched paths, respectively, the
first observed 14.265 s and 6.719 s. The second observed 13.610 s and
6.453 s. The selected batch sizes were 1 and 64, with no backoff. All
four results had 14 literal word errors in 304 words, 10 of 10 anchors,
and one occurrence of the boundary phrase in the authored interval.
The first applied 0 dB of boost. The second attenuated its temporary
inference audio by 0.819 dB to honor its peak ceiling. The short WAV
supplies fewer than 64 speech chunks. It measures the benefit of batching
on this sample, with batch sizing still open for larger workloads.

Peak worker working sets on the short CLI runs were 3.436 GB recognition
and 1.884 GB diarization with default cores, and 3.440 GB and 1.887 GB
with tuned cores. These are process RAM observations.

## Windows candidate identity

The [Windows CLI package job](https://github.com/shruggietech/insonic/actions/runs/47418472652/job/145342593500)
built merge revision `55d571039811333aedadedd49ef2ede0eeec2708` with the
same tree as initial PR head `3e1e694321dc2c40a77075bd3f628bf327c09ec1`.
The Actions ZIP and portable archive matched their recorded digests,
all 1,836 inventoried files matched, and the executable reported clean
source with version 1.5.0. The portable archive SHA-256 is
`3b73e10f2f1e38c60e930e14ce1560c4e80c08e21d75da81eab3dcb578320874`.

The packaged command generated the chosen template, saved it with the
ordinary pipeline operation, and read back the same configuration. Both
configured local workers and model installations qualified for CUDA.
A separate generated import supplied an accepted Cueson document. The
result retained all 16 cue IDs, text and timed payloads and reported
supplied transcription. The import skipped recognition.

## Pending long fixture evidence

The first packaged candidate committed its first 180-second window and
retained the checkpoint after cancellation and retry. It then rejected the
second engine response. The exact 178–362 second context produced 19 valid
recognition segments and 33 valid speaker turns in isolated probes.
The diarizer printed a convergence message ahead of the JSON response.
The same response passed the Go adapter and timing checks when the diagnostic
prefix was absent. The worker now reserves stdout for its JSON envelope.
The deterministic worker suite tests the observed message and the retained
turn timing. The corrected package will use a fresh job because processing
jobs retain the identity of the worker they originally elected.

The held-out long comparison and corrected packaged candidate acceptance
are in progress.
