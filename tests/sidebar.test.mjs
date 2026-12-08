import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { bundle } from './render.mjs';
import { PAGES } from '../src/shell/pages.mjs';

// The rows of the menu at the side (src/shell/Sidebar.jsx): one line each, the full title on hover, and the System's
// own menu between the project's group and the knowledge.
const css = readFileSync(new URL('../src/shell/shell.css', import.meta.url), 'utf8');
const pl = JSON.parse(readFileSync(new URL('../locales/pl.json', import.meta.url), 'utf8'));
const rule = (selector) => {
  const at = css.indexOf(selector + ' {');
  return at < 0 ? '' : css.slice(at, css.indexOf('}', at));
};

test('a row of the side menu stays on one line and carries its full title', async () => {
  const { html } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import Sidebar from './src/shell/Sidebar.jsx';
export const html = (props) => renderToStaticMarkup(React.createElement(Sidebar, props));
`);
  const markup = html({ page: 'board', projectName: 'Orders', showTriage: true, counts: { 'atlas-wiki': 128, board: 12 },
    onNavigate() {} });
  const rows = [...markup.matchAll(/<button title="([^"]*)" aria-label="([^"]*)"[^>]*class="nav[^"]*"><svg[\s\S]*?<\/svg><span>([^<]*)<\/span>(?:<b>(\d+)<\/b>)?/g)];
  // The System's page has no row of its own: its menu (SystemNav) comes in ready-made, and stands for it.
  assert.equal(rows.length, PAGES.filter((page) => page.group !== 'system').length, 'every page has its row');
  for (const [, title, label, text, count] of rows) {
    assert.equal(title, text, 'the full title on hover');
    // The label replaces the row's content for a screen reader, so it says the count too.
    assert.equal(label, count ? text + ': ' + count : text);
  }
  assert.deepEqual(rows.filter((row) => row[4]).map((row) => row[2]), ['Tasks: 12', 'Repository docs: 128']);
  assert.equal(pl['{page}: {count}'], '{page}: {count}');
  const label = rule('.sidebar .nav > span');
  for (const part of ['min-width: 0', 'overflow: hidden', 'text-overflow: ellipsis', 'white-space: nowrap']) {
    assert.ok(label.includes(part), part);
  }
  assert.ok(rule('.sidebar .nav > b').includes('flex: none'), 'the count keeps its width');
  // The Polish title fits the menu; the English one stays.
  assert.equal(pl['Repository docs'], 'Dokumentacja');
});

test('the group of the project carries the project\'s full name, which its line may cut', async () => {
  const { html } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import Sidebar from './src/shell/Sidebar.jsx';
export const html = (props) => renderToStaticMarkup(React.createElement(Sidebar, props));
`);
  const name = 'Payments and the refunds of the marketplace in every country';
  const markup = html({ page: 'board', projectName: name, counts: {}, onNavigate() {} });
  const groups = [...markup.matchAll(/<button type="button" class="sh-side-group"([^>]*)>[\s\S]*?<span>([^<]*)<\/span><\/button>/g)]
    .map(([, attributes, text]) => [text, attributes.match(/title="([^"]*)"/)?.[1] ?? null]);
  assert.deepEqual(groups, [['Workspace', null], [name, name], ['Knowledge', null]]);
  // The line cuts the name with an ellipsis.
  const label = rule('.sh-side-group span');
  for (const part of ['overflow: hidden', 'text-overflow: ellipsis', 'white-space: nowrap']) assert.ok(label.includes(part), part);
});

test('a memory note saved in a knowledge card refreshes the count of Memory in the menu at once', () => {
  // The card of a task or a map element (src/knowledge/KnowledgeCard.jsx) asks, App reads its notes again; the memory
  // page does so already after every change (onChanged).
  const card = readFileSync(new URL('../src/knowledge/KnowledgeCard.jsx', import.meta.url), 'utf8');
  const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
  assert.match(card, /await createNote\(projectId, values\);\n\s+memoryNoteSaved\.send\(\);/);
  assert.match(app, /memoryNoteSaved\.receive\(\(\) => \{/);
  assert.match(app, /onChanged=\{\(\) => refreshAtlas\(pid\)\}/);
  assert.match(app, /'atlas-memory': atlasMemories\.length/);
});

test('the breadcrumb names the workspace with the side menu\'s word', () => {
  const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
  const crumb = app.slice(app.indexOf('<nav className="crumb"'), app.indexOf('<h1 className="crumb-page"'));
  assert.match(crumb, /\{t\('Workspace'\)\}/);
  assert.doesNotMatch(app, /t\('Workshop'\)/);
  assert.equal(pl.Workshop, undefined, 'the old word left the catalog');
  assert.equal(pl.Workspace, 'Pracownia');
});

test('the System\'s menu comes right after the project\'s group and before the knowledge', async () => {
  const { html } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import Sidebar from './src/shell/Sidebar.jsx';
export const html = (props) => renderToStaticMarkup(React.createElement(Sidebar, {
  ...props, systemNav: React.createElement('section', { className: 'navgroup sys-navgroup' }, 'SYSTEM'),
}));
`);
  const markup = html({ page: 'system', projectName: 'Orders', counts: {}, onNavigate() {} });
  const project = markup.indexOf('id="sidebar-group-project"');
  const system = markup.indexOf('sys-navgroup');
  const knowledge = markup.indexOf('aria-controls="sidebar-group-knowledge"');
  assert.ok(project > 0 && project < system && system < knowledge, 'project, System, knowledge');
  // Folding the project's group leaves the System's menu out of the fold.
  assert.ok(markup.indexOf('</div></div>', project) < system);
});
