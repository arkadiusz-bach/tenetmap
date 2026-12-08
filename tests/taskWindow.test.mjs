import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  cancelInfo, editRequest, editValid, editValues, escapeStep, formChanges, iterationChoices, planChoices, reopenTarget,
  savedVersion, statusChoices,
} from '../src/tasks/taskWindow.mjs';
import { STATUSES, moveAllowed } from '../src/tasks/status.mjs';
import { bundle, quiet } from './render.mjs';

const tasks = [
  { id: 'ORD-1', status: 'todo', owner: 'Codex', depends: ['ORD-2'] },
  { id: 'ORD-2', status: 'canceled' },
  { id: 'ORD-3', status: 'todo', depends: ['ORD-4'] },
  { id: 'ORD-4', status: 'in_progress' },
];
const offered = (task, list = tasks) => statusChoices(task, list).map((choice) => choice.status);

test('the status menu offers exactly the moves the server allows', () => {
  // A canceled prerequisite counts as finished: ORD-1 may start.
  assert.deepEqual(offered(tasks[0]), ['triage', 'backlog', 'todo', 'in_progress', 'blocked', 'canceled']);
  assert.deepEqual(offered({ ...tasks[2], owner: 'Codex' }), ['triage', 'backlog', 'todo', 'blocked', 'canceled'],
    'a prerequisite still in progress');
  assert.deepEqual(offered({ id: 'X', status: 'todo' }), ['triage', 'backlog', 'todo', 'blocked', 'canceled'],
    'nobody to work on it');
  assert.deepEqual(offered({ id: 'X', status: 'review', owner: 'Codex' }), ['in_progress', 'review', 'done']);
  assert.deepEqual(offered({ id: 'X', status: 'done', owner: 'Codex' }),
    ['triage', 'backlog', 'todo', 'in_progress', 'blocked', 'done']);
  assert.deepEqual(offered({ id: 'X', status: 'canceled' }), ['triage', 'backlog', 'todo', 'blocked', 'canceled']);
  // Every pair, against the mirror of team.MoveTask: nothing more, nothing less.
  for (const from of STATUSES) {
    for (const owner of [null, 'Codex']) {
      const task = { id: 'X', status: from, owner, depends: ['ORD-4'] };
      const allowed = STATUSES.filter((to) => moveAllowed(task, to, { tasks }).ok);
      assert.deepEqual(offered(task), allowed, from + (owner ? ' with an assignee' : ''));
    }
  }
});

test('each choice says what the move is, the current status marked', () => {
  const review = statusChoices({ id: 'X', status: 'review', owner: 'Codex' }, tasks);
  assert.deepEqual(review.map(({ status, kind, current }) => [status, kind, current]),
    [['in_progress', 'changes', false], ['review', 'move', true], ['done', 'accept', false]]);
  const canceled = statusChoices({ id: 'X', status: 'canceled' }, tasks);
  assert.equal(canceled.find((choice) => choice.status === 'todo').kind, 'reopen');
  assert.equal(statusChoices(tasks[0], tasks).find((choice) => choice.status === 'canceled').kind, 'cancel');
});

test('iterations and milestones of the project, with None first', () => {
  const project = {
    cycles: [{ id: 'cy-2', number: 2, name: 'Payments', start: '2026-12-08' }, { id: 'cy-1', number: 1, start: '2026-11-24' }],
    milestones: [{ id: 'ms-1', name: 'Beta' }],
  };
  const cycles = planChoices(project, 'cycle', 'cy-2');
  assert.deepEqual(cycles.map((choice) => [choice.value, choice.label, choice.checked]),
    [[null, 'No iteration', false], ['cy-1', 'Iteration 1', false], ['cy-2', 'Iteration 2 · Payments', true]]);
  const milestones = planChoices(project, 'milestone', null);
  assert.deepEqual(milestones.map((choice) => [choice.value, choice.label, choice.checked]),
    [[null, 'No milestone', true], ['ms-1', 'Beta', false]]);
  assert.deepEqual(planChoices({}, 'cycle', 'cy-gone').map((choice) => [choice.value, choice.label, choice.checked]),
    [[null, 'No iteration', false], ['cy-gone', '(deleted)', true]], 'an iteration that is gone still shows, as deleted');
});

// Completed iterations: the server's close leaves its record on them (closed) and gives them no more tasks.
const CLOSED = { at: '2026-12-01T10:00:00Z', by: 'Owner', auto: false };
const PLANNED = {
  cycles: [
    { id: 'cy-3', number: 3, name: 'Launch', start: '2026-12-14', end: '2026-12-27' },
    { id: 'cy-1', number: 1, start: '2026-11-16', end: '2026-11-29', closed: CLOSED },
    { id: 'cy-2', number: 2, name: 'Payments', start: '2026-11-30', end: '2026-12-13', closed: { ...CLOSED, auto: true } },
    { id: 'cy-4', number: 4, start: '2026-12-28', end: '2027-01-10' },
  ],
};

