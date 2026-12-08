import test from 'node:test';
import assert from 'node:assert/strict';
import { emptySelection, selectionReducer } from '../src/tasks/selection.mjs';

// The selected tasks of the Tasks page and the question of the bar of selected tasks (src/tasks/selection.mjs).
const run = (actions, state = emptySelection()) => actions.reduce(selectionReducer, state);
const ids = (state) => [...state.ids].sort();
const ask = { type: 'ask', question: { kind: 'delete', ids: ['a', 'b'], from: 'delete' } };

test('tasks are ticked and unticked one by one, all at once, or cleared', () => {
  let state = run([{ type: 'toggle', id: 'a' }, { type: 'toggle', id: 'b' }]);
  assert.deepEqual(ids(state), ['a', 'b']);
  state = run([{ type: 'toggle', id: 'a' }], state);
  assert.deepEqual(ids(state), ['b']);
  assert.deepEqual(ids(run([{ type: 'toggle', id: 'b', on: true }], state)), ['b'], 'ticking a ticked task keeps it');
  assert.equal(run([{ type: 'toggle', id: 'b', on: true }], state), state, 'and changes nothing');
  assert.deepEqual(ids(run([{ type: 'toggle', id: 'c', on: false }], state)), ['b']);
  assert.deepEqual(ids(run([{ type: 'set', ids: ['x', 'y'] }], state)), ['x', 'y']);
  assert.deepEqual(ids(run([{ type: 'clear' }], state)), []);
  const empty = emptySelection();
  assert.equal(selectionReducer(empty, { type: 'clear' }), empty, 'clearing nothing changes nothing');
});

test('Shift and an arrow grow the selection, and shrink it on the way back', () => {
  // From a down to b, then c; back up from c to b unticks c.
  let state = run([{ type: 'extend', id: 'a', next: 'b' }]);
  assert.deepEqual(ids(state), ['a', 'b']);
  state = run([{ type: 'extend', id: 'b', next: 'c' }], state);
  assert.deepEqual(ids(state), ['a', 'b', 'c']);
  state = run([{ type: 'extend', id: 'c', next: 'b' }], state);
  assert.deepEqual(ids(state), ['a', 'b']);
  // At the end of the list the task alone is ticked.
  assert.deepEqual(ids(run([{ type: 'extend', id: 'z', next: null }])), ['z']);
});

test('the tasks a filter or a deletion took away leave the selection', () => {
  const state = run([{ type: 'set', ids: ['a', 'b', 'c'] }]);
  assert.deepEqual(ids(run([{ type: 'keep', shown: new Set(['a', 'c', 'd']) }], state)), ['a', 'c']);
  assert.equal(selectionReducer(state, { type: 'keep', shown: new Set(['a', 'b', 'c']) }), state, 'all shown: no change');
});

test('the question of the bar belongs to the selection it was asked for', () => {
  const selected = run([{ type: 'set', ids: ['a', 'b'] }]);
  const asked = run([ask], selected);
  assert.deepEqual(asked.question, ask.question);
  assert.deepEqual(ids(asked), ['a', 'b'], 'asking keeps the selection');
  // Any change of the selection drops the question, so it never comes back to act on other tasks.
  for (const change of [
    { type: 'clear' },
    { type: 'toggle', id: 'c' },
    { type: 'toggle', id: 'a' },
    { type: 'set', ids: ['c'] },
    { type: 'extend', id: 'b', next: 'c' },
    { type: 'keep', shown: new Set(['a']) },
  ]) {
    const after = selectionReducer(asked, change);
    assert.equal(after.question, null, change.type);
    // A new selection later starts without a question.
    assert.equal(run([{ type: 'toggle', id: 'q' }], after).question, null, change.type + ', then a new tick');
  }
  // What leaves the selection as it was keeps the question.
  assert.deepEqual(selectionReducer(asked, { type: 'keep', shown: new Set(['a', 'b', 'c']) }).question, ask.question);
  assert.deepEqual(selectionReducer(asked, { type: 'toggle', id: 'a', on: true }).question, ask.question);
  // Answered or cancelled, the question goes and the selection stays.
  const closed = selectionReducer(asked, { type: 'close' });
  assert.equal(closed.question, null);
  assert.deepEqual(ids(closed), ['a', 'b']);
  // Without a selection there is nothing to ask about.
  const empty = emptySelection();
  assert.equal(selectionReducer(empty, ask), empty);
});

test('the reason to cancel several tasks is the bar\'s question too: it goes with any change of the selection', () => {
  // Select three, ask to cancel them, then untick one, hide one with a filter or press Escape: the question that
  // would cancel all three goes, so the form closes and no task that left the selection is canceled.
  const selected = run([{ type: 'set', ids: ['a', 'b', 'c'] }]);
  const cancel = { kind: 'cancel', ids: ['a', 'b', 'c'], status: 'canceled', from: 'status' };
  const asked = run([{ type: 'ask', question: cancel }], selected);
  assert.deepEqual(asked.question, cancel);
  for (const change of [{ type: 'toggle', id: 'b' }, { type: 'keep', shown: new Set(['a', 'c']) }, { type: 'clear' }]) {
    assert.equal(selectionReducer(asked, change).question, null, change.type);
  }
  // Another question of the bar takes its place: one question at a time.
  assert.deepEqual(run([ask], asked).question, ask.question);
});
