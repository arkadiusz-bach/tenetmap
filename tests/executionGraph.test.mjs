import { test } from 'node:test';
import assert from 'node:assert/strict';
import { executionGraph, executionTrace } from '../src/executionGraph.mjs';
import { indexUnits } from '../src/system.mjs';

function model(steps, mode) {
  return indexUnits({
    functions: [
      { id: 'request', svc: 'server', th: 'http', steps },
      { id: 'worker', svc: 'server', th: 'background', steps: [{ id: 'k-work', n: 'Work' }] },
    ],
    sync: [{ id: 'start', a: ['http', 'request'], b: ['background', 'worker'], mode }],
  });
}

test('existing steps stay in order and a step participant does not add an execution thread', () => {
  const ix = model([{ n: 'Request', lane: 'http', sync: 'start' }, { n: 'Read', lane: 'database' }]);
  const diagram = executionGraph(ix, ix.fn.get('request'));
  assert.deepEqual(diagram.arrows.map(({ from, to }) => [from, to]), [['k-request-1', 'k-request-2']]);
  assert.equal(diagram.launched.length, 0);
});

test('explicit outcome branches share a row, end explicitly, and can link back', () => {
  const ix = model([
    { id: 'k-check', next: [{ to: 'k-full', label: 'Changed' }, { to: 'k-cached', label: 'Unchanged' }] },
    { id: 'k-full', next: [{ to: 'k-done' }] },
    { id: 'k-done', next: [{ to: 'k-check' }] },
    { id: 'k-cached', next: [] },
  ]);
  const diagram = executionGraph(ix, ix.fn.get('request'));
  const places = new Map(diagram.local.map((item) => [item.address, item]));
  assert.equal(places.get('k-full').row, places.get('k-cached').row);
  assert.notEqual(places.get('k-full').x, places.get('k-cached').x);
  assert.deepEqual(diagram.arrows.map(({ from, to }) => [from, to]), [
    ['k-check', 'k-full'], ['k-check', 'k-cached'], ['k-full', 'k-done'], ['k-done', 'k-check'],
  ]);
});

test('a typed meeting starts the receiving thread only from its initiating step', () => {
  const ix = model([{ id: 'k-start', sync: 'start' }, { id: 'k-return' }], 'spawn');
  const diagram = executionGraph(ix, ix.fn.get('request'));
  assert.equal(diagram.launched[0].target.id, 'worker');
  assert.equal(diagram.arrows.find(({ spawn }) => spawn).from, 'k-start');
  assert.equal(executionGraph(ix, ix.fn.get('worker')).launched.length, 0);
});

test('style geometry keeps the same model and selection highlights the chosen branch', () => {
  const ix = model([
    { id: 'k-entry' },
    { id: 'k-check', next: [{ to: 'k-full' }, { to: 'k-cached' }] },
    { id: 'k-full', next: [] },
    { id: 'k-cached', next: [] },
  ]);
  const fn = ix.fn.get('request');
  const standard = executionGraph(ix, fn);
  const cards = executionGraph(ix, fn, 'cards');
  const lanes = executionGraph(ix, fn, 'lanes');
  const focus = executionGraph(ix, fn, 'focus');
  assert.equal(new Set([standard.width, cards.width, lanes.width, focus.width]).size, 4);
  assert.deepEqual(focus.arrows.map(({ from, to }) => [from, to]), cards.arrows.map(({ from, to }) => [from, to]));
  assert.match(cards.arrows.find(({ to }) => to === 'k-cached').d, /Q/);
  const trace = executionTrace(focus.arrows, 'k-cached');
  assert.deepEqual([...trace.nodes].sort(), ['k-cached', 'k-check', 'k-entry']);
});
