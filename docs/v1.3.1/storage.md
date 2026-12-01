# Installation and storage

## Application and user data

Install executable code in ordinary platform application locations. Never store user media inside the installed application directory or the source checkout. App upgrades replace code and bundled docs while preserving user workspaces and settings. An uninstall removes application code; deletion of user data is a separate explicit choice.

| Platform | GUI and CLI package location | Default user configuration and state | Cache and model downloads |
| --- | --- | --- | --- |
| Windows | Per-user `%LOCALAPPDATA%/Programs/insonic/`; CLI-only can use the same package root | `%APPDATA%/insonic/` for per-user coordination; workspace configuration/catalog live in the chosen library control directory | `%LOCALAPPDATA%/insonic/` for local cache/runtime coordination; models use configured managed storage |
| Linux | Appropriate distro/portable GUI package; user CLI under `~/.local/bin/` with runtime assets under `~/.local/lib/insonic/` | XDG config/data/state directories with `insonic/` children | XDG cache for disposable data; XDG data for durable models |

These locations describe user-space choices, not promised installer registration. Windows ZIP installation changes no PATH entry; the Linux desktop helper writes a launcher. Desktop + CLI includes a usable CLI beside the application; the ZIP helper changes no global PATH entry. System-wide installation is optional; normal local use does not require elevated privileges.

## Three independently selected profiles

A workspace selects an artifact storage profile, catalog profile and graph profile. The default is local filesystem, SQLite and LadybugDB. Generic S3-compliant providers, including user-run filesystem-backed S3 endpoints, PostgreSQL and ArcadeDB are supported alternatives. A local S3 endpoint still uses the S3 adapter; its underlying filesystem is not exposed as a second source of truth.

Profiles contain adapter ID/version, nonsecret options and credential references. Current explicit workspace contracts support the declared backend choices; workspace show and doctor expose configuration and diagnostics. Shared CLI/desktop backend plans, bounded preflight and explicit fresh-workspace provisioning are implemented. [Optional first-run setup](setup.md) guides these operations, saves progress and preserves accepted profiles. Credentials use the [secrets service](security.md). Preserve the selected workspace/profile identity across configuration and the established migration/backup workflow for existing data. Selecting a backend does not require repeated human approval for normal writes.

| Role | Default | Fully supported alternative | Required behavior |
| --- | --- | --- | --- |
| Artifact storage | Local filesystem | Generic S3 API, local or remote | Immutable publish, stat/ranged read, materialization, verification, retention, export and recovery |
| Operational catalog | SQLite | PostgreSQL | All logical records, jobs, settings, metadata, associations, revisions, leases, outbox, migrations and backup/restore |
| Graph projection | LadybugDB | ArcadeDB | Projection/rebuild, evidence queries, saved graph views, native dialect queries and recovery |

No backend is silently substituted after failure. The local defaults need no server administration. Remote alternatives require the user's configured service and credentials; their installation/deployment guidance is separate from normal desktop installation.

## Catalog operation and transfer

The shared catalog provides revision-checked settings and immutable typed metadata/date records, scoped speaker/corpus/training/model relationships, exact current speaker profiles, durable work/attempts, expiring workspace ownership and ordered graph events. Processing, elected training and matching publish through fenced acceptance; graph records project current catalog authority. SQL and connection details stay inside the adapter. Audit instants retain ISO text and exact signed nanoseconds; reports/options use lossless JSON alongside typed relationship columns.

SQLite opens the selected local file with foreign keys on every connection, immediate writer transactions, WAL and full synchronization. PostgreSQL uses a dedicated schema, short workspace-row ownership transactions and server time sampled after locking. Both accept operation IDs and intent digests atomically with revisions and receipts; retrying the same intent reconciles an unknown acceptance outcome. An obsolete attempt cannot renew or publish after expiry, cancellation or takeover. Outbox consumers receive only the next unacknowledged target event and acknowledge under current fenced ownership.

`catalog show --json` reports selected catalog identity, schema and revision. `catalog export <file>` writes a consistent versioned logical snapshot into a new private file; it refuses to overwrite existing output. `catalog restore <file>` accepts an empty catalog with the same workspace identity, verifies the snapshot digest and relational constraints, restores in one transaction and expires imported claims. Preserve the original workspace configuration/identity while selecting an empty destination catalog. Export does not copy artifact bytes or switch configured profiles. Restore and explicit migration require the local owner to be stopped; an idle owner exits automatically.

