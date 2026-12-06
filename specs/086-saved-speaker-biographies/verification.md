# S086 local verification

The released baseline is v1.6.0 at `2051e2117d84e8696c2ead0d8f5bbea2fc8032a7`. The published v1.6.0 docs and schemas match their tagged bytes. The new runtime request operations and portable catalog format are documented in the v1.7.0 candidate.

On Windows, `qualify.py` passed with a locally built CLI. It imported one mapped fixture biography and reported one unresolved source identity. The accepted revision was 3. A fresh transfer replay retained that revision. The converter reported a conflicting crosswalk, and the catalog rejected a stale edit and conflicting source identity without changing the accepted record. The CLI read back two facts, two sources, their literal text, distinct authorities, date precision, and evidence links. The existing speaker name and alias were preserved. A new workspace restored the same biography after the fixture export had been removed.

The SQLite and PostgreSQL 18.3 tests exercised v14 catalog migration, replay and conflicts, and portable restore. Serialized v1.6.0 snapshots retained pending and accepted hosted extractions. The Windows processing qualification covered retained and queued plans from v1.5 and v1.6 and passed a cancellation and restart fixture. The frontend suite passed 117 tests. The installed desktop journey includes reading the saved biography after a clean restore. Its package results are tracked on the pull request.

`npm run check` passed 32 schemas, 29 contracts, and 37 validated examples. `npm test` passed 227 tests. The full Go suite passed on Windows. After local review, the focused catalog tests also passed with versions 1–4 rejecting biography rows and proofs before migration. The public and offline documentation builds each rendered and checked 409 pages.

The transfer used generated data, a local SQLite workspace, and filesystem storage. It made no model or search calls. The production Facet export and live S4 archive and backup were left alone.
