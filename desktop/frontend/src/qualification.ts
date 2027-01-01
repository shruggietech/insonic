// SPDX-License-Identifier: Apache-2.0
import { result, RuntimeError, type NativeBridge, type Obj } from './client';
import { flushSync } from 'react-dom';
import {desktopDensityGeometry} from './density';
import timing from '../../../internal/qualificationtiming/policy.json';

const qualificationOrigins = new WeakMap<object, number>();
export async function qualificationProgress(
  bridge: NativeBridge,
  stage: string,
  clock: () => number = () => performance.now(),
): Promise<boolean> {
  const observed = clock();
  let origin = qualificationOrigins.get(bridge);
  if (origin === undefined) { origin = observed; qualificationOrigins.set(bridge, origin); }
  if (bridge.QualificationProgress)
    return bridge.QualificationProgress(stage, Math.max(0, observed - origin));
  return (await bridge.QualificationStep?.(stage)) ?? false;
}

// Explicit qualification only. Production operations keep their own configured
// deadlines. Inject clocks/turns in regressions without waiting for wall time.
export async function qualificationWait(
  condition: () => boolean | Promise<boolean>,
  message: string | (() => string),
  timeout = timing.frontend_seconds * 1000,
  options: { clock?: () => number; turn?: () => Promise<void>; signal?: AbortSignal } = {},
): Promise<void> {
  const clock = options.clock ?? (() => performance.now());
  const turn = options.turn ?? (() => new Promise<void>((resolve) => setTimeout(resolve, 40)));
  const deadline = clock() + timeout;
  while (true) {
    options.signal?.throwIfAborted();
    const completed = await condition();
    options.signal?.throwIfAborted();
    const observed = clock();
    if (completed && observed <= deadline) return;
    if (observed >= deadline)
      throw new Error(typeof message === 'function' ? message() : message);
    await turn();
  }
}

