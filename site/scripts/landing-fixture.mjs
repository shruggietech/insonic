// SPDX-License-Identifier: Apache-2.0
// Maintainer-only rendering of trusted repository JSX; never part of the export.
import { mkdir, mkdtemp, rm } from 'node:fs/promises';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { root } from '../lib/docs.mjs';
import { relativeTarget } from './postbuild.mjs';
import { getBrandMessaging } from '../lib/brand.mjs';

async function componentRenderer(name) {
  const cache = path.join(root, 'site/node_modules/.cache');
  await mkdir(cache, { recursive: true });
  const fixture = await mkdtemp(path.join(cache, 'insonic-landing-'));
  const filename = path.join(fixture, 'component.mjs');
  try {
    await build({ entryPoints: [path.join(root, 'site/app/components', name + '.jsx')], outfile: filename,
      bundle: true, platform: 'node', format: 'esm', packages: 'external', jsx: 'automatic', logLevel: 'silent' });
    const { default: Component } = await import(pathToFileURL(filename));
    return props => renderToStaticMarkup(createElement(Component, props));
  } finally {
    if (path.dirname(fixture) !== cache || !path.basename(fixture).startsWith('insonic-landing-')) throw new Error('Unexpected owned landing render path.');
    await rm(fixture, { recursive: true, force: true });
  }
}

export async function landingRenderer() {
  const render = await componentRenderer('LandingPage');
  const brand = getBrandMessaging();
  return latest => render({ latest, brand });
}

export function documentationActionsRenderer() {
  return componentRenderer('DocumentationActions');
}

export function replaceLanding(html, rendered) {
  const matches = html.match(/<main\b[^>]*data-public-landing="true"[\s\S]*?<\/main>/g) || [];
  if (matches.length !== 1 || !rendered.startsWith('<main ') || !rendered.endsWith('</main>')) throw new Error('Expected one real public landing frame.');
  // Apply the same portable URL rewrite as the actual static export.
  const out = path.join(root, 'site/out');
  const portable = rendered.replace(/\b(href|src|srcSet|srcset)="(\/[^" ]*)"/g,
    (_, attribute, value) => attribute + '="' + relativeTarget(path.join(out, 'index.html'), value, out) + '"');
  return html.replace(matches[0], () => portable);
}
