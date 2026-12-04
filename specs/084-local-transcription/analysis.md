# S084 consistency analysis

T002–T003 cover FR-001 and compare each control from FR-002. T004–T005 apply the election and verify existing contracts. T006 covers the full CLI and recurring-speaker criteria of FR-003 and FR-004. T007 records results and limits. T008 covers the delivery boundary.

Prior local work restored GPU inference batching when a pilot underused the GPU. The pilot chose 64 with memory backoff. A later 36.90-second example predicted a cue 90 milliseconds past the decoded end at batch 64 and recovered on sequential inference. Compare batch sizes on the same input before adopting a setting. Durable checkpoint windows, local GPU batches and concurrent hosted text fragments each have their own limits and measurements.

Real-model qualification establishes behavior on the named fixtures and hardware. It does not establish archive-wide accuracy or speaker recognition across arbitrary voices.
