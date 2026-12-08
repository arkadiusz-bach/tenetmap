import test from 'node:test';
import assert from 'node:assert/strict';
import { MAX_RELATED, pickOrder, relateEdits, relatedCandidates, relationsOf, unrelateEdits } from '../src/tasks/relations.mjs';

// ORD-1 depends on ORD-2 and on a task that is gone; ORD-3 depends on ORD-1; ORD-1 names ORD-4 as related and ORD-5
// names ORD-1; ORD-6 was canceled as a duplicate of ORD-1, and ORD-1 itself duplicates ORD-7.
const tasks = [
  { id: 'ORD-1', status: 'canceled', depends: ['ORD-2', 'ORD-9'], related: ['ORD-4', 'ORD-5'], duplicate_of: 'ORD-7' },
  { id: 'ORD-2', status: 'done' },
  { id: 'ORD-3', status: 'todo', depends: ['ORD-1'] },
  { id: 'ORD-4', status: 'in_progress' },
  { id: 'ORD-5', status: 'backlog', related: ['ORD-1'] },
  { id: 'ORD-6', status: 'canceled', duplicate_of: 'ORD-1' },
  { id: 'ORD-7', status: 'todo' },
  { id: 'ORD-8', status: 'todo', related: ['ORD-1'] },
];
const ids = (list) => list.map((item) => item.id);

test('the relations of a task, from the task list alone', () => {
  const r = relationsOf(tasks[0], tasks);
  assert.deepEqual(ids(r.blockedBy), ['ORD-2', 'ORD-9']);
  assert.equal(r.blockedBy[1].task, null, 'a prerequisite that is gone keeps its ID');
  assert.equal(r.blockedBy[0].task.status, 'done');
  assert.deepEqual(ids(r.blocks), ['ORD-3'], 'blocks: the tasks whose prerequisites hold this one');
  // Related both ways, each task once: the ones it names first, then the ones that name it.
  assert.deepEqual(ids(r.related), ['ORD-4', 'ORD-5', 'ORD-8']);
  assert.deepEqual(r.duplicateOf && r.duplicateOf.id, 'ORD-7');
  assert.deepEqual(ids(r.duplicatedBy), ['ORD-6']);
});

test('a task with no links has empty relations', () => {
  const r = relationsOf({ id: 'X-1' }, []);
  assert.deepEqual(r, { blockedBy: [], blocks: [], related: [], duplicateOf: null, duplicatedBy: [] });
  assert.deepEqual(relationsOf({ id: 'X-1', duplicate_of: 'X-9' }, []).duplicateOf, { id: 'X-9', task: null });
});

test('the tasks that can become related: not the task itself, not ones related already, open ones first', () => {
  const candidates = relatedCandidates(tasks[0], tasks);
  assert.deepEqual(ids(candidates), ['ORD-3', 'ORD-7', 'ORD-2', 'ORD-6']);
  assert.ok(!ids(candidates).includes('ORD-1'));
});

test('the pick order compares the times as plain text: no collator over thousands of tasks', () => {
  const { localeCompare } = String.prototype;
  String.prototype.localeCompare = () => {
    throw new Error('localeCompare');
  };
  try {
    const order = pickOrder([
      { id: 'A', status: 'done', updated_at: '2026-12-05T10:00:00Z' },
      { id: 'B', status: 'todo', updated_at: '2026-12-01T10:00:00Z' },
      { id: 'C', status: 'todo', updated_at: '2026-12-03T10:00:00Z' },
      { id: 'D', status: 'todo' },
      { id: 'E', status: 'todo', updated_at: '2026-12-03T10:00:00Z' },
    ]);
    // Open ones first, the newest first; the same time keeps the given order; no time is the oldest.
    assert.deepEqual(ids(order), ['C', 'E', 'B', 'D', 'A']);
  } finally {
    String.prototype.localeCompare = localeCompare;
  }
});

test('relating and unrelating edit each task that names the other', () => {
  assert.deepEqual(relateEdits(tasks[2], 'ORD-7'), [{ task_id: 'ORD-3', values: { related: ['ORD-7'] } }]);
  assert.deepEqual(relateEdits(tasks[0], 'ORD-4'), [], 'already related');
  // ORD-1 names ORD-5 and ORD-5 names ORD-1: both lists lose the other.
  assert.deepEqual(unrelateEdits(tasks[0], 'ORD-5', tasks), [
    { task_id: 'ORD-1', values: { related: ['ORD-4'] } },
    { task_id: 'ORD-5', values: { related: [] } },
  ]);
  // Only ORD-8 names ORD-1.
  assert.deepEqual(unrelateEdits(tasks[0], 'ORD-8', tasks), [{ task_id: 'ORD-8', values: { related: [] } }]);
});

test('a task relates to at most 20 others, as on the server', () => {
  assert.equal(MAX_RELATED, 20);
  const full = { id: 'F-0', related: Array.from({ length: 20 }, (_, i) => 'F-' + (i + 1)) };
  assert.throws(() => relateEdits(full, 'F-99'), /at most 20/);
});
