// SPDX-License-Identifier: Apache-2.0
import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { Actions, Button, Input, Select, Table } from './components';
import { type Client, RuntimeError, StaleResponse } from './client';

export type BrowseView = 'overview' | 'timeline' | 'recordings';
export type LibraryView = BrowseView | 'import';

export const libraryViews: { value: LibraryView; label: string }[] = [
  { value: 'overview', label: 'Overview' },
  { value: 'timeline', label: 'Timeline' },
  { value: 'recordings', label: 'Recordings' },
  { value: 'import', label: 'Import' },
];

export function readDesktopPreference(key: string) {
  try { return window.localStorage.getItem(key) ?? ''; } catch { return ''; }
}

export function writeDesktopPreference(key: string, value: string) {
  try {
    if (value) window.localStorage.setItem(key, value);
    else window.localStorage.removeItem(key);
  } catch { /* The current window can operate without persisted preferences. */ }
}

type Scope = { media_type?: string; transcript?: string; date_status?: string; from?: string; through?: string };
export type LibraryDrill = { scope: Scope; origin: BrowseView; epoch: number; control: string };
type Bucket = { from: string; through: string; count: number };
type Item = { id: string; title: string; media_type: string; transcript: string; earliest?: string; latest?: string; approximate?: boolean };
type Result = {
  catalog_revision: number; total: number; dated: number; undated: number;
  earliest?: string; latest?: string;
  by_media_type: Record<string, number>; by_transcript: Record<string, number>;
  buckets: Bucket[]; items: Item[]; next_id?: string;
};
type Group = 'year' | 'month' | 'day';
const types: Record<string, string> = { audio: 'Audio', video: 'Video', unknown: 'Unknown media type' };
const transcripts: Record<string, string> = {
  ready: 'Current transcript', 'no-speech': 'No speech', 'no-timed-subtitles': 'No timed subtitles',
  untranscribed: 'Untranscribed', missing: 'No current transcript',
};
const validDay = (value: string) => /^\d{4}-\d{2}-\d{2}$/.test(value) && !value.startsWith('0000');

function period(anchor: string, group: Group): { from: string; through: string } {
  const year = Number(anchor.slice(0, 4));
  const month = Number(anchor.slice(5, 7));
  if (group === 'year') {
    const first = Math.floor((year - 1) / 12) * 12 + 1;
    return { from: yearDate(first, '01-01'), through: yearDate(Math.min(first + 11, 9999), '12-31') };
  }
  if (group === 'month') return { from: yearDate(year, '01-01'), through: yearDate(year, '12-31') };
  const end = new Date('2000-01-01T00:00:00Z');
  end.setUTCFullYear(year, month, 0);
  return { from: anchor.slice(0, 7) + '-01', through: end.toISOString().slice(0, 10) };
}

function yearDate(year: number, remainder: string) {
  return String(year).padStart(4, '0') + '-' + remainder;
}

function itemDate(item: Item) {
  if (!item.earliest && !item.latest) return 'Undated';
  if (!item.approximate) return item.earliest ?? item.latest;
  return item.earliest && item.latest ? item.earliest + ' to ' + item.latest :
    item.earliest ? 'From ' + item.earliest : 'Through ' + item.latest;
}

