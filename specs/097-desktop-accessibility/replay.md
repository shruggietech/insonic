# Packaged desktop replay protocol

Use the exact desktop archive and its bundled CLI. Record the archive name,
SHA-256 and source revision before testing. Extract a fresh copy for each
platform. Use a disposable OS account or desktop session and a separate
fixture directory for each participant. Keep screen-reader configuration
and speech traces inside that session.

```text
python specs/097-desktop-accessibility/seed-replay.py --cli ABSOLUTE_PACKAGED_CLI --output NEW_DIRECTORY
```

The fixture uses documented repository sample media with filesystem
storage, SQLite and LadybugDB. It creates 29 entries, 28 dated and one
undated. June 12 has 27 matches, spanning two pages. One video has
approximate bounds crossing into July and a transcript connection at
18.95 seconds. Recreate the fixture between participants. Prepare a
temporary destination and a missing file choice for recovery before
starting. Set up a working local answer provider for the Ask task.
Record provider limitations separately if it is unavailable.

## Prompts to give participants

Provide the assigned fixture path, file inputs, and export destination as
needed. Read the following outcome without naming a view, control, or
keyboard shortcut. Let participants look up help on their own.

| Task | Prompt |
| --- | --- |
| Start or return | Open the supplied archive and tell me which library you are working in. Close the app, reopen it, and get back to the same archive. |
| Import and recover | Add the supplied audio and video with their transcripts. One source is unavailable. Find out what succeeded, correct the failed input, and resume the work. |
| Visual Library | Work out what is in the archive. Narrow it to June 12, 2024, tell me how many items match, and play the Birch canoe field interview. Go back to the same group of recordings and then to the date you chose. Find the approximate summer date and the entry without a known date. |
| Find and export | Find and play a recording that mentions a birch canoe. Export its transcript and exact original to the supplied destination. |
| Relationships | Starting from “as long as I can remember,” show how the term connects to a source. Explain the evidence, play the part it refers to, and return to the same evidence. |
| Ask and evidence | Select two relevant passages, ask what they say, and verify the answer by playing a cited source. Return to your original search without losing it. |
| Manage and help | Identify how to adjust appearance for this app and how to find its installed instructions. Identify where to manage people, terms, and processing work. |

## Observer instructions

Run a clean first-time attempt and a returning-operator attempt. Start
each timed task when the prompt ends and stop when its outcome is reached,
the operator abandons it, or assistance begins. Record the time, wrong
turns, help use, and first correction. Mark an attempt that needed a
navigation hint as assisted even if the operator ultimately succeeded.
Record the observed failure or recovery alongside the expected result.
Keep this observer key and the accessibility test steps out of the
participant-facing material.

Record host and OS build, package revision and digest, WebView version,
viewport, display scaling, text size, theme, input mode, and screen-reader
version where applicable. Record participant cohort using an anonymous
label. Use a separate row for each task, platform and mode.

| Cohort and mode | Task | Build and environment | Result | Time | Wrong turns and help | Evidence and limitations |
| --- | --- | --- | --- | --- | --- | --- |
| First-time or returning, keyboard or screen reader | Prompt name | Exact build, host, configuration | Unassisted / assisted / blocked / unverified | mm:ss | Observed actions only | Sanitized excerpt, issue or test reference |

## Keyboard and screen-reader coverage

Run the two visual journeys separately with keyboard only and with the
native screen reader enabled. Keep browser snapshots and scripted
qualification receipts in separate evidence rows. Check spoken labels,
current views, result count updates and graph failure messages. Verify
keyboard activation and timing of both sources, including real Start and
Pause actions, and restored focus on each return. Exercise the chart and
graph as well as their table/list alternatives. During failure, the
catalog must still be reachable through Library.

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
