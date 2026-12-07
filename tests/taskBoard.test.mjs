import test from 'node:test';
import assert from 'node:assert/strict';
import {
  areaOf,
  beforeOf,
  columnsOf,
  dropAction,
  filterBoard,
  labelColor,
  laneChange,
  lanesOf,
  addDays,
  dueState,
  nextInColumn,
  parseQuick,
  projectLabels,
  queueOrder,
  sortList,
} from '../src/taskBoard.mjs';

const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
];
const tasks = [
  { id: 'a', label: 'Retry', status: 'todo', rank: 3, priority: 'low', labels: ['Backend'], anchors: ['pay'] },
  { id: 'b', label: 'Auth', status: 'in_progress', owner: 'Codex', rank: 1, anchors: ['auth'] },
  { id: 'c', label: 'Copy', status: 'todo', rank: 2, owner: 'Alex', priority: 'urgent', labels: ['ui', 'backend'] },
  { id: 'd', label: 'Cart', status: 'done', accepted_at: '2026-12-01T10:00:00Z', anchors: ['e1'] },
  { id: 'e', label: 'Ship', status: 'done', accepted_at: '2026-12-03T10:00:00Z' },
  { id: 'f', label: 'Check', status: 'review', owner: 'Codex', reviewer: 'Alex' },
];

test('the queue follows the rank, and tasks without one keep their place', () => {
  assert.deepEqual(queueOrder(tasks).map((task) => task.id).slice(0, 3), ['b', 'c', 'a']);
  assert.deepEqual(queueOrder([{ id: 'x' }, { id: 'y' }]).map((task) => task.id), ['x', 'y']);
  const columns = columnsOf(tasks);
  assert.deepEqual(columns.todo.map((task) => task.id), ['c', 'a']);
  assert.deepEqual(columns.done.map((task) => task.id), ['e', 'd']);
  assert.equal(nextInColumn(tasks, tasks[2]), 'a');
  assert.equal(nextInColumn(tasks, tasks[0]), null);
});

test('a dropped card goes before the task at its place, skipping itself', () => {
  const column = columnsOf(tasks).todo;
  assert.equal(beforeOf(column, 'a', 0), 'c');
  assert.equal(beforeOf(column, 'c', 0), 'a');
  assert.equal(beforeOf(column, 'c', 1), null);
});

test('only an accepted result closes a task', () => {
  const review = tasks[5];
  assert.equal(dropAction(review, 'done').kind, 'accept');
  assert.equal(dropAction(review, 'in_progress').kind, 'changes');
  assert.equal(dropAction(review, 'todo').kind, 'refuse');
  assert.equal(dropAction(tasks[0], 'review').kind, 'refuse');
  assert.equal(dropAction(tasks[0], 'done').kind, 'refuse');
  assert.equal(dropAction(tasks[0], 'in_progress').kind, 'refuse');
  assert.equal(dropAction(tasks[2], 'in_progress').kind, 'move');
  assert.equal(dropAction(tasks[3], 'todo').kind, 'move');
  assert.equal(dropAction(tasks[0], 'todo').kind, 'order');
});

test('filters combine', () => {
  const ids = (filters) => filterBoard(tasks, { me: 'Alex', members, ...filters }).map((task) => task.id);
  assert.deepEqual(ids({ quick: 'waiting' }), ['f']);
  assert.deepEqual(ids({ quick: 'agents' }), ['b', 'f']);
  assert.deepEqual(ids({ quick: 'unassigned' }), ['a']);
  assert.deepEqual(ids({ label: 'BACKEND' }), ['a', 'c']);
  assert.deepEqual(ids({ priority: '-', owner: '-' }), ['d', 'e']);
  assert.deepEqual(ids({ query: 'ui' }), ['c']);
  assert.deepEqual(projectLabels(tasks), ['Backend', 'ui']);
  assert.equal(labelColor('Backend'), labelColor('backend'));
});

