// SPDX-License-Identifier: Apache-2.0
import test from 'node:test';
import assert from 'node:assert/strict';
import { JSDOM } from 'jsdom';
import { readFileSync } from 'node:fs';
import { emptyLibrary, validateNativeRequest } from './contracts.mjs';
const testTiming = JSON.parse(readFileSync(new URL("../../../internal/qualificationtiming/policy.json", import.meta.url), "utf8"));
const dom = new JSDOM(
  '<!doctype html><html><body><div id="root"></div></body></html>',
  { url: 'http://wails.localhost' },
);
for (const key of [
  'window',
  'document',
  'HTMLElement',
  'HTMLInputElement',
  'HTMLTextAreaElement',
  'HTMLSelectElement',
  'Event',
  'MouseEvent',
])
  globalThis[key] = dom.window[key];
globalThis.IS_REACT_ACT_ENVIRONMENT = true;
window.matchMedia = () => ({
  matches: false,
  addEventListener() {},
  removeEventListener() {},
});
const { act, createElement } = await import('react');
const { createRoot } = await import('react-dom/client');
const { App } = await import('../.test-build/App.js');
const { appendCapture, Client, StaleResponse, rationalSeconds } =
  await import('../.test-build/client.js');
const { pipelinePayload, pipelineValues, speakerPayload, termPayload, uuid } =
  await import('../.test-build/forms.js');
const { runQualificationOnce, mediaDiagnostics } =
  await import('../.test-build/qualification.js');
const wid = 'aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa',
  mid = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb';