`jobs history <job-id> [after-generation] --json` returns up to 128 attempts and a nullable `next_generation` cursor. Pass that cursor as `after-generation` to read the next page. `--request-id <UUID>` lets clients retry a start, cancel or retry operation after a lost response with the same identity and intent. Artifact bytes remain in their configured store.

File restore validates the input stream through a private disposable spool and decodes those validated bytes. Export and restore share the same supported representation without a fixed file-size cap; decoded records and transaction resources scale with catalog size. Restored graph checkpoints require the matching acknowledgement receipt, intent digest, event identity and ordered accepted outcome. When selecting a different catalog location, advance its profile revision or select a new profile ID so the imported immutable configuration history stays intact.

An optional profile `expected_backend_version` constrains the selected catalog's actual engine version. Use an exact dotted version or comma-separated comparisons such as `>=18,<19` (up to eight comparisons). The constraint is preserved in immutable profile revisions and snapshots; an incompatible engine prevents startup.

For PostgreSQL, configure host, port, database, dedicated schema, TLS mode and optional CA/credential reference in the catalog profile. `verify-full` verifies certificate and hostname; `local` accepts literal loopback addresses, localhost pinned to 127.0.0.1, or a Linux Unix socket. `insecure` explicitly elects remote plaintext. A remote host formerly labeled local now receives a correction; configuration is never silently rewritten. `catalog migrate` provisions the selected schema using migration authority. Runtime opening of an existing schema needs ordinary catalog data permissions, not schema-creation rights. No PostgreSQL environment connection defaults or pgpass routing override the selected profile, and no backend is silently substituted.

The runtime resolves PostgreSQL credentials through an injected provider or the explicitly selected `INSONIC_SESSION_CREDENTIALS` transient mapping of credential IDs to username/password objects. Resolved values stay in memory and never enter snapshots, jobs, receipts or diagnostics. Persistent native/encrypted credential storage remains a separate secrets-service implementation. A missing configured credential returns unavailable rather than falling back to plaintext persistence or a different catalog.

## Workspace and artifact layout

A workspace has a stable identity and a user-selected local control directory. First run suggests a location and estimates capacity. Several workspaces can share downloaded base models while keeping media, speaker models and catalogs logically separate. A remote artifact store or catalog does not eliminate local scratch, decoding materializations or the control directory.

The optional nonsecret `credential_namespace_id` identifies this control directory's credential store and defaults to the workspace ID. Portable restore preserves the destination's effective credential namespace while adopting the source catalog identity, so its configured native/vault credentials remain usable after restart. Credential values and their encrypted store remain local and are not copied into the bundle.

| Local workspace path | Authority and retention |
| --- | --- |
| `.insonic/workspace.json` | Default control file with the workspace ID and nonsecret backend, profile and schema references |
| `.insonic/catalog.sqlite` | Default location of the SQLite catalog, including transcripts, metadata, recording references and jobs |
| `graph/library.lbug` | Default rebuildable LadybugDB search and relationship data |
| `.insonic/artifacts/` | Default managed object directory when the workspace uses local filesystem storage |
| Selected S3 bucket and prefix | Managed object location when the workspace uses S3 |
| Workspace scratch and cache | Temporary intake, job files and verified local copies of remote objects |
| Export or backup destination | A path you choose when requesting a portable file or backup bundle |

### Where your library data lives

The example below uses S3 for managed files and keeps both database roles on the computer. `workspace show` displays the actual profiles for your library. A filesystem storage profile uses its configured local object directory in place of the bucket.

```text
1. IMPORT
   Incoming recording
      |
      +--> Selected S3 bucket and prefix
      |    Exact original, playback audio and intake reports
      |
      '--> Library directory on your computer
           .insonic/catalog.sqlite   Transcripts, filenames, dates and jobs
           graph/library.lbug        Search and evidence relationships

2. BACK UP                        3. RESTORE
   Catalog + accepted objects         Verified bundle
      |                                  |
      v                                  v
   Self-contained backup             Empty library with its own profiles
   Catalog snapshot + copies         Rebuild search, then check an export
```

