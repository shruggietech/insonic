# S082 implementation plan

**Branch** `codex/s082-everyday-archive`

1. Reproduce catalog-scale search latency. Add a plain-language Find view
   backed by current text search and the existing speaker catalog. Use the
   baseline to choose a proportional shared-runtime optimization. Qualify
   freshness after a recording or identity changes.
2. Reuse a verified native playback handle within the active player.
   Fence concurrent seeks and invalidate on source identity changes. Count
   reads and writes on the owned S3 fixture and exercise stale handles.
3. Add Ask and Originals controls over existing shared operations. Carry
   revision and document identity into playback. Use native Save As with the
   existing no-overwrite, digest-verified original export.
4. Surface durable import and processing outcomes and link accepted items
   into the existing Library view. Exercise interruption, retry, search,
   mapping, playback and export with generated or licensed audio.
5. Run repository and affected checks, qualify the Windows package, push
   the PR, address up to two Codex review rounds, and verify final CI for the
   exact revision. The owner performs the squash merge.

The archived S080 readback establishes recovery. The S082 checks exercise
the new desktop path and use only locally owned fixtures. Temporary material
and profiling output use ignored local work paths.
