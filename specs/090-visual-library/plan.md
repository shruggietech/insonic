# S090 implementation plan

## Scope and decisions

Use the existing shared runtime and portable SQL adapter boundary. Add a
bounded `timeline.library` read for summary, date buckets, and recording
pages. The current calendar takes a full catalog export and builds an
evidence corpus. The Library task needs only the current catalog revision,
accepted date bounds, media class and transcript status, and a bounded page.
Read narrow columns in a single snapshot and use the existing date
interpretation rules. A refresh starts a new epoch after a conflict.

Render counts as labeled controls and a date chart with an equivalent
tabular presentation. Use the delivered interface tokens, native navigation,
and the current recording inspector operations. Preserve browse state by
workspace. Scope saved route preferences locally and avoid storing media.
Keep visible actions reachable with standard focus and button semantics.

## Constitution check

- One shared CLI and desktop contract supports SQLite and PostgreSQL.
- Accepted files, metadata, source clocks, credentials, and graph
  publication remain authoritative in their existing domains.
- Qualification uses owned fixtures and the existing Windows and Linux
  native package jobs. Include the new journey in the production webview
  fixture, and retain native receipts at the reviewed revision.
- Public docs describe behavior. Internal specification and test evidence
  remain here. Brand assets remain governed by the delivered consumer kit.

## Sequence

1. Add the read contract and cross-backend revision/filter coverage.
2. Build the routes and accessible visual controls. Integrate the existing
   inspector, Job return, preference and native menu behavior.
3. Extend mounted and native fixture acceptance, run project checks, then
   run the exact-head packaged checks and PR review.
