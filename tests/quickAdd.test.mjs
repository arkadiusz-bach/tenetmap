import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle, quiet } from './render.mjs';

// The short form for a new task (src/tasks/QuickAdd.jsx) rendered to HTML on the server side of React.
const parts = bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import QuickAdd from './src/tasks/QuickAdd.jsx';
export const html = (props) => renderToStaticMarkup(React.createElement(QuickAdd, props));
`);

const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
  { name: 'Old bot', kind: 'agent', revoked: true },
  { name: 'Helper', kind: 'agent', internal: true },
];
const ctx = { members, me: 'Alex', project: { id: 'p1', nodes: [], edges: [], board: { free_tasks: true } }, busy: false, setLastAnchor() {} };
const assignee = (markup) => markup.match(/aria-label="Assignee: ([^"]*)"/)[1];

test('a new task starts with the assignee of the filter only when that member can take tasks', async () => {
  const { html } = await parts;
  const form = (owner) => quiet(() => html({ status: 'todo', values: { owner }, ctx, request() {}, onClose() {} }));
  assert.equal(assignee(form('Codex')), 'Codex');
  // A filter can name any owner of a task: a revoked member or an internal one would be refused by the server.
  assert.equal(assignee(form('Old bot')), 'Unassigned');
  assert.equal(assignee(form('Helper')), 'Unassigned');
  assert.equal(assignee(form('Nobody we know')), 'Unassigned');
  assert.equal(assignee(form(undefined)), 'Unassigned');
});
