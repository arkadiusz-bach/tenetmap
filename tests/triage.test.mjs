import test from 'node:test';
import assert from 'node:assert/strict';
import { ageText, createdTimes, focusAfter, keyTarget, nextSelected, triageQueue } from '../src/tasks/triage.mjs';

const tasks = [
  { id: 'ORD-1', status: 'todo', updated_at: '2026-12-01T08:00:00Z' },
  { id: 'ORD-2', status: 'triage', updated_at: '2026-12-04T08:00:00Z' },
  { id: 'ORD-3', status: 'triage', updated_at: '2026-12-02T08:00:00Z' },
  { id: 'ORD-4', status: 'triage', updated_at: '2026-12-05T09:00:00Z' },
  { id: 'ORD-5', status: 'canceled', updated_at: '2026-12-01T07:00:00Z' },
];
const history = [
  { event: 'task_created', task_id: 'ORD-2', time: '2026-12-01T10:00:00Z' },
  { event: 'task_created', task_id: 'ORD-3', time: '2026-12-02T08:00:00Z' },
  { event: 'task_updated', task_id: 'ORD-2', before: 'todo', after: 'triage', time: '2026-12-04T08:00:00Z' },
];

test('the time a task was filed is its last task_created, as the inbox counts it', () => {
  const times = createdTimes([...history, { event: 'task_created', task_id: 'ORD-3', time: '2026-12-03T08:00:00Z' }]);
  assert.equal(times.get('ORD-2'), '2026-12-01T10:00:00Z');
  assert.equal(times.get('ORD-3'), '2026-12-03T08:00:00Z', 'a task created again under the same ID');
  assert.equal(times.has('ORD-4'), false);
  assert.equal(createdTimes(undefined).size, 0);
});

test('the queue holds the tasks in triage, the oldest first', () => {
  // ORD-4 has no task_created in the history (an imported task): its updated_at stands in.
  assert.deepEqual(triageQueue(tasks, history).map((task) => task.id), ['ORD-2', 'ORD-3', 'ORD-4']);
  assert.deepEqual(triageQueue([], history), []);
  assert.deepEqual(triageQueue(undefined, undefined), []);
  // Tasks filed at the same moment keep the order of their IDs.
  const same = [{ id: 'B-2', status: 'triage', updated_at: 't' }, { id: 'B-10', status: 'triage', updated_at: 't' }];
  assert.deepEqual(triageQueue(same, []).map((task) => task.id), ['B-2', 'B-10']);
});

test('after a decision the next task is selected, else the one before, else none', () => {
  const queue = ['a', 'b', 'c'].map((id) => ({ id }));
  const decided = (id) => nextSelected(queue.filter((task) => task.id !== id), queue, id);
  assert.equal(decided('b'), 'c');
  assert.equal(decided('c'), 'b', 'the last one decided: the one before it');
  assert.equal(nextSelected([], [{ id: 'a' }], 'a'), null, 'the queue is empty now');
  assert.equal(decided('x'), 'a', 'a task that was not in the queue: the first');
});

test('the selection follows the queue as it changes', () => {
  const ids = (list) => list.map((id) => ({ id }));
  const before = ids(['a', 'b', 'c']);
  assert.equal(nextSelected(ids(['a', 'b', 'c']), before, 'b'), 'b', 'still waiting: kept');
  assert.equal(nextSelected(ids(['a', 'c']), before, 'b'), 'c', 'decided (here or elsewhere): the next one');
  assert.equal(nextSelected(ids(['a', 'b']), before, 'c'), 'b');
  assert.equal(nextSelected(ids(['a']), before, 'b'), 'a', 'the next ones went too: the nearest before it');
  assert.equal(nextSelected(ids(['d']), before, 'b'), 'd', 'none of the old ones is left: the first');
  assert.equal(nextSelected(ids(['a', 'b']), before, null), 'a', 'nothing selected yet: the first');
  assert.equal(nextSelected([], before, 'b'), null);
});

test('the focus drives the selection: the keys act on the focused row, else on the selected task', () => {
  const queue = ['a', 'b', 'c'].map((id) => ({ id }));
  assert.equal(keyTarget(queue, 'a', 'b'), 'b', 'Tab put the focus on b while a was selected: b');
  assert.equal(keyTarget(queue, 'a', null), 'a', 'the focus is not on a row (the pane, the page): the selected task');
  assert.equal(keyTarget(queue, 'a', 'x'), 'a', 'a focused row whose task left the queue');
  assert.equal(keyTarget(queue, null, null), null);
  assert.equal(keyTarget(queue, 'x', null), null, 'a selection that left the queue');
  assert.equal(keyTarget([], 'a', 'a'), null);
  assert.equal(keyTarget(undefined, 'a', 'a'), null);
});

test('after a decision taken with a key the focus goes to the row now selected, else to the empty state', () => {
  const ids = (list) => list.map((id) => ({ id }));
  assert.deepEqual(focusAfter(ids(['b', 'c']), 'a', 'b'), { row: 'b' }, 'a left the queue: the row now selected');
  assert.equal(focusAfter(ids(['a', 'b']), 'a', 'a'), null, 'a still waits: the answer has not come yet');
  assert.deepEqual(focusAfter([], 'a', null), { empty: true }, 'none is left: the empty state');
  assert.equal(focusAfter(ids(['b']), null, 'b'), null, 'no decision taken with a key');
});

test('the age of a task in triage, short', () => {
  const now = Date.parse('2026-12-06T12:00:00Z');
  assert.equal(ageText('2026-12-06T11:59:30Z', now), 'just now');
  assert.equal(ageText('2026-12-06T12:00:30Z', now), 'just now', 'a clock a little ahead');
  assert.equal(ageText('2026-12-06T11:15:00Z', now), '45 min');
  assert.equal(ageText('2026-12-06T09:00:00Z', now), '3 h');
  assert.equal(ageText('2026-12-05T12:00:00Z', now), '1 day');
  assert.equal(ageText('2026-11-26T12:00:00Z', now), '10 days');
  assert.equal(ageText('', now), '');
  assert.equal(ageText('not a time', now), '');
});