const tick = async () => {
  for (let i = 0; i < 3; i++)
    await act(() => new Promise((resolve) => setTimeout(resolve, 0)));
};
let root;
function mock() {
  const calls = [],
    terms = [],
    pipelines = [],
    speakers = [];
  const entry = {
    id: mid,
    revision: 1,
    title: 'Committed speech',
    mode:'reference',
    class: 'audio',
    digest: 'digest',
    dates: { precision: 'date-only', date: '1961-01-20' },
    availability: 'available',
  };
  const bridge = {
    calls,
    Show: async () => ({
      workspace_id: wid,
      result: { display_name: 'Fixture library' },
    }),
    SelectWorkspace: async (path, name, create) => {
      calls.push({ operation: 'select', path, name, create });
      return { result: { workspace_id: wid, display_name: name } };
    },
    Choose: async () => '/fixture.wav',
    Playback: async (...args) => {
      calls.push({ operation: 'Playback', args });
      return { result: { url: '/media/opaque', mime_type: 'audio/wav' } };
    },
    ClosePlayback: async () => ({ result: {} }),
    VerifyPlayback: async () => ({ result: { valid: true } }),
    Credential: async (args, input) => {
      calls.push({ operation: 'Credential', args, input });
      return { result: { state: 'configured' } };
    },
    CompleteSmoke: async () => {},
    Operate: async (request) => {
      const validation = validateNativeRequest(request);
      assert.equal(
        validation.valid,
        true,
        `${request.operation}: ${validation.errors}`,
      );
      calls.push(request);
      let result = { items: [], next_id: '' };
      if (request.operation === 'media.list') result.items = [entry];
      if (request.operation === 'timeline.library') result = {
        ...emptyLibrary(), total: 1, dated: 1, earliest: '1961-01-20', latest: '1961-01-20',
        by_media_type: { audio: 1 }, by_transcript: { ready: 1 },
        items: request.data.view === 'recordings' ? [{
          id: mid, title: entry.title, media_type: entry.class, transcript: 'ready',
        }] : [],
      };
      if (request.operation === 'media.show') result = entry;
      if(request.operation==='recordings.roster.show')result={recording_id:mid,declared:false,revision:0,members:[]};
      if (request.operation === 'media.metadata')
        result = {
          observations: [
            { family: 'container', tag: 'date', raw: '1961-01-20' },
          ],
        };
      if (request.operation === 'recordings.cues')
        result = {
          recording_id: mid,
          revision: 3,
          document_digest: '5'.repeat(64),
          voices: [{ id: mid, name: 'Voice 1' }],
          cues: [
            {
              ordinal: 0,
              id: 'cue1',
              text: 'Historical speech',
              timing: { start_milliseconds: '1250', end_milliseconds: '2500' },
              seek_seconds: 1.25,
              speaker_attributions: [],
            },
          ],
          next_ordinal: null,
        };
      if (request.operation === 'pipelines.list') result.items = pipelines;
      if (request.operation === 'pipelines.set') {
        const p = { ...request.data.pipeline, revision: 1 };
        pipelines.push(p);
        result = p;
      }
      if (request.operation === 'pipelines.show')
        result = pipelines.find((p) => p.id === request.item_id);
      if (request.operation === 'pipelines.inspect')
        result = { reachability: 'not-probed' };
      if (request.operation === 'speakers.list')
        result.items = speakers.map((speaker) => ({
          speaker,
          aliases:
            calls.find(
              (c) => c.operation === 'speakers.set' && c.item_id === speaker.id,
            )?.data.aliases ?? [],
        }));
      if (request.operation === 'terms.list') result.items = terms;
      if (request.operation === 'terms.set') {
        const term = { ...request.data.term, revision: 1 };
        terms.push(term);
        result = term;
      }
      if (request.operation === 'terms.show')
        result = terms.find((t) => t.id === request.item_id);
      if (request.operation === 'speakers.set') {
        const speaker = { ...request.data.speaker, revision: 1 };
        speakers.push(speaker);
        result = { speaker, aliases: request.data.aliases };
      }
      if (request.operation === 'speakers.show') {
        const s = calls.find(
          (c) =>
            c.operation === 'speakers.set' && c.item_id === request.item_id,
        );
        result = {
          speaker: { ...s.data.speaker, revision: 1 },
          aliases: s.data.aliases,
        };
      }
      if (request.operation === 'settings.show')
        result = {
          sections: {
            media_tools: {
              revision: '1'.repeat(64),
              value: {},
              origin: 'package',
            },
            processing_tools: {
              revision: '2'.repeat(64),
              value: {},
              origin: 'package',
            },
            appearance: {
              revision: '3'.repeat(64),
              value: { theme: 'system', reduced_motion: false },
              origin: 'default',
            },
          },
          profiles: {
            storage: { adapter: 'filesystem' },
            catalog: { adapter: 'sqlite' },
            graph: { adapter: 'ladybug' },
          },
          credentials: { backend: 'native' },
        };
      if (request.operation === 'work.list')
        result.items = [
          {
            id: mid,
            kind: 'media.import',
            state: 'failed',
            phase: 'metadata',
            error: 'unavailable',
          },
        ];
      if (request.operation === 'work.show')
        result = { id: mid, state: 'failed', phase: 'metadata', generation: 1 };
      return { workspace_id: wid, result };
    },
  };
  return bridge;
}
async function mount(bridge, preservePreferences = false) {
  if (!preservePreferences) window.localStorage.clear();
  document.body.innerHTML = '<div id="root"></div>';
  root = createRoot(document.getElementById('root'));
  await act(async () => root.render(createElement(App, { bridge })));
  await tick();
}
async function unmount() {
  await act(async () => root.unmount());
}
function button(text) {
  const matching = [...document.querySelectorAll('button')].filter(b => b.textContent === text);
  const found = matching.find(b => !b.closest('[hidden]')) ?? matching[0];
  assert.ok(found, `Missing button ${text}`);
  return found;
}
async function click(text) {
  const group = {
    Speakers: 'People & Terms', Terms: 'People & Terms',
    'Appearance & accessibility': 'Settings', 'Library & storage': 'Settings',
    'Processing & pipelines': 'Settings', 'Models & providers': 'Settings', Credentials: 'Settings',
  }[text];
  if (group && ![...document.querySelectorAll('button')].some(b => b.textContent === text && !b.closest('[hidden]'))) {
    await act(async () => button(group).click());
    await tick();
  }
  await act(async () => button(text).click());
  await tick();
}
async function fill(label, value) {
  const l = [...document.querySelectorAll('label')].find(
    (l) => l.textContent === label,
  );
  assert.ok(l, `Missing field ${label}`);
  const control = document.getElementById(l.htmlFor);
  await act(async () => {
    const proto =
      control.tagName === 'SELECT'
        ? HTMLSelectElement.prototype
        : control.tagName === 'TEXTAREA'
          ? HTMLTextAreaElement.prototype
          : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value').set.call(control, value);
    control.dispatchEvent(new Event('input', { bubbles: true }));
    control.dispatchEvent(new Event('change', { bubbles: true }));
  });
}
function field(label) {
  const found = [...document.querySelectorAll('label')].find(
    (l) => l.textContent === label,
  );
  assert.ok(found, `Missing field ${label}`);
  return document.getElementById(found.htmlFor);
}
const mediaToolFixture = (directory) => ({
  kind: 'media-tools',
  schema_version: '1.9.0',
  ffprobe: {
    path: `${directory}/ffprobe.exe`,
    sha256: '7'.repeat(64),
    version: '1',
  },
  exiftool: {
    path: `${directory}/exiftool.exe`,
    sha256: '8'.repeat(64),
    version: '1',
  },
});
test('native HTML loads the standalone IIFE as a deferred classic script', () => {
  const html = readFileSync(
    new URL('../../index.html', import.meta.url),
    'utf8',
  );
  const page = new JSDOM(html);
  const script = page.window.document.querySelector(
    'script[src="/assets/bundle/app.js"]',
  );
  assert.ok(script);
  assert.equal(script.type, '');
  assert.equal(script.defer, true);
  const bundle = readFileSync(
    new URL('../../assets/bundle/app.js', import.meta.url),
    'utf8',
  );
  assert.match(bundle, /^"use strict";\(\(\)=>\{/);
});
test('fixture readiness and DOM event start exactly one qualification journey', async () => {
  let runs = 0,
    finish;
  const start = runQualificationOnce(async () => {
    runs++;
    await new Promise((resolve) => {
      finish = resolve;
    });
  });
  const fixturesReady = start(),
    domReady = start();
  assert.equal(fixturesReady, domReady);
  await Promise.resolve();
  assert.equal(runs, 1);
  finish();
  await Promise.all([fixturesReady, domReady]);
  await start();
  assert.equal(runs, 1);
});

test('qualification waiting crosses the former deadline but retains expiry and earlier cancellation', async () => {
  const { qualificationWait } = await import('../.test-build/qualification.js');
  let elapsed = 0;
  const clock = () => elapsed;
  const turn = async () => { elapsed += 40000; };
  await qualificationWait(() => elapsed >= 40000, 'slow healthy operation', 120000, { clock, turn });
  assert.equal(elapsed, 40000);
  elapsed = 0;
  await assert.rejects(qualificationWait(() => false, 'new bound expired', 120000, { clock, turn }), /new bound expired/);
  assert.equal(elapsed, 120000);
  elapsed = 0;
  const cancellation = new AbortController();
  await assert.rejects(qualificationWait(() => false, 'deadline', 120000, {
    clock, signal: cancellation.signal,
    turn: async () => { elapsed = 1000; cancellation.abort(new Error('earlier cancellation')); },
  }), /earlier cancellation/);
  assert.equal(elapsed, 1000);
  elapsed = 0;
  await qualificationWait(() => true, 'immediate completion', 120000, { clock, turn });
  assert.equal(elapsed, 0);
});

test('qualification observations use a distinct monotonic frontend clock and do not log inputs', async () => {
  const { qualificationProgress } = await import('../.test-build/qualification.js');
  const calls = [];
  const bridge = { QualificationProgress: async (...args) => { calls.push(args); return true; } };
  let elapsed = 100;
  assert.equal(await qualificationProgress(bridge, 'module', () => elapsed), true);
  elapsed += 36000;
  await qualificationProgress(bridge, 'help-open-returned', () => elapsed);
  assert.deepEqual(calls, [['module', 0], ['help-open-returned', 36000]]);
  const legacy = { QualificationStep: async (stage) => stage === 'fixtures' };
  assert.equal(await qualificationProgress(legacy, 'fixtures', () => elapsed), true);
});
test('qualification media diagnostics distinguish transport and decode states without URLs or browser error text', () => {
  const diagnostic = mediaDiagnostics({
    readyState: 0,
    networkState: 3,
    duration: NaN,
    buffered: { length: 0 },
    error: { code: 4, message: 'Forbidden private source URL /do-not-log' },
    currentSrc: 'wails://private-source/do-not-log',
  });
  assert.equal(
    diagnostic,
    'readyState=0,networkState=3,error=4(unsupported-source),buffered=0,duration=unavailable',
  );
  assert.equal(diagnostic.includes('do-not-log'), false);
  assert.match(
    mediaDiagnostics({
      readyState: 1,
      networkState: 2,
      duration: 3,
      buffered: { length: 1 },
      error: { code: 3 },
    }),
    /error=3\(decode\).*duration=positive/,
  );
  assert.equal(mediaDiagnostics(null), 'media-element=missing');
});
test('opaque native contexts create RFC 4122 v4 identities from cryptographic random bytes', () => {
  const descriptors = Object.getOwnPropertyDescriptors(crypto);
  let calls = 0;
  Object.defineProperty(crypto, 'randomUUID', {
    configurable: true,
    value: undefined,
  });
  Object.defineProperty(crypto, 'getRandomValues', {
    configurable: true,
    value: (bytes) => {
      calls++;
      assert.ok(bytes instanceof Uint8Array);
      assert.equal(bytes.length, 16);
      return bytes.fill(0xff);
    },
  });
  try {
    assert.equal(uuid(), 'ffffffff-ffff-4fff-bfff-ffffffffffff');
    assert.equal(calls, 1);
  } finally {
    for (const key of ['randomUUID', 'getRandomValues']) {
      if (descriptors[key])
        Object.defineProperty(crypto, key, descriptors[key]);
      else delete crypto[key];
    }
  }
});
test('workspace and selection generations reject delayed responses', async () => {
  let resolve;
  const client = new Client({
    Operate: () =>
      new Promise((r) => {
        resolve = r;
      }),
  });
  client.select(wid);
  const pending = client.call('media.show', mid);
  client.select(mid);
  resolve({ workspace_id: wid, result: {} });
  await assert.rejects(pending, StaleResponse);
  client.select(wid);
  const p = client.call('media.show', mid);
  client.invalidate();
  resolve({ workspace_id: wid, result: {} });
  await assert.rejects(p, StaleResponse);
});
test('shared failure envelope never appears as successful state', async () => {
  const client = new Client({
    Operate: async () => ({
      workspace_id: wid,
      error: { code: 'conflict', message: 'Refresh revision' },
    }),
  });
  client.select(wid);
  await assert.rejects(
    client.call('terms.set', mid, {}),
    (e) => e.code === 'conflict',
  );
});
test('payloads preserve CAS and discard fields incompatible with changed route', () => {
  const previous = {
    id: mid,
    revision: 7,
    configuration: {
      recognition: {
        mode: 'hosted',
        endpoint: 'https://old.example',
        credential_id: wid,
      },
      quality: {},
    },
  };
  const values = {
    name: 'Local',
    preset: 'local',
    recognition_mode: 'local',
    diarization_mode: 'local',
    recognition_model: mid,
    diarization_model: mid,
    recognition_device: 'cpu',
    diarization_device: 'cpu',
    language: 'en',
    hints: '',
    quality: false,
  };
  const payload = pipelinePayload(values, previous);
  assert.equal(payload.expected_revision, 7);
  assert.equal(payload.pipeline.configuration.recognition.endpoint, undefined);
  assert.equal(payload.pipeline.configuration.recognition.model_id, mid);
  const term = termPayload(
    {
      canonical: 'Test',
      variants: '',
      language: '',
      context: '',
      state: 'active',
      speaker_id: '',
    },
    { id: mid, revision: 2 },
  );
  assert.equal(term.expected_revision, 2);
  assert.deepEqual(term.term.variants, []);
});
test('editing a local dialogue pipeline retains its window and batch elections', () => {
  const windows = { core_us: 120000000, context_us: 2000000, concurrency: 1 };
  const saved = {
    id: mid,
    name: 'Local dialogue',
    preset: 'local',
    revision: 4,
    configuration: {
      windows,
      recognition: { mode: 'local', model_id: mid },
      diarization: { mode: 'local', model_id: mid, diarization: { batch_size: 8 } },
    },
  };
  const values = { ...pipelineValues(saved), name: 'Renamed dialogue' };
  const updated = pipelinePayload(values, saved);
  assert.equal(updated.expected_revision, 4);
  assert.deepEqual(updated.pipeline.configuration.windows, windows);
  assert.equal(updated.pipeline.configuration.diarization.diarization.batch_size, 8);

  const hosted = pipelinePayload({ ...values, diarization_mode: 'hosted' }, saved);
  assert.equal(hosted.pipeline.configuration.diarization.diarization.batch_size, undefined);
});
test('rational seek conversion never manufactures timing for untimed or invalid evidence', () => {
  assert.equal(rationalSeconds('1250/1000'), 1.25);
  assert.equal(rationalSeconds('1/0'), null);
  assert.equal(rationalSeconds('-1'), null);
  assert.equal(rationalSeconds('9007199254740992'), null);
});
test('raw capture chunks retain exact nanoseconds and split UTF-8 without JSON number parsing', () => {
  const text = '{"name":"café","unix_ns":1791405973347928400}';
  const bytes = new TextEncoder().encode(text);
  const split = bytes.indexOf(0xc3) + 1;
  const page = (start, end) => ({
    encoding: 'base64',
    data: Buffer.from(bytes.slice(start, end)).toString('base64'),
    offset: start,
    next_offset: end,
    sha256: 'exactdigest',
  });
  const first = appendCapture(page(0, split));
  const final = appendCapture(page(split, bytes.length), first);
  assert.equal(final.text, text);
  assert.throws(
    () =>
      appendCapture(
        { ...page(split, bytes.length), sha256: 'replacement' },
        first,
      ),
    /capture changed/,
  );
});
test('speaker name edits preserve heterogeneous alias metadata and provenance', () => {
  const prior = {
    speaker: { id: mid, revision: 3 },
    aliases: [
      {
        id: wid,
        text: 'Alias',
        speaker_id: mid,
        language: 'fr',
        scope: 'archive',
        state: 'inactive',
        provenance: { basis: 'captured' },
      },
    ],
  };
  const payload = speakerPayload(
    {
      name: 'Renamed',
      aliases: 'Alias',
      language: '',
      scope: '',
      state: 'active',
    },
    prior,
  );
  assert.deepEqual(payload.aliases, prior.aliases);
});
test('rendered library detail/date/relocation/seek actions use original current authority', async () => {
  const bridge = mock();
  await mount(bridge);
  await click('Recordings');await click('Open Committed speech');
  assert.match(document.body.textContent, /Historical speech/);
  await click('Seek 1250 ms');
  const call = bridge.calls.find((c) => c.operation === 'Playback');
  assert.deepEqual(call.args, [mid, 1, 3, '5'.repeat(64)]);
  const audio = document.querySelector('audio');
  assert.ok(audio);
  await act(async () =>
    audio.dispatchEvent(new Event('loadedmetadata', { bubbles: true })),
  );
  assert.equal(audio.currentTime, 1.25);
  await fill('Origination date', '1961-01-20');
  await click('Save date correction');
  assert.deepEqual(
    bridge.calls.find((c) => c.operation === 'media.set-origin').data,
    { revision: 1, options: { originated_on: '1961-01-20' } },
  );
  await fill('New original path', '/moved.wav');
  await click('Verify identity and reconnect');
  assert.deepEqual(
    bridge.calls.find((c) => c.operation === 'media.relocate').data,
    { revision: 1, path: '/moved.wav' },
  );
  await unmount();
});
test('original playback for a fresh native entry passes no current-recording fence', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation === 'media.show')
      response.result = {
        id: mid,
        asset_id: wid,
        title: 'Committed speech',
    mode:'reference',
        class: 'audio',
        mode: 'reference',
        source_locator: '/fixture.wav',
        digest: '7'.repeat(64),
        size: 12500,
        original_publication_id: null,
        subtitle_publication_id: wid,
        duration_us: 1000000,
        facts: { streams: [] },
        metadata: { reports: [] },
        dates: { precision: 'date-only', date: '1961-01-20' },
        report_publication_ids: [],
        revision: 7,
        availability: 'available',
      };
    if (request.operation === 'recordings.cues')
      return {
        workspace_id: wid,
        error: { code: 'not_found', message: 'Current recording unavailable.' },
      };
    return response;
  };
  await mount(bridge);
  await click('Recordings');await click('Open Committed speech');
  assert.equal(document.querySelector('[role=alert]'), null);
  await click('Play recording audio');
  assert.deepEqual(bridge.calls.find((c) => c.operation === 'Playback').args, [
    mid,
    7,
    0,
    '',
  ]);
  assert.ok(document.querySelector('audio'));
  await unmount();
});
test('Library timeline drills into a revisioned page and restores focus after playback', async () => {
  const bridge = mock();
  const operate = bridge.Operate;
  const laterID = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
  let revised = false;
  bridge.Operate = async request => {
    const response = await operate(request);
    if (request.operation !== 'timeline.library') return response;
    const { view, after_id } = request.data;
    const base = {
      ...emptyLibrary(), total: 2, dated: 2, earliest: '1961-01-20', latest: '1961-02-01',
      by_media_type: { audio: 2 }, by_transcript: { ready: 1, untranscribed: 1 },
    };
    if (view === 'timeline') response.result = {
      ...base, buckets: [{ from: '1961-01-01', through: '1961-12-31', count: 2 }],
    };
    if (view === 'recordings') {
      assert.equal(request.data.expected_revision, 1);
      if (revised) return { error: { code: 'conflict', message: 'The catalog revision changed.' } };
      assert.equal(request.data.from, '1961-01-01');
      assert.equal(request.data.through, '1961-12-31');
      response.result = {
        ...base, next_id: after_id ? undefined : mid,
        items: [{
          id: after_id ? laterID : mid, title: after_id ? 'Approximate speech' : 'Committed speech',
          media_type: 'audio', transcript: after_id ? 'untranscribed' : 'ready',
          earliest: '1961-01-20', latest: after_id ? '1961-02-01' : '1961-01-20', approximate: !!after_id,
        }],
      };
    }
    return response;
  };
  await mount(bridge);
  try {
    assert.equal(button('Overview').getAttribute('aria-current'), 'page');
    await click('Browse timeline');
    await click('1961 (2)');
    const filtered = document.querySelector('[aria-labelledby="library-view-title"]');
    assert.equal(document.activeElement, filtered.querySelector('h2'));
    const status = filtered.querySelector('[role="status"]');
    assert.notEqual(status.getAttribute('aria-live'), 'off');
    assert.equal(status.textContent, '1 of 2 matching recordings loaded.');
    await click('Load more recordings');
    assert.equal(filtered.querySelector('[role="status"]'), status);
    assert.equal(status.textContent, '2 of 2 matching recordings loaded.');
    const row = button('Open Committed speech');
    await click('Open Committed speech');
    assert.equal(document.activeElement.textContent, 'Committed speech');
    await click('Transcript');
    await click('Seek 1250 ms');
    assert.equal(bridge.calls.find(value => value.operation === 'Playback').args[0], mid);
    await click('Back to recordings');
    assert.equal(document.activeElement, row);
    assert.match(document.body.textContent, /2 of 2 matching recordings loaded/);
    assert.match(document.body.textContent, /1961-01-20 to 1961-02-01/);
    await click('Back to timeline');
    assert.equal(button('Timeline').getAttribute('aria-current'), 'page');
    assert.equal(document.activeElement, button('1961 (2)'));
    await click('1961 (2)');
    await click('Open Committed speech');
    await click('Timeline');
    await click('1961 (2)');
    assert.equal(document.activeElement, filtered.querySelector('h2'));
    await click('Back to timeline');
    revised = true;
    await click('1961 (2)');
    assert.match(document.querySelector('[role=alert]').textContent, /The library changed/);
    assert.equal(document.body.textContent.includes('Approximate speech'), false);
  } finally { await unmount(); }
});
test('Library delivers completed recording counts once through the native announcer', async () => {
  const bridge = mock();
  const announcements = [];
  bridge.HasNativeStatusAnnouncements = async () => true;
  bridge.AnnounceLibraryCount = async (...count) => { announcements.push(count); };
  await mount(bridge);
  try {
    assert.deepEqual(announcements, []);
    await click('Dated (1)');
    const view = document.querySelector('[aria-labelledby="library-view-title"]');
    assert.equal(document.activeElement, view.querySelector('h2'));
    assert.equal(view.querySelector('[role="status"]').getAttribute('aria-live'), 'off');
    assert.deepEqual(announcements, [[1, 1]]);
    const refresh = button('Refresh library');
    refresh.focus();
    await click('Refresh library');
    assert.equal(document.activeElement, refresh);
    assert.deepEqual(announcements, [[1, 1], [1, 1]]);
    await click('Open Committed speech');
    await click('Back to recordings');
    assert.equal(document.activeElement, button('Open Committed speech'));
    assert.deepEqual(announcements, [[1, 1], [1, 1]]);
  } finally { await unmount(); }
});
test('Opening a restored copy discards the prior catalog view even when its workspace ID matches', async () => {
  const bridge = mock();
  const operate = bridge.Operate;
  let restored = false;
  bridge.SelectWorkspace = async path => {
    restored = true;
    return { workspace_id: wid, result: { workspace_id: wid, display_name: 'Restored copy', path } };
  };
  bridge.Operate = async request => {
    const response = await operate(request);
    if (restored && request.operation === 'timeline.library') response.result = emptyLibrary();
    return response;
  };
  await mount(bridge);
  try {
    assert.ok(button('All recordings (1)'));
    await click('Change library');
    await fill('Workspace path', 'C:/restored-fixture');
    await click('Open workspace');
    assert.equal(document.querySelector('.active-library > span').textContent, 'Restored copy');
    assert.match(document.body.textContent, /Your library is empty/);
    assert.equal(document.body.textContent.includes('All recordings (1)'), false);
  } finally { await unmount(); }
});
test('native menu routes share history with the visible shell and restore recording focus', async () => {
  const bridge = mock();
  let command;
  window.runtime = { EventsOn: (event, callback) => {
    if (event === 'library-view') command = callback;
    return () => {};
  } };
  await mount(bridge);
  const menu = async action => { await act(async () => command(action)); await tick(); };
  try {
    await menu('recordings');
    const row = button('Open Committed speech');
    row.focus();
    await click('Open Committed speech');
    assert.equal(document.activeElement.textContent, 'Committed speech');
    await menu('back');
    assert.equal(document.activeElement, row);
    await click('Forward');
    assert.equal(document.querySelector('[aria-label="Recording details"] h2').textContent, 'Committed speech');
    await menu('find');
    assert.equal(button('Find').getAttribute('aria-current'), 'page');
    await click('Back');
    assert.match(document.querySelector('[aria-label="Recording details"]').textContent, /Committed speech/);
    await click('Timeline');
    assert.equal(button('Forward').disabled, true);
  } finally {
    await unmount();
    delete window.runtime;
  }
});

test('native Edit commands keep clipboard writes and delayed paste scoped to the focused field', async () => {
  const bridge = mock();
  const copied = [], edited = [];
  let command, finishPaste;
  window.runtime = {
    EventsOn: (event, callback) => { if (event === 'library-view') command = callback; return () => {}; },
    ClipboardSetText: async text => { copied.push(text); return true; },
    ClipboardGetText: () => new Promise(resolve => { finishPaste = resolve; }),
  };
  document.execCommand = (...args) => { edited.push(args); return true; };
  await mount(bridge);
  try {
    await click('Change library');
    await fill('Workspace path', '/audio/archive');
    const path = field('Workspace path');
    path.focus();
    path.setSelectionRange(1, 6);
    await act(async () => command('edit:copy'));
    assert.deepEqual(copied, ['audio']);
    await act(async () => command('edit:paste'));
    button('Choose library folder').focus();
    await act(async () => finishPaste('changed'));
    assert.deepEqual(edited, []);
  } finally {
    await unmount();
    delete window.runtime;
    delete document.execCommand;
  }
});