export function LibraryBrowse({ client, view, enabled, navigate, returnTo, selection, openRecording, refreshKey, restoreRecordingFocus }: {
  client: Client; view: BrowseView; enabled: boolean; navigate: (view: LibraryView, selection?: LibraryDrill) => void;
  returnTo: (view: BrowseView) => void;
  selection?: LibraryDrill;
  openRecording: (id: string) => void; refreshKey: number; restoreRecordingFocus: () => void;
}) {
  const { scope = {}, origin: recordingOrigin, control } = selection ?? {};
  const returnControl = useRef('');
  const focusFilteredList = useRef(false);
  const viewTitle = useRef<HTMLHeadingElement>(null);
  const [nativeCounts, setNativeCounts] = useState(false);
  const announcedCount = useRef<{ result: Result; selection?: LibraryDrill }>(undefined);
  const [unpinned, setUnpinned] = useState<LibraryDrill>();
  const epoch = selection !== unpinned ? selection?.epoch : undefined;
  const [group, setGroup] = useState<Group>('year');
  const [anchor, setAnchor] = useState('');
  const [customFrom, setCustomFrom] = useState('');
  const [customThrough, setCustomThrough] = useState('');
  const [showTimelineTable, setShowTimelineTable] = useState(false);
  const [current, setCurrent] = useState<{ key: string; data: Result }>();
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [reload, setReload] = useState(0);
  const cache = useRef<Partial<Record<BrowseView, { key: string; data: Result }>>>({});
  const serial = useRef(0);
  const now = new Date().toISOString().slice(0, 10);
  const range = period(anchor || now, group);
  const request = view === 'recordings' ? { view, ...scope, expected_revision: epoch, limit: 25 } :
    view === 'timeline' ? { view, ...range, group_by: group } : { view };
  const key = JSON.stringify([refreshKey, reload, request]);
  const result = current?.key === key ? current.data : undefined;

  useEffect(() => {
    let active = true;
    void client.bridge.HasNativeLibraryCountAnnouncements?.().then(supported => {
      if (active) setNativeCounts(supported);
    }).catch(() => {});
    return () => { active = false; };
  }, [client]);

  useEffect(() => {
    if (!enabled || !nativeCounts || view !== 'recordings' || loading || !result) return;
    if (announcedCount.current?.result === result && announcedCount.current.selection === selection) return;
    announcedCount.current = { result, selection };
    void client.bridge.AnnounceLibraryCount?.(result.items.length, result.total).catch(() => {});
  }, [client, enabled, nativeCounts, view, loading, result, selection]);

  useLayoutEffect(() => {
    if (enabled && view === 'recordings' && focusFilteredList.current) {
      focusFilteredList.current = false;
      viewTitle.current?.focus();
    }
  }, [enabled, view, selection]);

  useEffect(() => {
    if (!enabled || !result) return;
    if (view === 'recordings') {
      restoreRecordingFocus();
      return;
    }
    if (!returnControl.current) return;
    document.getElementById(returnControl.current)?.focus();
    returnControl.current = '';
  }, [enabled, view, result, restoreRecordingFocus]);

  useEffect(() => {
    if (!enabled) return;
    const id = ++serial.current;
    const cached = cache.current[view]?.key === key ? cache.current[view] : undefined;
    setError('');
    setLoading(!cached);
    if (cached) {
      setCurrent(cached);
      return;
    }
    const abort = new AbortController();
    void client.call('timeline.library', '', request, abort.signal).then((data: Result) => {
      if (serial.current !== id || abort.signal.aborted) return;
      const next = { key, data };
      cache.current[view] = next;
      setCurrent(next);
      const latestDay = [data.latest, data.earliest].find(day => day && validDay(day));
      if (view === 'overview' && latestDay) setAnchor(previous => previous || latestDay);
    }).catch(e => {
      if (serial.current !== id || abort.signal.aborted || e instanceof StaleResponse) return;
      setError(e instanceof RuntimeError && e.code === 'conflict' ? 'The library changed. Refresh to recalculate these results.' :
        e instanceof Error ? e.message : 'The library could not be read.');
    }).finally(() => {
      if (serial.current === id && !abort.signal.aborted) setLoading(false);
    });
    return () => abort.abort();
  }, [client, key, enabled]);

  const refresh = () => {
    serial.current++;
    cache.current = {};
    setUnpinned(selection);
    setReload(n => n + 1);
  };
  const drill = (filter: Scope, control: string) => {
    if (!result) return;
    delete cache.current.recordings;
    returnControl.current = control;
    focusFilteredList.current = true;
    navigate('recordings', { scope: filter, origin: view, epoch: result.catalog_revision, control });
  };
  const more = async () => {
    if (!result?.next_id || loading) return;
    const id = ++serial.current;
    setLoading(true);
    setError('');
    try {
      const data = await client.call('timeline.library', '', {
        ...request, expected_revision: result.catalog_revision, after_id: result.next_id,
      }) as Result;
      if (serial.current !== id) return;
      const combined = { ...data, items: [...result.items, ...data.items] };
      const next = { key, data: combined };
      cache.current[view] = next;
      setCurrent(next);
    } catch (e) {
      if (serial.current === id && !(e instanceof StaleResponse))
        setError(e instanceof RuntimeError && e.code === 'conflict' ? 'The library changed. Refresh to recalculate these results.' :
          e instanceof Error ? e.message : 'The next page could not be read.');
    } finally {
      if (serial.current === id) setLoading(false);
    }
  };
  const shift = (direction: number) => {
    const first = range.from;
    const y = Number(first.slice(0, 4)), m = Number(first.slice(5, 7));
    const date = new Date('2000-01-01T00:00:00Z');
    date.setUTCFullYear(y + (group === 'year' ? direction * 12 : group === 'month' ? direction : 0),
      m - 1 + (group === 'day' ? direction : 0), 1);
    if (date.getUTCFullYear() >= 1 && date.getUTCFullYear() <= 9999) setAnchor(date.toISOString().slice(0, 10));
  };
  const openBucket = (bucket: Bucket, control: string) => drill({ from: bucket.from, through: bucket.through }, control);
  const bucketLabel = ({ from }: Bucket) => from.slice(0, group === 'year' ? 4 : group === 'month' ? 7 : 10);
  const nextGroup = group === 'year' ? 'month' : 'day';
  const maximum = Math.max(1, ...(result?.buckets.map(bucket => bucket.count) ?? []));
  const status = loading ? 'Reading the library…' : view === 'recordings' && result
    ? `${result.items.length} of ${result.total} matching recordings loaded.` : '';

  return <section className="work-panel" aria-labelledby="library-view-title">
    <div className="view-toolbar">
      <h2 id="library-view-title" ref={viewTitle} tabIndex={-1}>{libraryViews.find(v => v.value === view)?.label ?? 'Library'}</h2>
      {view === 'recordings' && recordingOrigin && <Button variant="secondary" onClick={() => {
        returnControl.current = control ?? '';
        returnTo(recordingOrigin);
      }}>Back to {recordingOrigin}</Button>}
      <Button variant="ghost" onClick={refresh}>Refresh library</Button>
    </div>
    <div role="status" aria-live={nativeCounts ? 'off' : undefined} className="view-status">{status}</div>
    {error && <p role="alert" className="view-message">{error}</p>}
    {view === 'overview' && result && (result.total === 0 ?
      <><p className="view-message">Your library is empty.</p><Button onClick={() => navigate('import')}>Import a recording</Button></> :
      <>
        <div className="view-toolbar">
          <Button id="library-all" onClick={event => drill({}, event.currentTarget.id)}>All recordings ({result.total})</Button>
          <Button variant="secondary" onClick={() => navigate('timeline')}>Browse timeline</Button>
        </div>
        <div className="overview-facets">
          <section aria-labelledby="library-dates">
            <h3 id="library-dates">Recording dates (UTC)</h3>
            <p>{result.earliest && result.latest ? result.earliest + ' to ' + result.latest :
              result.earliest ? 'From ' + result.earliest : result.latest ? 'Through ' + result.latest : 'No dated recordings'}</p>
            <div className="library-browse-counts">
              <Button id="library-dated" variant="secondary" onClick={event => drill({ date_status: 'dated' }, event.currentTarget.id)}>Dated ({result.dated})</Button>
              <Button id="library-undated" variant="secondary" onClick={event => drill({ date_status: 'undated' }, event.currentTarget.id)}>Undated ({result.undated})</Button>
            </div>
          </section>
          <section aria-labelledby="library-types">
            <h3 id="library-types">Media types</h3>
            <Actions>{Object.entries(result.by_media_type).map(([type, count]) =>
              <Button key={type} id={'library-type-' + type} variant="secondary"
                onClick={event => drill({ media_type: type }, event.currentTarget.id)}>{types[type] ?? type} ({count})</Button>)}</Actions>
          </section>
          <section aria-labelledby="library-transcripts">
            <h3 id="library-transcripts">Transcript availability</h3>
            <Actions>{Object.entries(result.by_transcript).map(([state, count]) =>
              <Button key={state} id={'library-transcript-' + state} variant="secondary"
                onClick={event => drill({ transcript: state }, event.currentTarget.id)}>{transcripts[state] ?? state} ({count})</Button>)}</Actions>
          </section>
        </div>
      </>)}
    {view === 'timeline' && <>
      <div className="view-toolbar">
        <Select label="Timeline scale" value={group} onChange={value => setGroup(value as Group)}
          options={[{ value: 'year', label: 'Years' }, { value: 'month', label: 'Months' }, { value: 'day', label: 'Days' }]} />
        <Input label="Timeline date" type="date" value={anchor || now} onChange={value => {
          if (validDay(value)) setAnchor(value);
        }} />
        <Button variant="secondary" onClick={() => shift(-1)}>Earlier</Button>
        <Button variant="secondary" onClick={() => shift(1)}>Later</Button>
      </div>
      <p>{range.from} to {range.through} (UTC). An approximate date can fall into more than one period.</p>
      {result && <>
        {!result.buckets.length && <p className="view-message">No dated recordings in this range.</p>}
        <ul className="library-browse-chart" aria-label="Recording counts by period">
          {result.buckets.map(bucket => <li key={bucket.from}>
            <Button id={'timeline-period-' + bucket.from} variant="secondary"
              onClick={event => openBucket(bucket, event.currentTarget.id)}>{bucketLabel(bucket)} ({bucket.count})</Button>
            <meter aria-hidden="true" aria-label="Recordings" min={0} max={maximum} value={bucket.count} />
          </li>)}
        </ul>
        <div className="view-toolbar">
          <Input label="From date" type="date" value={customFrom} onChange={setCustomFrom} />
          <Input label="Through date" type="date" value={customThrough} onChange={setCustomThrough} />
          <Button id="library-custom-range" variant="secondary" disabled={!validDay(customFrom) || !validDay(customThrough) || customFrom > customThrough}
            onClick={event => drill({ from: customFrom, through: customThrough }, event.currentTarget.id)}>Browse date range</Button>
          <Button id="timeline-undated" variant="secondary"
            onClick={event => drill({ date_status: 'undated' }, event.currentTarget.id)}>Undated ({result.undated})</Button>
        </div>
        <details open={showTimelineTable}>
          <summary onClick={event => {
            event.preventDefault();
            setShowTimelineTable(open => !open);
          }}>Timeline table</summary>
          <Table caption="Recording counts by period" heads={['Period', 'Recordings', 'Actions']}>
            {result.buckets.map(bucket => <tr key={bucket.from}>
              <td>{bucketLabel(bucket)}</td><td>{bucket.count}</td>
              <td><Actions>
                <Button id={'timeline-row-' + bucket.from} variant="ghost"
                  onClick={event => openBucket(bucket, event.currentTarget.id)}>Browse {bucketLabel(bucket)}</Button>
                {group !== 'day' && <Button variant="ghost" onClick={() => { setAnchor(bucket.from); setGroup(nextGroup); }}>Zoom into {bucketLabel(bucket)}</Button>}
              </Actions></td>
            </tr>)}
          </Table>
        </details>
      </>}
    </>}
    {view === 'recordings' && <>
      <div className="view-toolbar">
        <p>Filter: {[scope.media_type && types[scope.media_type], scope.transcript && transcripts[scope.transcript],
          scope.date_status, scope.from && scope.through && scope.from + ' to ' + scope.through].filter(Boolean).join(', ') || 'All recordings'}</p>
        {Object.keys(scope).length > 0 && <Button variant="secondary" onClick={() => navigate('recordings')}>Clear filters</Button>}
      </div>
      {result && <>
        {result.items.length === 0 ? <p className="view-message">No recordings match. Change the filter or import a recording.</p> :
          <Table caption="Library recordings" heads={['Title', 'Type', 'Recording date', 'Transcript', 'Actions']}>
            {result.items.map(item => <tr key={item.id}>
              <td>{item.title}</td><td>{types[item.media_type] ?? item.media_type}</td>
              <td>{itemDate(item)}</td><td>{transcripts[item.transcript] ?? item.transcript}</td>
              <td><span id={'open-recording-' + item.id}><Button variant="ghost" onClick={() => openRecording(item.id)}>Open {item.title}</Button></span></td>
            </tr>)}
          </Table>}
        {result.next_id && <Button variant="secondary" disabled={loading} onClick={() => void more()}>Load more recordings</Button>}
      </>}
    </>}
  </section>;
}
