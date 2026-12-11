import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { bundle, quiet } from './render.mjs';

// The Triage page, the Tasks section of a project's settings and the inbox's new tasks in Triage, rendered to HTML
// on the server side of React: what each shows, with no native select and nothing printed on the way.
const load = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import TriagePage from './src/tasks/TriagePage.jsx';
import ProjectSettings from './src/ProjectSettings.jsx';
import InboxPage from './src/InboxPage.jsx';
export { React, renderToStaticMarkup, TriagePage, ProjectSettings, InboxPage };
`);

const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
];
const noop = () => {};
const text = (html) => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ');

// Every warning React prints while rendering is a finding.
function renderer(renderToStaticMarkup) {
  const printed = [];
  const render = (node) => {
    const { warn, error } = console;
    console.warn = (...args) => printed.push(args.join(' '));
    console.error = (...args) => printed.push(args.join(' '));
    try {
      return quiet(() => renderToStaticMarkup(node));
    } finally {
      console.warn = warn;
      console.error = error;
    }
  };
  return { render, printed };
}

const project = (overrides = {}) => ({
  id: 'orders',
  name: 'Orders',
  revision: 1,
  nodes: [{ id: 'n1', label: 'Checkout' }],
  edges: [],
  questions: [],
  trash: [],
  board: { triage: true },
  tasks: [
    { id: 'ORD-2', label: 'Newer idea', status: 'triage', created_by: 'Codex', updated_at: '2026-12-02T09:00:00Z' },
    {
      id: 'ORD-1', label: 'Old idea', status: 'triage', created_by: 'Codex', updated_at: '2026-12-01T09:00:00Z',
      description: 'Make the checkout fast', criteria: 'It answers in 200 ms', anchors: ['n1'], parent: 'ORD-3',
    },
    { id: 'ORD-3', label: 'Planned work', status: 'todo', updated_at: '2026-11-30T09:00:00Z' },
  ],
  history: [
    { event: 'task_created', task_id: 'ORD-3', actor: 'Alex', time: '2026-11-30T09:00:00Z' },
    { event: 'task_created', task_id: 'ORD-1', actor: 'Codex', time: '2026-12-01T09:00:00Z' },
    { event: 'task_created', task_id: 'ORD-2', actor: 'Codex', time: '2026-12-02T09:00:00Z' },
  ],
  ...overrides,
});

test('Triage lists the waiting tasks oldest first and shows the selected one with its three decisions', async () => {
  const { React, renderToStaticMarkup, TriagePage } = await load();
  const { render, printed } = renderer(renderToStaticMarkup);
  const h = React.createElement;
  const props = { members, busy: false, request: noop, openTask: noop, openElement: noop, openPage: noop, params: {} };

  const html = render(h(TriagePage, { ...props, project: project() }));
  const rows = [...html.matchAll(/class="tk-row([^"]*)" data-task-id="([^"]+)"/g)].map(([, cls, id]) => [id, cls.trim()]);
  assert.deepEqual(rows, [['ORD-1', 'focused'], ['ORD-2', '']], 'the oldest first, the first selected, no other status');
  assert.match(html, /<h3 class="tr-detail-title">Old idea<\/h3>/);
  const shown = text(html);
  for (const part of ['2 tasks wait', 'Filed by Codex', 'Make the checkout fast', 'It answers in 200 ms', 'Checkout',
    'Planned work', 'Accept', 'Mark as duplicate', 'Decline', 'Open the task']) {
    assert.ok(shown.includes(part), part);
  }
  for (const key of ['1', '2', '3']) assert.ok(html.includes('aria-keyshortcuts="' + key + '"'), 'key ' + key);
  assert.equal((html.match(/class="tr-row-meta"/g) || []).length, 2, 'every row names its creator and its age');
  assert.ok(!html.includes('<select'), 'no native select');

  const off = text(render(h(TriagePage, { ...props, project: project({ tasks: [], board: {} }) })));
  assert.ok(off.includes('Triage is off'));
  assert.ok(off.includes('New tasks from agents wait in Triage'), 'names the option that turns it on');
  assert.ok(off.includes('Project settings'), 'the way to the settings');
  const empty = render(h(TriagePage, { ...props, project: project({ tasks: [] }) }));
  const on = text(empty);
  assert.ok(on.includes('Nothing waits for a decision'));
  // The empty state takes the focus after the last decision, so it can hold it, named by its title.
  assert.match(empty, /<div class="tr-empty" tabindex="-1" role="group" aria-label="Nothing waits for a decision">/);
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});

test('a focused Triage row is outlined whole, the creator and the age included', () => {
  const css = readFileSync(new URL('../src/tasks/triage.css', import.meta.url), 'utf8');
  const at = css.indexOf('.tr-list .tk-row:has(.tk-open:focus-visible) {');
  assert.ok(at >= 0, 'a rule for the row that holds the focused button');
  assert.match(css.slice(at, css.indexOf('}', at)), /outline: 2px solid var\(--accent\);/);
  assert.match(css, /\.tr-list \.tk-open:focus-visible \{\s*outline: none;/, 'the button in it draws no ring of its own');
});

test('the split Accept button squares its inner corners through the theme\'s radius, with no important rule of its own', () => {
  const css = readFileSync(new URL('../src/tasks/triage.css', import.meta.url), 'utf8');
  assert.ok(!css.includes('!important'), 'triage.css has no important rule');
  assert.match(css, /\.tr-split-btn > \.btn:first-child \{\n\s+--btn-radius: 6px 0 0 6px;/);
  assert.match(css, /\.tr-split-btn > \.tr-split-more \{\n\s+--btn-radius: 0 6px 6px 0;/);
  // The theme rounds every button with an important rule, which reads the radius a button asks for.
  const theme = readFileSync(new URL('../src/atlas/theme.css', import.meta.url), 'utf8');
  for (const rule of ['.btn {', '.btn.agentbutton {']) {
    const at = theme.indexOf(rule);
    assert.match(theme.slice(at, theme.indexOf('}', at)), /border-radius: var\(--btn-radius, 6px\) !important;/, rule);
  }
});

test('the keys 2 and 3 of Triage forget their task when the picker or the reason closes without a decision', () => {
  const page = readFileSync(new URL('../src/tasks/TriagePage.jsx', import.meta.url), 'utf8');
  assert.match(page, /onUndecided=\{\(\) => \{\n\s+decided\.current = null;\n\s+\}\}/);
  assert.match(page, /if \(!duplicateSent\.current\) onUndecided\(\);/);
  assert.match(page, /const keepTask = \(\) => \{\n\s+setDeclining\(false\);\n\s+onUndecided\(\);\n\s+\};/);
  assert.match(page, /onCancel=\{keepTask\}/);
  assert.match(page, /onClick=\{keepTask\}>\{t\('Keep the task'\)\}/);
});

test('the switch and My tasks keep their styles in stylesheets of their own', () => {
  const read = (path) => readFileSync(new URL('../src/tasks/' + path, import.meta.url), 'utf8');
  assert.match(read('Switch.jsx'), /^import '\.\/switch\.css';$/m);
  assert.ok(!read('Switch.jsx').includes('triage.css'), 'the settings do not load the styles of Triage');
  assert.match(read('MyTasksPage.jsx'), /^import '\.\/myTasks\.css';$/m);
  assert.ok(!read('MyTasksPage.jsx').includes('triage.css'));
  assert.ok(!/\.(ts|my)-/.test(read('triage.css')), 'the stylesheet of Triage holds only its own rules');
  assert.match(read('switch.css'), /^\.ts-switch \{/m);
  assert.match(read('myTasks.css'), /^\.my-group-head \{/m);
});

test('the Tasks section of the settings shows the key with the next ID and the three options as switches', async () => {
  const { React, renderToStaticMarkup, ProjectSettings } = await load();
  const { render, printed } = renderer(renderToStaticMarkup);
  const h = React.createElement;
  const api = () => new Promise(noop);
  const settings = (board) => render(h(ProjectSettings, { project: project({ board }), api, busy: false, onDelete: null }));

  const plain = settings({ last_number: 12, triage: true });
  assert.ok(text(plain).includes('The next new task gets the ID ORD-13'), 'the project ID gives the key');
  assert.match(plain, /<input maxLength="7" placeholder="ORD"[^>]*value=""/, 'no key of its own: the default shows');
  const switches = [...plain.matchAll(/<input type="checkbox" role="switch"([^>]*)>/g)].map(([, rest]) => rest.includes('checked'));
  assert.deepEqual(switches, [true, true, true],
    'tasks need a place on the map; new tasks from agents wait in Triage; ended iterations close by themselves');
  assert.ok(text(plain).includes('Close ended iterations automatically'));

  const own = settings({ key: 'SHOP', last_number: 4, free_tasks: true, keep_iterations_open: true });
  assert.ok(text(own).includes('The next new task gets the ID SHOP-5'));
  assert.match(own, /<input maxLength="7" placeholder="ORD"[^>]*value="SHOP"/);
  const freeSwitches = [...own.matchAll(/<input type="checkbox" role="switch"([^>]*)>/g)].map(([, rest]) => rest.includes('checked'));
  assert.deepEqual(freeSwitches, [false, false, false], 'keep_iterations_open turns the third switch off');
  // The form sends what the switches show (optionValues, tested in tests/projectOptions.test.mjs).
  const source = readFileSync(new URL('../src/ProjectSettings.jsx', import.meta.url), 'utf8');
  assert.match(source, /const values = optionValues\(form\);/);
  assert.match(source, /<Switch checked=\{!form\.keep_iterations_open\} onChange=\{\(on\) => set\('keep_iterations_open', !on\)\}/);
  assert.ok(!own.includes('<select'), 'no native select');
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});

test('a new task in Triage waits in the inbox with Accept, Decline and the way to Triage', async () => {
  const { React, renderToStaticMarkup, InboxPage } = await load();
  const { render, printed } = renderer(renderToStaticMarkup);
  const h = React.createElement;
  const item = {
    project_id: 'orders', project_name: 'Orders', kind: 'triage', id: 'ORD-1', task_id: 'ORD-1', label: 'Old idea',
    actor: 'Codex', at: '2026-12-01T09:00:00Z',
  };
  const html = render(h(InboxPage, {
    inbox: { items: [item], counts: { orders: 1 }, total: 1 }, current: 'orders', busy: false, request: noop, onOpen: noop,
  }));
  const shown = text(html);
  for (const part of ['Old idea', 'New task in Triage · Codex · Orders', 'Accept', 'Decline', 'Open Triage']) {
    assert.ok(shown.includes(part), part);
  }
  assert.match(html, /<li class="inbox-row triage" id="inbox-orders:triage:ORD-1">/);
  assert.match(html, /aria-pressed="false">Triage<b>1<\/b>/, 'a filter of its own, with its count');
  // The item's own button has a key of its own: "Open" is the state of a pull request ("Otwarty" in Polish).
  assert.match(html, /<button type="button" class="btn small">Open the item<\/button>/);
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});
