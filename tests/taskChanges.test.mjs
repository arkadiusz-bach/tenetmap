import test from 'node:test';
import assert from 'node:assert/strict';
import {
  bulkOutcome, chainVersion, dropPlan, editBody, labelsAfter, plannedEdits, previous, undoMove, withVersion,
} from '../src/tasks/taskChanges.mjs';

// The changes the Tasks page sends for its tasks (src/tasks/taskChanges.mjs).
const one = { id: 'ORD-1', status: 'todo', owner: 'Alex', priority: 'high', labels: ['ui'], updated_at: '2026-12-01T10:00:00Z' };
const two = { id: 'ORD-2', status: 'todo', owner: 'Codex', labels: [], updated_at: '2026-12-02T10:00:00Z' };

test('an edit names the version of the task it was chosen on', () => {
  assert.deepEqual(editBody(one, { owner: 'Codex' }), {
    action: 'edit', task_id: 'ORD-1', values: { owner: 'Codex' }, expected_updated_at: '2026-12-01T10:00:00Z',
  });
  // After a move the edit applies to the version the move's answer gave.
  assert.equal(editBody(one, { owner: 'Codex' }, '2026-12-03T08:00:00Z').expected_updated_at, '2026-12-03T08:00:00Z');
  // A task without a version (an older server) sends none.
  assert.equal('expected_updated_at' in editBody({ id: 'X' }, { owner: null }), false);
});

test('a change of several tasks edits each with its own version, and leaves alone the tasks it does not change', () => {
  const edits = plannedEdits([one, two], () => ({ owner: 'Codex' }));
  assert.deepEqual(edits.map((item) => item.body), [
    { action: 'edit', task_id: 'ORD-1', values: { owner: 'Codex' }, expected_updated_at: '2026-12-01T10:00:00Z' },
  ]);
  // The Undo puts back what was there, and an absent field comes back as cleared; the version comes with the answer.
  assert.deepEqual(edits[0].back, { action: 'edit', task_id: 'ORD-1', values: { owner: 'Alex' } });
  assert.deepEqual(previous(two, { priority: 'low' }), { priority: null });
  const both = plannedEdits([one, two], () => ({ priority: 'low' }));
  assert.deepEqual(both.map((item) => [item.task.id, item.body.expected_updated_at]),
    [['ORD-1', '2026-12-01T10:00:00Z'], ['ORD-2', '2026-12-02T10:00:00Z']]);
  assert.deepEqual(plannedEdits([one], () => null), []);
});

test('the labels menu adds and removes labels on the version it read, and keeps the others', () => {
  const draft = new Map([['backend', true], ['ui', false]]);
  const names = ['Backend', 'ui', 'urgent'];
  assert.deepEqual(labelsAfter({ ...one, labels: ['UI', 'Later'] }, draft, names), { labels: ['Later', 'Backend'] });
  assert.deepEqual(labelsAfter({ ...two, labels: ['backend'] }, draft, names), { labels: ['backend'] }, 'a label it has stays once');
  // Sent as edits: one per task whose labels change, each with its own version.
  const edits = plannedEdits([one, { ...two, labels: ['Backend'] }], (task) => labelsAfter(task, draft, names));
  assert.deepEqual(edits.map((item) => item.body), [
    { action: 'edit', task_id: 'ORD-1', values: { labels: ['Backend'] }, expected_updated_at: '2026-12-01T10:00:00Z' },
  ]);
});

