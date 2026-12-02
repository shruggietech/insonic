# S080 verification

## Windows development build

- The provider-backed proving batch exported the exact legacy AMR bytes and retained all named copies. A second recording retained its exact current cues, accepted assertions and speaker mappings. The native lease decoded playback bytes at an imported cue's source timestamp.
- The elected object route authenticated using the Insonic environment pair. Unsigned reads of a generated probe object were denied for both supported addressing forms.
- The local data checks include source-identity mismatch, named occurrence replay, stale evidence revisions, invalid cue references, and a larger exact Cue JSON document. The 32 MiB document bound is separate from the existing child-process output and HTTP acquisition bounds.
- A single-track float WAV rejected during bulk admission imported in an isolated Windows library after packet-copy support was added. The exact original export, playback sample hash, accepted cue fields and source clock matched. A generated 48 kHz fixture checked packet hashes and timestamps.
- Two failed multipart journals still had byte-verified staging files while the provider reported the upload and exact object absent. The signed TLS fixture now checks exact request bytes and checksums across a transient retry, one replacement upload under the same key, cancellation, and preservation of an uncertain completion journal.
- After a controlled writer restart, ordinary imports recovered both diagnosed provider failures and preserved their accepted evidence. The live preset installed and reread both pinned local speech models and verified both workers' CUDA prerequisites. The readiness fixture checks the distinction between initialized S3 configuration and observed storage access without adding a network probe.
- Live migration exposed a paged assertion receipt and a SQLite writer conflict during answer retrieval. The paged receipt regression checks all source assertion IDs across three result pages. The SQLite regression checks that a candidate read sees the last committed revision while another transaction holds the writer, then sees the new revision after commit. The local two-family request reached synthesis on its first work generation with the read fix.

## Generated dialogue

The 145-second generated noisy dialogue exercised CUDA recognition and diarization through five windows. A precommit executable saved the four remaining windows on retry, then failed before launching Cueson. Binary inspection confirmed that it passed a 32 MiB capture limit to the subtitle subprocess launcher, which accepts up to 16 MiB. The qualified Windows package keeps this subprocess limit at 16 MiB and accepts stored local Cueson documents up to 32 MiB.

The portable Windows CLI package from CI run `46495945312` repeated the interrupted generated case. Cancellation committed one window. The first retry kept that checkpoint and its digest, processed exactly the four missing windows, accepted a transcript and exported a 2,550-byte SRT. The run used a fresh verified original with identical audio samples and the same pinned local workers and models.

Word error rate was 6.58 percent in Insonic and 4.61 percent in the direct tuned recognition baseline. All ten measured name, number and place anchors survived. Both versions included the phrase spanning a window boundary once. Timed labels covered all 16 generated turns. Ten window-local labels remained for two recurring voices. Recognition and diarization consumed about 137 and 105 seconds of stage wall time respectively. The direct batched recognition baseline took about seven seconds.

One elected hosted text request consumed only the generated reference cues. Five accepted assertions resolved to the expected cue identities and timestamps. The generated hosted test is independent of the private transferred corpus.

## Archive-sized graph fixture

The frozen inventory exposed an internal graph size limit. A generated Windows SQLite and LadybugDB test rebuilt a 155,874,059-byte graph with 192,000 nodes and 285,000 links. The 128 MiB database buffer exhausted during insertion. With a 512 MiB buffer, the rebuild committed in about four and a half minutes, followed by about two minutes for paged readback and exact checkpoint verification.

The graph maintenance commands have their own deadline. Ordinary phrase search reads current catalog records and keeps its cue IDs, playback clocks, speaker filters and pagination independently of graph publication. The catalog read, corpus build and evaluator took 11.13 seconds on a disposable test catalog with 1.55 GB of replicated transcript documents. This timing excludes CLI startup and transport. These scale tests are separate from the full live and recovered archive.

## Small recovery rehearsal

A self-contained Windows bundle with 33 managed artifacts restored using the exact Ubuntu CLI from the same CI run. The restore process saw the selected bundle read-only and had no Windows drive mounts, Windows interop or network access. `backup verify` reported `dependency: none`. The restored graph rebuilt, a phrase resolved at its expected source clock, and both original exports matched their verified byte lengths and SHA-256 digests. A separate Windows restore from this bundle also resolved both stored answer citations and decoded both cited passages. These are sample recovery checks.

## Live adoption ledger

The read-only Recordings inventory contains 3,081 source records and 4,436 source occurrences. Ordinary admission verified 3,036 originals with 4,350 occurrences, including two previously pending recordings and their five occurrences after recovery. Another 45 verified exact originals with 86 occurrences are linked as source evidence with an explicit playback limitation. These are 34 proprietary voice files, three corrupt AMR streams, four AAC streams with a corrupt opening frame, and four WAV headers with no audio chunk. Existing verified derivatives and original timing observations remain together in the source evidence.

The other read-only inventory contains 118 source records. All 118 verified originals have native occurrences with linked metadata. The imported 20,826 accepted claims and 405 speaker mappings reconcile to current cue and source identities. Transfer verification compared the retained identities, literal text, timestamps and links. Two original-format evidence archives are attached through native managed publications.

The reconciled ledger accounts for all 3,199 source records and 4,554 occurrences across the two inventories. It contains 3,154 native recordings with 4,468 occurrences and 45 original-only records with 86 occurrences. No transfer record remains pending.

