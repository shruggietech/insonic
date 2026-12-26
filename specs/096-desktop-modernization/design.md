# Desktop layout comparison

The comparison starts at the merged S095 desktop. The left layout column
describes the rendered arrangement. The right column is the refreshed
wireframe in reading order. A vertical bar indicates a wide-window split
that stacks at a narrow width.

| View | S095 wireframe | Refreshed wireframe |
| --- | --- | --- |
| Library chooser | Mode buttons → folder fields → open actions → recent list | Mode tabs → choose folder → path and submit \| recent libraries |
| Library Overview | Refresh → counts → date summary → Timeline → stacked facets | Title and refresh → recordings and Timeline → date, media, and transcript facets |
| Timeline | Scale and period → custom dates → undated → chart → table | Scale and period → chart → custom range and undated → equivalent table |
| Recordings | Refresh and return → filter text → clear → table | Filter with clear action → count and table → next page |
| Recording inspector | Back → title and tabs → technical facts → playback actions | Title and back → tabs → playback and player → technical disclosure |
| Relationships | Seed form → connections card → graph/list → evidence footer | Inline seed → root and display mode → graph or connections \| evidence |
| Find | Phrase → speaker → search → result table and player | Aligned search controls → results → player |
| Ask | Question and provider → job and answer cards | Question and provider → explicit job status → claims and cited evidence |
| Jobs | Duplicate title → tabs → table → job detail below | Queue tabs and refresh → results \| selected job, actions, and outcome |
| Settings | Section buttons → scope and Help → cards | Section tabs → scope and Help toolbar → focused form and feedback |

## Composition choices

- Keep the View rail at ordinary widths. Align workspace controls, Help,
  the compact view switcher, and history in the utility strip. Use the
  native Help menu for About while a library is open in the compact layout.
  Keep About visible in the chooser and at ordinary widths.
- Use the governed body face and two display heading steps. Primary fill
  signals a task action. Selected navigation has a visible underline and a
  programmatic current state. Status cues have text.
- Split Jobs and the Relationships list when the window can support both
  surfaces. Keep the graph at full width to give SVG labels and hit targets
  room. The list gives the same evidence and expand actions without graph
  panning. Use the existing neighborhood cursor and filters for larger graphs.
- Retain labeled timeline buttons and meter marks. A canvas renderer would
  require a second focus and hit-testing implementation. The DOM chart and
  table share periods and counts. The recording list uses the catalog cursor.
- Let content wrap at enlarged text. Tables own any horizontal scrolling and
  expose a named keyboard region. Focus comes from the kit. System colors
  preserve selected borders and the graph root in forced colors.

## Paired examples

The examples place S095 on the left and S096 on the right. A controlled
Chromium run used the two actual frontend bundles, synthetic archive records,
and an isolated bridge fixture. The screenshots cover the dark 1200 × 800
view and the light 720 × 600 view at 200% text.

- [Chooser, Overview, Timeline, recordings, and inspector](examples/wide-library.png)
- [Graph, relationship evidence, Find, and Ask](examples/wide-explore.png)
- [Jobs and Settings](examples/wide-operations.png)
- [Library workflows at 200% text](examples/compact-library.png)
- [Explore, Jobs, and Settings at 200% text](examples/compact-explore-operations.png)
- [Loading, empty, failure, and disabled states](examples/states.png)

## Controlled task observations

The operator prompts from #296 were replayed with named controls through
playback and return. The browse fixture reported 1,200 recordings and
exercised the next catalog page. The expanded relationship fixture presented
24 nodes and 23 typed connections. The browser decoded a muted fixture
source, and returning from it restored focus to the selected citation action.

| Viewport | S095 toolbar / workspace | S096 toolbar / workspace |
| --- | --- | --- |
| 1200 × 800, dark, 100% text | 60 / 740 px | 61 / 739 px |
| 720 × 600, light, 200% text | 300 / 300 px | 177 / 423 px |

The height check found zero toolbar scrolling and zero workspace horizontal
overflow in both refreshed cases. The comparison also checked focusable
targets, exposed tables, and the Settings layout in forced colors.

| Prompt action | Wide time, S095 → S096 | Compact time, S095 → S096 | Compact button top, S095 → S096 |
| --- | --- | --- | --- |
| Choose a valid library after a rejected location | 56 → 59 ms | 46 → 55 ms | 770 → 552 px |
| Open the timeline from Overview | 40 → 40 ms | 51 → 37 ms | 1172 → 546 px |
| Open the matching year | 51 → 42 ms | 54 → 51 ms | 1770 → 1124 px |
| Play the selected recording | 50 → 51 ms | 48 → 51 ms | 2450 → 963 px |
| Show the chosen entity's connections | 51 → 38 ms | 42 → 41 ms | 1086 → 667 px |
| Play the cited source | 46 → 54 ms | 56 → 48 ms | 951 → 887 px |

Timing runs start with a known control and include renderer actionability
and scroll. The scripted routes made zero incorrect selections in each
layout. At ordinary text size the recording playback control moved into the
first viewport, from 1208 px to 364 px. Enlarged content still requires
vertical scrolling. The measurements show reduced scroll distance for the
compact tasks. First-time discovery and wrong turns by independent operators
remain part of #296.

```mermaid
flowchart TD
  start["Open a library"] --> overview["Overview or Timeline"]
  overview --> filtered["Matching recordings"]
  filtered --> recording["Recording playback"]
  recording -->|Return| filtered
  recording -->|Explore relationships| entity["Selected graph entity"]
  entity --> graph["Graph or equivalent list"]
  graph --> evidence["Typed connection and evidence"]
  evidence --> cited["Play the cited interval"]
  cited -->|Return| evidence
```
