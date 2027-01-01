# S102 Windows file-barrier process identity

**Feature branch**: `codex/s102-windows-file-barrier`
**Created**: 2027-01-01
**Source**: [#318](https://github.com/shruggietech/insonic/issues/318)

## User scenario

A maintainer starts the packaged Windows CLI qualification using the same
Python installation or standard virtual environment they use for terminal
qualification. The interrupted-import probe arms a real file barrier, verifies
the identity of the process holding it, and reaches the recovery assertions.

## Requirements

- FR-01. The Windows helper's reported PID matches the owned process handle
  when the qualification uses base CPython or a standard Windows CPython venv.
- FR-02. Every event retains exact PID, mechanism and ordering checks. The
  deadline, break acknowledgement, verified bytes and owned cleanup still apply.
- FR-03. The packaged Windows terminal and interrupted-import scenarios pass
  with both interpreter setups, including same-source recovery and refusal
  of stale admission after source changes or a corrupt report.
- FR-04. The existing Linux file-lease regression passes with the shared
  qualification helper.

## Scope

This slice changes the qualification helper launch. CLI and desktop runtime
behavior, package formats and public contracts are outside scope.
