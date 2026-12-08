import test from 'node:test';
import assert from 'node:assert/strict';
import { boardOptions, nextTaskId, optionValues, taskKey, validKey } from '../src/tasks/projectOptions.mjs';

test('a project key has 1 to 7 capital letters or digits and starts with a letter, as on the server', () => {
  for (const key of ['A', 'ORD', 'SHOP2', 'ABCDEFG']) assert.equal(validKey(key), true, key);
  for (const key of ['', 'ord', '2SHOP', 'ABCDEFGH', 'OR-D', ' ORD', 'ÓRD', null, undefined, 7]) {
    assert.equal(validKey(key), false, String(key));
  }
});

test('the key of a project: its own, else three letters or digits of its ID, else T (store.TaskKey)', () => {
  assert.equal(taskKey({ id: 'orders', board: { key: 'SHOP' } }), 'SHOP');
  assert.equal(taskKey({ id: 'orders', board: { key: 'shop' } }), 'ORD', 'a key the server would not keep');
  assert.equal(taskKey({ id: 'orders' }), 'ORD');
  assert.equal(taskKey({ id: 'a-b_c-d' }), 'ABC', 'other characters are skipped');
  assert.equal(taskKey({ id: 'x1' }), 'X1');
  assert.equal(taskKey({ id: '1abc' }), 'T', 'a key cannot start with a digit');
  assert.equal(taskKey({ id: '--' }), 'T');
  assert.equal(taskKey(null), 'T');
});

test('the next ID counts on from the board counter and skips IDs that are taken (store.NumberTask)', () => {
  const project = {
    id: 'orders',
    board: { last_number: 4 },
    tasks: [{ id: 'ORD-4' }, { id: 'ORD-5' }],
    trash: [{ id: 'ORD-6' }],
    nodes: [{ id: 'SHOP-5' }],
    edges: [],
    history: [{ event: 'task_created', task_id: 'ORD-7' }],
  };
  assert.equal(nextTaskId(project), 'ORD-8', 'ORD-5, ORD-6 and ORD-7 are taken');
  assert.equal(nextTaskId(project, 'SHOP'), 'SHOP-6', 'a new key goes on counting; SHOP-5 is a map element');
  assert.equal(nextTaskId(project, 'shop'), 'ORD-8', 'an invalid key leaves the current one');
});

test('without the counter the count starts from the highest T-<n> of the board before keys', () => {
  const project = {
    id: 'orders',
    tasks: [{ id: 'T-7' }, { id: 'gh-4521' }],
    trash: [{ id: 'T-9' }],
    history: [{ event: 'task_created', task_id: 'T-3' }],
  };
  assert.equal(nextTaskId(project), 'ORD-10', 'an ID an agent chose never sets the count');
  assert.equal(nextTaskId({ id: 'orders' }), 'ORD-1');
  assert.equal(nextTaskId({ id: 'orders', history: [{ event: 'task_deleted', task_id: 'T-12' }] }), 'ORD-13');
});

test('the options as the form shows them', () => {
  assert.deepEqual(boardOptions({ id: 'orders', board: { key: 'SHOP', triage: true, last_number: 3 } }),
    { key: 'SHOP', free_tasks: false, triage: true, keep_iterations_open: false });
  assert.deepEqual(boardOptions({ id: 'orders' }), { key: '', free_tasks: false, triage: false, keep_iterations_open: false });
  assert.deepEqual(boardOptions({ id: 'orders', board: { free_tasks: true } }),
    { key: '', free_tasks: true, triage: false, keep_iterations_open: false });
  assert.equal(boardOptions({ id: 'orders', board: { keep_iterations_open: true } }).keep_iterations_open, true);
  assert.equal(boardOptions({ id: 'orders', board: { keep_iterations_open: 'yes' } }).keep_iterations_open, false);
});

test('the options are sent as the server reads them, keep_iterations_open among the switches', () => {
  const form = { key: ' SHOP ', free_tasks: false, triage: true, keep_iterations_open: true };
  assert.deepEqual(optionValues(form), { key: 'SHOP', free_tasks: false, triage: true, keep_iterations_open: true });
  assert.deepEqual(optionValues({ ...form, key: '', keep_iterations_open: false }),
    { key: null, free_tasks: false, triage: true, keep_iterations_open: false }, 'no key of its own: the default');
});
