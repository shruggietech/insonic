// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState } from 'react';
import { Client, RuntimeError, type Obj } from './client';
import { Actions, Button, Facts, StatusBadge, Table } from './components';
import { jobViews, type JobView } from './desktop-routes';
import { uuid } from './forms';
import { isActiveJob, jobName, jobStage, jobState, useWorkSnapshot } from './job-status';

const groups: Record<JobView, string> = { Active: 'active', 'Needs attention': 'attention', History: 'history' };
const canCancel = (job: Obj) => isActiveJob(job) || job.state === 'interrupted';
const canRetry = (job: Obj) => ['failed', 'cancelled', 'interrupted'].includes(job.state);
const jobID = (job: Obj) => job.work_id ?? job.id;
const inputLabel = (job: Obj) => job.input_count ? `${job.input_count} import items`
  : job.recording_id ? `Recording ${job.recording_id}` : job.model_selections?.[0]?.model_id ??
    job.election?.provider?.model ?? 'Active library';

export function Jobs({ client, initialWorkID, view, onView, onJob, openRecording }: {
  client: Client; initialWorkID?: string; view?: JobView; onView?: (view: JobView) => void;
  onJob?: (id: string) => void; openRecording?: (id: string) => void;
}) {
  const [selected, select] = useState<string>();
  const id = initialWorkID ?? selected;
  const [cursor, setCursor] = useState<{ view?: JobView; after: string }>();
  const after = cursor?.view === view ? cursor?.after : undefined;
  const [refresh, setRefresh] = useState(0);
  const [list, setList] = useState<{ view?: JobView; after?: string; data?: Obj; error?: string }>();
  const page = list?.view === view && list?.after === after ? list : undefined;
  const work = useWorkSnapshot(client, id, true, refresh);
  const detail = work?.work;
  // A retry keeps its job ID. The previous attempt's outcome and page cursor
  // are never shown while work is queued or running, or after it advances.
  const resultKey = id && detail && !isActiveJob(detail)
    ? `${id}:${detail.generation ?? 0}:${detail.state}` : undefined;
  const [resultCursor, setResultCursor] = useState<{ key: string; offset: number }>();
  const ordinal = resultCursor?.key === resultKey ? resultCursor?.offset : undefined;
  const [results, setResults] = useState<{ key: string; ordinal?: number; value?: Obj; error?: string }>();
  const [notice, setNotice] = useState('');
  const [actionPending, setActionPending] = useState(false);
  const mutation = useRef<{ key: string; request: string } | undefined>(undefined);
  const acting = useRef(false);
  const mounted = useRef(false);
  const heading = useRef<HTMLHeadingElement>(null);
  const selectFocus = useRef(Boolean(initialWorkID));

  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    void client.call('work.list', '', {
      limit: 25, ...(view ? { group: groups[view] } : {}), ...(after ? { after_id: after } : {}),
    }, signal).then(data => {
      if (!signal.aborted) setList({ view, after, data });
    }).catch(() => {
      if (!signal.aborted) setList(previous => ({
        view, after, data: previous?.view === view && previous?.after === after ? previous?.data : undefined,
        error: 'The job list is temporarily unavailable. Refresh jobs to reconnect.',
      }));
    });
    return () => controller.abort();
  }, [client, view, after, refresh]);

  // Results are a separate read. A failure here cannot erase the known job outcome.
  useEffect(() => {
    if (!id || !resultKey) return;
    const controller = new AbortController();
    const { signal } = controller;
    void client.call('work.results', id, {
      limit: 25, ...(ordinal !== undefined ? { after_ordinal: ordinal } : {}),
    }, signal).then(value => {
      if (!signal.aborted) setResults({ key: resultKey, ordinal, value });
    }).catch(() => {
      if (!signal.aborted) setResults({ key: resultKey, ordinal,
        error: 'Results are temporarily unavailable. Refresh the selected job to try again.' });
    });
    return () => controller.abort();
  }, [client, id, resultKey, ordinal, refresh]);

  useEffect(() => {
    if (!id || !selectFocus.current || !heading.current) return;
    selectFocus.current = false;
    heading.current.focus();
  }, [id, detail, work?.error]);

  const open = (next: string) => {
    selectFocus.current = true;
    if (next === id) heading.current?.focus();
    if (onJob) onJob(next);
    else select(next);
  };

  const act = async (job: Obj, action: 'cancel' | 'retry') => {
    if (acting.current) return;
    const target: string = jobID(job);
    const key = `${action}:${target}:${job.generation ?? 0}`;
    if (mutation.current?.key !== key) mutation.current = { key, request: uuid() };
    const acceptedClient = new Client(client.bridge);
    acceptedClient.select(client.workspace);
    acting.current = true;
    setActionPending(true);
    setNotice(`${action === 'cancel' ? 'Cancelling' : 'Retrying'} ${jobName(job.kind).toLowerCase()}…`);
    try {
      const updated = await acceptedClient.call('work.' + action, target, undefined, undefined, mutation.current.request);
      mutation.current = undefined;
      if (!mounted.current || acceptedClient.workspace !== client.workspace) return;
      setNotice(action === 'cancel' ? 'Cancellation accepted.' : 'Retry accepted. Check the new attempt below.');
      open(jobID(updated) ?? target);
      setResults(undefined);
      setResultCursor(undefined);
    } catch (error) {
      if (!mounted.current || acceptedClient.workspace !== client.workspace) return;
      if (error instanceof RuntimeError && !['unavailable', 'cancelled'].includes(error.code)) {
        mutation.current = undefined;
        setNotice(error.message);
      } else {
        setNotice('The action could not be confirmed. Refresh the job; repeating the action will check the same request.');
      }
    } finally {
      acting.current = false;
      if (mounted.current) {
        setActionPending(false);
        setRefresh(value => value + 1);
      }
    }
  };

  const actions = (job: Obj, inspected: boolean) => <Actions>
    {!inspected && <Button variant="ghost" aria-label={`Inspect job ${jobID(job)}`}
      onClick={() => open(jobID(job))}>Inspect job</Button>}
    {canCancel(job) && <Button variant="secondary" disabled={actionPending} onClick={() => void act(job, 'cancel')}>
      {inspected ? 'Cancel this job' : 'Cancel selected job'}
    </Button>}
    {canRetry(job) && (job.kind === 'recordings.assemble' ?
      <p>Open this recording in Library, supply the intended turns, and submit assembly again.</p> :
      <Button disabled={actionPending} onClick={() => void act(job, 'retry')}>
        {inspected ? 'Retry this job' : 'Retry selected job'}
      </Button>)}
    {job.state === 'blocked' && <p>Check the prerequisite or model acquisition jobs below.</p>}
  </Actions>;

  const jobs: Obj[] = page?.data?.items ?? [];
  const outcome = resultKey && results?.key === resultKey && results.ordinal === ordinal ? results : undefined;
  const refreshJobs = () => { setCursor(undefined); setRefresh(value => value + 1); };
  return <section className="work-panel" aria-label="Job queue">
    {onView && <nav className="library-browse-nav" aria-label="Job views">
      {jobViews.map(section => <Button key={section} variant={section === view ? 'primary' : 'ghost'}
        aria-current={section === view ? 'page' : undefined} onClick={() => {
          setCursor(undefined);
          onView(section);
        }}>{section}</Button>)}
    </nav>}
    <div className="view-toolbar">
      <h2>{view === 'Needs attention' ? 'Jobs needing attention' : view === 'History' ? 'Job history' : 'Active jobs'}</h2>
      <Button variant="secondary" onClick={refreshJobs}>Refresh jobs</Button>
    </div>
    <p role="status" className="view-status">{notice}</p>
    {page?.error && <p role="alert" className="view-message">{page.error}{page.data && ' Last known jobs are shown.'}</p>}
    {!page && <p className="view-message" role="status">Reading {view?.toLowerCase() ?? 'library'} jobs…</p>}
    <div className="work-grid">
    <div className="work-panel">
    {page?.data && jobs.length > 0 && <Table caption="Durable work" heads={['Operation', 'State', 'Stage', 'Input', 'Actions']}>
      {jobs.map(job => <tr key={jobID(job)} data-selected={id === jobID(job) || undefined}>
        <td>{jobName(job.kind)} <code title={jobID(job)}>{String(jobID(job)).slice(0, 8)}</code></td>
        <td><StatusBadge status={job.state === 'failed' ? 'error' : job.state === 'succeeded' ? 'success' : 'neutral'}>
          {jobState(job)}
        </StatusBadge></td>
        <td className="job-stage">{jobStage(job)}</td>
        <td>{inputLabel(job)}</td>
        <td>{actions(job, false)}</td>
      </tr>)}
    </Table>}
    {page?.data && !jobs.length && !page.error && <p className="view-message" role="status">No {view === 'Active' ? 'active jobs'
      : view === 'Needs attention' ? 'jobs needing attention' : view === 'History' ? 'jobs in history' : 'jobs'}.</p>}
    {page?.data?.next_id && <Button variant="secondary"
      onClick={() => setCursor({ view, after: page.data!.next_id })}>Next page</Button>}
    </div>
    {id && <section className="work-detail" aria-label="Job details">
      <div className="view-toolbar">
        <h3 tabIndex={-1} ref={heading}>Job details</h3>
        <Button variant="ghost" onClick={() => setRefresh(value => value + 1)}>Refresh selected job</Button>
      </div>
      {work?.error && <p role="alert">{work.error}{detail && ' Last known outcome is shown.'}</p>}
      {!detail && !work?.error && <p role="status">Reading the selected job…</p>}
      {detail && <>
        <p role="status">{jobName(detail.kind)}: {jobState(detail)} · {jobStage(detail)}</p>
        <p>Input: {inputLabel(detail)}</p>
        <p>Job ID: <code aria-label="Job ID">{id}</code></p>
        <p>Attempt {detail.generation ?? 0}</p>
        {!!detail.model_selections?.length && <><h4>Selected models</h4><Facts value={detail.model_selections} /></>}
        {detail.error && <p>Reason: {String(detail.error).replace(/[_-]/g, ' ')}</p>}
        {detail.recording_id && openRecording &&
          <Button variant="secondary" onClick={() => openRecording(detail.recording_id)}>Open job recording</Button>}
        {!!detail.acquisition_ids?.length && <><h4>Model acquisition jobs</h4><Actions>{detail.acquisition_ids.map((dependency: string) =>
          <Button key={dependency} variant="secondary" onClick={() => open(dependency)}>Open model acquisition job</Button>)}</Actions></>}
        {actions(detail, true)}
        {outcome?.error && <p role="alert">{detail.state === 'succeeded' && 'This job completed. '}{outcome.error}</p>}
        {outcome?.value && <Facts value={outcome.value} />}
        {resultKey && outcome?.value?.next_ordinal != null && <Button variant="secondary"
          onClick={() => setResultCursor({ key: resultKey, offset: outcome.value!.next_ordinal })}>Next page</Button>}
      </>}
    </section>}
    </div>
    <p>Closing this window leaves accepted jobs running. Reopen Jobs to check their latest state.</p>
  </section>;
}
