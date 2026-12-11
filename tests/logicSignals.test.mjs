// Signals of the logic tasks change (TEN-72): the open drafts of logic by task and by scenario, the counts on a task's
// card and the dot by a scenario.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bundle } from './render.mjs';

let parts;
const load = async () => (parts ??= await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { logicChanges, logicTotals } from './src/logicSignals.mjs';
import TaskSignals from './src/tasks/TaskSignals.jsx';
import { ChangedBy } from './src/ScenarioMapPage.jsx';
export { React, renderToStaticMarkup, logicChanges, logicTotals, TaskSignals, ChangedBy };
`));

const drafts = [
  { id: 'a', status: 'pending', task_id: 'TEN-1', logic_source: [{}], scenarios: [{ id: 'zam', label: 'Zamówienie', added: 1, changed: 2 }] },
  { id: 'b', status: 'pending', task_id: 'TEN-2', logic_source: [{}], scenarios: [{ id: 'zam', label: 'Zamówienie', removed: 1 }, { id: 'pl', label: 'Płatność', added: 3 }] },
  { id: 'c', status: 'pending', logic_source: [{}], scenarios: [{ id: 'pl', label: 'Płatność' }] },
  { id: 'd', status: 'approved', task_id: 'TEN-3', logic_source: [{}], scenarios: [{ id: 'zam' }] },
  { id: 'e', status: 'pending', task_id: 'TEN-4', scenarios: [{ id: 'zam' }] },
];

test('open drafts of logic by task and by scenario; main is the empty task, decided drafts and other drafts are left out', async () => {
  const { logicChanges, logicTotals } = await load();
  const { byTask, byScenario } = logicChanges(drafts);
  assert.deepEqual([...byTask.keys()], ['TEN-1', 'TEN-2']);
  assert.deepEqual(byScenario.get('zam'), ['TEN-1', 'TEN-2']);
  assert.deepEqual(byScenario.get('pl'), ['TEN-2', '']);
  assert.deepEqual(logicTotals(byTask.get('TEN-2')), { added: 3, changed: 0, removed: 1 });
});

test('a task card counts the nodes its branch changes and leads to the logic of that task', async () => {
  const { React, renderToStaticMarkup, logicChanges, TaskSignals } = await load();
  const ctx = { me: 'Arek', logic: logicChanges(drafts).byTask, project: { id: 'tenetmap' } };
  const html = renderToStaticMarkup(React.createElement(TaskSignals, { task: { id: 'TEN-1', status: 'in_progress' }, ctx }));
  assert.ok(html.includes('board-chip logic') && html.includes('+1') && html.includes('~2') && !html.includes('−'));
  assert.ok(html.includes('src=tasks%3ATEN-1') && html.includes('scenario=zam'));
  const none = renderToStaticMarkup(React.createElement(TaskSignals, { task: { id: 'TEN-9', status: 'todo' }, ctx }));
  assert.equal(none, '');
});

test('the dot by a scenario names the tasks, and main', async () => {
  const { React, renderToStaticMarkup, ChangedBy } = await load();
  const html = renderToStaticMarkup(React.createElement(ChangedBy, { tasks: ['TEN-2', ''], words: true }));
  assert.ok(html.includes('scm-changed-dot') && html.includes('changed by TEN-2, main'));
});

test('a card of work in progress without movement says for how long, after the project\'s threshold (t-jakosc-zadan)', async () => {
  const { React, renderToStaticMarkup, TaskSignals } = await load();
  const now = Date.parse('2026-12-11T12:00:00Z');
  const at = (hours) => new Date(now - hours * 3600000).toISOString();
  const render = (task, board) => renderToStaticMarkup(React.createElement(TaskSignals, { task, ctx: { me: 'Arek', now, project: { id: 'p', board } } }));
  const old = render({ id: 'T-1', status: 'in_progress', updated_at: at(75) });
  assert.ok(old.includes('board-chip stale') && old.includes('No movement for 3 days'), old);
  assert.ok(render({ id: 'T-1', status: 'in_progress', updated_at: at(30) }).includes('No movement for 1 day'));
  assert.ok(render({ id: 'T-1', status: 'in_progress', updated_at: at(5) }, { stale_hours: 4 }).includes('No movement for 5 h'));
  assert.equal(render({ id: 'T-1', status: 'in_progress', updated_at: at(30) }, { stale_hours: 48 }), '', 'under the threshold: quiet');
  assert.equal(render({ id: 'T-1', status: 'in_progress', updated_at: at(1) }), '', 'a fresh entry: quiet');
  assert.equal(render({ id: 'T-1', status: 'blocked', updated_at: at(300) }), '', 'only work in progress');
});
