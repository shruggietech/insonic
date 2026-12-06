# CLI invocation and results

Run `insonic --help` for the installed command inventory. Every command and group accepts `-h`, `--help` and `help COMMAND`. A group without an operation displays its commands. Help succeeds before workspace discovery, input-file reading, credential input, provider access, runtime startup or mutation. `--version` is an alias for `version`.

```text
insonic help media import
insonic settings set --help
insonic models speaker list -h
```

## Everyday library use

1. In PowerShell, set the path of your existing library and import a managed copy. This example saves the recording and its metadata without starting speech processing. Omit `--no-pipeline` when you want a selected import preset to start processing.

   ```powershell
   $library = 'C:\Audio Library'
   insonic --workspace $library media import 'C:\Incoming\interview.wav' --copy --no-pipeline --json
   ```

2. Use the `work_id` returned by import. Read the per-file results for the media UUID and the original occurrence UUID. If a wait times out, check the same work ID or wait again. Use `work retry` on interrupted or failed work that supports retry.

   ```powershell
   insonic --workspace $library work wait WORK_UUID --timeout-ms 120000 --json
   insonic --workspace $library work results WORK_UUID --json
   ```

3. Search transcript wording. Use `speakers list` to obtain a known speaker UUID when you want to narrow the search. Search results contain the media identity and source time. Open the recording at that time in the desktop app, or use the corresponding source details in the CLI.

   ```powershell
   insonic --workspace $library search 'sample phrase' --json
   insonic --workspace $library speakers list --json
   insonic --workspace $library search 'sample phrase' --speaker SPEAKER_UUID --json
   ```

4. List the original filenames recorded for the media. Use the occurrence UUID returned for the desired filename and choose a fresh output file with an existing parent directory.

   ```powershell
   insonic --workspace $library media originals MEDIA_UUID --json
   insonic --workspace $library media export-original OCCURRENCE_UUID 'C:\Exports\interview.wav' --json
   ```

