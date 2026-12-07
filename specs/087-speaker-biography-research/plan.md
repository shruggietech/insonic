# S087 implementation plan

## Decisions

- Keep the v1.7.0 candidate version and preserve the published v1.6.0 contracts. Extend the native biography record and durable work without a parallel catalog.
- Deliver one elected OpenAI Responses research adapter. Keep selection and zero-call preview in shared runtime code. Independently fetch bounded public HTTPS sources and accept newly generated references only when their excerpts occur in the selected sources. A bounded extraction repair can reuse fetched pages. The hosted request receives selected person context and public sources. Media and transcripts stay outside biography research requests.
- Use existing workspace settings for default and recording overrides, and current declared rosters for a recording’s selected people. Ordinary imports with an enabled policy can enqueue follow-up work only for an eligible declared roster. Explicit per-person and selected-person actions share the same planner. Accepted import and research outcomes remain independently visible.
- Store stable per-person outcomes, reserve provider attempts before sending, and carry the planned configuration through durable retry. Compare the elected biography revision before writing. Reuse S086 source identity and preserve accepted intake and operator edits. Elected research can extend saved content.
- Freeze bounded saved context independently in discovery and answer work. Existing exact-cue validation and playback authority remain separate. Add matching CLI and desktop controls over the shared runtime.

## Verification

Use generated people, public-source fixtures without live fetches, a loopback provider and independent recording fixtures. Run repository, adapter, runtime and native package qualification for the final branch. Capture actual results in the slice evidence and PR. Leave the live S4 archive and backup alone.
