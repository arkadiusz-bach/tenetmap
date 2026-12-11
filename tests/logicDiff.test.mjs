// The difference of two versions of a scenario's logic and its view (TEN-72): src/logicDiff.mjs and the view Logic
// of src/ScenarioMapPage.jsx with a diff laid over the diagram.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { c4Index } from '../src/scenarioMap.mjs';
import { logicLayout } from '../src/scenarioLogic.mjs';
import {
  chosenLogic, commitURL, countsText, draftStage, diffLogic, hasChanges, lineURL, logicHref, overlayTasks, partsLines, partsOwn, pickerRows, readSource, sourceOf, sourceQuery, taskStage, toggleParent, writeSource,
} from '../src/logicDiff.mjs';
import { bundle } from './render.mjs';

const units = JSON.parse(fs.readFileSync(new URL('../internal/store/pattern/units-sklep-testowy.json', import.meta.url)));
const ix = c4Index(units);
const order = units.scenarios.find((s) => s.id === 'zamowienie').logic;
const clone = (v) => JSON.parse(JSON.stringify(v));
const labels = (diff, d) => diff.changes.filter((n) => n._d === d).map((n) => n.l || n.c);

// The branch of a task as logic_generate reads it: a new check of the discount before loading the cart, the cart
// check gone, the payment renamed, the lines below shifted by one, and a new error branch with its own end.
function branch() {
  const after = clone(order);
  const nodes = after.nodes;
  const at = nodes.findIndex((n) => n.l === 'Wczytaj koszyk');
  for (const n of nodes.slice(at)) if (n.line && n.in === 'OrderService') n.line += 1;
  nodes.splice(at, 0, { t: 'act', in: 'OrderService', l: 'Policz rabat', line: 34, code: 'd := discount(user)', s: [5] });
  const cart = nodes.findIndex((n) => n.l === 'SELECT items FROM carts');
  nodes.splice(cart, 1);
  nodes.find((n) => n.l === 'Rozpocznij płatność').l = 'Rozpocznij płatność z rabatem';
  const body = nodes.find((n) => n.c === 'ciało poprawne?');
  body.br.push({ g: 'za duże', do: [{ t: 'end', in: 'OrderHandler', l: '413 Too Large', k: 'err', line: 30 }] });
  return after;
}

test('the same logic has no difference; a branch names what it adds, removes, changes and moves', () => {
  const same = diffLogic(order, clone(order));
  assert.deepEqual(same.counts, { added: 0, removed: 0, changed: 0, moved: 0 });
  assert.equal(hasChanges(same.counts), false);

  const d = diffLogic(order, branch());
  assert.deepEqual(labels(d, 'added'), ['413 Too Large', 'Policz rabat']);
  assert.deepEqual(labels(d, 'removed'), ['SELECT items FROM carts']);
  assert.deepEqual(labels(d, 'changed'), ['ciało poprawne?', 'Rozpocznij płatność z rabatem']);
  const rename = d.changes.find((n) => n.l === 'Rozpocznij płatność z rabatem');
  assert.deepEqual(rename._fields, [{ field: 'l', before: 'Rozpocznij płatność', after: 'Rozpocznij płatność z rabatem' }]);
  assert.equal(rename._was.line, 65);
  assert.deepEqual(d.changes.find((n) => n.c === 'ciało poprawne?')._fields, [{ field: 'br', before: undefined, after: 'za duże' }],
    'a new branch is a change of its decision');
  // the nodes of OrderService below the new action only moved a line
  const moved = d.changes.filter((n) => n._d === 'moved');
  assert.ok(moved.length >= 5 && moved.every((n) => n.line === n._was.line + 1), moved.map((n) => n.l || n.c).join(', '));
  assert.equal(hasChanges(d.counts), true);
  assert.equal(countsText(d.counts, { added: (n) => '+' + n, removed: (n) => '-' + n, changed: (n) => '~' + n, moved: (n) => n + 'm', none: () => '0' }),
    '+2 · -1 · ~2 · ' + d.counts.moved + 'm');
});

test('the laid-over tree keeps every node of both versions in the order of the code', () => {
  const after = branch();
  const d = diffLogic(order, after);
  const flat = (nodes, out = []) => {
    for (const n of nodes || []) {
      out.push(n);
      flat(n.do, out);
      for (const b of n.br || []) flat(b.do, out);
    }
    return out;
  };
  const merged = flat(d.logic.nodes);
  assert.equal(merged.filter((n) => n._d !== 'removed').length, flat(after.nodes).length);
  assert.equal(merged.filter((n) => n._d !== 'added').length, flat(order.nodes).length);
  // the removed SELECT stands where it was: after loading the cart
  const i = merged.findIndex((n) => n.l === 'SELECT items FROM carts');
  assert.equal(merged[i - 1].l, 'Wczytaj koszyk');
  assert.equal(merged[i]._d, 'removed');
});

