// SPDX-License-Identifier: Apache-2.0
import { getManifest, getRepositoryReferences, groupDocumentationPages, latestPath, referencePath, versionPath } from '../../lib/docs.mjs';
import DocumentationActions from './DocumentationActions.jsx';

export default function DocumentationFrame({ entry, slug, headings = [], previous, next, children, reference = null }) {
  const current = getManifest().latest === entry.version;
  const navigation = groupDocumentationPages(entry.pages).map(({ title, pages }) => ({
    title,
    links: pages.map(page => ({
      href: versionPath(entry.version, page.slug),
      label: page.title,
      active: !reference && page.slug === slug,
    })),
  }));
  const references = getRepositoryReferences(entry);
  if (references.length > 0) {
    navigation.push({
      title: 'Repository references',
      links: references.map(item => ({
        href: referencePath(entry.version, item.slug),
        label: item.repositoryPath,
        active: reference?.slug === item.slug,
      })),
    });
  }
  return (
    <div className="docs-layout">
      <aside className="docs-sidebar">
        <details className="navigation-disclosure" data-responsive-disclosure="960">
          <summary>Documentation</summary>
          <nav aria-label={`Documentation topics v${entry.version}`}>
            <p className="version-label">v{entry.version} · {entry.status}</p>
            <ul className="docs-topic-groups">
              {navigation.map(group => <li key={group.title}>
                <p className="docs-topic-label">{group.title}</p>
                <ul aria-label={group.title}>{group.links.map(item => <li key={item.href}>
                  <a href={item.href} aria-current={item.active ? 'page' : undefined}>{item.label}</a>
                </li>)}</ul>
              </li>)}
            </ul>
          </nav>
        </details>
      </aside>
      {headings.length > 0 && <aside className="table-of-contents">
        <details className="navigation-disclosure" data-responsive-disclosure="1200">
          <summary>On this page<span className="toc-current" data-current-heading /></summary>
          <nav aria-label="On this page">
            <ul>{headings.map(heading => <li key={heading.id}>
              <a href={`#${heading.id}`}>{heading.title}</a>
              {heading.children.length > 0 && <ul>{heading.children.map(child => <li key={child.id}>
                <a href={`#${child.id}`}>{child.title}</a>
              </li>)}</ul>}
            </li>)}</ul>
          </nav>
        </details>
      </aside>}
      <main id="main" className="docs-main" tabIndex={-1}>
        <div className="docs-version-context">
          <p>{reference ? 'Reference' : 'insonic'} · v{entry.version} · {entry.status}{current ? ' · Current documentation' : ''}</p>
          <a href="/docs/versions/">All versions</a>
          {!current && <a href={latestPath()}>Current documentation</a>}
        </div>
        {!reference && <DocumentationActions entry={entry} slug={slug} current={current} />}
        {children}
        {(previous || next) && <nav className="page-navigation" aria-label="Previous and next page">
          {previous ? <a href={versionPath(entry.version, previous.slug)} rel="prev"><span>Previous</span>{previous.title}</a> : <span />}
          {next && <a href={versionPath(entry.version, next.slug)} rel="next"><span>Next</span>{next.title}</a>}
        </nav>}
      </main>
    </div>
  );
}
