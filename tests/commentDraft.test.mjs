import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { commentDraft, commentDraftKey } from '../src/tasks/commentDraft.mjs';
import { bundle, quiet } from './render.mjs';

// The comment typed in the task window is a draft of its project and task in the tab's storage: the app's menu, Back
// and another task lead away without asking, and the text waits for the task it was typed for.
function memoryStorage(entries = []) {
  const items = new Map(entries);
  return {
    items,
    getItem: (key) => (items.has(key) ? items.get(key) : null),
    setItem: (key, value) => items.set(key, String(value)),
    removeItem: (key) => items.delete(key),
  };
}

test('every project and task has a key of its own', () => {
  const keys = [
    commentDraftKey('orders', 'ORD-1'),
    commentDraftKey('orders', 'ORD-2'),
    commentDraftKey('billing', 'ORD-1'),
    commentDraftKey('a/b', 'c'),
    commentDraftKey('a', 'b/c'),
  ];
  assert.equal(new Set(keys).size, keys.length);
  assert.equal(commentDraftKey('orders', 'ORD-1'), commentDraftKey('orders', 'ORD-1'));
});

test('a draft lives from the first letter until the comment is sent', () => {
  const storage = memoryStorage();
  const first = commentDraft(storage, 'orders', 'ORD-1');
  assert.equal(first.read(), '', 'no draft yet');
  first.keep('Half a thought');
  assert.equal(commentDraft(storage, 'orders', 'ORD-1').read(), 'Half a thought', 'the window opened again reads it');
  assert.equal(commentDraft(storage, 'orders', 'ORD-2').read(), '', 'another task has its own');
  assert.equal(commentDraft(storage, 'billing', 'ORD-1').read(), '', 'so has the task of another project');
  first.keep('   ');
  assert.equal(storage.items.size, 0, 'a box with nothing but spaces keeps nothing');
  first.keep('Sent soon');
  first.clear();
  assert.equal(first.read(), '', 'a sent comment leaves no draft');
  assert.equal(storage.items.size, 0);
});

test('a tab without storage keeps no draft and fails nothing', () => {
  const refusing = {
    getItem() {
      throw new Error('blocked');
    },
    setItem() {
      throw new Error('blocked');
    },
    removeItem() {
      throw new Error('blocked');
    },
  };
  for (const storage of [null, undefined, refusing]) {
    const draft = commentDraft(storage, 'orders', 'ORD-1');
    assert.doesNotThrow(() => draft.keep('text'));
    assert.doesNotThrow(() => draft.clear());
    assert.equal(draft.read(), '');
  }
});

test('the task window shows the draft of its own task, and the app gives every task a window of its own', async () => {
  const { React, renderToStaticMarkup, TaskModal } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { TaskModal } from './src/TaskPanel.jsx';
export { React, renderToStaticMarkup, TaskModal };
`);
  const tasks = [
    { id: 'ORD-1', label: 'Retry the payment', status: 'todo', updated_at: '2026-12-01T10:00:00Z' },
    { id: 'ORD-2', label: 'Refund', status: 'todo', updated_at: '2026-12-01T10:00:00Z' },
  ];
  const project = { id: 'orders', name: 'Shop', revision: 1, nodes: [], edges: [], tasks, history: [], questions: [], board: {} };
  const storage = memoryStorage([[commentDraftKey('orders', 'ORD-1'), 'Half a thought']]);
  globalThis.sessionStorage = storage;
  try {
    const box = (task) => {
      const html = quiet(() => renderToStaticMarkup(React.createElement(TaskModal, {
        task, project, members: [{ name: 'Alex', kind: 'human' }], me: 'Alex', busy: false, request() {}, onClose() {},
      })));
      return html.match(/<textarea[^>]*aria-label="Comment on the task"[^>]*>([^<]*)<\/textarea>/)?.[1];
    };
    assert.equal(box(tasks[0]), 'Half a thought');
    assert.equal(box(tasks[1]), '', 'the draft does not follow to another task');
  } finally {
    delete globalThis.sessionStorage;
  }
  // The window of another task, or of the same ID in another project, is a new one: nothing typed carries over.
  const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
  assert.match(app, /<TaskModal\n\s+key=\{pid \+ ' ' \+ taskDetail\.id\}\n\s+task=\{taskDetail\}/);
});