test('library selection keeps the previous route on rejection and fences a pending old timeline', async () => {
  const bridge = mock();
  const alternate = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
  const prior = bridge.Operate;
  let completeOldTimeline;
  bridge.Show = async () => ({ workspace_id: wid, result: { display_name: 'First archive', path: '/first' } });
  bridge.Choose = async () => '';
  bridge.Operate = request => {
    if (request.workspace_id === alternate) {
      return Promise.resolve({ workspace_id: alternate, result: request.operation === 'timeline.library' ?
        emptyLibrary() : { sections: { appearance: { value: null } } } });
    }
    if (!completeOldTimeline && request.operation === 'timeline.library' && request.data.view === 'timeline') {
      return new Promise(resolve => { completeOldTimeline = resolve; });
    }
    return prior(request);
  };
  bridge.SelectWorkspace = async path => {
    if (path === '/first') return { workspace_id: wid, result: { display_name: 'First archive', path } };
    if (path === '/alternate') return { workspace_id: alternate, result: { display_name: 'Other archive', path } };
    return { error: { code: 'incompatible_version', message: 'Unsupported workspace version.' } };
  };
  await mount(bridge);
  try {
    await click('Timeline');
    assert.equal(typeof completeOldTimeline, 'function');
    await click('Change library');
    await click('Choose library folder');
    assert.match(document.querySelector('.active-library').textContent, /First archive/);
    await fill('Workspace path', '/unsupported');
    await click('Open workspace');
    assert.match(document.querySelector('[role=alert]').textContent, /compatible version/);
    await click('Cancel library switch');
    assert.equal(button('Timeline').getAttribute('aria-current'), 'page');
    await click('Change library');
    await fill('Workspace path', '/alternate');
    await click('Open workspace');
    await act(async () => completeOldTimeline({ workspace_id: wid,
      result: { ...emptyLibrary(), buckets: [{ from: '1900-01-01', through: '1900-12-31', count: 99 }] } }));
    await tick();
    assert.match(document.querySelector('.active-library').textContent, /Other archive/);
    assert.match(document.querySelector('[aria-label="Library controls"]').textContent, /Your library is empty/);
    assert.doesNotMatch(document.body.textContent, /1900 \(99\)/);
    await click('Change library');
    await click('First archive');
    assert.match(document.querySelector('.active-library').textContent, /First archive/);
    assert.equal(button('Timeline').getAttribute('aria-current'), 'page');
  } finally { await unmount(); }
});

test('reopening a retained catalog recovers an interrupted initial list read', async () => {
  const bridge = mock();
  const operate = bridge.Operate;
  let finish, loads = 0;
  bridge.Operate = async request => {
    const response = await operate(request);
    if (request.operation !== 'terms.list') return response;
    response.result.items = [{ id: mid, canonical: 'Archived vocabulary', state: 'active' }];
    if (++loads === 1) return new Promise(resolve => { finish = () => resolve(response); });
    return response;
  };
  await mount(bridge);
  try {
    await click('Terms');
    assert.equal(loads, 1);
    await click('Library');
    await act(async () => finish());
    await click('Terms');
    assert.equal(loads, 2);
    assert.match(document.querySelector('[aria-label="Terms controls"] table').textContent, /Archived vocabulary/);
  } finally { await unmount(); }
});
test('rendered import includes the published manifest discriminator and schema version', async () => {
  const bridge = mock();
  await mount(bridge);
  await fill('Media path or URL', '/fixture.wav');
  await fill('Title', 'Contract fixture');
  await click('Import');
  const request = bridge.calls.find((c) => c.operation === 'media.import');
  assert.equal(request.data.kind, 'import-manifest');
  assert.equal(request.data.schema_version, '1.9.0');
  assert.equal(validateNativeRequest(request).valid, true);
  const { kind, ...missingKind } = request.data;
  assert.equal(
    validateNativeRequest({ ...request, data: missingKind }).valid,
    false,
  );
  const { schema_version, ...missingVersion } = request.data;
  assert.equal(
    validateNativeRequest({ ...request, data: missingVersion }).valid,
    false,
  );
  await unmount();
});
test('import outcomes open the accepted recording and the durable processing job', async () => {
  const bridge = mock();
  const operate = bridge.Operate;
  const importID = '55555555-5555-4555-8555-555555555555';
  const processingID = '66666666-6666-4666-8666-666666666666';
  bridge.Operate = async request => {
    const response = await operate(request);
    if (request.operation === 'media.import') response.result = { work_id: importID };
    if (request.operation === 'work.show') response.result = request.item_id === importID
      ? { id: importID, kind: 'media.import', state: 'succeeded', phase: 'complete' }
      : { id: processingID, kind: 'recordings.process', state: 'interrupted', phase: 'recognition' };
    if (request.operation === 'work.results' && request.item_id === importID) response.result = {
      items: [{ ordinal: 0, media_id: mid, state: 'admitted', original_preservation: 'verified', queued_job_ids: [processingID] }],
    };
    return response;
  };
  await mount(bridge);
  try {
    await click('Import recordings');
    await fill('Media path or URL', '/new-recording.wav');
    await click('Import');
    assert.match(document.body.textContent, /Added to the library.*Original verified.*Interrupted.*recognition/);
    await click('Open recording');
    assert.ok(bridge.calls.some(call => call.operation === 'media.show' && call.item_id === mid));
    await click('Back to import');await click('Open processing job');
    assert.ok(button('Retry this job'));
    assert.ok(bridge.calls.some(call => call.operation === 'work.results' && call.item_id === processingID));
  } finally { await unmount(); }
});
test('Library refreshes its cached transcript summary when import processing settles', async () => {
  const bridge = mock();
  const operate = bridge.Operate;
  const importID = '55555555-5555-4555-8555-555555555555';
  const processingID = '66666666-6666-4666-8666-666666666666';
  let finished = false;
  bridge.Operate = async request => {
    const response = await operate(request);
    switch (request.operation) {
      case 'media.import':
        response.result = { work_id: importID };
        break;
      case 'work.show':
        response.result = request.item_id === importID
          ? { id: importID, state: 'succeeded' }
          : { id: processingID, state: finished ? 'succeeded' : 'running' };
        break;
      case 'work.results':
        response.result = { items: [{ media_id: mid, state: 'admitted', queued_job_ids: [processingID] }] };
        break;
      case 'timeline.library':
        response.result.by_transcript = finished ? { ready: 1 } : { untranscribed: 1 };
        break;
    }
    return response;
  };
  await mount(bridge);
  try {
    await click('Import recordings');
    await fill('Media path or URL', '/new-recording.wav');
    await click('Import');
    await click('Overview');
    assert.ok(button('Untranscribed (1)'));
    finished = true;
    await click('Import recordings');
    await click('Refresh import status');
    await click('Overview');
    assert.ok(button('Current transcript (1)'));
  } finally { await unmount(); }
});
test('rendered assembly and export requests satisfy the published shared envelope', async () => {
  const bridge = mock();
  await mount(bridge);
  await click('Recordings');await click('Open Committed speech');
  await fill('Turn start milliseconds', '2500');
  await fill('Turn end milliseconds', '2600');
  await click('Add turn');
  await click('Assemble current recording');
  const assembly = bridge.calls.find(
    (c) => c.operation === 'recordings.assemble',
  );
  assert.deepEqual(assembly.data.turns, [
    { label: 'Voice 1', start_us: 2500000, end_us: 2600000 },
  ]);
  assert.equal(validateNativeRequest(assembly).valid, true);
  await fill('Export destination', '/fixture.srt');
  await click('Export subtitles');
  assert.equal(
    validateNativeRequest(
      bridge.calls.find((c) => c.operation === 'recordings.export'),
    ).valid,
    true,
  );
  await unmount();
});
test('rendered direct processing carries named model choices and only published elections', async () => {
  const bridge = mock(),
    original = bridge.Operate,
    recognition = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc',
    diarization = 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee';
  bridge.Operate = async (request) => {
    if (request.operation === 'models.list') {
      const validation = validateNativeRequest(request);
      assert.equal(validation.valid, true, validation.errors);
      return {
        workspace_id: wid,
        result: {
          items: [
            {
              id: recognition,
              name: 'Local speech model',
              model_version: '1',
              state: 'available',
            },
            {
              id: diarization,
              name: 'Local speaker model',
              model_version: '2',
              state: 'available',
            },
          ],
          next_id: '',
        },
      };
    }
    return original(request);
  };
  await mount(bridge);
  await click('Recordings');await click('Open Committed speech');
  const control = (label) => {
    const field = [...document.querySelectorAll('label')].find(
      (l) => l.textContent === label,
    );
    return document.getElementById(field.htmlFor);
  };
  assert.equal(
    control('Saved pipeline').options[0].textContent,
    'Explicit local model selection',
  );
  assert.match(
    control('Local recognition model').textContent,
    /Local speech model/,
  );
  assert.match(
    control('Local diarization model').textContent,
    /Local speaker model/,
  );
  await fill('Local recognition model', recognition);
  await fill('Local diarization model', diarization);
  const options = (label) => [...control(label).options].map((o) => o.value);
  const request = (data) => ({
    operation: 'recordings.process',
    workspace_id: wid,
    item_id: mid,
    data,
  });
  for (const transcription of options('Transcription input')) {
    const validation = validateNativeRequest(
      request({
        ...(transcription ? { transcription } : {}),
        diarization: 'run',
        recognition_model_id: recognition,
        diarization_model_id: diarization,
      }),
    );
    assert.equal(validation.valid, true, validation.errors);
  }
  for (const diarizationChoice of options('Speaker attribution')) {
    const validation = validateNativeRequest(
      request({
        transcription: 'supplied',
        diarization: diarizationChoice,
        diarization_model_id: diarization,
      }),
    );
    assert.equal(validation.valid, true, validation.errors);
  }
  assert.equal(options('Speaker attribution').includes('off'), false);
  assert.equal(
    validateNativeRequest(
      request({
        transcription: 'supplied',
        diarization: 'off',
        diarization_model_id: diarization,
      }),
    ).valid,
    false,
  );
  await fill('Transcription input', 'generate');
  await click('Rerun processing');
  const generated = bridge.calls.find(
    (c) => c.operation === 'recordings.process',
  );
  assert.deepEqual(generated.data, {
    recognition_model_id: recognition,
    diarization_model_id: diarization,
    transcription: 'generate',
    diarization: 'run',
  });
  assert.equal(validateNativeRequest(generated).valid, true);
  await fill('Transcription input', 'supplied');
  await fill('Speaker attribution', 'reuse');
  await click('Rerun processing');
  assert.deepEqual(
    bridge.calls.filter((c) => c.operation === 'recordings.process').at(-1)
      .data,
    {
      transcription: 'supplied',
      diarization: 'reuse',
    },
  );
  await unmount();
});
test('pinned model registration and acquisition refresh the visible installations after jobs complete', async () => {
  const bridge = mock(), operate = bridge.Operate;
  let finish, state = '';
  const workIDs = { 'models.register': mid, 'models.acquire': wid };
  bridge.Operate = async request => {
    const response = await operate(request);
    if (request.operation === 'models.list') return { ...response, result: {
      items: state ? [{ id: mid, name: 'Contract model', model_version: '1', state }] : [],
    } };
    if (Object.hasOwn(workIDs, request.operation)) return { ...response, result: {
      work_id: workIDs[request.operation], kind: request.operation, state: 'pending',
    } };
    if (request.operation === 'work.show') return new Promise(resolve => {
      finish = () => {
        state = request.item_id === mid ? 'registered' : 'available';
        resolve({ ...response, result: { work_id: request.item_id, generation: 1, state: 'succeeded' } });
      };
    });
    return response;
  };
  await mount(bridge);
  await click('Models & providers');
  for (const [label, value] of [
    ['Model name', 'Contract model'],
    ['Model version', '1'],
    ['Upstream revision', 'immutable-revision'],
    ['Model license', 'MIT'],
    ['Model file source URL', 'https://example.invalid/model'],
    ['Model file SHA-256', '6'.repeat(64)],
    ['Model file byte size', '100'],
  ])
    await fill(label, value);
  await click('Add pinned file');
  await click('Register model manifest');
  const request = bridge.calls.find((c) => c.operation === 'models.register');
  assert.equal(validateNativeRequest(request).valid, true);
  assert.deepEqual(Object.keys(request.data), ['manifest']);
  assert.equal(
    bridge.calls.some((c) => c.operation === 'models.acquire'),
    false,
  );
  const installations = () => [...document.querySelectorAll('table')].find(table =>
    table.caption?.textContent === 'Managed model installations');
  assert.equal(installations().tBodies[0].rows.length, 0);
  await act(async () => finish());
  assert.equal(installations().tBodies[0].rows[0].cells[2].textContent, 'registered');
  finish = undefined;
  await click('Download pinned model');
  assert.equal(typeof finish, 'function');
  assert.equal(installations().tBodies[0].rows[0].cells[2].textContent, 'registered');
  await act(async () => finish());
  assert.equal(installations().tBodies[0].rows[0].cells[2].textContent, 'available');
  await unmount();
});

