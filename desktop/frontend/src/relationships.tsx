// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState } from 'react';
import { Client, RuntimeError, StaleResponse } from './client';
import { Actions, Button, Input, Select, Table } from './components';
import { GraphView, type Positions } from './graph-view';
import { CatalogChoice, type Run } from './screens';
import { clockLabel, clockSeconds, type OpenSource } from './source-link';
import { useNativeStatusAnnouncements } from './status-announcement';

type Node = { id: string; kind: string; label: string };
type Citation = {
  media_id: string;
  media_revision: number;
  recording_revision: number;
  source_digest: string;
  document_digest: string;
  quote: string;
  stream_index?: number;
  start_us?: string;
  end_us?: string;
};
type Edge = { id: string; from: string; to: string; kind: string; citation?: Citation };
type Page = {
  graph_state: 'current' | 'lagging' | 'unavailable';
  adapter: string;
  basis?: string;
  root: Node;
  nodes: Node[];
  edges: Edge[];
  next_cursor?: string;
};
type Frame = { page: Page; cursor?: string; selected?: string };

const relationshipNames: Record<string, string> = {
  'has-current-document': 'Has current transcript',
  'contains-cue': 'Contains passage',
  'mentions-term': 'Mentions term',
  'attributes-to': 'Attributed to transcript voice',
  'maps-to': 'Voice mapped to speaker',
  'declared-speaker': 'Lists declared speaker',
  'has-roster': 'Has declared speaker roster',
  'declares': 'Declares speaker',
  'uses-term': 'Has associated term',
  'supported-by': 'Assertion cites passage',
  'segment-of': 'Segment belongs to passage',
  'has-alias': 'Has alternate name',
  'subject': 'Assertion names subject',
  'relation': 'Assertion states relation',
  'object': 'Assertion names object',
  'selected-date': 'Has selected recording date',
};
const nodeNames: Record<string, string> = {
  media: 'Recording', speaker: 'Speaker', term: 'Term', document: 'Transcript',
  cue: 'Passage', assertion: 'Extracted assertion', 'local-voice': 'Transcript voice',
};
const seedTypes = [
  { value: 'media', label: 'Recording', operation: 'media.list' },
  { value: 'speaker', label: 'Speaker', operation: 'speakers.list' },
  { value: 'term', label: 'Term', operation: 'terms.list' },
];
function readable(value: string) {
  return value.replaceAll('-', ' ');
}
const relationshipName = (edge: { kind: string }) => relationshipNames[edge.kind] ?? readable(edge.kind);
const nodeLabel = (node: Node) => node.label || nodeNames[node.kind] || readable(node.kind);