The local control directory is required with S3. Temporary decoding and downloaded ranges can consume local space while work runs. Use a local drive for SQLite and choose a backup destination that can hold a copy of all accepted bytes you intend to recover.

Logical artifact records contain a stable ID, SHA-256 digest, byte length and content type observations. Separate location records identify the storage profile and managed key, plus bucket/version ID when applicable. Paths of local cached copies are runtime materializations with leases, not permanent artifact identities. A source audio clip and its model output stay associated with their speaker through catalog IDs even if objects move to another provider. See the [schema](schema.md) and [voice model lifecycle](voice-models.md).

Media intake reuses verified original bytes by SHA-256 and length within the
elected storage profile revision. Each original occurrence retains the
filename, available provenance and intake evidence independently of the
managed key. Self-contained backup includes these retained originals and
their report publications. A managed HTTP(S) source locator remains
portable as provenance when the matching original and canonical audio are
both retained. Restore uses the bundle bytes. A filesystem profile reports
verification in its configured root. If another program synchronizes the
folder, this receipt describes the configured filesystem and its readable
bytes.

Filesystem keys are relative to the managed root. Explicit external file references remain distinguishable from managed copies. Moving a local workspace rebinds its root and validates bytes without rewriting Cueson documents. Reject traversal and ambiguous portable paths. Follow symlinks only under the documented import policy, without allowing archive extraction outside its destination. Arbitrary filenames and provider URLs are never interpolated into a shell command.

## Artifact adapter and S3 guarantees

The CLI uses the shared runtime to store and verify bytes on the local filesystem or a generic S3 provider. `artifacts publish <file> <kind>` stages and hashes a regular local file, records a durable publication attempt and verifies completed bytes before admitting its artifact/location records. `--request-id <UUID>` makes publication retryable. Changed content or kind under that ID conflicts. The response `id` is also the publication ID used by subsequent commands. CLI paths resolve in the calling process before IPC, so spaces and Unicode are supported from any working directory.

`artifacts show <id>` reads catalog status without contacting the store. `artifacts verify <id>` checks current readable bytes. `artifacts reconcile <id>` resumes a pending operation or admits an already completed, verified object after an uncertain response. Pending operations retain a private staged source and multipart upload/part receipts. `artifacts abort <id>` aborts a pending multipart attempt; already admitted artifacts require explicit retirement. Configured operations do not require per-file review. These advanced CLI controls precede dedicated desktop storage controls, which will wrap the same runtime interface.

When a multipart request can be retried, Insonic sends the same part bytes and checksums. If the provider confirms an unfinished upload is gone and completion was never requested, Insonic saves a new upload for the same publication and object key. An uncertain completion keeps its original journal for reconciliation.

`artifacts materialize <id> [max-bytes]` returns a verified private cache path and lease. The default per-file admission bound is 10 GiB; the optional positive byte ceiling explicitly overrides it for that operation. An artifact larger than that elected ceiling returns `output_limit/artifact_materialization_limit`, with guidance to inspect its size and select sufficient `max_bytes`; it does not imply that a child process exceeded an output bound. Publication has no application-wide file-size cap and streams staged bytes. Storage/provider quotas and local disk errors remain operation failures. Materialization and publication claims renew during external work, including recovery reads. Leases last 30 seconds; consumers must run `artifacts lease-renew <id> <lease-id>` while using a cache file and `artifacts lease-release <id> <lease-id>` when finished. Expired or released leases cannot be revived; obtain a new materialization. `artifacts cache-prune <id>` atomically fences expired leases before deleting their cache files, retaining cleanup state until deletion is reconciled.

Publication and inspection responses contain bounded identity/location receipts plus multipart, reference, lease and event counts. Complete operational journals remain in catalog snapshots. Restore binds each journal to its latest publication receipt and validates immutable admission evidence before expiring imported authority. Abort refuses to abandon a pending journal when final bytes already exist; reconcile that publication before retiring its admitted object.

