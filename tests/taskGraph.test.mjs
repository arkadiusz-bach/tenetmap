import test from 'node:test';
import assert from 'node:assert/strict';
import { GRAPH_STATES, dependencyChain, dependencyTrace, edgePath, edgePoints, layoutTasks, taskState, unfinished } from '../src/taskGraph.mjs';

const tasks = [
  { id: 'auth', label: 'Authorization', status: 'done', depends: [] },
  { id: 'retry', label: 'Retry', status: 'todo', depends: ['auth'] },
  { id: 'copy', label: 'Message', status: 'todo', depends: ['auth', 'retry'] },
  { id: 'ship', label: 'Shipping', status: 'blocked', depends: ['auth'] },
  { id: 'cart', label: 'Cart', status: 'in_progress', depends: [] },
];
const byId = new Map(tasks.map((t) => [t.id, t]));
const size = { width: 100, height: 40, gapX: 20, gapY: 10 };

test('a task to do is ready when its prerequisites are finished, otherwise it waits', () => {
  assert.equal(taskState(tasks[1], byId), 'ready');
  assert.equal(taskState(tasks[2], byId), 'waiting');
  assert.equal(taskState(tasks[3], byId), 'blocked');
  assert.equal(taskState({ id: 'x', status: 'todo', depends: ['gone'] }, byId), 'waiting');
});

test('a canceled prerequisite holds nothing up, as on the server, and every status has its name in the graph', async () => {
  const all = [
    { id: 'old', label: 'Old task', status: 'canceled', depends: [] },
    { id: 'next', label: 'Next task', status: 'todo', depends: ['old', 'auth'] },
    { id: 'auth', label: 'Authorization', status: 'done', depends: [] },
  ];
  const map = new Map(all.map((t) => [t.id, t]));
  assert.deepEqual(unfinished(all[1], map), []);
  assert.equal(taskState(all[1], map), 'ready');
  assert.ok(layoutTasks(all).edges.every((edge) => edge.met));
  // A task of every status gets a state the graph names (TaskGraph.jsx shows GRAPH_STATES[state]).
  for (const status of ['triage', 'backlog', 'todo', 'in_progress', 'blocked', 'review', 'done', 'canceled']) {
    const state = taskState({ id: 'x', status, depends: [] }, map);
    assert.ok(GRAPH_STATES[state], status);
  }
  assert.equal(GRAPH_STATES.canceled, 'Canceled');
  // Their colours are the status tokens of both themes.
  const { readFile } = await import('node:fs/promises');
  const css = await readFile(new URL('../src/team.css', import.meta.url), 'utf8');
  for (const status of ['triage', 'backlog', 'canceled']) {
    assert.match(css, new RegExp(`\\.tg-${status} \\{\\s*--tg: var\\(--st-${status}\\);`), status);
  }
});

test('columns follow the longest chain of prerequisites', () => {
  const layout = layoutTasks(tasks, tasks, size);
  const at = Object.fromEntries(layout.boxes.map((b) => [b.task.id, [b.x, b.y]]));
  assert.equal(at.auth[0], 0);
  assert.equal(at.cart[0], 0);
  assert.equal(at.retry[0], 120);
  assert.equal(at.ship[0], 120);
  assert.equal(at.copy[0], 240);
  assert.equal(layout.width, 340);
  assert.equal(layout.height, 90);
  assert.deepEqual(layout.boxes.find((b) => b.task.id === 'copy').waitingOn, ['retry']);
  assert.deepEqual(
    layout.edges.map((e) => [e.from, e.to, e.met]),
    [['auth', 'retry', true], ['auth', 'copy', true], ['retry', 'copy', false], ['auth', 'ship', true]],
  );
  assert.equal(layout.cycle, null);
});

test('a filtered view keeps the state of prerequisites it does not draw', () => {
  const layout = layoutTasks([tasks[2]], tasks, size);
  assert.equal(layout.boxes[0].state, 'waiting');
  assert.equal(layout.boxes[0].x, 0);
  assert.deepEqual(layout.edges, []);
});

test('a focused graph includes the ancestor and descendant chains across assignees', () => {
  const all = [
    ...tasks,
    { id: 'release', label: 'Release', status: 'todo', owner: 'Codex', depends: ['copy', 'cart'] },
  ];
  const chain = dependencyChain(all, 'retry');
  assert.deepEqual(chain.map((task) => task.id), ['auth', 'retry', 'copy', 'release']);
  const trace = dependencyTrace(chain, 'retry');
  assert.deepEqual(trace.before, new Set(['auth', 'retry']));
  assert.deepEqual(trace.after, new Set(['retry', 'copy', 'release']));
  assert.deepEqual(dependencyChain(all, 'absent'), []);
  assert.equal(layoutTasks(chain, all).boxes.find((box) => box.task.id === 'release').state, 'waiting');
});

test('a sole focused task is centered on its prerequisites and their arrows use separate ends', () => {
  const required = ['a', 'b', 'c'].map((id) => ({ id, label: id.toUpperCase(), status: 'todo' }));
  const release = { id: 'release', label: 'Release', status: 'todo', depends: ['c', 'a', 'b'] };
  const all = [...required, release];
  const layout = layoutTasks(all, all, { ...size, focusedId: release.id });
  const boxes = new Map(layout.boxes.map((box) => [box.task.id, box]));
  assert.equal(boxes.get('release').y, boxes.get('b').y);
  const ends = layout.edges.map(({ from, to, endOffset }) => {
    const path = edgePath(boxes.get(from), boxes.get(to), layout, endOffset);
    return [from, path.split(' ').at(-1)];
  });
  assert.deepEqual(ends, [['c', '80'], ['a', '60'], ['b', '70']]);
});

test('a dependency cycle from imported data is reported instead of looping', () => {
  const loop = [
    { id: 'a', label: 'A', status: 'todo', depends: ['c'] },
    { id: 'b', label: 'B', status: 'todo', depends: ['a'] },
    { id: 'c', label: 'C', status: 'todo', depends: ['b'] },
  ];
  const layout = layoutTasks(loop, loop, size);
  assert.deepEqual(layout.cycle, ['a', 'c', 'b', 'a']);
  assert.equal(layout.boxes.length, 3);
});

test('arrows run from the right side of a prerequisite to the left side of the task', () => {
  const from = { x: 0, y: 0, width: 100, height: 40 },
    to = { x: 120, y: 50, width: 100, height: 40 };
  assert.equal(edgePath(from, to), 'M100 20 C124 20 96 70 120 70');
});

test('a longer arrow runs along the gap between rows, not behind the tasks it passes', () => {
  const layout = layoutTasks(tasks, tasks, size);
  const box = Object.fromEntries(layout.boxes.map((b) => [b.task.id, b]));
  // auth -> copy skips the column of retry and ship; copy sits in the first row, so the lane is below it.
  const points = edgePoints(box.auth, box.copy, layout);
  assert.deepEqual(points.map((p) => [p.x, p.y]), [[100, 20], [110, 20], [110, 45], [230, 45], [230, 20], [240, 20]]);
  for (const b of layout.boxes)
    assert.ok(!(points[2].y > b.y && points[2].y < b.y + b.height && b.x < 230 && b.x + b.width > 110));
  assert.equal(edgePoints(box.auth, box.retry, layout), null);
  assert.match(edgePath(box.auth, box.copy, layout), /^M100 20 L105 20 Q110 20 110 26 /);
});
