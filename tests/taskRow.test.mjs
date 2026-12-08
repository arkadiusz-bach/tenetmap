import test from 'node:test';
import assert from 'node:assert/strict';
import { DEFAULT_SHOW, dueState, shownLabels, subtaskProgress } from '../src/tasks/taskRow.mjs';
import { bundle } from './render.mjs';

test('the due day of an open task: overdue, today, within a week, or nothing to say', () => {
  const day = '2026-12-05';
  assert.equal(dueState({ status: 'todo' }, day), '');
  assert.equal(dueState({ status: 'todo', due: '2026-12-04' }, day), 'overdue');
  assert.equal(dueState({ status: 'blocked', due: day }, day), 'today');
  assert.equal(dueState({ status: 'review', due: '2026-12-12' }, day), 'soon');
  assert.equal(dueState({ status: 'todo', due: '2026-12-13' }, day), '');
  assert.equal(dueState({ status: 'triage', due: '2026-12-31' }, '2026-12-28'), 'soon', 'across the end of a month');
  assert.equal(dueState({ status: 'done', due: '2026-12-01' }, day), '', 'a closed task is never late');
  assert.equal(dueState({ status: 'canceled', due: '2026-12-01' }, day), '');
});

test('sub-task progress counts done sub-tasks of the open and done ones, canceled ones aside', () => {
  const tasks = [
    { id: 'p', status: 'todo' },
    { id: 'a', parent: 'p', status: 'done' },
    { id: 'b', parent: 'p', status: 'in_progress' },
    { id: 'c', parent: 'p', status: 'canceled' },
    { id: 'd', parent: 'p', status: 'triage' },
    { id: 'e', parent: 'a', status: 'done' },
  ];
  assert.deepEqual(subtaskProgress(tasks[0], tasks), { done: 1, total: 3 });
  assert.deepEqual(subtaskProgress(tasks[1], tasks), { done: 1, total: 1 });
  assert.deepEqual(subtaskProgress(tasks[2], tasks), { done: 0, total: 0 });
  assert.deepEqual(subtaskProgress(tasks[0], []), { done: 0, total: 0 });
  assert.deepEqual(subtaskProgress(tasks[0], undefined), { done: 0, total: 0 });
  // The index is kept per list of tasks: a new list (the next poll) is read anew.
  const next = tasks.map((task) => (task.id === 'b' ? { ...task, status: 'done' } : task));
  assert.deepEqual(subtaskProgress(next[0], next), { done: 2, total: 3 });
  assert.deepEqual(subtaskProgress(tasks[0], tasks), { done: 1, total: 3 });
});

test('the row and the board cards share one due-day rule and one sub-task rule', async () => {
  const board = await import('../src/taskBoard.mjs');
  assert.equal(dueState, board.dueState, 'one due-day rule');
  assert.equal(subtaskProgress, board.subtaskProgress, 'one sub-task rule');
  const tasks = [
    { id: 'p', status: 'todo' },
    { id: 'a', parent: 'p', status: 'done' },
    { id: 'b', parent: 'p', status: 'blocked' },
    { id: 'c', parent: 'p', status: 'canceled' },
    { id: 'e', parent: 'a', status: 'review' },
  ];
  for (const task of tasks) {
    const { done, total } = subtaskProgress(task, tasks);
    assert.deepEqual(board.subtaskStats(tasks, task), [done, total], task.id);
  }
});

test('a row shows at most two labels and how many more there are', () => {
  assert.deepEqual(shownLabels(['ui', 'api', 'db', 'ops']), { shown: ['ui', 'api'], more: 2 });
  assert.deepEqual(shownLabels(['ui', 'api']), { shown: ['ui', 'api'], more: 0 });
  assert.deepEqual(shownLabels(['ui', 'api', 'db'], 1), { shown: ['ui'], more: 2 });
  assert.deepEqual(shownLabels(undefined), { shown: [], more: 0 });
  assert.deepEqual(shownLabels([], 2), { shown: [], more: 0 });
});

test('the default columns of a row', () => {
  assert.deepEqual(DEFAULT_SHOW, ['labels', 'cycle', 'milestone', 'estimate', 'subtasks', 'due', 'assignee']);
});

