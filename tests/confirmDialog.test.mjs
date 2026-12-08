import test from 'node:test';
import assert from 'node:assert/strict';
import { createConfirm, firstFocus } from '../src/shell/confirmDialog.mjs';
import { bundle } from './render.mjs';

// The app's own confirmation (src/shell/ConfirmDialog.jsx) in place of window.confirm: a question resolves true or
// false, one question at a time, and the dialog names itself, carries the title as its name and has two buttons.

test('a question resolves true when it is confirmed and false when it is cancelled', async () => {
  const shown = [];
  const asker = createConfirm((question) => shown.push(question));
  const first = asker.ask({ title: 'Delete the task?', confirmLabel: 'Delete', danger: true });
  assert.deepEqual(shown, [{ id: 1, question: { title: 'Delete the task?', confirmLabel: 'Delete', danger: true } }]);
  asker.answer(true);
  assert.equal(await first, true);
  assert.equal(shown.at(-1), null, 'the dialog goes once the question is answered');

  const second = asker.ask({ title: 'Sign Codex out on the server?', confirmLabel: 'Sign out' });
  assert.equal(shown.at(-1).id, 2, 'every question is a dialog of its own');
  asker.answer(false);
  assert.equal(await second, false);
});

test('only a confirmation counts as yes, and a question is answered once', async () => {
  const asker = createConfirm(() => {});
  const asked = asker.ask({ title: 'Remove the token?', confirmLabel: 'Remove the token' });
  asker.answer('yes');
  asker.answer(true);
  assert.equal(await asked, false, 'the first answer counts, and only true is a yes');
  let changes = 0;
  const quiet = createConfirm(() => changes++);
  quiet.answer(true);
  assert.equal(changes, 0, 'an answer without a question changes nothing');
});

test('a new question answers the open one with no, and so does a dialog that goes away unanswered', async () => {
  const shown = [];
  const asker = createConfirm((question) => shown.push(question));
  const first = asker.ask({ title: 'Delete this comment?', confirmLabel: 'Delete', danger: true });
  const second = asker.ask({ title: 'Accept the result without reading it?', confirmLabel: 'Accept the result' });
  assert.equal(await first, false);
  assert.deepEqual(shown.map((item) => item && item.id), [1, null, 2]);
  asker.answer(false);
  assert.equal(await second, false);
});

test('a danger question starts on Cancel, any other on its confirm button', () => {
  assert.equal(firstFocus({ danger: true }), 'cancel');
  assert.equal(firstFocus({ danger: false }), 'confirm');
  assert.equal(firstFocus({}), 'confirm');
});