test('the diagram draws the removed nodes, and an end only one version has does not cut the other one off', () => {
  const lay = logicLayout(ix, diffLogic(order, branch()).logic);
  const into = new Set(lay.edges.map((e) => e.to));
  for (const n of lay.nodes) if (n.kind !== 'start' && n.kind !== 'frame') assert.ok(into.has(n.id), 'no line into ' + (n.src.l || n.src.c || n.kind));
  assert.ok(lay.nodes.some((n) => n.src._d === 'removed' && n.src.l === 'SELECT items FROM carts'));
  // an end that changed its text is one end that changed
  const one = diffLogic({ nodes: [{ t: 'act', in: 'a', l: 'A' }, { t: 'end', in: 'a', l: 'stop', k: 'err' }] },
    { nodes: [{ t: 'act', in: 'a', l: 'A' }, { t: 'end', in: 'a', l: 'ok', k: 'ok' }] });
  assert.deepEqual(one.counts, { added: 0, removed: 0, changed: 1, moved: 0 });
  // an end removed in the middle of a list: what came before it goes on to the nodes after it
  const before = { lanes: [{ id: 'a' }, { id: 'b' }], nodes: [{ t: 'act', in: 'a', l: 'A' }, { t: 'end', in: 'b', l: 'stop', k: 'err' }] };
  const now = { lanes: [{ id: 'a' }, { id: 'b' }], nodes: [{ t: 'act', in: 'a', l: 'A' }, { t: 'act', in: 'a', l: 'B' }, { t: 'end', in: 'a', l: 'ok', k: 'ok' }] };
  const gone = logicLayout(ix, diffLogic(before, now).logic);
  const byLabel = (l) => gone.nodes.find((n) => n.src.l === l);
  assert.equal(byLabel('stop').src._d, 'removed');
  assert.ok(gone.edges.some((e) => e.from === byLabel('A').id && e.to === byLabel('B').id), 'A goes on to B past the removed end');
  // and the other way round: the removed nodes, their end too, and the new end after them are all reached
  const back = logicLayout(ix, diffLogic(now, before).logic);
  const at = (l) => back.nodes.find((n) => n.src.l === l);
  assert.equal(at('stop').src._d, 'added');
  assert.ok(back.edges.some((e) => e.to === at('B').id), 'the removed B is reached');
  assert.ok(back.edges.some((e) => e.to === at('stop').id), 'the added end after the removed one is reached');
  // an end that opened a list and is gone: the nodes that now come first are reached all the same
  const opened = (nodes) => ({ lanes: [{ id: 'a' }], nodes });
  for (const [old, now] of [
    [[{ t: 'end', in: 'a', l: 'stop', k: 'err' }], [{ t: 'act', in: 'a', l: 'X' }, { t: 'act', in: 'a', l: 'Y' }]],
    [[{ t: 'if', in: 'a', c: 'q', br: [{ g: 'tak', do: [] }, { g: 'nie', do: [{ t: 'end', in: 'a', l: 'stop', k: 'err' }] }] }],
      [{ t: 'if', in: 'a', c: 'q', br: [{ g: 'tak', do: [] }, { g: 'nie', do: [{ t: 'act', in: 'a', l: 'X' }] }] }, { t: 'act', in: 'a', l: 'Y' }]],
  ]) {
    const lay2 = logicLayout(ix, diffLogic(opened(old), opened(now)).logic);
    const into2 = new Set(lay2.edges.map((e) => e.to));
    for (const n of lay2.nodes) if (n.kind !== 'start') assert.ok(into2.has(n.id), 'no line into ' + (n.src.l || n.src.c || n.kind));
  }
});

test('lanes only one version has are marked; a logic with no before is all added', () => {
  const after = branch();
  after.lanes.push({ id: 'Rabat', el: 'api/zam-svc#OrderService' });
  const before = clone(order);
  before.lanes.push({ id: 'Stary', n: 'Stary moduł' });
  const d = diffLogic(before, after);
  assert.equal(d.logic.lanes.find((l) => l.id === 'Rabat')._d, 'added');
  assert.equal(d.logic.lanes.find((l) => l.id === 'Stary')._d, 'removed');
  assert.equal(logicLayout(ix, d.logic).lanes.find((l) => l.id === 'Stary').d, 'removed');
  const fresh = diffLogic(null, order);
  assert.equal(fresh.counts.removed + fresh.counts.changed + fresh.counts.moved, 0);
  assert.ok(fresh.counts.added > 30);
});

// The scenario of an order through two repositories: the page in the web and the API, each read at its own ref.
const sources = [
  { repo: 'anna/sklep-api', ref: 'claude/rabat', commit: '3'.repeat(40), task_branch: true, paths: ['api/orders/service.go', 'api/http/orders.go', 'api/store/repository.go'] },
  { repo: 'anna/sklep-web', ref: 'main', commit: '2'.repeat(40), paths: ['web/src/pages/CheckoutPage.tsx'] },
];