test('model aliases and configured source discovery use revisioned shared requests', async () => {
  const bridge=mock(), original=bridge.Operate;
  let aliases=[], sources=[];
  bridge.Operate=async request=>{
    if(request.operation.startsWith('models.alias.')||request.operation.startsWith('models.source.')||request.operation==='models.discover'||request.operation==='models.resolve'){
      const validation=validateNativeRequest(request);assert.equal(validation.valid,true,validation.errors);bridge.calls.push(request);
      const aliasOperation=request.operation.startsWith('models.alias.');
      const items=aliasOperation?aliases:sources;
      if(request.operation.endsWith('.list'))return {result:{items,next_id:''}};
      if(request.operation.endsWith('.set')){
        const value={...(aliasOperation?request.data.alias:request.data.source),revision:items.length?8:7};
        assert.equal(request.data.expected_revision,items[0]?.revision??0);
        if(aliasOperation)aliases=[value];else sources=[value];
        return {result:value};
      }
      if(request.operation.endsWith('.show'))return {result:items[0]};
      if(request.operation.endsWith('.remove')){assert.equal(request.data.expected_revision,items[0].revision);if(aliasOperation)aliases=[];else sources=[];return {result:{state:'deleted'}};}
      if(request.operation==='models.discover')return {result:{items:[{selector:'tiny',reference:'source:local/tiny',manifest_digest:'a'.repeat(64),state:'discovered',compatible:true,diagnostics:[]}]}};
      return {result:{reference:request.data.reference,target:{kind:'base',id:mid,operation:request.data.operation},state:'registered',compatible:true,manifest_digest:'a'.repeat(64),upstream_revision:'exact',diagnostics:[]}};
    }
    return original(request);
  };
  await mount(bridge);await click('Models & providers');
  await fill('Model alias name','speech');await fill('Exact model target JSON',JSON.stringify({kind:'base',id:mid,operation:'transcription'}));await click('Save model alias');
  assert.match(document.body.textContent,/speech/);assert.match(document.body.textContent,/Expected alias revision: 7/);
  await click('Edit alias speech');await fill('Exact model target JSON',JSON.stringify({kind:'base',id:wid,operation:'transcription'}));await click('Save model alias');
  assert.equal(bridge.calls.filter(c=>c.operation==='models.alias.set').at(-1).data.expected_revision,7);
  await fill('Model source name','local');await fill('Model source configuration JSON',JSON.stringify({url:'http://127.0.0.1:8123/catalog',local_http:true}));await click('Save model source');
  await fill('Discovery source',sources[0].id);await click('Discover source models');
  assert.match(document.body.textContent,/discovered/);assert.match(document.body.textContent,/not an installed or verified model/);
  await fill('Model reference','source:local/tiny');await click('Resolve model reference');
  assert.equal(bridge.calls.find(c=>c.operation==='models.resolve').data.reference,'source:local/tiny');
  assert.equal(bridge.calls.some(c=>c.operation==='models.acquire'),false);
  await click('Remove alias speech');await click('Remove source local');await unmount();
});

test('shared selectors accept missing aliases and show compatibility without hiding exact identity',async()=>{
  const bridge=mock(),original=bridge.Operate;
  bridge.Operate=async request=>{
    if(request.operation==='models.list')return {result:{items:[{id:mid,name:'declared-speech',model_version:'v1',capabilities:['transcription'],state:'registered',operation_compatibility:{transcription:false,diarization:false}}],next_id:''}};
    if(request.operation==='models.alias.list')return {result:{items:[{id:wid,name:'queued-speech',revision:4,state:'active',target:{kind:'base',id:mid,operation:'transcription'}}],next_id:''}};
    if(request.operation==='models.resolve'){assert.equal(validateNativeRequest(request).valid,true);bridge.calls.push(request);return {result:{reference:request.data.reference,target:{kind:'base',id:mid,operation:'transcription'},state:'registered',compatible:false,diagnostics:['unsupported-runtime'],manifest_digest:'a'.repeat(64),upstream_revision:'immutable'}};}
    return original(request);
  };
  await mount(bridge);await click('Recordings');await click('Open Committed speech');await fill('Transcription input','generate');
  assert.match(field('Local recognition model').textContent,/queued-speech/);
  assert.match(field('Local recognition model').textContent,/queued-speech.*incompatible with default adapter/);
  assert.match(field('Local recognition model').textContent,/declared-speech.*v1, transcription, registered.*incompatible with default adapter/);
  await fill('Local recognition model','queued-speech');await click('Inspect local recognition model reference');
  assert.match(document.body.textContent,/Incompatible reference: registered/);assert.match(document.body.textContent,/unsupported-runtime/);
  await fill('Local diarization model reference','base:'+mid);await click('Rerun processing');
  const request=bridge.calls.find(c=>c.operation==='recordings.process');assert.equal(request.data.recognition_model_id,'queued-speech');assert.equal(request.data.diarization_model_id,'base:'+mid);assert.equal(validateNativeRequest(request).valid,true);
  await unmount();
});

test('local import, processing and pipeline choices offer base aliases while retaining other kinds in global inspection',async()=>{
  const bridge=mock(),original=bridge.Operate;
  const aliases=['transcription','diarization'].flatMap((operation,operationIndex)=>['base','speaker','hosted'].map((kind,index)=>({id:`${operationIndex*3+index+1}1111111-1111-4111-8111-111111111111`,name:`${kind}-${operation}`,revision:1,state:'active',target:{kind,operation,...(kind==='hosted'?{adapter:'insonic-http',contract_version:'1',endpoint:'https://example.test/worker',remote_model:'remote',upstream_revision:'1'}:{id:mid})}})));
  bridge.Operate=async request=>{
    if(request.operation==='models.alias.list')return {result:{items:aliases,next_id:''}};
    if(request.operation==='models.resolve')return {result:{reference:request.data.reference,target:aliases.find(alias=>alias.name===request.data.reference).target,state:'hosted-only',compatible:true,diagnostics:[]}};
    return original(request);
  };
  const choices=(label,operation)=>{
    const options=[...field(label).options].map(option=>option.value);
    assert.equal(options.includes(`base-${operation}`),true,label);
    for(const kind of ['speaker','hosted'])assert.equal(options.includes(`${kind}-${operation}`),false,`${label} cannot offer ${kind} for local execution`);
  };
  await mount(bridge);
  await fill('Import speaker attribution','diarize');choices('Import diarization model','diarization');
  await click('Recordings');await click('Open Committed speech');await fill('Transcription input','generate');
  choices('Local recognition model','transcription');choices('Local diarization model','diarization');
  await fill('Local recognition model reference','hosted-transcription');
  assert.equal([...field('Local recognition model').options].find(option=>option.value==='hosted-transcription').disabled,true);
  await click('Inspect local recognition model reference');assert.match(document.body.textContent,/Unavailable for local processing: hosted-only/);
  await click('Processing & pipelines');choices('recognition model','transcription');choices('diarization model','diarization');
  await click('Models & providers');
  const table=[...document.querySelectorAll('table')].find(table=>table.querySelector('caption')?.textContent==='Workspace model aliases');
  assert.match(table.textContent,/speaker-transcription/);assert.match(table.textContent,/hosted-transcription/);
  await unmount();
});

test('job details distinguish frozen models and acquisition work from processing completion',async()=>{
  const bridge=mock(),original=bridge.Operate;
  bridge.Operate=async request=>{
    if(request.operation==='work.list')return {result:{items:[{id:mid,kind:'recordings.process',state:'pending',phase:'acquiring-models'}],next_id:''}};
    if(request.operation==='work.show')return {result:{id:mid,state:'pending',phase:'acquiring-models',generation:0,model_selections:[{reference:'speech',manifest_digest:'a'.repeat(64)}],acquisition_ids:[wid]}};
    return original(request);
  };
  await mount(bridge);await click('Jobs');await click('Inspect job');
  assert.match(document.body.textContent,/acquiring models/);assert.match(document.body.textContent,/Selected models/);assert.match(document.body.textContent,/acquisition jobs/);assert.match(document.body.textContent,/speech/);await unmount();
});
test('rendered terminology form persists and rereads the shared contract', async () => {
  const bridge = mock();
  await mount(bridge);
  await click('Terms');
  await fill('Canonical term', 'Archive term');
  await fill('Term variants', 'archive spelling');
  await click('Save term');
  const saved = bridge.calls.find((c) => c.operation === 'terms.set');
  assert.equal(saved.data.term.canonical, 'Archive term');
  assert.deepEqual(saved.data.term.variants, ['archive spelling']);
  assert.equal(saved.data.expected_revision, 0);
  assert.ok(
    bridge.calls.find(
      (c) => c.operation === 'terms.show' && c.item_id === saved.item_id,
    ),
  );
  assert.match(document.querySelector('[aria-label="Terms controls"] table').textContent, /Archive term/);
  await unmount();
});
test('recording playback waits for the current playback identity', async () => {
  const bridge = mock(), operate = bridge.Operate;
  const opened = [];
  let finish;
  bridge.Operate = async request => {
    const response = await operate(request);
    if (request.operation === 'recordings.cues')
      return new Promise(resolve => { finish = () => resolve(response); });
    return response;
  };
  bridge.Playback = async (...args) => {
    opened.push(args);
    return { result: { url: '/media/test', mime_type: 'audio/wav' } };
  };
  await mount(bridge);
  try {
    await click('Recordings'); await click('Open Committed speech');
    assert.equal(typeof finish, 'function');
    assert.equal(button('Play recording audio').disabled, true);
    await click('Play recording audio');
    assert.deepEqual(opened, []);
    await act(async () => finish()); await tick();
    await click('Play recording audio');
    assert.deepEqual(opened, [[mid, 1, 3, '5'.repeat(64)]]);
  } finally {
    await unmount();
  }
});
test('buffered playback is paused and current evidence removed after authority replacement', async () => {
  const bridge = mock();
  bridge.VerifyPlayback = async () => ({
    error: { code: 'conflict', message: 'Current recording replaced.' },
  });
  await mount(bridge);
  await click('Recordings');await click('Open Committed speech');
  await click('Play recording audio');
  const audio = document.querySelector('audio');
  let paused = false;
  audio.pause = () => {
    paused = true;
  };
  await act(() => new Promise((resolve) => setTimeout(resolve, 5100)));
  await tick();
  assert.equal(paused, true);
  assert.equal(document.querySelector('audio'), null);
  assert.equal(document.body.textContent.includes('Historical speech'), false);
  assert.match(
    document.querySelector('[role=alert]').textContent,
    /Refresh current results and reacquire/,
  );
  await unmount();
});
test('connected pipeline dedicated fields save elected routes and inspect without executing them', async () => {
  const bridge = mock();
  await mount(bridge);
  await click('Processing & pipelines');
  await fill('Pipeline name', 'Hosted route');
  await fill('Preset', 'connected');
  for (const stage of ['recognition', 'diarization']) {
    await fill(`${stage} endpoint`, 'http://127.0.0.1:9/fixture');
    await fill(`${stage} remote model`, 'no-inference');
  }
  await click('Save pipeline');
  const saved = bridge.calls.find((c) => c.operation === 'pipelines.set');
  assert.equal(saved.data.pipeline.preset, 'connected');
  assert.equal(saved.data.pipeline.configuration.recognition.mode, 'hosted');
  assert.deepEqual(saved.data.pipeline.configuration.recognition.capabilities, [
    'transcription',
  ]);
  assert.equal(
    saved.data.pipeline.configuration.diarization.model_id,
    undefined,
  );
  await click('Inspect elected stages and context');
  assert.match(document.body.textContent, /not-probed/);
  assert.equal(
    bridge.calls.some((c) => c.operation === 'recordings.process'),
    false,
  );
  await unmount();
});
test('Library selectors page beyond the first 100 entities and map the chosen later person', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  const late = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
  bridge.Operate = async (request) => {
    if (request.operation === 'pipelines.show')
      return {
        workspace_id: wid,
        result: {
          id: request.item_id,
          name: 'Later catalog item',
          revision: 2,
        },
      };
    if (
      request.operation === 'speakers.list' ||
      request.operation === 'pipelines.list'
    ) {
      const item = request.data?.after_id
        ? { id: late, name: 'Later catalog item', revision: 2 }
        : { id: wid, name: 'First catalog item', revision: 1 };
      return {
        workspace_id: wid,
        result: {
          items: [
            request.operation === 'speakers.list'
              ? { speaker: item, aliases: [] }
              : item,
          ],
          next_id: request.data?.after_id ? '' : wid,
        },
      };
    }
    return original(request);
  };
  await mount(bridge);
  await click('Recordings');await click('Open Committed speech');
  await click('Load more saved pipelines');
  await click('Load more known speakers');
  await fill('Saved pipeline', late);
  await fill('Local voice', mid);
  await fill('Known person', late);
  await click('Save current mapping');
  assert.equal(
    bridge.calls.find((c) => c.operation === 'recordings.map-speaker').data
      .speaker_id,
    late,
  );
  await unmount();
});
test('rendered speaker form keeps aliases separately associated with person identity', async () => {
  const bridge = mock();
  await mount(bridge);
  await click('Speakers');
  await fill('Speaker name', 'Archive speaker');
  await fill('Aliases', 'Historical name');
  await click('Save speaker and aliases');
  const saved = bridge.calls.find((c) => c.operation === 'speakers.set');
  assert.equal(saved.data.speaker.name, 'Archive speaker');
  assert.equal(saved.data.aliases[0].speaker_id, saved.item_id);
  assert.equal(saved.data.aliases[0].text, 'Historical name');
  assert.match(document.querySelector('table').textContent, /Archive speaker/);
  assert.ok(button('Edit Archive speaker'));
  await click('Terms');
  const speakerField = [...document.querySelectorAll('label')].find(
    (l) => l.textContent === 'Associated speaker',
  );
  const speakerChoice = document.getElementById(speakerField.htmlFor);
  assert.equal(
    [...speakerChoice.options].find((option) => option.value === saved.item_id)
      .textContent,
    'Archive speaker',
  );
  await unmount();
});
test('speaker detail reads saved facts and literal sources in independent revisioned pages', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  let speakerID;
  const facts = [
    { id: 'fact-one', text: 'First accepted fact', authority: 'human', active: true,
      evidence: [{ source_id: 'source-one', quote: 'Exact source excerpt' }] },
    { id: 'fact-two', text: 'Second accepted fact', authority: 'machine', active: false,
      dates: { earliest: '1980-01-01', latest: '1980-12-31', precision: 'year' },
      evidence: [{ source_id: 'source-two', quote: null }] },
  ];
  const sources = [
    { id: 'source-one', title: 'Workshop notes', url: 'https://example.org/saved-source', kind: 'web', excerpts: ['Exact source excerpt'] },
    { id: 'source-two', title: 'Retained note', url: 'local:printed notebook', kind: 'legacy_reference', excerpts: [] },
  ];
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation !== 'speakers.biography') return response;
    if (request.item_id !== speakerID) return { ...response, result: undefined, error: { code: 'not_found', message: 'Not found' } };
    const factOffset = request.data?.fact_offset ?? 0;
    const sourceOffset = request.data?.source_offset ?? 0;
    return { ...response, result: {
      speaker_id: speakerID, revision: 7, source_namespace: 'saved-catalog', source_id: 'record-one',
      fact_total: facts.length, source_total: sources.length,
      ...(factOffset === 0 ? { next_fact_offset: 1 } : {}),
      ...(sourceOffset === 0 ? { next_source_offset: 1 } : {}),
      biography: { canonical_name: 'Saved name', aliases: ['Context name'], summary: 'Saved café biography',
        roles: ['Coordinator'], field_authority: { canonical_name: 'machine', aliases: 'human', summary: 'human', roles: 'machine' },
        updated_at: '2026-12-06T12:00:00Z', facts: facts.slice(factOffset, factOffset + 1),
        sources: sources.slice(sourceOffset, sourceOffset + 1) },
    } };
  };
  await mount(bridge);
  try {
    await click('Speakers');
    await fill('Speaker name', 'Current speaker');
    await fill('Aliases', 'Recording alias');
    await click('Save speaker and aliases');
    speakerID = bridge.calls.find((call) => call.operation === 'speakers.set').item_id;
    const reads = () => bridge.calls.filter((call) => call.operation === 'speakers.biography');
    assert.equal(reads().length, 0);
    await click('Biography');
    await click('Read saved biography');
    assert.match(document.body.textContent, /Saved café biography.*Context name/s);
    assert.match(document.body.textContent, /First accepted fact.*Exact source excerpt.*Workshop notes/s);
    assert.equal(field('Aliases').value, 'Recording alias');
    assert.equal(document.querySelector('a[href="https://example.org/saved-source"]'), null);

    await click('Next biography facts');
    assert.deepEqual(reads().at(-1).data, { expected_revision: 7, fact_offset: 1, source_offset: 2 });
    assert.match(document.body.textContent, /Second accepted fact.*1980-12-31.*Workshop notes/s);
    assert.doesNotMatch(document.body.textContent, /First accepted fact/);

    await click('Next biography sources');
    assert.deepEqual(reads().at(-1).data, { expected_revision: 7, fact_offset: 2, source_offset: 1 });
    assert.match(document.body.textContent, /Second accepted fact.*Retained note.*local:printed notebook/s);
    assert.doesNotMatch(document.body.textContent, /Workshop notes/);

    await click('New speaker');
    await fill('Speaker name', 'Another speaker');
    await click('Save speaker and aliases');
    assert.doesNotMatch(document.body.textContent, /Saved café biography/);
    await click('Biography');
    await click('Read saved biography');
    assert.match(document.body.textContent, /No saved biography for this speaker/);
  } finally {
    await unmount();
  }
});
test('desktop submits one previewed biography election and retains its job when retrying', async () => {
  const bridge = mock(), original = bridge.Operate;
  const planDigest = 'd'.repeat(64);
  const workID = '5bbed0e1-ae4b-40b7-960a-2a84099a9d52';
  bridge.Operate = async (request) => {
    const response = await original(request);
    switch (request.operation) {
      case 'speakers.biography-plan': {
        const speaker = request.data.speaker_ids[0];
        return { ...response, result: { plan_digest: planDigest, subjects: [{ speaker_id: speaker, name: 'Research fixture' }],
          items: [{ speaker_id: speaker, state: 'research' }], configuration: { adapter: 'openai-responses', model: 'fixture-model' },
          max_run_calls: 12, max_run_ms: 600000 } };
      }
      case 'speakers.biography-research':
      case 'work.retry':
        return { ...response, result: { work_id: workID, state: 'pending' } };
      case 'work.show':
        return { ...response, result: { work_id: workID, state: 'failed' } };
      default:
        return response;
    }
  };
  await mount(bridge);
  try {
    await click('Speakers');
    await fill('Speaker name', 'Research fixture');
    await click('Save speaker and aliases');
    await click('Biography');
    await click('Preview biography research');
    assert.match(document.body.textContent, /Research fixture.*fixture-model|fixture-model.*Research fixture/s);
    await click('Start biography research');
    const requests = bridge.calls.filter(call => call.operation === 'speakers.biography-research');
    assert.equal(requests.length, 1);
    assert.equal(requests[0].data.expected_plan, planDigest);
    assert.ok(![...document.querySelectorAll('button')].some(control => control.textContent === 'Start biography research'));
    await click('Read research status');
    await click('Retry unfinished research');
    await click('Read research status');
    assert.equal(bridge.calls.filter(call => call.operation === 'work.retry').at(-1).item_id, workID);
    assert.equal(bridge.calls.filter(call => call.operation === 'work.show').at(-1).item_id, workID);
  } finally {
    await unmount();
  }
});

