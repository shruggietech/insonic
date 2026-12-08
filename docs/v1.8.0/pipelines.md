# Pipelines and adapters

[Local processing setup](processing-setup.md) prepares optional engines and models and reports prerequisites for a selected pipeline. Settings can save a pipeline with exact builtin models and automatic NVIDIA preference; saving it does not begin inference. New local requests default to `auto`, while explicit `cpu` stays CPU. `auto` and `cuda` can retry once on CPU for classified CUDA failures, with visible device provenance.

## Configured work and current results

Optional `answer_synthesis` stores a provider election and a zero-or-one repair allowance. An answer-only definition needs no speech stages. Local and Connected presets require local and hosted answer routes respectively; Custom permits either explicit election. `pipelines inspect` reports answer synthesis as a capability without probing the model. `answers request` freezes the selected pipeline revision and runs the [grounded answer workflow](answers.md); saving a definition does not start inference. Advanced answer configuration currently uses the CLI and shared runtime.

A pipeline declares elected models, adapters, device/resource settings and routing. Saved definitions advance revisions and accepted work retains its elected configuration; processing does not retain alternative transcripts or assignment stores. Changing defaults affects future work. Rerunning a stage replaces the current result after validation and fenced acceptance. Once routing is configured, normal work proceeds without per-item approval or silent provider fallback.

Saved Local, Connected and Custom pipelines use stable IDs and expected-revision updates. Local selects both local workers, Connected selects both hosted workers, and Custom supports an explicit mix. The stored values are `local`, `connected` and `custom`. Each stage declares its adapter contract, exact managed local model or remote model, options and resource limits. Inspection reports effective settings and capabilities without contacting endpoints or running models. The desktop Pipelines screen saves and inspects the same definitions; Library processing selects their IDs.

```mermaid
flowchart TB
  Input[Verified current canonical audio and supplied subtitles] --> Audio[Extract selected mapped audio]
  Audio --> Recognition[Generate timed text when elected]
  Input --> Supplied[Use supplied or current subtitles]
  Recognition --> Normalize[Pinned Cueson normalization]
  Supplied --> Normalize
  Audio --> Voices[Run elected diarization]
  Normalize --> Assemble[Current cues and recording-local speaker tokens]
  Voices --> Assemble
  Assemble --> Validate[Document validity and separate quality diagnostics]
  Validate --> Current[Atomic current result and reference reconciliation]
  Current --> Export[Diagnosed subtitle export]
  Current --> Corpus[Reference-only current speaker corpus]
  Corpus --> Training[Optional separate training job]
```

Supplied subtitles bypass recognition. Reusing current subtitles supports diarization-only reruns; reusing current assignments requires compatibility with the new cue evidence. A supplied or generated text-only result without usable timing cannot be silently assigned invented intervals. Metadata capture precedes transforms under [ingestion](ingestion.md).

The pinned local Whisper adapter intersects a final predicted endpoint with decoded media only when its overrun is at most 250 milliseconds, and records the exact change in `whisper_end_intersected_decoded_media`. Community-1 frame intersections use the same maximum with their separate diagnostic. Larger excursions, reversed intervals and generic adapter results remain invalid. These adapter policies preserve the decoded source boundary; they do not establish prediction accuracy or add audio beyond that boundary.


## Resumable source-clock windows

New processing requests for sources longer than 30 seconds automatically use bounded windows. An explicit `windows` object also enables them for short sources. Existing admitted work retains its frozen election. The same policy applies to newly configured import processing, CLI requests and desktop requests through the shared runtime.

`windows.core_us` defaults to 30000000 (30 seconds) and accepts 1000000 through 300000000. `context_us` defaults to the smaller of 2000000 and half the core; explicit zero disables overlap. `concurrency` defaults to 1 and accepts a cap up to 4; the current executor runs one window at a time within that cap. Zero core or concurrency selects its default. At most 16384 windows and 64 selected track/channel lanes fit one plan. Larger jobs require a larger core or a narrower elected source range.

