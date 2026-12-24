# S092 implementation plan

## Route and state map

| Parent | Routes | Existing actions |
| --- | --- | --- |
| Library | Overview, Timeline, Recordings, Import, Import presets, recording detail | Browse, playback, roster, metadata, export and processing stay in Library. |
| Explore | Find, Relationships, Ask, Saved Queries | Search, evidence, assistance, graph and shared source playback stay in Explore. |
| People & Terms | Speakers, Terms | Manage identities, vocabulary and relationship entry points. |
| Jobs | Active, Needs attention, History | Inspect, cancel and retry current durable work. |
| Settings | Settings, Pipelines, Models, setup | Retain preferences, backends, credentials, and management actions. |
| Help | Offline help, About | Remain available before opening a library. |

## Clarified decisions

Store recent folders and restorable destinations in local desktop preferences.
Keep navigation history and focus in memory. Use only existing runtime reads
to revalidate restored context. Never serialize active media handles, secrets,
or app operation callbacks. Open and creation use the existing workspace and
setup authority. Preserve the previous view until selection succeeds.

## Sequence

1. Add the typed shell destinations, navigation history and workspace chooser.
2. Bind native commands and route the existing views and handoffs through them.
3. Verify isolation and recovery with two libraries, and run both packaged
   visual journeys. Keep job outcome redesign and management decomposition in
   their linked follow-up issues.

## Constitution check

The shared runtime still owns archive operations, document versions, playback
authority and jobs. Desktop preferences are local presentation state. No catalog,
graph or release compatibility change is required. Use the delivered interface
kit through the existing consumer.
