// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState } from 'react';
import { StaleResponse, type Client, type Obj } from './client';
import { Actions, Button, Table } from './components';
import { isActiveJob, jobStage, jobState } from './job-status';

const complete = (state: string) => !['pending', 'running', 'blocked'].includes(state);
const readable = (value: string) => value.replace(/[-_]/g, ' ');
const importStates: Record<string, string> = {
  admitted: 'Added to the library', skipped: 'Existing recording kept',
  replaced: 'Recording updated', failed: 'Import failed',
};

export function ImportProgress({ client, workID, active, openRecording, openJob, onSettled }: {
  client: Client; workID: string; openRecording: (id: string) => void; openJob?: (id: string) => void;
  onSettled?: () => void; active?: boolean;
}) {
  const [state, setState] = useState<{ work: Obj; items?: Obj[]; jobs?: Obj[]; biographyWork?: string; biographyState?: string }>();
  const [error, setError] = useState('');
  const [refresh, setRefresh] = useState(0);
  const reported = useRef<string | undefined>(undefined);

  useEffect(() => {
    if (active === false) return;
    const owned = new AbortController();
    const workspace = client.workspace;
    let timer: ReturnType<typeof setTimeout>;
    const poll = async () => {
      try {
        const work = await client.call('work.show', workID, undefined, owned.signal);
        if (owned.signal.aborted) return;
        setState(prior => ({ ...prior, work }));
        let pending = isActiveJob(work);
        if (complete(work.state)) {
          const page = await client.call('work.results', workID, { limit: 25 }, owned.signal);
          const items: Obj[] = page.items ?? [];
          const ids = [...new Set<string>(items.flatMap(item => item.queued_job_ids ?? []))];
          const details = await Promise.allSettled(ids.map(id => client.call('work.show', id, undefined, owned.signal)));
          if (owned.signal.aborted) return;
          const jobs = details.flatMap(result => result.status === 'fulfilled' ? [result.value] : []);
          setState({ work, items, jobs, biographyWork: page.biography_work_id, biographyState: page.biography_state });
          const settled = jobs.flatMap(job => complete(job.state) ? [(job.work_id ?? job.id) + ':' + job.state] : []).sort().join('|');
          if (reported.current !== settled) {
            reported.current = settled;
            onSettled?.();
          }
          pending = jobs.some(isActiveJob);
        }
        setError('');
        if (pending) timer = setTimeout(() => void poll(), 1000);
      } catch (failure) {
        if (owned.signal.aborted || workspace !== client.workspace) return;
        if (failure instanceof StaleResponse) {
          timer = setTimeout(() => void poll(), 1000);
        } else {
          setError('Import status is unavailable. Refresh or open the job to check it.');
        }
      }
    };
    void poll();
    return () => { owned.abort(); clearTimeout(timer); };
  }, [client, workID, active, refresh, onSettled]);

  return <section aria-label="Import progress">
    <h3>Import progress</h3>
    <p role="status">{state ? `Import: ${jobState(state.work)}${state.work.phase ? ` · ${jobStage(state.work)}` : ''}` : 'Checking the import job…'}</p>
    {error && <p role="alert">{state?.work.state === 'succeeded' ? 'The import completed. ' : ''}{error}</p>}
    <Actions>
      <Button variant="secondary" onClick={() => setRefresh(value => value + 1)}>Refresh import status</Button>
      {openJob && <Button variant="secondary" onClick={() => openJob(workID)}>Open import job</Button>}
      {openJob && state?.biographyWork && <Button variant="secondary" onClick={() => openJob(state.biographyWork!)}>Open biography research job</Button>}
    </Actions>
    {state?.biographyState && <p>Biography follow-up {readable(state.biographyState)}</p>}
    {!!state?.items?.length && <Table caption="Import outcomes" heads={['Item', 'Library result', 'Original', 'Processing', 'Action']}>
      {state.items.map(item => <tr key={item.ordinal}>
        <td>Recording {item.ordinal + 1}</td>
        <td>{importStates[item.state] ?? readable(item.state)}{item.error && ` · ${readable(item.error)}`}</td>
        <td>{item.original_preservation === 'verified' ? 'Original verified' : item.original_preservation}</td>
        <td>{item.queued_job_ids?.length ? item.queued_job_ids.map((id: string) => {
          const job = state.jobs?.find(value => value.id === id || value.work_id === id);
          return <div key={id}>
            {job ? jobState(job) + (job.phase ? ` · ${jobStage(job)}` : '') : 'Processing status unavailable'}
            {openJob && <Button variant="ghost" onClick={() => openJob(id)}>Open processing job</Button>}
          </div>;
        }) : 'No processing job'}</td>
        <td>{item.media_id && item.state !== 'failed' && <Button onClick={() => openRecording(item.media_id)}>Open recording</Button>}</td>
      </tr>)}
    </Table>}
  </section>;
}
