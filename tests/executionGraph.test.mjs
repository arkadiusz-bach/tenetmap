import { test } from 'node:test';
import assert from 'node:assert/strict';
import { executionGraph, executionTrace, scenarioExecution } from '../src/executionGraph.mjs';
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
  const compact = executionGraph(ix, ix.fn.get('request'), 'compact');
  assert.deepEqual(compact.arrows.map(({ from, to, label }) => ({ from, to, label })),
    diagram.arrows.map(({ from, to, label }) => ({ from, to, label })));
  assert.ok(compact.arrows.find(({ from }) => from === 'k-done').backward);
  const source = compact.local.find(({ address }) => address === 'k-check');
  for (const edge of compact.arrows.filter(({ label }) => label)) {
    assert.ok(edge.y - 11 >= source.y + source.height, 'the branch label fits below its source card');
  }
});

test('a typed meeting starts the receiving thread only from its initiating step', () => {
  const ix = model([{ id: 'k-start', sync: 'start' }, { id: 'k-return' }], 'spawn');
  const diagram = executionGraph(ix, ix.fn.get('request'));
  assert.equal(diagram.launched[0].target.id, 'worker');
  assert.equal(diagram.arrows.find(({ spawn }) => spawn).from, 'k-start');
  const compact = executionGraph(ix, ix.fn.get('request'), 'compact');
  assert.equal(compact.launched[0].address, diagram.launched[0].address);
  assert.equal(compact.arrows.find(({ spawn }) => spawn).from, 'k-start');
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
  const cards = executionGraph(ix, fn, 'cards');
  const lanes = executionGraph(ix, fn, 'lanes');
  const focus = executionGraph(ix, fn, 'focus');
  assert.deepEqual(executionGraph(ix, fn), lanes);
  assert.equal(new Set([cards.width, lanes.width, focus.width]).size, 3);
  assert.deepEqual(focus.arrows.map(({ from, to }) => [from, to]), cards.arrows.map(({ from, to }) => [from, to]));
  assert.match(cards.arrows.find(({ to }) => to === 'k-cached').d, /Q/);
  const trace = executionTrace(focus.arrows, 'k-cached');
  assert.deepEqual([...trace.nodes].sort(), ['k-cached', 'k-check', 'k-entry']);
});

test('a scenario connects its phases in one thread and keeps the original addresses', () => {
  const ix = indexUnits({
    functions: [
      { id: 'awake', svc: 'game', th: 'main', steps: [{ n: 'Open' }] },
      { id: 'config', svc: 'game', th: 'main', steps: [{ id: 'k-load', n: 'Load' }, { id: 'k-ready', n: 'Ready' }] },
      { id: 'other', svc: 'server', th: 'request', steps: [{ n: 'Out of process' }] },
    ],
  });
  assert.equal(scenarioExecution(ix, { execution: ['awake', 'other'] }), null);
  const fn = scenarioExecution(ix, { n: 'Launch', execution: ['awake', 'config'] });
  const diagram = executionGraph(ix, fn);
  assert.deepEqual(diagram.local.map(({ address, step }) => [address, step.phase]), [
    ['k-awake-1', 'awake'], ['k-load', 'config'], ['k-ready', 'config'],
  ]);
  assert.deepEqual(diagram.arrows.map(({ from, to }) => [from, to]), [['k-awake-1', 'k-load'], ['k-load', 'k-ready']]);
  assert.equal(diagram.phases.length, 2);
  const [awake, config] = diagram.phases;
  const center = diagram.local[0].x + diagram.local[0].width / 2;
  assert.ok(config.y > awake.y + awake.height);
  assert.equal(diagram.arrows[0].d, `M${center},${awake.y + awake.height}L${center},${config.y - 3}`);
});

test('composing a scenario leaves explicitly terminal paths closed', () => {
  const ix = indexUnits({
    functions: [
      { id: 'a', svc: 'game', th: 'main', steps: [{ id: 'k-first', next: [] }] },
      { id: 'b', svc: 'game', th: 'main', steps: [{ id: 'k-second' }] },
    ],
  });
  const fn = scenarioExecution(ix, { execution: ['a', 'b'] });
  assert.deepEqual(executionGraph(ix, fn).arrows, []);
});

test('a selected outcome highlights only its documented continuation', () => {
  const edges = [
    { from: 'k-entry', to: 'k-config' },
    { from: 'k-config', to: 'k-next' },
  ];
  assert.deepEqual([...executionTrace(edges, 'k-config', 'k-next').active], [edges[1], edges[0]]);
  assert.deepEqual([...executionTrace(edges, 'k-config', null).active], [edges[0]]);
});
