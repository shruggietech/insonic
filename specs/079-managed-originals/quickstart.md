# S079 Windows CLI proof

1. Load the same authorized input copies into each disposable workspace.
   Supply the accepted Cueson document only for its source and leave the
   fresh dialogue untranscribed. Import both and a renamed byte-identical
   copy using `media import --manifest FILE --json`. Read all per-item
   outcomes with `work wait` and `work results`.
2. Inspect `media originals MEDIA_ID --json`. Export each distinct
   original with `media export-original OCCURRENCE_ID DESTINATION --json`.
   Compare hashes and byte lengths independently, then confirm that a repeat
   export refuses the existing destination.
3. Submit the elected local pipeline with `recordings process`. Observe
   checkpoints, cancel and retry the same durable work, then inspect the
   accepted transcript. Export subtitles, search a known phrase and
   inspect speaker evidence. Submit the fixed cross-recording question
   through `answers request` and verify the cited quote, cue, time and
   source against independent transcript and playback readback.
4. Wait for the workspace owner to exit. Create and verify a self-contained
   backup through the normal CLI and restore to a clean workspace. Make
   the disposable input paths unavailable and repeat the exact export,
   lookup and cue readback.

Keep private corpus paths, transcript text and answer text in the local
qualification workspace. Retain sanitized per-stage outcomes and digests
for this slice.
