// SPDX-License-Identifier: Apache-2.0
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import MarkdownIt from 'markdown-it';
import taskLists from 'markdown-it-task-lists';
import { highlightSource } from './highlight.mjs';
import { loadSchemaCatalog, renderSchemaReference } from '../../scripts/schema-catalog.mjs';
import { documentationTarget, publicationManifest, publicationDocument } from './release-status.mjs';

export { getLatestEntry, latestPath, latestReferencePath, latestTopicSlugs, latestReferenceSlugs } from './docs-routes.mjs';

export const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../..');
export const docsRoot = path.join(root, 'docs');

export function getManifest() {
  const manifest = JSON.parse(fs.readFileSync(path.join(docsRoot, 'versions.json'), 'utf8'));
  if (!manifest.versions?.length || !manifest.versions.some((entry) => entry.version === manifest.latest)) throw new Error('docs/versions.json must identify an existing latest version.');
  const seen = new Set();
  for (const entry of manifest.versions) {
    if (!/^(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)\.(?:0|[1-9]\d*)(?:-[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?(?:\+[0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*)?$/.test(entry.version) || seen.has(entry.version)) throw new Error(`Invalid or duplicate documentation version: ${entry.version}`);
    seen.add(entry.version);
    if (!['specification', 'candidate', 'released'].includes(entry.status)) throw new Error(`Invalid documentation status: ${entry.status}`);
    if (!entry.pages?.length) throw new Error(`Documentation v${entry.version} has no pages.`);
    const slugs = new Set();
    for (const page of entry.pages) {
      if (!/^[a-z0-9]+(?:-[a-z0-9]+)*$/.test(page.slug) || slugs.has(page.slug) || !page.title) throw new Error(`Invalid page in documentation v${entry.version}: ${page.slug}`);
      slugs.add(page.slug);
    }
  }
  return publicationManifest(manifest, documentationTarget());
}

export function versionPath(version, slug) {
  return `/docs/v${version}/${slug}/`;
}

export function referencePath(version, slug) {
  return `/docs/v${version}/references/${slug}/`;
}

const topicGroups = [
  ['Get started', ['index', 'windows-installation', 'desktop', 'setup', 'cli']],
  ['Build a library', ['ingestion', 'media', 'storage', 'processing-setup', 'pipelines', 'subtitles', 'models']],
  ['Find and verify', ['speakers', 'voice-models', 'graph', 'answers']],
  ['Technical reference', ['product', 'architecture', 'technology', 'schema', 'contracts', 'security', 'secrets', 'glossary']],
  ['Project and releases', ['development', 'releases', 'roadmap', 'changelog']],
];

export function groupDocumentationPages(pages) {
  const unassigned = new Map(pages.map(page => [page.slug, page]));
  const groups = topicGroups.map(([title, slugs]) => ({
    title,
    pages: slugs.flatMap(slug => {
      const page = unassigned.get(slug);
      unassigned.delete(slug);
      return page ? [page] : [];
    }),
  }));
  if (unassigned.size > 0) groups.push({ title: 'Other topics', pages: [...unassigned.values()] });
  return groups.filter(group => group.pages.length > 0);
}

const referenceSnapshots = new Map();

function readRepositoryReferences(entry) {
  // A production export reads each immutable version once. Dev renders pick up file edits.
  const production = process.env.NODE_ENV === 'production';
  if (production && referenceSnapshots.has(entry.version)) return referenceSnapshots.get(entry.version);
  const paths = new Set();
  const slugs = new Set();
  const references = [];
  const parser = new MarkdownIt();
  for (const page of entry.pages) {
    if (page.slug === 'changelog') continue;
    const source = fs.readFileSync(path.join(docsRoot, `v${entry.version}`, `${page.slug}.md`), 'utf8');
    const tokens = parser.parse(source, {});
    for (const token of tokens) for (const child of token.children || []) {
      if (child.type !== 'link_open') continue;
      const href = child.attrGet('href');
      if (!href?.startsWith('../')) continue;
      const repositoryPath = path.posix.normalize(`docs/v${entry.version}/${href.split('#')[0]}`);
      if (repositoryPath.startsWith('../')) throw new Error(`Documentation link leaves the repository: ${href}`);
      paths.add(repositoryPath);
    }
  }
  for (const repositoryPath of paths) {
    const snapshot = path.join(docsRoot, `v${entry.version}`, 'references', repositoryPath);
    const frozen = fs.existsSync(snapshot);
    if (entry.status !== 'specification' && !frozen) throw new Error(`Release documentation must freeze its reference: ${snapshot}`);
    const slug = repositoryPath.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '');
    if (slugs.has(slug)) throw new Error(`Duplicate repository reference route: ${repositoryPath}`);
    slugs.add(slug);
    const filename = frozen ? snapshot : path.join(root, repositoryPath);
    references.push({ repositoryPath, slug, source: fs.readFileSync(filename, 'utf8') });
  }
  if (production) referenceSnapshots.set(entry.version, references);
  return references;
}

export function getRepositoryReferences(selectedEntry) {
  const entries = selectedEntry ? [selectedEntry] : getManifest().versions;
  return entries.flatMap(entry => readRepositoryReferences(entry).map(reference => ({ ...reference, entry })));
}

export function readDocument(version, slug) {
  const entry = getManifest().versions.find((item) => `v${item.version}` === version);
  const page = entry?.pages.find((item) => item.slug === slug);
  if (!page) return null;
  let source = fs.readFileSync(path.join(docsRoot, `v${entry.version}`, `${slug}.md`), 'utf8');
  if (slug === 'contracts') source = source.replace('<!-- schema-reference -->', renderSchemaReference(loadSchemaCatalog(entry.version)));
  if (slug === 'changelog') {
    const changelog = entry.status === 'specification' ? path.join(root, 'CHANGELOG.md') : path.join(docsRoot, `v${entry.version}`, 'references/CHANGELOG.md');
    if (!fs.existsSync(changelog)) throw new Error(`Release documentation must freeze its changelog: ${changelog}`);
    source = fs.readFileSync(changelog, 'utf8');
  }
  source = publicationDocument(source, entry, slug);
  return { entry, page, source };
}

export function renderDocument(source, entry, repositoryPath) {
  const headings = [];
  let currentSection = null;
  let references;
  const identifiers = new Map();
  const md = new MarkdownIt({
    html: false,
    linkify: true,
    typographer: false,
    highlight(code, language) {
      return highlightSource(code, language) ?? md.utils.escapeHtml(code);
    },
  }).use(taskLists);
  const tableOpen = md.renderer.rules.table_open || ((tokens, index, options, environment, renderer) => renderer.renderToken(tokens, index, options));
  const tableClose = md.renderer.rules.table_close || ((tokens, index, options, environment, renderer) => renderer.renderToken(tokens, index, options));
  md.renderer.rules.table_open = (...args) => '<div class="table-scroll" role="region" aria-label="Scrollable table" tabindex="0">' + tableOpen(...args);
  md.renderer.rules.table_close = (...args) => tableClose(...args) + '</div>\n';
  md.renderer.rules.th_open = (tokens, index, options, environment, renderer) => {
    tokens[index].attrSet('scope', 'col');
    return renderer.renderToken(tokens, index, options);
  };
  const defaultCodeBlock = md.renderer.rules.code_block;
  md.renderer.rules.code_block = (...args) => defaultCodeBlock(...args).replace('<pre>', '<pre tabindex="0" aria-label="Code example">');
  const defaultFence = md.renderer.rules.fence;
  md.renderer.rules.fence = (tokens, index, options, environment, renderer) => {
    const token = tokens[index];
    if (token.info.trim() !== 'mermaid') return defaultFence(tokens, index, options, environment, renderer).replace('<pre>', '<pre tabindex="0" aria-label="Code example">');
    return `<figure class="diagram" role="group" tabindex="0" aria-label="System diagram and source"><div class="mermaid" role="img" aria-label="System diagram">${md.utils.escapeHtml(token.content)}</div><details><summary>Diagram source</summary><pre tabindex="0" aria-label="Diagram source"><code>${md.utils.escapeHtml(token.content)}</code></pre></details></figure>`;
  };
  md.core.ruler.push('documentation-links-and-headings', (state) => {
    for (let index = 0; index < state.tokens.length; index += 1) {
      const token = state.tokens[index];
      if (token.type === 'heading_open') {
        const title = state.tokens[index + 1].content;
        const base = title.toLowerCase().replace(/[^\p{L}\p{N}\s-]/gu, '').trim().replace(/\s+/g, '-') || 'section';
        const count = identifiers.get(base) || 0;
        identifiers.set(base, count + 1);
        const id = count ? `${base}-${count}` : base;
        token.attrSet('id', id);
        if (token.tag === 'h1') currentSection = null;
        if (token.tag === 'h2') {
          currentSection = { id, title, children: [] };
          headings.push(currentSection);
        }
        if (token.tag === 'h3') {
          const items = currentSection ? currentSection.children : headings;
          items.push({ id, title, children: [] });
        }
        if (token.tag === 'h2' || token.tag === 'h3') token.attrSet('tabindex', '-1');
      }
      for (const child of token.children || []) {
        if (child.type === 'image') {
          const src = child.attrGet('src');
          const match = src?.match(/^\.\.\/screenshots\/(v[0-9]+\.[0-9]+\.[0-9]+)\/([a-z0-9-]+\.png)$/);
          if (!match || match[1] !== `v${entry.version}`) throw new Error(`Documentation image must use its bounded versioned screenshot path: ${src}`);
          if (!child.content.trim()) throw new Error('Documentation screenshot requires meaningful alternative text.');
          child.attrSet('src', `/screenshots/${match[1]}/${match[2]}`);
          continue;
        }
        if (child.type !== 'link_open') continue;
        const href = child.attrGet('href');
        if (!href || /^(?:[a-z]+:|\/\/|#)/i.test(href)) continue;
        const match = !repositoryPath && href.match(/^\.?\/?([^/#?]+)\.md(#.*)?$/);
        if (match) {
          if (!entry.pages.some((page) => page.slug === match[1])) throw new Error(`Unlisted documentation link: ${href}`);
          child.attrSet('href', `${versionPath(entry.version, match[1])}${match[2] || ''}`);
        } else if (href.startsWith('../') || repositoryPath) {
          const [pathname, fragment = ''] = href.split('#');
          const targetPath = path.posix.normalize(path.posix.join(repositoryPath ? path.posix.dirname(repositoryPath) : `docs/v${entry.version}`, pathname));
          if (targetPath.startsWith('../')) throw new Error(`Documentation link leaves the repository: ${href}`);
          references ??= getRepositoryReferences(entry);
          const targetReference = references.find((item) => item.repositoryPath === targetPath);
          if (targetReference) {
            child.attrSet('href', `${referencePath(entry.version, targetReference.slug)}${fragment ? `#${fragment}` : ''}`);
            continue;
          }
          const docsLink = targetPath.match(/^docs\/v([^/]+)\/([^/]+)\.md$/);
          if (docsLink && getManifest().versions.some((version) => version.version === docsLink[1] && version.pages.some((page) => page.slug === docsLink[2]))) {
            child.attrSet('href', `${versionPath(docsLink[1], docsLink[2])}${fragment ? `#${fragment}` : ''}`);
            continue;
          }
          const reference = entry.status === 'specification' ? 'main' : `v${entry.version}`;
          child.attrSet('href', `https://github.com/shruggietech/insonic/blob/${reference}/${targetPath}${fragment ? `#${fragment}` : ''}`);
        }
      }
    }
  });
  return { html: md.render(source.replace(/^---\r?\n[\s\S]*?\r?\n---\r?\n/, '')), headings };
}
