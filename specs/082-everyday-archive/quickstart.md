# Daily Windows archive workflow

1. Open the desktop and select your existing library. Under **Explore**,
   choose **Find**, type a phrase or choose a known speaker, and select
   **Search passages**. Use **Play passage** to listen at the listed time.
2. Under **Explore**, choose **Ask**, enter a question, and submit it with
   the elected answer provider. Open a source from the completed answer to
   hear the quoted passage. The answer job can be revisited in the same
   workspace session.
3. In **Library**, open a recording and choose **Show original files**.
   Save the desired occurrence to a new file. The original name identifies
   the occurrence even when multiple imports share the same bytes.
4. To add a recording, use **Add audio or video** with the saved import
   preset that selects local processing. Import progress links to the
   accepted recording, admission job, and any elected child processing
   job. In Jobs, retry an interrupted processing job to resume accepted
   work. Search for a resulting phrase once processing succeeds.

Maintainer qualification uses a disposable library, a restored fixture and
owned local storage. The established S080 record covers archive recovery.
The published v1.4.0 manual remains the guide to the v1.4.0 packages.

## Release follow-up

1. Qualify the follow-up PR with the normal project checks, native packages
   and a local v1.4.0 predecessor library. Keep the exact fixture and CI
   receipts. The owner performs the squash merge.
2. After the merge, configure GitHub Pages to use GitHub Actions and scope
   the `github-pages` environment to `main`. Retain the current `insonic.io`
   domain, enforced HTTPS and the old serving branch during the cutover.
3. Dispatch the release workflow from `main` with the published v1.4.0
   source `23ad24482ad53680681240653baede0375432056`, `publish=false`,
   `promote_docs=true`, `documentation-transport=pages`, and
   `pages-bootstrap=true`. Confirm the deployed manifest, staged byte
   inventory, versioned routes, schema digests and historical aliases.
4. Retire the legacy branch only after live parity. Disposition the four
   dependency PRs after the replacement is merged, then prune their heads.
5. Assemble the v1.5.0 candidate from the exact reviewed merged revision.
   Reuse the original accepted candidate with the release workflow's
   `candidate-run` input when it has already passed qualification. Use
   `pages-bootstrap=false` for the matching public docs promotion. Read back the
   release asset identity and live docs before closeout.