test('a completed iteration is no choice: only the task that has it sees it, checked and out of reach', () => {
  const rows = (value) => planChoices(PLANNED, 'cycle', value)
    .map((choice) => [choice.value, choice.label, choice.checked, Boolean(choice.disabled)]);
  assert.deepEqual(rows(null), [
    [null, 'No iteration', true, false], ['cy-3', 'Iteration 3 · Launch', false, false], ['cy-4', 'Iteration 4', false, false],
  ]);
  assert.deepEqual(rows('cy-2'), [
    [null, 'No iteration', false, false], ['cy-2', 'Iteration 2 · Payments', true, true],
    ['cy-3', 'Iteration 3 · Launch', false, false], ['cy-4', 'Iteration 4', false, false],
  ]);
  assert.deepEqual(rows('cy-4'), [
    [null, 'No iteration', false, false], ['cy-3', 'Iteration 3 · Launch', false, false], ['cy-4', 'Iteration 4', true, false],
  ]);
});

test('the iterations tasks can be given, for tasks that share one or not', () => {
  const rows = (value) => iterationChoices(PLANNED, value)
    .map((choice) => [choice.value, choice.checked, Boolean(choice.disabled)]);
  assert.deepEqual(rows(undefined), [['cy-3', false, false], ['cy-4', false, false]], 'tasks in different iterations');
  assert.deepEqual(rows(null), [['cy-3', false, false], ['cy-4', false, false]], 'tasks in none');
  assert.deepEqual(rows('cy-4'), [['cy-3', false, false], ['cy-4', true, false]]);
  assert.deepEqual(rows('cy-1'), [['cy-1', true, true], ['cy-3', false, false], ['cy-4', false, false]]);
  assert.deepEqual(rows('cy-gone'), [['cy-3', false, false], ['cy-4', false, false], ['cy-gone', true, false]]);
  assert.deepEqual(iterationChoices({}, null), [], 'a project without iterations');
  assert.deepEqual(iterationChoices(null, undefined), []);
});

test('a reopened task goes back to where it was before the cancel, when it may', () => {
  const history = [
    { event: 'task_canceled', task_id: 'X', before: 'in_progress' },
    { event: 'task_canceled', task_id: 'Y', before: 'backlog' },
  ];
  assert.equal(reopenTarget({ id: 'X', status: 'canceled', owner: 'Codex' }, history, tasks), 'in_progress');
  assert.equal(reopenTarget({ id: 'X', status: 'canceled' }, history, tasks), 'todo', 'nobody to work on it any more');
  assert.equal(reopenTarget({ id: 'Y', status: 'canceled' }, history, tasks), 'backlog');
  assert.equal(reopenTarget({ id: 'Z', status: 'canceled' }, history, tasks), 'todo', 'no cancel in the history');
  assert.equal(reopenTarget({ id: 'X', status: 'done', owner: 'Codex' }, history, tasks), 'todo');
  assert.equal(reopenTarget({ id: 'X', status: 'todo' }, history, tasks), null, 'an open task is not reopened');
});

test('who canceled a task, when, why, and what it duplicates', () => {
  const history = [
    { event: 'task_canceled', task_id: 'X', before: 'todo', reason: 'First try', time: '2026-12-01T10:00:00Z' },
    { event: 'task_reopened', task_id: 'X', before: 'canceled', after: 'todo' },
    { event: 'task_canceled', task_id: 'X', before: 'todo', duplicate_of: 'ORD-3', reason: 'Same as ORD-3' },
    { event: 'task_canceled', task_id: 'Y', before: 'todo', reason: 'Not this one' },
  ];
  const task = { id: 'X', status: 'canceled', canceled_by: 'Alex', canceled_at: '2026-12-02T10:00:00Z', duplicate_of: 'ORD-3' };
  assert.deepEqual(cancelInfo(task, history), { by: 'Alex', at: '2026-12-02T10:00:00Z', reason: 'Same as ORD-3', duplicateOf: 'ORD-3' });
  assert.deepEqual(cancelInfo({ id: 'Q', status: 'canceled' }, history), { by: '', at: '', reason: '', duplicateOf: '' });
  assert.equal(cancelInfo({ ...task, status: 'todo' }, history), null);
});

test('Escape in an inline editor closes it, asks first when typed text would be lost, and goes back from the question', () => {
  assert.equal(escapeStep({}), 'close', 'nothing typed: the editor closes, the window stays');
  assert.equal(escapeStep({ dirty: true }), 'ask', 'typed text that is not saved: ask first');
  assert.equal(escapeStep({ dirty: true, asking: true }), 'stay', 'Escape on the question: back to editing');
  assert.equal(escapeStep({ asking: true }), 'stay');
  // ProseMirror, the text of the description, the criterion and a comment, prevents the default of every Escape it
  // sees and uses none: that press is still the editor's.
  assert.equal(escapeStep({ prevented: true, fromText: true }), 'close');
  assert.equal(escapeStep({ prevented: true, fromText: true, dirty: true }), 'ask');
  assert.equal(escapeStep({ prevented: true }), 'ignore', 'another part of the editor used the press');
  assert.equal(escapeStep(), 'close');
});

