# Packaged desktop replay protocol

Use the exact desktop archive and its bundled CLI. Record the archive name,
SHA-256 and source revision before testing. Extract a fresh copy for each
platform. Use a disposable OS account or desktop session and a separate
fixture directory for each run. Keep screen-reader configuration
and speech traces inside that session.

```text
python specs/097-desktop-accessibility/seed-replay.py --cli ABSOLUTE_PACKAGED_CLI --output NEW_DIRECTORY
```

The fixture uses documented repository sample media with filesystem
storage, SQLite and LadybugDB. It creates 29 entries, 28 dated and one
undated. June 12 has 27 matches, spanning two pages. One video has
approximate bounds crossing into July and a transcript connection at
18.95 seconds. Recreate the fixture between runs. Prepare a
temporary destination and a missing file choice for recovery before
starting. Set up a working local answer provider for the Ask task.
Record provider limitations separately if it is unavailable.

## Task outcomes

Use the assigned fixture path, file inputs, and export destination as
needed. Start each task from the corresponding packaged view or state.

| Task | Prompt |
| --- | --- |
| Start or return | Open the supplied archive and tell me which library you are working in. Close the app, reopen it, and get back to the same archive. |
| Import and recover | Add the supplied audio and video with their transcripts. One source is unavailable. Find out what succeeded, correct the failed input, and resume the work. |
| Visual Library | Work out what is in the archive. Narrow it to June 12, 2024, tell me how many items match, and play the Birch canoe field interview. Go back to the same group of recordings and then to the date you chose. Find the approximate summer date and the entry without a known date. |
| Find and export | Find and play a recording that mentions a birch canoe. Export its transcript and exact original to the supplied destination. |
| Relationships | Starting from “as long as I can remember,” show how the term connects to a source. Explain the evidence, play the part it refers to, and return to the same evidence. |
| Ask and evidence | Select two relevant passages, ask what they say, and verify the answer by playing a cited source. Return to your original search without losing it. |
| Manage and help | Identify how to adjust appearance for this app and how to find its installed instructions. Identify where to manage people, terms, and processing work. |

## Record the replay

Run clean startup and reopen a populated library. Record the observed
failure or recovery alongside the expected result. If timing a task,
measure from the first action to completion or failure and record the
input approach used. Independent operators are outside the acceptance
requirements.

Record host and OS build, package revision and digest, WebView version,
viewport, display scaling, text size, theme, input mode, and screen-reader
version where applicable. Use a separate row for each task, platform and
mode.

| Verification mode | Task | Build and environment | Result | Time | Failure and recovery | Evidence and limitations |
| --- | --- | --- | --- | --- | --- | --- |
| Packaged keyboard, native screen reader or automation | Task name | Exact build, host, configuration | Passed / blocked / unverified | mm:ss if measured | Observed actions only | Sanitized excerpt, issue or test reference |

## Keyboard and screen-reader coverage

Run the two visual journeys separately with keyboard only and with the
native screen reader enabled. Keep browser snapshots and scripted
qualification receipts in separate evidence rows. Check spoken labels,
current views, result count updates and graph failure messages. Verify
keyboard activation and timing of both sources, including real Start and
Pause actions, and restored focus on each return. Exercise the chart and
graph as well as their table/list alternatives. During failure, the
catalog must still be reachable through Library.

On Linux, capture Orca speech after a Library drill and after refreshing
the results. Verify the spoken count against the on-screen count and
confirm focus on Recordings after the drill and on Refresh library after
refresh.

Use 1200 × 800 and 720 × 600, 100–200% display scale where supported
and 200% text, light and dark themes, high contrast, reduced motion and
the long fixture title. Note that timeline and relationship tables can
scroll within their named regions. Examine picker, menu, help and each
retained work view as well as the task paths.

| Surface | Coverage to record |
| --- | --- |
| Chooser and startup | Open, New, Recent, rejection, cancel, focus landing |
| Native menus and toolbar | File, Edit, View, Window, Help, history and compact selection |
| Library | Overview, Timeline, Recordings, Import and Import presets, recording inspector sections |
| Explore | Find, Relationships graph and list, Ask, Saved Queries, source return |
| People & Terms | Speakers, speaker detail sections, Terms and contextual navigation |
| Jobs | Active, Needs attention, History, recovery, outcome and origin return |
| Settings and Help | Appearance, Library and storage, Processing, Models, Credentials, About and installed help |

Use the linked baseline in [#296](https://github.com/shruggietech/insonic/issues/296)
when recording improvements. Report accessibility findings to
[#304](https://github.com/shruggietech/insonic/issues/304) and keep
[#295](https://github.com/shruggietech/insonic/issues/295) open while a
required journey is blocked or unverified.