test('speaker models open the exact version and originating training job with a return to the person', async () => {
  const bridge = mock(), operate = bridge.Operate;
  const speakerID = '18dd9ee8-4ba4-49d1-8c27-6290c77a3c4e';
  const modelID = 'a86569b9-5b0c-43b1-a39c-c508014e38b1';
  const workID = 'c868cf60-45c1-4f37-a51f-31fea3e59886';
  const speaker = { speaker: { id: speakerID, name: 'Model owner', state: 'active', revision: 1 }, aliases: [] };
  const other = { speaker: { id: mid, name: 'Second person', state: 'active', revision: 1 }, aliases: [] };
  const output = { id: modelID, speaker_id: speakerID, work_id: workID, kind: 'voice-embedding', name: 'Fixture profile' };
  bridge.Operate = async request => {
    let result;
    switch (request.operation) {
      case 'speakers.list': result = { items: [speaker, other] }; break;
      case 'speakers.show': result = request.item_id === speakerID ? speaker : other; break;
      case 'models.speaker.list': result = { items: [output] }; break;
      case 'models.speaker.show': result = { output }; break;
      case 'work.show': result = { work_id: workID, kind: 'models.train', state: 'succeeded', generation: 1 }; break;
      case 'graph.neighborhood': return { error: { code: 'unavailable', message: 'Fixture graph offline.' } };
      default: return operate(request);
    }
    assert.equal(validateNativeRequest(request).valid, true);
    bridge.calls.push(request);
    return { workspace_id: wid, result };
  };
  await mount(bridge);
  try {
    await click('Speakers');
    await click('Edit Model owner');
    await click('Speaker models');
    const versionLink = button('Open model version');
    await click('Open model version');
    assert.equal(bridge.calls.find(call => call.operation === 'models.speaker.list').data.speaker_id, speakerID);
    assert.equal(bridge.calls.find(call => call.operation === 'models.speaker.show').item_id, modelID);
    await click('Open model training job');
    assert.equal(bridge.calls.filter(call => call.operation === 'work.show').at(-1).item_id, workID);
    await click('Return to Settings');
    assert.equal(document.activeElement, button('Open model training job'));
    await click('Return to Speakers');
    assert.equal(document.activeElement, versionLink);
    assert.equal(button('Speaker models').getAttribute('aria-current'), 'page');

    await click('Open model version');
    await click('Open model owner');
    await click('Edit Second person');
    const relationships = button("Explore this person's relationships");
    await click("Explore this person's relationships");
    const beforeReturn = bridge.calls.filter(call => call.operation === 'speakers.show').length;
    await click('Return to Speakers');
    assert.equal(field('Speaker name').value, 'Second person');
    assert.equal(document.activeElement, relationships);
    assert.equal(bridge.calls.filter(call => call.operation === 'speakers.show').length, beforeReturn);
  } finally {
    await unmount();
  }
});

test('late speaker evidence never populates a different person', async () => {
  const bridge = mock(), operate = bridge.Operate;
  let finish;
  bridge.Operate = async request => {
    const response = await operate(request);
    if (request.operation !== 'speakers.select') return response;
    return new Promise(resolve => {
      finish = () => resolve({ ...response, result: {
        selection: {
          items: [{ reference: { recording_id: 'First person only', cue_id: 'fixture' }, source_intervals: [] }],
        },
      } });
    });
  };
  await mount(bridge);
  try {
    await click('Speakers');
    await fill('Speaker name', 'First person');
    await click('Save speaker and aliases');
    await click('New speaker');
    await fill('Speaker name', 'Second person');
    await click('Save speaker and aliases');
    await click('Edit First person');
    await click('Evidence & source audio');
    await click('Inspect current speaker evidence');
    assert.equal(typeof finish, 'function');

    await click('Edit Second person');
    await click('Evidence & source audio');
    await act(async () => finish());
    assert.equal(field('Speaker name').value, 'Second person');
    assert.doesNotMatch(document.querySelector('[aria-label="Evidence & source audio"]').textContent, /First person only/);
  } finally {
    await unmount();
  }
});
test('mapping pagination retains previously observed revisions for selected voices', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation === 'recordings.mappings')
      response.result = request.data?.after_id
        ? {
            items: [{ local_speaker_id: wid, speaker_id: mid, revision: 2 }],
            next_id: '',
          }
        : {
            items: [{ local_speaker_id: mid, speaker_id: wid, revision: 9 }],
            next_id: wid,
          };
    if (request.operation === 'speakers.list')
      response.result = {
        items: [
          {
            speaker: {
              id: wid,
              name: 'Known person',
              state: 'active',
              revision: 1,
            },
            aliases: [],
          },
        ],
        next_id: '',
      };
    return response;
  };
  await mount(bridge);
  await click('Recordings');await click('Open Committed speech');
  await fill('Local voice', mid);
  await fill('Known person', wid);
  await click('Next page');
  await click('Save current mapping');
  const saved = bridge.calls.find(
    (c) => c.operation === 'recordings.map-speaker',
  );
  assert.equal(saved.data.mapping_revision, 9);
  assert.equal(saved.data.local_speaker_id, mid);
  await unmount();
});
test('mixed untimed speaker participation retains playable source intervals', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation === 'speakers.select')
      response.result = {
        selection: {
          diagnostics: [],
          duplicates: [],
          partial: false,
          items: [
            {
              reference: {
                recording_id: mid,
                recording_revision: 3,
                document_digest: '5'.repeat(64),
                cue_id: 'mixed-cue',
              },
              untimed: true,
              source_intervals: [{ start_seconds: '1/1', end_seconds: '2/1' }],
            },
          ],
        },
        next_cursor: '',
      };
    return response;
  };
  await mount(bridge);
  await click('Speakers');
  await fill('Speaker name', 'Mixed participation');
  await click('Save speaker and aliases');
  await click('Evidence & source audio');
  await click('Inspect current speaker evidence');
  assert.match(
    document.querySelector('table caption').parentElement.textContent,
    /Mixed participation/,
  );
  const corpus = [...document.querySelectorAll('table')].find(
    (table) =>
      table.querySelector('caption')?.textContent === 'Current speaker corpus',
  );
  assert.match(corpus.textContent, /Untimed participation/);
  await click('Play 1/1–2/1 seconds');
  assert.deepEqual(bridge.calls.find((c) => c.operation === 'Playback').args, [
    mid,
    1,
    3,
    '5'.repeat(64),
  ]);
  const audio = document.querySelector('audio');
  await act(async () =>
    audio.dispatchEvent(new Event('loadedmetadata', { bubbles: true })),
  );
  assert.equal(audio.currentTime, 1);
  await unmount();
});
test('rendered Jobs recovery acts on the selected real work ID', async () => {
  const bridge = mock();
  await mount(bridge);
  await click('Jobs');
  await click('Needs attention');
  await click('Retry selected job');
  assert.equal(
    bridge.calls.find((c) => c.operation === 'work.retry').item_id,
    mid,
  );
  assert.equal(
    bridge.calls.some((c) => c.operation === 'jobs.start'),
    false,
  );
  await unmount();
});
test('Jobs preserves committed status and repeats an unconfirmed action with the same ID', async () => {
  const bridge = mock(), operate = bridge.Operate;
  let pending = false, failRead = false;
  const retries = [];
  bridge.Operate = async request => {
    const work = {id: mid, work_id: mid, kind: 'media.import', generation: 2,
      state: pending ? 'succeeded' : 'failed', phase: 'complete'};
    if (request.operation === 'work.list') {
      assert.ok(['active', 'attention', 'history'].includes(request.data.group));
      return {workspace_id: wid, result: {items: [work], next_id: ''}};
    }
    if (request.operation === 'work.show') return {workspace_id: wid, result: work};
    if (request.operation === 'work.results') {
      if (failRead) throw new Error('fixture read disconnected');
      return {workspace_id: wid, result: {items: []}};
    }
    if (request.operation === 'work.retry') {
      retries.push(request.request_id);
      if (retries.length === 1) throw new Error('fixture response lost');
      pending = true;
      failRead = true;
      return {workspace_id: wid, result: {...work, state: 'pending'}};
    }
    return operate(request);
  };
  await mount(bridge);
  try {
    await click('Jobs');
    await click('Needs attention');
    await click('Retry selected job');
    assert.match(document.body.textContent, /could not be confirmed/);
    await click('Retry selected job');
    assert.equal(retries.length, 2);
    assert.equal(retries[0], retries[1]);
    assert.match(document.body.textContent, /This job completed. Results are temporarily unavailable/);
    failRead = false;
    await click('Refresh selected job');
    assert.doesNotMatch(document.body.textContent, /Results are temporarily unavailable/);
    assert.match(document.body.textContent, /Import: Completed/);
  } finally {
    await unmount();
  }
  await mount(bridge, true);
  try {
    assert.equal(document.querySelector('[aria-label="Job ID"]').textContent, mid);
    assert.match(document.body.textContent, /Import: Completed/);
    assert.equal(retries.length, 2, 'reopening a job never resubmits its mutation');
  } finally {
    await unmount();
  }
});

