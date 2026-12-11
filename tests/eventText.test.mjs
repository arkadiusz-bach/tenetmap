import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { translator } from '../src/i18n.mjs';
import {
  FIELD_NAMES,
  editText,
  eventContext,
  eventDetail,
  fieldValue,
  historyLine,
  statusAfter,
  statusChange,
  statusChangeText,
} from '../src/tasks/eventText.mjs';

// A project as the snapshot has it: cycles, milestones, tasks and map elements the texts name.
const project = {
  id: 'orders',
  nodes: [{ id: 'n-cart', label: 'Cart' }, { id: 'n-pay', label: 'Payment' }],
  edges: [{ id: 'e-1', source: 'n-cart', target: 'n-pay' }],
  cycles: [{ id: 'cy-7ce625bb', number: 2, name: 'Payments hardening' }, { id: 'cy-3', number: 3 }],
  milestones: [{ id: 'ms-0eeaa261', name: 'Beta' }],
  tasks: [{ id: 'ORD-3', label: 'Fix the cart' }, { id: 'ORD-7', label: 'Pay by card' }],
};
const ctx = eventContext(project);

test('every field the server edits has a name of its own', () => {
  // The fields are read from team.TaskEditFields (internal/team/tasks.go), so a field the server adds fails here: a
  // field without a name would show its raw key.
  const go = readFileSync(new URL('../internal/team/tasks.go', import.meta.url), 'utf8');
  const list = go.match(/^var TaskEditFields = \[\]string\{([^}]*)\}/m)?.[1] ?? '';
  const fields = [...list.matchAll(/"([^"]+)"/g)].map(([, field]) => field);
  assert.ok(fields.length >= 18, 'the list is read from the Go source');
  for (const field of fields) assert.ok(FIELD_NAMES[field], field + ' has a name');
  assert.equal(FIELD_NAMES.estimate, 'estimate');
  assert.equal(FIELD_NAMES.related, 'related tasks');
  assert.equal(FIELD_NAMES.cycle, 'iteration');
  assert.equal(FIELD_NAMES.milestone, 'milestone');
});

test('a value reads as a person says it: an iteration by its number and name, a milestone by its name', () => {
  assert.equal(fieldValue('cycle', 'cy-7ce625bb', ctx), 'Iteration 2 · Payments hardening');
  assert.equal(fieldValue('cycle', 'cy-3', ctx), 'Iteration 3', 'an iteration without a name is its number');
  assert.equal(fieldValue('milestone', 'ms-0eeaa261', ctx), 'Beta');
  assert.equal(fieldValue('cycle', 'cy-gone', ctx), '(deleted)', 'an iteration that is gone');
  assert.equal(fieldValue('milestone', 'ms-gone', ctx), '(deleted)', 'a milestone that is gone');
  assert.equal(fieldValue('cycle', 'cy-7ce625bb'), 'cy-7ce625bb', 'without the project the ID is all there is');
  assert.equal(fieldValue('estimate', 5), '5 points');
  assert.equal(fieldValue('estimate', 1), '1 point');
  assert.equal(fieldValue('estimate', 0), '0 points', 'zero is an estimate, not an empty value');
  assert.equal(fieldValue('related', ['ORD-7', 'ORD-3']), 'ORD-7, ORD-3', 'related tasks by their IDs');
  assert.equal(fieldValue('parent', 'ORD-3'), 'ORD-3');
  assert.equal(fieldValue('priority', 'high'), 'High');
  assert.equal(fieldValue('anchors', ['n-cart', 'e-1', 'n-gone'], ctx), 'Cart, Cart → Payment, n-gone');
  assert.equal(fieldValue('owner', 'Alex'), 'Alex');
  for (const empty of [null, undefined, '', []]) assert.equal(fieldValue('related', empty, ctx), '—');
});

test('an edit lists each field with its old and new value', () => {
  // As seen in a task's activity before: "estimate: — → 5; related: — → ORD-7; cycle: — → cy-7ce625bb; …"
  const edit = {
    event: 'task_edited',
    task_id: 'ORD-8',
    label: 'Ship it',
    fields: ['estimate', 'related', 'cycle', 'milestone', 'description'],
    before_after: {
      estimate: [null, 5],
      related: [null, ['ORD-7']],
      cycle: [null, 'cy-7ce625bb'],
      milestone: ['ms-gone', 'ms-0eeaa261'],
    },
  };
  assert.equal(editText(edit, ctx),
    'estimate: — → 5 points; related tasks: — → ORD-7; iteration: — → Iteration 2 · Payments hardening; ' +
    'milestone: (deleted) → Beta; description');
  assert.equal(editText({ event: 'task_edited', fields: ['flavour'] }, ctx), 'flavour', 'an unknown field keeps its key');
});

