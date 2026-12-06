# S086 local transfer and qualification

Use a retained Facet v1.0.0 biography export. The transfer reads that file and never opens the source catalog. Prepare a JSON array of accepted source-to-speaker mappings. Each item contains `source_id`, `speaker_id` and `expected_revision`. Use the exported biography ID and existing Insonic speaker UUID. An expected revision of zero attaches a first biography. Use the observed biography revision to replace its contents. A fresh request carrying the same accepted content returns its current revision.

```text
python specs/086-saved-speaker-biographies/adopt_facet_biographies.py EXPORT MAPPING NEW_OUTPUT_DIRECTORY
python specs/086-saved-speaker-biographies/adopt_facet_biographies.py EXPORT MAPPING NEW_OUTPUT_DIRECTORY --insonic EXECUTABLE --workspace WORKSPACE
```

The first mode writes native import inputs and a transfer report. The second applies the planned inputs through the native CLI. The converter reads the export and crosswalk into memory. The native CLI applies its input limits to each biography independently. Use a fresh output directory for each execution. A nonzero partial result retains accepted independent imports and lists unresolved mappings or CLI failures in `transfer.json`. Source record keys and current speaker UUIDs are the mapping authority. The operator can correct a reported crosswalk and replay safely.

The CLI reads the accepted biography through `insonic speakers biography SPEAKER_ID --json`. In the desktop, select the speaker and open Saved biography. Continue using the observed biography revision if the read returns more facts or sources.

Verify with the generated fixture and a locally built executable. The receipt path must be new with an existing parent.

```text
python specs/086-saved-speaker-biographies/qualify.py EXECUTABLE RECEIPT_JSON
```
