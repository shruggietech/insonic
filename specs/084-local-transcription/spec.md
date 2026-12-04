# S084 Tuned local transcription

**Approved** 2026-12-04 · [Issue #280](https://github.com/shruggietech/insonic/issues/280) · [Milestone](https://github.com/shruggietech/insonic/milestone/60)

## User scenarios

1. A new recording with quiet speech, background noise, names, numbers, and pauses can use an evidence-backed local preset. The operator can still use the ordinary local pipeline.
2. A long job can be stopped and resumed. Its accepted results and exports retain the source clock, and searches return playable excerpts. Recurring voices remain usable through the existing speaker association workflow.
3. A recording supplied with an accepted transcript keeps that transcript when imported. The operator can explicitly elect reprocessing without silently replacing the accepted document.

## Requirements

- **FR-001** Compare released v1.5.0 with local prototype recipes on identical noisy and long fixtures using pinned models. Record word errors, names and numbers, gaps, repeats, reference timing, and elapsed time. State the fixture limits and distinguish measured throughput from historical estimates.
- **FR-002** Compare model reuse, inference batching, speech detection, gain, and silence behavior. Provide one explicit compatible preset if the elected settings measurably improve the result without a material recognition, clock, or recovery regression.
- **FR-003** Freeze processing choices with the existing job and preserve original bytes, accepted transcript authority, and timed evidence. Verify interruption, retry, Cueson and subtitle export, word and speaker lookup, and playback on the product CLI.
- **FR-004** Exercise local diarization on recurring voices across processing windows. Report splits and merges and exercise the existing explicit association route.

## Success criteria

- **SC-001** The evidence identifies the models, fixture and release hashes, decoder settings, and measurements for short and held-out long input. The selected settings have a measured benefit and retain tested critical words and valid source bounds.
- **SC-002** The issued Windows CLI runs the inspected preset through a fresh local library. A retry preserves accepted checkpoints, the source exports byte-for-byte, and timed text and speaker results resolve.
- **SC-003** Deterministic checks exercise preset behavior and existing compatible paths. Real-model qualification uses only generated or licensed fixtures. The live archive and backup stay outside the work.