const load = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import ConfirmDialog, { useConfirm } from './src/shell/ConfirmDialog.jsx';
import { BulkBar } from './src/tasks/TaskMenus.jsx';
export { React, renderToStaticMarkup, ConfirmDialog, useConfirm, BulkBar };
`);

test('the dialog names itself, takes its title as its name and offers Cancel and the confirm label', async () => {
  const { React, renderToStaticMarkup, ConfirmDialog, useConfirm } = await load();
  const h = React.createElement;
  const printed = [];
  const { warn, error } = console;
  console.warn = (...args) => printed.push(args.join(' '));
  console.error = (...args) => printed.push(args.join(' '));
  try {
    const danger = renderToStaticMarkup(h(ConfirmDialog, {
      title: 'Delete the task “Retry the payment”?', body: 'Its history stays in the project history.',
      confirmLabel: 'Delete the task', danger: true, onAnswer: () => {},
    }));
    const dialog = danger.match(/^<dialog([^>]*)>/);
    assert.ok(dialog, 'a dialog element');
    assert.match(dialog[1], /data-shell-dialog="confirm"/);
    const named = dialog[1].match(/aria-labelledby="([^"]+)"/);
    assert.ok(named, 'named by its title');
    assert.match(danger, new RegExp('<h2[^>]*id="' + named[1] + '"[^>]*>Delete the task “Retry the payment”\\?</h2>'));
    const described = dialog[1].match(/aria-describedby="([^"]+)"/);
    assert.ok(described, 'described by its body');
    assert.match(danger, new RegExp('<p[^>]*id="' + described[1] + '"[^>]*>Its history stays in the project history.</p>'));
    const buttons = [...danger.matchAll(/<button([^>]*)>([^<]*)<\/button>/g)].map(([, attrs, text]) => ({ attrs, text }));
    assert.deepEqual(buttons.map((button) => button.text), ['Cancel', 'Delete the task']);
    assert.ok(buttons.every((button) => /type="button"/.test(button.attrs)), 'no button submits a form around the dialog');
    assert.match(buttons[1].attrs, /class="[^"]*\bdanger\b/, 'a danger confirmation looks like one');

    const plain = renderToStaticMarkup(h(ConfirmDialog, {
      title: 'Accept the result without reading it?', confirmLabel: 'Accept the result', onAnswer: () => {},
    }));
    assert.doesNotMatch(plain, /aria-describedby/, 'no body, no description');
    const confirm = [...plain.matchAll(/<button([^>]*)>([^<]*)<\/button>/g)].at(-1);
    assert.equal(confirm[2], 'Accept the result');
    assert.match(confirm[1], /class="[^"]*\bprimary\b/);
    assert.doesNotMatch(confirm[1], /\bdanger\b/);

    // A component that asks nothing yet draws no dialog.
    function Asker() {
      const [dialog] = useConfirm();
      return h('div', null, dialog);
    }
    assert.equal(renderToStaticMarkup(h(Asker)), '<div></div>');
  } finally {
    console.warn = warn;
    console.error = error;
  }
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});

test('a task window whose task is gone keeps its open question on the page, to be answered', async () => {
  // Every useConfirm draws its dialog at once here, so the page shows where each one stands.
  const stub = `
import React from 'react';
export function useConfirm() {
  return [React.createElement('dialog', { 'data-stub': 'confirm' }), () => Promise.resolve(false)];
}
export default function ConfirmDialog() {
  return null;
}
`;
  const { React, renderToStaticMarkup, TaskModal } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { TaskModal } from './src/TaskPanel.jsx';
export { React, renderToStaticMarkup, TaskModal };
`, { '/ConfirmDialog.jsx': stub });
  const project = { id: 'p1', name: 'Shop', revision: 1, nodes: [], edges: [], tasks: [], history: [], questions: [], board: {} };
  const html = renderToStaticMarkup(React.createElement(TaskModal, {
    task: { id: 'ORD-1', label: 'Retry the payment' }, project, members: [], me: 'Alex', busy: false,
    request: () => {}, onClose: () => {},
  }));
  assert.match(html, /This task no longer exists\./);
  // A question asked before the task went (deleting it, from its Edit form) stays to be answered, instead of
  // waiting unseen and coming back later.
  assert.equal(html.match(/data-stub="confirm"/g)?.length, 1);
});

test('the question of the Tasks page’s bulk bar starts on Cancel before deleting, on its button before accepting', async () => {
  const { React, renderToStaticMarkup, BulkBar } = await load();
  const h = React.createElement;
  const noop = () => {};
  const bar = (confirm) => renderToStaticMarkup(h(BulkBar, {
    count: 3, busy: false, onMenu: noop, onDelete: noop, onClear: noop, confirm,
  }));
  const buttons = (html) => [...html.matchAll(/<button([^>]*)>([^<]*)<\/button>/g)].map(([, attrs, text]) => ({ attrs, text }));
  const focused = (html) => buttons(html).filter((button) => /autofocus/.test(button.attrs)).map((button) => button.text);

  const deleting = bar({ text: 'Delete 3 tasks?', label: 'Delete', danger: true, run: noop, cancel: noop });
  assert.deepEqual(buttons(deleting).map((button) => button.text), ['Delete', 'Cancel'], 'Delete is still there, for Tab and Enter');
  assert.deepEqual(focused(deleting), ['Cancel'], 'a stray Enter deletes nothing');
  const accepting = bar({ text: 'Accept 3 results without reading them?', label: 'Accept the result', run: noop, cancel: noop });
  assert.deepEqual(focused(accepting), ['Accept the result']);
});
