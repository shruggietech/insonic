# S090 Browse the library and keep your place

Approved 2026-12-10. [Epic #295](https://github.com/shruggietech/insonic/issues/295) ·
[Baseline #296](https://github.com/shruggietech/insonic/issues/296) ·
[Library #300](https://github.com/shruggietech/insonic/issues/300)

## User stories

1. **See the library.** Open an existing workspace and see recording counts, media types, current transcript status, and date coverage. An empty library offers Import. Use a count to open its matching recordings.
2. **Browse dates visually.** Browse years, months, and days and open records in a selected period. Undated recordings have their own action. Approximate dates keep their bounds and can intersect more than one bucket.
3. **Play a recording and return.** Browse a bounded list, open the common recording inspector, play the source or a timed cue, and return to the same route, filter, list position and focus. Returning from Jobs retains the recording context. Reopening remembers a valid view, and switching workspaces cannot apply the previous workspace's results.

## Requirements

- **FR-001** Library exposes Overview, Timeline, Recordings, and Import. The first populated visit opens Overview. The native View menu reaches all three browsing views. Import presets remain reachable.
- **FR-002** The runtime uses one revision-consistent catalog read per response. Summary counts and record filters use the same rules. Pagination and summary drill-down reject a superseded catalog revision and offer refresh. Counts refer to library entries. A selected date range intersects the accepted recording date bounds in the stated timezone.
- **FR-003** Chart actions and equivalent table actions are keyboard accessible. Date precision, unknown dates, current transcript availability, loading, unavailable and empty states remain legible at the minimum window size.
- **FR-004** The inspector groups playback, transcript, people, metadata and originals, and processing history using existing operations. Source authority, exact original export and subtitle operations remain intact.
- **FR-005** Verify a known-count multi-page fixture and the complete browse, timed playback and return path on packaged Windows and Linux. Exercise changed revisions and workspace changes, responsive layout, and programmatic accessibility.

The proposal covers the Library portions of #297, #298, #303, and #304.
Relationship expansion and edge inspection are tracked by #301.
