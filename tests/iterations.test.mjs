import test from 'node:test';
import assert from 'node:assert/strict';
import { translator } from '../src/i18n.mjs';
import { burnUp } from '../src/projects/projects.mjs';
import {
  carriedPlaces,
  closeMoves,
  closeSummary,
  completedText,
  defaultDestination,
  destinationChoices,
  iterationReport,
  velocity,
} from '../src/projects/iterations.mjs';

// The report of a completed iteration (src/projects/iterations.mjs): what it held day by day, what was planned,
// added, removed, done and carried over, read from the history cut at the close and from the close's own record.

// A time's day in UTC: the tests do not depend on the zone they run in.
const toDay = (time) => String(time).slice(0, 10);

const CLOSED_AT = '2026-12-05T12:00:00.000+00:00';
const closed = {
  at: CLOSED_AT,
  by: 'Alex',
  auto: false,
  done: 2,
  done_points: 8,
  canceled: 0,
  carried: [{ task: 'C', to: 'c3' }, { task: 'D', to: null }],
};
const ITERATION = { id: 'it', number: 2, start: '2026-12-01', end: '2026-12-05', closed };

// Four tasks at the start (A, B, C, E); D joins on the 3rd; B is estimated anew on the 4th; E leaves on the 5th; A is
// done on the 2nd and B on the 5th; the close carries C to iteration 3 and leaves D without an iteration. F was never
// in the iteration.
const TASKS = [
  { id: 'A', label: 'Cart', cycle: 'it', status: 'done', estimate: 3, accepted_at: '2026-12-02T10:00:00Z' },
  { id: 'B', label: 'Pay', cycle: 'it', status: 'done', estimate: 5, accepted_at: '2026-12-05T09:00:00Z' },
  { id: 'C', label: 'Refunds', cycle: 'c3', status: 'todo', estimate: 3 },
  { id: 'D', label: 'Receipts', status: 'in_progress', estimate: 2 },
  { id: 'E', label: 'Coupons', status: 'todo', estimate: 1 },
  { id: 'F', label: 'Search', cycle: 'c3', status: 'todo', estimate: 5 },
];
const edit = (task, time, change, extra = {}) => ({
  event: 'task_edited', task_id: task, actor: 'Alex', time, fields: Object.keys(change), before_after: change, ...extra,
});
// The delete of a task as the server records it (team.DeleteTask): its status, and its iteration and estimate when it
// has them, which the report reads once the trash has let the task go.
const deletion = (task, time) => ({
  event: 'task_deleted', task_id: task.id, actor: 'Alex', time, label: task.label, status: task.status,
  ...(task.cycle ? { cycle: task.cycle } : {}), ...(task.estimate !== undefined ? { estimate: task.estimate } : {}),
});
// A task in the trash, deleted at a time.
const trashed = (task, time) => ({ ...task, deleted_at: time, deleted_by: 'Alex' });
const HISTORY = [
  { event: 'task_accepted', task_id: 'A', actor: 'Alex', time: '2026-12-02T10:00:00Z', before: 'review' },
  edit('D', '2026-12-03T10:00:00Z', { cycle: [null, 'it'] }),
  edit('B', '2026-12-04T10:00:00Z', { estimate: [2, 5] }),
  edit('E', '2026-12-05T08:00:00Z', { cycle: ['it', null] }),
  { event: 'task_accepted', task_id: 'B', actor: 'Alex', time: '2026-12-05T09:00:00Z', before: 'review' },
  edit('C', CLOSED_AT, { cycle: ['it', 'c3'] }, { carried_from: 'it' }),
  edit('D', CLOSED_AT, { cycle: ['it', null] }, { carried_from: 'it' }),
];

