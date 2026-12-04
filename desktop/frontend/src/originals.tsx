// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState } from 'react';
import { Client } from './client';
import { Actions, Button, Card, Table } from './components';
import type { Run } from './screens';

type Occurrence = {
  id: string;
  filename: string;
  size_bytes: number;
  dates?: { selected?: { literal?: string }; conflict?: boolean };
};
type OriginalPage = {
  items: Occurrence[];
  next_id: string;
  original_preservation: 'available' | 'unavailable';
};

export function Originals({ client, run, mediaID }: { client: Client; run: Run; mediaID: string }) {
  const [page, setPage] = useState<OriginalPage>();
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState('');
  const operation = useRef<AbortController | null>(null);
  useEffect(() => () => operation.current?.abort(), []);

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

  function load(afterID = '') {
    perform(async signal => {
      const next: OriginalPage = await client.call('media.originals', mediaID, {
        limit: 25, ...(afterID ? { after_id: afterID } : {}),
      }, signal);
      setPage(previous => afterID && previous ? { ...next, items: [...previous.items, ...next.items] } : next);
    });
  }

  function save(occurrence: Occurrence) {
    perform(async signal => {
      setSaved('');
      const workspace = client.workspace;
      const generation = client.generation;
      const destination = await client.bridge.Choose('original-output');
      if (!destination || signal.aborted || workspace !== client.workspace || generation !== client.generation) return;
      const exported = await client.call('media.export-original', occurrence.id, { destination });
      if (!signal.aborted) setSaved(`Saved ${occurrence.filename} to ${exported.destination}.`);
    });
  }

  return <Card heading="Original files">
    {!page && <Button disabled={busy} onClick={() => load()}>Show original files</Button>}
    {page?.original_preservation === 'unavailable' && <p>No exact original is available for this recording.</p>}
    {page?.items.length ? <>
      <Table caption="Retained original files" heads={['Original filename', 'Recorded date', 'Size', 'Action']}>
        {page.items.map(occurrence => <tr key={occurrence.id}>
          <td>{occurrence.filename}</td>
          <td>{occurrence.dates?.selected?.literal || 'Unknown'}{occurrence.dates?.conflict ? ' (conflicting observations)' : ''}</td>
          <td>{occurrence.size_bytes.toLocaleString()} bytes</td>
          <td><Button disabled={busy} onClick={() => save(occurrence)}>Save {occurrence.filename} as</Button></td>
        </tr>)}
      </Table>
      {page.next_id && <Actions><Button disabled={busy} onClick={() => load(page.next_id)}>More original files</Button></Actions>}
    </> : null}
    {saved && <p role="status">{saved}</p>}
  </Card>;
}
