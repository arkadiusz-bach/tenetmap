// The diff view of a field (TEN-86, TEN-134): the review of a draft (DraftChanges), the History of the project and
// the history of an element show the old and the new value of a field in full, as editors of code show it, never the
// first characters of both. Rendered on the server side of React.
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { bundle } from './render.mjs';

let parts;
const load = async () => (parts ??= await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { DraftChanges } from './src/SystemPage.jsx';
import { FieldDiff, TextDiff, UnifiedTable } from './src/TextDiff.jsx';
import { diffBlocks, unifiedRows } from './src/textDiff.mjs';
import { indexUnits } from './src/system.mjs';
export { React, renderToStaticMarkup, DraftChanges, FieldDiff, TextDiff, UnifiedTable, diffBlocks, unifiedRows, indexUnits };
`));

// The History and the history of an element read their changes from the server after the first render, which a
// render on the server never reaches. Here React's useState hands such a component the answer at once: a state that
// starts as { loading: true } starts as globalThis.loadedState instead. Everything else of React is React's own.
let loaded;
const loadLoaded = async () => (loaded ??= await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { ElementHistory } from './src/SystemPage.jsx';
import { Diff } from './src/SystemHistory.jsx';
import { indexUnits } from './src/system.mjs';
export { React, renderToStaticMarkup, ElementHistory, Diff, indexUnits };
`, {
  react: `
import * as R from './node_modules/react/index.js';
export * from './node_modules/react/index.js';
export default R;
export function useState(init) {
  const [value, set] = R.useState(init);
  const seed = globalThis.loadedState;
  return value && value.loading === true && seed ? [seed, set] : [value, set];
}
`,
}));

// A text of 2000 characters on one line, its first and its last word named.
const long = (first, last, filler) => {
  const middle = (filler + ' ').repeat(Math.ceil(2000 / (filler.length + 1)));
  return (first + ' ' + middle + last).slice(0, 2000 - last.length - 1) + ' ' + last;
};
const OLD = 'Oldfirstword ' + long('', 'Oldlastword', 'reads the order and checks the stock').trimStart();
const NEW = 'Newfirstword ' + long('', 'Newlastword', 'writes the invoice and sends the parcel').trimStart();

async function draftTable(changes, units = {}) {
  const { React, renderToStaticMarkup, DraftChanges, indexUnits } = await load();
  return renderToStaticMarkup(React.createElement(DraftChanges, { ix: indexUnits(units), changes, pid: 'p1', proposal: { id: 'd1', version: 1 } }));
}
const described = (description) => ({
  address: 'u-api', kind: 'unit', type: 'service', label: 'API', change: 'changed', fields: ['description'],
  before: { label: 'API', description }, after: { label: 'API', description: description === OLD ? NEW : OLD },
});

test('the table of a draft never cuts a value: a changed and an added description of 2000 characters show whole', async () => {
  assert.ok(OLD.length >= 2000 && NEW.length >= 2000);
  const changed = await draftTable([described(OLD)]);
  for (const word of ['Oldfirstword', 'Oldlastword', 'Newfirstword', 'Newlastword']) assert.ok(changed.includes(word), word + ' in the changed description');
  assert.doesNotMatch(changed, /…/, 'nothing ends in an ellipsis');
  const added = await draftTable([{
    address: 'u-new', kind: 'unit', type: 'service', label: 'New service', change: 'added', after: { label: 'New service', description: NEW },
  }, {
    address: 'u-old', kind: 'unit', type: 'service', label: 'Old service', change: 'removed', before: { label: 'Old service', description: OLD },
  }]);
  for (const word of ['Oldfirstword', 'Oldlastword', 'Newfirstword', 'Newlastword']) assert.ok(added.includes(word), word + ' in an added or removed element');
});