const DAYS = [
  { day: '2026-12-01', remaining: 4, remainingPoints: 9, scope: 4, scopePoints: 9, added: 0 },
  { day: '2026-12-02', remaining: 3, remainingPoints: 6, scope: 4, scopePoints: 9, added: 0 },
  { day: '2026-12-03', remaining: 4, remainingPoints: 8, scope: 5, scopePoints: 11, added: 1 },
  { day: '2026-12-04', remaining: 4, remainingPoints: 11, scope: 5, scopePoints: 14, added: 0 },
  { day: '2026-12-05', remaining: 2, remainingPoints: 5, scope: 4, scopePoints: 13, added: 0 },
];

// After the close: C is estimated anew, renamed and moved on to iteration 4; A is deleted; B is reopened and moved out
// to iteration 4.
function later() {
  const tasks = TASKS.filter((task) => task.id !== 'A').map((task) => {
    if (task.id === 'C') return { ...task, label: 'Refunds by card', estimate: 8, cycle: 'c4' };
    if (task.id === 'B') return { ...task, status: 'in_progress', cycle: 'c4' };
    return task;
  });
  const trash = [trashed(TASKS[0], '2026-12-07T11:00:00Z')];
  const history = [
    ...HISTORY,
    edit('C', '2026-12-06T10:00:00Z', { estimate: [3, 8] }),
    edit('C', '2026-12-06T11:00:00Z', { label: ['Refunds', 'Refunds by card'] }),
    edit('C', '2026-12-07T10:00:00Z', { cycle: ['c3', 'c4'] }),
    deletion(TASKS[0], '2026-12-07T11:00:00Z'),
    { event: 'task_reopened', task_id: 'B', actor: 'Alex', time: '2026-12-07T12:00:00Z', before: 'done', after: 'in_progress' },
    edit('B', '2026-12-08T10:00:00Z', { cycle: ['it', 'c4'] }),
  ];
  return { tasks, trash, history };
}

// Weeks later the trash lets the deleted tasks go: the first delete past 30 days (of F, never in the iteration) purges
// every task deleted before, and only their task_deleted events are left. Besides A, done in the iteration and deleted
// after the close: G, in it from the start and deleted on the 3rd, and E, which left it on the 5th and was deleted
// after the close, without an iteration. kept is the project before that delete, purged after it.
function purge() {
  const { tasks, trash, history } = later();
  const G = { id: 'G', label: 'Gift cards', cycle: 'it', status: 'todo', estimate: 2 };
  const [E, F] = ['E', 'F'].map((id) => tasks.find((task) => task.id === id));
  const byTime = (events) => [...events].sort((a, b) => Date.parse(a.time) - Date.parse(b.time));
  const kept = {
    tasks: tasks.filter((task) => task !== E),
    trash: [trashed(G, '2026-12-03T09:00:00Z'), ...trash, trashed(E, '2026-12-08T09:00:00Z')],
    history: byTime([...history, deletion(G, '2026-12-03T09:00:00Z'), deletion(E, '2026-12-08T09:00:00Z')]),
  };
  const purged = {
    tasks: kept.tasks.filter((task) => task !== F),
    trash: [trashed(F, '2027-01-08T09:00:00Z')],
    history: [...kept.history, deletion(F, '2027-01-08T09:00:00Z')],
  };
  return { kept, purged };
}

test('the report of a completed iteration gives its days, what was planned, added, removed, done and carried over', () => {
  const report = iterationReport(ITERATION, TASKS, HISTORY, toDay, { day: '2026-12-07' });
  assert.deepEqual(report.days, DAYS);
  assert.equal(report.unit, 'points');
  assert.deepEqual(report.ideal.map((point) => point.value), [9, 6.75, 4.5, 2.25, 0], 'from the planned points to none');
  assert.deepEqual(report.ideal.map((point) => point.day), DAYS.map((point) => point.day));
  assert.equal(report.planned, 4);
  assert.equal(report.added, 1, 'D');
  assert.equal(report.removed, 1, 'E; the carried tasks are carried, not removed');
  assert.equal(report.done, 2);
  assert.equal(report.donePoints, 8);
  assert.equal(report.canceled, 0);
  assert.deepEqual(report.carried, [{ task: 'C', to: 'c3' }, { task: 'D', to: null }]);
  assert.deepEqual(report.lists, { done: ['A', 'B'], carried: ['C', 'D'], added: ['D'], removed: ['E'] });
});

