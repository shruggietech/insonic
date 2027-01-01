# S102 implementation plan

## Technical context and constitution

The external qualification helper holds a Windows RW oplock or Linux write
lease. It emits bounded readiness and break events over its owned pipe. The
parent compares each PID with its `ProcessTree` child and retains cleanup
authority. Constrain the change to interpreter selection for that helper.
Keep its validation, hidden startup, redirected I/O and deadlines. This
preserves the source and process identity requirements in the constitution.

## Design

1. Reproduce the failure with the existing real barrier test under a clean
   Windows venv and compare it with base CPython.
2. Launch the Windows standard-library helper with the current base CPython
   executable when available. Preserve the existing executable selection on
   Linux and the exact owned-handle PID check everywhere.
3. Run the Windows regression in both modes and the Linux lease regression.
4. Run the maintained terminal and interrupted-import cases together using
   an inventory-verified packaged Windows CLI in disposable profiles. Keep
   separate evidence for each interpreter and the exact package.
5. Verify repository checks and the required PR merge checks.

## Interfaces

The helper protocol, validation rules, recovery receipts and package
interfaces retain their existing contracts.