const rows = (html) => [...html.matchAll(/<tr class="([^"]*)"/g)].map((m) => m[1]);
const headers = (html) => [...html.matchAll(/<th>([^<]*)<\/th>/g)].map((m) => m[1]);

test('a field of many lines gets a full-width row under its element; the header drops Before and After when every change is wide', async () => {
  const lines = (n, word) => Array.from({ length: n }, (_, i) => word + ' line ' + i).join('\n');
  const wide = {
    address: 'u-api', kind: 'unit', type: 'service', label: 'API', change: 'changed', fields: ['description'],
    before: { description: lines(6, 'old') }, after: { description: lines(6, 'new') },
  };
  const short = {
    address: 'u-db', kind: 'unit', type: 'service', label: 'Database', change: 'changed', fields: ['label'],
    before: { label: 'Database' }, after: { label: 'Store' },
  };
  const allWide = await draftTable([wide]);
  assert.deepEqual(headers(allWide), ['Element', 'Kind', 'Change'], 'three columns when every change is wide');
  assert.match(allWide, /<tr class="d-row-wide d-changed"><td colSpan="3"><dl class="sys-diff"><dt>description<\/dt><dd><div class="td">/);
  assert.ok(rows(allWide).some((r) => r.startsWith('d-row ') && r.includes('d-has-wide')));

  const mixed = await draftTable([wide, short]);
  assert.deepEqual(headers(mixed), ['Element', 'Kind', 'Change', 'Before', 'After'], 'five columns when some change is short');
  assert.match(mixed, /<tr class="d-row-wide d-changed"><td colSpan="5">/);
  assert.equal(rows(mixed).filter((r) => r.startsWith('d-row-wide')).length, 1, 'only the wide change has a row of its own');
  // the short change stays inline in the cells Before and After of its own row
  assert.match(mixed, /Database<small class="sys-where">u-db<\/small><\/td><td>[^<]*<\/td><td><span class="sys-chg d-changed">Changed<\/span><\/td><td colSpan="2"><dl class="sys-diff"><dt>label<\/dt><dd><span class="td-inline">/);
});

test('the diff folds with a cell across all four columns in both views, switches by pressed buttons and never strikes text through', async () => {
  const { React, renderToStaticMarkup, TextDiff, UnifiedTable, diffBlocks, unifiedRows } = await load();
  const many = (n, changed) => Array.from({ length: n }, (_, i) => (i === changed ? 'changed line' : 'line ' + i)).join('\n');
  const before = many(20, 10);
  const after = many(20, 10).replace('changed line', 'another line');
  const split = renderToStaticMarkup(React.createElement(TextDiff, { before, after }));
  assert.match(split, /<table class="td-table td-split">/);
  const folds = [...split.matchAll(/<tr class="td-fold"><td colSpan="(\d+)">/g)].map((m) => m[1]);
  assert.ok(folds.length >= 2 && folds.every((n) => n === '4'), 'every fold of the split view spans 4 columns');
  assert.match(split, /<button type="button" aria-pressed="true">Side by side<\/button><button type="button" aria-pressed="false">One column<\/button>/);

  // The one-column view: a render on the server always draws the default view, so its table is drawn by itself.
  const unified = renderToStaticMarkup(React.createElement(UnifiedTable, { rows: unifiedRows(diffBlocks(before, after)), onOpen() {} }));
  assert.match(unified, /<table class="td-table td-unified">/);
  const ufolds = [...unified.matchAll(/<tr class="td-fold"><td colSpan="(\d+)">/g)].map((m) => m[1]);
  assert.ok(ufolds.length >= 2 && ufolds.every((n) => n === '4'), 'every fold of the one-column view spans 4 columns');
  for (const html of [split, unified]) {
    assert.doesNotMatch(html, /<s>|<\/s>|<del[ >]|<strike|line-through/, 'no struck-through text');
  }
  const css = readFileSync(new URL('../src/textDiff.css', import.meta.url), 'utf8');
  const rule = /\.td \.td-del,\s*\.td-inline \.td-del,\s*\.td-del-word\s*\{[^}]*text-decoration:\s*none;/;
  assert.match(css, rule, 'removed text keeps text-decoration: none');
  assert.doesNotMatch(css, /line-through/);
});