`artifacts retain <id> <reference-id>` pins bytes and `artifacts release-reference <id> <reference-id>` releases that explicit pin. Original media, current metadata, valid current preparation and durable models retain their bytes through structural catalog associations. Superseded computed reports/transcript derivatives/preparation lose obsolete references and enter recoverable retirement. `artifacts retire <id>` requires no retention references or live materialization leases and a one-minute grace period from verified admission. It atomically blocks new references/materializations before deleting the exact recorded object/version. An uncertain deletion remains retiring and can be retried. Artifact and location identities retain immutable admission history in receipts; successful retirement updates both the publication journal and typed location availability in one catalog transaction. A live catalog cannot bypass the retirement barrier through generic record admission.

Artifact lifecycle journals and their receipt relationships are included in catalog snapshots. Catalog schema 2 upgrades schema 1 transactionally while preserving records, revisions and receipts. Validated schema-1 logical snapshots remain accepted. Restore expires publication/materialization authority and preserves pending retirement barriers; it neither copies staged/cache files nor artifact bytes. Pending publication can be reconciled from remote final bytes; resuming an unfinished upload requires its verified private staged input at the original workspace or an explicit matching source retry.

S3 configuration selects endpoint, bucket, prefix, region and addressing style. Remote endpoints require HTTPS with normal certificate validation. Explicit HTTP URLs are supported for localhost and literal loopback/private network addresses. Credential mode resolves an opaque credential ID to an in-memory object containing `access_key`, `secret_key` and optional `session_token`. Anonymous mode sends no credentials. Buckets must already exist. Provider errors are redacted, and profiles, receipts and snapshots contain no credential values. Doctor reports implemented operations and configured capabilities. Remote reachability requires a provider check.

To supply S3 credentials through the environment, set `authentication` to `environment` and provide both `INSONIC_S3_ACCESSKEY` and `INSONIC_S3_SECRETKEY` to the process that launches Insonic. Setting either variable requires a nonempty value for both. With both variables unset, environment mode accepts the existing `AWS_ACCESS_KEY_ID` and `AWS_SECRET_ACCESS_KEY` pair with optional `AWS_SESSION_TOKEN`. The token applies only to the AWS pair. Environment credentials apply only in environment mode. A running Insonic runtime keeps the environment it started with, so launch a fresh runtime after setting or changing these values.

Managed filesystem access is confined to an opened root. Input files are opened atomically without following the final symlink/reparse point, checked through the opened handle for regular-file status and copied from that handle. Unix uses nonblocking no-follow opens so a substituted FIFO cannot stall validation. Generated immutable keys reject traversal and ambiguous portable names. Managed keys include workspace identity and exact storage profile revision so separate catalogs sharing a root or bucket cannot retire each other's objects. Filesystem publication links a fully flushed private stage without replacement, then flushes directory ancestry on Unix or final-file metadata on Windows before admission. Recovery repeats that durability step. Windows uses the documented [file metadata flush](https://learn.microsoft.com/en-us/windows/win32/fileio/file-caching) behavior. Hardware must honor these flush requests; automated checks do not simulate physical power loss.

S3 uses unique publication keys, explicit resumable multipart identity and independent readback SHA-256; ETags are part receipts rather than content identities. The journal records completion intent before PUT or multipart completion. Abort observes uncertain visibility for a bounded interval and keeps an indeterminate completion pending; an absent upload ID alone never proves its bytes were not completed. Exact range headers and returned length are checked. Conditional-create support is reported only where established; the generic S3 baseline uses unique keys. Pinned fixture evidence covers common operations and multipart resume/abort; production authentication and provider-specific visibility/version behavior require that endpoint's qualification.

The artifact adapter contract includes `Capabilities`, `Stat`, `OpenRange`, `PublishImmutable`, `Materialize`, `Verify` and `DeleteUnreferenced`. Publication returns a receipt with storage profile, final key/version, digest, size and verification method. Capabilities declare conditional create, ranged reads, multipart/resume, provider checksum semantics, version IDs and read-after-write behavior. They are probed or qualified for the selected implementation, not inferred from an S3-compatible label.