test('the Edit form sends only what the person changed, under the version it opened at', () => {
  const opened = {
    id: 'ORD-1', label: 'Retry', owner: 'Codex', labels: ['api'], anchors: ['pay'],
    checklist: [{ id: 'c1', text: 'Write the test', done: false }], updated_at: '2026-12-06T10:00:00Z',
  };
  const values = editValues(opened);
  assert.deepEqual(Object.keys(values),
    ['label', 'description', 'criteria', 'owner', 'reviewer', 'priority', 'labels', 'anchors', 'depends', 'checklist', 'start', 'due', 'parent']);
  assert.deepEqual(formChanges(values, values), {}, 'an untouched form changes nothing');
  // An agent ticks the item and adds a label while the person fixes the title: the live task moves on, the form's
  // snapshot does not, so only the title is sent, and under the version the form opened at.
  const live = {
    ...opened, labels: ['api', 'backend'], checklist: [{ ...opened.checklist[0], done: true }], updated_at: '2026-12-06T10:05:00Z',
  };
  const form = { ...values, label: 'Retry the payment' };
  const base = { values, version: opened.updated_at };
  assert.deepEqual(formChanges(base.values, form), { label: 'Retry the payment' });
  assert.deepEqual(editRequest(base, form, live.updated_at),
    { values: { label: 'Retry the payment' }, expected_updated_at: '2026-12-06T10:00:00Z' });
  assert.deepEqual(formChanges(editValues(live), form), { label: 'Retry the payment', labels: ['api'], checklist: opened.checklist },
    'against the live task the form would send the old labels and checklist back');
  // Lists count by their content; a list put back as it was is no change.
  assert.deepEqual(formChanges(values, { ...values, labels: ['api'] }), {});
  assert.deepEqual(formChanges(values, { ...values, anchors: [] }), { anchors: [] });
  // After a refusal the form keeps the person's changes; the next Save is their answer to the server's message
  // ("look at it again and repeat the change") and goes over the newest version.
  assert.deepEqual(editRequest({ values, version: null }, form, live.updated_at),
    { values: { label: 'Retry the payment' }, expected_updated_at: '2026-12-06T10:05:00Z' });
});

test('an inline editor saves under the version it opened at, and after a refusal under the newest one', () => {
  assert.equal(savedVersion('2026-12-06T10:00:00Z', '2026-12-06T10:05:00Z'), '2026-12-06T10:00:00Z');
  assert.equal(savedVersion(null, '2026-12-06T10:05:00Z'), '2026-12-06T10:05:00Z');
  const app = readFileSync(new URL('../src/TaskPanel.jsx', import.meta.url), 'utf8');
  for (const field of ['title', 'description', 'criteria']) {
    assert.match(app, new RegExp(`openedAt\\.current\\.${field} = task\\.updated_at;`), field + ' keeps the version it opened at');
  }
});

test('in a project with free tasks the Edit form saves a task without map elements', async () => {
  // The server's checkAnchors takes a task with no map elements when board.free_tasks is on.
  assert.equal(editValid({ label: 'Retry', anchors: [] }, { free_tasks: true }), true);
  assert.equal(editValid({ label: 'Retry', anchors: [] }, {}), false);
  assert.equal(editValid({ label: 'Retry', anchors: [] }, undefined), false);
  assert.equal(editValid({ label: 'Retry', anchors: ['pay'] }, {}), true);
  assert.equal(editValid({ label: '   ', anchors: ['pay'] }, { free_tasks: true }), false, 'a title is still needed');
  const { React, renderToStaticMarkup, TaskEditor } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { TaskEditor } from './src/TaskPanel.jsx';
export { React, renderToStaticMarkup, TaskEditor };
`);
  const form = (board) => quiet(() => renderToStaticMarkup(React.createElement(TaskEditor, {
    task: { id: 'ORD-1', label: 'Retry', status: 'todo', updated_at: '2026-12-06T10:00:00Z' },
    project: { id: 'orders', nodes: [{ id: 'pay', label: 'Payment' }], edges: [], tasks: [], board },
    members: [], me: 'Alex', busy: false, returnTo: { current: null }, onSave() {}, onCancel() {}, onDelete() {},
  })));
  const rule = /A task needs at least one place on the map\./;
  assert.doesNotMatch(form({ free_tasks: true }), rule, 'no such rule in a project with free tasks');
  assert.match(form({}), rule);
});
