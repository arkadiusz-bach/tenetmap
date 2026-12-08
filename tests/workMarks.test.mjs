import test from 'node:test';
import assert from 'node:assert/strict';
import {
  agentDrafts,
  inProgress,
  mergeWork,
  midpoint,
  workIndex,
  workLens,
  workMarks,
  workText,
} from '../src/workMarks.mjs';

const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
  { name: 'Claude', kind: 'agent' },
];
// A level where the group "pay" holds two cards and an arrow, and "ship" is a single card.
const anchors = new Map([
  ['pay', 'pay'],
  ['authorize', 'authorize'],
  ['payment', 'payment'],
  ['e-pay', 'e-pay'],
  ['authorize-check', 'authorize'], // a step of the authorize subdiagram shows on its card
  ['ship', 'ship'],
]);
const tasks = [
  { id: 't-auth', status: 'in_progress', owner: 'Codex', anchors: ['authorize', 'payment'] },
  { id: 't-copy', status: 'review', owner: 'Claude', anchors: ['e-pay'] },
  { id: 't-mine', status: 'in_progress', owner: 'Alex', anchors: ['payment'] },
  { id: 't-ship', status: 'blocked', owner: 'Alex', anchors: ['ship'] },
  { id: 't-done', status: 'done', owner: 'Codex', anchors: ['ship'] },
  { id: 't-plan', status: 'todo', owner: null, anchors: ['ship'] },
];
const questions = [
  { id: 'q-1', status: 'open', element_id: 'authorize-check' },
  { id: 'q-2', status: 'open', task_id: 't-copy' },
  { id: 'q-3', status: 'answered', element_id: 'ship' },
  { id: 'q-4', status: 'open', element_id: 'elsewhere' },
];
const drafts = [{ id: 'd-1', elements: ['payment', 'authorize-check', 'missing'] }];
const index = workIndex({ tasks, questions, drafts, anchors, members });
const keys = (entry, field) => [...entry[field].keys()];

test('work index pins tasks, open questions and drafts to the element shown on the level', () => {
  assert.deepEqual([...index.keys()].sort(), ['authorize', 'e-pay', 'payment', 'ship']);
  assert.deepEqual(keys(index.get('authorize'), 'tasks'), ['t-auth']);
  assert.deepEqual(keys(index.get('authorize'), 'questions'), ['q-1']);
  assert.deepEqual(keys(index.get('authorize'), 'drafts'), ['d-1']);
  // A question about a task shows where the task is pinned.
  assert.deepEqual(keys(index.get('e-pay'), 'questions'), ['q-2']);
  // Finished tasks and answered questions leave no mark; a todo task is kept for the filters.
  assert.deepEqual(keys(index.get('ship'), 'tasks'), ['t-ship', 't-plan']);
  assert.equal(index.get('ship').questions.size, 0);
  assert.deepEqual([...index.get('payment').agents], ['t-auth']);
});

test('a canceled task leaves no mark on the map, as a done one does not', () => {
  const closed = workIndex({
    tasks: [
      { id: 't-gone', status: 'canceled', anchors: ['payment'] },
      { id: 't-over', status: 'done', anchors: ['payment'] },
    ],
  });
  assert.equal(closed.size, 0);
});

test('marks tell agents from people and count results, blockers, questions and drafts', () => {
  assert.deepEqual(
    workMarks(index.get('payment')).map(({ key, count }) => [key, count]),
    [['agent', 1], ['human', 1], ['draft', 1]],
  );
  assert.deepEqual(
    workMarks(index.get('e-pay')).map(({ key, count }) => [key, count]),
    [['review', 1], ['question', 1]],
  );
  assert.deepEqual(workMarks(index.get('ship')).map(({ key }) => key), ['blocked']);
  assert.equal(workText(index.get('e-pay')), 'Results to accept: 1, Questions for you: 1');
  assert.deepEqual(workMarks(undefined), []);
  assert.equal(workText(undefined), '');
});

test('a collapsed group counts a task pinned to two of its children once', () => {
  let group;
  for (const id of ['pay', 'authorize', 'payment', 'e-pay']) group = mergeWork(group, index.get(id));
  const counts = Object.fromEntries(workMarks(group).map(({ key, count }) => [key, count]));
  assert.deepEqual(counts, { agent: 1, human: 1, review: 1, question: 2, draft: 1 });
  assert.equal(mergeWork(undefined, undefined), undefined);
});

test('work filters find the elements and the distinct items behind them', () => {
  const waiting = workLens(index, 'waiting', { me: 'Alex' });
  assert.deepEqual([...waiting.ids].sort(), ['authorize', 'e-pay', 'payment']);
  assert.equal(waiting.count, 4); // t-copy, q-1, q-2 and d-1 counted once
  const mine = workLens(index, 'mine', { me: 'Alex' });
  assert.deepEqual([...mine.ids].sort(), ['payment', 'ship']);
  assert.equal(mine.count, 2);
  const agents = workLens(index, 'agents', { me: 'Alex' });
  assert.deepEqual([...agents.ids].sort(), ['authorize', 'e-pay', 'payment']);
  assert.equal(agents.count, 2);
  // A result that names another reviewer does not wait for the owner.
  const other = workIndex({ tasks: [{ ...tasks[1], reviewer: 'Eve' }], anchors, members });
  assert.equal(workLens(other, 'waiting', { me: 'Alex' }).count, 0);
});

test('only agents drafts waiting in this project are shown', () => {
  const proposals = [
    { id: 'a', project_id: 'orders', status: 'pending', author: 'Codex' },
    { id: 'b', project_id: 'orders', status: 'pending', author: 'Alex', source: 'ui' },
    { id: 'c', project_id: 'orders', status: 'approved', author: 'Codex' },
    { id: 'd', project_id: 'other', status: 'pending', author: 'Codex' },
  ];
  assert.deepEqual(agentDrafts(proposals, 'orders').map((p) => p.id), ['a']);
  assert.deepEqual(agentDrafts(undefined, 'orders'), []);
});

test('marks of an arrow without a label sit halfway along its route', () => {
  assert.deepEqual(midpoint([{ x: 0, y: 0 }, { x: 0, y: 40 }, { x: 60, y: 40 }]), { x: 10, y: 40 });
  assert.deepEqual(midpoint([{ x: 5, y: 5 }]), { x: 5, y: 5 });
  assert.equal(midpoint([]), null);
});

test('only an element with a task in progress pulses, a folded group too', () => {
  assert.equal(inProgress(index.get('authorize')), true);
  assert.equal(inProgress(index.get('e-pay')), false); // result to accept
  assert.equal(inProgress(index.get('ship')), false); // blocked, to do and done
  assert.equal(inProgress(undefined), false);
  assert.equal(inProgress(mergeWork(mergeWork(null, index.get('ship')), index.get('payment'))), true);
});