test('a line links to GitHub in the repository and at the commit its file was read from', () => {
  assert.equal(sourceOf(sources, 'web/src/pages/CheckoutPage.tsx').repo, 'anna/sklep-web');
  assert.equal(sourceOf(sources, 'api/orders/service.go').ref, 'claude/rabat');
  assert.equal(sourceOf(sources, 'nowhere.go'), null, 'two repositories and no path: no guess');
  assert.equal(sourceOf([{ repo: 'anna/one', ref: 'main', commit: 'abc' }], 'x.go').repo, 'anna/one', 'one repository: its own');
  assert.equal(lineURL(sources[0], 'api/orders/service.go', 34),
    'https://github.com/anna/sklep-api/blob/' + '3'.repeat(40) + '/api/orders/service.go#L34');
  assert.equal(lineURL({ repo: 'anna/x', ref: 'claude/a b' }, 'a b.go', 2), 'https://github.com/anna/x/blob/claude/a%20b/a%20b.go#L2');
  assert.equal(lineURL({ repo: 'javascript:alert(1)', commit: 'a' }, 'x', 1), null);
  assert.equal(commitURL(sources[1]), 'https://github.com/anna/sklep-web/commit/' + '2'.repeat(40));
});

test('the source lives in the address as src, never as the app\'s own key task', () => {
  for (const src of [{ kind: 'main' }, { kind: 'plan' }, { kind: 'tasks', tasks: ['TEN-72'] }, { kind: 'tasks', tasks: ['TEN-7', 'TEN-9'] },
    { kind: 'draft', draft: 'abc123', version: 2 }, { kind: 'draft', draft: 'abc', version: null }]) {
    assert.deepEqual(readSource(writeSource(src)), src);
  }
  assert.deepEqual(readSource(''), { kind: 'main' }, 'the view opens on what is in the code');
  assert.deepEqual(readSource('nonsense'), { kind: 'main' });
  assert.deepEqual(readSource('main'), { kind: 'main' }, 'an old link to main');
  assert.deepEqual(readSource('task:TEN-7'), { kind: 'tasks', tasks: ['TEN-7'] }, 'an old link to one task\'s branch still opens it');
  assert.equal(writeSource({ kind: 'main' }), '');
  assert.equal(writeSource({ kind: 'plan' }), 'plan');
  assert.equal(writeSource({ kind: 'tasks', tasks: [] }), '', 'no task chosen: what is in the code');
  assert.equal(sourceQuery('z', { kind: 'plan' }), 'scenario=z&source=main', 'the plan is read beside main');
  assert.equal(sourceQuery('zamowienie', { kind: 'tasks', tasks: ['TEN-7'] }), 'scenario=zamowienie&source=tasks', 'every task at once');
  assert.equal(sourceQuery('z', { kind: 'draft', draft: 'd1', version: 3 }), 'scenario=z&source=draft&draft=d1&version=3');
  const href = new URLSearchParams(logicHref('tenetmap', 'podjecie', { kind: 'tasks', tasks: ['TEN-72'] }).slice(2));
  assert.deepEqual(Object.fromEntries(href), { project: 'tenetmap', page: 'system', scenario: 'podjecie', level: 'code', view: 'logic', src: 'tasks:TEN-72' });
});

// A second task beside the branch: it changes the guard of the body check (as the branch does not), renames the
// payment (as the branch does) and adds a log line after loading the cart.
function second() {
  const after = clone(order);
  const nodes = after.nodes;
  nodes.find((n) => n.l === 'Rozpocznij płatność').l = 'Rozpocznij płatność odroczoną';
  const at = nodes.findIndex((n) => n.l === 'Wczytaj koszyk');
  nodes.splice(at + 1, 0, { t: 'act', in: 'OrderService', l: 'Zapisz w logu', line: 40, code: 'log.Print(cart)', s: [5] });
  return after;
}

