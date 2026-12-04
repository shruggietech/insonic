# S084 consistency analysis

T002–T003 cover FR-001 and compare each control from FR-002. T004–T005 apply the election and verify existing contracts. T006 covers the full CLI and recurring-speaker criteria of FR-003 and FR-004. T007 records results and limits. T008 covers the delivery boundary.

The prototype records resolve two potential ambiguities. Recordings restored GPU inference batching when the pilot underused the GPU and then elected batch 64 with OOM backoff. S006 did not establish 64 as the optimum. S008 reproduced an out-of-range cue at that setting and recovered with sequential inference. Durable checkpoint windows and Facet's hosted text fragments solve independent problems; their settings do not determine local inference batching.

Real-model qualification establishes behavior on the named fixtures and hardware. It does not establish archive-wide accuracy or speaker recognition across arbitrary voices.