test('a completed iteration’s report stays as it was after its tasks change, but for a deleted task left out of its lists', () => {
  const before = iterationReport(ITERATION, TASKS, HISTORY, toDay, { day: '2026-12-07' });
  const { tasks, trash, history } = later();
  const after = iterationReport(ITERATION, tasks, history, toDay, { day: '2026-12-09', trash });
  assert.deepEqual(after, { ...before, lists: { ...before.lists, done: ['B'] } });
});

test('the burn-up of a completed iteration ignores what came after the close and the close’s own carry-over', () => {
  const { tasks, trash, history } = later();
  const cut = burnUp(ITERATION, tasks, history, '2026-12-09', toDay, { until: CLOSED_AT, trash });
  assert.deepEqual(cut.at(-1), { day: '2026-12-05', scope: 4, done: 2, scopePoints: 13, donePoints: 8 });
  assert.deepEqual(cut.map((point) => point.scope), [4, 4, 5, 5, 4]);
  // Without the cut the later delete, reopen and move count on the last day; the carry-over still does not.
  const uncut = burnUp(ITERATION, tasks, history, '2026-12-09', toDay, { trash });
  assert.deepEqual(uncut.at(-1), { day: '2026-12-05', scope: 2, done: 0, scopePoints: 5, donePoints: 0 });
  // Without the trash a deleted task keeps its days from its task_deleted event. One that an older server deleted,
  // whose event names neither its iteration nor its estimate, is on none of the days, as before.
  const live = burnUp(ITERATION, tasks, history, '2026-12-09', toDay, { until: CLOSED_AT });
  assert.deepEqual(live, cut);
  const older = history.map((event) => {
    if (event.event !== 'task_deleted') return event;
    const { cycle, estimate, ...rest } = event;
    return rest;
  });
  const before = burnUp(ITERATION, tasks, older, '2026-12-09', toDay, { until: CLOSED_AT });
  assert.deepEqual(before.map((point) => point.scope), [3, 3, 4, 4, 3]);
});

test('a completed iteration’s report stays as it was after the trash lets its deleted tasks go', () => {
  const { kept, purged } = purge();
  const report = ({ tasks, history, trash }) => iterationReport(ITERATION, tasks, history, toDay,
    { day: '2027-01-08', trash });
  const before = report(kept);
  assert.deepEqual(report(purged), before);
  // The deleted tasks count in it: G was planned, G and E were removed, A was done.
  assert.equal(before.planned, 5);
  assert.equal(before.removed, 2);
  assert.deepEqual(before.days.slice(0, 2).map((point) => [point.scope, point.remainingPoints]), [[5, 11], [5, 8]]);
  assert.equal(before.done, 2);
  // So does the burn-up of the Iterations page.
  const chart = ({ tasks, history, trash }) => burnUp(ITERATION, tasks, history, '2027-01-08', toDay,
    { until: CLOSED_AT, trash });
  assert.deepEqual(chart(purged), chart(kept));
});

test('the report of an open iteration runs to the day and names no carried task', () => {
  const open = { ...ITERATION, closed: undefined };
  const history = HISTORY.filter((e) => !e.carried_from);
  const tasks = TASKS.map((task) => (task.id === 'C' || task.id === 'D' ? { ...task, cycle: 'it' } : task));
  const report = iterationReport(open, tasks, history, toDay, { day: '2026-12-04' });
  assert.deepEqual(report.days.map((point) => point.day), ['2026-12-01', '2026-12-02', '2026-12-03', '2026-12-04']);
  assert.equal(report.ideal.length, 5, 'the ideal line spans the whole iteration');
  assert.equal(report.done, 1);
  assert.equal(report.donePoints, 3);
  assert.deepEqual(report.carried, []);
  assert.deepEqual(report.lists, { done: ['A'], carried: [], added: ['D'], removed: [] });
  // An iteration not begun, and no iteration at all, have an empty report.
  const empty = iterationReport(open, tasks, history, toDay, { day: '2026-11-30' });
  assert.deepEqual([empty.days, empty.ideal, empty.planned, empty.done], [[], [], 0, 0]);
  assert.deepEqual(iterationReport(null, tasks, history, toDay).days, []);
});

