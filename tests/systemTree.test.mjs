import test from 'node:test';
import assert from 'node:assert/strict';
import { indexUnits } from '../src/system.mjs';
import { architectureLabels, architectureTrace, diagramLevel, navLevels, navParent, navTree, panelOnLeft, runsAt } from '../src/systemTree.mjs';

const ix = indexUnits({
  services: [
    { id: 'ext', n: 'Bank', k: 'zewn' },
    { id: 'srv', n: 'Server', k: 'usluga', procs: [{ id: 'p', n: 'Process', threads: [{ id: 'main', n: 'Main', f: ['login'] }] }] },
  ],
  functions: [{ id: 'login', svc: 'srv', th: 'main', n: 'Log in', steps: [{ n: 'Read the form' }, { n: 'Check the password', v: 'kod' }] }],
});

test('the levels of a step lead from the overview through its service and function', () => {
  assert.deepEqual(navLevels(ix, 'k-login-2').map((l) => l.address), ['overview', 'u-srv', 'f-login', 'k-login-2']);
  assert.equal(navParent(ix, 'k-login-2'), 'f-login');
  assert.equal(navParent(ix, 'f-login'), 'u-srv');
  assert.equal(navParent(ix, 'u-srv'), 'overview');
  assert.equal(navParent(ix, 'overview'), null);
});

test('the tree puts programs first and lists their threads, functions and steps', () => {
  const tree = navTree(ix);
  assert.deepEqual(tree.map((s) => s.address), ['u-srv', 'u-ext']);
  assert.equal(tree[0].functions, 1);
  assert.deepEqual(tree[0].threads[0].functions[0].steps.map((s) => [s.address, s.v]), [['k-login-1', 'zal'], ['k-login-2', 'kod']]);
  assert.equal(tree[1].external, true);
});

test('a thread link opens its service canvas and has its own place in the crumbs', () => {
  const thread = navTree(ix)[0].threads[0];
  assert.equal(diagramLevel(ix, thread.address), 'u-srv');
  assert.deepEqual(navLevels(ix, thread.address).map((l) => l.title), ['Overview', 'Server', 'Main']);
  assert.equal(navParent(ix, thread.address), 'u-srv');
  assert.equal(diagramLevel(ix, 't-srv-absent'), null);
});

test('architecture opens composed runs from their service, process and actual thread', () => {
  const model = indexUnits({
    services: [{ id: 'app', procs: [{ id: 'game', threads: [
      { id: 'main', f: ['start', 'configure'] }, { id: 'pool', f: [] },
    ] }] }],
    functions: [
      { id: 'start', svc: 'app', th: 'main', steps: [{ n: 'Start' }] },
      { id: 'configure', svc: 'app', th: 'main', steps: [{ n: 'Configure' }] },
    ],
    scenarios: [{ id: 'launch', execution: ['start', 'configure'] }, { id: 'legacy', m: [] }],
  });
  for (const address of ['u-app', 'p-app-game', 't-app-main']) {
    const [run] = runsAt(model, address);
    assert.equal(run.scenario.id, 'launch');
    assert.deepEqual(run.execution.phases.map(({ id }) => id), ['start', 'configure']);
    assert.deepEqual(run.execution.steps.map(({ n }) => n), ['Start', 'Configure']);
  }
  for (const address of ['t-app-pool', 'u-unknown', 'f-start', 'overview']) {
    assert.deepEqual(runsAt(model, address), []);
  }
});

test('the preview shows only over a block and goes over empty canvas or the mark that goes inside', async () => {
  const { peekAddress } = await import('../src/systemTree.mjs');
  const el = (a, enter = false) => ({
    closest: (sel) => (sel === '.sys-enter' ? (enter ? {} : null) : a ? { dataset: { a } } : null),
  });
  assert.equal(peekAddress(el('f-x')), 'f-x');
  assert.equal(peekAddress(el('k-f-x-1')), 'k-f-x-1');
  assert.equal(peekAddress(el('u-srv')), 'u-srv');
  assert.equal(peekAddress(el(null)), null);
  assert.equal(peekAddress(el('t-a')), null);
  assert.equal(peekAddress(el('f-x', true)), null);
  assert.equal(peekAddress(null), null);
  assert.equal(peekAddress({}), null);
});

