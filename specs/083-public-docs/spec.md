# S083 Improve public docs navigation and downloads

**Approved** 2026-12-04 · [Issue #279](https://github.com/shruggietech/insonic/issues/279) · [Milestone](https://github.com/shruggietech/insonic/milestone/59)

## User scenarios

1. A new reader picks a supported platform from the landing page or opens the Windows guide. The recommended download is easy to identify, and the guide takes them to the exact matching published installer.
2. A reader opens a long article on a wide or narrow screen. They can see the current page and version, find a subsection, follow its link with the keyboard, and tell which section they are reading.
3. A CLI reader confirms the installed tool, understands when timed text is available, and reaches the relevant processing or search instructions. A reader can find references, switch versions and use the same navigation in offline help.

## Requirements

- **FR-001** Record the baseline and disposition of the landing, installation, starting, CLI and reference journeys.
- **FR-002** Group the version's actual pages by reader task. Identify the current page and version, and make existing generated references discoverable.
- **FR-003** Show useful subsection headings in a nested outline. On wide screens keep it beside the article and indicate the section in view. On narrow screens keep it available from a compact disclosure. Keep native fragment navigation, including direct links and browser history.
- **FR-004** Prioritize the recommended published Windows and Linux downloads and group portable and advanced alternatives. On the Windows guide offer the exact release setup download when it exists. Keep unavailable and candidate states honest.
- **FR-005** Give readers a clear route from first use to a searchable recording. Preserve existing articles, versioned paths, heading identifiers, release assets, schema bytes and navigation in local offline help.

## Success criteria

- **SC-001** At phone, tablet and wide desktop widths, a keyboard reader can navigate a grouped sidebar, identify the current page and version, follow a nested heading, and identify the current section without horizontal scrolling of the document.
- **SC-002** A visitor can follow the landing or installation guide to the intended release file. Existing package alternatives remain reachable and candidate output makes no unsupported download claim.
- **SC-003** Direct and historical routes, article fragments, frozen source snapshots and offline file navigation are covered by the maintained site checks. The audit documents the first-use, CLI and reference outcomes.

## Boundaries

This slice covers the public site and offline documentation presentation. The released source snapshots and prior Pages deployments remain the authority for historical product behavior. The current framework and brand remain in use. Review uses local exports, with live pages read for the baseline. Actual publication follows a later owner merge. The live archive and backup are outside the slice. The other four approved issues remain in the backlog.
