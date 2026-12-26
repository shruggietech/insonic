# S095 Focus People & Terms, Settings, and Help

Deliver [#302](https://github.com/shruggietech/insonic/issues/302) under
[#295](https://github.com/shruggietech/insonic/issues/295).

## Journeys

1. Open a person and find aliases, timed evidence, biography, and models.
   Inspect a model or its training job and return to the person. Open
   Relationships for a person or term and return to the same control.
2. Find the appropriate settings section and distinguish workstation appearance
   from the current library's configuration. Correct a save conflict and
   manage a credential without reading its stored value.
3. Open installed help from the library chooser and from a management task.
   Close it with the keyboard to return to the originating control.

## Requirements

- **FR-01** Keep Speakers and Terms with predictable selection and focus.
  Give an inspected speaker Identity & aliases, Evidence & source audio,
  Biography, and Speaker models. Keep terminology and recognition preview
  together. Reuse timed playback and exact graph entity IDs.
- **FR-02** Give Settings five named subsections with visible scope. Preserve
  each existing tool, adapter, worker, pipeline, model, provider, and
  credential action. Keep raw and specialized controls within their tasks.
- **FR-03** Open scoped model, person, job, settings, and help destinations
  from related actions and restore the prior view and focus on return.
  Never persist contextual IDs across workspace switches.
- **FR-04** Preserve revision checks and protected credential entry. A save
  conflict explains how to reload the latest section and reapply changes.
  Other section drafts survive that reload. Clear credential inputs on exit.
- **FR-05** Verify management routes, action discoverability, keyboard return,
  conflict recovery, credential redaction, Jobs recovery, and both visual
  journeys on packaged Windows and Linux. Apply #303 and #304 to the affected
  views and leave the full cross-view and assistive-technology audit to #304.

## Clarifications

- Use the current workspace as the authority for settings revisions, saved
  credentials, people, and models. Appearance controls the desktop window;
  its saved preference belongs to the library. Preserve that existing contract.
- Help uses the installed documentation and a known topic for a contextual
  link. General offline help and About remain reachable before library open.