For [subtitle export](subtitles.md#shared-cli-operations), save the format and a fresh absolute destination in `export.json` and run `insonic --workspace $library recordings export MEDIA_UUID --input export.json`.

```json
{"format":"srt","destination":"C:\\Exports\\interview.srt"}
```

For a question with playable source references, use [grounded answers](answers.md).

To read a speaker's saved background and sources, run `insonic --workspace $library speakers biography SPEAKER_UUID --json`. See [saved biographies](speakers.md#saved-biographies) for import and paging.

## Arguments and JSON files

Global `--workspace DIRECTORY`, `--request-id UUID` and `--json` options can appear before or after command options. Scalar options appear once. Value options accept either `--name VALUE` or `--name=VALUE`; Boolean switches take no value. A value is consumed as a whole token, including a value beginning with `--`. Repeatable `--known-speaker` import selectors and roster `--speaker` selectors retain every occurrence. Contextual help lists each command's accepted options, required operands, enums, ranges, defaults and repeatability.

`--` ends option and help recognition. Following filenames or text remain literal data. For example, `insonic search -- --json` searches for the text `--json`, and `insonic catalog export -- --help` writes the explicitly selected filename `--help`. Help flags that precede the terminator resolve before effects.

`--input FILE` reads a complete JSON file. Contextual help prints an illustrative JSON-file template and its applicable packaged input contract, including optional fields and conditions. Replace illustrative UUIDs, revisions, paths and model selections with current values. Input files do not contain an IPC request envelope. Model register/acquire/download commands accept an immutable model-manifest file as their operand. Their contextual help also prints that complete positional contract, as do `media tools` and `processing tools`. Structured definitions and model manifests retain their own documented contracts.

```text
insonic --workspace LIBRARY settings show --json
insonic --workspace LIBRARY settings set --input settings.json --json
insonic --workspace LIBRARY models list --speaker SPEAKER_UUID --limit 100 --json
insonic --workspace LIBRARY work wait WORK_UUID --timeout-ms 30000 --json
```

`models base` aliases the base-model commands; `models download` and `models base download` alias acquisition. `models list --speaker UUID` uses the same speaker-model listing as `models speaker list --input FILE`. Omit the JSON `after_id` field for its initial page; reuse the returned `next_id` for speaker-model continuation. `search` constructs a normalized `query run` input; `query native` constructs a native `query run` input using `--dialect`, `--file` and optional `--parameters` files.

Catalog migration/export/restore and portable backup operations are advanced maintenance commands. Mutating maintenance requires exclusive workspace ownership. `runtime serve` is the internal noninteractive owner normally launched by clients; contextual help keeps its syntax available.

A cold runtime that encounters an unsupported catalog schema returns `incompatible_version`, reason `catalog_schema_incompatible` and exit 3, consistently with explicit catalog maintenance. Use a compatible executable or restore a verified pre-upgrade backup into a separate library. Refusal preserves accepted records and the schema marker; it does not downgrade the catalog.

## Optional first-run setup

`setup location [PATH]` previews an editable location without creating it. `setup draft show` and `setup draft save --input FILE` read/save the private pre-workspace draft, including its expected revision, chosen path and normalized backend plan. `setup provision` explicitly creates the saved fresh-library selection through the existing protected bootstrap channel; it accepts `--secret-input` and `--credential-backend native|vault|session`. Backend selection precedes provisioning; existing libraries retain their selected profiles.

After selecting a workspace, `setup show`, `setup save --input FILE` and `setup readiness` read progress, save typed journey metadata and request current task checks. `settings setup` aliases the readback/reopening operation. Journey saves do not enqueue downloads, create pipelines or import media. Copy the returned state and current stage observation proofs, save with the observed revision and retain the same immutable input/request UUID to reconcile an unknown response. Changed input or a stale revision conflicts without overwriting newer choices. See [first-run setup](setup.md) for the complete five-stage journey and executable local-default procedure. All setup commands are noninteractive and support the normal result envelopes.

## Local worker and model setup

The shared `workers catalog|inspect|plan|setup`, `models defaults|prepare` and `processing readiness` operations accept the contextual JSON templates. Setup and acquisition use normal durable work. See [local processing setup](processing-setup.md) for the complete preview, election, wait, model and pipeline procedure.

## Human results and work progress

Commands without `--json` print readable named fields, empty states, warnings and supported next commands. Human results preserve exact numeric tokens but are a display, rather than an automation contract: at most 128 lines, 64 items per collection, six levels of detail and 512 UTF-8 bytes per displayed value. Use JSON and the applicable paging operation for complete detail. Terminal controls in values are replaced with spaces.

Document and media capture metadata/facts/dates pages display readable UTF-8 text instead of base64. A byte page can start or end inside a character; human output identifies those incomplete boundary bytes and displays the complete UTF-8 interior. JSON retains every exact base64 byte and the original offsets, digest/revision and continuation authority. Binary pages and omitted document detail identify the JSON/page retrieval route. Materialized paths include publication and lease identities with release/renew commands. Registration and startup describe configured resources; they do not establish provider authentication or acoustic inference readiness.

`work wait` shows changed durable state, stage and available item/file counts on an interactive human terminal. It does not invent percentages. Redirected human output and JSON contain only the final or last observed result. One caller-selected budget covers runtime readiness and polling. Its expiry returns `unavailable` with `wait_timeout`; cancellation returns `wait_interrupted`. Neither result establishes the current durable work state or cancels the work. Without a successful observation the state remains unknown. Inspect, wait or cancel the same work ID. Independently observed startup failures retain their actual reason. Interrupted or failed work exposes its retry route.

Accepted media with unresolved date observations remains useful and successful unless an item actually failed. Human results identify the affected item/media, date state and inspection/correction commands. Date-only precision is not itself an error. Large results identify result paging instead of claiming omitted items have no warnings.

## Diagnostics

Global `--verbose` adds request/workspace identifiers. `--debug` also adds generated terminal progress detail and defaults elected logs to debug severity. `--quiet` suppresses informational human results and progress while retaining warnings/errors. Quiet cannot combine with verbose/debug. All three preserve JSON envelopes and exit meanings.

`--log-file FILE` explicitly elects a private JSONL diagnostic file; its directory must exist. `--log-level error|warn|info|debug` selects severity, with info as the normal default. The log retains timestamps, request/workspace UUIDs, operation, generated code/reason, work state and elapsed time. It excludes arguments, input documents, credential values, protected stdin, prompts, endpoints, environment values and arbitrary tool/provider output.

Each data file is bounded to 1 MiB, with at most two predecessors (`FILE.1` and `FILE.2`). A private empty `FILE.lock` coordinates ownership; concurrent commands must elect separate files. Files use current-user Windows ACLs or Unix mode 0600. Windows creates already current-user-owned files in ordinary inherited-Modify directories without requesting ownership-changing access. Existing foreign-owned files, reparse points and replaced file identities are refused. Opening failures distinguish directory/file creation, path inspection, private-file access, lock access and an already active writer. Opening or securing an elected log fails before command effects; later logging/output delivery failures return a nonzero status and do not undo accepted work. No log is required when logging was not elected.

Hidden runtime startup reports readiness or a fixed classified failure through a bounded 4096-byte internal channel, with a shared ten-second startup deadline. Early child exit and malformed reports fail promptly. Profile/control-directory, ownership, endpoint, credential bootstrap and application/catalog failures give supported corrections without repeating protected input. A competing cold client joins the live owner; the detached owner survives its launching client and retains existing idle/work lifetime.

A missed readiness probe does not authorize replacing a runtime whose workspace owner lock is held. Clients continue observing that owner within the same startup deadline and start a replacement only after authority becomes free. A genuine launch or bootstrap failure retains its existing classified result.

The selected wait deadline remains authoritative when an IPC read expires before the context timer publishes its cancellation notification. Such expiry reports `wait_timeout` and retains the last observed state; explicit caller cancellation remains `wait_interrupted`, and independently observed startup failures retain their actual cause.

## Machine output

Rejected input carries a stable generated `reason` such as `json_syntax`, `json_duplicate_key`, `input_required`, `input_type`, `input_enum`, `input_range`, `input_length` or `input_version`. Optional `validation` metadata contains the known field `pointer`, a one-based byte `offset` where available, the expected JSON type, or a named constraint and exact integer bound. Dynamic object keys and array positions appear as `*`; submitted values are never repeated. Syntax positions count bytes, string length constraints count Unicode code points, and `maxBytes` constraints explicitly count UTF-8 bytes. Use the same command's `--help` for accepted shapes and enum choices.

Missing workspaces identify initialization or `--workspace` recovery. Export errors distinguish an existing destination, missing parent, directory operand, denied access, exhausted space and other write failures. Existing-file refusal never authorizes overwriting it; select a new path. A genuine stale revision remains a separate conflict. Failed operations omit unestablished results, while explicitly observed partial results and valid false/zero values remain available.

Every `--json` result uses the current `runtime-response` envelope. Help and version have structured results; local initialization, configuration and maintenance use the same envelope as live runtime operations. Request IDs correlate responses, and workspace/runtime IDs appear when known. Integers remain JSON integers with their exact decimal value, including signed 64-bit clocks and identifiers above JavaScript's exact Number range. Consumers must use an exact-integer parser for such fields.

| Outcome | Stream | Exit status |
| --- | --- | --- |
| Success | stdout | 0 |
| `invalid_request` | stderr | 2 |
| `incompatible_version` | stderr | 3 |
| `unavailable` | stderr | 4 |
| Other classified failure | stderr | 1 |

A failed wait response retains its last structured `result`, when observed, and its top-level `error`. Inspecting failed work through `show` or `results` succeeds as an inspection operation; the work's own state and error remain in the result. A wait timeout reports `unavailable` without changing or asserting durable state. Encoding or writing output must succeed before a command reports success.

## Dates, credentials and durable failures

An entered recording timestamp containing `Z` or a numeric offset determines its instant when the timezone policy was omitted or `local`. Admission captures the local zone for unqualified wall times and preserves that implicit provenance through replay. An explicitly selected timezone still checks agreement with an entered offset. Date-only precision, unresolved folds/gaps and original literals remain inspectable; no midnight or offset is invented for an unknown time.

Vault add/replace/delete/unlock/load commands use bounded JSON on protected stdin. Deletion requires a passphrase consistently with a stopped, locked or unlocked runtime. Native/session deletion needs no stdin. See [credential commands](secrets.md) for protected input and credential-value forms.

Durable work retains generated classified causes across reload, result paging and snapshot restore. Conflicts, unavailable dependencies, checksum mismatches, input limits, acquisition deadlines and cancellation remain distinguishable. Per-item errors remain in item results; heterogeneous failed causes use `mixed_item_failure`. Historical generic `operation_failed` records keep their original meaning and receipts. No raw provider body or child output becomes a durable error message.

`transcript import --manifest FILE` accepts per-item transcript sources and recording targets. The whole command rejects media items and audio-replacement policies before queueing work. Use `media import` for canonical-audio replacement.

Remote transcript deadlines report `acquisition_timeout`; declared and streamed transcript byte ceilings report `input_limit`. Durable item notices retain the elected bound and the corrective `--transcript-timeout-ms` or `--transcript-max-bytes` option, including their manifest field names. Read those notices in failed wait results or through `work show` and `work results`; their literal option names remain intact in human output. Explicit cancellation and invalid transcript content retain separate causes. Failed transcript replacement preserves the accepted current document.

The current reader supports persisted insonic 1.0.0 documents alongside the current document version. Existing workspace/profile identities, revisions, accepted document/model bytes and hashes remain intact. New transport envelopes and package identities use the current release version. A new portable backup uses the current envelope while retaining its historical source profiles, immutable model documents and proofs. Older product versions are not promised to understand newly classified causes or current response shapes.

Importing a supported historical tools file with `media tools FILE` or `processing tools FILE` creates a current-version setting while preserving the source file and executable integrity pins. Direct `settings set` payloads use the current input contract.

A supported historical media-import manifest is normalized in the request copy after admission; the source file remains unchanged. Model register/acquire retains an immutable historical manifest's declared version and content digest, using its packaged historical schema inside the current request envelope.

## Backend and service setup commands

`workspace plan --input FILE` constructs a complete nonsecret plan without a workspace. `workspace preflight DIRECTORY --input FILE [--secret-input]` reports bounded readiness without provisioning. `workspace provision DIRECTORY --input FILE [--credential-backend native|vault|session] [--secret-input]` explicitly initializes a fresh target. Contextual help includes the complete backend-plan schema. Protected input comes from stdin, never command-line values. Save the generated configuration and reuse it with the same credential backend for retry reconciliation. Completed retries verify the retained receipt and persisted credential selection.

`query services [--input FILE]` inventories and probes candidate Ollama metadata without adopting routes or loading models. `query assistance-test --input FILE` elects a synthetic task for the exact saved settings_revision and may load the model. Existing `query assistance-show`, `query assistance-set` and `query assist` support both insonic-http and native ollama adapters. `--json` returns the shared versioned envelopes.

Contextual help gives each command/group a task purpose and each accepted option its meaning, default, conditions and repeatability. Uppercase example tokens name current library identities, revisions or owned file/directory selections. Relative paths resolve from the invoking working directory; `setup location` requires an absolute path. Read templates into files, replace their documented identities and elected fixture selections, and preserve the same request UUID and immutable input when reconciling an unknown mutation outcome. An accepted `work_id` is durable acceptance; `work wait WORK_UUID` reports completion.

Work-result paging uses `--after-ordinal` with the returned numeric ordinal. Media/work/base-model lists use `--after` UUID cursors; search uses its opaque `next_cursor` with unchanged text and filters. Recording mappings use the returned mapping row UUID as JSON `after_id`. Backup create/show/verify/restore take a directory; release also accepts its backup UUID. Backup show reads the manifest alone; create/verify/restore/release require exclusive library ownership. Model alias/source removal requires a positive current revision.

## Inspect coverage and repair a transcript

`recordings coverage MEDIA_UUID [--input FILE]` reads existing evidence to report per-track selected audio, observed speech, explicit no-speech, unknown activity and bounded suspicious regions. `recordings repair MEDIA_UUID --input FILE` creates durable bounded repair work. Follow its returned work ID with `work wait` or `work show`. Automatic selection and explicit native sample ranges share the same frozen evidence and acceptance rules. See [coverage and repair elections](pipelines.md#transcript-coverage-and-bounded-repair) for executable input examples, denominators and retry budgets.

## Evidence/context preparation and citation validation

`answers prepare --input question.json` collects bounded source-linked evidence and extractive context. `answers show PACKAGE_UUID` inspects a retained package; `answers export PACKAGE_UUID --json` returns its complete versioned response for redirection. `answers validate --input answer.json` checks current-source citation authority without synthesizing an answer. Human output puts partial/insufficient state, freshness, graph lag, context omissions and continuation before detail. Cancellation returns a non-success error with the available observation. See [complete contracts, limits and examples](answers.md).

`answers request --input answer-request.json` admits durable synthesis through the elected provider or saved pipeline. Use `work wait/show/results/cancel` with its work ID and `answers show/export` with the accepted answer ID. `answers retry WORK_UUID` creates a linked attempt with the frozen election and preserves prior history. Human views report route, model, evidence families, budgets, uncertainty and source freshness. [Explore → Ask](desktop.md#everyday-library-use) uses the same answer work and opens cited passages in the desktop player.

## Contextual speaker discovery and resolution

`insonic speakers discover RECORDING_ID --input discovery.json` starts durable structured extraction using the selected enabled assistance provider. `insonic speakers hypotheses RECORDING_ID` shows current coverage and identity outcomes; `--json` includes hypotheses, source references, alternatives and reasons. `insonic speakers resolve RECORDING_ID --input resolution.json` recomputes current evidence with an expected aggregate revision and optional thresholds. Discovery uses ordinary `work show`, `work wait`, `work cancel` and `work retry` lifecycle commands. The Library recording view can start discovery using the saved assistance settings. Use the CLI to configure a run, inspect the complete hypotheses or resolve them. See [speaker discovery](speakers.md#contextual-speaker-discovery) for inputs, limits and outcome meanings.

Use `speakers biography-policy` to read the default mode or configure it with `--input`. Add a recording UUID to read or set its mode override. `speakers biography-plan --input FILE` shows the selected people and request budget without sending requests. `speakers biography-research --input FILE` submits the selected work. Use `work show` to read research results and `work retry` for unfinished people under the same budget. See [speaker biography controls](speakers.md#optional-public-source-research).