test('an iteration of tasks without estimates is counted in tasks', () => {
  const plain = TASKS.map(({ estimate, ...task }) => task);
  const history = HISTORY.filter((e) => !e.before_after?.estimate);
  const report = iterationReport({ ...ITERATION, closed: { ...closed, done_points: 0 } }, plain, history, toDay,
    { day: '2026-12-07' });
  assert.equal(report.unit, 'tasks');
  assert.deepEqual(report.ideal.map((point) => point.value), [4, 3, 2, 1, 0], 'from the planned tasks to none');
});

test('the velocity is what the last three completed iterations did, the oldest first', () => {
  const done = (id, number, start, points, count) => ({
    id, number, start, end: start, closed: { ...closed, done_points: points, done: count },
  });
  const cycles = [
    done('i4', 4, '2026-11-24', 13, 5),
    done('i1', 1, '2026-11-03', 5, 2),
    { id: 'i6', number: 6, start: '2026-12-08', end: '2026-12-14' },
    done('i3', 3, '2026-11-17', 0, 4),
    done('i2', 2, '2026-11-10', 8, 3),
    { id: 'i5', number: 5, start: '2026-12-01', end: '2026-12-07', closed: null },
  ];
  assert.deepEqual(velocity(cycles), [
    { id: 'i2', number: 2, donePoints: 8, done: 3 },
    { id: 'i3', number: 3, donePoints: 0, done: 4 },
    { id: 'i4', number: 4, donePoints: 13, done: 5 },
  ]);
  assert.deepEqual(velocity(cycles, 1).map((item) => item.id), ['i4']);
  assert.deepEqual(velocity([]), []);
  assert.deepEqual(velocity(undefined), []);
});

test('the unfinished tasks go by default to the next iteration not completed, else out of any iteration', () => {
  const it = { id: 'it', number: 2, start: '2026-12-01', end: '2026-12-05' };
  const i3 = { id: 'i3', number: 3, start: '2026-12-06', end: '2026-12-12' };
  const i4 = { id: 'i4', number: 4, start: '2026-12-13', end: '2026-12-19' };
  const i1 = { id: 'i1', number: 1, start: '2026-11-24', end: '2026-11-30' };
  assert.equal(defaultDestination([i4, it, i3, i1], it), i3);
  assert.equal(defaultDestination([i4, it, { ...i3, closed }, i1], it), i4, 'a completed one is skipped');
  assert.equal(defaultDestination([it, i1], it), null);
  // The menu: the next iteration, no iteration, then the other open ones by their start.
  assert.deepEqual(destinationChoices([i4, it, i3, i1], it), [i3, null, i1, i4]);
  assert.deepEqual(destinationChoices([it, { ...i1, closed }], it), [null]);
  // Only a task whose own destination differs from the one for all is sent in moves.
  assert.deepEqual(closeMoves('i3', { A: 'i3', B: null, C: 'i4' }), { B: null, C: 'i4' });
  assert.deepEqual(closeMoves(null, { A: null }), {});
  assert.deepEqual(closeMoves('i3', undefined), {});
  assert.deepEqual(closeMoves('i3', { A: null, B: 'i4' }, ['B']), { B: 'i4' }, 'only the tasks the dialog lists');
});

