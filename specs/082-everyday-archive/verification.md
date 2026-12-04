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

The original S082 desktop passed both elected CI paths at `345daeda` and
merged at `7f725cc1`. The [PR verification record](https://github.com/shruggietech/insonic/pull/274#issuecomment-7399386438)
links the real local model, resumed CUDA job, installed desktop checks,
verified package files and exact build identities.

## v1.5.0 follow-up

- The site and package version metadata, contracts and new documentation
  identify v1.5.0. Published v1.4.0 documentation, screenshots and schemas
  match the base revision. The new site and offline exports validated 349
  documentation pages. The desktop frontend passed 115 tests and its type
  check. The full Go suite, Windows desktop Go tests and Go vet passed.
- The released Windows v1.4.0 CLI created the disposable predecessor
  library, including a timed known-speaker cue, saved settings and a
  64,044-byte exact original. The v1.5.0 compatibility exercise uses that
  library. Native UI package qualification uses its own restored fixture.
- The retained original v1.4.0 documentation archive staged through the
  Actions Pages path with a simulated destination. It retained 1,515
  historical documentation paths, all 277 immutable schema files, and 80
  generated legacy aliases. Staged byte readback matched all 2,646 URL
  mappings. The live cutover and its exact public readback follow merge.
- A rendered v1.5.0 static export with fixture publication identity also
  passed the compatibility projection and simulated byte readback. The
  input fit the 128 MiB archive policy. The 287 generated aliases brought
  the staged payload to 149,129,819 bytes within the separate 160 MiB limit.
  The verifier matched 3,076 URL mappings and the historical schema digests.
- The consolidated dependency proposals retain the pinned Wails and
  WebView2 source checksums. Local module integrity and Windows override
  provenance checks passed. The four originating PRs remain open pending
  owner merge of their reviewed replacement.

## Live staging recovery

- The owner squash merged release preparation at `97f6583d`. The first
  [Actions bootstrap](https://github.com/shruggietech/insonic/actions/runs/47309749642)
  timed out while retrieving the complete v1.4.0 release before deployment.
  Restoring the branch-based Pages settings kept the v1.4.0 site serving.
- The Pages job deploys the exact published documentation archive. It can
  establish authority from the tag, checked manifest and checksums, API sizes
  and digests for every asset, and an exact digest read of the docs archive.
  Installer checks run during candidate qualification and publication.
- A candidate-only release run can supply the verified original artifact to
  the hosted publisher. The publisher retains all exact source and review
  gates before uploading the complete draft and verifying its bytes.
