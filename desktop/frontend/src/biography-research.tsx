// SPDX-License-Identifier: Apache-2.0
import { useRef, useState } from 'react';
import { Actions, Button, Card, Check, Facts, Input, Select } from './components';
import { useCatalogSave } from './catalog-save';
import { Client, type Obj } from './client';
import { uuid } from './forms';
import type { Run } from './screens';

const modes = [
  { value: 'off', label: 'Off' },
  { value: 'saved-only', label: 'Saved only' },
  { value: 'missing-or-stale', label: 'Research missing or stale' },
];
const inherit = { value: 'inherit', label: 'Use workspace default' };

type Policy = { revision: number; selected_mode: string; policy: Obj };
type Person = { speaker_id: string; state: string; revision?: number; error?: string };
type Plan = { items: Person[]; subjects: Array<{ speaker_id: string; name: string }>; configuration?: Obj; max_run_calls: number; max_run_ms: number; plan_digest: string };
type Work = { work_id: string; state: string; result?: { items?: Person[] } };

export function BiographyPolicy({ client, run, recordingID }: { client: Client; run: Run; recordingID?: string }) {
  const [policy, setPolicy] = useState<Policy>();
  const [mode, setMode] = useState('off');
  const [model, setModel] = useState('');
  const [credential, setCredential] = useState('');
  const [stale, setStale] = useState('180');
  const [calls, setCalls] = useState('12');
  const [seconds, setSeconds] = useState('600');
  const { saving, save } = useCatalogSave(client, run);

  function accept(value: Policy) {
    setPolicy(value);
    setMode(value.selected_mode);
    setModel(value.policy.configuration?.model ?? '');
    setCredential(value.policy.configuration?.credential_id ?? '');
    setStale(String(value.policy.stale_days));
    setCalls(String(value.policy.max_run_calls));
    setSeconds(String(value.policy.max_run_ms / 1000));
  }

  const savePolicy = () => save(async catalog => {
    if (!policy) return;
    const limits = recordingID ? {} : {
      stale_days: Number(stale), max_run_calls: Number(calls), max_run_ms: Number(seconds) * 1000,
      ...(model.trim() ? { configuration: { ...policy.policy.configuration, model: model.trim(), credential_id: credential.trim() } } : {}),
    };
    const accepted = await catalog.call('speakers.biography-policy', recordingID || '', { expected_revision: policy.revision, mode, ...limits });
    if (catalog.workspace === client.workspace) accept(accepted);
  });

  return <Card heading={recordingID ? 'Recording biography policy' : 'Workspace biography policy'}>
    {!policy ? <Button variant="secondary" onClick={() => run(async () => accept(await client.call('speakers.biography-policy', recordingID || '')))}>
      Read biography policy
    </Button> : <form onSubmit={event => { event.preventDefault(); savePolicy(); }}>
      <Select label={recordingID ? 'Recording biography mode' : 'Default biography mode'} value={mode} onChange={setMode} options={recordingID ? [inherit, ...modes] : modes} disabled={saving} />
      {recordingID ? <p>Effective mode {modes.find(option => option.value === policy.policy.mode)?.label ?? policy.policy.mode}</p> : <>
        <Input label="OpenAI research model" value={model} onChange={setModel} disabled={saving} />
        <Input label="Research credential ID" value={credential} onChange={setCredential} description="Use the ID of a saved workspace credential." required={Boolean(model.trim())} disabled={saving} />
        <Input type="number" label="Refresh after days" value={stale} onChange={setStale} required disabled={saving} />
        <Input type="number" label="Provider requests per run" value={calls} onChange={setCalls} required disabled={saving} />
        <Input type="number" label="Seconds per run" value={seconds} onChange={setSeconds} required disabled={saving} />
      </>}
      <Button type="submit" disabled={saving}>Save biography policy</Button>
    </form>}
  </Card>;
}