Optional `tracks` entries contain `stream_index`, optional `channel`, inclusive `start_sample` and exclusive `end_sample`. Sample indices use the original track's native sample rate, not microseconds or the 16 kHz inference rate. Omitted bounds cover the track. Omitted channel means downmix; distinct channels and streams remain independent lanes. Without `tracks` the existing selected audio stream/channel is used. Do not combine explicit tracks with `audio.stream_index` or `audio.channel`. A direct per-run `windows` object takes precedence over the saved pipeline and its window override. Advanced window/range controls are available through CLI JSON and saved definitions; the desktop uses their effective settings without dedicated range controls.

The versioned window-plan contract binds canonical source bytes/revision, current document, exact model and adapter identity, language/context, device policy and resource limits. Native sample counts and rational source origins determine contiguous cores and bounded overlap. Verified source chunks feed one continuous resampler per selected lane. Only the active window is materialized as mapped WAV; the runtime does not create a whole-recording PCM derivative or download the full source for each window. Planning verifies source bytes and counts samples before inference; this preparation still reads the source even when all inference checkpoints can be reused. See the generated [contract reference](schema.md).

Each completed window publishes verified output bytes and commits their digest, size, plan/window identity and owner generation to the catalog. Work inspection reports completed and total windows. Cancel or interruption preserves completed checkpoints; explicit retry verifies and reuses compatible outputs, then resumes incomplete windows. Source, range, model or semantic-setting changes require a new compatible plan. Corrupt or partial output cannot become a checkpoint. Publication and current-document acceptance use the existing fenced work and artifact journals. Portable backup includes active checkpoint bytes; accepted current results retire checkpoint transcript bytes through normal deferred cleanup. Hashes and compact stage/device observations remain provenance, while the catalog still owns one current Cueson document.

When the pinned diarizer returns its empty-cluster placeholder after finding
zero usable training embeddings, the result records
`speaker_clustering_unresolved`. Any accepted recognition text remains
searchable. Speaker assignments and acoustic coverage from that clustering
result remain unavailable for the affected interval.

Recognition responses may supply `words` with integer `start_us`, `end_us` and `text` inside each segment. These are mapped-window-relative observations. Missing or unusable word timing retains segment evidence and an explicit boundary uncertainty diagnostic. Reconciliation uses both time and text to remove corroborated overlap observations, preserves genuine repetitions and conflicting alternatives, and records which windows produced each current cue. Source tracks are stitched separately. Diarizer labels remain window-local unless the existing speaker association workflow establishes a known identity; coincident labels do not prove the same voice. Cue/voice source provenance also governs downstream speaker selection, matching and training.

Local pyannote `batch_size` accepts 1 through 64 and defaults to 1 (omission or zero). A CUDA out-of-memory result with a larger elected batch permits one fresh attempt at batch 1. If that fails with a classified CUDA condition, the existing elected policy may try CPU once, under the original execution deadline. Model, route, source window and semantic settings remain fixed. Requested, attempted and actual devices plus the resource adjustment are recorded per window. CPU memory exhaustion returns an actionable `resource_exhausted` result; it does not loop or switch providers.

## Saved definitions and command inputs

```sh
insonic pipelines list --json
insonic pipelines show PIPELINE_ID --json
insonic pipelines set PIPELINE_ID --input pipeline-update.json --json
insonic pipelines inspect PIPELINE_ID --input inspection.json --json
insonic recordings process MEDIA_ID --input processing.json --json
```

A pipeline mutation carries `expected_revision` and `pipeline`, whose fields are `id`, `name`, `preset` and `configuration`. Zero expected revision creates a new ID; a positive expected revision must match the saved record. The returned revision is authoritative. Configuration contains `recognition`, `diarization`, optional `quality` and optional `windows`. Each supplied per-run override replaces that complete stage, quality policy or window election; it does not merge arbitrary option keys. Inspection input is optional and accepts `revision`, `overrides` and `context`.

