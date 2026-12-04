// SPDX-License-Identifier: Apache-2.0
import { applyTheme, normalizeThemePreference, readThemePreference, themeStorageKey } from '../lib/theme.mjs';

// Explicit index files keep offline help portable; HTTP hosts use directory URLs.
if (['http:', 'https:'].includes(window.location.protocol)) {
  for (const anchor of document.querySelectorAll('a[href]')) {
    // In-page skip/contents anchors must not become a directory navigation when
    // the reader opened an explicit index.html URL.
    if (anchor.getAttribute('href').startsWith('#')) continue;
    const destination = new URL(anchor.href);
    if (destination.origin === window.location.origin && destination.pathname.endsWith('/index.html')) {
      destination.pathname = destination.pathname.slice(0, -'index.html'.length);
      anchor.href = destination.href;
    }
  }
}

const theme = window.matchMedia('(prefers-color-scheme: dark)');
const themeToggle = document.querySelector('#theme-toggle');
let preference = normalizeThemePreference(document.documentElement.dataset.themePreference);
function updateTheme(next, persist = false) {
  preference = normalizeThemePreference(next);
  const previous = document.documentElement.dataset.theme;
  const resolved = applyTheme(document, preference, theme.matches);
  if (themeToggle) {
    themeToggle.setAttribute('aria-checked', String(resolved === 'dark'));
    themeToggle.title = `Switch to ${resolved === 'dark' ? 'light' : 'dark'} theme`;
  }
  if (persist) { try { window.localStorage.setItem(themeStorageKey, preference); } catch { /* The current page still changes when storage is unavailable. */ } }
  if (previous !== resolved) window.dispatchEvent(new Event('insonic-themechange'));
}
if (themeToggle) {
  themeToggle.hidden = false;
  themeToggle.addEventListener('click', () => updateTheme(document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark', true));
}
theme.addEventListener('change', () => { if (preference === 'system') updateTheme('system'); });
window.addEventListener('storage', event => {
  if (event.key !== themeStorageKey && event.key !== null) return;
  let next = 'system';
  try { next = readThemePreference(window.localStorage); } catch { /* Default to the system preference. */ }
  updateTheme(next);
});

const previewTabs = [...document.querySelectorAll('[data-preview-tab]')];
function selectPreview(tab, focus = false) {
  for (const item of previewTabs) { item.setAttribute('aria-selected', String(item === tab)); item.tabIndex = item === tab ? 0 : -1; }
  for (const panel of document.querySelectorAll('[data-preview-panel]')) {
    panel.hidden = panel.dataset.previewPanel !== tab.dataset.previewTab;
    panel.inert = panel.hidden;
  }
  if (focus) tab.focus();
}
for (const [index, tab] of previewTabs.entries()) {
  tab.addEventListener('click', () => selectPreview(tab));
  tab.addEventListener('keydown', event => {
    const destination = event.key === 'ArrowRight' ? (index + 1) % previewTabs.length : event.key === 'ArrowLeft' ? (index + previewTabs.length - 1) % previewTabs.length : event.key === 'Home' ? 0 : event.key === 'End' ? previewTabs.length - 1 : null;
    if (destination === null) return;
    event.preventDefault();
    selectPreview(previewTabs[destination], true);
  });
}

// Reconcile an OS change between the blocking initializer and this deferred script.
updateTheme(preference);

// Native details remain usable without scripting. Each viewport mode remembers
// the reader's election; moving to a narrow reading layout starts collapsed.
for (const disclosure of document.querySelectorAll('details[data-responsive-disclosure]')) {
  const media = window.matchMedia(`(min-width: ${disclosure.dataset.responsiveDisclosure}px)`);
  const states = { wide: true, narrow: false };
  let mode = media.matches ? 'wide' : 'narrow';
  disclosure.open = states[mode];
  disclosure.addEventListener('toggle', () => { states[mode] = disclosure.open; });
  media.addEventListener('change', () => {
    states[mode] = disclosure.open;
    mode = media.matches ? 'wide' : 'narrow';
    if (!states[mode] && disclosure.contains(document.activeElement)) disclosure.querySelector('summary').focus();
    disclosure.open = states[mode];
  });
}

const outline = document.querySelector('.table-of-contents');
if (outline) {
  const sectionLabel = outline.querySelector('[data-current-heading]');
  const sections = [...outline.querySelectorAll('nav a[href^="#"]')].flatMap(link => {
    const heading = document.getElementById(link.getAttribute('href').slice(1));
    return heading ? [{ heading, link }] : [];
  });
  if (sections.length > 0) {
    let currentSection = null;
    let fragmentSection = null;
    let scrollFrame = null;

    function selectSection(section) {
      if (section === currentSection) return;
      currentSection?.link.removeAttribute('aria-current');
      section.link.setAttribute('aria-current', 'location');
      sectionLabel.textContent = section.link.textContent;
      currentSection = section;
      if (section.link.offsetHeight > 0 && outline.scrollHeight > outline.clientHeight) {
        const rail = outline.getBoundingClientRect();
        const item = section.link.getBoundingClientRect();
        if (item.top < rail.top) outline.scrollTop += item.top - rail.top;
        if (item.bottom > rail.bottom) outline.scrollTop += item.bottom - rail.bottom;
      }
    }

    function sectionAtReadingLine() {
      const root = document.scrollingElement;
      const padding = Number.parseFloat(getComputedStyle(root).scrollPaddingTop) || 0;
      const margin = Number.parseFloat(getComputedStyle(sections[0].heading).scrollMarginTop) || 0;
      const readingLine = padding + margin + 1;
      const bottom = Math.max(0, root.scrollHeight - window.innerHeight);
      if (fragmentSection) {
        const target = fragmentSection.heading.getBoundingClientRect().top + root.scrollTop - padding - margin;
        const destination = Math.max(0, Math.min(bottom, target));
        if (Math.abs(root.scrollTop - destination) <= 1) return fragmentSection;
        fragmentSection = null;
      }
      if (bottom > 0 && root.scrollTop >= bottom - 1) return sections.at(-1);
      let selected = sections[0];
      for (const section of sections) {
        if (section.heading.getBoundingClientRect().top > readingLine) break;
        selected = section;
      }
      return selected;
    }

    function readLocation() {
      if (scrollFrame !== null) {
        cancelAnimationFrame(scrollFrame);
        scrollFrame = null;
      }
      let fragment = '';
      try { fragment = decodeURIComponent(location.hash.slice(1)); } catch { /* Invalid fragments have no heading. */ }
      fragmentSection = sections.find(section => section.heading.id === fragment) ?? null;
      selectSection(fragmentSection ?? sectionAtReadingLine());
    }

    function scheduleReadingLine() {
      if (scrollFrame !== null) return;
      scrollFrame = requestAnimationFrame(() => {
        scrollFrame = null;
        selectSection(sectionAtReadingLine());
      });
    }

    readLocation();
    window.addEventListener('scroll', scheduleReadingLine, { passive: true });
    window.addEventListener('resize', scheduleReadingLine);
    window.addEventListener('hashchange', readLocation);
    window.addEventListener('pageshow', event => {
      if (event.persisted) scheduleReadingLine();
      else readLocation();
    });
  }
}