const parts = bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import TaskRow from './src/tasks/TaskRow.jsx';
export const html = (props) => renderToStaticMarkup(React.createElement(TaskRow, props));
`);
const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
];
const project = {
  id: 'orders',
  cycles: [{ id: 'cy1', number: 3, start: '2026-12-01', end: '2026-12-14' }, { id: 'cy2', number: 4, name: 'Launch', start: '2026-12-15', end: '2026-12-28' }],
  milestones: [{ id: 'ms1', name: 'Beta' }],
  tasks: [
    { id: 'ORD-7', label: 'Retry the payment', status: 'in_progress' },
    { id: 'ORD-8', parent: 'ORD-7', status: 'done' },
    { id: 'ORD-9', parent: 'ORD-7', status: 'todo' },
  ],
};
const full = {
  id: 'ORD-7', label: 'Retry the payment', status: 'in_progress', priority: 'high', owner: 'Codex',
  labels: ['backend', 'payments', 'urgent-fix'], cycle: 'cy1', milestone: 'ms1', estimate: 3, due: '2000-01-01',
};
const text = (markup) => markup.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();

test('a row shows the task left to right, and only what it has', async () => {
  const { html } = await parts;
  const row = html({ task: full, members, project, onOpen() {} });
  assert.match(row, /^<div role="row" class="tk-row" data-task-id="ORD-7"/);
  const open = row.match(/<button type="button" class="tk-open"[^>]*>(.*)<\/button>/s)[1];
  const order = ['aria-label="High"', '>ORD-7<', 'aria-label="In progress"', 'Retry the payment', '>backend<', '>payments<',
    '+1', 'Iteration 3', 'Beta', '3 points', '1/2', 'tk-due overdue', 'tavatar agent'];
  let at = -1;
  for (const part of order) {
    const next = open.indexOf(part, at + 1);
    assert.ok(next > at, part + ' comes next');
    at = next;
  }
  assert.ok(text(open).includes('Codex'), 'the assignee has a name for screen readers');
  assert.ok(!row.includes('tk-check'), 'no check box without onSelect');

  // An iteration shows its number and its name, as a card of the board does; without a project, no iteration,
  // milestone or sub-tasks can be named.
  assert.ok(html({ task: { ...full, cycle: 'cy2' }, members, project, onOpen() {} }).includes('Iteration 4 · Launch'));
  const bare = text(html({ task: full, members, onOpen() {} }));
  assert.ok(!bare.includes('Iteration') && !bare.includes('Beta') && !bare.includes('1/2'));

  const minimal = html({ task: { id: 'ORD-1', label: 'Plain', status: 'todo' }, members, onOpen() {} });
  assert.equal(text(minimal), 'ORD-1 Plain Unassigned', 'the ID, the title and the empty avatar: no empty chips');
  assert.match(minimal, /aria-label="No priority"/);
  assert.match(minimal, /aria-label="To do"/);
});

test('a task without an assignee draws the empty avatar of the cards, so the due days of the rows line up', async () => {
  const { html } = await parts;
  const open = (row) => row.match(/<button type="button" class="tk-open"[^>]*>(.*)<\/button>/s)[1];
  const unassigned = open(html({ task: { ...full, owner: null }, members, project, onOpen() {} }));
  assert.match(unassigned, /<span class="tk-due overdue"[^>]*>[^<]*<\/span><span class="tavatar none" style="width:18px;height:18px" aria-hidden="true"><\/span><span class="tk-sr">Unassigned<\/span>$/);
  const assigned = open(html({ task: full, members, project, onOpen() {} }));
  assert.match(assigned, /<span class="tk-due overdue"[^>]*>[^<]*<\/span><span class="tavatar agent" style="width:18px;height:18px"[^>]*>.*<\/span><span class="tk-sr">Codex<\/span>$/s);
  // Without the assignee column there is no avatar at all.
  assert.ok(!html({ task: { ...full, owner: null }, members, project, show: ['due'], onOpen() {} }).includes('tavatar'));
});

test('show picks the columns of a row', async () => {
  const { html } = await parts;
  const only = text(html({ task: full, members, project, show: ['estimate'], onOpen() {} }));
  assert.ok(only.includes('3 points'));
  for (const hidden of ['backend', 'Iteration 3', 'Beta', '1/2', 'Codex']) assert.ok(!only.includes(hidden), hidden);
  assert.ok(text(html({ task: { ...full, estimate: 1 }, members, project, show: ['estimate'], onOpen() {} })).includes('1 point'));
});

test('a row marks focus, selection, depth and closed work', async () => {
  const { html } = await parts;
  const row = html({ task: full, members, project, focused: true, selected: true, depth: 2, onOpen() {}, onSelect() {},
    trailing: 'MORE' });
  assert.match(row, /class="tk-row focused selected"/);
  assert.match(row, /aria-selected="true"/);
  assert.match(row, /--tk-depth:2/);
  assert.match(row, /<input type="checkbox"[^>]*checked=""/);
  assert.ok(row.endsWith('<div role="gridcell" class="tk-trailing">MORE</div></div>'));
  assert.match(html({ task: { ...full, status: 'done' }, members, onOpen() {} }), /class="tk-title closed"/);
  assert.match(html({ task: { ...full, status: 'canceled' }, members, onOpen() {} }), /class="tk-title closed canceled"/);
  // A closed task is never shown as late.
  assert.ok(!html({ task: { ...full, status: 'done' }, members, onOpen() {} }).includes('overdue'));
  // An ID shows as it is, an old one or an agent's own too: a key glued on would name a task nothing knows.
  assert.ok(text(html({ task: { id: '12', label: 'Old', status: 'todo' }, members, onOpen() {} })).startsWith('12 Old'));
  assert.ok(text(html({ task: { id: 't-cart', label: 'Cart', status: 'todo' }, members, onOpen() {} })).startsWith('t-cart Cart'));
  assert.ok(text(html({ task: full, members, show: [], onOpen() {} })).startsWith('ORD-7 '));
});

test('My tasks shows the IDs of every project as they are: the group names the project', async () => {
  const { readFileSync } = await import('node:fs');
  const page = readFileSync(new URL('../src/tasks/MyTasksPage.jsx', import.meta.url), 'utf8');
  const row = readFileSync(new URL('../src/tasks/TaskRow.jsx', import.meta.url), 'utf8');
  assert.ok(!page.includes('projectKey'), 'no key passed to the rows');
  assert.ok(!row.includes('projectKey'), 'the row has no key to glue on');
});