test('a dictionary field shows only its changed keys by their path, and a move names the old and the new parent', async () => {
  const { React, renderToStaticMarkup, FieldDiff } = await load();
  const html = renderToStaticMarkup(React.createElement(FieldDiff, {
    field: 'pa',
    before: { hdr: { s: 'sends', r: 'reads' }, db: { s: 'stores' }, gone: 'x' },
    after: { hdr: { s: 'sends twice', r: 'reads' }, db: { s: 'stores' }, fresh: 'y' },
  }));
  const keys = [...html.matchAll(/<dt>([^<]*)(?:<small class="td-key-note"> ([^<]*)<\/small>)?<\/dt>/g)].map((m) => [m[1], m[2] || '']);
  assert.deepEqual(keys, [['hdr › s', ''], ['gone', 'key removed'], ['fresh', 'new key']]);
  assert.ok(!html.includes('stores') && !html.includes('reads'), 'unchanged keys are left out');

  const names = { 'u-api': 'API service', 'u-db': 'Database' };
  const moved = renderToStaticMarkup(React.createElement(FieldDiff, { field: 'parent', before: 'u-api', after: 'u-db', nameOf: (id) => names[id] }));
  assert.equal(moved, '<span class="td-move">Moved from API service to Database</span>');
  // the review of a draft names them from the model the draft would leave
  const table = await draftTable([{
    address: 'f-api-send', kind: 'unit', type: 'function', label: 'Send', change: 'changed', fields: ['parent'],
    before: { parent: 'u-api' }, after: { parent: 'u-db' },
  }], { services: [{ id: 'api', n: 'API service' }, { id: 'db', n: 'Database' }] });
  assert.ok(table.includes('<span class="td-move">Moved from API service to Database</span>'));
});

const historyChange = {
  address: 'u-api', label: 'API', type: 'service', kind: 'unit', change: 'changed', fields: ['description'],
  before: { description: OLD }, after: { description: NEW },
  revision: 4, state: 'approved', author: 'Claude', reviewer: 'Arek', reason: 'Describe the API', version: 1, time: '2026-12-01T10:00:00Z',
};

test('the History of the project and the history of an element show a changed field as a diff, not a shortened value', async () => {
  const { React, renderToStaticMarkup, ElementHistory, Diff, indexUnits } = await loadLoaded();
  try {
    globalThis.loadedState = { changes: [historyChange] };
    const project = renderToStaticMarkup(React.createElement(Diff, { pid: 'p1', ix: indexUnits({}), revision: 4, onPick() {}, place: () => null }));
    globalThis.loadedState = { data: { entries: [historyChange], open: [] } };
    const element = renderToStaticMarkup(React.createElement(ElementHistory, { pid: 'p1', address: 'u-api', revision: 4 }));
    for (const [name, html] of [['History', project], ['element history', element]]) {
      assert.match(html, /<dt>description<\/dt><dd><div class="td">.*<table class="td-table td-split">/s, name + ' draws the lines');
      for (const word of ['Oldfirstword', 'Oldlastword', 'Newfirstword', 'Newlastword']) assert.ok(html.includes(word), name + ': ' + word);
    }
    globalThis.loadedState = { changes: [{ ...historyChange, fields: ['label'], before: { label: 'API' }, after: { label: 'Gateway' } }] };
    const short = renderToStaticMarkup(React.createElement(Diff, { pid: 'p1', ix: indexUnits({}), revision: 4, onPick() {}, place: () => null }));
    assert.match(short, /<dt>label<\/dt><dd><span class="td-inline">/, 'a short value shows inline');
  } finally {
    delete globalThis.loadedState;
  }
});
