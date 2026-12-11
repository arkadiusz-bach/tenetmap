import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle } from './render.mjs';

// The changes a member proposes to a task (src/TaskProposals.jsx), rendered on the server side of React inside the
// app's page props (usePage), as the task window shows them.
const load = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { PageProvider } from './src/shell/PageContext.jsx';
import TaskProposals from './src/TaskProposals.jsx';
export { React, renderToStaticMarkup, PageProvider, TaskProposals };
`);

const CLOSED = { at: '2026-12-01T10:00:00Z', by: 'Owner', auto: false };
const project = {
  id: 'p1',
  cycles: [
    { id: 'cy-3', number: 3, name: 'Name', start: '2026-12-14', end: '2026-12-27' },
    { id: 'cy-4', number: 4, start: '2026-11-16', end: '2026-11-29', closed: CLOSED },
  ],
};
const proposed = (changes) => ({ id: 'tp-1', author: 'Codex', time: '2026-12-06T10:00:00Z', state: 'pending', changes });

let parts;
async function render(task, page = { project }) {
  parts ??= await load();
  const { React, renderToStaticMarkup, PageProvider, TaskProposals } = parts;
  const h = React.createElement;
  const proposals = h(TaskProposals, { task, busy: false, request: () => {} });
  return renderToStaticMarkup(page ? h(PageProvider, { value: page }, proposals) : proposals);
}
// Each field of a proposal: its name, the value before and the value after.
const fields = (html) => [...html.matchAll(
  /<dt>([^<]*)<\/dt><dd><span class="tp-value before">([^<]*)<\/span><span class="tp-arrow"[^>]*>→<\/span><span class="tp-value after">([^<]*)<\/span><\/dd>/g,
)].map(([, name, before, after]) => [name, before, after]);

test('a proposed iteration reads as the iteration menu names it: its number and name, or none', async () => {
  const joining = await render({ id: 'ORD-1', status: 'todo', estimate: 3, proposals: [proposed({ cycle: [null, 'cy-3'], estimate: [3, 5] })] });
  assert.deepEqual(fields(joining), [['iteration', 'No iteration', 'Iteration 3 · Name'], ['estimate', '3 points', '5 points']]);
  const leaving = await render({ id: 'ORD-2', status: 'todo', cycle: 'cy-3', proposals: [proposed({ cycle: ['cy-3', null] })] });
  assert.deepEqual(fields(leaving), [['iteration', 'Iteration 3 · Name', 'No iteration']]);
  // A completed iteration is named the same way.
  const moving = await render({ id: 'ORD-3', status: 'todo', cycle: 'cy-4', proposals: [proposed({ cycle: ['cy-4', 'cy-3'] })] });
  assert.deepEqual(fields(moving), [['iteration', 'Iteration 4', 'Iteration 3 · Name']]);
  assert.doesNotMatch(joining + leaving + moving, /cy-3|cy-4/, 'no ID of an iteration the project has');
});

test('an iteration the project no longer has reads "(deleted)", as in the history', async () => {
  const gone = await render({ id: 'ORD-4', status: 'todo', cycle: 'cy-3', proposals: [proposed({ cycle: ['cy-3', 'cy-9a8b7c6d'] })] });
  assert.deepEqual(fields(gone), [['iteration', 'Iteration 3 · Name', '(deleted)']]);
  // A project left without any iteration has none of them either.
  const none = await render({ id: 'ORD-4', status: 'todo', proposals: [proposed({ cycle: [null, 'cy-3'] })] },
    { project: { id: 'p1' } });
  assert.deepEqual(fields(none), [['iteration', 'No iteration', '(deleted)']]);
  // Outside the app's page props nothing names the iterations: their IDs show, and none still reads as none.
  const alone = await render({ id: 'ORD-5', status: 'todo', proposals: [proposed({ cycle: [null, 'cy-3'] })] }, null);
  assert.deepEqual(fields(alone), [['iteration', 'No iteration', 'cy-3']]);
});

test('a proposed text of the task shows as a diff: the description side by side, the title inline, words marked (TEN-133)', async () => {
  const before = ['## Goal', 'The server is in Go.', 'Keep the API.', 'One more line.', 'Last line.'].join('\n');
  const after = ['## Goal', 'The server is in Go and Python is gone.', 'Keep the API.', 'One more line.', 'Last line.'].join('\n');
  const html = await render({
    id: 'T-10', status: 'todo', label: 'Roadmap', description: before,
    proposals: [proposed({ label: ['Roadmap', 'Roadmap: server in Go'], description: [before, after] })],
  });
  assert.match(html, /<table class="td-table td-split">/, 'the description is a side-by-side diff');
  assert.match(html, /class="td-word td-ins-word">and Python is gone<\/span>/, 'the added words are marked');
  assert.match(html, /class="td-inline"/, 'the short title shows inline');
  assert.match(html, /class="td-word td-ins-word">: server in Go<\/span>/);
  assert.doesNotMatch(html, /line-through|<s>/, 'nothing struck through');
});
