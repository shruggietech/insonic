// SPDX-License-Identifier: Apache-2.0
import { useState } from 'react';
import { Button, Card, Facts } from './components';
import { Client, RuntimeError, type Obj } from './client';
import type { Run } from './screens';

type BiographyPage = {
  revision: number;
  source_namespace: string;
  source_id: string;
  biography: Obj & { facts: Obj[]; sources: Obj[] };
  fact_total: number;
  source_total: number;
  next_fact_offset?: number;
  next_source_offset?: number;
};

const literal = { whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' } as const;

export function SpeakerBiography({ client, run, speakerID }: {
  client: Client;
  run: Run;
  speakerID: string;
}) {
  const [page, setPage] = useState<BiographyPage | null>();
  const [busy, setBusy] = useState(false);

  const read = (next?: 'facts' | 'sources') => run(async () => {
    setBusy(true);
    const input = next && page ? {
      expected_revision: page.revision,
      fact_offset: next === 'facts' ? page.next_fact_offset : page.fact_total,
      source_offset: next === 'sources' ? page.next_source_offset : page.source_total,
    } : undefined;
    try {
      const value: BiographyPage = await client.call('speakers.biography', speakerID, input);
      if (next === 'facts' && page) {
        setPage({ ...value, biography: { ...value.biography, sources: page.biography.sources }, next_source_offset: page.next_source_offset });
      } else if (next === 'sources' && page) {
        setPage({ ...value, biography: { ...value.biography, facts: page.biography.facts }, next_fact_offset: page.next_fact_offset });
      } else {
        setPage(value);
      }
    } catch (error) {
      if (error instanceof RuntimeError && error.code === 'not_found') {
        setPage(null);
        return;
      }
      if (error instanceof RuntimeError && error.code === 'conflict') {
        setPage(undefined);
        throw new Error('The saved biography changed. Read it again for its current facts and sources.');
      }
      throw error;
    } finally {
      setBusy(false);
    }
  });

  const biography = page?.biography;
  return (
    <Card heading="Saved biography">
      <Button variant="secondary" disabled={busy} onClick={() => read()}>
        {page ? 'Read biography from the beginning' : 'Read saved biography'}
      </Button>
      {page === null && <p>No saved biography for this speaker.</p>}
      {page && biography && (
        <>
          <p style={literal}>{biography.summary}</p>
          <Facts value={{
            saved_name: biography.canonical_name,
            biography_aliases: biography.aliases,
            roles: biography.roles,
            field_authority: biography.field_authority,
            updated_at: biography.updated_at,
            source_collection: page.source_namespace,
            source_record: page.source_id,
          }} />
          <h3>Facts ({page.fact_total})</h3>
          <ul>
            {biography.facts.map(({ id, text, evidence, ...details }) => (
              <li key={id}>
                <p style={literal}>{text}</p>
                <Facts value={{ fact_id: id, ...details }} />
                {evidence.map(({ source_id, quote }: Obj, index: number) => (
                  <p key={index} style={literal}>Source {source_id}{quote == null ? '' : `: ${quote}`}</p>
                ))}
              </li>
            ))}
          </ul>
          {page.next_fact_offset !== undefined && (
            <Button variant="secondary" disabled={busy} onClick={() => read('facts')}>Next biography facts</Button>
          )}
          <h3>Sources ({page.source_total})</h3>
          <ul>
            {biography.sources.map(({ id, title, url, excerpts, ...details }) => (
              <li key={id}>
                <strong>{title}</strong>
                <p style={literal}>{url}</p>
                <Facts value={{ source_id: id, ...details }} />
                {excerpts.map((excerpt: string, index: number) => <p key={index} style={literal}>{excerpt}</p>)}
              </li>
            ))}
          </ul>
          {page.next_source_offset !== undefined && (
            <Button variant="secondary" disabled={busy} onClick={() => read('sources')}>Next biography sources</Button>
          )}
        </>
      )}
    </Card>
  );
}
