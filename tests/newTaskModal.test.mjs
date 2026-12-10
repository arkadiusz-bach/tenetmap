import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle, quiet } from './render.mjs';

const parts = bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import NewTaskModal from './src/tasks/NewTaskModal.jsx';
export const html = (props) => renderToStaticMarkup(React.createElement(NewTaskModal, props));
`);

const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
  { name: 'Old bot', kind: 'agent', revoked: true },
];

test('NewTaskModal shows required map element notice and free-tasks helper when board.free_tasks is off', async () => {
  const { html } = await parts;
  const project = { id: 'p1', nodes: [{ id: 'n1', label: 'Payments' }], edges: [], tasks: [], board: {} };
  const markup = quiet(() =>
    html({ project, members, me: 'Alex', status: 'todo', values: {}, request() {}, teamRequest() {}, onClose() {} }),
  );
  assert.match(markup, /Required/);
  assert.match(markup, /Allow tasks without a System element/);
  assert.match(markup, /Create task/);
});

test('NewTaskModal omits required map element notice when board.free_tasks is true', async () => {
  const { html } = await parts;
  const project = { id: 'p1', nodes: [], edges: [], tasks: [], board: { free_tasks: true } };
  const markup = quiet(() =>
    html({ project, members, me: 'Alex', status: 'backlog', values: { owner: 'Codex' }, request() {}, teamRequest() {}, onClose() {} }),
  );
  assert.doesNotMatch(markup, /Allow tasks without a System element/);
  assert.match(markup, /aria-label="Assignee: Codex"/);
  assert.match(markup, /aria-label="Status: Backlog"/);
});