test('rows by assignee, priority and map area', () => {
  const byOwner = lanesOf(tasks, 'owner', { me: 'Alex' });
  assert.deepEqual(byOwner.map(([key]) => key), ['Alex', 'Codex', '']);
  const byPriority = lanesOf(tasks, 'priority');
  assert.deepEqual(byPriority.map(([key]) => key), ['urgent', 'low', '']);
  const elements = new Map([
    ['shop', { id: 'shop', label: 'Shop' }],
    ['pay', { id: 'pay', label: 'Payment', parent: 'shop' }],
    ['auth', { id: 'auth', label: 'Authorize', parent: 'pay' }],
    ['e1', { id: 'e1', source: 'auth', target: 'pay' }],
  ]);
  assert.equal(areaOf(tasks[1], elements).label, 'Shop');
  assert.equal(areaOf(tasks[3], elements).label, 'Shop');
  assert.equal(areaOf(tasks[4], elements), null);
  // In the System the area is the service, and an anchor unit:<address> names its element.
  const system = new Map([
    ['system', { id: 'system', label: 'System' }],
    ['u-srv', { id: 'u-srv', label: 'Server', parent: 'system' }],
    ['t-srv-http', { id: 't-srv-http', label: 'HTTP', parent: 'u-srv' }],
    ['f-claim', { id: 'f-claim', label: 'Claim', parent: 't-srv-http' }],
  ]);
  assert.equal(areaOf({ anchors: ['unit:f-claim'] }, system).label, 'Server');
  assert.equal(areaOf({ anchors: ['f-claim'] }, system).label, 'Server');
  assert.equal(areaOf({ anchors: ['unit:f-gone'] }, system), null);
  const byArea = lanesOf(tasks, 'area', { elements });
  assert.deepEqual(byArea.map(([key, , list]) => [key, list.length]), [['shop', 3], ['', 3]]);
  assert.deepEqual(laneChange(tasks[0], 'owner', 'Codex'), { owner: 'Codex' });
  assert.deepEqual(laneChange(tasks[2], 'priority', ''), { priority: null });
  assert.equal(laneChange(tasks[2], 'area', 'x'), null);
  assert.equal(laneChange(tasks[2], 'owner', 'Alex'), null);
});

test('the list sorts by a column and keeps the queue order in ties', () => {
  assert.deepEqual(sortList(tasks, 'priority').map((task) => task.id), ['c', 'a', 'b', 'd', 'e', 'f']);
  assert.deepEqual(sortList(tasks, 'status').map((task) => task.id), ['c', 'a', 'b', 'f', 'd', 'e']);
  assert.deepEqual(sortList(tasks, 'label', true).map((task) => task.id)[0], 'e');
});

test('due days: overdue, today, this week', () => {
  const day = '2026-12-05';
  assert.equal(addDays('2026-12-30', 7), '2027-01-06');
  assert.equal(dueState({ status: 'todo', due: '2026-12-04' }, day), 'overdue');
  assert.equal(dueState({ status: 'todo', due: day }, day), 'today');
  assert.equal(dueState({ status: 'review', due: '2026-12-12' }, day), 'soon');
  assert.equal(dueState({ status: 'todo', due: '2026-12-13' }, day), '');
  assert.equal(dueState({ status: 'done', due: '2026-12-01' }, day), '');
  const dated = [{ id: 'x', status: 'todo', due: '2026-12-01' }, { id: 'y', status: 'todo', due: '2026-12-08' }, { id: 'z', status: 'todo' }];
  const ids = (quick) => filterBoard(dated, { quick, day }).map((task) => task.id);
  assert.deepEqual(ids('overdue'), ['x']);
  assert.deepEqual(ids('week'), ['x', 'y']);
  assert.deepEqual(sortList(dated, 'due').map((task) => task.id), ['x', 'y', 'z']);
});

test('the quick-add line takes labels, a person and a priority', () => {
  assert.deepEqual(parseQuick('Fix #ui login @codex !high #UI', members),
    { labels: ['ui'], owner: 'Codex', priority: 'high', label: 'Fix login' });
  assert.deepEqual(parseQuick('Mail @nobody !soon', members), { labels: [], owner: null, priority: null, label: 'Mail @nobody !soon' });
  assert.equal(parseQuick('x !1', members).priority, 'urgent');
});