Save this as `pipeline-update.json`, replacing the local model UUIDs with compatible registrations from `models list`. The pipeline UUID is a valid creation example:

<!-- executable-example: pipeline-update.json -->
```json
{
  "expected_revision": 0,
  "pipeline": {
    "id": "66666666-6666-4666-8666-666666666666",
    "name": "Local speech",
    "preset": "local",
    "configuration": {
      "recognition": {
        "adapter": "faster-whisper",
        "contract_version": "1",
        "mode": "local",
        "model_id": "11111111-1111-4111-8111-111111111111"
      },
      "diarization": {
        "adapter": "pyannote",
        "contract_version": "1",
        "mode": "local",
        "model_id": "22222222-2222-4222-8222-222222222222"
      }
    }
  }
}
```

Local `model_id` fields accept exact base installation UUIDs, `base:UUID`, short workspace aliases and `source:NAME/SELECTOR` references. Saving or inspecting a definition performs no model acquisition or inference. Processing resolves the references once, validates the selected adapter contract and complete file layout, and freezes exact model identities before acquisition. Registered compatible models can be selected before their bytes are available.

Recording processing can elect `pipeline_id`, optional `pipeline_revision`, `overrides` and speaker/language/context filters. Submission freezes the saved revision, normalized effective configuration, selected nonsecret tool identities, local model manifest digests and compiled recognition hints. Missing elected bundles acquire through shared durable work; dependent processing waits without occupying an inference worker slot. Work inspection identifies acquisition dependencies separately from processing. Execution revalidates each elected local manifest digest and verified bytes. Alias, source and pipeline edits affect future submissions; retry retains the original election. Recognition and diarization reuse still follow current-document compatibility rules. Omitting a pipeline retains direct `recognition_model_id` and `diarization_model_id` inputs with the same reference syntax. Import's explicitly elected diarization also freezes its model identity. See [model selection and acquisition](models.md).

Entity lists accept optional JSON input with `after_id` and `limit` (1 through 100), and return `items` and `next_id`. Every command accepts the normal workspace, request-ID and JSON-output options. [JSON contracts](contracts.md) describe exact worker and configuration fields.

## Hosted worker contract

The `insonic-http` adapter uses contract version `1`. An operator configures the endpoint, remote model, declared transcription/diarization capabilities, supported hint budget and optional opaque credential ID. It sends one multipart POST containing a `request` JSON field and an `audio` field with the selected mapped WAV. The request identifies contract version, operation, model and effective options. The recognition response contains timed text segments; the diarization response contains voice turns. Both use integer mapped-audio-relative microseconds and an explicit `no_speech` result. The runtime validates bounds and projects results onto the original source clock before assembly.

An arbitrary provider API is not automatically compatible with this worker protocol. Provider-specific services can implement it through an adapter. Endpoint inspection validates configuration but reports reachability as not probed. Execution resolves only the elected credential and sends it as a Bearer authorization header. Redirects are refused; endpoint user information, query strings and fragments are rejected. Credentials require HTTPS, with an explicit loopback HTTP exception for locally hosted services. Errors return fixed categories without provider response bodies, credential values or endpoint details.

Local and hosted stages both use bounded audio, response and timeout settings. Omitted limits normalize to 128 MiB audio, 16 MiB response and 600000 milliseconds; explicit limits are validated before submission. A route or capability failure never chooses another provider or model. Only classified local CUDA failures permit the elected policy's bounded CPU recovery within the same deadline.

## Local processing and quality diagnostics

Mapped audio records original source digest, selected stream/channels, sample format, tool identity and exact source-time mapping. The selected local recognizer and diarizer receive verified managed model files, not an ambient latest model name. Missing or invalid models, incompatible capabilities and unsupported device selection produce actionable failure. A local failure never chooses hosted routing. CPU recovery under the local device policy records its attempted devices and generated reason.

