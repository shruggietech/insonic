# Implementation plan

1. Use the maintained version preparation script on the S088 squash source.
   Add the current workflow to the newly versioned desktop instructions.
2. Run the repository, schema, desktop, site and affected Go checks. Start
   with a contained local copy of the published predecessor library and
   test the installed upgrade without replacing the original workspace.
3. Use the ordinary reviewed preparation PR and squash-merge path. Qualify
   the retained release candidate from the selected green main commit.
4. Publish its exact tag and original files, then deploy and verify Pages.
   Keep the local exercise, CI candidate and public readback receipts distinct.

Use existing release tooling and recovery evidence. Keep local transcripts,
media, settings and detailed test outputs outside the repository. The
slice can fix a reproduced release or compatibility blocker within scope.
