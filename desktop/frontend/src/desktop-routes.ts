// SPDX-License-Identifier: Apache-2.0
import type { ExploreView } from './explore';
import { libraryViews, readDesktopPreference, writeDesktopPreference } from './library-browse';
import type { LibraryRequest } from './screens';

export const primaryViews = ['Library', 'Explore', 'People & Terms', 'Jobs'] as const;
export const jobViews = ['Active', 'Needs attention', 'History'] as const;
export const settingsViews = [
  ['appearance', 'Appearance & accessibility'],
  ['storage', 'Library & storage'],
  ['processing', 'Processing & pipelines'],
  ['models', 'Models & providers'],
  ['credentials', 'Credentials'],
] as const;
export type SettingsView = typeof settingsViews[number][0];
export type JobView = typeof jobViews[number];
export type Screen = 'Library' | 'Explore' | 'Jobs' | 'Speakers' | 'Terms' |
  'Settings' | 'Import presets' | 'Setup';
export type Route = {
  screen: Screen;
  library?: LibraryRequest;
  explore?: ExploreView;
  seed?: { id: string };
  jobs?: JobView;
  jobID?: string;
  jobOrigin?: Screen;
  setup?: 'new' | 'current';
  settings?: SettingsView;
  person?: { id: string };
  speakerModel?: { speakerID: string; versionID?: string };
};

export function routeGroup(screen: Screen) {
  if (screen === 'Speakers' || screen === 'Terms') return 'People & Terms';
  if (screen === 'Import presets') return 'Library';
  if (screen === 'Setup') return 'Settings';
  return screen;
}

const routeScreens: Screen[] = ['Library', 'Explore', 'Jobs', 'Speakers', 'Terms',
  'Settings', 'Import presets'];
const exploreSections = ['Find', 'Relationships', 'Ask', 'Saved Queries'];
const jobIdentity = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i;

export function restoreRoute(id: string): Route {
  const overview: Route = { screen: 'Library', library: { view: 'overview' } };
  try {
    const saved = JSON.parse(readDesktopPreference('insonic.desktop.route.' + id));
    if (saved?.screen === 'Pipelines' || saved?.screen === 'Models') {
      return { screen: 'Settings', settings: saved.screen === 'Pipelines' ? 'processing' : 'models' };
    }
    if (!routeScreens.includes(saved?.screen)) return overview;
    if (saved.screen === 'Library') {
      const view = libraryViews.find(item => item.value === saved.library?.view)?.value;
      return view ? { screen: 'Library', library: { view } } : overview;
    }
    if (saved.screen === 'Explore') {
      return { screen: 'Explore', explore: exploreSections.includes(saved.explore) ? saved.explore : 'Find' };
    }
    if (saved.screen === 'Jobs') {
      const jobID = typeof saved.jobID === 'string' && jobIdentity.test(saved.jobID) ? saved.jobID : undefined;
      return { screen: 'Jobs', jobs: jobViews.includes(saved.jobs) ? saved.jobs : 'Active', jobID };
    }
    if (saved.screen === 'Settings') {
      return { screen: 'Settings', settings: settingsViews.find(([id]) => id === saved.settings)?.[0] ?? 'appearance' };
    }
    return { screen: saved.screen };
  } catch {
    const view = libraryViews.find(item => item.value === readDesktopPreference('insonic.library.view.' + id))?.value;
    return view ? { screen: 'Library', library: { view } } : overview;
  }
}

export function rememberRoute(id: string, route: Route) {
  if (route.screen === 'Setup') return;
  const { screen, library, explore, jobs, jobID, settings } = route;
  writeDesktopPreference('insonic.desktop.route.' + id, JSON.stringify({
    screen, explore, jobs, jobID: screen === 'Jobs' ? jobID : undefined,
    settings: screen === 'Settings' ? settings : undefined,
    library: library && 'view' in library ? { view: library.view } :
      screen === 'Library' ? { view: 'recordings' } : undefined,
  }));
}

export type RecentLibrary = { id: string; label: string; path: string };
const recentKey = 'insonic.desktop.recent-libraries';
export const lastWorkspacePreference = 'insonic.library.last-location';

export function readRecentLibraries(): RecentLibrary[] {
  try {
    const entries: unknown = JSON.parse(readDesktopPreference(recentKey));
    if (!Array.isArray(entries)) return [];
    return entries.filter((entry): entry is RecentLibrary =>
      typeof entry?.id === 'string' && typeof entry?.label === 'string' &&
      typeof entry?.path === 'string' && !!entry.path).slice(0, 8);
  } catch {
    return [];
  }
}

export function rememberLibrary(entry: RecentLibrary, recent: RecentLibrary[]) {
  const next = [entry, ...recent.filter(item => item.id !== entry.id && item.path !== entry.path)].slice(0, 8);
  writeDesktopPreference(recentKey, JSON.stringify(next));
  writeDesktopPreference(lastWorkspacePreference, entry.path);
  return next;
}