export function BiographyResearch({ client, run, speakerIDs, recordingID }: {
  client: Client; run: Run; speakerIDs?: string[]; recordingID?: string;
}) {
  const [mode, setMode] = useState('inherit');
  const [plan, setPlan] = useState<Plan>();
  const [work, setWork] = useState<Work>();
  const [busy, setBusy] = useState(false);
  const admission = useRef<{ key: string; id: string } | undefined>(undefined);
  const input = {
    ...(speakerIDs?.length ? { speaker_ids: speakerIDs } : {}),
    ...(recordingID ? { recording_id: recordingID } : {}),
    ...(mode !== 'inherit' ? { mode } : {}),
  };
  const perform = (task: () => Promise<void>) => run(async () => {
    setBusy(true);
    try { await task(); } finally { setBusy(false); }
  });
  if (!recordingID && !speakerIDs?.length) return null;

  return <Card heading={recordingID ? 'Research declared roster' : 'Research speaker biographies'}>
    <Select label="Biography research mode" value={mode} onChange={next => { setPlan(undefined); setMode(next); }} disabled={busy}
      options={[{ value: 'inherit', label: 'Use saved policy' }, ...modes, { value: 'refresh', label: 'Refresh now' }]} />
    <Actions>
      <Button variant="secondary" disabled={busy} onClick={() => perform(async () => {
        setPlan(await client.call('speakers.biography-plan', '', input));
      })}>Preview biography research</Button>
      {plan && plan.subjects.length > 0 && <Button disabled={busy} onClick={() => perform(async () => {
        const elected = { ...input, expected_plan: plan.plan_digest };
        const key = JSON.stringify(elected);
        if (admission.current?.key !== key) admission.current = { key, id: uuid() };
        const result = await client.call('speakers.biography-research', '', elected, undefined, admission.current.id);
        admission.current = undefined;
        if (result.work_id) {
          setWork(result);
          setPlan(undefined);
        } else setPlan(result);
      })}>Start biography research</Button>}
    </Actions>
    {plan && <>
      <p>{plan.subjects.length} selected for public research</p>
      {plan.configuration && plan.subjects.length > 0 && <Facts value={{
        provider: plan.configuration.adapter, model: plan.configuration.model, provider_requests_per_run: plan.max_run_calls,
        research_seconds_per_run: plan.max_run_ms / 1000, requests_per_speaker_attempt: plan.configuration.max_provider_calls,
        web_searches_per_speaker_attempt: plan.configuration.max_tool_calls, page_fetches_per_speaker_attempt: plan.configuration.max_fetch_attempts,
      }} />}
      <BiographyOutcomes items={plan.items} names={Object.fromEntries(plan.subjects.map(subject => [subject.speaker_id, subject.name]))} />
    </>}
    {work && <>
      <p role="status">Biography research {work.state}</p>
      <BiographyOutcomes items={work.result?.items ?? []} />
      <Actions>
        <Button variant="secondary" disabled={busy} onClick={() => perform(async () => setWork(await client.call('work.show', work.work_id)))}>Read research status</Button>
        {['failed', 'interrupted', 'cancelled'].includes(work.state) && <Button variant="secondary" disabled={busy}
          onClick={() => perform(async () => setWork(await client.call('work.retry', work.work_id)))}>Retry unfinished research</Button>}
        {['pending', 'running'].includes(work.state) && <Button variant="secondary" disabled={busy}
          onClick={() => perform(async () => setWork(await client.call('work.cancel', work.work_id)))}>Cancel research</Button>}
      </Actions>
    </>}
  </Card>;
}

function BiographyOutcomes({ items, names = {} }: { items: Person[]; names?: Record<string, string> }) {
  if (items.length === 0) return null;
  return <ul>{items.map(item => <li key={item.speaker_id}>
    {names[item.speaker_id] || <code>{item.speaker_id}</code>} {item.state.replaceAll('-', ' ')}{item.error ? ` (${item.error.replaceAll('_', ' ')})` : ''}
  </li>)}</ul>;
}

export function BiographyDiscovery({ client, run, recordingID }: { client: Client; run: Run; recordingID: string }) {
  const [include, setInclude] = useState(false);
  const [work, setWork] = useState<Work>();
  const [context, setContext] = useState<Obj | null>();
  return <Card heading="Contextual speaker discovery">
    <Check label="Use saved biographies for discovery" value={include} onChange={setInclude} />
    <Button variant="secondary" onClick={() => run(async () => {
      setContext(undefined);
      setWork(await client.call('speakers.discover', recordingID, { use_saved_biography: include }));
    })}>Run speaker discovery</Button>
    {work && <p role="status">Discovery {work.state}. View the job in Jobs.</p>}
    <Button variant="secondary" onClick={() => run(async () => {
      const result = await client.call('speakers.hypotheses', recordingID);
      setContext(result.aggregate?.provenance?.saved_biography_context ?? null);
    })}>Read discovery biography context</Button>
    {context === null && <p>No saved biography context in the current discovery.</p>}
    {context && <Facts value={context} />}
  </Card>;
}
