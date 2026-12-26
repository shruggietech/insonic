// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState } from 'react';
import { Client, RuntimeError, type Obj } from './client';
import { Actions, Area, Button, Card, Check, Select } from './components';
import type { AskPassage } from './find';
import { uuid } from './forms';
import { PlaybackPlayer, usePlayback } from './playback';
import type { Run } from './screens';
import { clockSeconds, type OpenSource } from './source-link';

type Provider = Obj & { enabled: boolean; model: string; route: 'local' | 'hosted' };
type AnswerPipeline = { id: string; name: string; revision: number; configuration?: { answer_synthesis?: { provider?: Provider } } };
type Citation = {
  evidence_id: string;
  quote: string;
  reference: {
    recording_id: string;
    recording_revision: string;
    document_digest: string;
    source_digest: string;
    source?: { start_us: string };
    stream_index?: number;
  };
};
type Claim = { id: string; text: string; support: string; uncertainty?: string; citations?: Citation[] };
type Work = {
  work_id: string;
  state: string;
  phase: string;
  error?: string;
  election?: { route: Provider['route']; provider?: { model?: string } };
  result?: { answer_id?: string; accepted?: boolean };
};
type BiographyContext = { entries: Array<{
  speaker_id: string; canonical_name?: string; revision: number; source_id: string;
  facts?: Array<{ id: string; text: string; authority: string; dates?: { earliest: string; latest: string; precision: string } }>;
  sources?: Array<{ id: string; title: string }>;
}> };
type Inspection = { accepted: boolean; freshness: string; answer: { id: string; work_id: string; independent_families: number;
  answer: { state: string; claims: Claim[] }; saved_biography_context?: BiographyContext } };

const running = (state: string) => state === 'pending' || state === 'running';
const retryable = (state: string) => ['failed', 'cancelled', 'interrupted'].includes(state);
const phaseLabels: Record<string, string> = {
  retrieval: 'Finding matching passages', context: 'Preparing source excerpts',
  synthesis: 'Generating an answer', validation: 'Checking citations', publication: 'Saving the answer',
};
const stateLabels: Record<string, string> = {
  pending: 'Waiting to start', running: 'Answer in progress', succeeded: 'Answer job finished',
  failed: 'Answer job failed', cancelled: 'Answer job cancelled', interrupted: 'Answer job interrupted',
};

function clockLabel(seconds: number) {
  const whole = Math.floor(seconds);
  const minutes = Math.floor(whole / 60);
  return `${minutes}:${String(whole % 60).padStart(2, '0')}`;
}

function providerLabel(provider: Provider) {
  return `${provider.route === 'local' ? 'Local' : 'Hosted'} · ${provider.model}`;
}

function configured(provider?: Provider): provider is Provider {
  return Boolean(provider?.enabled && provider.model && ['local', 'hosted'].includes(provider.route));
}

