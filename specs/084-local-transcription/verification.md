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

## Held-out fixture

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

On the same 2,944,000 samples with CUDA and the same model pins, the fixed
worker exited successfully with one JSON record, all 33 identical turns,
and the incidental warning absent from the captured streams. The new
[Windows CLI package job](https://github.com/shruggietech/insonic/actions/runs/47423550815/job/145360539730)
emitted the verified portable archive at
`d251bfe291280d31331304e38b7398c65d09d147` (same tree as PR head
`3b60341d90f63e7fd1cbdc54e62634b5eae2bc4a`). Its SHA-256 is
`a71abf052e5bf2d24fb084a77de023e011e431a40154c4e3089a54cd09365e20`.
The packaged worker matched the real protocol probe's SHA-256,
`ec0f170de59f2ff9a15e5d0470e3e3e6a7b1ff4859a888aa45eaba4263fd65a6`.
The corrected package accepted the same supplied Cueson control again.
On fresh long work, it reused the first checkpoint after another
cancellation and committed the previously failing second window.

### Corrected packaged workflow

- All 11 local CUDA windows completed. The first committed at 82.063 s.
  Cancel/retry preserved the durable work ID and the first window's digest
  and owner generation. Submission to completion took 852.703 s including
  retry. Worker sums were 378.097 s for recognition and 278.497 s for
  diarization.
- The normal CLI exported the byte-exact original and the exact native
  Cueson document, plus a 28,001-byte SRT. Eleven intake observations and
  the original occurrence identity matched before and after processing.
  The 291 timed cues had valid source intervals.
- All 120 authored turns had timed text. The transcript contained 120
  literal errors in 3,030 words, 93 of 116 name anchors and 116 of 116
  numeric anchors. Both intentional repetitions occurred at their original
  turns. The quiet terminal number appeared once and the quiet name's
  first name was spelled `Myra` instead of authored `Mira`.
- The 30-minute seam phrase appeared once. The exact phrase search
  resolved the source and playback decoded signal at 1,798.000 s within
  the original authored 1,797.700–1,805.897 s turn.
- There were 28 timed local labels and 22 dominant labels for two voices.
  One label uniquely covered at least half of 100 of 120 turns. Across
  cores, no raw labels linked 3,248 same-voice pairs or 3,255
  different-voice pairs. Respectively 989 and 1,031 pairs lacked two
  comparable majority labels. Using the existing mapping command, two
  labels from separate cores resolved the same registered speaker.
  Speaker-filtered searches played the intended cues at 36.880 s and
  390.500 s.
- The leading and interior digital silence controls had zero text
  cues. The music-only interval had one wholly contained text cue
  (1.40 s of overlap). The trailing digital-silence interval had four
  wholly contained text cues (3.40 s of overlap).

### Released Windows comparison

The released CLI processed the same 1,980-second PCM with its default
30-second recognition cores. It ran broad diarization first in seven
300-second cores (251.328 s) and reused those source-clock assignments
while generating new text. This separates the recognition comparison from
the cost of running the second model at every default checkpoint. The
released job preserved all 43 ready checkpoints at its last pause and
completed all 66 after retry. Its 2,435.383 seconds of active recognition
work exclude the intervals given to the candidate, and include preparation
on retry. Recognition worker time summed to 1,742.059 seconds. The released
original and native subtitle exports also verified.

| Held-out measurement | Released 30-second recognition | Tuned packaged workflow |
| --- | ---: | ---: |
| Recognition worker time | 1,742.059 s | 378.097 s |
| Literal word errors | 195 / 3,030 | 120 / 3,030 |
| Name anchors in authored turns | 91 / 116 | 93 / 116 |
| Numeric anchors in authored turns | 115 / 116 | 116 / 116 |
| Authored turns with some timed text | 120 / 120 | 120 / 120 |
| 30-minute boundary phrase | 1 | 1 |
| Intentional repeated phrase | 1 at each turn | 1 at each turn |
| Text cues wholly in music-only interval | 3 | 1 |
| Text cues wholly in trailing digital silence | 1 | 4 |

Both recognized the quiet count and used a different spelling for the
quiet name. The tuned configuration improved total errors and important
anchors on this fixture. Silence behavior includes a tradeoff. It reduced
text within the music-only control from 3.88 s to 1.40 s and increased
text within the trailing digital silence from 1.40 s to 3.40 s. The
three-minute opt-in therefore retains an observable risk of extra text
during long pauses. Across-core speaker results depend on the diarization
core size. The broad released diarization is a separate observation and
the paired continuity counts above describe the tuned package alone.

### Held-out prototype and quiet controls

Both earlier batch-64 recipes used the identical 33-minute PCM and
completed on CUDA without lowering the chosen batch. The first ran
whole-input recognition in 13.313 s. The second ran recognition in
15.032 s using its two 1,800-second cores with five seconds of context.
These times cover the direct recognition producers. The Windows CLI
figures above include work such as verifying source and model files,
checkpointing and accepting a current document.

Both earlier recipes had 278 literal errors in 3,030 words, 93 of 116
name anchors and 103 of 116 numeric anchors. Both missed timed coverage
for one authored turn. Each found the 30-minute phrase once, with
intersecting text extending across 1,765.890–1,855.500 s. Broad cues covered
43.690 s of the music-only control and 20.350 s of interior digital
silence. Both repeated the intentional phrase twice, with broad source
intervals overlapping both occurrences.

In the exact final mapped window (1,798–1,980 s), the direct sequential
decoder reproduced the four wholly silent cues. Standard voice activity
detection returned zero cues in the digital tail and kept both complete
authored turns, the clipped boundary name and the quiet number. Both
settings missed the authored quiet first-name spelling. With speech
detection, authored turn time covered by text changed from 86.585% to
85.719%, and the count cue began 300 milliseconds earlier. Direct elapsed
time changed from 6.681 s to 4.917 s. This is a measured tradeoff between
silence errors and alignment on a single tail with long silence. The
elected preset uses the existing sequential decoder across source types.

Three quiet turns cut from the held-out PCM at −35.083 dBFS also exercised
nonzero gain. The unboosted and +12 dB sequential runs each had 4 literal
errors in 71 words, preserved two of three name anchors, and kept all
three numeric anchors and turns. Combining the same gain with speech
detection gave 7 errors and lowered timed coverage from 97.883% to
96.434% of authored turn time. The quiet name still had a spelling error.

The recipe adopts the window size that improved end-to-end timing and
recognition within the existing durable job behavior. The direct
experiments show meaningful model-loading and batching costs, plus
fixture-specific silence, alignment and quiet-text tradeoffs. Those
engine settings remain separate from this recipe.