async function helpStage(bridge: NativeBridge, stage: string): Promise<void> {
  await qualificationProgress(bridge, stage);
}
export function runQualificationOnce(
  run: () => Promise<void>,
): () => Promise<void> {
  let pending: Promise<void> | undefined;
  return () => (pending ??= Promise.resolve().then(run));
}
export function mediaDiagnostics(media: HTMLMediaElement | null): string {
  if (!media) return 'media-element=missing';
  const errors = ['none', 'aborted', 'network', 'decode', 'unsupported-source'];
  const code = media.error?.code ?? 0;
  // Browser error messages and currentSrc can contain source URLs. Report
  // only bounded numeric state and known error categories during qualification.
  return `readyState=${media.readyState},networkState=${media.networkState},error=${code}(${errors[code] ?? 'unknown'}),buffered=${media.buffered.length},duration=${Number.isFinite(media.duration) && media.duration > 0 ? 'positive' : 'unavailable'}`;
}
// A hidden WebView can clamp setTimeout to one second. Yield through the
// message task queue so React can commit each action without accumulating those
// background timer delays. Both ports are closed before the turn resolves.
export function qualificationTurn(): Promise<void> {
  return new Promise((resolve) => {
    const channel = new MessageChannel();
    channel.port1.onmessage = () => {
      channel.port1.close();
      channel.port2.close();
      resolve();
    };
    channel.port2.postMessage(null);
  });
}
export function qualificationAction(action: () => void): void {
  flushSync(action);
}
export async function qualificationValue(
  control: HTMLInputElement | HTMLSelectElement | HTMLTextAreaElement,
  value: string,
  timeout = timing.frontend_seconds * 1000,
): Promise<void> {
  if (control instanceof HTMLSelectElement) {
    await qualificationWait(() => [...control.options].some((option) => option.value === value), 'Requested select option did not load.', timeout);
  }
  const prototype = control instanceof HTMLSelectElement ? HTMLSelectElement.prototype
    : control instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  qualificationAction(() => {
    Object.getOwnPropertyDescriptor(prototype, 'value')!.set!.call(control, value);
    control.dispatchEvent(new Event('input', { bubbles: true }));
    control.dispatchEvent(new Event('change', { bubbles: true }));
  });
  await qualificationTurn();
}
// Mounting includes the asynchronous workspace Show call. Cold runner startup
// uses the same bounded readiness window as the rest of the native journey.
export async function qualificationMounted(timeout = timing.frontend_seconds * 1000): Promise<void> {
  const ready = () => !!document.querySelector('[data-bb-host="wails"]') &&
    !!document.querySelector('form') && !!document.querySelector('[aria-label="Library controls"]');
  await qualificationWait(ready, 'Desktop screens did not mount.', timeout, { turn: () => new Promise<void>((resolve) => setTimeout(resolve, 20)) });
}
// A webview may leave play() pending while media is outside its viewport.
// Bound startup separately so failed decode produces diagnostics before quit.
export async function qualificationPlay(media: HTMLMediaElement, timeout = timing.playback_seconds * 1000): Promise<void> {
  let timer: ReturnType<typeof setTimeout> | undefined;
  try {
    await Promise.race([media.play(), new Promise<never>((_, reject) => {
      timer = setTimeout(() => reject(new DOMException('Playback startup timed out.', 'TimeoutError')), timeout);
    })]);
  } finally { if (timer !== undefined) clearTimeout(timer); }
}
// Runs only during the explicit native qualification mode. Every write below
// goes through the same mounted controls and shared operations as ordinary use.
export async function qualifyDesktop(bridge: NativeBridge): Promise<Obj> {
  let stage = 'Load qualification fixtures';
  try {
    return await qualifyJourney(bridge, (value) => {
      stage = value;
    });
  } catch (error) {
    throw new Error(
      `[${stage}] ${error instanceof Error ? error.message : 'Unknown failure.'}`,
    );
  }
}
async function qualifyJourney(
  bridge: NativeBridge,
  stage: (value: string) => void,
): Promise<Obj> {
  if (!bridge.NativeQualificationData)
    throw new Error('Qualification fixtures unavailable.');
  const fixtures = result(await bridge.NativeQualificationData());
  if (!fixtures.audio_path || !fixtures.video_path || !fixtures.subtitle_path)
    throw new Error('Committed media fixtures unavailable.');
  const response = await bridge.Show();
  const workspace = response.workspace_id;
  const call = async (operation: string, item_id = '', data?: Obj) => {
    const response = await bridge.Operate({
      operation,
      workspace_id: workspace,
      ...(item_id ? { item_id } : {}),
      ...(data === undefined ? {} : { data }),
    });
    if (response.error)
      throw new RuntimeError(response.error.code,
        `${operation}: ${response.error.code}: ${response.error.message}`,
      );
    return result(response);
  };
  const wait = async (
    condition: () => boolean | Promise<boolean>,
    message: string | (() => string),
    timeout = timing.frontend_seconds * 1000,
  ) => {
    await qualificationWait(condition, message, timeout);
  };
  const isLibraryConflict = (alert: Element) => !!alert.closest('[aria-label="Library controls"]') &&
    alert.textContent?.trim() === 'The library changed. Refresh to recalculate these results.';
  const libraryConflict = () => [...document.querySelectorAll('[role=alert]')]
    .some(alert => !!alert.getClientRects().length && isLibraryConflict(alert));
  const idle = async (allowLibraryConflict = false) => {
    await qualificationTurn();
    await wait(
      () => ![...document.querySelectorAll('[role=status]')].some(status =>
        status.getClientRects().length && status.textContent?.startsWith('Working')),
      'UI operation did not finish.',
    );
    const error = [...document.querySelectorAll('[role=alert]')].find(d =>
      d.getClientRects().length && !(allowLibraryConflict && isLibraryConflict(d)));
    if (error) throw new Error(error.textContent ?? 'UI failure.');
  };
  const button = (text: string) => {
    const b = [...document.querySelectorAll('button')].find(
      (b) => b.textContent === text && b.getClientRects().length > 0,
    );
    if (!b) throw new Error(`Missing control: ${text}`);
    return b;
  };
  const click = async (text: string, allowLibraryConflict = false) => {
    stage(`Click ${text}`);
    await wait(() => {
      const control = [...document.querySelectorAll('button')].find(
        (candidate) => candidate.textContent === text && candidate.getClientRects().length > 0,
      );
      if (!control || control.disabled || !control.getClientRects().length)
        return false;
      const style = window.getComputedStyle(control);
      return style.visibility !== 'hidden' && style.visibility !== 'collapse';
    }, `Control did not become visible and enabled: ${text}`);
    qualificationAction(() => button(text).click());
    await idle(allowLibraryConflict);
  };
  const field = (label: string) => {
    const l = [...document.querySelectorAll('label')].find(
      (l) => l.textContent === label && l.getClientRects().length > 0,
    );
    const control = l && document.getElementById(l.htmlFor);
    return control instanceof HTMLInputElement ||
      control instanceof HTMLSelectElement ||
      control instanceof HTMLTextAreaElement
      ? control : undefined;
  };
  const fill = async (label: string, value: string) => {
    stage(`Fill ${label}`);
    await wait(() => !!field(label), `Field did not become visible: ${label}`);
    await qualificationValue(field(label)!, value);
  };
  const flags: Obj = {};
  const goTo = async (name: string) => {
    const target = [...document.querySelectorAll<HTMLButtonElement>('.desktop-view-rail button')]
      .find(control => control.textContent === name && !!control.getClientRects().length);
    if (target) {
      qualificationAction(() => target.click());
      await idle();
    } else {
      await fill('Go to view', name);
      await idle();
    }
  };
  const manage = async (name: string) => {
    await goTo(name === 'Speakers' || name === 'Terms' ? 'People & Terms' : 'Settings');
    await click(name === 'Pipelines' ? 'Processing & pipelines' : name === 'Models' ? 'Models & providers' : name);
  };
  const requireLibraryMatches = async (condition: () => boolean, message: string) => {
    await wait(async () => {
      if (!libraryConflict()) return condition();
      // A second catalog write can race the refresh itself.
      await click('Refresh library', true);
      return false;
    }, message);
  };
  desktopDensityGeometry();
  stage('Wait for mounted Library initialization');
  await idle();
  if (fixtures.restored_fixture !== true) throw new Error('The native journey did not open the restored fixture.');
  const decodeAt = async (selector: string, seconds: number, usePlayerControls = false) => {
    const playback = () => document.querySelector<HTMLMediaElement>(selector);
    await wait(() => {
      const media = playback();
      if (media?.error) throw new Error(`Source decode rejected: ${mediaDiagnostics(media)}.`);
      return !!media && media.readyState >= 1 && Math.abs(media.currentTime - seconds) < 0.05;
    }, () => `Source clock did not resolve: ${mediaDiagnostics(playback())}.`, timing.playback_seconds * 1000);
    const media = playback()!;
    media.muted = true;
    media.scrollIntoView({block: 'center'});
    if (usePlayerControls) await click('Start playback');
    else await qualificationPlay(media);
    await wait(() => media.currentTime > seconds + 0.05, 'Source playback did not decode.', timing.playback_seconds * 1000);
    if (usePlayerControls) {
      await click('Pause playback');
      if (!media.paused) throw new Error('The visible Pause playback control did not pause its source.');
    } else media.pause();
    return media;
  };
  await qualificationProgress(bridge, 'daily-find');
  await click('Explore');
  await click('Find');
  await fill('Search phrase', 'birch canoe');
  await fill('Known speaker', fixtures.find_speaker_id);
  await click('Search passages');
  const passages = [...document.querySelectorAll('table')].find(table => table.caption?.textContent === 'Matching passages');
  if (!passages?.textContent?.includes('Qualification narrator') || !passages.textContent.includes('Qualification audio'))
    throw new Error('Find did not return the known speaker, phrase and original recording.');
  await click('Play passage');
  const match = await decodeAt('audio[aria-label="Matching recording audio"]', 0);
  const matchURL = match.currentSrc;
  await click('Play passage');
  await wait(() => document.querySelector('audio[aria-label="Matching recording audio"]') === match &&
    match.currentSrc === matchURL && Math.abs(match.currentTime) < 0.05, 'Repeated seek did not reuse the same verified player.');
  flags.ui_daily_find = 'passed';

  await qualificationProgress(bridge, 'daily-answer');
  await click('Ask');
  await fill('Question', 'What did the recordings say about the birch canoe and searching for someone?');
  await click('Ask question');
  await wait(() => document.body.textContent?.includes('Evidence from 2 source groups') === true,
    'Ask did not report the two independent source groups.');
  const work = (await call('work.list', '', {limit: 100})).items.find((item: Obj) => item.kind === 'answers.request');
  if (!work?.work_id && !work?.id) throw new Error('The answer job is missing from durable work.');
  const accepted = await call('work.show', work.work_id ?? work.id);
  const answer = await call('answers.show', accepted.result.answer_id);
  const citations = answer.answer.answer.claims.flatMap((claim: Obj) => claim.citations ?? []);
  const expectedSources = new Map([[fixtures.audio_id, 'Qualification audio'], [fixtures.video_id, 'Qualification video']]);
  if (!answer.accepted || answer.freshness !== 'current' || answer.answer.independent_families !== 2 ||
    citations.length !== expectedSources.size || new Set(citations.map((citation: Obj) => citation.reference.recording_id)).size !== 2)
    throw new Error('The accepted local answer did not retain exactly two distinct citations.');
  let previousSource: HTMLMediaElement | undefined;
  for (const citation of citations) {
    const title = expectedSources.get(citation.reference.recording_id);
    if (!title) throw new Error('An exact-copy alias contributed independent answer evidence.');
    const start = Number(citation.reference.source.start_us) / 1_000_000;
    const whole = Math.floor(start);
    const time = `${Math.floor(whole / 60)}:${String(whole % 60).padStart(2, '0')}`;
    await click(`Play ${title} at ${time}`);
    const played = await decodeAt('[aria-label="Answer source audio"], [aria-label="Answer source video"]', start);
    if (played === previousSource) throw new Error('Distinct citations reused one source player.');
    previousSource = played;
  }
  await call('recordings.assemble', fixtures.audio_id, {subtitle_format: 'srt',
    turns: [{label: 'qualification corrected voice', start_us: 0, end_us: 3_000_000}]});
  await click('Refresh answer');
  await wait(() => document.body.textContent?.includes('The sources of this saved answer have changed.') === true &&
    ![...document.querySelectorAll('button')].some(b => b.textContent?.startsWith('Play Qualification ')),
  'Ask still offered playback after its source changed.');
  flags.ui_daily_answer = 'passed';

  await qualificationProgress(bridge, 'daily-originals');
  await click('Library');
  await click('Recordings');
  await click('Open Qualification audio');
  await click('Metadata & originals');
  await click('Show original files');
  await wait(() => document.body.textContent?.includes('speech.flac') === true &&
    document.body.textContent?.includes('qualification-renamed.flac') === true, 'The restored original and its renamed occurrence did not render.');
  await click('Save qualification-renamed.flac as');
  await wait(async () => result(await bridge.NativeQualificationData!()).exported_original_verified === true,
    'The desktop save did not produce the expected original bytes.');
  await click('Back to recordings');
  await click('Open Qualification legacy');
  await click('Metadata & originals');
  await click('Show original files');
  await wait(() => document.body.textContent?.includes('No exact original is available for this recording.') === true,
    'The legacy recording did not disclose that its exact original is unavailable.');
  flags.ui_daily_originals = 'passed';

  const initialJobs=await call('work.list','',{limit:100});const initialImportIDs=new Set(initialJobs.items.filter((j:Obj)=>j.kind==='media.import').map((j:Obj)=>j.work_id??j.id));
  await qualificationProgress(bridge, 'import-presets');
  await click('Import presets');await fill('Preset name','Qualification import');await fill('Preset timezone','UTC');await click('Create preset');
  const savedPresets=await call('import-presets.list','',{limit:100});const savedPreset=savedPresets.items.find((p:Obj)=>p.name==='Qualification import');
  if(!savedPreset?.id)throw new Error('Mounted preset did not persist.');
  await fill('Preset timezone','Europe/London');await click('Save preset');
  const editedPreset=await call('import-presets.show','',{selection:savedPreset.id});
  if(editedPreset.revision<=savedPreset.revision||editedPreset.options.timezone!=='Europe/London')throw new Error('Mounted preset update did not persist.');
  flags.ui_import_presets='passed';
  await click('Library');await click('Import recordings');await fill('Saved import preset',savedPreset.id);
  const distinctLabel = [...document.querySelectorAll('label')].find(
    (l) => l.textContent === 'Create a distinct library entry for this source',
  );
  const distinct =
    distinctLabel && document.getElementById(distinctLabel.htmlFor);
  if (distinct instanceof HTMLInputElement && !distinct.checked) {
    qualificationAction(() => distinct.click());
    await idle();
  }
  for (const [kind, path] of [
    ['audio', fixtures.audio_path],
    ['video', fixtures.video_path],
  ]) {
    await qualificationProgress(bridge, 'library-import');
    await fill('Media path or URL', path);
    await fill('Title', `Desktop qualification ${kind}`);
    await fill(
      'Transcript path or URL',
      kind === 'audio' ? fixtures.subtitle_path : '',
    );
    await click('Import');
    stage(`Wait for ${kind} import job`);
    let importState = 'not observed';
    await wait(async () => {
      const jobs = await call('work.list', '', { limit: 100 });
      const imports = jobs.items.filter((j: Obj) => j.kind === 'media.import');
      // These fields describe controlled fixture execution without logging its
      // source paths, payloads, result documents or credentials.
      importState = JSON.stringify(imports.slice(0, 4).map((j: Obj) => ({
        state: j.state, phase: j.phase, error: j.error,
        generation: j.generation, lease_until: j.lease_until,
      })));
      if (imports.some((j: Obj) => ['failed', 'cancelled'].includes(j.state)))
        throw new Error(`Media import fixture terminated: ${importState}`);
      return imports.length > 0 && imports.every((j: Obj) => j.state === 'succeeded');
    }, () => `Media import fixture did not succeed: ${importState}`);
    await qualificationProgress(bridge, 'daily-import-outcome');
    await wait(() => document.querySelector('[aria-label="Import progress"]')?.textContent?.includes('Original verified') === true,
      'Import progress did not disclose the verified original.');
    await click('Open recording');
    await wait(() => document.querySelector('[aria-label="Recording details"] h2')?.textContent ===
      `Desktop qualification ${kind}`, 'The imported recording did not open.');
    desktopDensityGeometry();
    await qualificationProgress(bridge, `${kind}-playback`);
    await click('Play recording audio');
    stage(`Wait for ${kind} playback metadata`);
    const playbackElement = () =>
      document.querySelector<HTMLAudioElement>('[aria-label="Recording details"] audio');
    await wait(
      () => {
        const media = playbackElement();
        if (media?.error)
          throw new Error(
            `${kind} playback rejected: ${mediaDiagnostics(media)}.`,
          );
        return !!media && media.readyState >= 1 && media.duration > 0;
      },
      () =>
        `${kind} playback metadata unavailable: ${mediaDiagnostics(playbackElement())}.`,
    );
    const element = playbackElement()!;
    element.muted = true;
    element.scrollIntoView({block:'center'});
    await idle();
    const before = element.currentTime;
    stage(`Decode and play ${kind}`);
    try {
      await qualificationPlay(element);
    } catch (error) {
      throw new Error(
        `${kind} play() rejected (${error instanceof DOMException ? error.name : 'operation-failed'}): ${mediaDiagnostics(element)}.`,
      );
    }
    await wait(
      () => element.currentTime > before + 0.05,
      () =>
        `${kind} decoding/playback did not advance: ${mediaDiagnostics(element)}.`,
      timing.playback_seconds * 1000,
    );
    element.pause();
    flags[`ui_${kind==='video'?'video_source_audio':kind}_playback`] = 'passed';
    if (kind === 'audio') {
      await qualificationProgress(bridge, 'metadata-date');
      await click('Metadata & originals');
      await click('Inspect raw metadata and dates');
      if (!document.querySelector('details[open]'))
        throw new Error('Metadata details did not render.');
      await fill('Origination date', '1961-01-20');
      await click('Save date correction');
      if(document.body.textContent?.includes('Verify identity and reconnect')) throw new Error('Canonical audio exposed reference relocation.');
      flags.ui_metadata_date = 'passed';
      await qualificationProgress(bridge, 'assembly');
      await click('Transcript');
      await fill('Turn label', 'Qualification voice');
      await fill('Turn start milliseconds', '2500');
      await fill('Turn end milliseconds', '2600');
      await click('Add turn');
      await click('Assemble current recording');
      if (
        !document.querySelector('table caption') ||
        !document.body.textContent?.includes('Current source-linked cues')
      )
        throw new Error('Current cues unavailable.');
      flags.ui_current_assembly = 'passed';
      await qualificationProgress(bridge, 'cue-seek');
      const seek = [...document.querySelectorAll('button')].find(
        (b) =>
          b.textContent?.startsWith('Seek ') && b.textContent?.endsWith(' ms'),
      );
      if (!seek) throw new Error('Source cue seek unavailable.');
      const cueSeconds =
        Number(seek.textContent!.match(/Seek (\d+) ms/)![1]) / 1000;
      qualificationAction(() => seek.click());
      stage('Seek current source cue');
      await idle();
      await wait(() => {
        const audio = document.querySelector('audio');
        return (
          !!audio &&
          audio.readyState >= 1 &&
          Math.abs(audio.currentTime - cueSeconds) < 0.02
        );
      }, 'Cue seek did not reach its original-source time.');
      await click('Seek speaker span');
      await wait(() => {
        const audio = document.querySelector('audio');
        return (
          !!audio &&
          audio.readyState >= 1 &&
          Math.abs(audio.currentTime - 2.5) < 0.02
        );
      }, () => {
        const audio = document.querySelector('audio');
        return `Speaker span seek did not reach 2.5 source seconds: time=${audio?.currentTime ?? 'missing'},` + mediaDiagnostics(audio);
      });
      flags.ui_cue_seek = 'passed';
    }
    await click('Back to import');
  }
  flags.ui_library_import = 'passed';
  const importJobs = await call('work.list', '', {limit: 100});
  const admissionIDs = new Map<string, string>();
  for (const job of importJobs.items.filter((item: Obj) => item.kind === 'media.import' && !initialImportIDs.has(item.work_id ?? item.id))) {
    const id = job.work_id ?? job.id;
    const shown = await call('work.show', id);
    const outcomes = await call('work.results', id, {limit: 25});
    const item = outcomes.items[0];
    if (!shown.result?.items?.every((result: Obj) => result.selection?.preset_id === savedPreset.id &&
      result.selection.options.timezone === 'Europe/London') || outcomes.items.length !== 1 ||
      item?.original_preservation !== 'verified' || !item.media_id) {
      throw new Error('Mounted import did not retain the selected preset and verified item result.');
    }
    const recording = await call('media.show', item.media_id);
    admissionIDs.set(recording.title, id);
  }
  const videoAdmissionID = admissionIDs.get('Desktop qualification video');
  if (!videoAdmissionID || !admissionIDs.has('Desktop qualification audio') || admissionIDs.size !== 2)
    throw new Error('The two mounted imports did not resolve to their recorded media titles.');
  const showsJob = (id: string) => {
    const job = document.querySelector('[aria-label="Jobs controls"] [aria-label="Job details"]');
    return job?.querySelector('[aria-label="Job ID"]')?.textContent === id;
  };
  await click('Open import job');
  await wait(() => showsJob(videoAdmissionID), 'The import outcome did not open the exact durable video import job.');
  await goTo('Library');
  await click('Import presets');
  await click('Edit Qualification import');
  await fill('Import processing pipeline', fixtures.processing_pipeline_id);
  await click('Save preset');
  await click('Library');
  await click('Import recordings');
  await fill('Saved import preset', savedPreset.id);
  const createDistinct = document.getElementById(distinctLabel?.htmlFor ?? '') ?? [...document.querySelectorAll('label')]
    .find(label => label.textContent === 'Create a distinct library entry for this source')?.control;
  if (createDistinct instanceof HTMLInputElement && !createDistinct.checked) {
    qualificationAction(() => createDistinct.click());
    await idle();
  }
  await fill('Media path or URL', fixtures.audio_path);
  await fill('Transcript path or URL', fixtures.subtitle_path);
  await fill('Title', 'Desktop qualification processing');
  await click('Import');
  await click('Open processing job');
  const importsAfter = await call('work.list', '', {limit: 100});
  const priorImports = new Set(importJobs.items.map((item: Obj) => item.work_id ?? item.id));
  const pendingImport = importsAfter.items.find((item: Obj) => item.kind === 'media.import' && !priorImports.has(item.work_id ?? item.id));
  if (!pendingImport) throw new Error('The elected import result is unavailable.');
  const resultPage = await call('work.results', pendingImport.work_id ?? pendingImport.id, {limit: 25});
  const childID = resultPage.items[0]?.queued_job_ids?.[0];
  if (!childID) throw new Error('The saved fixture did not queue a processing child.');
  await wait(() => showsJob(childID), 'The import result did not open the exact durable processing job.');
  flags.ui_daily_import_outcome = 'passed';
  await goTo('Library');
  await click('Import presets');await click('Edit Qualification import');await click('Delete preset');const remaining=await call('import-presets.list','',{limit:100});if(remaining.items.some((p:Obj)=>p.id===savedPreset.id))throw new Error('Mounted preset deletion failed.');
  await click('Library');
  await qualificationProgress(bridge, 'terms');
  await manage('Terms');
  await fill('Canonical term', 'Qualification terminology');
  await fill('Term variants', 'Fixture spelling');
  await click('Save term');
  if (
    !document
      .querySelector('[aria-label="Terms controls"] table')
      ?.textContent?.includes('Qualification terminology')
  )
    throw new Error('Term did not persist.');
  flags.ui_terms = 'passed';
  await qualificationProgress(bridge, 'speakers');
  await click('Speakers');
  await fill('Speaker name', 'Qualification person');
  await fill('Aliases', 'Fixture alias');
  await click('Save speaker and aliases');
  if (
    !document
      .querySelector('[aria-label="Speakers controls"] table')
      ?.textContent?.includes('Qualification person')
  )
    throw new Error('Speaker did not persist.');
  stage('Verify persisted speaker identity and aliases');
  const identities = await call('speakers.list', '', { limit: 100 });
  const identity = identities.items.find(
    (item: Obj) => item.speaker.name === 'Qualification person',
  );
  if (!identity?.speaker.id)
    throw new Error('Saved speaker absent from the native identity catalog.');
  const person = await call('speakers.show', identity.speaker.id);
  if (
    person.speaker.id !== identity.speaker.id ||
    person.speaker.name !== 'Qualification person' ||
    !person.aliases.some(
      (alias: Obj) =>
        alias.text === 'Fixture alias' &&
        alias.speaker_id === person.speaker.id &&
        alias.id,
    )
  )
    throw new Error(
      'Current native speaker identity or alias association did not persist.',
    );
  await click('Edit Qualification person');
  const aliasLabel = [...document.querySelectorAll('label')].find(
    (label) => label.textContent === 'Aliases',
  );
  const aliases = aliasLabel && document.getElementById(aliasLabel.htmlFor);
  if (
    !(aliases instanceof HTMLTextAreaElement) ||
    aliases.value !== 'Fixture alias'
  )
    throw new Error('Persisted aliases did not populate the speaker editor.');
  await click('Edit Qualification narrator');
  await click('Evidence & source audio');
  await click('Inspect current speaker evidence');
  if (![...document.querySelectorAll('caption')].some(node => node.textContent === 'Current speaker corpus' &&
      node.getClientRects().length)) throw new Error('Speaker source evidence is missing.');
  await click('Biography');
  await click('Read saved biography');
  const savedBiography = await call('speakers.biography', fixtures.find_speaker_id);
  const biographyText = document.body.textContent ?? '';
  if (
    savedBiography.speaker_id !== fixtures.find_speaker_id ||
    savedBiography.biography.facts[0]?.evidence[0]?.source_id !== savedBiography.biography.sources[0]?.id ||
    !['Saved café biography', 'Narrated a generated fixture', 'local:fixture notes', 'Generated narration']
      .every((text) => biographyText.includes(text)) ||
    [...document.querySelectorAll('a')].some((link) => link.textContent?.includes('local:fixture notes'))
  )
    throw new Error('Restored speaker biography or its literal source did not render.');
  await click('Speaker models');
  const managePersonModels = button('Manage models for this person');
  await click('Manage models for this person');
  if (field('Speaker model identity filter')?.value !== fixtures.find_speaker_id)
    throw new Error('Models did not filter to the selected speaker.');
  await click('Return to Speakers');
  if (document.activeElement !== managePersonModels ||
      button('Speaker models').getAttribute('aria-current') !== 'page')
    throw new Error('The Models return lost speaker detail or focus.');
  flags.ui_speakers = 'passed';
  await qualificationProgress(bridge, 'rosters');
  await click('Library');
  await click('Recordings');
  await click('Refresh library');
  await click('Open Desktop qualification video');
  await click('People');
  await fill('Roster speaker references',person.speaker.id);await click('Apply roster edit');
  if(!document.body.textContent?.includes('Qualification person'))throw new Error('Declared roster identity missing.');
  const libraries=await call('media.list','',{limit:100});const target=libraries.items.find((item:Obj)=>item.title==='Desktop qualification video');
  if(!target?.id)throw new Error('Replacement target missing.');
  const declared=await call('recordings.roster.show',target.id);
  if(!declared.declared||declared.members.length!==1||declared.members[0].id!==person.speaker.id)throw new Error('Declared roster authority missing.');
  await click('Clear roster');
  if(!document.body.textContent?.includes('Explicitly empty roster'))throw new Error('Explicit empty roster missing.');
  flags.ui_rosters='passed';
  const clearedRoster=await call('recordings.roster.show',target.id);
  await qualificationProgress(bridge, 'audio-replacement');
  await click('Import recordings');
  await fill('Saved import preset', '');
  await fill('Title', '');
  await fill('Transcript path or URL', '');
  const targetLabel=[...document.querySelectorAll('label')].find(l=>l.textContent==='Target existing recording audio');
  const targetControl=targetLabel&&document.getElementById(targetLabel.htmlFor);if(!(targetControl instanceof HTMLInputElement))throw new Error('Target audio control missing.');targetControl.click();await idle();
  await fill('Existing recording ID or exact title',target.id);await fill('Media path or URL',fixtures.video_path);
  const replaceLabel=[...document.querySelectorAll('label')].find(l=>l.textContent==='Replace current audio');
  const replaceControl=replaceLabel&&document.getElementById(replaceLabel.htmlFor);if(!(replaceControl instanceof HTMLInputElement))throw new Error('Replacement election missing.');qualificationAction(() => replaceControl.click());await idle();
  await fill('Existing transcript policy','clear');await fill('Existing roster policy','retain');await click('Import');
  await wait(async()=>{const jobs=await call('work.list','',{limit:100});return jobs.items.filter((j:Obj)=>j.kind==='media.import').every((j:Obj)=>j.state==='succeeded')},'Audio replacement did not finish.');
  const replaced=await call('recordings.show',target.id);const retained=await call('recordings.roster.show',target.id);
  if(replaced.recording?.state!=='untranscribed'||retained.revision!==clearedRoster.revision||retained.members.length!==0)throw new Error('Replacement/roster current authority missing.');
  flags.ui_audio_replacement='passed';
  await qualificationProgress(bridge, 'pipelines');
  await manage('Pipelines');
  await fill('Pipeline name', 'Qualification connected route');
  await fill('Preset', 'connected');
  for (const stage of ['recognition', 'diarization']) {
    await fill(`${stage} endpoint`, 'http://127.0.0.1:9/fixture');
    await fill(`${stage} remote model`, 'qualification-no-inference');
  }
  await click('Save pipeline');
  await click('Inspect elected stages and context');
  if (!document.body.textContent?.includes('not-probed'))
    throw new Error('Pipeline inspection missing.');
  flags.ui_pipelines = 'passed';
  await qualificationProgress(bridge, 'jobs');
  await click('Jobs');
  await click('History');
  await click('Refresh jobs');
  const inspect = () => [...document.querySelectorAll('button')].find(
    (b) => b.textContent === 'Inspect job' && b.getClientRects().length,
  );
  await wait(() => !!inspect(), 'Durable jobs missing.');
  qualificationAction(() => inspect()?.click());
  stage('Inspect durable job');
  await wait(() => !!document.querySelector('[aria-label="Job details"] [aria-label="Job ID"]'),
    'Durable job did not finish loading.');
  flags.ui_jobs = 'passed';
  await qualificationProgress(bridge, 'explore-calendar');
  await click('Library');
  await click('Timeline');
  await wait(() => !![...document.querySelectorAll('label')].find(label =>
    label.textContent === 'Timeline date' && label.getClientRects().length), 'Library Timeline missing.');
  flags.ui_explore_calendar='passed';
  await qualificationProgress(bridge, 'explore-query');
  await click('Explore');
  await click('Saved Queries');
  await fill('Search operation','text-search');
  await click('Run current query');
  if(!document.body.textContent?.includes('Current query results'))throw new Error('Current query result table missing.');
  await fill('Saved query title','Qualification current evidence');
  await click('Save query version');
  flags.ui_explore_query='passed';
  await qualificationProgress(bridge, 'query-assistance');
  await fill('Assistance prompt','List current recordings');
  await click('Suggest query');
  if(!document.body.textContent?.includes('Deterministic current media suggestion')||!document.querySelector('[aria-label="Complete proposed query"]'))throw new Error('Complete assistance suggestion missing.');
  await click('Load proposal into editor');
  await click('Run current query');
  await click('Save query version');
  await click('Assist and run query');
  if(!document.body.textContent?.includes('Executed current query.'))throw new Error('Elected assistance execution missing.');
  await click('Save query version');
  flags.ui_query_assistance='passed';
  await qualificationProgress(bridge, 'explore-graph');
  await fill('Search operation','graph-view');
  await click('Run current query');
  if(!document.querySelector('[aria-label^="Evidence graph"]')||!document.body.textContent?.includes('Accessible graph nodes'))throw new Error('Graph and accessible table missing.');
  await click('Save graph layout');
  flags.ui_explore_graph='passed';
  await qualificationProgress(bridge, 'settings');
  await goTo('Settings');
  await click('Appearance & accessibility');
  if (!document.querySelector('.view-heading h1')?.getClientRects().length ||
      !document.querySelector('.settings-scope')?.getClientRects().length)
    throw new Error('Settings lost its view title or scope in the refreshed shell.');
  const previousAppearance = (await call('settings.show')).sections.appearance;
  await call('settings.set', '', {
    section: 'appearance', revision: previousAppearance.revision,
    value: { theme: 'dark', reduced_motion: true },
  });
  await fill('Theme preference', 'light');
  qualificationAction(() => button('Save appearance').click());
  await wait(() => [...document.querySelectorAll('button')].some(control =>
    control.textContent === 'Reload appearance' && control.getClientRects().length),
  'The settings conflict did not offer a reload.');
  if (field('Theme preference')?.value !== 'light')
    throw new Error('A settings conflict did not retain the draft and offer a reload.');
  await click('Reload appearance');
  if (field('Theme preference')?.value !== 'dark')
    throw new Error('Settings reload did not read the current revision.');
  await fill('Theme preference', 'light');
  await click('Save appearance');
  if (!document.documentElement.classList.contains('bb-light')) throw new Error('Theme preference not applied.');
  await click('Library & storage');
  if (!button('Reopen setup').getClientRects().length) throw new Error('Library setup is not discoverable in Settings.');
  await click('Credentials');
  if (field('Credential backend')?.value !== 'session') {
    await fill('Credential backend', 'session');
    await click('Select credential backend');
  }
  const credentialID = 'b7babb21-403e-4fe9-83dc-45d2e48c7fbe';
  const syntheticValue = 'qualification-credential-local-only';
  await fill('Credential reference ID', credentialID);
  await fill('New credential value', syntheticValue);
  await click('Add credential');
  await click('Status credential');
  if (field('New credential value')?.value || document.body.textContent?.includes(syntheticValue) ||
      !document.querySelector('[aria-label="Credentials"]')?.textContent?.includes('configured'))
    throw new Error('Credential status did not preserve protected input and redacted output.');
  await click('Delete credential');
  const credentialHelp = button('Help with credentials');
  await click('Help with credentials');
  const helpFrame = () => document.querySelector<HTMLIFrameElement>('iframe[title="Installed offline documentation"]');
  await wait(() => helpFrame()?.contentDocument?.URL.endsWith('/secrets/index.html') === true &&
    !!helpFrame()?.contentDocument?.querySelector('h1'), 'The installed credentials topic did not load.');
  await click('Close documentation');
  if (document.activeElement !== credentialHelp) throw new Error('Contextual help did not restore keyboard focus.');
  flags.ui_settings = 'passed';
  await qualificationProgress(bridge, 'model-references');
  await click('Models & providers');
  const manifest=fixtures.model_manifest;
  if(!manifest||!fixtures.model_id||!fixtures.model_catalog_url)throw new Error('Synthetic model fixtures unavailable.');
  for(const [label,value] of [['Model name',manifest.name],['Model version',manifest.model_version],['Upstream revision',manifest.upstream_revision],['Model license',manifest.license],['Model capability','transcription']])await fill(label,value);
  const loopbackLabel=[...document.querySelectorAll('label')].find(l=>l.textContent==='Model file uses explicit loopback HTTP');
  const loopback=loopbackLabel&&document.getElementById(loopbackLabel.htmlFor);
  if(!(loopback instanceof HTMLInputElement))throw new Error('Missing loopback model source control.');
  if(!loopback.checked){qualificationAction(() => loopback.click());await idle();}
  for(const file of manifest.files){
    for(const [label,value] of [['Model file role',file.role],['Model file source URL',file.url],['Model file SHA-256',file.sha256],['Model file byte size',String(file.size)]])await fill(label,value);
    await click('Add pinned file');
  }
  const visibleModelState = (state: string) => [...document.querySelectorAll('table')].some(table =>
    table.caption?.textContent === 'Managed model installations' && table.getClientRects().length &&
    [...table.rows].some(row => row.cells[0]?.textContent === manifest.name && row.cells[2]?.textContent === state));
  await click('Register model manifest');
  await wait(() => visibleModelState('registered'), 'Managed installations did not show the registered model.');
  await fill('Model alias name','native-speech');
  await fill('Exact model target JSON',JSON.stringify({kind:'base',id:fixtures.model_id,operation:'transcription'}));
  await click('Save model alias');
  await fill('Model source name','native-source');
  await fill('Model source configuration JSON',JSON.stringify({url:fixtures.model_catalog_url,local_http:true}));
  await click('Save model source');
  const sources=await call('models.source.list','',{limit:100});
  const source=sources.items.find((item:Obj)=>item.name==='native-source');
  if(!source)throw new Error('Native configured model source missing.');
  await fill('Discovery source',source.id);await click('Discover source models');
  await fill('Model reference','source:native-source/tiny');await click('Resolve model reference');
  await fill('Model reference','native-speech');await click('Resolve model reference');
  await click('Download pinned model');
  await wait(() => visibleModelState('available'), 'Managed installations did not show the downloaded model.');
  await click('Resolve model reference');
  const selected=await call('models.resolve','',{reference:'native-speech',operation:'transcription'});
  if(!selected.compatible||selected.target.id!==fixtures.model_id||selected.state!=='available')throw new Error('Native reference did not retain its exact verified model.');
  flags.ui_model_references='passed';
  const observeCompact = async (view: string) => {
    stage(`Check ${view} compact controls`);
    const selector = view === 'Setup' ? '[aria-label="First-run setup"]' :
      view === 'Pipelines' ? '[aria-label="Processing & pipelines"]' :
      view === 'Models' ? '[aria-label="Models & providers"]' : `[aria-label="${view} controls"]`;
    const content = () => document.querySelector<HTMLElement>(selector);
    const focusTarget = () => [...(content()?.querySelectorAll<HTMLButtonElement>('button:not(:disabled)') ?? [])]
      .find(node => node.getClientRects().length > 0 && (view !== 'Settings' || node.textContent === 'Save appearance'));
    await wait(() => !!focusTarget(), `The ${view} view did not show an enabled control.`);
    desktopDensityGeometry();
    const current = content()!;
    const action=focusTarget()!;
    action.focus();if(document.activeElement!==action)throw new Error('Workflow action could not receive keyboard focus.');
    const input=[...current.querySelectorAll<HTMLInputElement>('.desktop-selection input[type="checkbox"]:not(:disabled)')]
      .find(node => node.getClientRects().length > 0);
    if(input){
      const label=input.closest('label'),before=input.checked;
      if(!label||label.control!==input)throw new Error('Workflow selection label missing.');
      qualificationAction(()=>label.click());await qualificationTurn();
      if(input.checked===before)throw new Error('Workflow label did not activate its checkbox.');
      qualificationAction(()=>label.click());await qualificationTurn();
      if(input.checked!==before)throw new Error('Workflow selection did not restore its value.');
      input.focus();if(document.activeElement!==input)throw new Error('Workflow selection could not receive keyboard focus.');
    }
  };
  for (const view of ['Jobs', 'Pipelines', 'Models', 'Settings', 'Library']) {
    if (view === 'Pipelines' || view === 'Models') await manage(view);
    else {
      await goTo(view);
      if (view === 'Settings') await click('Appearance & accessibility');
    }
    await observeCompact(view);
  }
  await goTo('Settings');
  await click('Library & storage');
  await click('Reopen setup');
  await observeCompact('Setup');
  await click('Set up later');
  flags.ui_compact_density='passed';
  await qualificationProgress(bridge, 'visual-library');
  await goTo('Library');
  await click('Overview', true);
  await wait(() => !!document.querySelector('.overview-facets')?.getClientRects().length,
    'Library Overview did not show its grouped catalog facets.');
  desktopDensityGeometry();
  stage('Read two pages from one Library revision');
  let recordingCount = 0;
  await wait(async () => {
    try {
      const overview = await call('timeline.library', '', { view: 'overview' });
      const pageOptions = { view: 'recordings', limit: 1, expected_revision: overview.catalog_revision };
      const firstPage = await call('timeline.library', '', pageOptions);
      if (firstPage.items.length !== 1 || !firstPage.next_id || firstPage.total !== overview.total)
        throw new Error('The catalog summary and first recording page disagree.');
      const nextPage = await call('timeline.library', '', { ...pageOptions, after_id: firstPage.next_id });
      if (nextPage.items.length !== 1 || nextPage.items[0].id === firstPage.items[0].id || nextPage.total !== overview.total)
        throw new Error('The catalog continuation did not retain its expected recording count and cursor.');
      recordingCount = overview.total;
      return true;
    } catch (error) {
      // Finish acknowledgments from the preceding imports can advance the
      // revision. Repeat a whole read on conflict, retaining each page check.
      if (error instanceof RuntimeError && error.code === 'conflict') return false;
      throw error;
    }
  }, 'The Library could not finish two pages at a single catalog revision.');
  const allRecordings = `All recordings (${recordingCount})`;
  await click('Refresh library', true);
  await requireLibraryMatches(() => [...document.querySelectorAll<HTMLButtonElement>('[aria-label="Library controls"] button')]
    .some(control => control.textContent === allRecordings && !!control.getClientRects().length),
    'The refreshed Overview count did not appear.');
  button(allRecordings).focus();
  await click(allRecordings, true);
  const libraryPanel = () => document.querySelector('[aria-label="Library controls"] [aria-labelledby="library-view-title"]');
  await wait(() => libraryPanel()?.querySelector('h2') === document.activeElement,
    () => `The filtered list did not take focus after selecting an Overview count (focused: ${document.activeElement?.tagName} ${document.activeElement?.textContent?.trim().slice(0, 50)}).`);
  await requireLibraryMatches(() => document.body.textContent?.includes(`${recordingCount} of ${recordingCount} matching recordings loaded.`) === true,
    'The Overview count did not open its expected recording list.');
  if (!libraryPanel()?.querySelector('[role="status"]')?.textContent?.includes('matching recordings loaded'))
    throw new Error('The filtered Library count was not exposed as a status.');
  await click('Back to overview');
  await click('Browse timeline');
  await fill('Timeline scale', 'day');
  await fill('Timeline date', '1961-01-20');
  const jan20 = await call('timeline.library', '', {
    view: 'timeline', from: '1961-01-01', through: '1961-01-31', group_by: 'day',
  });
  const expectedDay = jan20.buckets.find((bucket: Obj) => bucket.from === '1961-01-20');
  if (!expectedDay?.count) throw new Error('The saved origination date is missing from the fixture catalog.');
  await click(`1961-01-20 (${expectedDay.count})`, true);
  const list = () => document.querySelector('table[aria-label="Library recordings"]') ??
    [...document.querySelectorAll('table')].find(table => table.caption?.textContent === 'Library recordings');
  await requireLibraryMatches(() => list()?.textContent?.includes('Desktop qualification audio') === true &&
    list()?.textContent?.includes('Desktop qualification video') === false,
    'The selected day did not match the saved recording.');
  await click('Open Desktop qualification audio');
  await click('Transcript');
  await click('Seek speaker span');
  await decodeAt('[aria-label="Recording details"] audio', 2.5, true);
  await click('Back to recordings');
  await requireLibraryMatches(() => document.activeElement?.textContent === 'Open Desktop qualification audio' &&
    list()?.textContent?.includes('Desktop qualification video') === false,
    'Playback return did not restore the filtered row and focus.');
  await click('Back to timeline');
  await wait(() => field('Timeline date')?.value === '1961-01-20' &&
    field('Timeline scale')?.value === 'day',
    'The timeline did not restore its date and scale on return.');
  // Playback can advance catalog authority. Request current counts before
  // starting a second drill-down, as a user can after returning to the chart.
  await click('Refresh library', true);
  const timelineTable = () => [...document.querySelectorAll<HTMLElement>('[aria-label="Library controls"] summary')]
    .find(control => control.textContent === 'Timeline table' && control.getClientRects().length > 0);
  await requireLibraryMatches(() => !!timelineTable(), 'The refreshed timeline table did not appear.');
  const tableToggle = timelineTable();
  if (!tableToggle) throw new Error('The timeline table has no accessible disclosure.');
  qualificationAction(() => tableToggle.click());
  await click('Browse 1961-01-20', true);
  await requireLibraryMatches(() => list()?.textContent?.includes('Desktop qualification audio') === true &&
    list()?.textContent?.includes('Desktop qualification video') === false,
    'The timeline table action did not open the expected recording.');
  await click('Back to timeline');
  flags.ui_visual_library = 'passed';

  await qualificationProgress(bridge, 'relationships');
  await manage('Terms');
  await fill('Canonical term', 'as long as I can remember');
  await click('Save term');
  const terms = await call('terms.list', '', { limit: 100 });
  const term = terms.items.find((item: Obj) => item.canonical === 'as long as I can remember');
  if (!term) throw new Error('The late-citation term was not saved.');
  await call('graph.publish');
  const seed = await call('graph.neighborhood', '', { node: 'term:' + term.id });
  if (seed.graph_state !== 'current' || !seed.edges.some((edge: Obj) => edge.kind === 'mentions-term' &&
      edge.citation?.media_id === fixtures.video_id && edge.citation?.start_us === '18950000'))
    throw new Error('The term has no verified late connection to its source.');
  const termRow = [...document.querySelectorAll<HTMLTableRowElement>('[aria-label="Terms controls"] tr')]
    .find(row => row.cells[0]?.textContent === term.canonical);
  const startRelationships = termRow?.querySelector<HTMLButtonElement>('button:last-child');
  if (startRelationships?.textContent !== 'Explore relationships') throw new Error('The term has no relationship entry point.');
  qualificationAction(() => startRelationships.click());
  const graph = () => document.querySelector<SVGSVGElement>('[aria-label="Relationships"] .evidence-graph');
  const chooseGraphControl = async (prefix: string) => {
    const control = () => [...(graph()?.querySelectorAll<SVGElement>('[role="button"]') ?? [])]
      .find(node => node.getAttribute('aria-label')?.startsWith(prefix));
    await wait(() => !!control()?.getClientRects().length, `Missing graph control ${prefix}`);
    const target = control()!;
    target.focus();
    if (document.activeElement !== target) throw new Error('Graph control did not take keyboard focus.');
    qualificationAction(() => target.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true })));
    await idle();
    return target;
  };
  await chooseGraphControl("Expand I've been alone");
  const graphMention = await chooseGraphControl('Inspect connection: Mentions term, ');
  const connection = () => document.querySelector<HTMLElement>('[aria-label="Connection evidence"]');
  await wait(() => connection()?.textContent?.includes('0:18.95') === true, 'The graph did not expose its exact citation.');
  if (!connection()?.matches('.work-detail') || !graph()?.closest('.evidence-workspace'))
    throw new Error('The refreshed graph or evidence panel is missing.');
  const selectedMentionLabel = graphMention.getAttribute('aria-label');
  await click('List view');
  const relationTable = () => document.querySelector<HTMLTableElement>('[aria-label="Relationship connections"] table');
  const selectedConnections = () => [...(relationTable()?.querySelectorAll<HTMLButtonElement>('button[aria-pressed="true"]') ?? [])];
  const inspectMention = () => selectedConnections().find(control => control.getAttribute('aria-label') === selectedMentionLabel);
  await wait(() => Boolean(inspectMention()), () =>
    `The list did not expose the selected graph connection (table rows: ${relationTable()?.rows.length ?? 0}, selected controls: ${selectedConnections().length}).`);
  qualificationAction(() => inspectMention()!.click());
  await click('Play cited source');
  await decodeAt('[aria-label="Recording details"] audio, [aria-label="Recording details"] video', 18.95, true);
  await click('Back to Explore');
  if (!connection()?.textContent?.includes('0:18.95'))
    throw new Error('The return lost the selected relationship.');
  if (document.activeElement !== button('Play cited source'))
    throw new Error('Returning to Explore did not restore the citation action’s focus.');
  await click('Return to Terms');
  if (document.activeElement !== startRelationships || field('Canonical term')?.value !== term.canonical)
    throw new Error('Returning from Relationships lost the originating term or focus.');
  await click('Speakers');
  await click('Edit Qualification narrator');
  const speakerRelationships = button("Explore this person's relationships");
  await click("Explore this person's relationships");
  await wait(() => [...document.querySelectorAll('[aria-label="Relationships"] h3')].some(
    node => node.textContent === 'Qualification narrator' && node.getClientRects().length),
  'The speaker did not open as the current Relationships entity.');
  await click('Return to Speakers');
  if (document.activeElement !== speakerRelationships || field('Speaker name')?.value !== 'Qualification narrator')
    throw new Error('Returning from Relationships lost the originating speaker or focus.');
  flags.ui_management_views = 'passed';
  flags.ui_modernized_views = 'passed';

  await goTo('Explore');
  await click('Find');
  await fill('Known speaker', '');
  await fill('Search phrase', 'birch canoe');
  await click('Search passages');
  const selectPassage = (title: string) => {
    const table = [...document.querySelectorAll('table')].find(node => node.caption?.textContent === 'Matching passages');
    const row = [...(table?.rows ?? [])].find(item => item.cells[0]?.textContent === title);
    const action = [...(row?.querySelectorAll('button') ?? [])].find(element => element.textContent === 'Select for Ask');
    if (!action) throw new Error(`Missing matching passage from ${title}.`);
    qualificationAction(() => action.click());
  };
  selectPassage('Qualification audio');
  await fill('Search phrase', 'as long as I can remember');
  await click('Search passages');
  selectPassage('Qualification video');
  await click('Ask from selected passages');
  await fill('Question', 'What do the two selected sources say?');
  await click('Jobs');
  await click('Return to Explore');
  const question = [...document.querySelectorAll('textarea')].find(field => field.value === 'What do the two selected sources say?');
  if (!question?.getClientRects().length || !document.body.textContent?.includes('Using 2 selected passages'))
    throw new Error('Ask lost its question or selected scope after visiting Jobs.');
  await click('Find');
  const searchField = [...document.querySelectorAll('input')].find(field => field.value === 'as long as I can remember');
  if (!searchField?.getClientRects().length || !document.body.textContent?.includes('2 passages selected'))
    throw new Error('Find lost its search or selected evidence.');
  await click('Ask');
  await click('Ask question');
  await click('Play Qualification video at 0:18');
  await decodeAt('[aria-label="Answer source audio"], [aria-label="Answer source video"]', 18.95);
  await call('recordings.assemble', fixtures.video_id, { subtitle_format: 'srt',
    turns: [{ label: 'corrected relationship fixture', start_us: 18_000_000, end_us: 21_900_000 }] });
  await click('Refresh answer');
  await wait(() => document.body.textContent?.includes('The sources of this saved answer have changed.') === true &&
    ![...document.querySelectorAll('button')].some(node => node.textContent === 'Play Qualification video at 0:18'),
  'The obsolete late answer citation still allowed playback.');
  if (!question?.getClientRects().length || !document.body.textContent?.includes('Using 2 selected passages'))
    throw new Error('Obsolete evidence erased the question or selected context.');
  flags.ui_relationships = 'passed';

  stage('Verify workspace switch and native routing');
  const native = async (label: string) => {
    if (!await bridge.QualificationMenuAction?.(label)) throw new Error('Missing native menu command ' + label);
  };
  if (!fixtures.primary_path || !fixtures.alternate_id || !fixtures.primary_label || !fixtures.alternate_label)
    throw new Error('Workspace switch fixtures were not prepared.');
  const selectedSubsection = (label: string) => document.querySelector(
    `[aria-label="${label}"] [aria-current="page"]`,
  )?.textContent;
  await native('Library Timeline');
  await wait(() => selectedSubsection('Library views') === 'Timeline' &&
    document.querySelector('[aria-label="Library controls"]')?.getClientRects().length !== 0,
    'Native View menu did not open Timeline.');
  await native('Find Passages');
  await wait(() => selectedSubsection('Explore views') === 'Find' &&
    document.querySelector('[aria-label="Explore controls"]')?.getClientRects().length !== 0,
    'Native View menu did not open Find.');
  await native('Back');
  await wait(() => document.querySelector('[aria-label="Library controls"]')?.getClientRects().length !== 0,
    'Native Back did not restore Library.');
  await native('Forward');
  await wait(() => document.querySelector('[aria-label="Explore controls"]')?.getClientRects().length !== 0,
    'Native Forward did not restore Explore.');
  const { WindowGetSize, WindowSetSize, WindowShow, WindowHide } = window.runtime ?? {};
  if (!WindowGetSize || !WindowSetSize)
    throw new Error('Native window sizing is unavailable.');
  const showOnVirtualDisplay = fixtures.compact_virtual_display === true;
  if (showOnVirtualDisplay && (!WindowShow || !WindowHide))
    throw new Error('Virtual display visibility controls are unavailable.');
  const viewport = { width: innerWidth, height: innerHeight };
  const resizeViewport = async (width: number, height: number) => {
    let nextResize = 0;
    await wait(async () => {
      if (Math.abs(innerWidth - width) <= 1 && Math.abs(innerHeight - height) <= 1) return true;
      if (performance.now() >= nextResize) {
        const size = await WindowGetSize();
        WindowSetSize(size.w + width - innerWidth, size.h + height - innerHeight);
        // Let the native frame and the renderer settle before remeasuring.
        nextResize = performance.now() + 500;
      }
      return false;
    }, () => `Expected a ${width} by ${height} WebView, observed ${innerWidth} by ${innerHeight}.`);
  };
  const root = document.documentElement;
  const originalTextSize = root.style.fontSize;
  const normalTextSize = parseFloat(getComputedStyle(root).fontSize);
  const libraryName = () => document.querySelector('.active-library > span')?.textContent;
  const checkLibraryName = (expected: string) => {
    if (libraryName() !== expected) throw new Error('The header does not identify the active library.');
    desktopDensityGeometry();
  };
  checkLibraryName(fixtures.primary_label);
  try {
    stage('Resize the native WebView for compact library identity');
    // GTK applies size requests while the window is mapped. Expose only this
    // portion of the qualification in the runner-owned Xvfb session.
    if (showOnVirtualDisplay) WindowShow?.();
    root.style.fontSize = (normalTextSize * 2) + 'px';
    await resizeViewport(720, 600);
    if (parseFloat(getComputedStyle(root).fontSize) !== normalTextSize * 2)
      throw new Error('The compact WebView did not apply doubled text.');
    await document.fonts.ready;
    checkLibraryName(fixtures.primary_label);
    const viewSelector = document.querySelector<HTMLSelectElement>('.compact-navigation select');
    if (!viewSelector?.getClientRects().length) throw new Error('Compact navigation is hidden.');
    for (const control of [button('Change library'), viewSelector]) {
      control.focus();
      if (document.activeElement !== control)
        throw new Error('A compact header control could not receive keyboard focus.');
    }
    await native('Open Library…');
    await wait(async () => result(await bridge.NativeQualificationData!()).workspace_picker_remaining === 1,
      'Native Open did not reach the folder picker.');
    if ((await bridge.Show()).workspace_id !== workspace)
      throw new Error('Cancel changed the selected library.');
    checkLibraryName(fixtures.primary_label);
    await click('Change library');
    await fill('Workspace path', fixtures.alternate_path + '/missing');
    qualificationAction(() => button('Open workspace').click());
    await wait(() => document.querySelector('[aria-label="Library chooser"] [role="alert"]')?.textContent?.includes('could not be found') === true,
      'Missing library did not expose a correction.');
    if ((await bridge.Show()).workspace_id !== workspace)
      throw new Error('A rejected switch changed the selected library.');
    checkLibraryName(fixtures.primary_label);
    await click('Cancel library switch');
    await native('Open Library…');
    await wait(() => libraryName() === fixtures.alternate_label,
      'The alternate library was not selected.');
    checkLibraryName(fixtures.alternate_label);
    await wait(() => !![...document.querySelectorAll('button')].find(control =>
      control.textContent === 'All recordings (1)' && !!control.getClientRects().length),
      'The alternate library did not show its independent Overview.');
    const alternate = result(await bridge.Operate({ operation: 'media.list', workspace_id: fixtures.alternate_id, data: {limit: 10} }));
    if (alternate.items.length !== 1 || alternate.items[0].title !== 'Desktop qualification audio' ||
        alternate.items[0].id === fixtures.audio_id)
      throw new Error('The alternate catalog did not retain independent recording identity.');
    if ((await bridge.Operate({ operation: 'media.list', workspace_id: workspace })).error?.code !== 'workspace_mismatch')
      throw new Error('A previous workspace request crossed the switch.');
    await native('Library Timeline');
    await wait(() => selectedSubsection('Library views') === 'Timeline', 'The alternate library did not open Timeline.');
    await click('Change library');
    await click(fixtures.primary_label);
    await wait(() => libraryName() === fixtures.primary_label &&
      selectedSubsection('Explore views') === 'Find', 'Reopening the first library did not restore its last view.');
    if ((await bridge.Show()).workspace_id !== workspace)
      throw new Error('Recent libraries opened the wrong workspace.');
    checkLibraryName(fixtures.primary_label);
    stage('Restore the original native WebView viewport');
    root.style.fontSize = originalTextSize;
    await resizeViewport(viewport.width, viewport.height);
  } finally {
    root.style.fontSize = originalTextSize;
    if (showOnVirtualDisplay) WindowHide?.();
  }
  await qualificationProgress(bridge, 'compact-library-identity');
  flags.ui_library_switching = 'passed';

  await qualificationProgress(bridge, 'job-recovery');
  const details = () => document.querySelector('[aria-label="Job details"]');
  const inspectJob = async (id: string) => {
    const row = () => [...document.querySelectorAll<HTMLButtonElement>('button[aria-label]')]
      .find(control => control.getAttribute('aria-label') === `Inspect job ${id}` && control.getClientRects().length);
    await wait(() => !!row(), 'The expected durable job was absent from its group.');
    qualificationAction(() => row()!.click());
    await wait(() => details()?.textContent?.includes(id) === true, 'The wrong durable job opened.');
    await wait(() => document.activeElement === details()?.querySelector('h3'), 'The opened job did not receive keyboard focus.');
  };
  await goTo('Jobs');
  await click('Needs attention');
  await inspectJob(fixtures.interrupted_job_id);
  if (!details()?.textContent?.includes('Interrupted') || details()?.textContent?.includes('Retry this job'))
    throw new Error('Interrupted assembly did not disclose its recovery requirements.');
  await click('Cancel this job');
  await wait(async () => (await call('work.show', fixtures.interrupted_job_id)).state === 'cancelled',
    'Cancelling the recovered job did not persist.');

  const importWork = await call('media.import', '', {
    kind: 'import-manifest', schema_version: '1.9.0',
    items: [
      { source: fixtures.audio_path, title: 'Qualification recovery import', new_entry: true },
      { source: fixtures.audio_path + '.missing' },
    ],
  });
  const importID: string = importWork.work_id;
  let originalGeneration = 0;
  await wait(async () => {
    const work = await call('work.show', importID);
    if (work.state !== 'failed' || work.partial !== true) return false;
    originalGeneration = work.generation;
    return true;
  }, 'The mixed import did not retain partial results.');
  const initial = await call('work.results', importID, { limit: 25 });
  const admittedID = initial.items.find((item: Obj) => item.state === 'admitted')?.media_id;
  if (!admittedID || !initial.items.some((item: Obj) => item.state === 'failed'))
    throw new Error('The import lacked an accepted recording or a failed item.');
  await click('Refresh jobs');
  const nativeOperate = bridge.Operate;
  try {
    bridge.Operate = request => request.operation === 'work.results' && request.item_id === importID
      ? Promise.resolve({ workspace_id: workspace, error: { code: 'unavailable', message: 'Qualification readback interrupted.' } })
      : nativeOperate(request);
    await inspectJob(importID);
    await wait(() => details()?.textContent?.includes('Results are temporarily unavailable') === true,
      'Failed readback did not expose recovery.');
    if (!details()?.textContent?.includes('Partial outcome'))
      throw new Error('Readback failure hid the accepted import outcome.');
  } finally {
    bridge.Operate = nativeOperate;
  }
  qualificationAction(() => button('Refresh selected job').click());
  await wait(() => details()?.textContent?.includes(admittedID) === true &&
    !details()?.textContent?.includes('Results are temporarily unavailable'), 'Refreshing did not recover the existing outcome.');
  await click('Retry this job');
  await wait(async () => {
    const work = await call('work.show', importID);
    return work.generation > originalGeneration && work.state === 'failed' && work.partial === true;
  }, 'Retry did not settle on the original job.');
  const retried = await call('work.results', importID, { limit: 25 });
  if (retried.items.find((item: Obj) => item.state !== 'failed')?.media_id !== admittedID)
    throw new Error('Retry duplicated the accepted recording.');
  await click('Change library');
  await click(fixtures.alternate_label);
  await wait(() => libraryName() === fixtures.alternate_label,
    'The neighboring library did not open during job recovery.');
  await click('Change library');
  await click(fixtures.primary_label);
  await wait(() => showsJob(importID) && details()?.textContent?.includes('Partial outcome') === true,
    'Reopening the library did not restore the exact inspected job and outcome.');
  flags.ui_jobs_recovery = 'passed';

  await qualificationProgress(bridge, 'keyboard-help');
  for (const field of document.querySelectorAll('input,select,textarea'))
    if (
      ![...document.querySelectorAll('label')].some(
        (l) => l.htmlFor === field.id,
      )
    )
      throw new Error('Unlabeled control.');
  button('Library').focus();
  if (
    document.activeElement !== button('Library') ||
    !button('Offline help')
  )
    throw new Error('Keyboard/help controls missing.');
  await qualifyOfflineHelp(click,wait,button,String(result(await bridge.OpenHelp!()).version),bridge);
  flags.ui_keyboard_help = 'passed';
  flags.ui_offline_help_activation='passed';
  return flags;
}