The exact Windows CLI listed and exported two distinct live originals with matching lengths and SHA-256 values. Phrase and named-speaker lookup resolved the expected current cue at 40 milliseconds. The live qualification built a graph with 214,248 nodes and 292,890 links. Its first final refresh returned `operation_failed` with a saved pending event, which replayed successfully in a private copy with the same LadybugDB library. Publishing the saved update advanced the live checkpoint. The attached transfer-ledger artifact added a second update, which completed on a subsequent publish. Live status then reported an available graph with zero pending events.

The saved local preset produced a complete live answer on its first work generation. Its two supported quotations resolved against the current cues of two independent originals, and both cited times decoded through the packaged playback path. The portable transfer ledger was published as managed evidence and its bytes independently read back from the elected object store.

## Provider and fault fixtures

The S4 provider probe verified conditional server-side copy, exact destination
readback, rejection of unauthorized reads, and rejection of changed source
identity or repeated destination creation. The native cloud commands then
created and replayed a self-contained bundle for a generated 79,638-byte
artifact. After the synthetic source was retired, a fresh S4 and local SQLite
workspace verified the bundle, restored it into a separate prefix, and read the
original SHA-256 and length back. The isolated Linux package also verified and
restored the generated S4 object.

An HTTP fault fixture interrupts the body after sending successful response
headers. The backup worker retries the object, verifies its full length and
SHA-256, and keeps one conditional copy. Exhaustion, cancellation, missing
objects, authorization errors, checksum errors, size errors and precondition
failures exercise terminal behavior.

The shared-SQLite restore fixture holds the catalog writer while the old
transfer lease reaches its original expiry. It verifies that a second
connection cannot acquire the writer during the import and that the
transaction extends the original fence or hands it to the activation
generation. Caller cancellation rolls the selected catalog back.

A native fixture provisions an empty LadybugDB index, restores a portable
catalog, and runs the ordinary graph rebuild. The rebuilt index retains the
restored workspace owner and exposes the accepted speaker after reopening.
Separate fixtures reject mismatched provenance and graphs with existing data.

## Full S4 backup and isolated recovery

The first two full backup attempts returned a generic unavailable result
after 6,089 and 9,018 unique payloads had appeared in S4. Their visible object
lengths matched the frozen manifest and the next eight source objects
answered signed metadata requests in each case. The Windows candidate with
object retries resumed the same URI and request ID, verified 9,548 unique
payloads totaling 477,102,941,145 bytes, and committed the manifest. The
portable catalog snapshot was 2,176,131,734 bytes.

The matching provider held the backup and a separate recovery prefix. A
filesystem-isolated Linux candidate verified the manifest, catalog, byte
length and full SHA-256 of all 9,552 restored publications. The recovered
publications totaled 477,134,347,573 bytes. Bundle verification was performed
as part of the native full restore. The small provider fixture separately
exercised the standalone verification command.

The earlier restore made all expected objects visible and returned
unavailable before activating the catalog. With the SQLite fence handoff,
the import held one writer beyond the preceding lease expiry, then activated
a 2,226,647,040-byte SQLite catalog. A read-only observer recorded 759 samples
with zero SQLite errors. The restored transfer ledger matched the committed
ledger and reconciled all native and original-only records, accepted claims,
speaker mappings and both evidence archives with the legacy Windows folders
outside the recovery process's filesystem view.

The ordinary graph rebuild first reported an owner mismatch on the empty
index created during provisioning. The guarded handoff opened that same file
under the recovered identity and queued the rebuild. The first full
publication then exceeded the native 512 MiB pool while inserting the
188,845th node. An isolated derivative of the same graph committed the
214,247-node, 292,890-link change with a 1 GiB pool. The accepted catalog and
full restore receipt supported subsequent graph and daily-use checks.

A monitored Linux replay recorded a native interruption during a 137 ms
statement. The workspace's graph lease still had 2.8 seconds remaining, the
application had issued no native interrupt, and the wall clock stepped
backward during the statement. The embedded adapter now bounds each
statement with an elapsed-time deadline and the existing native interrupt.
The native fixture exercises an earlier caller deadline and a successful
next statement on the same connection.

The exact Linux product package from CI run `46680821230` resumed the
activated recovery in its original isolated workspace. The ordinary graph
publish advanced the checkpoint from 3719 to 3727. A subsequent publish
drained the final saved event and reached checkpoint 3728. The rebuilt index
reported available and fresh with zero pending events. The verified media
stayed in the dedicated S4 recovery prefix.

The same package exported two independent originals with the expected
lengths and SHA-256 digests. Phrase and named-speaker lookup returned the
current cue. The preserved local answer matched its live receipt, both
quotations validated against recovered cues, and both cited passages played
through verified retrieval leases. The verified Windows and Linux CLI
packages contained 1,682 and 1,445 files respectively. The private operator
guide and recovery diagram identify the local catalog and graph, the working
and backup locations, credential setup, and the recovery receipt.

## Second review regressions

A 5,877,483-byte generated SRT produced 26,823,277 bytes of Cue JSON in
pinned Cueson. The preceding Windows package returned `output_limit` in its
transcript import job. Pinned Cueson now writes into private scratch. The
native regression accepts every cue and preserves the separate diagnostic
limit. The same local acquisition limit applies to per-item settings and
manifest defaults. The page contract accepts offsets through the document
limit while keeping the existing 64 KiB response page size.

A completed S3 create replay now reads each unique stored object before
releasing capture pins. A signed provider fixture confirmed that a missing
object and same-length corruption each fail verification and retain the
pins. An intact replay rereads both verified objects, releases the pins, and
does not rewrite the bundle.
