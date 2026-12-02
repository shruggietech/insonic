# Archive transfer entry points

1. Submit `media import --manifest FILE --request-id UUID`. Each media item may carry `source_filename`, `source_sha256` and `source_size_bytes`. Source identity is checked on the staged copy before media acceptance. `source_filename` records only the original basename. A repeat uses the same input and request ID. Use `work results` pages for terminal per-item receipts.
2. Resolve accepted speaker mappings through the normal recording and speaker commands. Use `evidence import MEDIA_ID --input FILE --request-id UUID` for accepted assertions. Bind the observed recording revision, document digest, source assertion IDs and native cue IDs. Use the current extraction revision for an explicitly elected replacement.
3. Keep the private source map and raw evidence as verified available artifacts. Export the exact original through its occurrence ID, and verify the self-contained backup before relying on the independent restore.

An explicitly elected larger transcript byte limit applies to local inputs and the existing document validator. Network acquisition retains its bounded 16 MiB maximum.