export async function qualifyOfflineHelp(click:(label:string)=>Promise<void>,wait:(condition:()=>boolean|Promise<boolean>,message:string,timeout?:number)=>Promise<void>,button:(label:string)=>HTMLButtonElement,version:string,bridge:NativeBridge){
  await click('Offline help');
  const frame=()=>document.querySelector('iframe[title="Installed offline documentation"]') as HTMLIFrameElement|null;
  await wait(()=>frame()?.contentDocument?.readyState==='complete'&&!!frame()?.contentDocument?.querySelector('h1'),'Installed help did not render in the native view.');
  await helpStage(bridge, 'help-frame-ready');
  const doc=frame()!.contentDocument!;
  if(!doc.querySelector('h1')?.textContent?.includes('insonic v'+version))throw new Error('Installed documentation heading missing.');
  if(!doc.styleSheets.length)throw new Error('Installed help has no local styles.');
  if([...doc.images].some(image=>!image.complete||image.naturalWidth===0))throw new Error('Installed help image failed.');
  await doc.fonts?.ready;
  await helpStage(bridge, "help-fonts-ready");
  const view=frame()!.contentWindow!;
  let blocked=false;
  const violation=(event:SecurityPolicyViolationEvent)=>{if(event.effectiveDirective==='connect-src')blocked=true;};
  doc.addEventListener('securitypolicyviolation',violation);
  try{await view.fetch('https://offline.invalid/help-probe');}catch{}
  await wait(()=>blocked,'Help did not enforce its network-unavailable policy.');
  await helpStage(bridge, 'help-network-blocked');
  doc.removeEventListener('securitypolicyviolation',violation);
  const external=doc.createElement('a');external.href='https://offline.invalid/help-reference';external.textContent='Qualification explicit web reference';doc.body.append(external);
  external.click();
  await wait(async()=>result(await bridge.NativeQualificationData!()).help_reference===external.href,'Explicit help reference did not reach the native dispatcher.');
  await helpStage(bridge, "help-reference-dispatched");
  external.remove();
  if(!frame()?.contentDocument?.URL.includes('/assets/help/'))throw new Error('External reference navigated the offline frame.');
  const link=[...doc.querySelectorAll('a')].find(a=>a.textContent?.trim()==='CLI invocation and results');
  if(!link||!link.href.includes('/assets/help/'))throw new Error('Installed help local navigation missing.');
  link.click();
  await wait(()=>frame()?.contentDocument?.querySelector('h1')?.textContent?.includes('CLI invocation and results')??false,'Installed help local navigation failed.');
  await helpStage(bridge, 'help-navigation-complete');
  await click('Close documentation');
  if(document.activeElement!==button('Offline help'))throw new Error('Help close lost keyboard focus.');
  await helpStage(bridge, 'help-closed');
}

