import assert from 'node:assert/strict';
import test from 'node:test';
import { progressText, taskProgress } from '../src/taskProgress.mjs';

const tasks = (...statuses) => statuses.map((status, i) => ({ id: 't' + i, status }));

test('progress counts done tasks out of all, and the ones under way and blocked apart', () => {
  assert.deepEqual(taskProgress(tasks('done', 'done', 'in_progress', 'review', 'blocked', 'todo')),
    { total: 6, done: 2, active: 2, blocked: 1, todo: 1 });
  assert.deepEqual(taskProgress([]), { total: 0, done: 0, active: 0, blocked: 0, todo: 0 });
  assert.deepEqual(taskProgress(undefined), { total: 0, done: 0, active: 0, blocked: 0, todo: 0 });
  // A group passes the values of a Map, and an unknown status still counts as waiting.
  const byId = new Map(tasks('done', 'later').map((task) => [task.id, task]));
  assert.deepEqual(taskProgress(byId.values()), { total: 2, done: 1, active: 0, blocked: 0, todo: 1 });
});

test('the text of progress names only the parts that exist', () => {
  assert.equal(progressText(taskProgress([])), '');
  assert.equal(progressText(null), '');
  assert.equal(progressText(taskProgress(tasks('done', 'done'))), 'Tasks done: 2 of 2');
  assert.equal(progressText(taskProgress(tasks('done', 'in_progress', 'blocked', 'todo', 'todo'))),
    'Tasks done: 1 of 5, in progress: 1, blocked: 1, to do: 2');
});