test('a card dropped in its own status moves only in the manual order, and a lane gives its values', () => {
  const card = { ...one, owner: 'Alex' };
  const from = { status: 'todo', lane: 'Alex', next: 'ORD-9' };
  // Another status: a move, with the place of the drop and the lane's values.
  assert.deepEqual(dropPlan(card, from, { status: 'in_progress', lane: 'Alex', before: null }, { group: 'assignee', manual: false }),
    { move: { status: 'in_progress', before: null }, lane: null });
  assert.deepEqual(dropPlan(card, from, { status: 'blocked', lane: 'Codex', before: 'ORD-4' }, { group: 'assignee', manual: true }),
    { move: { status: 'blocked', before: 'ORD-4' }, lane: { owner: 'Codex' } });
  // Its own status outside the manual order: no move (the server would put the task last in its status), only the
  // lane's values, or nothing at all.
  assert.deepEqual(dropPlan(card, from, { status: 'todo', lane: 'Codex', before: null }, { group: 'assignee', manual: false }),
    { move: null, lane: { owner: 'Codex' } });
  assert.equal(dropPlan(card, from, { status: 'todo', lane: 'Alex', before: null }, { group: 'assignee', manual: false }), null);
  assert.equal(dropPlan(card, { status: 'todo', lane: '', next: null }, { status: 'todo', lane: '', before: null }, { group: 'status', manual: false }), null);
  // The manual order: dropped before its own next card of the same cell, it stays where it was.
  assert.equal(dropPlan(card, from, { status: 'todo', lane: 'Alex', before: 'ORD-9' }, { group: 'assignee', manual: true }), null);
  assert.equal(dropPlan(card, { status: 'todo', lane: 'Alex', next: null }, { status: 'todo', lane: 'Alex', before: null }, { group: 'assignee', manual: true }), null);
  // Elsewhere in its cell, or in another lane, it moves to the place of the drop.
  assert.deepEqual(dropPlan(card, from, { status: 'todo', lane: 'Alex', before: 'ORD-2' }, { group: 'assignee', manual: true }),
    { move: { before: 'ORD-2' }, lane: null });
  assert.deepEqual(dropPlan(card, from, { status: 'todo', lane: 'Codex', before: 'ORD-9' }, { group: 'assignee', manual: true }),
    { move: { before: 'ORD-9' }, lane: { owner: 'Codex' } });
  // Done and Canceled keep no manual place: a drop there in its own status changes the lane at most.
  const done = { ...card, status: 'done' };
  assert.equal(dropPlan(done, { status: 'done', lane: 'Alex', next: null }, { status: 'done', lane: 'Alex', before: null }, { group: 'assignee', manual: true }), null);
  // A lane of a map area or a label only groups: moving across it changes nothing.
  assert.equal(dropPlan(card, { status: 'todo', lane: 'n1', next: null }, { status: 'todo', lane: 'n2', before: null }, { group: 'area', manual: false }), null);
});

test('a card dropped into the lane of a completed iteration keeps its own iteration: the drop moves it at most', () => {
  const CLOSED = { at: '2026-12-01T10:00:00Z', by: 'Owner', auto: false };
  const project = { cycles: [{ id: 'cy-1', number: 1, closed: CLOSED }, { id: 'cy-2', number: 2 }] };
  const card = { ...one, cycle: 'cy-2' };
  const from = { status: 'todo', lane: 'cy-2', next: null };
  const options = (manual) => ({ group: 'cycle', manual, project });
  // Another status: the move alone, no iteration.
  assert.deepEqual(dropPlan(card, from, { status: 'in_progress', lane: 'cy-1', before: null }, options(false)),
    { move: { status: 'in_progress', before: null }, lane: null });
  // Its own status: nothing outside the manual order, only the place of the drop in it.
  assert.equal(dropPlan(card, from, { status: 'todo', lane: 'cy-1', before: null }, options(false)), null);
  assert.deepEqual(dropPlan(card, from, { status: 'todo', lane: 'cy-1', before: 'ORD-9' }, options(true)),
    { move: { before: 'ORD-9' }, lane: null });
  // Out of the completed iteration, into an open one or none, the lane gives its value as any lane does.
  const kept = { ...card, cycle: 'cy-1' };
  assert.deepEqual(dropPlan(kept, { ...from, lane: 'cy-1' }, { status: 'todo', lane: 'cy-2', before: null }, options(false)),
    { move: null, lane: { cycle: 'cy-2' } });
  assert.deepEqual(dropPlan(kept, { ...from, lane: 'cy-1' }, { status: 'todo', lane: '', before: null }, options(false)),
    { move: null, lane: { cycle: null } });
});

test('an Undo step names the version its change made, so a later change by someone else is refused, not undone', () => {
  const back = { action: 'edit', task_id: 'ORD-1', values: { owner: 'Alex' } };
  assert.deepEqual(withVersion(back, { id: 'ORD-1', updated_at: '2026-12-04T09:00:00Z' }),
    { ...back, expected_updated_at: '2026-12-04T09:00:00Z' });
  assert.equal(withVersion(back, undefined), back, 'no answer, no version');
  assert.equal(withVersion(back, { id: 'ORD-1' }), back, 'an answer without a version (an older server)');

  // A move to another status: back to the status and before the task that followed it, for the move's version.
  const moved = { ...one, status: 'in_progress', updated_at: '2026-12-04T09:00:00Z' };
  assert.deepEqual(undoMove(one, { status: 'in_progress', next: 'ORD-9', moved }), [
    { action: 'move', task_id: 'ORD-1', status: 'todo', before: 'ORD-9', expected_updated_at: '2026-12-04T09:00:00Z' },
  ]);
  // A place in its own status, last before: only the place, no status.
  assert.deepEqual(undoMove(one, { status: 'todo', next: null, moved }),
    [{ action: 'move', task_id: 'ORD-1', expected_updated_at: '2026-12-04T09:00:00Z' }]);
  // A move into another lane: the lane's values back first, for the version the lane's edit made, then the move back,
  // which takes the version that Undo makes (chainVersion), not one of its own.
  const edited = { ...moved, owner: 'Codex', updated_at: '2026-12-04T09:00:01Z' };
  const steps = undoMove(one, { status: 'in_progress', next: null, moved, lane: { owner: 'Codex' }, edited });
  assert.deepEqual(steps, [
    { action: 'edit', task_id: 'ORD-1', values: { owner: 'Alex' }, expected_updated_at: '2026-12-04T09:00:01Z' },
    { action: 'move', task_id: 'ORD-1', status: 'todo' },
  ]);
  // The lane's values alone (a card dropped in its own status), and a lane whose edit was refused after the move.
  assert.deepEqual(undoMove(one, { status: 'todo', lane: { owner: 'Codex' }, edited }),
    [{ action: 'edit', task_id: 'ORD-1', values: { owner: 'Alex' }, expected_updated_at: '2026-12-04T09:00:01Z' }]);
  assert.deepEqual(undoMove(one, { status: 'in_progress', moved, lane: { owner: 'Codex' }, edited: null }),
    [{ action: 'move', task_id: 'ORD-1', status: 'todo', expected_updated_at: '2026-12-04T09:00:00Z' }]);
  assert.deepEqual(undoMove(one, { status: 'todo' }), [], 'nothing changed, nothing to undo');
});

