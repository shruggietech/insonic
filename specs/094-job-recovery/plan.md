# S094 implementation plan

1. Extend the existing work list request with an optional group and apply it
   before its existing exclusive UUID cursor. Preserve the all-jobs default.
   Use catalog state rather than per-page UI inference.
2. Keep job summary, result readback, and mutation feedback independent. Reuse
   work show, results, cancel, and retry. Preserve a stable request ID when a
   mutation's response is uncertain and refresh read state independently.
3. Bind Jobs links to the existing workspace-scoped navigation, including Ask,
   recording processing and imports. Use concise outcome and stage labels.
   Confirm safe presentation of input identifiers without exposing raw payloads.
4. Cover stale reads, uncertain responses, and filtered pagination. Exercise
   real fixture work in the maintained native replay on both package targets.

The runtime retains authority over durable work, state transitions, and
idempotency. The grouping is an additive request option. The existing CLI
remains available to inspect, cancel, and retry work. No new persistence model
or recovery scheduler is needed.