test('one task is its own diff; several are laid over main with the nodes both change marked and the new ones in place', () => {
  const one = overlayTasks(order, [{ id: 'TEN-7', logic: branch() }]);
  assert.deepEqual(one.counts, diffLogic(order, branch()).counts);
  assert.ok(one.changes.filter((n) => n._d !== 'moved').every((n) => n._tasks?.[0]?.task === 'TEN-7'));

  const both = overlayTasks(order, [{ id: 'TEN-7', logic: branch() }, { id: 'TEN-9', logic: second() }]);
  const flat = [];
  const walk = (items) => { for (const n of items || []) { flat.push(n); walk(n.do); for (const b of n.br || []) walk(b.do); } };
  walk(both.logic.nodes);
  const pay = flat.find((n) => n.l === 'Rozpocznij płatność');
  assert.ok(pay, 'main\'s tree: the node keeps main\'s label');
  assert.equal(pay._d, 'changed');
  assert.ok(pay._conflict, 'both tasks rename the payment');
  assert.deepEqual(pay._tasks.map((x) => x.task).sort(), ['TEN-7', 'TEN-9']);
  assert.equal(both.conflicts, 1);
  // TEN-103: what each task adds at a place no other task adds to is drawn there, marked with the task
  const at = (l) => flat.findIndex((n) => n.l === l);
  const log = flat[at('Zapisz w logu')];
  assert.equal(log?._d, 'added', 'the log line of TEN-9 is drawn');
  assert.deepEqual(log._tasks.map((x) => x.task), ['TEN-9']);
  assert.equal(at('Zapisz w logu'), at('Wczytaj koszyk') + 1, 'right after the cart, where TEN-9 puts it');
  const discount = flat[at('Policz rabat')];
  assert.equal(discount?._d, 'added', 'the discount of TEN-7 is drawn');
  assert.deepEqual(discount._tasks.map((x) => x.task), ['TEN-7']);
  assert.equal(at('Policz rabat'), at('Wczytaj koszyk') - 1, 'right before the cart, where TEN-7 puts it');
  assert.ok(!flat.find((n) => n.l === 'Wczytaj koszyk')._adds, 'nothing is counted where one task adds');
  assert.ok(both.changes.includes(log) && both.changes.includes(discount), 'the view steps through them');
  // a new branch of a decision is counted on it, not drawn outside the branch
  assert.ok(!flat.some((n) => n.l === '413 Too Large'));
  assert.deepEqual(flat.find((n) => n.c === 'ciało poprawne?')._adds, [{ task: 'TEN-7', count: 1, labels: ['413 Too Large'] }]);
  const select = flat.find((n) => n.l === 'SELECT items FROM carts');
  assert.equal(select._d, 'removed');
  assert.deepEqual(select._tasks.map((x) => x.task), ['TEN-7']);
  assert.ok(both.counts.added >= 2 && both.counts.removed === 1);
});

// Two tasks adding nodes at the same place: their order is only known when they are merged, so they are counted on
// the node with ⚠ and the names of the tasks, not drawn (TEN-103).
test('two tasks adding after the same node are counted there as a conflict', () => {
  const log = (label) => {
    const after = clone(order);
    const at = after.nodes.findIndex((n) => n.l === 'Wczytaj koszyk');
    after.nodes.splice(at + 1, 0, { t: 'act', in: 'OrderService', l: label, line: 40, s: [5] });
    return after;
  };
  const o = overlayTasks(order, [{ id: 'TEN-7', logic: log('Zapisz w logu') }, { id: 'TEN-9', logic: log('Wyślij zdarzenie') }]);
  const flat = [];
  const walk = (items) => { for (const n of items || []) { flat.push(n); walk(n.do); for (const b of n.br || []) walk(b.do); } };
  walk(o.logic.nodes);
  assert.ok(!flat.some((n) => n.l === 'Zapisz w logu' || n.l === 'Wyślij zdarzenie'), 'neither is drawn');
  const cart = flat.find((n) => n.l === 'Wczytaj koszyk');
  assert.ok(cart._addsConflict);
  assert.deepEqual(cart._adds, [{ task: 'TEN-7', count: 1, labels: ['Zapisz w logu'] }, { task: 'TEN-9', count: 1, labels: ['Wyślij zdarzenie'] }]);
  assert.equal(o.conflicts, 1);
  assert.equal(o.counts.added, 2);
  assert.deepEqual(o.changes, [cart]);
});

// Two tasks adding at the start of a list: the additions are counted, not drawn, on the node next to that place, which
// is the first node of main's own list and, for a list inside a node (the do of a loop, a branch of a decision), the
// node that holds the list, not the first node in it (TEN-103).
test('two tasks adding at the start of a list are counted on the first node of main, or on the node that holds the list', () => {
  const main = { lanes: [{ id: 'a' }], nodes: [
    { t: 'act', in: 'a', l: 'A', line: 1 },
    { t: 'loop', in: 'a', l: 'each item', line: 2, do: [{ t: 'act', in: 'a', l: 'X', line: 3 }] },
    { t: 'if', in: 'a', c: 'q?', line: 4, br: [{ g: 'yes', do: [{ t: 'act', in: 'a', l: 'Y', line: 5 }] }, { g: 'no', do: [] }] },
  ] };
  const task = (id) => {
    const after = clone(main);
    const add = (l) => ({ t: 'act', in: 'a', l: id + ' ' + l, line: 9 });
    after.nodes.unshift(add('first'));
    after.nodes[2].do.unshift(add('in loop'));
    after.nodes[3].br[0].do.unshift(add('in yes'));
    after.nodes[3].br[1].do.unshift(add('in no'));
    return after;
  };
  const o = overlayTasks(main, [{ id: 'T1', logic: task('T1') }, { id: 'T2', logic: task('T2') }]);
  const flat = [];
  const walk = (items) => { for (const n of items || []) { flat.push(n); walk(n.do); for (const b of n.br || []) walk(b.do); } };
  walk(o.logic.nodes);
  assert.deepEqual(flat.map((n) => n.l || n.c), ['A', 'each item', 'X', 'q?', 'Y'], 'none of the additions is drawn');
  const at = (l) => flat.find((n) => (n.l || n.c) === l);
  const adds = (where) => [{ task: 'T1', count: 1, labels: ['T1 ' + where] }, { task: 'T2', count: 1, labels: ['T2 ' + where] }];
  assert.deepEqual(at('A')._adds, adds('first'), 'the start of main\'s list: its first node');
  assert.deepEqual(at('each item')._adds, adds('in loop'), 'the start of a do: the node that holds it');
  assert.ok(!at('X')._adds, 'not the first node inside the do');
  assert.deepEqual(at('q?')._adds, [...adds('in yes'), ...adds('in no')], 'the start of a branch, also an empty one: the decision');
  assert.ok(!at('Y')._adds, 'not the first node inside the branch');
  for (const l of ['A', 'each item', 'q?']) assert.equal(at(l)._addsConflict, true, l + ' is marked ⚠');
  assert.equal(o.conflicts, 4, 'one conflict for each place');
  assert.equal(o.counts.added, 8);
  assert.deepEqual(o.changes, [at('A'), at('each item'), at('q?')]);
});