test('changes sent in a row: one of the task the change before changed goes to the version that change made', () => {
  const [values, move] = [
    { action: 'edit', task_id: 'ORD-1', values: { owner: 'Alex' }, expected_updated_at: 'v2' },
    { action: 'move', task_id: 'ORD-1', status: 'todo' },
  ];
  assert.deepEqual(chainVersion(move, values, { id: 'ORD-1', updated_at: 'v3' }), { ...move, expected_updated_at: 'v3' });
  assert.equal(chainVersion(values, undefined, undefined), values, 'the first change keeps its own');
  assert.equal(chainVersion(values, move, { updated_at: 'v9' }), values, 'a change with a version of its own keeps it');
  const other = { action: 'move', task_id: 'ORD-2', status: 'todo' };
  assert.equal(chainVersion(other, values, { updated_at: 'v3' }), other, 'another task takes nothing from it');
  assert.equal(chainVersion(move, values, { id: 'ORD-1' }), move, 'an answer without a version gives none');
  assert.equal(chainVersion({ action: 'board' }, { action: 'board' }, { updated_at: 'v3' }).expected_updated_at, undefined,
    'a change of no task is never chained');
});

test('a change of several tasks says what went through, which task stopped it and why, and undoes the part that did', () => {
  const bodies = ['ORD-1', 'ORD-2', 'ORD-3', 'ORD-4'].map((id) => ({ action: 'delete', task_id: id, expected_updated_at: 'v1' }));
  const words = {
    whole: (count) => count + ' deleted.',
    part: (done, count) => done + ' of ' + count + ' deleted.',
    back: (body, answer, index) => ({ action: 'restore', task_id: body.task_id, at: index }),
  };
  const answers = [{ id: 'ORD-1', updated_at: 'v2' }, { id: 'ORD-2', updated_at: 'v2' }];
  assert.deepEqual(bulkOutcome({ answers: [...answers, {}, {}], refused: null }, bodies, words).text, '4 deleted.');
  // A refusal of an old version: the task changed in the meantime; the Undo is for the two that went through.
  const stale = bulkOutcome({ answers, refused: { index: 2, error: { status: 409, message: 'Someone changed this task' } } }, bodies, words);
  assert.equal(stale.text, '2 of 4 deleted. ORD-3 changed in the meantime.');
  assert.deepEqual(stale.undo, [{ action: 'restore', task_id: 'ORD-1', at: 0 }, { action: 'restore', task_id: 'ORD-2', at: 1 }]);
  // Any other refusal leaves the task as it is; the app shows the server's reason.
  const other = bulkOutcome({ answers: [], refused: { index: 0, error: { status: 404, message: 'No such task' } } }, bodies, words);
  assert.equal(other.text, '0 of 4 deleted. ORD-1 was left as it is.');
  assert.deepEqual(other.undo, []);
  // Without back there is no Undo; a part said with nothing says the refusal alone.
  assert.deepEqual(bulkOutcome({ answers, refused: null }, bodies.slice(0, 2), { whole: () => 'done', part: () => '' }), { text: 'done', undo: [] });
  assert.equal(bulkOutcome({ answers: [], refused: { index: 0, error: { status: 409 } } }, bodies, { whole: () => '', part: () => '' }).text,
    'ORD-1 changed in the meantime.');
  // Changes that could not be sent at all (the app answered nothing) say nothing.
  assert.equal(bulkOutcome(undefined, bodies, words), null);
  assert.equal(bulkOutcome(true, bodies, words), null);
});