export function Relationships({ client, run, active, seed, openSource, openLibrary }: {
  client: Client;
  run: Run;
  active: boolean;
  seed?: { id: string };
  openSource: OpenSource;
  openLibrary: () => void;
}) {
  const [seedType, setSeedType] = useState('media');
  const [choice, setChoice] = useState('');
  const [frame, setFrame] = useState<Frame>();
  const [history, setHistory] = useState<Frame[]>([]);
  const [view, setView] = useState<'graph' | 'list'>('graph');
  const [positions, setPositions] = useState<Positions>({});
  const [paused, setPaused] = useState(true);
  const [filter, setFilter] = useState('');
  const [problem, setProblem] = useState<{ message: string }>();
  const [busy, setBusy] = useState(false);
  const nativeStatus = useNativeStatusAnnouncements(client.bridge);
  const spoken = useRef<{ outcome: Page | { message: string }; status: string }>(undefined);
  const request = useRef<AbortController | undefined>(undefined);
  const consumedSeed = useRef<typeof seed>(undefined);
  const connectionHeading = useRef<HTMLHeadingElement>(null);
  const evidenceHeading = useRef<HTMLHeadingElement>(null);
  const focusHeading = useRef(false);
  const focusEvidence = useRef(false);
  const currentType = seedTypes.find(type => type.value === seedType)!;

  useEffect(() => {
    if (!active) {
      request.current?.abort();
      setBusy(false);
    }
    return () => request.current?.abort();
  }, [active]);

  async function load(node: string, mode: 'start' | 'expand' | 'page' | 'refresh', cursor?: string) {
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    setBusy(true);
    setProblem(undefined);
    try {
      const basis = mode === 'expand' || mode === 'page' ? frame?.page.basis : undefined;
      const page: Page = await client.call('graph.neighborhood', '', {
        node, ...(basis ? { basis } : {}), ...(cursor ? { cursor } : {}),
      }, controller.signal);
      if (controller.signal.aborted) return false;
      if (mode === 'start' || mode === 'refresh' || page.graph_state !== 'current') setHistory([]);
      else if (frame) setHistory(prior => [...prior.slice(-31), frame]);
      if (mode !== 'page') setFilter('');
      focusHeading.current = true;
      setFrame({ page, cursor });
      return true;
    } catch (error) {
      if (controller.signal.aborted || error instanceof StaleResponse) return false;
      if (error instanceof RuntimeError && error.code === 'conflict') {
        setProblem({ message: 'The graph changed. Refresh the neighborhood to see its current connections.' });
      } else {
        setProblem({ message: 'This neighborhood could not be loaded. Refresh it or browse the Library.' });
      }
      return true;
    } finally {
      if (request.current === controller && !controller.signal.aborted) setBusy(false);
    }
  }

  useEffect(() => {
    if (!active || !seed?.id || consumedSeed.current === seed) return;
    setFrame(undefined);
    setHistory([]);
    setChoice('');
    void load(seed.id, 'start').then(finished => {
      if (finished) consumedSeed.current = seed;
    });
  }, [active, seed]);

  useEffect(() => {
    if (active && focusHeading.current) {
      focusHeading.current = false;
      connectionHeading.current?.focus();
    }
    if (active && focusEvidence.current) {
      focusEvidence.current = false;
      evidenceHeading.current?.focus();
    }
  }, [active, frame]);

  const page = frame?.page;
  const nodes = page ? [page.root, ...page.nodes] : [];
  const byID = new Map(nodes.map(node => [node.id, node]));
  const label = (id: string) => byID.has(id) ? nodeLabel(byID.get(id)!) : 'Unknown entity';
  const edges = page?.edges.filter(edge => !filter.trim() ||
    [label(edge.from), label(edge.to), relationshipName(edge)].some(value => value.toLowerCase().includes(filter.trim().toLowerCase()))) ?? [];
  const visibleIDs = new Set(edges.flatMap(edge => [edge.from, edge.to]));
  if (page) visibleIDs.add(page.root.id);
  const selected = edges.find(edge => edge.id === frame?.selected);
  const start = clockSeconds(selected?.citation?.start_us);
  const end = clockSeconds(selected?.citation?.end_us);
  const select = (id: string) => {
    focusEvidence.current = true;
    setFrame(current => current && { ...current, selected: id });
  };
  const expand = (node: string) => {
    if (!busy && !problem && node !== page?.root.id) void load(node, 'expand');
  };
  const description = (edge: Edge) => `${label(edge.from)} → ${label(edge.to)}`;
  const connectionName = (edge: Edge) => `${relationshipName(edge)}, ${label(edge.from)} to ${label(edge.to)}`;
  const refreshNode = page?.root.id ?? (choice ? seedType + ':' + choice : seed?.id);
  const status = busy ? 'Loading connections…' : problem?.message ||
    (page?.graph_state === 'current'
      ? edges.length === 0 ? 'No connections match this view.' : `${edges.length} ${edges.length === 1 ? 'connection' : 'connections'} shown.`
      : page ? (page.graph_state === 'lagging'
        ? 'The evidence graph is catching up with the catalog.'
        : 'The evidence graph is unavailable.') + ' Browse recordings in the Library or refresh this neighborhood.' : '');
  const outcome = busy ? undefined : problem ?? page;
  useEffect(() => {
    if (!active || !nativeStatus || !outcome || !status) return;
    if (spoken.current?.outcome === outcome && spoken.current.status === status) return;
    spoken.current = { outcome, status };
    void client.bridge.AnnounceDesktopStatus?.(status).catch(() => {});
  }, [active, client, nativeStatus, outcome, status]);

  return <>
    <section className="work-panel" aria-labelledby="relationship-start-title">
      <h2 id="relationship-start-title">Explore relationships</h2>
      <form className="view-toolbar" onSubmit={event => {
        event.preventDefault();
        if (choice && !busy) void load(`${seedType}:${choice}`, 'start');
      }}>
        <Select label="Start with" value={seedType} options={seedTypes}
          onChange={value => { setSeedType(value); setChoice(''); }} />
        <CatalogChoice key={currentType.operation} label={currentType.label} operation={currentType.operation}
          client={client} run={run} enabled={active} value={choice} onChange={setChoice}
          empty={`Choose a ${currentType.label.toLowerCase()}`} />
        <Button type="submit" disabled={!choice} aria-disabled={busy || undefined}>Show connections</Button>
      </form>
      <div className="view-status" role="status" aria-live={nativeStatus ? 'off' : 'polite'}>{status}</div>
      {(page || problem) && <Actions>
        {refreshNode && <Button variant="secondary" aria-disabled={busy || undefined} onClick={() => {
          if (!busy) void load(refreshNode, 'refresh');
        }}>Refresh neighborhood</Button>}
        <Button variant="ghost" onClick={openLibrary}>Browse Library</Button>
      </Actions>}
    </section>
    {page?.graph_state === 'current' && <section className="work-panel" aria-label="Connections">
      <div className="view-toolbar">
        <h3 tabIndex={-1} ref={connectionHeading}>{nodeLabel(page.root)}</h3>
        <Actions>
          <Button aria-pressed={view === 'graph'} variant={view === 'graph' ? 'primary' : 'secondary'} onClick={() => setView('graph')}>Graph view</Button>
          <Button aria-pressed={view === 'list'} variant={view === 'list' ? 'primary' : 'secondary'} onClick={() => setView('list')}>List view</Button>
          <Input label="Filter connections" value={filter} onChange={setFilter} />
        </Actions>
      </div>
      <p>Current {page.adapter === 'arcadedb' ? 'ArcadeDB' : 'LadybugDB'} graph · Catalog evidence</p>
      {(history.length > 0 || page.next_cursor) && <Actions>
        {history.length > 0 && <Button variant="secondary" disabled={busy} onClick={() => {
          focusHeading.current = true;
          setFrame(history.at(-1));
          setHistory(prior => prior.slice(0, -1));
        }}>Previous neighborhood</Button>}
        {page.next_cursor && <Button variant="secondary" disabled={busy || !!problem}
          onClick={() => void load(page.root.id, 'page', page.next_cursor)}>More connections</Button>}
      </Actions>}
      <div className="work-grid">
      <div className="evidence-workspace" hidden={view !== 'graph'}>
        <GraphView rows={nodes.filter(node => visibleIDs.has(node.id)).map(node => ({ ...node, label: nodeLabel(node) }))}
          edges={edges} select={node => expand(node.id)} expand={node => expand(node.id)}
          filter={filter} setFilter={setFilter} positions={positions} setPositions={setPositions}
          showFilter={false}
          paused={paused} setPaused={setPaused} animate={active && view === 'graph'}
          selectEdge={edge => select(edge.id)} selectedEdge={selected?.id} focusNode={page.root.id}
          edgeLabel={edge => relationshipName({ kind: edge.kind })} />
      </div>
      {view === 'list' && <div className="work-panel">
        <Table caption="Relationship connections" heads={['From', 'Connection', 'To', 'Actions']}>
          {edges.map(edge => <tr key={edge.id} data-selected={selected?.id === edge.id || undefined}>
            <td>{label(edge.from)}</td><td>{relationshipName(edge)}</td><td>{label(edge.to)}</td>
            <td><Actions>
              <Button variant="secondary" aria-label={`Inspect connection: ${connectionName(edge)}`}
                aria-pressed={selected?.id === edge.id} onClick={() => select(edge.id)}>Inspect connection</Button>
              <Button variant="secondary" disabled={busy || !!problem}
                onClick={() => expand(edge.from === page.root.id ? edge.to : edge.from)}>Expand {label(edge.from === page.root.id ? edge.to : edge.from)}</Button>
            </Actions></td>
          </tr>)}
        </Table>
      </div>}
      {selected && <section className="relationship-evidence work-detail" aria-label="Connection evidence">
        <h4 tabIndex={-1} ref={evidenceHeading}>{relationshipName(selected)}</h4>
        <p>{description(selected)}</p>
        {selected.kind === 'declared-speaker' && <p>The declared roster is recording context. It does not identify who spoke at a particular time.</p>}
        {selected.kind === 'maps-to' && <p>The accepted mapping links a transcript voice to a speaker identity. Expand the voice to find its passages.</p>}
        {selected.kind === 'mentions-term' && <p>The term or one of its variants appears in the transcript passage.</p>}
        {selected.kind === 'supported-by' && <p>This is the passage cited by the extracted assertion.</p>}
        {selected.citation?.quote && <blockquote>{selected.citation.quote}</blockquote>}
        {selected.citation && start !== undefined && end !== undefined && end > start && !problem
          ? <><p>{clockLabel(start)} to {clockLabel(end)} in the original recording</p>
            <Button id="play-relationship-source" onClick={event => {
              const cite = selected.citation!;
              openSource({
                mediaID: cite.media_id, mediaRevision: cite.media_revision, recordingRevision: cite.recording_revision,
                documentDigest: cite.document_digest, sourceDigest: cite.source_digest, streamIndex: cite.stream_index,
                seconds: start, text: cite.quote,
              }, event.currentTarget);
            }}>Play cited source</Button></>
          : <p>{problem ? 'Refresh the neighborhood before playing its evidence.' : 'There is no playable source interval for this connection.'}</p>}
      </section>}
      </div>
    </section>}
  </>;
}