test('Jobs does not show the previous attempt results or cursor after retry', async () => {
  const bridge = mock(), operate = bridge.Operate;
  let generation = 1, state = 'failed', finishResults;
  bridge.Operate = async request => {
    const work = {id: mid, kind: 'media.import', generation, state};
    if (request.operation === 'work.list') return {workspace_id: wid, result: {items: [work]}};
    if (request.operation === 'work.show') return {workspace_id: wid, result: work};
    if (request.operation === 'work.retry') {
      generation = 2;
      state = 'running';
      return {workspace_id: wid, result: {...work, generation, state}};
    }
    if (request.operation === 'work.results') {
      if (generation === 1) {
        const ordinal = request.data.after_ordinal ?? 0;
        return {workspace_id: wid, result: {items: [`Previous attempt page ${ordinal}`], next_ordinal: ordinal + 25}};
      }
      assert.equal(request.data.after_ordinal, undefined);
      return new Promise(resolve => {
        finishResults = () => resolve({workspace_id: wid, result: {items: ['Current attempt result']}});
      });
    }
    return operate(request);
  };
  const details = () => document.querySelector('[aria-label="Job details"]').textContent;
  await mount(bridge);
  try {
    await click('Jobs');
    await click('Needs attention');
    await click('Inspect job');
    await click('Next page');
    assert.match(details(), /Previous attempt page 25/);
    await click('Retry this job');
    assert.match(details(), /In progress.*Attempt 2/s);
    assert.doesNotMatch(details(), /Previous attempt|Next page/);
    state = 'succeeded';
    await click('Refresh selected job');
    assert.match(details(), /Completed.*Attempt 2/s);
    assert.doesNotMatch(details(), /Previous attempt|Next page/);
    assert.equal(typeof finishResults, 'function');
    await act(async () => finishResults());
    await tick();
    assert.match(details(), /Current attempt result/);
  } finally {
    await unmount();
  }
});

test('failed supplied assembly asks for current inputs rather than queuing an unrecoverable retry', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation === 'work.list')
      response.result.items = [
        {
          id: mid,
          kind: 'recordings.assemble',
          state: 'failed',
          phase: 'assembly',
        },
      ];
    return response;
  };
  await mount(bridge);
  await click('Jobs');
  await click('Needs attention');
  assert.match(
    document.querySelector('table').textContent,
    /Open this recording in Library, supply the intended turns/,
  );
  assert.equal(
    [...document.querySelectorAll('button')].some(
      (b) => b.textContent === 'Retry selected job',
    ),
    false,
  );
  assert.equal(
    bridge.calls.some((c) => c.operation === 'work.retry'),
    false,
  );
  assert.ok(button('Inspect job'));
  await unmount();
});
test('appearance controls wait for deferred settings readback and save with its revision', async () => {
  const bridge = mock();
  await mount(bridge);
  const original = bridge.Operate;
  let complete, released = false;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation === 'settings.show' && !released)
      return new Promise((resolve) => {
        complete = () => { released = true; resolve(response); };
      });
    return response;
  };
  await click('Settings');
  assert.equal(typeof complete, 'function');
  const theme = field('Theme preference');
  const motion = field('Reduce motion');
  assert.equal(theme.disabled, true);
  assert.equal(motion.disabled, true);
  await act(async () => motion.closest('label').click());
  assert.equal(motion.checked, false);
  assert.equal(button('Save appearance').disabled, true);
  await click('Save appearance');
  assert.equal(bridge.calls.some((call) => call.operation === 'settings.set'), false);
  await act(async () => complete());
  await tick();
  assert.equal(theme.disabled, false);
  assert.equal(motion.disabled, false);
  assert.equal(button('Save appearance').disabled, false);
  await fill('Theme preference', 'light');
  await act(async () => motion.closest('label').click());
  assert.equal(motion.checked, true);
  await click('Save appearance');
  const saves = bridge.calls.filter((call) => call.operation === 'settings.set');
  assert.equal(saves.length, 1);
  assert.deepEqual(saves[0].data, {
    section: 'appearance', revision: '3'.repeat(64),
    value: { theme: 'light', reduced_motion: true },
  });
  await unmount();
});
test('settings appearance CAS and credential protected entry keep secrets out of Operate', async () => {
  const bridge = mock();
  await mount(bridge);
  await click('Settings');
  await fill('Theme preference', 'light');
  await click('Save appearance');
  const saved = bridge.calls.find((c) => c.operation === 'settings.set');
  assert.deepEqual(saved.data, {
    section: 'appearance',
    revision: '3'.repeat(64),
    value: { theme: 'light', reduced_motion: false },
  });
  await click('Credentials');
  await fill('Credential reference ID', mid);
  await fill('New credential value', 'synthetic-test-only');
  await click('Add credential');
  assert.equal(
    bridge.calls.find((c) => c.operation === 'Credential').args[0],
    'add',
  );
  assert.equal(document.querySelector('input[type=password]').value, '');
  assert.equal(
    bridge.calls
      .filter((c) => c.operation !== 'Credential')
      .some((c) => JSON.stringify(c).includes('synthetic-test-only')),
    false,
  );
  await unmount();
});

test('settings conflicts reload only the affected section and use the new revision', async () => {
  const bridge = mock(), operate = bridge.Operate;
  let revision = '3'.repeat(64), theme = 'system';
  bridge.Operate = async request => {
    const response = await operate(request);
    if (request.operation === 'settings.set' && request.data.section === 'appearance') {
      if (request.data.revision !== revision)
        return { error: { code: 'conflict', message: 'Settings changed.' } };
      theme = request.data.value.theme;
    }
    if (request.operation === 'settings.show') {
      response.result.sections.appearance = { revision, value: { theme, reduced_motion: false } };
    }
    return response;
  };
  await mount(bridge);
  try {
    await click('Processing & pipelines');
    await act(async () => field('Edit explicit workspace media tools').click());
    await fill('ffprobe executable path', '/draft/ffprobe');
    await click('Appearance & accessibility');
    revision = 'b'.repeat(64);
    theme = 'dark';
    await fill('Theme preference', 'light');
    await click('Save appearance');
    assert.match(document.querySelector('[role="alert"]').textContent, /changed since you opened it/);
    assert.equal(field('Theme preference').value, 'light');
    assert.equal(button('Save appearance').disabled, true);
    await click('Reload appearance');
    assert.equal(field('Theme preference').value, 'dark');
    await fill('Theme preference', 'light');
    await click('Save appearance');
    assert.equal(bridge.calls.filter(request => request.operation === 'settings.set').at(-1).data.revision, revision);
    await click('Processing & pipelines');
    assert.equal(field('ffprobe executable path').value, '/draft/ffprobe');
  } finally {
    await unmount();
  }
});