Amazon S3 documents [conditional writes](https://docs.aws.amazon.com/AmazonS3/latest/userguide/conditional-writes.html) and [strong read-after-write consistency](https://docs.aws.amazon.com/AmazonS3/latest/userguide/Welcome.html#ConsistencyModel); generic providers must establish their own equivalent behavior. Multipart ETags are [not whole-object content hashes](https://docs.aws.amazon.com/AmazonS3/latest/userguide/checking-object-integrity-upload.html). insonic computes its own digest and records provider checksums separately.

For filesystem output, stage on the destination filesystem, hash and flush, then atomically publish without replacing a different object. For S3, complete an upload at an immutable key and verify readable final bytes before committing a catalog reference. Use conditional create when verified; otherwise use a unique attempt key so no existing admitted object is overwritten. Content deduplication is a catalog decision. Where trustworthy end-to-end provider checksums are unavailable, read back and hash the completed object. For a provider with delayed visibility, wait within a bounded policy and leave the publication pending if visibility cannot be proven. Object listings alone never determine whether an artifact exists.

Adapters support streaming and bounded local materialization for tools needing seekable files. Unknown remote results are reconciled by exact key/version and digest. Incomplete multipart uploads retain attempt identity and can be resumed or aborted. Cleanup waits for active leases and a grace period, then atomically claims retirement in the catalog while checking retention references. That claim prevents new reference/materialization admission until retirement is reconciled. Delete only the claimed object key/version/generation; a read-then-delete reference check alone is insufficient. Do not reuse remote keys while an earlier delete can still finish. Filesystem publication/deletion shares the lifecycle lock. Historical provenance retains retired/missing availability, and source media and durable model outputs retain independent identity. Superseded computed reports and preparation are removed through explicit current-result retirement, not retained as hidden alternatives.

## Catalog adapter and PostgreSQL ownership

The catalog contract provides typed reads, transactional `CommitRevision`, immutable evidence admission, job claim/renew/complete, workspace lease acquisition/renewal, outbox claim/acknowledgement, migrations, consistent snapshot export and restore. SQL is confined to each backend implementation. Both backends enforce the [same logical constraints](schema.md), pagination and revision behavior. SQLite enables foreign keys for every connection, uses its transactional writer model and keeps its file on a supported local filesystem. A live SQLite catalog is not placed in S3 or shared as a network object.

PostgreSQL uses a dedicated configured database/schema and least-privilege application role. Setup distinguishes runtime rights from migration/administration rights. Remote TLS verifies the service identity by default; a configured local service can explicitly use its local transport. PostgreSQL documents [certificate/hostname verification](https://www.postgresql.org/docs/current/libpq-ssl.html). Host credentials, passwords and full connection strings with secrets do not enter exports or logs.

Each catalog query includes workspace scope. Transactions use expected revisions to reject lost updates. Workspace-scoped coordinator, migration and projection leases store owner ID, generation and expiry; PostgreSQL uses server time and short row-locking transactions to acquire/renew them. Jobs may use its [queue-oriented `SKIP LOCKED` support](https://www.postgresql.org/docs/current/sql-select.html#SQL-FOR-UPDATE-SHARE), followed by recorded claim generations. Leases are not a database-wide lock. Work outside a transaction must prove its generation again before publication; paused or disconnected workers cannot acknowledge a replacement worker's result.

Transactions never remain open during audio decoding, AI calls or model training. Retry serialization/deadlock failures only around idempotent transactional operations. A lost commit response triggers operation-ID reconciliation. PostgreSQL selection requires the full catalog path, including restoration and failure recovery; it is not considered supported after only a successful connection test.

## Portable backup commands

Use the CLI to back up and recover a library. These maintenance commands take exclusive ownership of the selected library. Finish or cancel active jobs, close the desktop and other clients, and allow the runtime to exit after 30 seconds idle. A conflict indicates that another process still owns the library.

1. Create and verify a self-contained backup. Replace the example paths with your library and a fresh backup directory under an existing private parent. If the library uses S3, the backup process needs its configured access to read the managed files. Retain the same `--request-id UUID` if retrying an uncertain create response.

   ```powershell
   $library = 'C:\Audio Library'
   $backup = 'D:\Library Backups\archive-backup'
   insonic --workspace $library backup create $backup --mode self-contained --json
   insonic --workspace $library backup verify $backup --json
   ```

2. Restore into a fresh location. `workspace init` in this example selects local filesystem storage, SQLite and LadybugDB. The restored bytes come from the bundle. Use [a backend plan](#configure-and-preflight-backends) if you want another storage destination.

   ```powershell
   $restored = 'C:\Restored Audio Library'
   insonic workspace init $restored --json
   insonic --workspace $restored backup restore $backup --json
   ```

3. Rebuild the destination graph and repeat a known phrase lookup and an original export. Use the original occurrence UUID from `media originals` and a new destination file. You can open and play the restored recording in the desktop app.

   ```powershell
   insonic --workspace $restored graph rebuild --json
   insonic --workspace $restored search 'known phrase' --json
   insonic --workspace $restored media originals MEDIA_UUID --json
   insonic --workspace $restored media export-original OCCURRENCE_UUID 'C:\Exports\restored.wav' --json
   ```

Self-contained bundles carry a logical catalog snapshot, exact immutable artifact identities and verified digest-addressed bytes. They retain canonical audio, current embedded Cue JSON, external mappings, intentional rosters, model references and durable trained output lineage. Historical receipts needed to validate provenance remain, while transient inference inputs and superseded derived byte payloads are excluded. This differs from `catalog export`, which copies catalog data only.

### Back up and restore directly through S3

For a library with an S3 storage profile, use `s3://BUCKET/PREFIX` as the backup location. The selected profile supplies the endpoint, signing region and credentials. The bucket and prefix in the URI select where the backup is stored, outside the live library's managed storage prefix. Keep the backup bucket or prefix private and give its configured credentials access to the required objects. An S3 bundle is self-contained.

1. Choose a fresh backup prefix. Save its URI and request UUID together so you can retry with the same values. The command writes the catalog and artifact copies, verifies each copy by reading its full length and SHA-256, and publishes the immutable manifest last. Cloud transfers retry transient interruptions within the affected object. If the manifest already exists when you retry, Insonic rereads every stored copy before reporting success. `backup verify` and `backup show` also verify an S3 bundle's stored bytes and require exclusive workspace ownership.

   ```powershell
   $library = 'C:\Audio Library'
   $backupId = (New-Guid).Guid
   $backup = "s3://private-backup-bucket/library-backups/$backupId"
   insonic --workspace $library --request-id $backupId backup create $backup --mode self-contained --json
   ```

2. [Provision an empty library](#configure-and-preflight-backends) at a fresh local path with SQLite and an S3 storage profile. Choose a new working bucket or prefix separate from both the live and backup prefixes. Its endpoint and region must be able to read the backup URI, and its configured credentials need read access to the backup and write access to the restored working prefix. Run `backup restore` with that library selected. Insonic verifies the restored storage before activating the local catalog. Use the original export and phrase lookup from the preceding procedure to check the restored library.

   ```powershell
   $restored = 'C:\Restored Audio Library'
   insonic --workspace $restored backup restore $backup --json
   ```

Run `backup verify` for a standalone integrity check of the stored bundle.
The restore itself verifies the manifest, catalog, and every copied object.

Keep local space for the catalog, its validation database, the manifest and up to one artifact while a streamed copy is staged. Size that scratch space for the largest artifact in the bundle. Live and backup objects in the same provider account share the risk of account-wide outages or deletion. To release pins from an abandoned S3 capture, run `backup release BACKUP_UUID` with the original request ID.

For an interrupted S3 command, add `--log-level debug --log-file FILE` when
retrying. The private log records the storage stage, classified cause, HTTP
status when available, and the object's sequence number and attempt. The
sequence number applies within the selected backup command.

Use `backup create BACKUP_DIRECTORY --mode reference-only` only when retaining the original artifact store. That bundle records exact object versions and source dependency, and persistent backup-owned references block ordinary cleanup. Provider retention remains independently necessary. `backup release BACKUP_DIRECTORY` releases that backup's catalog pins; it does not imply the original store is available or remove the bundle directory. Missing bytes, invalid hashes or relations, unsafe paths, incompatible schemas and nonempty restore targets fail without replacing accepted target authority. Credentials and engine scratch are not backup assets; configure destination access separately.

An interrupted preparation can leave retained pins before a completed bundle exists. Use `backup release BACKUP_UUID` with the original request ID to release that receipt-proven backup's references. Arbitrary manual retention IDs are not accepted as backup recovery identities. A completed same-ID retry reconciles the self-contained capture pins; reference-only pins remain until explicit release.

An interrupted restore retains private destination upload progress. A committed catalog remains fenced if configuration activation fails, even after its operational lease expires. Retry the same bundle with the same destination profiles to reconcile activation. A different bundle or changed destination configuration cannot take over that pending restore.

Backup and restore retain the `insufficient_space` result for recognized local disk-full or quota failures, SQLite capacity failures and PostgreSQL disk-full responses. Incomplete writes and failed flush, close or publication operations cannot establish verified output. Existing-output conflicts and invalid recovery progress remain distinct. Resolve the capacity or write-access cause and retry the original backup request, or the same restore bundle with its unchanged destination profiles. A completed backup retry repeats directory durability confirmation before reconciling capture pins.

The generated `backup_cleanup` reason reports an additional failure to remove owned temporary output or completed restore progress while preserving the primary error code. Inspect the selected destination for residual staging or progress before retrying; do not remove accepted bundle or artifact bytes. If cleanup fails after activation has completed, the restored workspace is already active and the error reports remaining cleanup. An identical retry reconciles the operation and repeats cleanup. Physical volume exhaustion, live-provider quota behavior and power-loss durability require separate evidence.

Incomplete local acquisition inputs are private source-workspace dependencies, not portable assets. Backup leaves the source operation unchanged and replaces those unaccepted input pointers in its generated catalog authority with a receipt-backed interrupted-input marker. Restored work requires a fresh explicit input rather than reopening an old local path. The manifest retains both the untouched source capture digest/revision and generated portable catalog digest/revision; accepted audio, metadata and model provenance remain intact.

Processing, speaker training/matching and model-dependency work also excludes originating tool paths, transient recognition hints and compiled input copies. Receipt-backed portable elections retain model identities, configured stage routes and settings. Automatic recovery builds an ephemeral invocation using the destination's selected processing tools and accepted catalog context; rebound absolute paths never become portable job data. Standard tool roles can select the destination platform's validated binaries. Custom adapter and support files require their exact hashes in the destination's `.insonic/processing-tools.json` `portable_files` array, with entries containing absolute `path` and lowercase `sha256`. Missing bindings leave work pending for automatic retry after configuration becomes available. No per-item approval or cancellation is introduced, and completed lineage remains retained.

Saved pipeline configurations and historical training options receive the same portable binding treatment, preserving logical revisions and output lineage for future elections. Model-dependency recovery does not require unrelated processing tools. Numeric parameters retain their exact JSON integer values during rebinding.

An absolute custom-adapter argument dependency must have a declared support-file hash so its destination binding preserves the elected input. An undeclared local dependency returns `unsupported_capability` before bundle publication or source mutation; declare its exact support identity before retrying capture. Ordinary flags and configured hosted routes retain their existing meaning.

## Capacity, migration, backup and recovery

Before a managed copy, derivative or training job, estimate local scratch and final-store capacity separately. For object services with no capacity API, report that distinction and handle quota failures. Cache cleanup never removes leased inputs. Base model removal lists dependent presets. Trained speaker models are durable artifacts with their own retention rules and are not grouped into downloadable-model cache cleanup.

Backups bind a consistent logical catalog snapshot to an artifact manifest at one catalog revision on SQLite and PostgreSQL. Native database backups, such as SQLite's [online backup API](https://www.sqlite.org/backup.html), do not alone back up media/model bytes. A self-contained backup copies and verifies the referenced immutable bytes into retained backup storage. A reference-only backup records exact object versions and its dependence on the original store. Catalog retention references prevent insonic cleanup from deleting pinned objects for the backup's lifetime; provider retention must independently preserve those versions. A version ID alone identifies bytes without guaranteeing their availability. Restore resets graph checkpoints and rebuilds materialization from accepted evidence on the selected graph backend. Schema compatibility, hashes and external references are validated before activating a restored workspace.

Backend migration exports typed records and immutable manifests, validates destination constraints and bytes, then switches profiles at a recorded catalog revision. Pause affected writes under the workspace migration lease. Retain the old authority until the destination is verified; migration never creates two writable catalogs. Exact SQL, index and graph DDL differ by backend, while logical schema version and application behavior remain aligned. Unsupported newer schemas open with an actionable incompatibility message and are not downgraded silently.

Catalog and artifact adapters must pass interrupted publication, reconnect, stale-lease and round-trip migration checks on filesystem/SQLite and S3/PostgreSQL. Graph adapters apply the corresponding acceptance matrix. Normal pull-request checks use bounded fixtures; version-qualified backend integration checks run for the affected adapter without forcing every prose edit through heavyweight services.

## Configure and preflight backends

The three roles have equivalent CLI and desktop plans: filesystem root or S3 endpoint/bucket/prefix/region/addressing/authentication; SQLite path or PostgreSQL host/port/database/schema/TLS/CA/credential; LadybugDB path or ArcadeDB endpoint/database/credential/dialect. Optional expected backend versions remain explicit profile constraints. Defaults need no key. Credentials are opaque references, with newly entered values supplied through protected input before the initial catalog connection.

1. Write a nonsecret `backend-plan` document with `schema_version: "1.0.1"`, `display_name` and elected `profiles`. Omit roles to use local defaults. `workspace plan --help` includes the complete schema and an input template.
2. Run `insonic workspace plan --input backend-plan.json --json`. Save the returned `result.configuration` as the generated plan; its workspace/profile identities are the retry identity.
3. Run `insonic workspace preflight DIRECTORY --input generated-plan.json --json`. Use `--secret-input` for a protected stdin message containing newly entered `session` values keyed by the plan's credential IDs. Preflight registers no credentials and changes no files, schema or objects.
4. Elect `insonic workspace provision DIRECTORY --input generated-plan.json --credential-backend native --secret-input --json`. The protected channel can contain `session` username/password objects for PostgreSQL/ArcadeDB, access_key/secret_key/session_token objects for S3, and a vault passphrase when vault is elected. Values do not belong in the plan or arguments.
5. Inspect the exact configuration and readiness. Identical committed-plan retries reconcile success; different input conflicts. A populated existing workspace is preserved; transfer uses the explicit backup/migration workflow.

Desktop workspace creation and Settings offer fields for all six choices, generated opaque credential references, separate preflight/provisioning actions, current selection inspection and cancellation. Native/vault credentials persist locally; session credentials live in the runtime owner and must be supplied again after restart. S3 environment and anonymous modes remain explicit choices.

Readiness dimensions distinguish syntax, reachability, transport, authentication and target/schema compatibility. Filesystem/SQLite/LadybugDB preflight inspects paths without opening databases or creating WAL sidecars; schema, filesystem locality and writes remain untested. PostgreSQL performs authenticated read-only catalog inspection. S3 HeadBucket proves limited bucket access and may not distinguish denied access from a missing target; it proves no object-write permission. ArcadeDB checks authenticated database existence without provisioning; projection schema remains untested. Optional write-test objects are not used.

Provisioning retains a private nonsecret `provision-intent.json` before the first credential/backend mutation. Failed and completed attempts reconcile only with that exact configuration and credential-backend choice; a newly generated different plan, missing receipt or changed persisted credential selection conflicts. Corrected newly entered credentials for its elected references can be supplied again through the protected channel. Before publishing workspace configuration, provisioning observes non-mutating access to the selected S3 bucket when elected (it does not create buckets or prove object write permission), initializes the selected graph, validates its expected version and binds its workspace owner. Graph failures remain failures instead of being deferred after success. LadybugDB relative paths resolve from the workspace root, matching runtime graph selection.

Current source canonical-media admission binds a completed capture report to its exact canonical publication ID, digest and size. If the runtime ends after publishing this complete pair and before catalog acceptance, the next fenced attempt verifies both artifacts and the staged original source identity, then reuses the captured raw metadata, capture instant and canonical bytes. Changed source bytes or corrupt candidates cannot inherit the pending report. Older unbound or pre-report partial candidates retain their recomputation behavior; observed ordinary failures retain recoverable retirement, and uncertain accepted commits reconcile through existing admission receipts. This process-recovery contract does not establish physical power-loss durability.

Local artifact staging and publication report native disk-full or quota failures through the existing `insufficient_space` result. Staging must flush and rewind before it becomes readable authority; filesystem publication-stage cleanup failures remain errors, and completed objects remain available for the existing pending-publication reconciliation checks. Free space or restore write access before retrying a failed import. A partial batch retains each item outcome; application work finalization marks failed import items as failed work. A new ordinary import request can be submitted after the cause clears.
