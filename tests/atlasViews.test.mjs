import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { translator } from '../src/i18n.mjs';
import { fragmentHeading, headingSlug } from '../src/knowledge/pages.mjs';
import { bundle } from './render.mjs';

// The Atlas views (src/atlas/) style through their own stylesheet, src/atlas/atlasViews.css: an inline style is left
// only for a value computed while rendering (the depth of a tree row, the colour of a node's kind). MermaidViewer.jsx
// and FileIcon.jsx are another task's.
const VIEWS = ['AtlasViews', 'WikiView', 'CodeTreeView', 'CodeSliceDrawer', 'HtmlArtifactViewer', 'ReactFlowViewer'];
// A value written out in the code: a number or a quoted string.
const LITERAL = /^(-?\d+(\.\d+)?|'[^']*'|"[^"]*")$/;

test('the Atlas views keep no inline style whose every value is written out', () => {
  const found = [];
  for (const name of VIEWS) {
    const source = readFileSync(new URL(`../src/atlas/${name}.jsx`, import.meta.url), 'utf8');
    for (const match of source.matchAll(/\bstyle(?:=\{\{|\s*:\s*\{)([^{}]*)\}/g)) {
      const values = match[1].split(',').map((entry) => entry.trim()).filter(Boolean)
        .map((entry) => (entry.includes(':') ? entry.slice(entry.indexOf(':') + 1).trim() : entry));
      if (values.length && values.every((value) => LITERAL.test(value))) {
        const line = source.slice(0, match.index).split('\n').length;
        found.push(`src/atlas/${name}.jsx:${line}: ${match[0]}`);
      }
    }
  }
  assert.deepEqual(found, []);
});

test('the badge of drifted code anchors speaks the catalog, not the data’s key', async () => {
  const { React, renderToStaticMarkup, ElementCodeAnchors } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ElementCodeAnchors } from './src/atlas/AtlasViews.jsx';
export { React, renderToStaticMarkup, ElementCodeAnchors };
`);
  const html = renderToStaticMarkup(React.createElement(ElementCodeAnchors, {
    projectId: 'p1',
    targetId: 'n1',
    anchors: [
      { id: 'a1', targetId: 'n1', path: 'internal/a.go', drift: { status: 'drifted' } },
      { id: 'a2', targetId: 'n1', path: 'internal/b.go', drift: { status: 'ok' } },
    ],
  }));
  assert.match(html, /<span class="at-badge warn small">Code drift \(1\)<\/span>/);
  assert.doesNotMatch(html, /code_drift/);
  // In Polish with the catalog's own word for it, as in "Drift (zmieniony kod)".
  assert.equal(translator('pl').t('Code drift ({count})', { count: 2 }), 'Drift kodu (2)');
});

const atlasSource = (name) => readFileSync(new URL(`../src/atlas/${name}`, import.meta.url), 'utf8');

test('the code drawer is a modal dialog: Escape closes it, the shell keeps quiet, the focus goes in and comes back', async () => {
  const { React, renderToStaticMarkup, CodeSliceDrawer } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import CodeSliceDrawer from './src/atlas/CodeSliceDrawer.jsx';
export { React, renderToStaticMarkup, CodeSliceDrawer };
`);
  const html = renderToStaticMarkup(React.createElement(CodeSliceDrawer, {
    projectId: 'orders', codeRef: { path: 'internal/pay/retry.go', startLine: 12, symbol: 'Retry' }, onClose: () => {},
  }));
  assert.match(html, /<div class="at-drawer" role="dialog" aria-modal="true" aria-label="internal\/pay\/retry.go" data-shell-dialog="code">/);
  const drawer = atlasSource('CodeSliceDrawer.jsx');
  assert.match(drawer, /useEscape\(Boolean\(codeRef\), onClose, 'code'\);/);
  assert.match(drawer, /closeButton\.current\?\.focus\(\);/);
  assert.match(drawer, /return \(\) => giveFocusBack\(opener\);/);
  // It closes with a move to another page or project, so it never stays over a page it does not belong to.
  const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
  assert.match(app, /useEffect\(\(\) => setAtlasCodeRef\(null\), \[page, pid\]\);/);
});

test('the repository docs call themselves so, apart from the Wiki page', () => {
  for (const name of ['WikiView.jsx', 'ReactFlowViewer.jsx']) {
    const texts = [...atlasSource(name).matchAll(/\bt\('([^']*)'/g)].map(([, text]) => text);
    assert.deepEqual(texts.filter((text) => /\bwiki\b/i.test(text)), [], name);
  }
  const pl = translator('pl');
  assert.equal(pl.t('Repository docs'), 'Dokumentacja');
  assert.equal(pl.t('Search the repository docs…'), 'Szukaj w dokumentacji…');
  assert.equal(pl.t('Open the document in the repository docs'), 'Otwórz dokument w dokumentacji');
});

test('a link to a heading with a malformed fragment finds the heading as written, and the view stays', () => {
  assert.equal(fragmentHeading('50%off'), headingSlug('50%off'));
  assert.equal(fragmentHeading('Caf%C3%A9%20au%20lait'), 'café-au-lait');
  assert.equal(fragmentHeading(''), 'section');
  const view = atlasSource('WikiView.jsx');
  assert.doesNotMatch(view, /decodeURIComponent/);
  assert.match(view, /scrollToHeading\(pendingAnchor\)/);
});

test('a symbol of the code outline is a button: the keyboard reaches it and jumps to its line', () => {
  const tree = atlasSource('CodeTreeView.jsx');
  const row = tree.slice(tree.indexOf('className={`at-tree-item at-symbol'), tree.indexOf('title={t(\'Find the uses of {symbol}\''));
  assert.match(row, /<button\s+type="button"\s+className="at-symbol-jump"\s+onClick=\{\(\) => \{/);
  assert.doesNotMatch(row.slice(0, row.indexOf('<button')), /onClick/, 'the row itself takes no click of its own');
});

test('an artifact link to a slug the project does not have says so over the list', () => {
  const views = atlasSource('AtlasViews.jsx');
  assert.match(views, /t\('No artifact \{slug\} in this project\.', \{ slug: missing \}\)/);
  assert.equal(translator('pl').t('No artifact {slug} in this project.', { slug: 'flow' }), 'Ten projekt nie ma artefaktu flow.');
});

test('the old memory calls of the Atlas API are gone: the Memory page has its own', () => {
  assert.doesNotMatch(atlasSource('api.js'), /saveMemory|deleteMemory/);
});

test('the field that narrows the code search names a folder or a scope in Polish', () => {
  const pl = translator('pl');
  assert.equal(pl.t('Folder / focus (e.g. internal/)'), 'Katalog lub zakres (np. internal/)');
  assert.equal(pl.t('Folder or focus'), 'Katalog lub zakres');
});