test('contextual credential help opens the installed topic and Escape restores its opener', async () => {
  const bridge = mock();
  let opened;
  bridge.OpenHelpTopic = async topic => {
    opened = topic;
    return { result: { url: '/assets/help/docs/latest/secrets/index.html' } };
  };
  await mount(bridge);
  try {
    await click('Credentials');
    const opener = button('Help with credentials');
    await click('Help with credentials');
    assert.equal(opened, 'secrets');
    assert.equal(document.activeElement, button('Close documentation'));
    await act(async () => document.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape' })));
    assert.equal(document.querySelector('iframe'), null);
    assert.equal(document.activeElement, opener);
    assert.equal(button('Credentials').getAttribute('aria-current'), 'page');
  } finally {
    await unmount();
  }
});
test('reopened vault and session selections remain authoritative until an explicit backend change', async () => {
  for (const selected of ['vault', 'session']) {
    const bridge = mock(),
      original = bridge.Operate;
    let persisted = selected;
    bridge.Operate = async (request) => {
      const response = await original(request);
      if (request.operation === 'settings.show')
        response.result.credentials = { backend: persisted };
      return response;
    };
    bridge.Credential = async (args, input) => {
      bridge.calls.push({ operation: 'Credential', args, input });
      if (args[0] === 'select') persisted = args[1];
      return { result: { state: 'configured' } };
    };
    await mount(bridge);
    await click('Credentials');
    assert.equal(field('Credential backend').value, selected);
    assert.equal(button('Select credential backend').disabled, true);
    await click('Select credential backend');
    await click('Library');
    await click('Settings');
    assert.equal(field('Credential backend').value, selected);
    assert.equal(
      bridge.calls.some((c) => c.operation === 'Credential'),
      false,
    );
    await fill('Credential backend', 'native');
    assert.equal(button('Select credential backend').disabled, false);
    await click('Select credential backend');
    assert.deepEqual(
      bridge.calls.find((c) => c.operation === 'Credential').args,
      ['select', 'native'],
    );
    assert.equal(field('Credential backend').value, persisted);
    assert.equal(button('Select credential backend').disabled, true);
    await unmount();
  }
});
test('failed authoritative settings reads never guess or submit a credential backend', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  bridge.Operate = (request) =>
    request.operation === 'settings.show'
      ? Promise.resolve({
          workspace_id: wid,
          error: { code: 'unavailable', message: 'Selection unavailable.' },
        })
      : original(request);
  await mount(bridge);
  await click('Credentials');
  assert.equal(field('Credential backend').value, '');
  assert.equal(button('Select credential backend').disabled, true);
  await click('Select credential backend');
  assert.equal(
    bridge.calls.some((c) => c.operation === 'Credential'),
    false,
  );
  await unmount();
});
test('effective package tools remain read-only and unchanged saves never persist package paths', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation === 'settings.show') {
      response.result.sections.media_tools.value =
        mediaToolFixture('/package-A');
      response.result.sections.processing_tools.value = {
        kind: 'processing-tools',
        schema_version: '1.9.0',
        cueson: {
          executable: '/package-A/cueson.exe',
          executable_sha256: '9'.repeat(64),
        },
        processing: {},
      };
    }
    return response;
  };
  await mount(bridge);
  await click('Processing & pipelines');
  assert.match(document.body.textContent, /\/package-A\/ffprobe.exe/);
  assert.match(document.body.textContent, /\/package-A\/cueson.exe/);
  assert.equal(field('ffprobe executable path').value, '');
  assert.equal(field('Cueson executable path').value, '');
  assert.equal(
    field('Advanced media tool contract').value.includes('/package-A'),
    false,
  );
  assert.equal(
    field('Advanced processing tool contract').value.includes('/package-A'),
    false,
  );
  for (const text of [
    'Save media tools',
    'Save processing tools',
    'Validate and save advanced media tools',
    'Validate and save advanced processing tools',
  ]) {
    assert.equal(button(text).disabled, true);
    await click(text);
  }
  assert.equal(
    bridge.calls.some((c) => c.operation === 'settings.set'),
    false,
  );
  await unmount();
});
test('explicit media overrides are intentional and resetting rereads relocated package defaults with CAS', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  let override,
    relocated = false;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (
      request.operation === 'settings.set' &&
      request.data.section === 'media_tools'
    ) {
      override = request.data.value;
      if (override === null) relocated = true;
    }
    if (request.operation === 'settings.show')
      response.result.sections.media_tools = {
        origin: override ? 'workspace' : 'package',
        revision: override ? 'a'.repeat(64) : '1'.repeat(64),
        value:
          override ?? mediaToolFixture(relocated ? '/package-B' : '/package-A'),
      };
    return response;
  };
  await mount(bridge);
  await click('Processing & pipelines');
  await act(async () => field('Edit explicit workspace media tools').click());
  await tick();
  assert.equal(field('ffprobe executable path').value, '');
  for (const [name, hash] of [
    ['ffprobe', '7'],
    ['exiftool', '8'],
  ]) {
    await fill(`${name} executable path`, `/explicit/${name}.exe`);
    await fill(`${name} SHA-256`, hash.repeat(64));
    await fill(`${name} version`, '1');
  }
  await click('Save media tools');
  const saved = bridge.calls.find((c) => c.operation === 'settings.set');
  assert.deepEqual(saved.data.value, mediaToolFixture('/explicit'));
  assert.equal(saved.data.revision, '1'.repeat(64));
  assert.equal(
    button('Reset media tools to installed defaults').disabled,
    false,
  );
  await click('Reset media tools to installed defaults');
  const reset = bridge.calls
    .filter((c) => c.operation === 'settings.set')
    .at(-1);
  assert.deepEqual(reset.data, {
    section: 'media_tools',
    revision: 'a'.repeat(64),
    value: null,
  });
  assert.equal(field('Edit explicit workspace media tools').checked, false);
  assert.equal(field('ffprobe executable path').value, '');
  assert.equal(button('Save media tools').disabled, true);
  assert.match(document.body.textContent, /\/package-B\/ffprobe.exe/);
  assert.equal(document.body.textContent.includes('/package-A'), false);
  await unmount();
});
test('saved tool settings reopen and save under the current contract', async () => {
  const bridge = mock();
  const original = bridge.Operate;
  const currentMedia = mediaToolFixture('/retained');
  const media = { ...currentMedia, schema_version: '1.3.1' };
  const processing = {
    kind: 'processing-tools',
    schema_version: '1.3.1',
    cueson: {
      executable: '/retained/cueson.exe',
      executable_sha256: '9'.repeat(64),
    },
    processing: { threads: 2 },
  };
  const currentProcessing = { ...processing, schema_version: currentMedia.schema_version };
  const mediaRevision = 'a'.repeat(64);
  const processingRevision = 'b'.repeat(64);
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation === 'settings.show') {
      response.result.sections.media_tools = {
        origin: 'workspace',
        revision: mediaRevision,
        value: media,
      };
      response.result.sections.processing_tools = {
        origin: 'workspace',
        revision: processingRevision,
        value: processing,
      };
    }
    return response;
  };
  await mount(bridge);
  try {
    await click('Processing & pipelines');
    assert.equal(field('ffprobe executable path').value, media.ffprobe.path);
    assert.equal(field('Cueson executable path').value, processing.cueson.executable);
    const advancedMedia = JSON.parse(field('Advanced media tool contract').value);
    const advancedProcessing = JSON.parse(field('Advanced processing tool contract').value);
    await fill('ffprobe executable path', '/relocated/ffprobe.exe');
    await click('Save media tools');
    await click('Save processing tools');
    const saves = bridge.calls.filter((c) => c.operation === 'settings.set');
    assert.deepEqual(saves.map((c) => c.data), [
      {
        section: 'media_tools',
        revision: mediaRevision,
        value: {
          ...currentMedia,
          ffprobe: { ...currentMedia.ffprobe, path: '/relocated/ffprobe.exe' },
        },
      },
      { section: 'processing_tools', revision: processingRevision, value: currentProcessing },
    ]);
    assert.deepEqual(advancedMedia, currentMedia);
    assert.deepEqual(advancedProcessing, currentProcessing);
  } finally {
    await unmount();
  }
});
test('processing tool reset uses the observed workspace revision and clears explicit editor paths', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  let explicit = true;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (
      request.operation === 'settings.set' &&
      request.data.section === 'processing_tools'
    )
      explicit = false;
    if (request.operation === 'settings.show')
      response.result.sections.processing_tools = {
        origin: explicit ? 'workspace' : 'package',
        revision: explicit ? 'b'.repeat(64) : '2'.repeat(64),
        value: {
          kind: 'processing-tools',
          schema_version: '1.9.0',
          cueson: {
            executable: explicit
              ? '/explicit/cueson.exe'
              : '/package-B/cueson.exe',
            executable_sha256: '9'.repeat(64),
          },
          processing: {},
        },
      };
    return response;
  };
  await mount(bridge);
  await click('Processing & pipelines');
  assert.equal(field('Cueson executable path').value, '/explicit/cueson.exe');
  await click('Reset processing tools to installed defaults');
  assert.deepEqual(
    bridge.calls.find((c) => c.operation === 'settings.set').data,
    { section: 'processing_tools', revision: 'b'.repeat(64), value: null },
  );
  assert.equal(field('Cueson executable path').value, '');
  assert.equal(
    field('Edit explicit workspace processing tools').checked,
    false,
  );
  assert.equal(button('Save processing tools').disabled, true);
  assert.match(document.body.textContent, /\/package-B\/cueson.exe/);
  await unmount();
});
test('core fields have associated labels, navigation is native keyboard focusable, help is offline', async () => {
  const bridge = mock();
  await mount(bridge);
  for (const control of document.querySelectorAll('input,select,textarea'))
    assert.ok(
      [...document.querySelectorAll('label')].some(
        (l) => l.htmlFor === control.id,
      ),
    );
  assert.equal(
    document.querySelector('[data-bb-host]').dataset.bbHost,
    'wails',
  );
  assert.equal(document.querySelectorAll('a[href*="help"]').length,0);
  assert.ok(button('Offline help'));
  let opened=0;bridge.OpenHelp=async()=>{opened++;return {result:{opened:true,url:"/assets/help/docs/index.html"}}};
  await act(()=>button('Offline help').click());await tick();
  assert.equal(opened,1);
  assert.equal(document.querySelector('iframe').getAttribute('src'),'/assets/help/docs/index.html');
  await act(()=>button('Close documentation').click());await tick();
  assert.equal(document.activeElement,button('Offline help'));
  bridge.OpenHelp=async()=>({error:{code:'unavailable',message:'Use installer Repair to restore offline help.'}});
  await act(()=>button('Offline help').click());await tick();
  assert.match(document.body.textContent,/Use installer Repair/);
  button('Jobs').focus();
  assert.equal(document.activeElement, button('Jobs'));
  await click('Recordings');
  assert.equal(
    document.querySelector('table caption').textContent,
    'Library recordings',
  );
  await unmount();
});
test('revision conflict displays actionable failure without optimistic term row', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  bridge.Operate = (req) =>
    req.operation === 'terms.set'
      ? Promise.resolve({
          workspace_id: wid,
          error: { code: 'conflict', message: 'Another revision is current.' },
        })
      : original(req);
  await mount(bridge);
  await click('Terms');
  await fill('Canonical term', 'Not persisted');
  await click('Save term');
  assert.match(
    document.querySelector('[role=alert]').textContent,
    /Another revision/,
  );
  assert.equal(
    document.querySelector('table').textContent.includes('Not persisted'),
    false,
  );
  await unmount();
});
test('workspace-open failure remains visible after request ownership changes', async () => {
  const bridge = mock();
  bridge.SelectWorkspace = async () => ({
    error: { code: 'not_found', message: 'Workspace unavailable.' },
  });
  await mount(bridge);
  await click('Change library');
  await fill('Workspace path', '/missing');
  await click('Open workspace');
  assert.match(
    document.querySelector('[role=alert]').textContent,
    /The library could not be found/,
  );
  await unmount();
});
test('malformed saved appearance stays repairable with the authoritative hash revision', async () => {
  const bridge = mock(),
    original = bridge.Operate;
  let repaired = false;
  bridge.Operate = async (request) => {
    const response = await original(request);
    if (request.operation === 'settings.show' && !repaired)
      response.result.sections.appearance = {
        revision: '4'.repeat(64),
        value: null,
        origin: 'workspace',
        error: { code: 'invalid_request', message: 'Invalid appearance.' },
      };
    if (
      request.operation === 'settings.set' &&
      request.data.section === 'appearance'
    )
      repaired = true;
    return response;
  };
  await mount(bridge);
  await click('Settings');
  assert.match(
    document.querySelector('[role=alert]').textContent,
    /appearance is invalid/,
  );
  await fill('Theme preference', 'light');
  await click('Save appearance');
  const saved = bridge.calls.find((c) => c.operation === 'settings.set');
  assert.equal(saved.data.revision, '4'.repeat(64));
  assert.equal(saved.data.value.theme, 'light');
  assert.equal(document.querySelector('[role=alert]'), null);
  await unmount();
});
test('late startup Show cannot replace a newly opened workspace', async () => {
  const bridge = mock();
  let complete;
  bridge.Show = () =>
    new Promise((resolve) => {
      complete = resolve;
    });
  bridge.SelectWorkspace = async () => ({
    result: { workspace_id: mid, display_name: 'New selection' },
  });
  await mount(bridge);
  await fill('Workspace path', '/new');
  await click('Open workspace');
  await act(async () => {
    complete({ workspace_id: wid, result: { display_name: 'Old startup' } });
  });
  await tick();
  assert.equal(document.querySelector('.active-library > span').textContent, 'New selection');
  assert.equal(
    document.querySelector('.active-library > span').textContent === 'Old startup',
    false,
  );
  await unmount();
});


test('native qualification bounds a webview play promise that never settles', async () => {
  const {qualificationPlay}=await import('../.test-build/qualification.js');
  await assert.rejects(qualificationPlay({play:()=>new Promise(()=>{})},5),error=>error.name==='TimeoutError');
  await qualificationPlay({play:async()=>{}},5);
});

test('library seeks reuse the current ticket and a changed track resets media readiness', async () => {
  const bridge = mock();
  const operate = bridge.Operate, opened = [], closed = [], verified = [];
  bridge.Operate = async request => {
    const response = await operate(request);
    if (request.operation === 'media.show') {
      response.result.facts = {streams: [{codec_type:'audio',index:0}, {codec_type:'audio',index:1}]};
    }
    return response;
  };
  const open = async (...args) => {
    opened.push(args);
    return {result:{url:`/media/ticket-${opened.length}`,mime_type:'audio/wav'}};
  };
  bridge.Playback = open;
  bridge.PlaybackTrack = open;
  bridge.ClosePlayback = async url => { closed.push(url); return {result:{}}; };
  bridge.VerifyPlayback = async url => { verified.push(url); return {result:{valid:true}}; };
  await mount(bridge);
  try {
    await click('Recordings');await click('Open Committed speech');
    await click('Seek 1250 ms');
    const old = document.querySelector('audio');
    Object.defineProperty(old, 'readyState', {value:1});
    await act(async () => old.dispatchEvent(new Event('loadedmetadata', {bubbles:true})));
    assert.equal(old.currentTime, 1.25);
    old.currentTime = 2;
    await click('Seek 1250 ms');
    assert.equal(document.querySelector('audio'), old);
    assert.equal(old.currentTime, 1.25);
    assert.equal(opened.length, 1);
    assert.deepEqual(verified, ['/media/ticket-1']);
    assert.deepEqual(closed, []);

    await fill('Playback audio track', '1');
    await click('Seek 1250 ms');
    const fresh = document.querySelector('audio');
    assert.deepEqual(closed, ['/media/ticket-1']);
    assert.deepEqual(opened[1], [mid, 1, 3, '5'.repeat(64), 1]);
    assert.notEqual(fresh, old, 'a different track must prepare a fresh player');
    assert.equal(fresh.readyState, 0);
    assert.equal(fresh.currentTime, 0);
    await act(async () => fresh.dispatchEvent(new Event('loadedmetadata', {bubbles:true})));
    assert.equal(fresh.currentTime, 1.25);
  } finally { await unmount(); }
});

test('library source seek survives an early metadata seek lost before playable data', async () => {
  const bridge = mock();
  await mount(bridge);
  await click('Recordings');await click('Open Committed speech');
  await click('Seek 1250 ms');
  const audio = document.querySelector('audio');
  let ready = 1, time = 0;
  Object.defineProperty(audio, 'readyState', {get: () => ready});
  Object.defineProperty(audio, 'currentTime', {get: () => time,set: value => {time=value;}});
  try {
    await act(async()=>audio.dispatchEvent(new Event('loadedmetadata',{bubbles:true})));
    await act(async()=>audio.dispatchEvent(new Event('seeked',{bubbles:true})));
    time=0;
    assert.equal(audio.currentTime,0,'native decoder can lose a seek before media data arrives');
    ready=2;
    await act(async()=>audio.dispatchEvent(new Event('loadeddata',{bubbles:true})));
    assert.equal(audio.currentTime,1.25,'pending source seek must recover when data becomes playable');
    await act(async()=>audio.dispatchEvent(new Event('seeked',{bubbles:true})));
    audio.currentTime=2;
    ready=4;
    await act(async()=>audio.dispatchEvent(new Event('canplay',{bubbles:true})));
    assert.equal(audio.currentTime,2,'later buffering must preserve user playback after confirmed seek');
  } finally {await unmount();}
});

test('native mount readiness waits for delayed workspace controls and still rejects missing screens', async () => {
  const {qualificationMounted} = await import('../.test-build/qualification.js');
  const host = document.createElement('div');
  host.setAttribute('data-bb-host', 'wails');
  host.innerHTML = '<form></form>';
  document.body.append(host);
  try {
    await assert.rejects(qualificationMounted(1), /screens did not mount/);
    const waiting = qualificationMounted(1000);
    const timer = setTimeout(() => {
      const controls = document.createElement('div');
      controls.setAttribute('aria-label', 'Library controls');
      host.append(controls);
    }, 30);
    try { await waiting; } finally { clearTimeout(timer); }
  } finally { host.remove(); }
});


test('rendered standalone transcript keeps independent limits and replacement election',async()=>{
 const bridge=mock();await mount(bridge);
 await act(async()=>field('Import transcript into an existing recording').click());await tick();
 await fill('Existing recording ID or exact title',mid);await fill('Transcript path or URL','https://example.test/captions.cueson.json');
 await fill('Import speaker attribution','off');await fill('Transcript format','cueson');await fill('Transcript byte limit','4096');await fill('Transcript timeout in milliseconds','30000');
 await act(async()=>field('Replace an existing current transcript').click());await tick();await click('Import');
 const request=bridge.calls.find(c=>c.operation==='media.import');assert.equal(request.data.items[0].record,mid);assert.equal(request.data.items[0].source,undefined);assert.equal(request.data.defaults.replace_transcript,true);assert.equal(request.data.defaults.attribution,'off');assert.equal(request.data.defaults.transcript_max_bytes,4096);assert.equal(request.data.defaults.transcript_timeout_ms,30000);assert.equal(validateNativeRequest(request).valid,true);await unmount();
});

test('invalid numeric admission controls focus the correction and retain the source draft', async () => {
  const bridge = mock();
  await mount(bridge);
  try {
    await fill('Media path or URL', '/fixture.wav');
    await fill('Transcript byte limit', 'NaN');
    await click('Import');
    assert.equal(bridge.calls.some(call => call.operation === 'media.import'), false);
    assert.match(document.querySelector('[role="alert"]').textContent, /Transcript byte limit: Enter 1 to 33,554,432 bytes/);
    assert.equal(document.activeElement, field('Transcript byte limit'));
    assert.equal(field('Transcript byte limit').getAttribute('aria-invalid'), 'true');
    assert.equal(field('Media path or URL').value, '/fixture.wav');
  } finally {
    await unmount();
  }
});