test('the carry-over of a completed iteration names the iterations it moved the task between', () => {
  const carried = (to) => ({
    event: 'task_edited', task_id: 'ORD-3', actor: 'Alex', fields: ['cycle'],
    before_after: { cycle: ['cy-7ce625bb', to] }, carried_from: 'cy-7ce625bb',
  });
  assert.equal(eventDetail(carried('cy-3'), ctx), 'carried over from Iteration 2 to Iteration 3');
  assert.equal(historyLine(carried('cy-3'), ctx),
    'Task edited: Fix the cart — carried over from Iteration 2 to Iteration 3');
  // Out of any iteration: never "to the backlog", a status the close does not touch.
  assert.equal(eventDetail(carried(null), ctx), 'left without an iteration when Iteration 2 was completed');
  // An iteration deleted since, or no context, reads as any edit.
  assert.equal(eventDetail(carried('cy-gone'), ctx), 'iteration: Iteration 2 · Payments hardening → (deleted)');
  assert.equal(eventDetail(carried('cy-3'), null), 'iteration: cy-7ce625bb → cy-3');
  // An edit of a person moving a task between iterations is an edit.
  const moved = { ...carried('cy-3'), carried_from: undefined };
  assert.equal(eventDetail(moved, ctx), 'iteration: Iteration 2 · Payments hardening → Iteration 3');
});

test('the carry-over of an iteration the server completed says it was automatic', () => {
  // The server completes an ended iteration in the owner's name, at whatever hour it runs: its edits name the owner.
  const completed = (auto) => {
    const closed = { at: '2026-12-07T03:10:00.000+00:00', by: 'Alex', auto };
    return eventContext({ ...project, cycles: [{ ...project.cycles[0], closed }, project.cycles[1]] });
  };
  const carried = (to) => ({
    event: 'task_edited', task_id: 'ORD-3', actor: 'Alex', fields: ['cycle'],
    before_after: { cycle: ['cy-7ce625bb', to] }, carried_from: 'cy-7ce625bb',
  });
  const auto = completed(true);
  assert.equal(eventDetail(carried('cy-3'), auto), 'carried over automatically from Iteration 2 to Iteration 3');
  assert.equal(historyLine(carried('cy-3'), auto),
    'Task edited: Fix the cart — carried over automatically from Iteration 2 to Iteration 3');
  assert.equal(eventDetail(carried(null), auto),
    'left without an iteration when Iteration 2 was completed automatically');
  // Completed by a person, the carry-over reads as before.
  const byHand = completed(false);
  assert.equal(eventDetail(carried('cy-3'), byHand), 'carried over from Iteration 2 to Iteration 3');
  assert.equal(eventDetail(carried(null), byHand), 'left without an iteration when Iteration 2 was completed');
  // In Polish, as the two texts of a close by a person.
  const pl = translator('pl');
  assert.equal(pl.t('carried over automatically from Iteration {from} to Iteration {to}', { from: 2, to: 3 }),
    'przeniesione automatycznie z iteracji 2 do iteracji 3');
  assert.equal(pl.t('left without an iteration when Iteration {number} was completed automatically', { number: 2 }),
    'pozostawione automatycznie bez iteracji po zakończeniu iteracji 2');
});

test('a task created without a status names none; the other moves name the status they lead to', () => {
  assert.equal(statusAfter({ event: 'task_created', task_id: 'ORD-8' }), '');
  assert.equal(statusChange({ event: 'task_created', task_id: 'ORD-8' }), null);
  assert.equal(statusAfter({ event: 'task_created', status: 'triage' }), 'triage', 'a status the event carries');
  assert.equal(statusChangeText({ event: 'task_created', status: 'triage' }), '→ Triage');
  assert.equal(statusAfter({ event: 'task_claimed' }), 'in_progress');
  assert.equal(statusAfter({ event: 'task_result' }), 'review');
  assert.equal(statusAfter({ event: 'task_accepted' }), 'done');
  assert.equal(statusAfter({ event: 'task_changes_requested' }), 'in_progress');
  assert.equal(statusAfter({ event: 'task_canceled', before: 'backlog' }), 'canceled');
  assert.equal(statusChangeText({ event: 'task_canceled', before: 'backlog' }), 'Backlog → Canceled');
  assert.equal(statusChangeText({ event: 'task_reopened', before: 'canceled', after: 'todo' }), 'Canceled → To do');
  assert.equal(statusChangeText({ event: 'task_updated', before: 'todo', after: 'todo' }), '', 'a new place in the column');
  // A comment, a deletion and a restore carry the status the task had, which is no move.
  for (const event of ['task_comment', 'task_deleted', 'task_restored']) {
    assert.equal(statusAfter({ event, status: 'todo' }), '', event);
  }
});

test('a deletion reads the same now that it keeps the iteration and estimate the reports replay', () => {
  const deleted = {
    event: 'task_deleted', task_id: 'ORD-8', label: 'Ship it', status: 'todo', cycle: 'cy-3', estimate: 5,
  };
  assert.equal(historyLine(deleted, ctx), 'Task deleted: Ship it');
  assert.equal(eventDetail(deleted, ctx), '');
  assert.equal(statusChange(deleted), null);
});

