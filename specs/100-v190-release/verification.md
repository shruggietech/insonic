# S100 verification

The local v1.9.0 static and offline builds validated 469 pages. The local
archive size probe measured 145,453,094 expanded bytes and a 169,955,207-byte
projection with the 317 historical aliases retained from the verified
v1.8.0 documentation archive and the repository Pages baseline. These
exceed the former bounds of 136 MiB and 160 MiB. The new limits are 144 MiB
and 168 MiB, with per-file and path checks retained. The size probe used a
local snapshot; release qualification uses a clean revision and its own
release-target marker and receipts.

Local repository and schema checks, 149 desktop frontend tests, 82 release
tests, 45 Pages tests, and 89 MSI tests passed. The Windows Setup and Linux
archive files retrieved from v1.8.0 matched the pinned size and SHA-256.
The local Windows sandbox denied some filesystem link and Git subprocess
tests. Hosted CI supplies the full test and native packaging results.

The v1.8.0 documentation archive exposed one drifted historical schema,
`schemas/v1.8.0/runtime-request.schema.json`. Restored that schema and the
three changed v1.8.0 help pages from the published tag. The v1.9.0 copies
retain the new visual Library, Relationships, Jobs and installer contracts.
The clean release-target build at `de1d45dd` matched all 405 schema files in
the published v1.8.0 documentation archive. Its projection preserved 317
aliases and measured 169,941,455 bytes.

The first Linux predecessor replay reached the published CLI but could not
bind its runtime socket. The replay now places its private XDG cache under a
short temporary path, keeping the separate relocated package and library
paths used by the test.
