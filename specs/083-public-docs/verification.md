# S083 verification

## Local candidate

- `npm run check` passed repository, schema and brand integrity checks.
- `npm test` passed all 226 tests. The site unit suite passed all 23 tests, including rendered release and candidate download variants, preserved heading IDs and selected-version references.
- The static candidate export passed link and fragment validation for 349 documentation pages in each export. The independent renderer checked 20 diagrams in each export.
- Chromium passed 21 cases over 352 public pages and 349 offline pages in 228.2 seconds. The exercised surfaces included 320–1440px reflow, the exact 1200px outline boundary, native keyboard fragments, history, one current section, near-bottom anchors, and local file links with scripting disabled. Landing checks used the candidate and a same-source released fixture.
- The elected local release export also passed validation. The exact Windows setup EXE and Linux Desktop + CLI archive links were present on both current-alias and versioned guides in both public and offline outputs.
- Reviewed the wide light and phone dark installation captures. The grouped topics, selected page and nested current section were legible, and the phone outline stayed compact.
- The checked-in versioned Markdown, route inventory, schema files and brand kit are unchanged. The existing public site was read for the baseline audit. Production storage was outside qualification.

## Merge handoff

The PR records the local candidate result. GitHub records the final commit's required checks and two review rounds. Production documentation publication follows the owner merge and the maintained Pages process.
