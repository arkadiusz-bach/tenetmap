import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle } from './render.mjs';

// The task picker (src/tasks/TaskPicker.jsx) of "Duplicate of", "Related task" and Triage's duplicate, over a
// project of 5,000 tasks, drawn on the server side of React. The server renderer draws no portal, so here the menu
// draws where it stands (createPortal returns what it is given), into the body of a document that is a plain object.
test('a task picker draws at most 100 tasks, open ones and the newest first, and says how many more match', async () => {
  const { React, ReactDOM, renderToStaticMarkup, TaskPicker } = await bundle(`
import React from 'react';
import ReactDOM from 'react-dom';
import { renderToStaticMarkup } from 'react-dom/server';
import TaskPicker from './src/tasks/TaskPicker.jsx';
export { React, ReactDOM, renderToStaticMarkup, TaskPicker };
`);
  ReactDOM.createPortal = (node) => node;
  // Every tenth task is done; each task changed a minute after the one before it.
  const tasks = Array.from({ length: 5000 }, (_, i) => ({
    id: 'ORD-' + (i + 1),
    label: 'Task ' + (i + 1),
    status: i % 10 ? 'todo' : 'done',
    updated_at: new Date(Date.UTC(2026, 0, 1) + i * 60000).toISOString(),
  }));
  const anchor = { getBoundingClientRect: () => ({ left: 0, top: 0, right: 80, bottom: 20 }) };
  globalThis.document = { body: {} };
  let html;
  try {
    html = renderToStaticMarkup(React.createElement(TaskPicker, {
      anchor, tasks, exclude: ['ORD-5000'], title: 'Duplicate of', onPick() {}, onClose() {},
    }));
  } finally {
    delete globalThis.document;
  }
  const ids = [...html.matchAll(/<span class="sh-menu-hint">([^<]*)</g)].map(([, id]) => id);
  assert.equal(ids.length, 100, 'at most 100 rows');
  assert.deepEqual(ids.slice(0, 3), ['ORD-4999', 'ORD-4998', 'ORD-4997'], 'the newest first; the task itself left out');
  assert.ok(!ids.includes('ORD-4991'), 'a done task comes after the open ones');
  assert.ok(html.replace(/<[^>]+>/g, ' ').includes('4899 more — type to narrow'), 'the rest is a search away');
});
