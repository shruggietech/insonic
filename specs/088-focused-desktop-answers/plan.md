# Implementation plan

1. Pin the released Windows payload, build a disposable local library from
   two retained recordings, and record import, Find, Ask and export results.
2. Use exact cue entities and deduplicated media IDs for selected passages in
   the existing answer request. Limit traversal to each cue's containing
   document and disable neighboring cues for the selected request. Keep the
   broader request as the default when the selection is empty.
3. Keep the selection within Explore and its current workspace. Verify the
   mounted Find-to-Ask request from two searches and the restored unscoped
   request after clearing the selection.
4. Verify the scoped runtime contract with local recordings and the elected
   local model. Run repository and frontend checks. Push the branch, work
   through two review rounds and hand it off once CI is green.
