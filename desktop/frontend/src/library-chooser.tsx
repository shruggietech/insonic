// SPDX-License-Identifier: Apache-2.0
import { useEffect, useRef, useState } from 'react';
import { Actions, Button, Card, Input } from './components';
import type { RecentLibrary } from './desktop-routes';

export type ChooserMode = 'open' | 'new';

export function LibraryChooser({ mode, setMode, recent, currentID, pending, error, choose, open, create, setup, close }: {
  mode: ChooserMode; setMode: (mode: ChooserMode) => void; recent: RecentLibrary[];
  currentID?: string; pending: boolean; error: string;
  choose: () => Promise<string>; open: (path: string) => Promise<void>;
  create: (path: string, name: string) => Promise<void>; setup?: () => void;
  close?: () => void;
}) {
  const [path, setPath] = useState('');
  const [name, setName] = useState('My voice archive');
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => { heading.current?.focus(); }, []);
  const browse = async () => {
    const folder = await choose();
    if (!folder) return;
    setPath(folder);
    if (mode === 'open') await open(folder);
  };
  return <section className="library-chooser" aria-label="Library chooser">
    <h1 ref={heading} tabIndex={-1}>{currentID ? 'Switch library' : 'Choose a library'}</h1>
    <nav className="library-browse-nav" aria-label="Library setup choices">
      <Button disabled={pending} variant={mode === 'open' ? 'primary' : 'secondary'}
        aria-current={mode === 'open' ? 'step' : undefined} onClick={() => setMode('open')}>Open Existing Library</Button>
      <Button disabled={pending} variant={mode === 'new' ? 'primary' : 'secondary'}
        aria-current={mode === 'new' ? 'step' : undefined} onClick={() => setMode('new')}>New Library</Button>
      {close && <Button disabled={pending} variant="ghost" onClick={close}>Cancel library switch</Button>}
    </nav>
    {error && <p role="alert" className="error">{error}</p>}
    {pending && <p className="view-message" role="status">Opening library…</p>}
    <div className="chooser-layout">
    <Card heading={mode === 'open' ? 'Open a library folder' : 'Create a library'}>
      {mode === 'open' && <Button variant={path.trim() ? 'secondary' : 'primary'} disabled={pending}
        onClick={() => void browse()}>Choose library folder</Button>}
      <form onSubmit={event => {
        event.preventDefault();
        if (pending || !path.trim()) return;
        if (mode === 'open') void open(path.trim());
        else void create(path.trim(), name.trim());
      }}>
        <Input label="Workspace path" value={path} onChange={setPath} disabled={pending} required />
        {mode === 'new' && <Input label="Workspace name" value={name} onChange={setName} disabled={pending} required />}
        <Actions>
          {mode === 'new' && <Button variant="secondary" disabled={pending}
            onClick={() => void browse()}>Choose library folder</Button>}
          <Button type="submit" variant={path.trim() ? 'primary' : 'secondary'}
            disabled={pending || !path.trim() || mode === 'new' && !name.trim()}>
            {mode === 'open' ? 'Open workspace' : 'Create workspace'}
          </Button>
          {mode === 'new' && setup && <Button variant="secondary" disabled={pending} onClick={setup}>Set up library</Button>}
        </Actions>
      </form>
    </Card>
    {recent.length > 0 && <Card heading="Recent libraries">
      <ul className="recent-libraries">
        {recent.map(item => <li key={item.id}>
          <Button variant="ghost" disabled={pending || item.id === currentID} onClick={() => void open(item.path)}>
            {item.label}
          </Button>
          <span>{item.path}</span>
          {item.id === currentID && <span>Open now</span>}
        </li>)}
      </ul>
    </Card>}
    </div>
  </section>;
}