test('a cancel tells what the task duplicates and why', () => {
  const cancel = { event: 'task_canceled', task_id: 'ORD-8', label: 'Ship it', before: 'todo', duplicate_of: 'ORD-3',
    reason: 'Same work as the cart fix' };
  assert.equal(eventDetail(cancel, ctx), 'Duplicate of ORD-3 · Same work as the cart fix');
  assert.equal(eventDetail({ event: 'task_canceled', before: 'todo', reason: 'Out of scope' }, ctx), 'Out of scope');
  assert.equal(eventDetail({ event: 'task_canceled', before: 'todo' }, ctx), '');
});

test('a line of the project history: the event, the task and what happened, the reason of a cancel included', () => {
  assert.equal(historyLine({ event: 'task_canceled', task_id: 'ORD-8', label: 'Ship it', before: 'backlog',
    reason: 'Out of scope' }, ctx), 'Task canceled: Ship it — Out of scope');
  assert.equal(historyLine({ event: 'task_canceled', task_id: 'ORD-8', label: 'Ship it', before: 'todo',
    duplicate_of: 'ORD-3' }, ctx), 'Task canceled: Ship it — Duplicate of ORD-3');
  assert.equal(historyLine({ event: 'task_created', task_id: 'ORD-8', label: 'Ship it' }, ctx), 'Task created: Ship it');
  assert.equal(historyLine({ event: 'task_updated', task_id: 'ORD-8', label: 'Ship it', before: 'todo',
    after: 'in_progress' }, ctx), 'State changed: Ship it — To do → In progress');
  assert.equal(historyLine({ event: 'task_reopened', task_id: 'ORD-8', label: 'Ship it', before: 'done',
    after: 'todo' }, ctx), 'Task reopened: Ship it — Done → To do');
  assert.equal(historyLine({ event: 'task_edited', task_id: 'ORD-8', label: 'Ship it', fields: ['cycle'],
    before_after: { cycle: [null, 'cy-7ce625bb'] } }, ctx), 'Task edited: Ship it — iteration: — → Iteration 2 · Payments hardening');
  // A claim and a result carry no label: the task's own title stands in, else its ID.
  assert.equal(historyLine({ event: 'task_claimed', task_id: 'ORD-7' }, ctx), 'Task claimed: Pay by card');
  assert.equal(historyLine({ event: 'task_result', task_id: 'ORD-9', result: 'Done.\nAll tests pass.' }, ctx),
    'Result reported: ORD-9 — Done.');
  assert.equal(historyLine({ event: 'task_comment', task_id: 'ORD-7', comment: 'Looks good' }, ctx),
    'Comment: Pay by card — Looks good');
  assert.equal(historyLine({ event: 'question_asked', question_id: 'q1', label: 'Which card types?' }, ctx),
    'Question from the agent: Which card types?');
  const long = 'x'.repeat(200);
  assert.ok(historyLine({ event: 'task_comment', task_id: 'ORD-7', comment: long }, ctx).endsWith('…'), 'a long text is cut');
});

test('a task event this version does not know keeps its task in the History line', () => {
  // A newer server's event: its own word, then the task (the title the event carries, the task's, else its ID).
  assert.equal(historyLine({ event: 'task_split', task_id: 'ORD-7' }, ctx), 'task_split: Pay by card');
  assert.equal(historyLine({ event: 'task_split', task_id: 'ORD-9', label: 'Ship it' }, ctx), 'task_split: Ship it');
  assert.equal(historyLine({ event: 'task_split', task_id: 'ORD-9' }, ctx), 'task_split: ORD-9');
});

test('the events of the map keep their own line', () => {
  assert.equal(historyLine({ event: 'approved', reason: 'Add the payment step', proposal_id: 'p1' }, ctx),
    'Add the payment step');
  assert.equal(historyLine({ event: 'approved', proposal_id: 'p1' }, ctx), 'Draft approved');
  assert.equal(historyLine({ event: 'something_new' }, ctx), 'something_new');
});

test('a text the server wrote on its own shows from its template, in the reader language', () => {
  const text = 'The first push to the branch {branch} ({repo} @ {commit}) started the work.';
  const params = { branch: 'claude/limit', repo: 'shop/api', commit: '1dc82b8' };
  const e = { event: 'task_updated', before: 'todo', after: 'in_progress', note: 'stale English', i18n: { text, params } };
  assert.equal(eventDetail(e, ctx), 'The first push to the branch claude/limit (shop/api @ 1dc82b8) started the work.');
  assert.ok(historyLine(e, ctx).includes('claude/limit'));
  // the catalog has each template the server writes this way, so the Polish reader gets it in Polish
  const pl = translator('pl');
  for (const key of [text,
    'The plan of the scenario {scenario} moved onto the new code of main ({source}) by itself: main changed no step it changes.',
    "⚠ Conflict with main after a merge ({source}): {steps}. Main changed the same steps as the plan of this task, so the scenario takes main's code for now and the drafts of this task wait. Build the plan again on the logic of main and send it as a new draft for this task.",
  ]) assert.notEqual(pl.t(key, params), key.replace('{branch}', 'claude/limit').replace('{repo}', 'shop/api').replace('{commit}', '1dc82b8'));
  // an edited comment is the person's text, not the template
  assert.equal(eventDetail({ event: 'task_comment', comment: 'Mine', edited_at: 'x', i18n: { text, params } }, ctx), 'Mine');
});