export function Answers({ client, run, passages, onClear, active, scope, onScope, openSource, openJob }: {
  client: Client;
  run: Run;
  passages: AskPassage[];
  onClear: () => void;
  active: boolean;
  scope: 'selected' | 'all';
  onScope: (scope: 'selected' | 'all') => void;
  openSource: OpenSource;
  openJob?: (id: string) => void;
}) {
  const [question, setQuestion] = useState('');
  const [includeBiography, setIncludeBiography] = useState(false);
  const [savedProvider, setSavedProvider] = useState<Provider>();
  const [pipelines, setPipelines] = useState<AnswerPipeline[]>([]);
  const [nextPipeline, setNextPipeline] = useState('');
  const [pipelineID, setPipelineID] = useState('');
  const [providersLoaded, setProvidersLoaded] = useState(false);
  const [workID, setWorkID] = useState(client.answerWorkID);
  const [work, setWork] = useState<Work>();
  const [inspection, setInspection] = useState<Inspection>();
  const [titles, setTitles] = useState<Record<string, string>>({});
  const [readError, setReadError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const [busy, setBusy] = useState(false);
  const operation = useRef<AbortController | null>(null);
  const visited = useRef(false);
  const admittedRequest = useRef<{ key: string; id: string } | null>(null);
  const citationRequest = useRef(0);
  const player = usePlayback(client, () => {
    citationRequest.current++;
    setInspection(current => current && { ...current, freshness: 'unknown' });
    setReadError('The source changed or playback expired. Refresh the answer before playing again.');
  });

  function clearPlayback() {
    citationRequest.current++;
    player.clear();
  }

  useEffect(() => {
    if (!active) {
      clearPlayback();
      return;
    }
    // Workspace work may have been accepted while a navigation invalidated
    // the admission response. Recover the same durable request on return.
    if (visited.current && client.answerWorkID && client.answerWorkID !== workID)
      setWorkID(client.answerWorkID);
    visited.current = true;
  }, [active]);

  async function loadPipelines(signal?: AbortSignal, afterID = '', retainID = '') {
    const page = await client.call('pipelines.list', '', { limit: 100, ...(afterID ? { after_id: afterID } : {}) }, signal);
    const items: AnswerPipeline[] = page.items;
    if (retainID && !items.some(item => item.id === retainID)) {
      try {
        const retained = await client.call('pipelines.show', retainID, undefined, signal);
        items.push(retained);
      } catch (error) {
        if (!(error instanceof RuntimeError) || error.code !== 'not_found') throw error;
      }
    }
    setPipelines(current => afterID ? [...current, ...items.filter(item => !current.some(prior => prior.id === item.id))] : items);
    setNextPipeline(page.next_id ?? '');
  }

  useEffect(() => {
    if (!active) return;
    const controller = new AbortController();
    setProvidersLoaded(false);
    void run(async () => {
      const saved = await client.call('query.assistance-show', '', undefined, controller.signal);
      setSavedProvider(saved.configuration);
      await loadPipelines(controller.signal, '', pipelineID);
      setProvidersLoaded(true);
    });
    return () => controller.abort();
  }, [client, active]);

  useEffect(() => () => {
    operation.current?.abort();
    citationRequest.current++;
  }, [client]);

  useEffect(() => {
    if (!active || !workID || busy) return;
    const controller = new AbortController();
    const { signal } = controller;
    let timer: ReturnType<typeof setTimeout> | undefined;
    async function read() {
      let foundWork = false;
      try {
        const current: Work = await client.call('work.show', workID, undefined, signal);
        if (operation.current) return;
        foundWork = true;
        if (admittedRequest.current?.id === current.work_id) admittedRequest.current = null;
        if (inspection && inspection.answer.work_id !== current.work_id) {
          clearPlayback();
          setInspection(undefined);
          setTitles({});
        }
        setWork(current);
        setReadError('');
        if (running(current.state)) {
          timer = setTimeout(() => void read(), 1000);
          return;
        }
        if (current.state !== 'succeeded') return;
        if (!current.result?.accepted || !current.result.answer_id) {
          clearPlayback();
          setInspection(undefined);
          setReadError('The job has no accepted answer to show.');
          return;
        }
        const view: Inspection = await client.call('answers.show', current.result.answer_id, undefined, signal);
        if (operation.current) return;
        if (!view.accepted || view.answer.work_id !== workID || view.answer.id !== current.result.answer_id) {
          clearPlayback();
          setInspection(undefined);
          setReadError('The saved answer could not be confirmed.');
          return;
        }
        if (view.freshness !== 'current') clearPlayback();
        setInspection(view);
        const citedIDs = new Set(view.answer.answer.claims.flatMap(claim => (claim.citations ?? []).map(citation => citation.reference.recording_id)));
        for (const id of citedIDs) {
          try {
            const entry = await client.call('media.show', id, undefined, signal);
            if (operation.current) return;
            if (typeof entry.title === 'string') setTitles(previous => ({ ...previous, [id]: entry.title }));
          } catch {
            if (signal.aborted) return;
          }
        }
      } catch (error) {
        if (signal.aborted || operation.current) return;
        clearPlayback();
        if (!foundWork && error instanceof RuntimeError && error.code === 'not_found') {
          if (client.answerWorkID === workID) client.answerWorkID = '';
          setWorkID('');
          setWork(undefined);
          setReadError('The previous answer job is no longer available. Ask a new question.');
          return;
        }
        setInspection(previous => previous && { ...previous, freshness: 'unknown' });
        setReadError('The answer status could not be read. Refresh the job to try again.');
      }
    }
    void read();
    return () => {
      clearTimeout(timer);
      controller.abort();
    };
  }, [client, workID, busy, refresh, active]);

  function perform(action: (signal: AbortSignal) => Promise<void>) {
    if (operation.current) return;
    const controller = new AbortController();
    operation.current = controller;
    setBusy(true);
    void run(async () => {
      try {
        await action(controller.signal);
      } finally {
        operation.current = null;
        if (!controller.signal.aborted) setBusy(false);
      }
    });
  }

  function admit(operationName: 'answers.request' | 'answers.retry', id: string, data?: Obj) {
    perform(async signal => {
      // Reuse the admission ID if the runtime accepted work before the response was lost.
      const key = JSON.stringify([operationName, id, data]);
      const request = admittedRequest.current?.key === key ? admittedRequest.current : { key, id: uuid() };
      admittedRequest.current = request;
      client.answerWorkID = request.id;
      let next: Work;
      try {
        next = await client.call(operationName, id, data, signal, request.id);
      } catch (error) {
        if (!(error instanceof RuntimeError) || error.code !== 'unavailable') throw error;
        setReadError('The answer request could not be confirmed. Check the provider or retry the question.');
        return;
      }
      if (next.work_id !== request.id) throw new Error('The answer job identity could not be confirmed.');
      admittedRequest.current = null;
      clearPlayback();
      setInspection(undefined);
      setTitles({});
      setReadError('');
      setWorkID(next.work_id);
      setWork(next);
    });
  }

  const pipelineOptions = pipelines.filter(pipeline => configured(pipeline.configuration?.answer_synthesis?.provider));
  const selectedPipeline = pipelineOptions.find(pipeline => pipeline.id === pipelineID);
  const provider = providersLoaded
    ? pipelineID ? selectedPipeline?.configuration?.answer_synthesis?.provider : savedProvider
    : undefined;
  const workActive = Boolean(workID && (!work || running(work.state)));
  const selectedPassages = scope === 'selected' ? passages : [];
  function ask() {
    if (!question.trim() || !configured(provider) || workActive) return;
    admit('answers.request', '', {
      request: {
        version: '1.8.0', question: question.trim(),
        ...(selectedPassages.length ? {
          filters: {
            media_ids: [...new Set(selectedPassages.map(passage => passage.mediaID))],
            entity_ids: selectedPassages.map(passage => passage.entityID),
          },
          budget: { neighbor_cues: 0 },
          traversal: { direction: 'both', max_depth: 1, relationship_types: ['contains-cue'] },
        } : {}),
      },
      ...(includeBiography ? { use_saved_biography: true } : {}),
      ...(selectedPipeline ? { pipeline_id: selectedPipeline.id, pipeline_revision: selectedPipeline.revision } : { configuration: { provider } }),
    });
  }

  function play(citation: Citation, seconds: number, returnFocus?: HTMLElement) {
    const intent = ++citationRequest.current;
    void run(async () => {
      const reference = citation.reference;
      const entry = await client.call('media.show', reference.recording_id);
      if (intent !== citationRequest.current) return;
      const recordingRevision = Number(reference.recording_revision);
      if (entry.digest !== reference.source_digest || !Number.isSafeInteger(entry.revision) || entry.revision < 1 ||
          !Number.isSafeInteger(recordingRevision) || recordingRevision < 1) {
        setInspection(current => current && { ...current, freshness: 'stale' });
        clearPlayback();
        throw new Error('This citation no longer points to the current recording.');
      }
      const source = {
        mediaID: reference.recording_id,
        mediaRevision: entry.revision,
        recordingRevision,
        documentDigest: reference.document_digest,
        streamIndex: reference.stream_index,
        sourceDigest: reference.source_digest,
        seconds,
        text: citation.quote,
      };
      if (returnFocus) openSource(source, returnFocus);
      else await player.play(source, seconds);
    });
  }

  const envelope = inspection?.answer.answer;
  const canPlay = inspection?.freshness === 'current';
  const sourceIDs = envelope?.claims.flatMap(claim => (claim.citations ?? []).map(citation => citation.reference.recording_id)) ?? [];
  const sources = [...new Set(sourceIDs)];
  return <>
    <Card heading="Ask your library">
      <form onSubmit={event => { event.preventDefault(); ask(); }}>
        <Select label="Answer scope" value={scope} onChange={value => onScope(value === 'selected' ? 'selected' : 'all')}
          disabled={busy || workActive} options={[
            { value: 'all', label: 'Whole library' },
            ...(passages.length ? [{ value: 'selected', label: `Selected passages (${passages.length})` }] : []),
          ]} />
        {selectedPassages.length > 0 && <>
          <p>Using {selectedPassages.length} selected {selectedPassages.length === 1 ? 'passage' : 'passages'}</p>
          <ul>{selectedPassages.map(passage => <li key={passage.entityID}>{passage.label}</li>)}</ul>
          <Button variant="secondary" disabled={busy || workActive} onClick={onClear}>Clear selection</Button>
        </>}
        <Area label="Question" value={question} onChange={setQuestion} />
        <Check label="Use saved speaker biographies in this answer" value={includeBiography} onChange={setIncludeBiography} disabled={busy || workActive} />
        <Select label="Answer provider" value={pipelineID} onChange={setPipelineID} disabled={busy} options={[
          { value: '', label: configured(savedProvider) ? `Saved provider (${providerLabel(savedProvider)})` : 'No saved provider configured' },
          ...(pipelineID && !selectedPipeline ? [{ value: pipelineID, label: 'Selected pipeline unavailable' }] : []),
          ...pipelineOptions.map(pipeline => ({ value: pipeline.id, label: `${pipeline.name} (${providerLabel(pipeline.configuration!.answer_synthesis!.provider!)})` })),
        ]} />
        {nextPipeline && <Button variant="secondary" onClick={() => run(() => loadPipelines(undefined, nextPipeline))}>More answer providers</Button>}
        {providersLoaded && !configured(provider) && <p>Configure a model in advanced query assistance, or choose a saved answer pipeline.</p>}
        {configured(provider) && provider.route === 'hosted' && <p>The selected hosted provider receives the question and supporting transcript excerpts{includeBiography ? ', plus the elected biography background' : ''}.</p>}
        <div className="view-toolbar">
          <Button type="submit" disabled={!configured(provider) || !question.trim() || busy || workActive}>Ask question</Button>
        </div>
      </form>
      {!workID && readError && <p role="status">{readError}</p>}
    </Card>
    {workID && <Card heading="Answer status">
      <p className="view-message" role="status">{work ? stateLabels[work.state] ?? 'Answer job status' : 'Reading answer status'}{work?.state === 'running' && phaseLabels[work.phase] ? ` · ${phaseLabels[work.phase]}` : ''}</p>
      {work?.election?.provider?.model && <p>{work.election.route === 'local' ? 'Local' : 'Hosted'} · {work.election.provider.model}</p>}
      {work?.error && <p>{work.error.replaceAll('_', ' ')}</p>}
      {readError && <p role="status">{readError}</p>}
      <Actions>
        <Button variant="secondary" disabled={busy} onClick={() => setRefresh(value => value + 1)}>Refresh answer</Button>
        {work && openJob && <Button variant="secondary" onClick={() => openJob(work.work_id)}>Open answer job</Button>}
        {work && (running(work.state) || work.state === 'interrupted') && <Button variant="secondary" disabled={busy}
          onClick={() => perform(async signal => setWork(await client.call('work.cancel', work.work_id, undefined, signal)))}>Cancel answer</Button>}
        {work && retryable(work.state) && <Button variant="secondary" disabled={busy} onClick={() => admit('answers.retry', work.work_id)}>Retry answer</Button>}
      </Actions>
    </Card>}
    {envelope && <Card heading="Answer and sources">
      {!canPlay && <p className="view-message" role="status">{inspection?.freshness === 'stale'
        ? 'The sources of this saved answer have changed. Ask again to use current evidence.'
        : 'Source authority could not be confirmed for this saved answer. Refresh it or ask again.'}</p>}
      {inspection && <p>Evidence from {inspection.answer.independent_families} source {inspection.answer.independent_families === 1 ? 'group' : 'groups'}</p>}
      {envelope.state === 'partial' && <p>The available sources answer only part of the question.</p>}
      {envelope.state === 'insufficient' && <p>The available sources did not support an answer.</p>}
      {envelope.claims.map(claim => <article className="answer-claim" key={claim.id}>
        <p>{claim.text}</p>
        {claim.support !== 'supported' && <p>{claim.uncertainty || 'Support is uncertain for this statement.'}</p>}
        {(claim.citations ?? []).map((citation, index) => {
          const id = citation.reference.recording_id;
          const name = titles[id] || `Recording ${sources.indexOf(id) + 1}`;
          const seconds = clockSeconds(citation.reference.source?.start_us);
          return <blockquote key={`${citation.evidence_id}:${index}`}>
            <p>{citation.quote}</p>
            <footer>{name}{seconds === undefined ? ' · Source time unavailable' : ` · ${clockLabel(seconds)}`}</footer>
            {canPlay && seconds !== undefined && <Actions>
              <Button onClick={() => play(citation, seconds)}>Play {name} at {clockLabel(seconds)}</Button>
              <Button variant="secondary" onClick={event => play(citation, seconds, event.currentTarget)}>Open source in Library</Button>
            </Actions>}
          </blockquote>;
        })}
      </article>)}
      {canPlay && <PlaybackPlayer controller={player} audioLabel="Answer source audio" videoLabel="Answer source video" />}
    </Card>}
    {inspection?.answer.saved_biography_context?.entries.length ? <Card heading="Saved speaker background">
      {inspection.answer.saved_biography_context.entries.map(entry => <article key={entry.speaker_id}>
        <h3>{entry.canonical_name || entry.speaker_id}</h3>
        <p>Biography revision {entry.revision} · {entry.source_id}</p>
        {entry.facts?.length ? <ul>{entry.facts.map(fact => <li key={fact.id}>
          {fact.text} ({fact.authority}){fact.dates ? ` · ${fact.dates.earliest} to ${fact.dates.latest} (${fact.dates.precision})` : ''}
        </li>)}</ul> : null}
        {entry.sources?.length ? <ul>{entry.sources.map(source => <li key={source.id}>{source.title} · {source.id}</li>)}</ul> : null}
      </article>)}
      <p>Open the saved biography in Speakers to read its source references.</p>
    </Card> : null}
  </>;
}
