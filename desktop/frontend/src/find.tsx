// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState } from 'react';
import { type Client, type Obj } from './client';
import { Actions, Button, Card, Input, Table } from './components';
import { PlaybackPlayer, usePlayback } from './playback';
import { CatalogChoice, type Run } from './screens';

type Filters = { text?: string; speaker_ids?: string[] };
type Results = { filters: Filters; items: Obj[]; total: number; next_cursor?: string };
export type AskPassage = { entityID: string; mediaID: string; label: string };

function timestamp(seconds: number) {
  const whole = Math.floor(seconds);
  const minutes = Math.floor(whole / 60);
  return `${minutes}:${String(whole % 60).padStart(2, '0')}`;
}

export function Find({ client, run, passages, onTogglePassage, onAsk, onClear, active: visible }: {
  client: Client;
  run: Run;
  passages: AskPassage[];
  onTogglePassage: (passage: AskPassage) => void;
  onAsk: () => void;
  onClear: () => void;
  active: boolean;
}) {
  const [phrase, setPhrase] = useState('');
  const [speaker, setSpeaker] = useState('');
  const [results, setResults] = useState<Results>();
  const [playing, setPlaying] = useState<Obj>();
  const [busy, setBusy] = useState(false);
  const active = useRef<AbortController | undefined>(undefined);
  const playback = usePlayback(client, () => {
    setPlaying(undefined);
    run(async () => { throw new Error('The source changed. Search again to play its current passage.'); });
  });

  useEffect(() => {
    if (!visible) {
      active.current?.abort();
      setBusy(false);
      setPlaying(undefined);
      playback.clear();
    }
    return () => active.current?.abort();
  }, [visible]);

  async function search(filters: Filters, cursor?: string) {
    active.current?.abort();
    const controller = new AbortController();
    active.current = controller;
    setBusy(true);
    if (!cursor) {
      setResults(undefined);
      setPlaying(undefined);
      playback.clear();
    }
    try {
      const result = await client.call('query.run', '', {
        definition: {
          mode: 'normalized', operation: 'text-search', filters,
          pagination: { limit: 50, ...(cursor ? { cursor } : {}) },
        },
      }, controller.signal);
      if (controller.signal.aborted) return;
      setResults(prior => ({
        filters, total: result.total, next_cursor: result.next_cursor,
        items: cursor && prior ? [...prior.items, ...result.items] : result.items,
      }));
    } catch (error) {
      if (!controller.signal.aborted) throw error;
    } finally {
      if (!controller.signal.aborted) setBusy(false);
    }
  }

  async function play(row: Obj) {
    await playback.play({
      mediaID: row.media_id, mediaRevision: row.media_revision,
      recordingRevision: row.recording_revision, documentDigest: row.document_digest,
    }, row.seek_seconds);
  }

  return <Card heading="Find a passage">
    <form className="view-toolbar" onSubmit={event => {
      event.preventDefault();
      const text = phrase.trim();
      if (!text && !speaker) return;
      run(() => search({ ...(text ? { text } : {}), ...(speaker ? { speaker_ids: [speaker] } : {}) }));
    }}>
      <Input label="Search phrase" value={phrase} onChange={setPhrase} />
      <CatalogChoice label="Known speaker" operation="speakers.list" value={speaker}
        onChange={setSpeaker} client={client} run={run} enabled={visible} empty="Any speaker" />
      <Button type="submit" disabled={busy || (!phrase.trim() && !speaker)}>Search passages</Button>
    </form>
    {busy && <p className="view-message" role="status">Searching the library…</p>}
    {passages.length > 0 && <>
      <p role="status">{passages.length} {passages.length === 1 ? 'passage' : 'passages'} selected</p>
      <Actions>
        <Button onClick={onAsk}>Ask from selected passages</Button>
        <Button variant="secondary" onClick={onClear}>Clear selection</Button>
      </Actions>
    </>}
    {results?.items.length ? <Table caption="Matching passages" heads={['Recording', 'Speaker', 'Passage', 'Time', 'Action']}>
      {results.items.map(row => {
        const timed = typeof row.seek_seconds === 'number' && Number.isFinite(row.seek_seconds);
        const canPlay = timed && row.media_revision > 0 && row.recording_revision > 0 && row.document_digest;
        const title = row.media_title || 'Recording';
        const time = timed ? timestamp(row.seek_seconds) : 'Untimed';
        const passage = row.kind === 'cue' && row.recording_revision > 0 && row.media_id && row.document_digest && row.cue_id
          ? { entityID: `cue:${row.media_id}:${row.document_digest}:${row.cue_id}`, mediaID: row.media_id, label: `${title} · ${time}` }
          : undefined;
        const selected = passage ? passages.some(item => item.entityID === passage.entityID) : false;
        return <tr key={row.id}>
          <td>{title}</td>
          <td>{row.speaker_names?.join(', ') || 'Unknown'}</td>
          <td>{row.text || row.label}</td>
          <td>{time}</td>
          <td><Actions>
            {canPlay && <Button variant="secondary" onClick={() => {
              setPlaying(row);
              run(() => play(row));
            }}>Play passage</Button>}
            {passage && <Button variant={selected ? 'primary' : 'secondary'} aria-pressed={selected}
              aria-label={`Select for Ask from ${passage.label}`}
              onClick={() => onTogglePassage(passage)}>Select for Ask</Button>}
          </Actions></td>
        </tr>;
      })}
    </Table> : results && <p className="view-message">No matching passages.</p>}
    {!!results?.items.length && <p>{results.items.length} of {results.total} passages loaded.</p>}
    {results?.next_cursor && <Actions><Button variant="secondary" disabled={busy}
      onClick={() => run(() => search(results.filters, results.next_cursor))}>More passages</Button></Actions>}
    {playing && playback.ticket && <p>{playing.media_title || 'Recording'} · {timestamp(playing.seek_seconds)}</p>}
    <PlaybackPlayer controller={playback} audioLabel="Matching recording audio" videoLabel="Matching recording video" />
  </Card>;
}