Local workers import engine packages lazily only for elected product processing or explicit maintainer qualification. Offline execution prevents ambient model retrieval. Literal argv, protected bounded input, separate bounded output, hidden Windows creation and supervised cancellation apply to every worker. Model files are materialized under confined relative names; temporary stage output is cleaned after success, failure and cancellation.

Automatic diarization diagnostics are enabled by default and describe speech coverage, overlap, short turns, boundary/timing consistency and empty output. The quality policy can set minimum speech coverage, maximum overlap fraction and a short-turn threshold, or disable these optional checks. They are separate from Cueson schema validity. A valid assignment document does not prove voice accuracy. Reused diarization quality is recomputed from current embedded millisecond assignments and the current source map; its provenance names that quantized current-document basis rather than implying a fresh acoustic engine run. No-speech and unusable timing remain explicit outcomes, and diagnostics do not create a manual review queue. Maintainer qualification records exact model/settings, resource use, recognized text and speaker/timing diagnostic method; it never injects reference subtitles as generated recognition output.

## Capability contracts

| Capability | Inputs | Required result |
| --- | --- | --- |
| Acquisition | Source locator and selected credential reference | Original bytes and sanitized provenance |
| Probe/derive | Exact source and transform | Stream facts or mapped audio |
| Transcription | Mapped audio, model and effective options | Actual text and timed segments, with declared diagnostics |
| Diarization | Mapped audio, model and effective options | Temporary recording-local voice turns and automatic diagnostics |
| Subtitle normalization | Supplied or generated native bytes | Current valid upstream Cue JSON |
| Speaker mapping | Recording/local speaker token and known catalog speaker | External mapping without rewriting subtitle text |
| Alignment | Current text and mapped audio | Timed evidence or explicit unavailable outcome |
| Assertion extraction | Current cue references | Structured assertions citing current evidence |
| Dataset preparation | Current speaker/cue references and recipe | Mapped inputs and reference/digest provenance |
| Voice training | Valid current dataset and elected adapter | Durable model outputs and noncontent lineage |

Adapters advertise actual capabilities and protocol versions. A text-only endpoint is not an audio recognizer. Worker requests/results bind source/model/tool identities and effective settings, using managed references for large input and never credential values in argv or durable receipts.

## Durable work and recovery

```mermaid
flowchart TB
  Ready[Durable configured work] --> Claim[Live owner, generation and lease]
  Claim --> Compute[Mapped audio and elected stages]
  Compute --> Validate[Validate candidate result]
  Validate --> Commit[Atomic current replacement and cleanup obligations]
  Compute --> Interrupted[Failed, cancelled or interrupted]
  Interrupted --> Retry[Fresh fenced attempt]
  Retry --> Claim
  Commit --> Reconcile[Accepted receipt and physical retirement]
  Reconcile --> RetryCleanup[Retry uncertain cleanup]
  RetryCleanup --> Reconcile
```

Pause prevents new claims, Cancel revokes current authority and terminates supervised children, and Retry obtains a fresh fenced attempt. Acceptance checks expected current/source revisions as well as the work fence. Late results cannot replace newer accepted data. Accepted receipts carry identities/digests/diagnostics, not duplicate documents or turns.

Before acceptance, configured processing can recompute stages after interruption. Explicit assembly input is ephemeral and must be resubmitted. After acceptance, recovery reconciles the receipt and cleanup without rerunning engines. Physical retirement waits for active leases/references and retries uncertain removal without resurrecting obsolete output.

Current replacement invalidates stale segment/evidence references, dataset membership and prepared inputs rather than retaining frozen copies of old assignments. Completed model outputs and their source IDs/digests remain provenance. Graph assertion extraction and optional query assistance use elected versioned HTTP adapters. Speaker training uses an explicitly selected local or hosted adapter, or local embedding-profile enrollment; see [speaker-model workflows](voice-models.md).