export async function qualifyHelpOnly(version:string,bridge:NativeBridge){
 const wait=async(condition:()=>boolean|Promise<boolean>,message:string,timeout=timing.native_ui_seconds*1000)=>qualificationWait(condition,message,timeout,{turn:qualificationTurn});
 const button=(label:string)=>{const found=[...document.querySelectorAll("button")].find(b=>b.textContent?.trim()===label);if(!found)throw new Error("Missing help button.");return found;};
 const click=async(label:string)=>{qualificationAction(()=>button(label).click());await qualificationTurn();};
 await wait(()=>!!document.querySelector(".help-action button"),"Help control did not mount.");
 await helpStage(bridge, 'help-control-ready');
 const control=button("Offline help"),rect=control.getBoundingClientRect();
 control.focus();
 if(document.activeElement!==control||rect.width>=300||control.tabIndex<0||control.closest("a"))throw new Error("Help control is not compact and keyboard focusable.");
 control.dispatchEvent(new KeyboardEvent('keydown', { key: 'F1', bubbles: true }));
 await wait(() => !!document.querySelector('iframe[title="Installed offline documentation"]'),
   'F1 did not open help before library selection.');
 await click('Close documentation');
 await qualifyOfflineHelp(click,wait,button,version,bridge);
 return {ui_offline_help_activation:"passed"};
}