test('rendered replacement submits explicit stable-target elections',async()=>{
 const bridge=mock();await mount(bridge);
 await act(async()=>field('Target existing recording audio').click());await tick();
 await fill('Existing recording ID or exact title',mid);await fill('Media path or URL','/replacement.wav');
 await act(async()=>field('Replace current audio').click());await tick();
 await fill('Existing transcript policy','keep');await fill('Existing roster policy','retain');
 await act(async()=>field('Current transcript applies to replacement audio').click());await tick();await click('Import');
 const req=bridge.calls.find(c=>c.operation==='media.import');assert.equal(req.data.items[0].record,mid);assert.equal(req.data.items[0].kind,'media');assert.equal(req.data.defaults.replace_audio,true);assert.equal(req.data.defaults.existing_transcript,'keep');assert.equal(req.data.defaults.transcript_applies,true);assert.equal(req.data.defaults.existing_roster,'retain');assert.equal(validateNativeRequest(req).valid,true);await unmount();
});
test('audio-only roster distinguishes absent and empty and rereads conflicts',async()=>{
 const bridge=mock(),original=bridge.Operate;let roster={recording_id:mid,declared:false,revision:0,members:[]}, conflict=false;
 bridge.Operate=async req=>{
  if(req.operation.startsWith('recordings.roster.')){
   assert.equal(validateNativeRequest(req).valid,true);bridge.calls.push(req);
   if(req.operation==='recordings.roster.show')return {result:roster};
   if(conflict){roster={...roster,revision:8};return {error:{code:'conflict',message:'Roster changed. Refresh and retry.'}};}
   assert.equal(req.data.expected_revision,roster.revision);roster={...roster,declared:true,revision:7,members:[]};return {result:roster};
  }
  if(req.operation==='recordings.cues')return {error:{code:'not_found',message:'No document'}};
  return original(req);
 };
 await mount(bridge);await click('Recordings');await click('Open Committed speech');assert.match(document.body.textContent,/Roster not declared/);
 await click('Apply roster edit');assert.match(document.body.textContent,/Enter at least one speaker reference/);assert.equal(bridge.calls.filter(c=>c.operation==='recordings.roster.add'||c.operation==='recordings.roster.remove').length,0);
 await click('Clear roster');assert.match(document.body.textContent,/Explicitly empty roster/);assert.match(document.body.textContent,/Revision 7/);
 conflict=true;await fill('Roster speaker references',mid);await click('Apply roster edit');assert.match(document.body.textContent,/Roster changed/);assert.match(document.body.textContent,/Revision 8/);await unmount();
});
test('initial desktop roster preserves explicit empty membership',async()=>{
 const bridge=mock();await mount(bridge);await fill('Media path or URL','/fixture.wav');await act(async()=>field('Declare known speakers at import').click());await tick();await click('Import');const req=bridge.calls.find(c=>c.operation==='media.import');assert.deepEqual(req.data.defaults.known_speakers,[]);assert.equal(validateNativeRequest(req).valid,true);await unmount();
});

test('six backend forms use shared bootstrap and keep initial credentials out of runtime requests',async()=>{
 const b=mock(),bootstrap=[];
 b.BackendSetup=async(action,path,plan,protectedInput,mode,id)=>{const draft=JSON.parse(plan);bootstrap.push({action,path,draft,protected:JSON.parse(protectedInput),mode,id});if(action==='plan'){return {result:{configuration:{...draft,kind:'workspace-config',control_directory:'.insonic',profiles:draft.profiles}}}};if(action==='preflight')return {result:{roles:[{role:'catalog',dimensions:{authentication:'passed'}}]}};return {error:{code:'unavailable',message:'Fixture rejected provisioning'}}};
 b.CancelOperation=async()=>true;await mount(b);await click('Library & storage');
 await fill('Backend workspace path','C:/fixture/new library');await fill('storage backend','s3');await fill('storage endpoint','https://storage.example');await fill('storage bucket','fixture');await fill('storage credential access key','fixture-access');await fill('storage credential secret key','initial-private-secret');await fill('catalog backend','postgresql');await fill('catalog host','db.example');await fill('graph backend','arcadedb');await fill('graph endpoint','https://graph.example');
 await click('Preflight selected backends');const probe=bootstrap.find(x=>x.action==='preflight');assert.ok(probe);assert.equal(probe.draft.profiles.storage.adapter_id,'s3');assert.equal(probe.draft.profiles.catalog.configuration.tls_mode,'verify-full');assert.equal(probe.draft.profiles.graph.adapter_id,'arcadedb');assert.ok(Object.values(probe.protected.session).some(v=>v.secret_key==='initial-private-secret'));assert.equal(JSON.stringify(probe.draft).includes('initial-private-secret'),false);assert.equal(JSON.stringify(b.calls.filter(x=>x.operation!=='Credential')).includes('initial-private-secret'),false);
 await fill('storage backend','filesystem');await fill('catalog backend','sqlite');await fill('graph backend','ladybugdb');await click('Prepare backend plan');const local=bootstrap.filter(x=>x.action==='plan').at(-1);assert.deepEqual(Object.values(local.draft.profiles).map(x=>x.adapter_id),['filesystem','sqlite','ladybugdb']);await unmount();
});

test('qualification event-loop turn yields to pending work without hidden-window timer sleeps', {timeout:testTiming.frontend_seconds*1000}, async () => {
  const {qualificationTurn}=await import('../.test-build/qualification.js');
  const original=globalThis.setTimeout;
  let timerCalls=0;
  let completed=false;
  try {
    globalThis.setTimeout=()=>{timerCalls++;throw new Error('hidden timers must not pace a UI action');};
    const pending=qualificationTurn().then(()=>{completed=true;});
    await Promise.resolve();
    assert.equal(completed,false,'an event-loop turn must yield beyond microtasks');
    await pending;
    assert.equal(completed,true);
    assert.equal(timerCalls,0);
  } finally {globalThis.setTimeout=original;}
});

test('qualification waits for an asynchronously populated select instead of silently choosing the empty value', {timeout:testTiming.frontend_seconds*1000}, async()=>{
 const {qualificationValue,qualificationTurn}=await import('../.test-build/qualification.js');
 const select=document.createElement('select');select.add(new window.Option('Explicit choices',''));document.body.append(select);
 let selected='';select.addEventListener('change',()=>{selected=select.value;});
 try {
  const pending=qualificationValue(select,'saved-preset',1000);
  await qualificationTurn();assert.equal(selected,'');
  select.add(new window.Option('Saved preset','saved-preset'));
  await pending;assert.equal(select.value,'saved-preset');assert.equal(selected,'saved-preset');
 } finally {select.remove();}
});
test('qualification actions commit React state before the next control inspects it', async()=>{
 const {qualificationAction}=await import('../.test-build/qualification.js');
 const {useState}=await import('react');const container=document.createElement('div');document.body.append(container);const fixture=createRoot(container);
 function Fixture(){const [value,setValue]=useState('Ready');return createElement('button',{onClick:()=>setValue('Working')},value);}
 try {
  await act(()=>fixture.render(createElement(Fixture)));
  await act(()=>{qualificationAction(()=>container.querySelector('button').click());assert.equal(container.textContent,'Working');});
 } finally {await act(()=>fixture.unmount());container.remove();}
});

test('Ask retries durable work and plays current citations from both recordings', async () => {
  const bridge = mock(), original = bridge.Operate;
  const second = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
  const answerID = 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee';
  const provider = { enabled: true, route: 'local', adapter: 'ollama', contract_version: '1', endpoint: 'http://127.0.0.1:11434', model: 'fixture-model' };
  const records = {
    [mid]: { revision: 2, title: 'First recording', digest: '2'.repeat(64) },
    [second]: { revision: 4, title: 'Second recording', digest: '4'.repeat(64) },
  };
  const claims = Object.entries(records).map(([id, entry], index) => ({
    id: `claim-${index}`, text: `Statement ${index}`, support: 'supported',
    citations: [{ evidence_id: `evidence-${index}`, quote: `Exact quotation ${index}`, reference: {
      recording_id: id, recording_revision: String(index + 3), document_digest: String(index + 7).repeat(64),
      source_digest: entry.digest, source: { start_us: index ? '5700000' : '2345678' },
      ...(index ? { stream_index: 0 } : {}),
    } }],
  }));
  let work, lostAdmission = true, stale = false;
  bridge.Operate = async request => {
    const response = await original(request);
    switch (request.operation) {
      case 'query.assistance-show': return { result: { configuration: provider } };
      case 'answers.request':
        work ??= { work_id: request.request_id, state: 'running', phase: 'retrieval' };
        if (lostAdmission) {
          lostAdmission = false;
          return { error: { code: 'unavailable', message: 'Fixture lost the admission response.' } };
        }
        return { result: work };
      case 'work.cancel':
        work = { ...work, state: 'cancelled' };
        return { result: work };
      case 'answers.retry':
        work = { work_id: request.request_id, state: 'succeeded', result: { accepted: true, answer_id: answerID } };
        return { result: work };
      case 'work.show': return { result: work };
      case 'answers.show': return { result: {
        accepted: true, freshness: stale ? 'stale' : 'current', answer: {
          id: answerID, work_id: work.work_id, independent_families: 2, answer: { state: 'complete', claims },
        },
      } };
      case 'media.show': return { result: records[request.item_id] };
      default: return response;
    }
  };
  const playback = async (...identity) => {
    bridge.calls.push({ operation: 'citation-playback', identity });
    return { result: { url: '/media/' + identity[0], mime_type: 'audio/wav' } };
  };
  bridge.Playback = playback;
  bridge.PlaybackTrack = playback;
  await mount(bridge);
  try {
    await click('Explore');
    await click('Ask');
    assert.match(field('Answer provider').textContent, /Local.*fixture-model/);
    await fill('Question', 'What do both recordings say?');
    await click('Ask question');
    await click('Ask question');
    const submits = bridge.calls.filter(call => call.operation === 'answers.request');
    assert.equal(submits.length, 2);
    assert.equal(submits[0].request_id, submits[1].request_id);
    assert.deepEqual(submits[1].data.configuration.provider, provider);
    assert.match(document.body.textContent, /Finding matching passages/);
    await click('Library');
    await click('Explore');
    await click('Ask');
    assert.match(document.body.textContent, /Finding matching passages/);
    assert.equal(bridge.calls.filter(call => call.operation === 'answers.request').length, 2);
    await click('Cancel answer');
    assert.match(document.body.textContent, /Answer job cancelled/);
    await click('Retry answer');
    const retry = bridge.calls.find(call => call.operation === 'answers.retry');
    assert.equal(retry.item_id, submits[0].request_id);
    assert.notEqual(retry.request_id, retry.item_id);
    assert.match(document.body.textContent, /Evidence from 2 source groups/);
    assert.match(document.body.textContent, /Exact quotation 0.*Exact quotation 1/s);
    await click('Find');
    await click('Ask');
    assert.match(document.body.textContent, /Exact quotation 0.*Exact quotation 1/s);
    await click('Play First recording at 0:02');
    const audio = document.querySelector('audio[aria-label="Answer source audio"]');
    await act(async () => audio.dispatchEvent(new Event('loadedmetadata')));
    assert.equal(audio.currentTime, 2.345678);
    await click('Play Second recording at 0:05');
    assert.deepEqual(bridge.calls.filter(call => call.operation === 'citation-playback').map(call => call.identity), [
      [mid, 2, 3, '7'.repeat(64)], [second, 4, 4, '8'.repeat(64), 0],
    ]);
    stale = true;
    await click('Refresh answer');
    assert.match(document.body.textContent, /sources of this saved answer have changed/);
    assert.equal(document.querySelector('audio[aria-label="Answer source audio"]'), null);
    assert.equal([...document.querySelectorAll('button')].some(node => node.textContent === 'Play First recording at 0:02'), false);
  } finally {
    await unmount();
  }
});

test('Originals pages through named copies, saves the chosen occurrence, and reports unavailable originals', async () => {
  const bridge = mock(), original = bridge.Operate;
  const legacy = 'cccccccc-cccc-4ccc-8ccc-cccccccccccc';
  const first = 'dddddddd-dddd-4ddd-8ddd-dddddddddddd';
  const second = 'eeeeeeee-eeee-4eee-8eee-eeeeeeeeeeee';
  const destinations = ['', 'C:/fixture/saved.mp3'];
  bridge.Choose = async kind => {
    assert.equal(kind, 'original-output');
    return destinations.shift();
  };
  bridge.Operate = async request => {
    const response = await original(request);
    if (request.operation === 'timeline.library' && request.data.view === 'recordings') response.result.items.push({id: legacy, title: 'Legacy source', media_type: 'audio', transcript: 'missing'});
    if (request.operation === 'media.show' && request.item_id === legacy) response.result = {id: legacy, title: 'Legacy source'};
    if (request.operation === 'recordings.cues' && request.item_id === legacy) return {error: {code: 'not_found', message: 'No transcript'}};
    if (request.operation === 'media.originals') {
      if (request.item_id === legacy) return {result: {items: [], next_id: '', original_preservation: 'unavailable'}};
      const after = request.data.after_id;
      return {result: {
        items: [after ? {id: second, filename: 'renamed.mp3', size_bytes: 420} :
          {id: first, filename: 'first.mp3', size_bytes: 420, dates: {selected: {literal: '1999-05-06'}}}],
        next_id: after ? '' : first, original_preservation: 'available',
      }};
    }
    if (request.operation === 'media.export-original') return {result: {destination: request.data.destination}};
    return response;
  };
  await mount(bridge);
  try {
    await click('Recordings');await click('Open Committed speech');
    await click('Show original files');
    assert.match(document.body.textContent, /first\.mp3.*1999-05-06/s);
    await click('More original files');
    await click('Save renamed.mp3 as');
    assert.equal(bridge.calls.some(call => call.operation === 'media.export-original'), false);
    await click('Save renamed.mp3 as');
    const saved = bridge.calls.find(call => call.operation === 'media.export-original');
    assert.equal(saved.item_id, second);
    assert.deepEqual(saved.data, {destination: 'C:/fixture/saved.mp3'});
    assert.match(document.body.textContent, /Saved renamed\.mp3 to C:\/fixture\/saved\.mp3/);
    await click('Back to recordings');await click('Open Legacy source');
    await click('Show original files');
    assert.match(document.body.textContent, /No exact original is available/);
  } finally {
    await unmount();
  }
});
