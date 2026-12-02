# S081 implementation plan

**Branch** `codex/s081-v140-publication` · **Approval** 2026-12-02

## Design

Build on the S080 squash on main. Use the maintained release preparation
script to advance the common version and preserve the immutable v1.3.1
documentation and schema. Keep source-level changes proportional to the
release. Link current documentation and release highlights to the master
changelog.

The existing native qualification covers ordinary package installation, GUI
library behavior, playback, and many CLI paths. The version-specific Windows
upgrade exercise starts with the official predecessor in an isolated local
workspace, then checks archive behavior through the candidate. Use existing
small generated or licensed fixtures, with local filesystem storage and
SQLite. Retain the S080 recovery record as historical evidence. Live S4 and
private media are external to all new qualification.

Prepare text-first versioned documentation for the source capture run.
Import only the original, inventoried v1.4.0 application and installer
captures from that run, then include the matching walkthrough figures in
the preparation PR.

## Delivery sequence

1. Prepare the version change, run affected project checks, then open the
   preparation PR. Green checks and resolved review findings precede the
   customary owner squash merge.
2. Verify the exact merged main revision. Dispatch candidate preparation with
   publishing and Pages promotion disabled. Retain and read back the
   original candidate before installation qualification.
3. Bind the qualified candidate to the exact release tag and use the
   maintained publication and Pages promotion tools. Use the original
   accepted archives for both. Read back the published files and Pages
   deployment against those identities.
4. Record release and operational evidence in the established tracker and
   Spec Kit record. Keep personal inputs and receipts outside the repository.

## Constitution check

The slice retains the established release, storage and privacy contracts.
The existing native lanes, exact revision gates and timing accounting remain
the qualification authority. The owner retains the customary squash merge.
Publication was approved as part of S081.
