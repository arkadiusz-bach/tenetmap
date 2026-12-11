import test from 'node:test';
import assert from 'node:assert/strict';
import {
  areaOf,
  beforeOf,
  boardColumns,
  columnsOf,
  dropAction,
  filterBoard,
  labelColor,
  labelsKey,
  laneChange,
  lanesOf,
  addDays,
  dueState,
  nextInColumn,
  parseQuick,
  projectLabels,
  queueOrder,
  sortList,
  checklistStats,
  subtaskStats,
  trashFocus,
  DEFAULT_STALE_HOURS,
  matchesQuick,
  staleFor,
  staleHours,
} from '../src/taskBoard.mjs';
import { readFileSync } from 'node:fs';

const board = readFileSync(new URL('../src/TaskBoard.jsx', import.meta.url), 'utf8');
const sliceOf = (text, start, end) => text.slice(text.indexOf(start), text.indexOf(end, text.indexOf(start)));

test('after a restore the focus goes to the Restore now at the row\'s place, or to Close when the trash is empty', () => {
  assert.equal(trashFocus(0, 3), 0, 'the next row moved up');
  assert.equal(trashFocus(2, 2), 1, 'the last row left: the one before it');
  assert.equal(trashFocus(5, 3), 2);
  assert.equal(trashFocus(0, 0), -1, 'nothing left: Close');
  const trash = sliceOf(board, 'function Trash(', '\n}\n');
  assert.match(trash, /trashFocus\(/);
  assert.match(trash, /closeButton\.current/);
  // Escape closes the trash, as it closes the limits.
  assert.match(trash, /if \(event\.key !== 'Escape'\) return;\n\s+event\.stopPropagation\(\);\n\s+onClose\(\);/);
});

test('"Ask for changes" starts in its text and asks before it drops typed feedback', () => {
  const decision = sliceOf(board, 'function Decision(', '\n}\n');
  assert.match(decision, /else if \(kind === 'changes'\) focusText\(\);/);
  assert.match(decision, /if \(kind === 'changes' && feedback\.trim\(\)\) \{\n\s+const yes = await askToConfirm\(/);
  assert.match(decision, /onCancel=\{\(event\) => \{ event\.preventDefault\(\); leave\(\); \}\}/);
  assert.match(decision, /\{confirmDialog\}/);
});

test('several tasks to cancel ask in the selection\'s question; one task (a drop, a row\'s menu) keeps its own form', () => {
  const setStatus = sliceOf(board, 'function setStatus(', '\n  }\n');
  assert.match(setStatus, /dispatchSelection\(\{ type: 'ask', question: \{ kind: 'cancel', ids, status, from: 'status' \} \}\)/);
  assert.doesNotMatch(setStatus, /setCancel\(\{ ids/, 'the selection\'s cancel is no form of its own');
  assert.match(sliceOf(board, 'async function move(', '\n  }\n'), /setCancel\(\{ id: task\.id, lane, focus: focusRef\.current \}\)/);
  // The bar keeps its tools while the reason is asked under it, and the form goes with the question.
  assert.match(board, /const confirm = question && question\.kind !== 'cancel' && \{/);
  assert.match(board, /\{question\?\.kind === 'cancel' && \(\n\s+<CancelForm targets=\{question\.ids\.map/);
  assert.match(board, /onDone=\{\(reason\) => answer\(question, reason\)\} onClose=\{\(\) => dismiss\(question, true\)\}/);
  // Escape closes the question (the form) before it clears the selection.
  const clear = sliceOf(board, "case 'clear':", "case 'next':");
  assert.ok(clear.indexOf('dismiss(selection.question, false)') < clear.indexOf('clearSelection()'));
});

test('after the bar\'s question, Escape or the bar\'s × the focus goes to the first selected task the page still shows', () => {
  // Remembered before the bar, its question or its form leaves the page with the focus on it.
  const remember = sliceOf(board, 'function rememberFocus(', '\n  }\n');
  assert.match(remember, /const wanted = new Set\(about\);/);
  for (const name of ['async function moveAll(', 'async function deleteAll(', 'async function edit(']) {
    assert.match(sliceOf(board, name, '\n  }\n'), /rememberFocus\(focusRef\.current, /, name);
  }
  assert.match(sliceOf(board, 'function clearSelection(', '\n  }\n'),
    /rememberFocus\(focusRef\.current, \[\.\.\.selected\]\);\n\s+settle\(\);\n\s+dispatchSelection\(\{ type: 'clear' \}\);/);
  assert.match(board, /onClear=\{clearSelection\}/);
});

test('removing a filter the address gave takes it out of the address too, in place of the entry', () => {
  const change = sliceOf(board, 'function change(patch) {', '\n  }\n');
  assert.match(change, /if \(patch\.filters\) \{\n\s+const search = addressWithout\(location\.search, patch\.filters\);/);
  assert.match(change, /history\.replaceState\(history\.state, '', /);
  assert.doesNotMatch(change, /pushState/);
});

test('a change of several tasks says what went through and gives the Undo or the Restore of that part', () => {
  for (const name of ['async function moveAll(', 'async function deleteAll(', 'async function edit(']) {
    assert.match(sliceOf(board, name, '\n  }\n'), /report\(outcome, bodies, \{/, name);
  }
  assert.match(sliceOf(board, 'async function deleteAll(', '\n  }\n'), /back: \(body\) => \(\{ action: 'restore', task_id: body\.task_id \}\)/);
  assert.match(sliceOf(board, 'async function edit(', '\n  }\n'), /back: \(body, answer, index\) => withVersion\(edits\[index\]\.back, answer\)/);
  // The Undo of one change names the version the change made, and says when a task changed in the meantime.
  assert.match(sliceOf(board, 'async function move(', '\n  }\n'), /undoMove\(task, \{ status, next, moved, lane, edited \}\)/);
  assert.match(sliceOf(board, 'async function undo(', '\n  }\n'), /report\(await requestAll\(steps\), steps, \{/);
  // The app sends them in order and answers with what went through and the refused one (src/app.jsx).
  const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
  const all = sliceOf(app, 'function teamRequestAll(', '\n  }\n');
  assert.match(all, /answers\.push\(await api\(path, chainVersion\(body, bodies\[index - 1\], answers\[index - 1\]\)\)\);/);
  assert.match(all, /return \{ answers, refused: null \};/);
  assert.match(all, /fail\(error\);\n\s+return \{ answers, refused: \{ index: answers\.length, error \} \};/);
});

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

// The project's data may hold all eight statuses; the board must show every task and keep the old five columns.
const eight = [
  { id: 't', label: 'Idea', status: 'triage' },
  { id: 'k', label: 'Later', status: 'backlog' },
  { id: 'a', label: 'Retry', status: 'todo' },
  { id: 'b', label: 'Auth', status: 'in_progress', owner: 'Codex' },
  { id: 'x', label: 'Stuck', status: 'blocked', owner: 'Codex', depends: ['a'] },
  { id: 'f', label: 'Check', status: 'review', owner: 'Codex' },
  { id: 'd', label: 'Cart', status: 'done' },
  { id: 'z', label: 'Dropped', status: 'canceled', updated_at: '2026-12-02T10:00:00Z' },
];

test('the board shows the five columns, and triage, backlog and canceled only while they hold tasks', () => {
  assert.deepEqual(boardColumns(tasks), ['todo', 'in_progress', 'blocked', 'review', 'done']);
  assert.deepEqual(boardColumns(eight), ['triage', 'backlog', 'todo', 'in_progress', 'blocked', 'review', 'done', 'canceled']);
  assert.deepEqual(boardColumns([{ id: 'z', status: 'canceled' }, { id: 'k', status: 'backlog' }]),
    ['backlog', 'todo', 'in_progress', 'blocked', 'review', 'done', 'canceled']);
  const columns = columnsOf(eight);
  assert.equal(Object.values(columns).flat().length, eight.length, 'no task vanishes');
  for (const task of eight) assert.deepEqual(columns[task.status].map((item) => item.id), [task.id]);
  // A status the app does not know (a newer server) still keeps its tasks in a group, and a column, of their own,
  // after Canceled.
  assert.deepEqual(columnsOf([{ id: 'q', status: 'later' }]).later.map((task) => task.id), ['q']);
  assert.deepEqual(boardColumns([{ id: 'q', status: 'later' }, { id: 'z', status: 'canceled' }, { id: 'p', status: 'archived' }]),
    ['todo', 'in_progress', 'blocked', 'review', 'done', 'canceled', 'archived', 'later']);
  assert.deepEqual(sortList(eight, 'status').map((task) => task.id), ['t', 'k', 'a', 'b', 'x', 'f', 'd', 'z']);
});

test('a dropped card follows the rules of the server for the new statuses too', () => {
  const kind = (id, status, list = eight) => dropAction(eight.find((task) => task.id === id), status, list).kind;
  assert.equal(kind('t', 'todo'), 'move');
  assert.equal(kind('k', 'triage'), 'move');
  assert.equal(kind('a', 'canceled'), 'move', 'a cancel is a move of the board');
  assert.equal(kind('z', 'todo'), 'move', 'a reopen is a move of the board');
  assert.equal(kind('d', 'canceled'), 'refuse');
  assert.equal(kind('z', 'done'), 'refuse');
  assert.equal(kind('f', 'canceled'), 'refuse');
  // The prerequisites of a move to In progress come from the tasks the board passes.
  assert.deepEqual(dropAction(eight[4], 'in_progress', eight), { kind: 'refuse', reason: 'Finish these tasks first: a.' });
  assert.equal(dropAction(eight[4], 'in_progress', eight.map((task) => (task.id === 'a' ? { ...task, status: 'done' } : task))).kind, 'move');
  assert.equal(dropAction(eight[4], 'blocked', eight).kind, 'order');
});

test('a canceled task is closed: not due, not open work', () => {
  const day = '2026-12-05';
  assert.equal(dueState({ status: 'canceled', due: '2026-12-01' }, day), '');
  const list = [
    { id: 'o', status: 'todo', owner: 'Alex' },
    { id: 'c', status: 'canceled', owner: 'Alex' },
    { id: 'u', status: 'canceled' },
    { id: 'g', status: 'canceled', owner: 'Codex' },
  ];
  const ids = (quick) => filterBoard(list, { quick, me: 'Alex', members, day }).map((task) => task.id);
  assert.deepEqual(ids('mine'), ['o']);
  assert.deepEqual(ids('unassigned'), []);
  assert.deepEqual(ids('agents'), []);
  // A canceled subtask is no work left and no work done: it leaves the progress.
  const family = [{ id: 'p' }, { id: 's', parent: 'p', status: 'canceled' }, { id: 'r', parent: 'p', status: 'done' }];
  assert.deepEqual(subtaskStats(family, { id: 'p' }), [1, 1]);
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

test('in the field of new labels Enter adds, Escape drops the typed text and Backspace takes the last label', () => {
  assert.equal(labelsKey({ key: 'Enter' }, 'bug', 0), 'add');
  // Escape with typed text adds nothing and is the field's own: the window around it does not act on it.
  assert.equal(labelsKey({ key: 'Escape' }, 'bu', 2), 'clear');
  assert.equal(labelsKey({ key: 'Escape' }, ' ', 0), 'clear');
  // In an empty field Escape is the window's, as before; while an input method composes, the press is its own.
  assert.equal(labelsKey({ key: 'Escape' }, '', 2), null);
  assert.equal(labelsKey({ key: 'Escape', isComposing: true }, 'bu', 2), null);
  assert.equal(labelsKey({ key: 'Backspace' }, '', 2), 'remove-last');
  assert.equal(labelsKey({ key: 'Backspace' }, '', 0), null);
  assert.equal(labelsKey({ key: 'Backspace' }, 'b', 2), null);
  assert.equal(labelsKey({ key: 'a' }, 'b', 2), null);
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

test('subtasks count their done and open work', () => {
  const family = [
    { id: 'p', status: 'todo' },
    { id: 's1', parent: 'p', status: 'done' },
    { id: 's2', parent: 'p', status: 'in_progress' },
    { id: 's3', parent: 'p', status: 'todo' },
  ];
  assert.deepEqual(subtaskStats(family, family[0]), [1, 3]);
  assert.deepEqual(subtaskStats(family, family[1]), [0, 0]);
});

test('checklist progress counts the ticked items', () => {
  assert.deepEqual(checklistStats({ checklist: [{ done: true }, { done: false }, { done: true }] }), [2, 3]);
  assert.deepEqual(checklistStats({}), [0, 0]);
  assert.deepEqual(checklistStats({ checklist: [] }), [0, 0]);
});

test('a task in progress without an entry in its history for longer than the threshold is without movement', () => {
  const now = Date.parse('2026-12-11T12:00:00Z');
  const hour = 3600000;
  const at = (hours) => new Date(now - hours * hour).toISOString();
  const working = (hours, extra = {}) => ({ id: 'T-1', status: 'in_progress', updated_at: at(hours), ...extra });
  assert.equal(DEFAULT_STALE_HOURS, 24);
  assert.equal(staleFor(working(25), { now }), 25 * hour, 'the default threshold is 24 hours');
  assert.equal(staleFor(working(23), { now }), 0);
  assert.equal(staleFor(working(24), { now }), 0, 'exactly the threshold is not yet longer than it');
  assert.equal(staleFor(working(5), { now, hours: 4 }), 5 * hour, 'the project\'s own threshold');
  assert.equal(staleFor(working(47), { now, hours: 48 }), 0);
  for (const status of ['todo', 'blocked', 'review', 'done', 'backlog']) {
    assert.equal(staleFor(working(100, { status }), { now }), 0, status + ' is never marked');
  }
  assert.equal(staleFor({ status: 'in_progress' }, { now }), 0, 'no time it can read');
  assert.equal(staleFor({ status: 'in_progress', updated_at: 'yesterday' }, { now }), 0);
  // A new entry (a comment, a change, a result) sets updated_at, and the mark is gone.
  assert.equal(staleFor(working(0.1), { now }), 0);
  // The quick filter No movement is the same rule.
  assert.equal(matchesQuick(working(30), 'stale', { now, hours: 24 }), true);
  assert.equal(matchesQuick(working(30), 'stale', { now, hours: 48 }), false);
  assert.equal(matchesQuick(working(30, { status: 'review' }), 'stale', { now, hours: 24 }), false);
});

test('the threshold of work without movement comes from the project, else 24 hours', () => {
  assert.equal(staleHours({ board: { stale_hours: 72 } }), 72);
  assert.equal(staleHours({ board: {} }), 24);
  assert.equal(staleHours(null), 24);
  for (const bad of [0, -5, 8761, 2.5, '72', true]) assert.equal(staleHours({ board: { stale_hours: bad } }), 24, String(bad));
});
