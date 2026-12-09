import test from 'node:test';
import assert from 'node:assert/strict';
import {
  ACTIVE, STATUSES, isClosed, moveAllowed, statusCategory, statusName, unfinishedPrerequisites,
} from '../src/tasks/status.mjs';

test('the eight statuses in the order of the server', () => {
  assert.deepEqual(STATUSES, ['triage', 'backlog', 'todo', 'in_progress', 'blocked', 'review', 'done', 'canceled']);
  assert.deepEqual(ACTIVE, ['todo', 'in_progress', 'blocked', 'review']);
});

test('every status has its name, the five older ones as the app showed them', () => {
  assert.deepEqual(STATUSES.map(statusName),
    ['Triage', 'Backlog', 'To do', 'In progress', 'Blocked', 'To review', 'Done', 'Canceled']);
  // A status the app does not know keeps its own word rather than vanishing.
  assert.equal(statusName('later'), 'later');
  assert.equal(statusName(undefined), '');
});

test('statuses fall into the categories of the work', () => {
  assert.deepEqual(STATUSES.map(statusCategory),
    ['triage', 'backlog', 'unstarted', 'started', 'started', 'started', 'completed', 'canceled']);
  assert.equal(statusCategory('later'), null);
  assert.deepEqual(STATUSES.filter(isClosed), ['done', 'canceled']);
  assert.equal(isClosed(undefined), false);
});

// The rules of team.MoveTask (internal/team/tasks.go) for every pair of statuses, read line by line from the Go
// switch. A cell is the kind of an allowed move, or the reason of a refusal:
//   sub    "Only the assignee submits a result for review."           (target == review)
//   close  "A person closes a task by accepting its result in To review, or with a result of their own in the task
//          window." (target == done)
//   rev    "A result waits for review: accept it or ask for changes."  (previous == review, target not done/in_progress)
//   done   "A task that is done cannot be canceled. Reopen it first." (previous == done, target == canceled)
//   owner  "Assign the task to someone before it moves to In progress."
//   first  "Finish these tasks first: {tasks}."                       (store.Prerequisites)
// A move within the same status is a reorder ('move').
const REASONS = {
  sub: 'Only the assignee submits a result for review.',
  close: 'A person closes a task by accepting its result in To review, or with a result of their own in the task window.',
  rev: 'A result waits for review: accept it or ask for changes.',
  done: 'A task that is done cannot be canceled. Reopen it first.',
  owner: 'Assign the task to someone before it moves to In progress.',
  first: 'Finish these tasks first: ORD-3, ORD-9.',
};
// Rows: from; columns: to, both in the order of STATUSES. The task has an assignee and its prerequisite is done.
const READY = {
  triage: ['move', 'move', 'move', 'move', 'move', 'sub', 'close', 'cancel'],
  backlog: ['move', 'move', 'move', 'move', 'move', 'sub', 'close', 'cancel'],
  todo: ['move', 'move', 'move', 'move', 'move', 'sub', 'close', 'cancel'],
  in_progress: ['move', 'move', 'move', 'move', 'move', 'sub', 'close', 'cancel'],
  blocked: ['move', 'move', 'move', 'move', 'move', 'sub', 'close', 'cancel'],
  review: ['rev', 'rev', 'rev', 'changes', 'rev', 'move', 'accept', 'rev'],
  done: ['reopen', 'reopen', 'reopen', 'reopen', 'reopen', 'sub', 'move', 'done'],
  canceled: ['reopen', 'reopen', 'reopen', 'reopen', 'reopen', 'sub', 'close', 'move'],
};
// Without an assignee, or with a prerequisite that is not finished, only the column In progress changes: the owner
// and the prerequisites are checked for a move there, except for a result sent back from To review.
function variant(reason) {
  return Object.fromEntries(Object.entries(READY).map(([from, row]) => [
    from, row.map((cell, index) => (STATUSES[index] === 'in_progress' && from !== 'in_progress' && from !== 'review' ? reason : cell)),
  ]));
}
const tasks = [
  { id: 'ORD-1', status: 'done' },
  { id: 'ORD-2', status: 'canceled' },
  { id: 'ORD-3', status: 'review' },
];
const CASES = [
  ['with an assignee', { owner: 'Codex', depends: ['ORD-1', 'ORD-2'] }, READY],
  ['without an assignee', { depends: ['ORD-1'] }, variant('owner')],
  // ORD-9 does not exist: the server counts a missing prerequisite as unfinished, and so does the app.
  ['with unfinished prerequisites', { owner: 'Codex', depends: ['ORD-1', 'ORD-3', 'ORD-9'] }, variant('first')],
];

test('moveAllowed agrees with MoveTask on every pair of statuses', () => {
  for (const [name, fields, table] of CASES) {
    for (const from of STATUSES) {
      for (const [index, to] of STATUSES.entries()) {
        const cell = table[from][index];
        const got = moveAllowed({ id: 'ORD-5', status: from, ...fields }, to, { tasks });
        const want = cell in REASONS ? { ok: false, reason: REASONS[cell] } : { ok: true, kind: cell };
        assert.deepEqual(got, want, `${name}: ${from} → ${to}`);
      }
    }
  }
});

