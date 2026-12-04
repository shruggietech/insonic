# S084 implementation plan

## Approach

Start with the published Windows CLI and dated prototype notes. Run the same decoded noisy speech against the released settings and prototype recognition recipes. Use authored gold for language and source-clock checks. Measure worker startup, model use, and warm inference separately where observable. Compare in-process inference batching independently from larger durable checkpoint cores and hosted text chunks.

Use identical model and device pins in controlled comparisons. Measure speech detection, temporary gain and silence handling without changing the originals. Select a single explicit local configuration with qualification evidence. Reuse the verified model, worker, election, and checkpoint contracts wherever they can express the measured improvement. Cover legacy behavior and invalid inputs with deterministic tests proportionate to changed code.

Qualify the elected preset against a separate generated long fixture on the normal Windows CLI. Interrupt after an accepted checkpoint, resume, and verify exports, original bytes, search and timed playback. Record timing and a two-voice continuity comparison including both false splits and false merges. Exercise existing association and confirm that supplied transcription carries forward.

## Verification

Record the release baseline, prototype settings and actual candidate measurements in the slice evidence. Run repository, Go, Python and affected Windows packaging checks. Keep published schema bytes compatible and all qualification disposable, with filesystem storage and SQLite. The PR handoff requires two review rounds, every finding addressed, and green checks on the final head.