// A scenario main gives no logic yet (no logic, or an empty list): what several tasks add at its start has no node of
// main to stand by, so it is counted on a mark of the start of the scenario, with ⚠, and the view steps to it; one task
// alone is its own diff, all drawn (TEN-138).
test('two tasks adding to a scenario without logic in main are counted on the start of the scenario as a conflict', () => {
  const lanes = [{ id: 'owner', el: 'owner' }, { id: 'web', el: 'web/wiki' }];
  const adds = (id, n) => ({ lanes, nodes: Array.from({ length: n }, (_, i) => ({ t: 'act', in: i ? 'web' : 'owner', l: id + ' ' + (i + 1) })) });
  const a = { id: 'T1', logic: adds('T1', 3) };
  const b = { id: 'T2', logic: adds('T2', 4) };
  for (const main of [null, { lanes: [], nodes: [] }]) {
    const what = main ? 'an empty list' : 'no logic';
    const o = overlayTasks(main, [a, b]);
    assert.equal(o.counts.added, 7, what + ': the additions of both tasks are counted');
    assert.equal(o.conflicts, 1, what + ': one conflict at the start');
    assert.equal(o.logic.nodes.length, 1, what + ': neither task is drawn, only the mark of the start');
    const [start] = o.logic.nodes;
    assert.equal(start._start, true);
    assert.equal(start._addsConflict, true);
    assert.deepEqual(start._adds, [
      { task: 'T1', count: 3, labels: ['T1 1', 'T1 2', 'T1 3'] },
      { task: 'T2', count: 4, labels: ['T2 1', 'T2 2', 'T2 3', 'T2 4'] },
    ]);
    assert.deepEqual(o.changes, [start], what + ': the view steps to it');
    assert.ok(o.logic.lanes.some((l) => l.id === start.in), what + ': the mark stands in a lane of the diagram');
    assert.equal(overlayTasks(main, [a, b], { startLabel: 'Początek scenariusza' }).logic.nodes[0].l, 'Początek scenariusza');
  }
  // one task: all of it drawn, as before
  const one = overlayTasks({ lanes: [], nodes: [] }, [a]);
  assert.deepEqual(one.counts, { added: 3, removed: 0, changed: 0, moved: 0 });
  assert.equal(one.conflicts, 0);
  assert.deepEqual(one.logic.nodes.map((n) => n.l), ['T1 1', 'T1 2', 'T1 3']);
  assert.ok(one.logic.nodes.every((n) => n._tasks?.[0]?.task === 'T1'));
  assert.deepEqual(overlayTasks(null, [a]).counts, one.counts);
});

// A node one task removes and another changes is still there for the other task: it is changed, with a conflict; only
// a node every task that touches it removes is removed (TEN-103).
test('a node removed by one task and changed by another is changed with a conflict; removed by all it is removed', () => {
  const main = { lanes: [{ id: 'a' }, { id: 'b' }], nodes: [
    { t: 'act', in: 'a', l: 'A', line: 1 }, { t: 'act', in: 'a', l: 'B', line: 2 }, { t: 'call', in: 'b', l: 'C', to: 'x', line: 3 },
  ] };
  const removes = { lanes: main.lanes, nodes: [main.nodes[0]] }; // T1 removes B and C
  const renames = { lanes: main.lanes, nodes: [main.nodes[0], { ...main.nodes[1], l: 'B renamed' }] }; // T2 renames B, removes C
  const o = overlayTasks(main, [{ id: 'T1', logic: removes }, { id: 'T2', logic: renames }]);
  const [, b, c] = o.logic.nodes;
  assert.equal(b.l, 'B', 'main\'s tree keeps main\'s label');
  assert.equal(b._d, 'changed', 'removed by T1 but changed by T2: changed');
  assert.equal(b._conflict, true);
  assert.deepEqual(b._tasks.map((x) => [x.task, x.d]), [['T1', 'removed'], ['T2', 'changed']]);
  assert.deepEqual(b._fields, [{ field: 'l', before: 'B', after: 'B renamed' }]);
  assert.equal(c._d, 'removed', 'removed by both: removed');
  assert.equal(c._conflict, true, 'two tasks touch it');
  assert.deepEqual(o.counts, { added: 0, removed: 1, changed: 1, moved: 0 });
  assert.equal(o.conflicts, 2);
});