test('the close of an iteration sums up in one line, as the server writes it', () => {
  const cycles = [{ id: 'i3', number: 3 }, { id: 'i4', number: 4 }];
  const record = (fields) => ({ cycle: 'it', number: 2, done: 3, done_points: 8, canceled: 0, carried: 0, to: [],
    auto: false, ...fields });
  assert.equal(closeSummary(record({}), cycles), 'Iteration 2 completed: 3 done (8 points), nothing carried over.');
  assert.equal(closeSummary(record({ done_points: 0, canceled: 1, auto: true }), cycles),
    'Iteration 2 completed automatically: 3 done, 1 canceled, nothing carried over.');
  assert.equal(closeSummary(record({ carried: 2, to: [{ cycle: 'i3', count: 2 }] }), cycles),
    'Iteration 2 completed: 3 done (8 points), 2 carried over to Iteration 3.');
  assert.equal(closeSummary(record({ carried: 2, to: [{ cycle: null, count: 2 }] }), cycles),
    'Iteration 2 completed: 3 done (8 points), 2 left without an iteration.');
  assert.equal(closeSummary(record({ carried: 4, to: [{ cycle: 'i3', count: 3 }, { cycle: null, count: 1 }] }), cycles),
    'Iteration 2 completed: 3 done (8 points), 4 carried over — 3 to Iteration 3, 1 left without an iteration.');
  // An iteration deleted since is named so, not by a number it no longer has.
  assert.equal(closeSummary(record({ carried: 1, to: [{ cycle: 'gone', count: 1 }] }), cycles),
    'Iteration 2 completed: 3 done (8 points), 1 carried over to a deleted iteration.');
  assert.equal(closeSummary(record({ carried: 2, to: [{ cycle: 'gone', count: 1 }, { cycle: 'i4', count: 1 }] }), cycles),
    'Iteration 2 completed: 3 done (8 points), 2 carried over — 1 to a deleted iteration, 1 to Iteration 4.');
  assert.equal(closeSummary(null, cycles), '');
  assert.equal(closeSummary('Iteration 2', cycles), '');
});

test('a completed iteration says when it was completed and how: automatically, or by whom', () => {
  assert.equal(completedText(closed, '5 Dec'), 'Completed 5 Dec by Alex');
  assert.equal(completedText({ ...closed, by: 'Anna', auto: true }, '5 Dec'), 'Completed automatically 5 Dec',
    'the server completed it in the owner’s name: nobody to name');
  assert.equal(completedText({ ...closed, by: ' ' }, '5 Dec'), 'Completed 5 Dec', 'a record that names nobody');
  assert.equal(completedText({ at: CLOSED_AT }, '5 Dec'), 'Completed 5 Dec');
});

test('the tasks a completed iteration carried over count by where they went, the ones deleted since too', () => {
  const cycles = [{ id: 'i4', number: 4 }, { id: 'i3', number: 3 }];
  const carried = [{ task: 'A', to: 'i4' }, { task: 'B', to: null }, { task: 'C', to: 'i3' },
    { task: 'D', to: 'gone' }, { task: 'E', to: 'i4' }, { task: 'DELETED', to: 'i3' }];
  // The iterations in the order of their numbers, one deleted since after them, none last, as the update orders them.
  assert.deepEqual(carriedPlaces(carried, cycles),
    ['2 to Iteration 3', '2 to Iteration 4', '1 to a deleted iteration', '1 left without an iteration']);
  assert.deepEqual(carriedPlaces([{ task: 'A', to: null }], cycles), ['1 left without an iteration']);
  assert.deepEqual(carriedPlaces([], cycles), []);
});

test('in Polish an iteration that has ended reads apart from one that has been completed', () => {
  const pl = translator('pl');
  const date = '29 lis';
  assert.equal(pl.t('Ended {date}', { date }), 'Minęła 29 lis');
  assert.equal(pl.t('Completed {date}', { date }), 'Zakończona 29 lis');
  assert.equal(pl.t('Completed automatically {date}', { date }), 'Zakończona automatycznie 29 lis');
  assert.equal(pl.t('Completed {date} by {name}', { date, name: 'Alex' }), 'Zakończona 29 lis przez Alex');
  assert.equal(pl.t('Close ended iterations automatically'), 'Kończ automatycznie iteracje, które minęły');
  // The tasks done of an iteration, beside it completed: not the status's „Zakończone”, which reads as completed.
  assert.equal(pl.t('Done'), 'Zakończone');
  assert.equal(pl.t('Tasks done'), 'Zrobione');
});