test('moveAllowed never allows what MoveTask refuses, and allows what it accepts', () => {
  // The same rules in the shape of the Go code, as a second reading: true where MoveTask saves the move.
  function server(task, to) {
    const from = task.status;
    if (to === from) return true;
    if (from === 'review') return to === 'done' || to === 'in_progress';
    if (to === 'review' || to === 'done') return false;
    if (to === 'canceled') return from !== 'done';
    if (to === 'in_progress') {
      return Boolean(task.owner) && (task.depends || []).every((id) => ['done', 'canceled'].includes(tasks.find((x) => x.id === id)?.status));
    }
    return true;
  }
  for (const [name, fields] of CASES) {
    for (const from of STATUSES) {
      for (const to of STATUSES) {
        const task = { id: 'ORD-5', status: from, ...fields };
        assert.equal(moveAllowed(task, to, { tasks }).ok, server(task, to), `${name}: ${from} → ${to}`);
      }
    }
  }
});

test('a move to an unknown status is refused as the server refuses it', () => {
  assert.deepEqual(moveAllowed({ id: 'a', status: 'todo' }, 'later', { tasks: [] }), { ok: false, reason: 'Unknown task status.' });
  assert.deepEqual(moveAllowed({ id: 'a', status: 'todo' }, undefined, { tasks: [] }), { ok: false, reason: 'Unknown task status.' });
});

test('a request for changes needs feedback when the caller gives it', () => {
  const task = { id: 'a', status: 'review', owner: 'Codex' };
  assert.deepEqual(moveAllowed(task, 'in_progress'), { ok: true, kind: 'changes' });
  assert.deepEqual(moveAllowed(task, 'in_progress', { feedback: 'Check the refund.' }), { ok: true, kind: 'changes' });
  assert.deepEqual(moveAllowed(task, 'in_progress', { feedback: '  ' }), { ok: false, reason: 'Write what needs to change.' });
  // Accepting needs no feedback.
  assert.deepEqual(moveAllowed(task, 'done', { feedback: '' }), { ok: true, kind: 'accept' });
});

test('a duplicate is marked only on a task moved to Canceled, of another task that exists', () => {
  const list = [{ id: 'ORD-1', status: 'todo' }, { id: 'ORD-2', status: 'todo' }];
  const task = { id: 'ORD-2', status: 'todo' };
  assert.deepEqual(moveAllowed(task, 'canceled', { tasks: list, duplicateOf: 'ORD-1' }), { ok: true, kind: 'cancel' });
  assert.deepEqual(moveAllowed(task, 'backlog', { tasks: list, duplicateOf: 'ORD-1' }),
    { ok: false, reason: 'Only a task moved to Canceled is marked as a duplicate.' });
  assert.deepEqual(moveAllowed({ ...task, status: 'canceled' }, 'canceled', { tasks: list, duplicateOf: 'ORD-1' }),
    { ok: false, reason: 'Only a task moved to Canceled is marked as a duplicate.' });
  assert.deepEqual(moveAllowed(task, 'canceled', { tasks: list, duplicateOf: 'ORD-2' }),
    { ok: false, reason: 'A task cannot be a duplicate of itself.' });
  assert.deepEqual(moveAllowed(task, 'canceled', { tasks: list, duplicateOf: 'ORD-7' }),
    { ok: false, reason: 'The task it duplicates does not exist: ORD-7.' });
  // The server checks the duplicate first and the status after it: a done task is still not canceled.
  assert.deepEqual(moveAllowed({ ...task, status: 'done' }, 'canceled', { tasks: list, duplicateOf: 'ORD-1' }),
    { ok: false, reason: 'A task that is done cannot be canceled. Reopen it first.' });
});

test('a prerequisite is finished when it is done or canceled, as on the server; one that is gone is not', () => {
  const byId = new Map([
    ['A', { id: 'A', status: 'done' }],
    ['B', { id: 'B', status: 'canceled' }],
    ['C', { id: 'C', status: 'in_progress' }],
    ['D', { id: 'D', status: 'todo' }],
  ]);
  assert.deepEqual(unfinishedPrerequisites({ id: 'X', depends: ['A', 'B', 'C', 'D', 'gone'] }, byId), ['C', 'D', 'gone']);
  assert.deepEqual(unfinishedPrerequisites({ id: 'X', depends: ['A', 'B'] }, byId), []);
  assert.deepEqual(unfinishedPrerequisites({ id: 'X' }, byId), []);
  // The move to In progress asks for the same ones.
  const tasks = [...byId.values()];
  assert.deepEqual(moveAllowed({ id: 'X', status: 'todo', owner: 'Alex', depends: ['A', 'B'] }, 'in_progress', { tasks }),
    { ok: true, kind: 'move' });
  assert.deepEqual(moveAllowed({ id: 'X', status: 'todo', owner: 'Alex', depends: ['B', 'C', 'gone'] }, 'in_progress', { tasks }),
    { ok: false, reason: 'Finish these tasks first: C, gone.' });
});