test('the mark that goes inside stays in its block, below the badges and clear of the threads', async () => {
  const { enterMarkAt } = await import('../src/systemTree.mjs');
  const inside = (m, b) => m.x >= b.x + 1 && m.x + m.size <= b.x + b.w - 1 && m.y >= b.y + 1 && m.y + m.size <= b.y + b.h - 1;
  // A function block of the service diagram (230 × 70): the badges of work reach 11 below its top edge.
  for (const b of [{ x: 0, y: 0, w: 230, h: 70 }, { x: 812, y: 377, w: 230, h: 70 }]) {
    const m = enterMarkAt(b);
    assert.ok(inside(m, b));
    assert.ok(m.y >= b.y + 11, 'below the badges');
  }
  // A service of the overview: its threads start 62 below its top edge, so the mark must end above them.
  for (const s of [{ x: 870, y: 260, w: 270, h: 360 }, { x: 0, y: 0, w: 180, h: 120 }]) {
    const m = enterMarkAt(s, { top: 14, right: 8 });
    assert.ok(inside(m, s));
    assert.ok(m.y >= s.y + 11 && m.y + m.size <= s.y + 62 - 12, 'between the badges and the first process');
  }
});

test('exchange labels leave the wire and the service cards visible', () => {
  const services = [
    { x: 400, y: 40, w: 420, h: 400 }, { x: 1000, y: 40, w: 240, h: 150 },
    { x: 820, y: 60, w: 180, h: 50 },
  ];
  const request = { id: 'x-config', pr: 'HTTPS GET /v1/config', pts: [[820, 115], [1000, 115]] };
  const label = architectureLabels(services, [request]).get(request.id);
  assert.equal(label.text, request.pr);
  assert.ok(label.x >= 820 && label.x + label.w <= 1000);
  assert.ok(label.y > 115, 'the label uses the other side when a card occupies the space above');
  const vertical = { id: 'x-start', pr: 'Touch', pts: [[140, 150], [140, 300]] };
  assert.ok(architectureLabels([], [vertical]).get(vertical.id).x > 140);
  const wideLabel = { ...request, pr: 'HTTP JSON /api, polling and draft details', lp: [940, 115] };
  assert.match(architectureLabels(services, [wideLabel]).get(request.id).text, /^HTTP JSON.*…$/);
});

test('an architecture selection highlights direct exchanges or the endpoints of one exchange', () => {
  const exchanges = [
    { id: 'x-app-worker', a: 'app', b: 'worker' },
    { id: 'x-actor-app', a: 'actor', b: 'app' },
    { id: 'x-worker-db', a: 'worker', b: 'db' },
  ];
  const model = indexUnits({
    services: ['app', 'worker', 'actor', 'db'].map((id) => ({ id })), exchanges,
  });
  assert.deepEqual(architectureTrace(model, 'u-app'), {
    links: new Set(['x-app-worker', 'x-actor-app']), services: new Set(['app', 'worker', 'actor']),
  });
  assert.deepEqual(architectureTrace(model, 'x-app-worker'), {
    links: new Set(['x-app-worker']), services: new Set(['app', 'worker']),
  });
  assert.deepEqual(architectureTrace(model, null), { links: new Set(), services: new Set() });
});

test('the architecture panel covers less of the selection without changing the canvas', () => {
  const canvas = { left: 240, right: 1440 };
  assert.equal(panelOnLeft(canvas, { left: 1100, right: 1350 }, 380), true);
  assert.equal(panelOnLeft(canvas, { left: 710, right: 880 }, 380), false);
  assert.equal(panelOnLeft(canvas, { left: 280, right: 420 }, 380), false);
});
