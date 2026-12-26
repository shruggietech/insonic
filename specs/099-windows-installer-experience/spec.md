# S099 Windows installer and uninstall experience

Issues #292, #293 and #294.

## User scenarios and requirements

- **FR-01** From Installed Apps, offer Keep my libraries and user data as the default before removal. Retained libraries remain usable after reinstall with their files and metadata.
- **FR-02** Offer an explicit selection and confirmation for locally managed libraries and user settings. Name the exact deletion scope and explain which shared or remote data and source files are retained. Cancelled, failed, upgrade, repair and unattended operations preserve user data.
- **FR-03** Show a collapsed Details pane on interactive installation and removal. When expanded, display prior and live engine output in order, including warnings, errors and rollback when emitted. Keep the phase and progress bar visible and preserve native cancellation.
- **FR-04** Reduce only the license body's font. The complete license remains scrollable and the unchecked acceptance still gates Next at 100% and 150%.

## Success criteria

Qualify the packaged Setup and Installed Apps uninstall command in a disposable ordinary-user Windows session. Demonstrate keep and reopen after reinstall, selected deletion with an unselected library and source files preserved, cancellation and failed replacement recovery, a working Details toggle and feed, and license readability at both scales.
