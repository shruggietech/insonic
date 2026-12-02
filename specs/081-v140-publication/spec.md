# S081 Ship the working archive as v1.4.0

**Approved** 2026-12-02

[Tracking issue #271](https://github.com/shruggietech/insonic/issues/271) ·
[Release milestone](https://github.com/shruggietech/insonic/milestone/58)

## User outcomes

1. An operator can install the published Insonic archive build on Windows or
   Linux. Its program, downloadable contracts, and documentation identify
   v1.4.0.
2. A Windows operator can upgrade an existing library, open it from the
   installed application, find and play a passage, and use the installed CLI
   to export the exact original.
3. A maintainer can trace the public downloads and documentation to the
   accepted release candidate and its merged source.

## Requirements

- **FR-001** Advance the product, packages, documentation and schemas to
  v1.4.0 and preserve the published version history.
- **FR-002** Exercise installation, catalog compatibility, lookup, playback,
  and original export with a small disposable local library. Use the
  existing S080 recovery evidence for the established archive. The live S4
  archive, its backup, and private recordings are outside the release work.
- **FR-003** Prepare and qualify the candidate from the accepted main
  revision. Publish only the accepted artifacts and promote their matching
  documentation through the established release process.
- **FR-004** Retain enough evidence to distinguish local fixture results, the
  original release candidate, public download identity, and the deployed site.

## Acceptance

- **SC-001** The native Windows and Linux package lanes pass, and release
  metadata, documentation, contracts, and executable versions agree.
- **SC-002** A disposable Windows library created by the published predecessor
  opens through the candidate, retains its recording and lookup state, plays
  the expected passage, and exports the exact elected source bytes.
- **SC-003** The official tag identifies the selected merged source. Public
  release files and deployed documentation match the accepted candidate.
- **SC-004** The release can be reproduced and audited from retained source
  and package receipts. The local acceptance runs leave production storage
  outside their inputs and outputs.
