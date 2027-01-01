# S102 verification

1. Run `tests/file_open_barrier_test.py` under Windows base CPython and a
   freshly created standard venv. Use hidden, noninteractive launchers.
2. In disposable profiles, run the maintained terminal and interrupted-import
   qualification against the same verified Windows package under each
   interpreter. Check both receipts for package and binary identity,
   case results and cleanup.
3. Run `tests/file_open_barrier_test.py` as an unprivileged user on a
   disposable Linux filesystem with file leases enabled.
4. Run `npm run check` and `npm test`, then verify the required checks
   and review state on the current PR.
