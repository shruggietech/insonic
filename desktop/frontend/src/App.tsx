// SPDX-License-Identifier: Apache-2.0
import { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { AppFrame } from '../../../brand/kit/web/react/server';
import { AppFrameEnvironmentBridge } from '../../../brand/kit/web/react/environment';
import { Button, Card, Select } from './components';
import {
  Client,
  result,
  RuntimeError,
  StaleResponse,
  type NativeBridge,
  type Obj,
} from './client';
import { Jobs, Library, Speakers, Terms, type LibraryRequest, type Run } from './screens';
import { Settings } from './settings';
import {Setup} from './setup';
import { ImportPresets } from './import-presets';
import { Explore } from './explore';
import { bindHelpNavigation, type HelpTopic } from './help';
import {bindNativeFileMenu, editFocusedControl} from './native-menu';
import { libraryViews, readDesktopPreference } from './library-browse';
import type { SourceLink } from './source-link';
import { LibraryChooser, type ChooserMode } from './library-chooser';
import {
  lastWorkspacePreference, primaryViews, readRecentLibraries, rememberLibrary,
  rememberRoute, restoreRoute, routeGroup, type Route, type Screen,
} from './desktop-routes';

type HistoryEntry = { route: Route; focus?: HTMLElement; origin?: HistoryEntry };

function libraryError(error: unknown, create: boolean) {
  if (error instanceof RuntimeError) {
    switch (error.code) {
      case 'not_found': return 'The library could not be found. Choose its current folder.';
      case 'unavailable': return 'The library could not be accessed. Check folder permissions or reconnect its drive, then retry.';
      case 'incompatible_version':
      case 'catalog_schema_incompatible': return 'This library needs a compatible version of Insonic. Open it with that version or choose another library.';
      case 'invalid_request': return create ? 'Enter a valid folder and library name, then retry.' :
        'Choose an absolute folder with a valid Insonic library configuration.';
    }
  }
  return error instanceof Error ? error.message : 'The library could not be opened. Choose its folder and retry.';
}

export function App({ bridge }: { bridge: NativeBridge }) {
  const client = useMemo(() => new Client(bridge), [bridge]);
  const draftClient = useMemo(() => new Client(bridge), [bridge]);
  const [workspace, setWorkspace] = useState<Obj>(),
    [workspaceSelection, setWorkspaceSelection] = useState(0),
    [route, setRoute] = useState<Route>({ screen: 'Library' }),
    [chooser, setChooser] = useState<ChooserMode>(),
    [chooserError, setChooserError] = useState(''),
    [selectionPending, setSelectionPending] = useState(false),
    [recent, setRecent] = useState(readRecentLibraries),
    [about, setAbout] = useState(false),
    [error, setError] = useState(''),
    [notice, setNotice] = useState(''),
    [busy, setBusy] = useState<Record<number, number>>({});
  const { screen } = route;
  useEffect(()=>{
    if(!bridge.OpenFileMenu)return;
    const unbind=bindNativeFileMenu(document,async()=>{result(await bridge.OpenFileMenu!());},setError);
    void bridge.NativeMenuReady?.().catch(()=>setError('Native menu readiness could not be established.'));
    return unbind;
  },[bridge]);
  const [helpOpening,setHelpOpening]=useState(false);
  const [helpURL,setHelpURL]=useState('');
  const helpClose = useRef<HTMLDivElement>(null);
  const focusAfterHelp = useRef(false);
  const helpCleanup=useRef<(()=>void)|undefined>(undefined);
  useEffect(()=>()=>helpCleanup.current?.(),[]);
  const openReference=async(url:string)=>{
    try {
      if(!bridge.OpenHelpReference)throw new Error('Web reference dispatcher unavailable.');
      result(await bridge.OpenHelpReference(url));setNotice('Web reference sent to your system browser.');
    }catch{setError('This web reference could not be opened. Copy its address into your browser.');}
  };
  const helpLoaded=(frame:HTMLIFrameElement)=>{
    helpCleanup.current?.();
    const doc=frame.contentDocument;
    if(!doc||doc.URL==='about:blank')return;
    const unbindLinks=bindHelpNavigation(doc,url=>void openReference(url),()=>setError('This help link is not a web reference or installed help page.'));
    const unbindMenu=bindNativeFileMenu(doc,bridge.OpenFileMenu?async()=>{result(await bridge.OpenFileMenu!());}:undefined,setError);
    doc.addEventListener('keydown', helpEscape);
    helpCleanup.current=()=>{unbindLinks();unbindMenu();doc.removeEventListener('keydown', helpEscape);};
    setNotice('Offline documentation opened.');
  };
  const closeHelp=()=>{
    focusAfterHelp.current = true;
    helpCleanup.current?.();helpCleanup.current=undefined;setHelpURL('');setNotice('');
  };
  function helpEscape(event: KeyboardEvent) {
    if (event.key !== 'Escape' || event.defaultPrevented) return;
    event.preventDefault();
    closeHelp();
  }
  useLayoutEffect(() => {
    if (helpURL) {
      helpClose.current?.querySelector('button')?.focus();
      document.addEventListener('keydown', helpEscape);
      return () => document.removeEventListener('keydown', helpEscape);
    }
    if (focusAfterHelp.current) {
      focusAfterHelp.current = false;
      const focus = focusBeforeHelp.current;
      if (focus?.isConnected && !focus.closest('[hidden]')) focus.focus();
      else document.querySelector<HTMLElement>('.help-action button')?.focus();
    }
  }, [helpURL]);
  const openHelp=async(origin?: HTMLElement, topic?: HelpTopic)=>{
    if (helpOpening || helpURL) return;
    focusBeforeHelp.current = origin ?? (document.activeElement instanceof HTMLElement ? document.activeElement : undefined);
    setHelpOpening(true);setError('');setNotice('');
    try {
      const response = topic ? await bridge.OpenHelpTopic?.(topic) : await bridge.OpenHelp?.();
      if(!response)throw new Error('Offline help is unavailable. Open the installed help directory or use installer Repair.');
      const help=result(response);
      if(typeof help?.url!=='string'||!help.url.startsWith('/assets/help/'))throw new Error('Installed offline help returned an invalid local entry. Use installer Repair.');
      setHelpURL(help.url);
    }catch(error){setError(error instanceof Error?error.message:'Offline help could not be opened. Use installer Repair.')}
    finally{setHelpOpening(false)}
  };
  const openHelpTopic = (topic: HelpTopic, origin: HTMLElement) => void openHelp(origin, topic);
  const generation = useRef(0);
  const selectionEpoch = useRef(0);
  const exploreReturnFocus = useRef<HTMLElement | undefined>(undefined);
  const selectingWorkspace = useRef(false);
  const workspaceControl = useRef<HTMLDivElement>(null);
  const returnFromChooser = useRef(false);
  const viewHeading = useRef<HTMLHeadingElement>(null);
  const aboutHeading = useRef<HTMLHeadingElement>(null);
  const focusBeforeAbout = useRef<HTMLElement | undefined>(undefined);
  const history = useRef<{ entries: HistoryEntry[]; index: number }>({ entries: [{ route }], index: 0 });
  const visitedPeople = useRef(new Set<Screen>());
  const restoreFocus = useRef<HistoryEntry | undefined>(undefined);
  const focusBeforeHelp = useRef<HTMLElement | undefined>(undefined);
  const currentWorkspace = useRef<Obj | undefined>(undefined);

  const toggleAbout = (origin?: HTMLElement) => {
    if (!about) focusBeforeAbout.current = origin ??
      (document.activeElement instanceof HTMLElement ? document.activeElement : undefined);
    setAbout(!about);
  };
  useLayoutEffect(() => {
    if (about) {
      aboutHeading.current?.focus();
    } else if (focusBeforeAbout.current) {
      const origin = focusBeforeAbout.current;
      focusBeforeAbout.current = undefined;
      if (origin.isConnected && origin.getClientRects().length) origin.focus();
      else viewHeading.current?.focus();
    }
  }, [about]);

  function adoptWorkspace(value: Obj, duringSetup?: Route['setup']) {
    if (typeof value?.workspace_id !== 'string' || !value.workspace_id) throw new Error('The library returned no workspace identity.');
    ++selectionEpoch.current;
    ++generation.current;
    client.select(value.workspace_id);
    currentWorkspace.current = value;
    setWorkspace(value);
    setWorkspaceSelection(n => n + 1);
    exploreReturnFocus.current = undefined;
    restoreFocus.current = undefined;
    const next: Route = duringSetup ? { screen: 'Setup', setup: duringSetup } : restoreRoute(value.workspace_id);
    visitedPeople.current = new Set([next.screen]);
    history.current = { entries: [{ route: next }], index: 0 };
    setRoute(next);
    setChooser(undefined);
    setChooserError('');
    setError('');
    setNotice('');
    if (typeof value.path === 'string' && value.path) {
      setRecent(previous => rememberLibrary({
        id: value.workspace_id, label: value.display_name ?? value.workspace_id, path: value.path,
      }, previous));
    }
  }
  const run: Run = async (action) => {
    const token = generation.current;
    setError('');
    setNotice('');
    setBusy(previous => ({ ...previous, [token]: (previous[token] ?? 0) + 1 }));
    try {
      await action();
    } catch (e) {
      if (!(e instanceof StaleResponse) && token === generation.current)
        setError(
          e instanceof Error
            ? e.message
            : 'The operation failed. Refresh current state and retry.',
        );
    } finally {
      setBusy(previous => {
        const next = { ...previous };
        if (next[token] > 1) next[token]--;
        else delete next[token];
        return next;
      });
    }
  };
  const activateRoute = (next: Route) => {
    const current = history.current.entries[history.current.index].route;
    if (current.screen !== next.screen) {
      ++generation.current;
      client.invalidate();
    }
    if (next.screen === 'Speakers' || next.screen === 'Terms') visitedPeople.current.add(next.screen);
    setRoute(next);
    if (client.workspace) rememberRoute(client.workspace, next);
    setError('');
    setNotice('');
  };
  const navigate = (next: Route, originFocus?: HTMLElement, contextual = false) => {
    const state = history.current;
    const current = state.entries[state.index];
    if (JSON.stringify(current.route) === JSON.stringify(next)) return;
    if (originFocus) current.focus = originFocus;
    else if (document.activeElement instanceof HTMLElement) current.focus = document.activeElement;
    activateRoute(next);
    const previous = state.entries.slice(0, state.index + 1).slice(-49);
    const origin = contextual ? current : current.route.screen === next.screen ? current.origin : undefined;
    const entries = [...previous, { route: next, origin: origin && previous.includes(origin) ? origin : undefined }];
    history.current = { entries, index: entries.length - 1 };
  };
  const move = (direction: number, restore = true) => {
    const state = history.current;
    const target = state.entries[state.index + direction];
    if (!target) return;
    if (document.activeElement instanceof HTMLElement) state.entries[state.index].focus = document.activeElement;
    restoreFocus.current = restore ? target : undefined;
    activateRoute(target.route);
    state.index += direction;
  };
  useEffect(() => {
    const entry = restoreFocus.current;
    if (entry?.route !== route) return;
    restoreFocus.current = undefined;
    let cancelled = false;
    queueMicrotask(() => {
      if (cancelled) return;
      const focus = entry.focus;
      if (focus?.isConnected && !focus.closest('[hidden]')) focus.focus();
      else if (!document.activeElement?.closest('[data-workspace-content]')) viewHeading.current?.focus();
    });
    return () => { cancelled = true; };
  }, [route]);
  useLayoutEffect(() => {
    if (chooser || !returnFromChooser.current) return;
    returnFromChooser.current = false;
    workspaceControl.current?.querySelector('button')?.focus();
  }, [chooser]);
  useLayoutEffect(() => {
    if (workspaceSelection && !chooser && route.screen !== 'Setup') viewHeading.current?.focus();
  }, [workspaceSelection]);
  const go = (destination: Screen) => {
    const state = history.current;
    if (state.entries[state.index].route.screen === destination) return;
    const previous = state.entries.slice(0, state.index + 1).reverse().find(item => item.route.screen === destination)?.route;
    navigate(destination === 'Jobs' ? {
      ...previous, screen: 'Jobs', jobID: undefined, jobOrigin: screen === 'Explore' ? screen : undefined,
    } : previous ?? { screen: destination });
  };
  const returnTo = (matches: (route: Route) => boolean, fallback: () => void, restore = true) => {
    const { entries, index } = history.current;
    for (let position = index - 1; position >= 0; position--) {
      if (matches(entries[position].route)) {
        move(position - index, restore);
        return;
      }
    }
    fallback();
  };
  const openRelationships = (id: string, origin?: HTMLElement) => {
    navigate({ screen: 'Explore', explore: 'Relationships', seed: { id } }, origin, true);
  };
  const openPerson = (personID: string, origin: HTMLElement) =>
    navigate({ screen: 'Speakers', person: { id: personID } }, origin, true);
  const openSpeakerModel = (speakerID: string, versionID: string | undefined, origin: HTMLElement) =>
    navigate({ screen: 'Settings', settings: 'models', speakerModel: { speakerID, versionID } }, origin, true);
  const openManagementJob = (jobID: string, origin: HTMLElement) =>
    navigate({ screen: 'Jobs', jobID }, origin, true);
  const openSource = (source: SourceLink, returnFocus: HTMLElement) => {
    exploreReturnFocus.current = returnFocus;
    navigate({ screen: 'Library', library: { source } }, returnFocus);
  };
  const applyAppearance = (saved: Obj | null) => {
    const value = saved ?? { theme: 'system', reduced_motion: false };
    const light =
      value.theme === 'light' ||
      (value.theme === 'system' &&
        (window.matchMedia?.('(prefers-color-scheme: light)').matches ??
          false));
    document.documentElement.classList.toggle('bb-light', light);
    document.documentElement.dataset.theme = value.theme;
    document.documentElement.dataset.reducedMotion = String(
      value.reduced_motion,
    );
  };
  useEffect(() => {
    const token = selectionEpoch.current;
    run(async () => {
      const response = await bridge.Show();
      if (token !== selectionEpoch.current) return;
      if (response.error?.code === 'not_found') {
        const last = readDesktopPreference(lastWorkspacePreference);
        const paths = [...new Set([last, ...readRecentLibraries().map(item => item.path)].filter(Boolean))];
        for (const path of paths) {
          if (await selectLibrary(path)) return;
          if (currentWorkspace.current) return;
        }
        return;
      }
      const value = result(response);
      if (response.workspace_id) {
        adoptWorkspace({ ...value, workspace_id: response.workspace_id });
      }
    });
  }, [bridge]);
  useEffect(() => {
    const media = window.matchMedia?.('(prefers-color-scheme: light)');
    const update = () => {
      if (
        !document.documentElement.dataset.theme ||
        document.documentElement.dataset.theme === 'system'
      )
        applyAppearance({
          theme: 'system',
          reduced_motion:
            document.documentElement.dataset.reducedMotion === 'true',
        });
    };
    media?.addEventListener('change', update);
    update();
    return () => media?.removeEventListener('change', update);
  }, []);
  useEffect(() => {
    if (workspace)
      run(async () => {
        const settings = await client.call('settings.show');
        applyAppearance(settings.sections.appearance.value);
        if (settings.sections.appearance.error)
          throw new Error(
            'Saved appearance could not be read. Open Settings to save a valid preference.',
          );
      });
  }, [workspaceSelection]);
  async function selectLibrary(path: string, name = '') {
    if (selectingWorkspace.current) return false;
    selectingWorkspace.current = true;
    ++selectionEpoch.current;
    setSelectionPending(true);
    setChooserError('');
    try {
      const response = await bridge.SelectWorkspace(path, name, !!name);
      adoptWorkspace({ ...result(response), workspace_id: response.workspace_id ?? response.result?.workspace_id, path: response.result?.path ?? path });
      return true;
    } catch (failure) {
      setChooserError(libraryError(failure, !!name));
      return false;
    } finally {
      selectingWorkspace.current = false;
      setSelectionPending(false);
    }
  }
  async function chooseLibrary() {
    if (selectingWorkspace.current) return '';
    selectingWorkspace.current = true;
    setSelectionPending(true);
    setChooserError('');
    try {
      return await bridge.Choose('workspace');
    } catch (failure) {
      setChooserError(libraryError(failure, false));
      setChooser('open');
      return '';
    } finally {
      selectingWorkspace.current = false;
      setSelectionPending(false);
    }
  }
  const showChooser = (mode: ChooserMode) => {
    if (!selectingWorkspace.current) {
      setChooserError('');
      setChooser(mode);
    }
  };
  const openPicker = async () => {
    if (selectingWorkspace.current) return;
    const folder = await chooseLibrary();
    if (folder && !await selectLibrary(folder)) setChooser('open');
  };
  const changeChooserMode = (mode: ChooserMode) => {
    setChooserError('');
    setChooser(mode);
  };
  const enterSetup = (setup: NonNullable<Route['setup']>) => {
    if (setup === 'new') draftClient.select('');
    setChooser(undefined);
    navigate({ screen: 'Setup', setup });
  };
  const command = (action: string) => {
    if (action === 'open') { void openPicker(); return; }
    if (action === 'new' || action === 'recent') { showChooser(action === 'new' ? 'new' : 'open'); return; }
    if (action === 'help') { void openHelp(); return; }
    if (action === 'about') { if (!about) toggleAbout(); return; }
    if (action.startsWith('edit:')) { editFocusedControl(document, action.slice(5)); return; }
    if (!workspace) return;
    if (action === 'back' || action === 'forward') { move(action === 'back' ? -1 : 1); return; }
    const selection = libraryViews.find(item => item.value === action);
    if (selection) { navigate({ screen: 'Library', library: { view: selection.value } }); return; }
    if (action === 'relationships' || action === 'find') {
      navigate({ screen: 'Explore', explore: action === 'find' ? 'Find' : 'Relationships' });
      return;
    }
    const screens = { library: 'Library', explore: 'Explore', people: 'Speakers', jobs: 'Jobs', settings: 'Settings' } as const;
    if (Object.hasOwn(screens, action)) go(screens[action as keyof typeof screens]);
  };
  const dispatchCommand = useRef(command);
  dispatchCommand.current = command;
  useEffect(() => {
    const stop = window.runtime?.EventsOn('library-view', action => {
      if (typeof action === 'string') dispatchCommand.current(action);
    });
    const shortcut = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.repeat || event.isComposing) return;
      const action = event.key === 'F1' && !event.altKey && !event.ctrlKey && !event.metaKey && !event.shiftKey ? 'help' :
        event.key.toLowerCase() === 'o' && event.ctrlKey && !event.altKey && !event.metaKey && !event.shiftKey ? 'open' : '';
      if (action) {
        event.preventDefault();
        dispatchCommand.current(action);
      }
    };
    document.addEventListener('keydown', shortcut);
    return () => {
      if (typeof stop === 'function') stop();
      document.removeEventListener('keydown', shortcut);
    };
  }, []);
  const grouped = routeGroup(screen);
  const destination = (name: string) => {
    if (name === 'People & Terms') {
      const previous = history.current.entries.slice(0, history.current.index + 1).reverse()
        .find(entry => routeGroup(entry.route.screen) === name)?.route.screen;
      go(previous ?? 'Speakers');
    } else {
      go(name as Screen);
    }
  };
  const menuButton = (name: string) => <Button key={name}
    variant={grouped === name ? 'primary' : 'ghost'} aria-current={grouped === name ? 'page' : undefined}
    onClick={() => destination(name)}>{name}</Button>;
  const closeChooser = () => {
    returnFromChooser.current = true;
    setChooser(undefined);
    setChooserError('');
  };
  const section = (items: Screen[]) => <nav className="library-browse-nav" aria-label={grouped + ' subsections'}>
    {items.map(item => <Button key={item} variant={screen === item ? 'primary' : 'ghost'}
      aria-current={screen === item ? 'page' : undefined} onClick={() => go(item)}>{item}</Button>)}
  </nav>;
  const header = <header className="app-header desktop-toolbar" inert={!!helpURL}>
    <strong>insonic</strong>
    {workspace && <div ref={workspaceControl} className="active-library" role="group" aria-label="Active library">
      <span title={workspace.path}>{workspace.display_name ?? workspace.workspace_id}</span>
      <Button variant="secondary" aria-expanded={!!chooser} onClick={() => chooser ? closeChooser() : showChooser('open')}>
        Change library
      </Button>
    </div>}
    {workspace && !chooser && <div className="compact-navigation">
      <Select label="Go to view" value={grouped} options={[...primaryViews, 'Settings']} onChange={destination} />
    </div>}
    {workspace && !chooser && <div className="view-history" aria-label="View history">
      <Button variant="ghost" disabled={history.current.index === 0} onClick={() => move(-1)}>Back</Button>
      <Button variant="ghost" disabled={history.current.index === history.current.entries.length - 1} onClick={() => move(1)}>Forward</Button>
    </div>}
    <div className="help-action">
      <Button variant="secondary" disabled={helpOpening} onClick={event => void openHelp(event.currentTarget)}>Offline help</Button>
      <Button variant="ghost" aria-expanded={about} onClick={event => toggleAbout(event.currentTarget)}>About Insonic</Button>
    </div>
  </header>;
  const scopedHeading = grouped === 'People & Terms' ? grouped : screen;
  const historyEntry = history.current.entries[history.current.index];
  const contextOrigin = historyEntry?.origin;
  const settingsRoute = history.current.entries.slice(0, history.current.index + 1).reverse()
    .find(entry => entry.route.screen === 'Settings')?.route;
  const showLibraryChooser = !!chooser || !workspace && screen !== 'Setup';
  const setLibraryRoute = (library: LibraryRequest) => navigate({ screen: 'Library', library });
  const returnToLibrary = (library: LibraryRequest) => returnTo(
    previous => previous.screen === 'Library' && JSON.stringify(previous.library) === JSON.stringify(library),
    () => setLibraryRoute(library), false,
  );
  return (
    <AppFrame host="wails" layout="full-bleed" header={header}>
      <AppFrameEnvironmentBridge />
      <div className="desktop-shell">
        {workspace && !showLibraryChooser && <nav className="desktop-view-rail" aria-label="Workspace views" inert={!!helpURL}>
          {primaryViews.map(menuButton)}
          {menuButton('Settings')}
        </nav>}
        <div className="desktop-content">
          {helpURL && <Card heading="Offline documentation">
            <div ref={helpClose}><Button variant="secondary" onClick={closeHelp}>Close documentation</Button></div>
            <iframe className="offline-help-frame" title="Installed offline documentation" src={helpURL}
              sandbox="allow-scripts allow-same-origin allow-downloads"
              onLoad={event => helpLoaded(event.currentTarget)}
              onError={() => { closeHelp(); setError('Offline help could not be loaded. Use installer Repair to restore matching help files.'); }} />
          </Card>}
          {about && <section className="work-panel" aria-labelledby="about-insonic" hidden={!!helpURL}
            onKeyDown={event => {
              if (event.key === 'Escape') { event.preventDefault(); toggleAbout(); }
            }}>
            <h2 id="about-insonic" ref={aboutHeading} tabIndex={-1}>About Insonic</h2>
            <p>Insonic manages and explores local and connected recording libraries.</p>
            <Button variant="secondary" onClick={() => toggleAbout()}>Close About</Button>
          </section>}
          <div className="view-status" role="status" aria-live="polite">
            {busy[generation.current] > 0 ? 'Working…' : notice}
          </div>
          {error && <p role="alert" className="error">{error}</p>}
          {showLibraryChooser && <div hidden={!!helpURL}><LibraryChooser
            mode={chooser ?? 'open'} setMode={changeChooserMode} currentID={workspace?.workspace_id}
            recent={recent} pending={selectionPending} error={chooserError} choose={chooseLibrary}
            open={async path => { await selectLibrary(path); }}
            create={async (path, name) => { await selectLibrary(path, name); }}
            setup={bridge.SetupDraft ? () => enterSetup('new') : undefined}
            close={workspace ? closeChooser : undefined}
          /></div>}
          <div data-workspace-content hidden={showLibraryChooser || !!helpURL}>
            <div className="view-heading">
              <h1 ref={viewHeading} tabIndex={-1}>{scopedHeading}</h1>
              {contextOrigin && <Button variant="secondary" onClick={() => {
                const index = history.current.entries.indexOf(contextOrigin);
                if (index >= 0) move(index - history.current.index);
              }}>Return to {contextOrigin.route.screen}</Button>}
            </div>
            {screen === 'Setup' && bridge.SetupDraft && <Setup key={route.setup} client={route.setup === 'new' ? draftClient : client}
              onWorkspace={value => {
                adoptWorkspace(value, route.setup);
                if (route.setup === 'new') draftClient.select(value.workspace_id);
              }}
              onNavigate={(view, libraryView) => view === 'Pipelines'
                ? navigate({ screen: 'Settings', settings: 'processing' }, undefined, true)
                : navigate({ screen: view as Screen, library: libraryView ? { view: libraryView } : undefined })}
              onClose={() => {
                returnTo(previous => previous.screen !== 'Setup', () => go('Library'));
                setNotice('Setup can be reopened through Settings.');
              }} />}
            {workspace && <section key={`library:${workspaceSelection}`} aria-label="Library controls" hidden={screen !== 'Library'}>
              <Library client={client} run={run} active={screen === 'Library'} request={route.library}
                onRoute={setLibraryRoute} onReturn={returnToLibrary} openRelationships={openRelationships}
                returnToExplore={() => returnTo(previous => previous.screen === 'Explore', () => go('Explore'))}
                openPresets={() => go('Import presets')} openJob={id => navigate({ screen: 'Jobs', jobID: id, jobOrigin: 'Library' })}
                openPerson={openPerson}
                openProcessingSettings={origin => navigate({ screen: 'Settings', settings: 'processing' }, origin, true)}
              />
            </section>}
            {workspace && <section key={`explore:${workspaceSelection}`} aria-label="Explore controls" hidden={screen !== 'Explore'}>
              <Explore client={client} run={run} active={screen === 'Explore'} seed={route.seed} selection={route.explore}
                onRoute={explore => navigate({ screen: 'Explore', explore, seed: route.seed })}
                returnFocus={exploreReturnFocus} openSource={openSource}
                openLibrary={() => {
                  const next: Route = { screen: 'Library', library: { view: 'recordings' } };
                  restoreFocus.current = { route: next, focus: viewHeading.current ?? undefined };
                  navigate(next);
                }}
                openJob={id => navigate({ screen: 'Jobs', jobID: id, jobOrigin: 'Explore' })} />
            </section>}
            {workspace && <div hidden={grouped !== 'People & Terms'} key={`people:${workspaceSelection}`}>
              {section(['Speakers', 'Terms'])}
              {visitedPeople.current.has('Speakers') && <section aria-label="Speakers controls" hidden={screen !== 'Speakers'}>
                <Speakers client={client} run={run} active={screen === 'Speakers'} openRelationships={openRelationships}
                  person={route.person} openModel={openSpeakerModel} openJob={openManagementJob} openHelp={openHelpTopic} />
              </section>}
              {visitedPeople.current.has('Terms') && <section aria-label="Terms controls" hidden={screen !== 'Terms'}>
                <Terms client={client} run={run} active={screen === 'Terms'} openRelationships={openRelationships} openHelp={openHelpTopic} />
              </section>}
            </div>}
            {workspace && settingsRoute && <section key={`settings:${workspaceSelection}`}
              aria-label="Settings controls" hidden={screen !== 'Settings'}>
              <Settings client={client} run={run} appearance={applyAppearance}
                active={screen === 'Settings' && !showLibraryChooser} view={settingsRoute.settings ?? 'appearance'}
                onView={settings => navigate({ screen: 'Settings', settings })}
                speakerModel={settingsRoute.speakerModel} openJob={openManagementJob} openPerson={openPerson}
                openHelp={openHelpTopic} onSetup={bridge.SetupDraft ? () => enterSetup('current') : undefined}
                onWorkspace={value => adoptWorkspace(value)} />
            </section>}
            {workspace && (screen === 'Jobs' || screen === 'Import presets') && <section
              key={`${workspaceSelection}:${screen}`} aria-label={`${screen} controls`}>
              {screen === 'Jobs' ? <>
                {route.jobOrigin && <Button variant="secondary" onClick={() => {
                  const origin = route.jobOrigin;
                  if (origin) returnTo(previous => previous.screen === origin, () => go(origin));
                }}>Return to {route.jobOrigin}</Button>}
                <Jobs client={client} initialWorkID={route.jobID} view={route.jobs ?? 'Active'}
                  onView={jobs => navigate({ ...route, jobs })} onJob={jobID => navigate({ ...route, jobID })}
                  openRecording={recording => setLibraryRoute({ recording, section: 'Processing history' })} />
              </> : <>
                <nav className="library-browse-nav" aria-label="Library views">
                  {libraryViews.map(item => <Button key={item.value} variant="ghost"
                    onClick={() => setLibraryRoute({ view: item.value })}>{item.label}</Button>)}
                  <Button aria-current="page">Import presets</Button>
                </nav>
                <ImportPresets client={client} run={run} />
              </>}
            </section>}
          </div>
        </div>
      </div>
    </AppFrame>
  );
}
