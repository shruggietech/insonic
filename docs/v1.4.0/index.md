# insonic v1.4.0

insonic accepts audio and video, preserves exact originals for managed imports, and prepares separate audio for playback and processing. Use the desktop app or CLI to find what was said, inspect known speakers and open the matching part of a recording.

v1.4.0 documents the prepared release candidate. Official product downloads have not been published; package availability and executed qualification are recorded in its candidate manifest.

## Start using the library

1. [Install on Windows](windows-installation.md) or choose another supported [package layout](desktop.md#native-package-layouts).
2. [Choose a library location and storage](setup.md#choose-a-location). You can start with the local defaults or select an S3 bucket while keeping SQLite on your computer.
3. Follow the everyday [desktop](desktop.md#everyday-library-use) or [CLI](cli.md#everyday-library-use) workflow to import, search and retrieve an original. [Set up local speech processing](processing-setup.md) when you want to process fresh recordings.
4. Make and test a [self-contained backup](storage.md#portable-backup-commands).

[Optional first-run setup](setup.md) covers editable library location, backend choice before provisioning, saved progress, processing/services and first import. Skip or defer any optional stage, then resume through either client.

[Local processing setup](processing-setup.md) covers managed environments, CPU and supported NVIDIA settings, verified model reuse, offline acquisition and task-specific readiness.

[CLI invocation and results](cli.md) covers contextual help, argument parsing, JSON files, output streams and durable failure inspection.

Focused contracts cover [import dates and metadata](ingestion.md), [media](media.md), [pipelines](pipelines.md), [subtitles](subtitles.md), [speakers](speakers.md), [speaker audio and models](voice-models.md), [queries](graph.md), [answer evidence and context](answers.md), [storage](storage.md), [catalog structure](schema.md), [JSON contracts](contracts.md), [credentials](security.md), [credential commands](secrets.md) and [downloaded models](models.md), [desktop behavior](desktop.md) and [development](development.md). The [glossary](glossary.md) defines technical vocabulary with learning and local usage links. The [changelog](changelog.md) records changes.

## The guiding outcome

A user adds media with original metadata and optional recording dates/subtitles, selects an understandable preset and receives a searchable library. Results link to the original media position and distinguish acoustic voices, named speakers, transcript wording and extracted assertions. The CLI exposes core operations and machine-readable results; the GUI wraps the shared runtime and provides a media timeline and saved graph views. Optional speaker-model training uses a corpus of valid current evidence references without interrupting ordinary library work.

```mermaid
flowchart TB
  Import[Audio or video with optional subtitles] --> Originals[Exact originals and source occurrences]
  Import[Audio or video with optional subtitles] --> Library[Canonical audio and captured source facts]
  Library --> Pipeline[User-selected local or hosted pipeline]
  Pipeline --> Cues[Correlated Cueson transcript and speaker evidence]
  Cues --> Query[Search and source-linked graph queries]
  Cues --> Corpus[Speaker-linked audio corpus]
  Corpus --> Training[Optional elected model training]
  Training --> Models[Versioned speaker models and CLI retrieval]
  Query --> CLI[CLI results]
  Query --> GUI[Desktop timeline and saved graph views]
```
