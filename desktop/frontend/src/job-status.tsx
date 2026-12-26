// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState } from 'react';
import { RuntimeError, type Client, type Obj } from './client';
import { Button } from './components';

const names: Record<string, string> = {
  'media.import': 'Import', 'recordings.process': 'Recording processing',
  'recordings.assemble': 'Transcript assembly', 'recordings.repair': 'Recording repair',
  'recordings.match': 'Speaker matching', 'models.ensure': 'Model preparation',
  'models.acquire': 'Model download', 'models.register': 'Model registration',
  'answers.request': 'Answer', 'graph.rebuild': 'Evidence indexing',
};
const states: Record<string, string> = {
  pending: 'Queued', running: 'In progress', succeeded: 'Completed',
  failed: 'Failed', cancelled: 'Cancelled', interrupted: 'Interrupted', blocked: 'Blocked',
};

export function jobName(kind: string) {
  return names[kind] ?? kind?.replace(/[._-]/g, ' ') ?? 'Library work';
}

export function jobState(job: Obj) {
  return job.partial ? 'Partial outcome' : states[job.state] ?? job.state;
}

export function jobStage(job: Obj) {
  return job.phase?.replace(/[_-]/g, ' ') || '—';
}

export function isActiveJob(job: Obj) {
  return job.state === 'pending' || job.state === 'running';
}

export function useWorkSnapshot(client: Client, id: string | undefined, enabled: boolean, refresh: number) {
  const [snapshot, set] = useState<{ id: string; work?: Obj; error?: string }>();
  useEffect(() => {
    if (!id || !enabled) return;
    const controller = new AbortController();
    const { signal } = controller;
    let timer: ReturnType<typeof setTimeout>;
    async function read() {
      try {
        const work = await client.call('work.show', id, undefined, signal);
        if (signal.aborted) return;
        set({ id: id!, work });
        if (isActiveJob(work)) timer = setTimeout(() => void read(), 1000);
      } catch (error) {
        if (signal.aborted) return;
        const message = error instanceof RuntimeError && error.code === 'not_found'
          ? 'This job is unavailable in the active library.'
          : 'Job status is temporarily unavailable. Refresh to check again.';
        set(previous => ({ id: id!, work: previous?.id === id ? previous?.work : undefined, error: message }));
      }
    }
    void read();
    return () => { controller.abort(); clearTimeout(timer); };
  }, [client, id, enabled, refresh]);
  return snapshot?.id === id ? snapshot : undefined;
}

export function JobStatus({ client, id, active, accepted, onSucceeded }: {
  client: Client; id: string; active: boolean; accepted: Obj;
  onSucceeded?: () => void;
}) {
  const [refresh, setRefresh] = useState(0);
  const current = useWorkSnapshot(client, id, active, refresh);
  const job = current?.work ?? accepted;
  const completion = useRef('');
  useEffect(() => {
    if (!active || !onSucceeded || job.state !== 'succeeded') return;
    const attempt = `${id}:${job.generation ?? 0}`;
    if (completion.current === attempt) return;
    completion.current = attempt;
    onSucceeded();
  }, [active, id, job.state, job.generation, onSucceeded]);
  return <>
    <p role="status">{jobName(job.kind)}: {jobState(job) || 'Accepted'}
      {job.phase && ` · ${jobStage(job)}`}</p>
    {current?.error && <>
      <p role="alert">{job.state === 'succeeded' ? 'The job completed. ' : 'Last known status is shown. '}{current.error}</p>
      <Button variant="secondary" onClick={() => setRefresh(value => value + 1)}>Refresh job status</Button>
    </>}
    {job.error && <p>{String(job.error).replace(/[_-]/g, ' ')}</p>}
  </>;
}