A saved configuration can contain `speaker_training` with `adapter`, `output_kind`, optional `base_model_id` and `parameters`. Training accepts the exact `pipeline_id` and `pipeline_revision`. A training-only definition can omit recognition and diarization; ordinary recording processing requires both stages. A mixed definition can serve either workflow. Inspection reports capabilities without loading a model or contacting the selected provider.

## Required checks and maintainer evidence

No CI suite, native/backend qualification or required status check invokes transcription/diarization, initializes or loads their models, downloads model weights or requires engine results. The rule applies even to small or cached models. Deterministic tests supply stage results at the adapter boundary and may probe/extract committed real media and execute Cueson. Actual recognition/diarization quality testing requires the explicit opt-in maintainer path outside CI and merge requirements.

## Current evidence extraction

Evidence extraction reads the accepted transcript through the shared durable-work runtime. The default `cue-statement` adapter retains literal statements and source cues. An explicitly elected `insonic-http` or `openai-responses` adapter can supply propositions with cue citations, polarity, modality and conditions. The OpenAI Responses adapter bounds calls and request bytes, saves accepted chunks for retry, and publishes a complete set against the observed recording and extraction revisions. Replacing the accepted transcript invalidates its old extraction. See [graph operations](graph.md#extract-evidence-through-openai-responses) for the hosted input, work commands and playback provenance. Required CI uses deterministic replies for this operation.

## Complete per-run inputs

Save this as `processing.json` after creating the example pipeline above. Replace its ID/revision with the values from `pipelines show`; `pipeline_revision` fences the definition observed by this invocation. Replace `MEDIA_ID` with `result.items[].media_id` from completed import.

<!-- executable-example: processing.json -->
```json
{
  "pipeline_id": "66666666-6666-4666-8666-666666666666",
  "pipeline_revision": 1,
  "transcription": "generate",
  "diarization": "run"
}
```

```sh
insonic recordings process MEDIA_ID --input processing.json --json
insonic work wait WORK_ID --json
insonic recordings show MEDIA_ID --json
```

Submission returns a `work_id`; success returns the current recording revision and document digest. Actual processing requires configured compatible tools, model bundles and elected workers. Saving a pipeline alone supplies no inference environment. For an existing supplied transcript, change `transcription` to `supplied` to bypass recognition; `reuse` reuses the current document.

Save `inspection.json` below for a configuration-only inspection. It requires no model execution. Read readiness and capability diagnostics before electing the pipeline.

<!-- executable-example: inspection.json -->
```json
{}
```

## Connected definition example

Save `pipeline-connected.json` for a worker that implements the contract below. Replace the endpoint and remote model with the selected service; the loopback address is an example, not a bundled server. Both stages must be available. Use a fresh pipeline UUID if this example ID already exists.

<!-- executable-example: pipeline-connected.json -->
```json
{
  "expected_revision": 0,
  "pipeline": {
    "id": "66666666-6666-4666-8666-666666666666",
    "name": "Connected speech",
    "preset": "connected",
    "configuration": {
      "recognition": {
        "adapter": "insonic-http",
        "contract_version": "1",
        "mode": "hosted",
        "endpoint": "http://127.0.0.1:8001/process",
        "remote_model": "configured-model",
        "capabilities": [
          "transcription",
          "diarization"
        ],
        "supports_hints": true,
        "max_hint_bytes": 200
      },
      "diarization": {
        "adapter": "insonic-http",
        "contract_version": "1",
        "mode": "hosted",
        "endpoint": "http://127.0.0.1:8001/process",
        "remote_model": "configured-model",
        "capabilities": [
          "transcription",
          "diarization"
        ],
        "supports_hints": true,
        "max_hint_bytes": 200
      }
    }
  }
}
```

```sh
insonic pipelines set 66666666-6666-4666-8666-666666666666 --input pipeline-connected.json --json
```
## Local signal and failure outcomes

Verified exact zero-signal audio yields an explicit no-speech result without invented recognition cues. Quiet nonzero audio is not discarded by an arbitrary amplitude threshold. Recognition text paired with a diarizer no-speech observation remains intact and carries a disagreement diagnostic. These observations do not claim general acoustic accuracy.

Unsupported local recognition language codes are rejected before work is queued, with a correction for `recognition.language`; `auto` elects language detection. Generated worker failures distinguish unavailable CUDA devices/libraries, incompatible libraries/compute capability, CUDA resource exhaustion and unrelated engine failure. Human, verbose, debug and JSON work inspection retain these causes without raw engine output. Failed attempts preserve the previous accepted document.

## Transcript coverage and bounded repair

Coverage inspection reads the current accepted recording and retained activity observations without invoking a model or changing the library. Inspect the exact source and document identities before electing repair:

```sh
insonic recordings show MEDIA_UUID --json
insonic recordings coverage MEDIA_UUID --input coverage.json --json
```

<!-- executable-example: coverage.json -->
```json
{
  "gap_tolerance_us": 0,
  "minimum_gap_us": 250000,
  "boundary_tolerance_us": 1000,
  "duplicate_overlap_fraction": 0.5,
  "limit": 100
}
```

Each selected stream/channel has its own audio denominator. `cue_coverage_us` is the union of accepted timed text over selected audio. `observed_speech_us` is the union of compatible executed recognition and diarization observations; `uncovered_observed_speech_us` measures its uncovered portion. Explicit no-speech evidence and unknown activity are separate. A zero speech denominator produces a null speech fraction. Quiet passages and music are not inferred to contain speech from duration alone. Older or incompatible observations remain unknown. Inspection does not rehash canonical audio bytes.

Overlapping normalized text is reported for inspection. `duplicate_overlap_us` additionally requires distinct corroborated window observations; different or unresolved voices keep the diagnosis uncertain. `repeated_text_overlap_us` includes uncertain matching intervals and prevents a new candidate from hiding repetition by changing provenance identifiers. Legitimate repetition at different times is not an overlap defect. Supplied multitrack cues without a unique lane remain unresolved. Use the returned `next` as `after` to page diagnostics without changing the comparison basis.

Save optional `coverage` and `repair` objects alongside a pipeline's recognition, diarization, quality and window configuration. Complete per-run `overrides.coverage` and `overrides.repair` replace those saved policies. Saving a policy does not launch repair. An explicit repair request runs unattended under the existing configured routes.

<!-- executable-example: repair-policy.json -->
```json
{
  "max_attempts": 2,
  "max_windows": 64,
  "max_duration_us": 300000000
}
```

`max_attempts` bounds execution attempts per selected window across retries and restarts (default1, maximum3). A consumed interrupted attempt remains consumed; a verified checkpoint is reused without another attempt. `max_windows` defaults to64 and `max_duration_us` to five minutes of total declared replacement scope. Context is separately disclosed in the selected windows. Targets expand to elected window cores and complete intersecting cues; any extra boundary windows do not recursively expand the scope through the entire recording.

Use current values from `recordings show` for `expected_revision`, `source_revision` and `document_digest`. Automatic selection includes certain speech gaps, corroborated repeated text and timing inconsistencies; unknown activity and ambiguous repetition remain visible for explicit selection.

<!-- executable-example: repair-automatic.json -->
```json
{
  "expected_revision": 1,
  "source_revision": 1,
  "document_digest": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "automatic": true,
  "processing": {
    "pipeline_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
  }
}
```

```sh
insonic recordings repair MEDIA_UUID --input repair-automatic.json --json
insonic work wait WORK_UUID --json
insonic recordings coverage MEDIA_UUID --json
```

For explicit repair, replace `automatic` with one or more native canonical sample ranges. Repeated lanes are allowed for disjoint ranges. Stream/channel identity must match the accepted source map; these are native sample indices, not milliseconds in the mapped worker audio.

<!-- executable-example: repair-ranges.json -->
```json
{
  "expected_revision": 1,
  "source_revision": 1,
  "document_digest": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
  "ranges": [
    {
      "stream_index": 0,
      "start_sample": 480000,
      "end_sample": 960000
    }
  ],
  "policy": {
    "max_attempts": 2,
    "max_windows": 4,
    "max_duration_us": 60000000
  },
  "processing": {
    "pipeline_id": "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
  }
}
```

Repair freezes the source/document revisions and digests, speaker mappings, exact processing election, coverage basis, normalized scopes and window budgets. It never silently chooses a different provider or model. Only selected windows execute. A candidate must preserve unrelated cue semantics, pass native Cueson validation and strictly improve a measured defect without losing covered text or worsening another protected metric. A valid non-improving candidate returns `unchanged`. Source changes, speaker corrections, cancellation, invalid output and exhausted budgets leave the accepted transcript authoritative. A candidate crossing a declared scope boundary is retained as an unchanged decision rather than clipped without adequate timing evidence.

Acceptance replaces the current Cueson document in one catalog transaction and applies the ordinary speaker-mapping, evidence, dataset and graph invalidation rules. The receipt records scopes, consumed attempts and before/after metrics. Verified temporary checkpoints are retired after accepted or unchanged decisions; failed work retains compatible checkpoints for bounded retry. Replay uses the accepted receipt without rerunning inference. The CLI and shared runtime expose these advanced operations; the GUI currently has no dedicated coverage or repair controls.

## Configured speaker workflow

A `speaker_workflow` configuration can run independently of recognition and diarization. It freezes the enabled provider, discovery limits, resolution policy, application election and dataset recipe. Set `enroll: true` to invoke the sibling `speaker_training` configuration for each applied registered speaker. Set `select_profile: true` to elect each completed current output using the profile revisions observed at admission. Enrollment requires application; profile election requires enrollment. An owner profile edit during execution produces a revision conflict instead of being overwritten.

Save this configuration inside a pipeline's `configuration` field. The example performs discovery and application without training:

<!-- executable-example: speaker-workflow.json -->
```json
{
  "speaker_workflow": {
    "provider": {
      "enabled": true,
      "adapter": "insonic-http",
      "contract_version": "1",
      "route": "local",
      "endpoint": "http://127.0.0.1:8080/discovery",
      "model": "local-model"
    },
    "limits": {"max_cues": 100, "max_calls": 4, "max_observations": 128},
    "policy": {"minimum_contextual_roots": 1},
    "apply": true,
    "enroll": false,
    "select_profile": false,
    "recipe": {"exclude_overlap": true}
  }
}
```

A local preset requires a local discovery route, a connected preset requires a hosted route, and a custom preset can combine explicitly elected routes. Pipeline inspection reports the speaker-workflow capability. Readiness distinguishes configured provider selection from an actual provider probe; inspecting the configuration makes no inference request.

Submit an exact saved revision in `workflow.json`:

```json
{"pipeline_id":"11111111-1111-4111-8111-111111111111","pipeline_revision":42}
```

```sh
insonic speakers run RECORDING_ID --input workflow.json --json
insonic work wait WORK_ID --json
insonic work show WORK_ID --json
insonic work results WORK_ID --json
```

For an inline election, replace the saved ID/revision with `configuration` containing the `speaker_workflow` object and optional `training` containing the training configuration. Supplying an exact saved revision and inline settings together is rejected. The workflow does not choose a new provider or transcribe audio.

The parent retains discovery and application receipts, per-speaker dataset/model outcomes and child IDs. An empty eligible corpus produces a visible `no-eligible-evidence` result. Completed children are reused after a retry; unfinished children follow parent cancellation. A failed child leaves previously accepted stages inspectable. Restart resumes pending stages under renewed authority. Apply/retract operations and the existing identity/mapping commands remain available for targeted correction. These advanced operations share the desktop runtime bridge; dedicated workflow controls are not yet exposed in the GUI.
