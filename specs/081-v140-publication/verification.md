# S081 verification

## Preparation

- Foundation and schema checks passed with 32 schemas, 29 runtime
  contracts, and 37 examples. All 223 repository JavaScript tests, 109
  desktop frontend tests, and 18 site tests passed. The full Python suite
  reported 777 tests with five skips and no failures. The local Windows
  runner used the pinned Go toolchain and the `C` locale for bundled Perl.
- The site build completed with browser and offline output. Each export
  passed link and anchor validation across 319 pages.
- The full Go suite and `go vet ./...` passed on Windows.
- The versioned v1.3.1 documentation, schemas, and screenshots match
  the previously published tag.
- The official v1.3.1 CLI ZIP passed its checksum and inventory checks.
  Its portable install created a schema-12 local library, imported a
  generated WAV and supplied SRT, and found the expected timed phrase.
- The exact Windows portable CLI from [capture build 46955748702,
  attempt 1](https://github.com/shruggietech/insonic/actions/runs/46955748702/attempts/1)
  upgraded that library to SQLite schema 13. The same recording,
  metadata, transcript, and 0.100 to 0.800-second search result survived.
  Playback decoded all 700 milliseconds of the matching cue. The legacy
  entry reported that its exact original was unavailable. Re-presenting
  the matching WAV under a new filename attached it to the existing
  recording, and the exported file matched all 64,044 input bytes.
  This was a CLI exercise. Native desktop behavior is covered by the
  separate Windows and Linux package lanes.
- The capture build passed 30 jobs with 18 expected skips. The maintained
  terminal audit accepted all elected checks after 239 seconds of preparation
  and 977 seconds of qualification, 1,216 seconds combined. This run covered
  both native package platforms and the owned backend fixtures. Live-site
  smoke was not elected for the capture build.
- The documented figures come from the original Windows application and
  installer captures for that exact source and attempt. Both downloaded
  Actions archives matched their GitHub SHA-256 and byte length. The 25 PNGs
  matched their capture receipts for SHA-256, byte length, and dimensions.

The [S080 verification record](../080-working-archive/verification.md)
retains the archive-scale recovery evidence. S081 qualification uses
disposable local files and owned service fixtures.

## Review correction

The [first PR review](https://github.com/shruggietech/insonic/pull/272#discussion_r4775373895)
found that valid historical base-model manifests reached CLI decoding but
failed the current runtime request schema. Registration, acquisition, model
selections, model catalogs, and portable snapshots now share the retained
manifest schema. Admission keeps each model's original version and digest.
The release generator retains the preceding manifest schema on future
version changes.

The regression exercise reproduced the original failure and then verified
registration and acquisition of each of the eight earlier supported releases.
The response and source catalog tests also passed with the published v1.3.1
manifest and rejected altered or unsupported documents.

The [second PR review](https://github.com/shruggietech/insonic/pull/272#discussion_r4775500109)
found that the desktop submitted the previous schema version when saving
retained tool settings. Both editors now use the current schema version
and preserve the saved values and revision. The frontend fixture opens
v1.3.1 settings, edits and saves media tools, and saves processing tools
without changing their fields. Both saves succeeded with the correct revision.