test('the code items of a service a draft changes: lines that moved, fields that changed, added and removed', () => {
  const before = [{ id: 'api', code: [{ id: 'A', line: 3, m: [{ n: 'Run', line: 5 }] }, { id: 'B', line: 9 }, { id: 'C', line: 1 }] }];
  const after = [{ id: 'api', code: [{ id: 'A', line: 4, m: [{ n: 'Run', line: 6 }] }, { id: 'B', line: 9, file: 'b.go' }, { id: 'D', line: 2 }] }];
  assert.deepEqual(partsLines(before, after), [
    { key: 'api#A', id: 'A', kind: 'line', before: 3, after: 4, fields: [], methods: [{ n: 'Run', before: 5, after: 6 }] },
    { key: 'api#B', id: 'B', kind: 'changed', before: 9, after: 9, fields: ['file'], methods: [] },
    { key: 'api#D', id: 'D', kind: 'added', before: null, after: 2 },
    { key: 'api#C', id: 'C', kind: 'removed', before: 1, after: null },
  ]);
  // A new method and one gone are named with the item's changed field m.
  const grown = partsLines([{ id: 'api', code: [{ id: 'R', line: 1, m: [{ n: 'Load', line: 2 }, { n: 'Old', line: 8 }] }] }],
    [{ id: 'api', code: [{ id: 'R', line: 1, m: [{ n: 'Load', line: 2 }, { n: 'Discount', line: 12 }] }] }]);
  assert.deepEqual(grown, [{ key: 'api#R', id: 'R', kind: 'changed', before: 1, after: 1, fields: ['m'],
    methods: [{ n: 'Discount', before: null, after: 12 }, { n: 'Old', before: 8, after: null }] }]);
});

// ---- the view, rendered

