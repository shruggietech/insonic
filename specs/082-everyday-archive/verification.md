# S082 verification

## Local scope

Qualification uses generated or licensed recordings, local disposable
workspaces, and an owned S3-compatible fixture. Inherited archive recovery
evidence is in [S080 verification](../080-working-archive/verification.md).

## Measured behavior

- An initial search benchmark used 3,200 SQLite recordings and 102,400
  timed cues. Caching the catalog reduced phrase and known-speaker warm
  p95 to 1.828 and 1.296 seconds. Warm queries still allocated more than
  640 MB per request, so the implementation moved lineage and date
  hydration to the revision build.
- In the final Windows benchmark, first phrase and speaker queries took
  2.867 and 2.841 seconds. Forced-rebuild p95 was 3.252 and 3.261 seconds.
  Warm p95 was 297 and 298 milliseconds, using 20 samples per case and a
  50-result page. Query execution was measured through the shared runtime
  handler. Window rendering was qualified separately. The test source
  records the controlled input size and workloads.
- The owned S3-compatible server observed one 495,373-byte initial audio
  read and zero additional reads during four concurrent verified playback
  checks. The operation performed no object mutations. Desktop tests
  exercised overlapping seeks, stale authority, track change and cleanup.
- The published v1.4.0 baseline processed a 145-second, five-window
  generated dialogue. It resumed after the first verified checkpoint,
  produced subtitles and kept all ten fixture anchors. A known-speaker
  mapping resolved and played the expected source cue. The two recurring
  voices still produced ten window-local labels.
- Local restored-library bridge qualification exercised timed Find,
  a deterministic two-family answer, stale source authority, byte-exact
  export and an unavailable legacy original. It confirmed a normal import
  could link to its dependent processing job. Native WebView and elected
  local-model results are recorded against their exact package in the PR.