let parts;
const load = async () => (parts ??= await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { LogicCanvas, LogicPanel, LogicSourceBar } from './src/ScenarioMapPage.jsx';
export { React, renderToStaticMarkup, LogicCanvas, LogicPanel, LogicSourceBar };
`));

test('the diagram marks the added, removed and changed nodes, their lines of code and their arrows', async () => {
  const { React, renderToStaticMarkup, LogicCanvas } = await load();
  const d = diffLogic(order, branch());
  const lay = logicLayout(ix, d.logic);
  const sc = units.scenarios.find((s) => s.id === 'zamowienie');
  const html = renderToStaticMarkup(React.createElement(LogicCanvas, { ix, lay, sc, variant: 'main', current: null, picked: null,
    onNode() {}, onElement() {}, onClear() {}, holdView: { current: false }, full: false, setFull() {} }));
  const count = (re) => (html.match(re) || []).length;
  assert.equal(count(/class="scm-ln scm-ln-[a-z]+ (?:dim )?d-added/g), 2);
  assert.equal(count(/class="scm-ln scm-ln-[a-z]+ (?:dim )?d-removed/g), 1);
  assert.equal(count(/class="scm-ln scm-ln-[a-z]+ (?:dim )?d-changed/g), 2);
  assert.equal(count(/class="scm-dmark d-(?:added|removed|changed)"/g), 5, 'a sign beside each, not only a colour');
  assert.ok(html.includes('class="scm-codeline d-removed'), 'the removed line of code stays, struck through');
  assert.ok(/class="scm-ledge[^"]* d-added"/.test(html) && /class="scm-ledge[^"]* d-removed"/.test(html));
});

test('the bar has no tabs: the tasks by title with counts, one line on the plan, and the repositories in the details', async () => {
  const { React, renderToStaticMarkup, LogicSourceBar } = await load();
  const d = overlayTasks(order, [{ id: 'TEN-7', logic: branch() }]);
  const lay = logicLayout(ix, d.logic);
  const mainSources = [{ ...sources[0], ref: 'main', commit: '1'.repeat(40), task_branch: undefined }, sources[1]];
  const tasksData = { data: { logic: order, sources: mainSources, choices: { main: true, tasks: [] },
    tasks: [{ task_id: 'TEN-7', label: 'Rabat', logic: branch(), sources }] }, loading: false, error: '' };
  const counts = new Map([['TEN-7', diffLogic(order, branch()).counts]]);
  const render = (source, diff, planLine = null) => renderToStaticMarkup(React.createElement(LogicSourceBar, { pid: 'sklep', source,
    fetched: tasksData, tasksData, taskCounts: counts, diff, lay, planLine, onSource() {}, onPick() {}, picked: null }));
  const html = render({ kind: 'tasks', tasks: ['TEN-7'] }, d);
  assert.ok(!html.includes('Planned') && !html.includes('scm-segmented'), 'no tabs of the plan and the code');
  assert.ok(html.includes('Changed by tasks (1)') && html.includes('TEN-7'), 'the tasks that change it, counted');
  assert.ok(!html.includes('Task branch') && !html.includes('>Draft<'), 'no tab of a branch or a draft');
  assert.ok(html.includes('<details class="scm-src-details">') && html.includes('<b>claude/rabat</b>') && html.includes('1111111'),
    'the branches and commits are in the details');
  assert.ok(html.includes('Code from:') && html.includes('Code from (TEN-7):') && html.includes('the code of 2 repositories'),
    'the details say where the code comes from');
  assert.match(html, /d-added">.*?2 added/);
  assert.match(html, /d-removed">.*?1 removed/);
  assert.match(html, /<span>–\/5<\/span>/, 'five changes to walk, none chosen');
  const plain = render({ kind: 'main' }, null);
  assert.ok(!plain.includes('d-added'), 'what is in the code shows no change of a task');
  const same = render({ kind: 'main' }, null, { inCode: true, planned: true, counts: { added: 0, removed: 0, changed: 0, moved: 0 } });
  assert.ok(same.includes('The code matches the plan.') && !same.includes('Show the plan'), 'one line, nothing to show');
  const differs = render({ kind: 'main' }, null, { inCode: true, planned: true, counts: { added: 2, removed: 0, changed: 1, moved: 0 } });
  const text = (h) => h.replace(/<!-- -->/g, '').replace(/<[^>]+>/g, '');
  assert.ok(text(differs).includes('The plan of the System differs from the code of main: 2 added, 1 changed.') && differs.includes('Show the plan'));
  const withPlan = renderToStaticMarkup(React.createElement(LogicSourceBar, { pid: 'sklep', source: { kind: 'main' },
    fetched: { data: { logic: order, sources: [{ repo: 'a/b', ref: 'main', commit: '1'.repeat(40) }] }, loading: false },
    tasksData: { data: { tasks: [{ task_id: 'SKL-1', kind: 'code', logic: branch(), plan_logic: order, plan_proposal: { status: 'approved' }, sources }] } },
    diff: null, lay: null, planLine: { inCode: true, planned: true, counts: { added: 1, removed: 3, changed: 1, moved: 0 } },
    onSource() {}, onPick() {}, picked: null }));
  assert.ok(text(withPlan).includes('The approved plan of the task SKL-1 differs from the code of main: 1 added, 3 removed, 1 changed.'),
    'the line names the task whose plan it is');
  const planned = render({ kind: 'main' }, null, { inCode: false, planned: true, counts: { added: 5, removed: 0, changed: 0, moved: 0 } });
  assert.ok(planned.includes('Not in the code yet') && planned.includes('Show the plan'));
  assert.ok(render({ kind: 'plan' }, null, { inCode: false, planned: true, counts: null }).includes('Hide the plan'));
});

test('the panel of a changed node compares its fields and links its line on GitHub, before and after', async () => {
  const { React, renderToStaticMarkup, LogicPanel } = await load();
  const d = diffLogic(order, branch());
  const lay = logicLayout(ix, d.logic);
  const sc = units.scenarios.find((s) => s.id === 'zamowienie');
  const node = lay.nodes.find((n) => n.src.l === 'Rozpocznij płatność z rabatem');
  const base = [{ ...sources[0], ref: 'main', commit: '1'.repeat(40) }, sources[1]];
  const html = renderToStaticMarkup(React.createElement(LogicPanel, { ix, sc, lay, id: node.id, onStep() {}, onElement() {}, sources, baseSources: base }));
  assert.ok(html.includes('<del>Rozpocznij płatność</del> <ins>Rozpocznij płatność z rabatem</ins>'));
  assert.ok(html.includes('https://github.com/anna/sklep-api/blob/' + '3'.repeat(40) + '/api/orders/service.go#L66'), 'after: the branch');
  assert.ok(html.includes('https://github.com/anna/sklep-api/blob/' + '1'.repeat(40) + '/api/orders/service.go#L65'), 'before: main');
  const gone = lay.nodes.find((n) => n.src.l === 'SELECT items FROM carts');
  const removed = renderToStaticMarkup(React.createElement(LogicPanel, { ix, sc, lay, id: gone.id, onStep() {}, onElement() {}, sources, baseSources: base }));
  assert.ok(removed.includes('scm-gone') && removed.includes('/blob/' + '1'.repeat(40) + '/'), 'a removed node links to the commit it was in');
});

test('the subtasks of a parent stand under its row, which chooses them all (one task, one repository)', () => {
  const tasks = [
    { task_id: 'SKL-1', label: 'Rabat' },
    { task_id: 'SKL-3', label: 'API', parent: 'SKL-2', parent_label: 'Płatność odroczona' },
    { task_id: 'SKL-5', label: 'Z kodem', parent: 'SKL-1' },
    { task_id: 'SKL-4', label: 'Strona', parent: 'SKL-2', parent_label: 'Płatność odroczona' },
  ];
  const rows = pickerRows(tasks);
  assert.deepEqual(rows.map((r) => (r.parent ? 'P:' + r.parent.id : (r.sub ? '  ' : '') + r.task.task_id)),
    ['SKL-1', 'P:SKL-2', '  SKL-3', '  SKL-4', 'SKL-5'], 'a parent with logic of its own is a task like any other');
  const parent = rows[1].parent;
  assert.deepEqual(parent.tasks, ['SKL-3', 'SKL-4']);
  assert.deepEqual(toggleParent(['SKL-1'], parent), ['SKL-1', 'SKL-3', 'SKL-4']);
  assert.deepEqual(toggleParent(['SKL-4'], parent), ['SKL-4', 'SKL-3'], 'some chosen: the rest joins');
  assert.deepEqual(toggleParent(['SKL-3', 'SKL-1', 'SKL-4'], parent), ['SKL-1'], 'all chosen: none of them');
});

test('the server counts a change of the logic as the view does (internal/store/testdata/logic-diff.json)', () => {
  const cases = JSON.parse(fs.readFileSync(new URL('../internal/store/testdata/logic-diff.json', import.meta.url)));
  assert.ok(cases.length >= 10);
  for (const c of cases) assert.deepEqual(diffLogic(c.before, c.after).counts, c.counts, c.name);
});

test('a part without code items that came, went or changed is named in the review of a draft', () => {
  const before = [{ id: 'repo', n: 'Repository', k: 'comp', code: [{ id: 'Save', line: 3 }] }, { id: 'old', n: 'Old' }];
  const after = [{ id: 'repo', n: 'Repository', k: 'comp', code: [{ id: 'Save', line: 9 }] }, { id: 'rabat', n: 'DiscountService' }];
  assert.deepEqual(partsOwn(before, after), [{ id: 'rabat', n: 'DiscountService', kind: 'added' }, { id: 'old', n: 'Old', kind: 'removed' }]);
  assert.deepEqual(partsOwn(after, [{ ...after[0], d: 'Saves.' }, after[1]]), [{ id: 'repo', n: 'Repository', kind: 'changed' }]);
});

test('a task\'s change is planned or in the code of its branch, and one with both switches Plan / Code / Difference', async () => {
  assert.deepEqual(taskStage({ kind: 'plan', logic: order }), { kind: 'plan', branch: '', both: false, approved: true });
  assert.equal(taskStage({ kind: 'plan', logic: order, plan_proposal: { status: 'pending' } }).approved, false, 'a plan to decide');
  assert.deepEqual(taskStage({ kind: 'code', logic: branch(), sources, plan_logic: order }), { kind: 'code', branch: 'claude/rabat', both: true });
  assert.equal(taskStage({ logic: branch(), sources }).both, false, 'code without a plan has nothing to switch');
  assert.deepEqual(draftStage({ logic_source: sources }), { kind: 'code', branch: 'claude/rabat' });
  assert.deepEqual(draftStage({ status: 'pending' }), { kind: 'plan', approved: false });
  assert.deepEqual(draftStage({ status: 'approved', pinned: true }), { kind: 'plan', approved: true });
  const both = { task_id: 'TEN-7', kind: 'code', logic: branch(), plan_logic: order, sources };
  assert.equal(chosenLogic([both], ['TEN-7'], 'plan')[0].logic, order, 'Plan shows the plan');
  assert.equal(chosenLogic([both], ['TEN-7'], '')[0].logic, both.logic, 'Code shows the code');
  const other = { task_id: 'TEN-8', kind: 'plan', logic: order };
  assert.equal(chosenLogic([both, other], ['TEN-7', 'TEN-8'], 'plan')[0].logic, both.logic, 'with several tasks each shows its code');

  const { React, renderToStaticMarkup, LogicSourceBar } = await load();
  const tasksData = { data: { logic: order, sources: [], tasks: [both, { ...other, label: 'Plan only' }] }, loading: false, error: '' };
  const render = (tasks, taskView = '') => renderToStaticMarkup(React.createElement(LogicSourceBar, { pid: 'sklep', source: { kind: 'tasks', tasks },
    fetched: tasksData, tasksData, diff: null, lay: null, taskView, onSource() {}, onPick() {}, picked: null }));
  const html = render(['TEN-7'], 'diff');
  const opened = renderToStaticMarkup(React.createElement(LogicSourceBar, { pid: 'sklep', source: { kind: 'tasks', tasks: ['TEN-7'] },
    fetched: tasksData, tasksData, diff: null, lay: null, openTask() {}, onSource() {}, onPick() {}, picked: null }));
  assert.ok(opened.includes('aria-label="Open the task TEN-7"'), 'the chosen task opens from above the diagram');
  assert.ok(html.includes('In the code · claude/rabat'), 'the label of the code with its branch');
  assert.ok(html.includes('scm-tview') && /aria-pressed="true"[^>]*>Difference/.test(html), 'the switch, on Difference');
  const plan = render(['TEN-8']);
  assert.ok(/stage-plan"[^>]*>Planned</.test(plan) && !plan.includes('scm-tview'), 'a plan only: its label, no switch');
});
