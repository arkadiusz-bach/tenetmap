import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle, quiet } from './render.mjs';
import {
  ABOUT_STATUSES,
  HEALTHS,
  burnUp,
  categoryOf,
  createQueue,
  currentCycle,
  cycleGroups,
  cycleState,
  dayNumber,
  hasDates,
  localDay,
  nextCycleDates,
  nextMilestone,
  overlappingCycle,
  pointOf,
  progressBy,
  progressOf,
  progressOfCounts,
  sortMilestones,
  sortProjects,
  spanOf,
  timelineScale,
} from '../src/projects/projects.mjs';

// Runs fn with the process in another time zone, as a person in that zone has it; Node reads TZ again when it
// changes.
function inZone(zone, fn) {
  const before = process.env.TZ;
  process.env.TZ = zone;
  try {
    return fn();
  } finally {
    if (before === undefined) delete process.env.TZ;
    else process.env.TZ = before;
  }
}

test('the statuses and healths the server accepts', () => {
  assert.deepEqual(ABOUT_STATUSES, ['backlog', 'planned', 'started', 'paused', 'completed', 'canceled']);
  assert.deepEqual(HEALTHS, ['on_track', 'at_risk', 'off_track']);
});

test('progress counts tasks and points by category, canceled ones outside the total', () => {
  const tasks = [
    { id: 'a', status: 'done', estimate: 3 },
    { id: 'b', status: 'in_progress', estimate: 5 },
    { id: 'c', status: 'todo' },
    { id: 'd', status: 'backlog', estimate: 2 },
    { id: 'e', status: 'canceled', estimate: 8 },
    { id: 'f', status: 'review', estimate: 1 },
    { id: 'g', status: 'triage' },
    { id: 'h' }, // a task from before statuses is to do, as on the server
    { id: 'i', status: 'qa', estimate: 0 }, // a status of a newer server: open and not known to be started
  ];
  const progress = progressOf(tasks);
  assert.deepEqual(progress.counts, { triage: 1, backlog: 1, unstarted: 3, started: 2, completed: 1, canceled: 1 });
  assert.deepEqual(progress.points, { triage: 0, backlog: 2, unstarted: 0, started: 6, completed: 3, canceled: 8 });
  assert.equal(progress.total, 8, 'every task but the canceled one');
  assert.equal(progress.done, 1);
  assert.equal(progress.pointsTotal, 11, 'the canceled 8 points do not count');
  assert.equal(progress.pointsDone, 3);
  assert.equal(progress.ratio, 1 / 8);
  assert.equal(categoryOf(undefined), 'unstarted');
  assert.equal(categoryOf('qa'), 'unstarted');
  assert.equal(categoryOf('blocked'), 'started');
});

test('progress without estimates has no points, and an empty list has nothing done', () => {
  const progress = progressOf([{ status: 'done' }, { status: 'todo' }, { status: 'canceled' }]);
  assert.equal(progress.total, 2);
  assert.equal(progress.done, 1);
  assert.equal(progress.pointsTotal, 0);
  assert.equal(progress.ratio, 0.5);
  const empty = progressOf([]);
  assert.equal(empty.total, 0);
  assert.equal(empty.ratio, 0);
  assert.equal(progressOf(undefined).total, 0);
  // Only canceled tasks: nothing counts, nothing is done.
  assert.deepEqual([progressOf([{ status: 'canceled' }]).total, progressOf([{ status: 'canceled' }]).ratio], [0, 0]);
  // Estimates that are not whole points of work count as none.
  assert.equal(progressOf([{ status: 'todo', estimate: -2 }, { status: 'todo', estimate: '5' }]).pointsTotal, 0);
});

test('progress is kept per list of tasks, so a project with thousands of tasks counts them once a poll', () => {
  const tasks = Array.from({ length: 5000 }, (_, i) => ({ id: 't' + i, status: i % 3 ? 'todo' : 'done', estimate: 1 }));
  const first = progressOf(tasks);
  assert.equal(progressOf(tasks), first, 'the same list gives the same answer without counting again');
  assert.equal(first.total, 5000);
  assert.equal(first.done, 1667);
  const next = tasks.map((task, i) => (i === 1 ? { ...task, status: 'done' } : task));
  assert.equal(progressOf(next).done, 1668, 'the next poll is a new list and is counted anew');
});

test('progress by milestone or cycle: one pass over the tasks, each id with its own counts', () => {
  const tasks = [
    { id: 'a', status: 'done', milestone: 'm1', cycle: 'c1', estimate: 2 },
    { id: 'b', status: 'todo', milestone: 'm1' },
    { id: 'c', status: 'canceled', milestone: 'm1' },
    { id: 'd', status: 'in_progress', milestone: 'm2', cycle: 'c1' },
    { id: 'e', status: 'todo' },
  ];
  const byMilestone = progressBy(tasks, 'milestone');
  assert.deepEqual([...byMilestone.keys()].sort(), ['m1', 'm2']);
  assert.deepEqual([byMilestone.get('m1').done, byMilestone.get('m1').total, byMilestone.get('m1').counts.canceled], [1, 2, 1]);
  assert.deepEqual([byMilestone.get('m2').done, byMilestone.get('m2').total], [0, 1]);
  const byCycle = progressBy(tasks, 'cycle');
  assert.deepEqual([byCycle.get('c1').done, byCycle.get('c1').total, byCycle.get('c1').pointsTotal], [1, 2, 2]);
  assert.equal(progressBy(tasks, 'cycle'), byCycle, 'kept per list and field');
  assert.equal(byCycle.get('nothing'), undefined);
});

test('progress of the counts by status the workspace list gives', () => {
  const progress = progressOfCounts({ triage: 1, todo: 3, in_progress: 2, done: 4, canceled: 5, qa: 1 });
  assert.equal(progress.total, 11);
  assert.equal(progress.done, 4);
  assert.equal(progress.counts.started, 2);
  assert.equal(progress.counts.unstarted, 4, 'to do and the unknown status');
  assert.equal(progressOfCounts({}).total, 0);
  assert.equal(progressOfCounts(undefined).ratio, 0);
});

test('a cycle is current from its first day to its last, all day long', () => {
  const cycle = { id: 'c2', number: 2, start: '2026-11-30', end: '2026-12-13' };
  assert.deepEqual(cycleState(cycle, '2026-11-29'),
    { state: 'upcoming', length: 14, elapsed: 0, daysLeft: 14, daysUntil: 1, daysSince: 0 });
  assert.deepEqual(cycleState(cycle, '2026-11-30'),
    { state: 'current', length: 14, elapsed: 1, daysLeft: 13, daysUntil: 0, daysSince: 0 }, 'the first day');
  assert.deepEqual(cycleState(cycle, '2026-12-13'),
    { state: 'current', length: 14, elapsed: 14, daysLeft: 0, daysUntil: 0, daysSince: 0 },
    'the last day: still current, no day left after it (days_left of the server)');
  assert.deepEqual(cycleState(cycle, '2026-12-14'),
    { state: 'past', length: 14, elapsed: 14, daysLeft: 0, daysUntil: 0, daysSince: 1 });
  const day = { id: 'c9', start: '2026-12-06', end: '2026-12-06' };
  assert.equal(cycleState(day, '2026-12-06').state, 'current', 'a cycle of one day');
  assert.equal(cycleState(day, '2026-12-06').daysLeft, 0);
});

test('the state of a cycle across a year boundary', () => {
  const cycle = { id: 'c3', start: '2026-12-28', end: '2027-01-10' };
  assert.equal(cycleState(cycle, '2026-12-27').daysUntil, 1);
  assert.deepEqual([cycleState(cycle, '2026-12-31').state, cycleState(cycle, '2026-12-31').daysLeft], ['current', 10]);
  assert.deepEqual([cycleState(cycle, '2027-01-01').state, cycleState(cycle, '2027-01-01').daysLeft], ['current', 9]);
  assert.equal(cycleState(cycle, '2027-01-01').elapsed, 5);
  assert.equal(cycleState(cycle, '2027-01-11').state, 'past');
  // Day numbers count calendar days, whatever the time zone and its daylight saving time.
  for (const zone of ['Europe/Warsaw', 'America/Los_Angeles', 'Pacific/Kiritimati', 'Australia/Lord_Howe']) {
    inZone(zone, () => {
      assert.equal(dayNumber('2027-01-01') - dayNumber('2026-12-31'), 1, zone);
      assert.equal(dayNumber('2026-03-30') - dayNumber('2026-03-28'), 2, zone + ' over the spring change');
      assert.equal(cycleState({ start: '2026-03-28', end: '2026-04-03' }, '2026-03-29').daysLeft, 5, zone);
    });
  }
  assert.ok(Number.isNaN(dayNumber('2026-02-30')), 'not a day');
  assert.ok(Number.isNaN(dayNumber('')), 'no day');
});

test('the current cycle and the next milestone are the ones the server names', () => {
  const cycles = [
    { id: 'c1', number: 1, name: 'Checkout basics', start: '2026-11-16', end: '2026-11-29' },
    { id: 'c2', number: 2, name: 'Payments hardening', start: '2026-11-30', end: '2026-12-13' },
    { id: 'c3', number: 3, start: '2026-12-14', end: '2026-12-27' },
  ];
  assert.equal(currentCycle(cycles, '2026-12-06').id, 'c2');
  assert.equal(currentCycle(cycles, '2026-12-13').id, 'c2', 'a cycle that ends today is current all day');
  assert.equal(currentCycle(cycles, '2026-12-14').id, 'c3');
  assert.equal(currentCycle(cycles, '2026-12-28'), null);
  assert.equal(currentCycle(undefined, '2026-12-06'), null);
  const milestones = [
    { id: 'm1', name: 'Payments MVP', target: '2026-12-15' },
    { id: 'm2', name: 'Public beta', target: '2027-01-20' },
    { id: 'm3', name: 'Fulfilment v2' },
    { id: 'm4', name: 'Same day', target: '2027-01-20' },
  ];
  assert.equal(nextMilestone(milestones, '2026-12-06').id, 'm1');
  assert.equal(nextMilestone(milestones, '2026-12-15').id, 'm1', 'a target of today is still ahead');
  assert.equal(nextMilestone(milestones, '2026-12-16').id, 'm2', 'the first of two on the same day');
  assert.equal(nextMilestone(milestones, '2027-02-01'), null, 'a milestone without a target is never next');
  assert.deepEqual(sortMilestones(milestones).map((m) => m.id), ['m1', 'm2', 'm4', 'm3']);
});

test('cycles fall into current, upcoming (soonest first) and past (latest first)', () => {
  const cycles = [
    { id: 'a', start: '2026-11-16', end: '2026-11-29' },
    { id: 'd', start: '2027-01-01', end: '2027-01-14' },
    { id: 'b', start: '2026-11-30', end: '2026-12-13' },
    { id: 'c', start: '2026-12-14', end: '2026-12-27' },
    { id: 'z', start: '2026-10-01', end: '2026-10-14' },
  ];
  const groups = cycleGroups(cycles, '2026-12-06');
  assert.deepEqual(groups.current.map((c) => c.id), ['b']);
  assert.deepEqual(groups.upcoming.map((c) => c.id), ['c', 'd']);
  assert.deepEqual(groups.past.map((c) => c.id), ['a', 'z']);
  assert.deepEqual(cycleGroups([], '2026-12-06'), { current: [], upcoming: [], past: [] });
});

test('a completed iteration is past, also on its last day, and never the current one', () => {
  const closed = { at: '2026-12-13T15:00:00Z', by: 'Alex', auto: false, done: 3, done_points: 8, canceled: 0, carried: [] };
  const cycles = [
    { id: 'a', start: '2026-11-16', end: '2026-11-29', closed },
    { id: 'b', start: '2026-11-30', end: '2026-12-13', closed },
    { id: 'c', start: '2026-12-14', end: '2026-12-27' },
  ];
  const groups = cycleGroups(cycles, '2026-12-13');
  assert.deepEqual(groups.current, []);
  assert.deepEqual(groups.upcoming.map((c) => c.id), ['c']);
  assert.deepEqual(groups.past.map((c) => c.id), ['b', 'a'], 'the latest first');
  assert.equal(currentCycle(cycles, '2026-12-13'), null);
  assert.equal(currentCycle(cycles, '2026-12-14').id, 'c');
  // A record that is not one (null, a word) leaves the iteration open.
  assert.equal(currentCycle([{ ...cycles[1], closed: null }], '2026-12-13').id, 'b');
  assert.equal(cycleGroups([{ ...cycles[1], closed: 'yes' }], '2026-12-13').current[0].id, 'b');
});

test('a new cycle starts after the last one and lasts as long, and an overlap is found as the server finds it', () => {
  const cycles = [
    { id: 'a', number: 1, start: '2026-11-16', end: '2026-11-29' },
    { id: 'b', number: 2, start: '2026-11-30', end: '2026-12-13' },
  ];
  assert.deepEqual(nextCycleDates(cycles, '2026-12-06'), { start: '2026-12-14', end: '2026-12-27' });
  assert.deepEqual(nextCycleDates([], '2026-12-06'), { start: '2026-12-06', end: '2026-12-19' }, 'two weeks from today');
  assert.deepEqual(nextCycleDates([{ id: 'x', start: '2026-01-05', end: '2026-01-11' }], '2026-12-06'),
    { start: '2026-12-06', end: '2026-12-12' }, 'after a cycle long over: from today, as long as the last');
  assert.equal(overlappingCycle(cycles, { start: '2026-12-13', end: '2026-12-20' }).number, 2, 'one shared day');
  assert.equal(overlappingCycle(cycles, { start: '2026-12-14', end: '2026-12-20' }), null);
  assert.equal(overlappingCycle(cycles, { start: '2026-11-20', end: '2026-12-01' }).number, 1);
  assert.equal(overlappingCycle(cycles, { start: '2026-11-30', end: '2026-12-14' }, 'b'), null, 'a cycle never overlaps itself');
});

test('a time of the history is a day of the person’s own calendar', () => {
  assert.equal(inZone('Europe/Warsaw', () => localDay('2026-12-05T23:30:00.000+00:00')), '2026-12-06');
  assert.equal(inZone('America/Los_Angeles', () => localDay('2026-12-06T02:00:00.000+00:00')), '2026-12-05');
  assert.equal(inZone('UTC', () => localDay('2026-12-06T00:00:00.000+00:00')), '2026-12-06');
  assert.equal(localDay('not a time'), '');
  assert.equal(localDay(undefined), '');
});

// A cycle of five days, looked at on its fourth day. Times are at noon UTC, so they are the same day in every zone of
// the test machine; the zone test below moves one across midnight.
const CYCLE = { id: 'c', number: 4, start: '2026-12-01', end: '2026-12-05' };
const noon = (day) => day + 'T12:00:00.000+00:00';
const TASKS = [
  { id: 'A', cycle: 'c', status: 'done', estimate: 3, accepted_at: noon('2026-12-02') },
  { id: 'B', cycle: 'c', status: 'todo', estimate: 2 },
  { id: 'C', cycle: 'c', status: 'done', estimate: 5, accepted_at: noon('2026-12-03') }, // no event: accepted_at tells
  { id: 'D', status: 'todo', estimate: 1 }, // moved out of the cycle on the 3rd
  { id: 'E', cycle: 'c', status: 'canceled', estimate: 4 }, // canceled on the 2nd
  { id: 'F', cycle: 'c', status: 'in_progress', estimate: 2 }, // done on the 1st, reopened on the 3rd
  { id: 'G', cycle: 'c', status: 'todo', estimate: 8 }, // estimated 1, then 8 on the 2nd
  { id: 'H', cycle: 'other', status: 'done', estimate: 13, accepted_at: noon('2026-12-01') },
];
const HISTORY = [
  { event: 'task_accepted', task_id: 'F', time: noon('2026-12-01') },
  { event: 'task_accepted', task_id: 'A', time: noon('2026-12-02') },
  { event: 'task_canceled', task_id: 'E', before: 'todo', time: noon('2026-12-02') },
  { event: 'task_edited', task_id: 'G', fields: ['estimate'], before_after: { estimate: [1, 8] }, time: noon('2026-12-02') },
  { event: 'task_created', task_id: 'B', label: 'B', time: noon('2026-12-03') },
  { event: 'task_edited', task_id: 'D', fields: ['cycle'], before_after: { cycle: ['c', null] }, time: noon('2026-12-03') },
  { event: 'task_reopened', task_id: 'F', before: 'done', after: 'in_progress', time: noon('2026-12-03') },
  { event: 'task_edited', task_id: 'H', fields: ['label'], before_after: { label: ['x', 'y'] }, time: noon('2026-12-03') },
];

test('the burn-up of a cycle follows the history: scope, done and points day by day', () => {
  assert.deepEqual(burnUp(CYCLE, TASKS, HISTORY, '2026-12-04'), [
    { day: '2026-12-01', scope: 6, done: 1, scopePoints: 16, donePoints: 2 },
    { day: '2026-12-02', scope: 5, done: 2, scopePoints: 19, donePoints: 5 },
    { day: '2026-12-03', scope: 5, done: 2, scopePoints: 20, donePoints: 8 },
    { day: '2026-12-04', scope: 5, done: 2, scopePoints: 20, donePoints: 8 },
  ]);
});

test('the burn-up starts with the cycle and stops at its end', () => {
  assert.deepEqual(burnUp(CYCLE, TASKS, HISTORY, '2026-11-30'), [], 'not started yet');
  const past = burnUp(CYCLE, TASKS, HISTORY, '2027-02-01');
  assert.deepEqual(past.map((point) => point.day), ['2026-12-01', '2026-12-02', '2026-12-03', '2026-12-04', '2026-12-05']);
  assert.deepEqual(past.at(-1), { day: '2026-12-05', scope: 5, done: 2, scopePoints: 20, donePoints: 8 });
  // Without any history the tasks of today are taken for every day, done ones from their accepted_at; E, canceled
  // with no time of it, is out on every day.
  assert.deepEqual(burnUp(CYCLE, TASKS, undefined, '2026-12-02').map((point) => [point.scope, point.done]), [[5, 0], [5, 1]]);
  const canceledLate = [{ id: 'K', cycle: 'c', status: 'canceled', estimate: 1, canceled_at: noon('2026-12-02') }];
  assert.deepEqual(burnUp(CYCLE, canceledLate, [], '2026-12-03').map((point) => point.scope), [1, 0, 0],
    'canceled_at tells when, without an event');
});

test('the burn-up counts a change on the day it happened where the person is', () => {
  const tasks = [{ id: 'X', cycle: 'c', status: 'done', estimate: 1 }];
  const history = [{ event: 'task_accepted', task_id: 'X', time: '2026-12-02T23:30:00.000+00:00' }];
  const days = (zone) => inZone(zone, () => burnUp(CYCLE, tasks, history, '2026-12-03').map((point) => point.done));
  assert.deepEqual(days('Europe/Warsaw'), [0, 0, 1], 'half past midnight of the 3rd in Warsaw');
  assert.deepEqual(days('America/New_York'), [0, 1, 1], 'evening of the 2nd in New York');
});

test('a finished cycle’s burn-up ends at the progress it shows, also for work the history places after its end', () => {
  const cycle = { id: 'c1', number: 1, start: '2026-11-16', end: '2026-11-29' };
  const tasks = [
    // Done without a dated event (no task_accepted, no accepted_at) and put into the cycle after it ended, as the
    // seed of the test server does.
    { id: 'cart', cycle: 'c1', status: 'done', estimate: 3 },
    // In the cycle from its start, its result accepted after the cycle ended.
    { id: 'late', cycle: 'c1', status: 'done', estimate: 2 },
  ];
  const history = [
    { event: 'task_accepted', task_id: 'late', time: noon('2026-12-02') },
    { event: 'task_edited', task_id: 'cart', fields: ['cycle', 'estimate'],
      before_after: { cycle: [null, 'c1'], estimate: [null, 3] }, time: noon('2026-12-06') },
  ];
  const series = burnUp(cycle, tasks, history, '2026-12-06');
  assert.equal(series.length, 14);
  assert.deepEqual(series[0], { day: '2026-11-16', scope: 1, done: 0, scopePoints: 2, donePoints: 0 });
  assert.deepEqual(series.at(-2), { day: '2026-11-28', scope: 1, done: 0, scopePoints: 2, donePoints: 0 });
  assert.deepEqual(series.at(-1), { day: '2026-11-29', scope: 2, done: 2, scopePoints: 5, donePoints: 5 },
    'its last day says what its progress says: 2 of 2 tasks done, 5 of 5 points');
  // A cycle under way keeps the days of the history up to today.
  const running = burnUp({ ...cycle, end: '2026-12-13' }, tasks, history, '2026-12-03');
  assert.deepEqual(running.at(-1), { day: '2026-12-03', scope: 1, done: 1, scopePoints: 2, donePoints: 2 });
});

test('the timeline of one project spans its months with a month of room on each side', () => {
  const scale = timelineScale([{ start: '2026-11-02', target: '2027-01-20' }], '2026-12-06');
  assert.equal(scale.start, '2026-10-01');
  assert.equal(scale.end, '2027-02-28');
  assert.equal(scale.days, 151);
  assert.deepEqual(scale.months.map((m) => [m.year, m.month]), [[2026, 10], [2026, 11], [2026, 12], [2027, 1], [2027, 2]]);
  assert.equal(scale.months[0].offset, 0);
  assert.equal(scale.months[1].offset, 31 / 151);
  assert.equal(scale.months[1].width, 30 / 151);
  assert.ok(Math.abs(scale.months.reduce((sum, m) => sum + m.width, 0) - 1) < 1e-9, 'the months fill the scale');
  const bar = spanOf(scale, '2026-11-02', '2027-01-20');
  assert.equal(bar.left, 32 / 151);
  assert.equal(bar.width, 80 / 151, 'both ends inclusive');
  assert.equal(pointOf(scale, '2026-12-06'), (66 + 0.5) / 151);
  assert.equal(scale.today, pointOf(scale, '2026-12-06'));
});

test('the timeline of projects years apart, and of no dated project', () => {
  const scale = timelineScale([
    { start: '2024-03-10', target: '2024-06-30' },
    { start: '2027-01-01', target: '2027-03-31', marks: ['2027-05-02'] },
    { start: '2023-01-01' }, // one date only: not on the timeline, so it does not widen it
  ], '2026-12-06');
  assert.equal(scale.start, '2024-02-01');
  assert.equal(scale.end, '2027-06-30', 'a milestone after the target widens the scale');
  assert.equal(scale.months.length, 41);
  assert.deepEqual(scale.months.filter((m) => m.month === 1).map((m) => m.year), [2025, 2026, 2027]);
  assert.equal(scale.days, dayNumber('2027-06-30') - dayNumber('2024-02-01') + 1);
  const none = timelineScale([{}, { target: '2027-06-20' }, { start: '2025-01-01', marks: ['2025-02-01'] }], '2026-12-06');
  assert.deepEqual([none.start, none.end, none.days], ['2026-11-01', '2027-01-31', 92]);
  assert.deepEqual(timelineScale([], '2026-12-06').months.map((m) => m.month), [11, 12, 1]);
  assert.equal(hasDates({ about: { start: '2026-01-01', target: '2026-02-01' } }), true);
  assert.equal(hasDates({ about: { target: '2026-02-01' } }), false);
  assert.equal(hasDates({}), false);
});

test('the timeline keeps to three years before today and five after, and a bar that runs past the edge says so', () => {
  const scale = timelineScale([
    { start: '2026-11-02', target: '2062-01-20' }, // 2062 for 2026: a year mistyped
    { start: '1926-03-01', target: '1926-04-01' },
  ], '2026-12-06');
  assert.equal(scale.start, '2023-12-01');
  assert.equal(scale.end, '2031-12-31');
  assert.equal(scale.months.length, 97);
  const long = spanOf(scale, '2026-11-02', '2062-01-20');
  assert.deepEqual([long.cutStart, long.cutEnd], [false, true]);
  assert.ok(Math.abs(long.left + long.width - 1) < 1e-9, 'it reaches the end of the scale');
  const old = spanOf(scale, '1926-03-01', '1926-04-01');
  assert.deepEqual([old.left, old.width, old.cutStart, old.cutEnd], [0, 1 / scale.days, true, false],
    'a bar wholly before the scale is a day at its start');
  const inside = spanOf(scale, '2026-11-02', '2027-01-20');
  assert.deepEqual([inside.cutStart, inside.cutEnd], [false, false]);
});

test('the projects table sorts by name, target and progress, missing values last either way', () => {
  const items = [
    { id: 'b', name: 'billing', about: { target: '2027-03-01' }, counts: { done: 1, todo: 3 } },
    { id: 'a', name: 'Atlas', counts: {} },
    { id: 'c', name: 'Checkout', about: { target: '2026-12-20' }, counts: { done: 3, todo: 1 } },
    { id: 'd', name: 'docs', about: { status: 'planned' }, counts: { canceled: 2 } },
    { id: 'e', name: 'Émile', about: { target: '2027-01-15' }, counts: { done: 2, todo: 2 } },
  ];
  const ids = (key, direction) => sortProjects(items, key, direction).map((item) => item.id);
  assert.deepEqual(ids('name', 'asc'), ['a', 'b', 'c', 'd', 'e'], 'letter case and accents do not split the order');
  assert.deepEqual(ids('name', 'desc'), ['e', 'd', 'c', 'b', 'a']);
  assert.deepEqual(ids('target', 'asc'), ['c', 'e', 'b', 'a', 'd']);
  assert.deepEqual(ids('target', 'desc'), ['b', 'e', 'c', 'a', 'd'], 'no target stays last');
  assert.deepEqual(ids('progress', 'asc'), ['b', 'e', 'c', 'a', 'd'], 'no counted task: no progress, last');
  assert.deepEqual(ids('progress', 'desc'), ['c', 'e', 'b', 'a', 'd']);
  assert.deepEqual(sortProjects([], 'name', 'asc'), []);
  assert.notEqual(sortProjects(items, 'name', 'asc'), items, 'a new list; the given one keeps its order');
  assert.equal(items[0].id, 'b');
});

test('the tasks are counted by status once per list, a task without one as to do', async () => {
  const { statusCounts } = await import('../src/projects/projects.mjs');
  const tasks = [{ status: 'review' }, { status: 'review' }, {}, { status: 'blocked' }, { status: 'qa' }];
  assert.deepEqual(statusCounts(tasks), { review: 2, todo: 1, blocked: 1, qa: 1 });
  assert.equal(statusCounts(tasks), statusCounts(tasks), 'kept per list');
  assert.deepEqual(statusCounts(undefined), {});
});

test('the queue runs saves one after another, and a refused one does not stop the next', async () => {
  const run = createQueue();
  const order = [];
  const step = (name, ms, fail = false) => () => new Promise((resolve, reject) => {
    order.push('start ' + name);
    setTimeout(() => {
      order.push('end ' + name);
      if (fail) reject(new Error(name));
      else resolve(name);
    }, ms);
  });
  const first = run(step('status', 20, true));
  const second = run(step('lead', 1));
  await assert.rejects(first, /status/);
  assert.equal(await second, 'lead');
  assert.deepEqual(order, ['start status', 'end status', 'start lead', 'end lead']);
});

test('a control waits for its request: a second press sends nothing, another control stays free', async () => {
  const { createWaiting } = await import('../src/projects/projects.mjs');
  let changes = 0;
  const waiting = createWaiting(() => {
    changes += 1;
  });
  let release;
  const first = waiting.run(['status'], () => new Promise((resolve) => {
    release = resolve;
  }));
  assert.equal(waiting.has('status'), true, 'busy while its save and the reload after it are on their way');
  let sent = false;
  assert.equal(await waiting.run(['status'], async () => {
    sent = true;
  }), undefined);
  assert.equal(sent, false, 'a double click or a held Enter sends it once');
  assert.equal(await waiting.run(['lead'], async () => 'lead saved'), 'lead saved', 'another control is free');
  release('status saved');
  assert.equal(await first, 'status saved');
  assert.equal(waiting.has('status'), false, 'free again once it is done');
  await assert.rejects(waiting.run(['icon', 'color'], async () => {
    throw new Error('refused');
  }), /refused/);
  assert.equal(waiting.has('icon') || waiting.has('color'), false, 'a failed request frees its controls too');
  assert.equal(changes, 6, 'every start and end redraws the page');
});

test('an iteration, a milestone or dates the server would refuse are named before they are sent, in the server’s words', async () => {
  const { cycleProblem, datesProblem, milestoneProblem } = await import('../src/projects/projects.mjs');
  const cycles = [
    { id: 'a', number: 1, start: '2026-11-16', end: '2026-11-29' },
    { id: 'b', number: 2, start: '2026-11-30', end: '2026-12-13' },
  ];
  assert.equal(cycleProblem(cycles, { start: '2026-12-13', end: '2026-12-20' }), 'This iteration overlaps iteration 2.');
  assert.equal(cycleProblem(cycles, { start: '2026-12-20', end: '2026-12-14' }), 'An iteration ends on or after its start.');
  assert.equal(cycleProblem(cycles, { start: '', end: '2026-12-14' }), 'An iteration needs a start and an end.');
  assert.equal(cycleProblem(cycles, { start: '2026-12-14', end: '2026-12-27' }), '');
  assert.equal(cycleProblem(cycles, { start: '2026-11-30', end: '2026-12-14' }, 'b'), '', 'an iteration moved over its own days');
  assert.equal(cycleProblem(cycles, { start: '2026-12-14', end: '2026-12-27', name: ' ' + 'x'.repeat(80) + ' ' }), '');
  assert.equal(cycleProblem(cycles, { start: '2026-12-14', end: '2026-12-27', name: 'x'.repeat(81) }),
    'The name of an iteration has at most 80 characters.');
  const milestones = [{ id: 'm1', name: 'Payments MVP' }];
  assert.equal(milestoneProblem(milestones, { name: ' payments mvp ' }), 'Another milestone has this name.');
  assert.equal(milestoneProblem(milestones, { name: 'Payments MVP' }, 'm1'), '', 'a milestone keeps its own name');
  assert.equal(milestoneProblem(milestones, { name: '  ' }), 'A milestone needs a name of at most 120 characters.');
  assert.equal(milestoneProblem(milestones, { name: 'Ż'.repeat(121) }), 'A milestone needs a name of at most 120 characters.');
  assert.equal(milestoneProblem(milestones, { name: '📦'.repeat(120) }), '', 'characters, not UTF-16 units');
  assert.equal(datesProblem('2027-01-21', '2027-01-20'), 'The start cannot come after the target date.');
  assert.equal(datesProblem('2027-01-20', '2027-01-20'), '');
  assert.equal(datesProblem('', '2027-01-20'), '');
});

test('the planning requests name the project and the action as the server reads them', async () => {
  const api = await import('../src/projects/projectsApi.mjs');
  const sent = [];
  const teamRequest = (path, body) => {
    sent.push([path, body]);
    return Promise.resolve({ id: 'saved' });
  };
  assert.deepEqual(await api.saveAbout(teamRequest, 'orders', { status: 'started' }), { id: 'saved' });
  await api.postUpdate(teamRequest, 'orders', { health: 'at_risk', text: 'Retries need a look.' });
  await api.deleteUpdate(teamRequest, 'orders', 'up-1');
  await api.saveMilestone(teamRequest, 'orders', { id: 'ms-1', name: 'Beta', target: '', description: '' });
  await api.deleteMilestone(teamRequest, 'orders', 'ms-1');
  await api.saveCycle(teamRequest, 'orders', { start: '2026-12-14', end: '2026-12-27', name: '' });
  await api.deleteCycle(teamRequest, 'orders', 'cy-1');
  const meta = (body) => ['/api/project/meta', { project_id: 'orders', ...body }];
  assert.deepEqual(sent, [
    meta({ action: 'about_save', values: { status: 'started' } }),
    meta({ action: 'update_post', values: { health: 'at_risk', text: 'Retries need a look.' } }),
    meta({ action: 'update_delete', update_id: 'up-1' }),
    meta({ action: 'milestone_save', values: { id: 'ms-1', name: 'Beta', target: '', description: '' } }),
    meta({ action: 'milestone_delete', milestone_id: 'ms-1' }),
    meta({ action: 'cycle_save', values: { start: '2026-12-14', end: '2026-12-27', name: '' } }),
    meta({ action: 'cycle_delete', cycle_id: 'cy-1' }),
  ]);
});

test('the workspace list is read once per call, and a refusal carries the server’s message', async () => {
  const { fetchProjects } = await import('../src/projects/projectsApi.mjs');
  const calls = [];
  const answer = (ok, status, body) => async (url) => {
    calls.push(url);
    return { ok, status, json: async () => (body instanceof Error ? Promise.reject(body) : body) };
  };
  assert.deepEqual(await fetchProjects(answer(true, 200, { items: [{ id: 'orders' }] })), [{ id: 'orders' }]);
  assert.deepEqual(calls, ['/api/projects']);
  assert.deepEqual(await fetchProjects(answer(true, 200, {})), []);
  await assert.rejects(fetchProjects(answer(false, 403, { error: 'Only the owner sees the list of projects.' })),
    { message: 'Only the owner sees the list of projects.', status: 403 });
  await assert.rejects(fetchProjects(answer(false, 502, new SyntaxError('not JSON'))), { message: 'Connection error.' });
});

// --- the pages, rendered on the server side of React -----------------------------------------------------------------
// The project of the test server's demo data (the seed of wave 2): three cycles, three milestones, an about card and
// two status updates, seen on 6 December 2026.

const PAGES = `
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import ProjectOverview from './src/projects/ProjectOverview.jsx';
import CyclesPage from './src/projects/CyclesPage.jsx';
import ProjectsPage, { ProjectsView } from './src/projects/ProjectsPage.jsx';
import { Description, Properties, Summary } from './src/projects/About.jsx';
import DateField from './src/projects/DateField.jsx';
import { Confirm, focusTarget, formatDay, formatRange, questionKeys } from './src/projects/parts.jsx';
import { PageProvider } from './src/shell/PageContext.jsx';
export { React, renderToStaticMarkup, ProjectOverview, CyclesPage, ProjectsPage, ProjectsView, formatDay, formatRange };
export { Confirm, DateField, Description, Properties, Summary, focusTarget, questionKeys, PageProvider };
`;
let loaded = null;
const pages = () => (loaded ??= bundle(PAGES));
// The same pages for a reader of Polish: the language the app would take from the cookie, fixed.
let polishLoaded = null;
const polishPages = () => (polishLoaded ??= bundle(PAGES, {
  '../i18n.mjs': `import { translator } from './src/i18n.mjs';
export * from './src/i18n.mjs';
export const language = 'pl';
export const { t, tn } = translator('pl');`,
}));

const DAY = '2026-12-06';
const MEMBERS = [
  { name: 'Anna', kind: 'human' },
  { name: 'Codex MCP', kind: 'agent' },
  { name: 'Marek', kind: 'human' },
  { name: 'Panel agent', kind: 'agent', internal: true },
  { name: 'Gone', kind: 'human', revoked: true },
];
const CYCLES = [
  { id: 'c1', number: 1, name: 'Checkout basics', start: '2026-11-16', end: '2026-11-29' },
  { id: 'c2', number: 2, name: 'Payments hardening', start: '2026-11-30', end: '2026-12-13' },
  { id: 'c3', number: 3, start: '2026-12-14', end: '2026-12-27' },
];
const MILESTONES = [
  { id: 'm3', name: 'Fulfilment v2', description: 'No date yet.' },
  { id: 'm2', name: 'Public beta', target: '2027-01-20', description: 'Open the shop to the first hundred customers.' },
  { id: 'm1', name: 'Payments MVP', target: '2026-12-15', description: 'Card payments end to end.' },
];
const ABOUT = {
  summary: 'Orders, payments and shipping for the shop.',
  description: 'The order system takes a cart to a paid, shipped order.\n\n'
    + '- **Scope:** cart, payment, fulfilment\n- **Out of scope:** returns',
  status: 'started',
  lead: 'Anna',
  start: '2026-11-02',
  target: '2027-01-20',
  icon: '📦',
  color: '#2563eb',
};
const UPDATES = [
  { id: 'u1', health: 'on_track', text: 'Cart and the order form are done.', author: 'Alex',
    time: '2026-12-01T09:00:00.000+00:00' },
  { id: 'u2', health: 'at_risk', text: 'The provider changed its retry rules. **Retries** need a second look.',
    author: 'Alex', time: '2026-12-05T09:00:00.000+00:00' },
];
const ORDER_TASKS = [
  { id: 'ORD-1', label: 'Idempotency key', status: 'in_progress', estimate: 5, cycle: 'c2', milestone: 'm1',
    owner: 'Codex MCP' },
  { id: 'ORD-2', label: 'Declined card message', status: 'todo', estimate: 2, cycle: 'c2', milestone: 'm1',
    owner: 'Anna' },
  { id: 'ORD-3', label: 'Load test', status: 'todo', estimate: 13, cycle: 'c3', milestone: 'm2' },
  { id: 'ORD-4', label: 'Runbook', status: 'backlog', estimate: 3, milestone: 'm1' },
  { id: 'ORD-5', label: 'Retry failed payments', status: 'done', estimate: 5, cycle: 'c2', milestone: 'm1',
    accepted_at: '2026-12-03T10:00:00.000+00:00' },
  { id: 'ORD-6', label: 'Authorise the card', status: 'review', estimate: 8, cycle: 'c2', milestone: 'm1' },
  { id: 'ORD-7', label: 'Cart', status: 'done', cycle: 'c1', accepted_at: '2026-11-20T10:00:00.000+00:00' },
  { id: 'ORD-8', label: 'Old idea', status: 'canceled', cycle: 'c2', canceled_at: '2026-12-02T10:00:00.000+00:00' },
];
const ORDERS = {
  id: 'orders', name: 'Order system', revision: 7, nodes: [], edges: [], questions: [], history: [],
  board: { key: 'ORD' }, tasks: ORDER_TASKS, about: ABOUT, cycles: CYCLES, milestones: MILESTONES, updates: UPDATES,
};
const BARE = { id: 'atlas', name: 'Atlas', revision: 2, nodes: [], edges: [], questions: [], history: [], tasks: [] };

// The page props of the app for a project, with the day fixed.
function pageProps({ project = ORDERS, snapshot, ...rest } = {}) {
  const noop = () => {};
  const projects = [{ id: project.id, name: project.name, revision: project.revision }];
  return {
    snapshot: snapshot === undefined ? { project, projects, members: MEMBERS, me: 'Alex', generation: 3 } : snapshot,
    project, projects, members: MEMBERS, me: 'Alex', pid: project.id, request: noop, teamRequest: noop, navigate: noop,
    openPage: noop, openSystem: noop, openTask: noop, openElement: noop, openProject: noop, newProject: noop, busy: false, params: {},
    day: DAY, ...rest,
  };
}

// The HTML of a page and whatever React or a component printed while rendering it (a finding each); tiptap's notice
// that its editor does not render on the server is the one expected (quiet in tests/render.mjs).
function rendered(renderToStaticMarkup, node) {
  const printed = [];
  const { warn, error } = console;
  console.warn = (...args) => printed.push(args.join(' '));
  console.error = (...args) => printed.push(args.join(' '));
  try {
    return { html: quiet(() => renderToStaticMarkup(node)), printed };
  } finally {
    console.warn = warn;
    console.error = error;
  }
}
const ENTITIES = { amp: '&', lt: '<', gt: '>', quot: '"', '#x27': "'" };
const textOf = (html) => html.replace(/<[^>]+>/g, ' ').replace(/&(amp|lt|gt|quot|#x27);/g, (_, name) => ENTITIES[name])
  .replace(/\s+/g, ' ');
// The parts of the HTML from each opening of a tag with this attribute to the next one.
const pieces = (html, attribute) => html.split(attribute).slice(1);

test('the overview shows the about card, the progress, the current iteration, the milestones and the updates', async () => {
  const { React, renderToStaticMarkup, ProjectOverview, formatDay, formatRange } = await pages();
  const { html, printed } = rendered(renderToStaticMarkup, React.createElement(ProjectOverview, pageProps()));
  const text = textOf(html);
  assert.match(html, /<h2 class="pg-title">.*📦.*Order system.*<\/h2>/s, 'the icon and the name head the page');
  assert.ok(text.includes('Orders, payments and shipping for the shop.'), 'the summary');
  assert.ok(html.includes('<strong>Scope:</strong>'), 'the description is Markdown');
  // Every property is a control named with its value.
  assert.ok(html.includes('aria-label="Status: In progress"'));
  assert.ok(html.includes('aria-label="Lead: Anna"'));
  assert.ok(html.includes('aria-label="Start date: ' + formatDay('2026-11-02') + '"'));
  assert.ok(html.includes('aria-label="Target date: ' + formatDay('2027-01-20') + '"'));
  assert.match(html, /title="Health of the latest update"[^>]*>.*?At risk/s, 'the health of the latest update');
  assert.match(html, /<span class="pg-chip-icon" aria-hidden="true"><span class="pj-health-dot warn"/,
    'the dot is the chip’s icon, set apart from the word');
  // Progress: canceled tasks count nowhere; the categories lead to the Tasks page.
  assert.ok(text.includes('2 of 7 tasks done'), text);
  assert.ok(text.includes('5 of 36 points'));
  assert.match(html, /aria-label="Progress of the project" aria-valuemin="0" aria-valuemax="100" aria-valuenow="29"/);
  for (const count of ['Backlog 1', 'To do 2', 'Started 2', 'Done 2', 'Canceled 1']) {
    assert.ok(text.includes(count), count);
  }
  // Each count is what its link opens: a status of a newer server is not counted under To do (status todo).
  const newer = { ...ORDERS, tasks: [...ORDER_TASKS, { id: 'ORD-9', label: 'Newer', status: 'qa' }] };
  const withNewer = textOf(rendered(renderToStaticMarkup,
    React.createElement(ProjectOverview, pageProps({ project: newer }))).html);
  assert.ok(withNewer.includes('To do 2'), 'To do counts the tasks the To do filter shows');
  // The current iteration in one line.
  assert.ok(text.includes('Current iteration Iteration 2 Payments hardening'), 'the current iteration');
  assert.ok(text.includes(formatRange('2026-11-30', '2026-12-13')));
  assert.ok(text.includes('7 days left'));
  // Milestones by target, the next one marked, each with the progress of its tasks.
  const items = pieces(html, '<li class="pj-ms"').map((item) => textOf(item.slice(0, item.indexOf('</li>'))));
  assert.deepEqual(items.map((item) => item.match(/Payments MVP|Public beta|Fulfilment v2/)[0]),
    ['Payments MVP', 'Public beta', 'Fulfilment v2']);
  assert.deepEqual(items.map((item) => / Next /.test(item)), [true, false, false]);
  assert.ok(items[0].includes('1/5') && items[1].includes('0/1') && items[2].includes('0/0'));
  // Updates newest first; the owner may delete their own.
  assert.ok(text.indexOf('The provider changed') < text.indexOf('Cart and the order form'), 'newest first');
  assert.ok(html.includes('<strong>Retries</strong>'));
  assert.equal(html.split('aria-label="Delete this update"').length - 1, 2);
  assert.ok(!html.includes('pj-setup'), 'a planned project has no setup steps');
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});

test('an update of a completed iteration sums it up in the reader’s language and leads to its report', async () => {
  const iteration = (fields) => ({
    cycle: 'c1', number: 1, name: 'Checkout basics', done: 3, done_points: 8, canceled: 1, carried: 3,
    to: [{ cycle: 'c2', count: 2 }, { cycle: null, count: 1 }], auto: false, ...fields,
  });
  const updates = [
    ...UPDATES,
    { id: 'u3', health: 'at_risk', text: 'Stored in the language of whoever completed it.', author: 'Alex',
      time: '2026-12-05T10:00:00.000+00:00', iteration: iteration({}) },
    { id: 'u4', health: 'on_track', text: 'Stored in English.', author: 'Alex', time: '2026-12-05T11:00:00.000+00:00',
      iteration: iteration({ auto: true, canceled: 0, carried: 0, to: [] }) },
  ];
  const props = pageProps({ project: { ...ORDERS, updates } });
  const render = ({ React, renderToStaticMarkup, PageProvider, ProjectOverview }) => rendered(renderToStaticMarkup,
    React.createElement(PageProvider, { value: props }, React.createElement(ProjectOverview, props)));
  const { html, printed } = render(await pages());
  const text = textOf(html);
  assert.ok(text.includes('Iteration 1 completed: 3 done (8 points), 1 canceled, 3 carried over — 2 to Iteration 2, '
    + '1 left without an iteration.'), text);
  assert.ok(text.includes('Iteration 1 completed automatically: 3 done (8 points), nothing carried over.'), text);
  assert.ok(!text.includes('Stored in'), 'the record in the reader’s language, not the text kept with it');
  assert.equal(html.match(/<button type="button" class="pj-link pj-update-report">Open the report<\/button>/g)?.length, 2);
  assert.deepEqual(printed, []);
  // In Polish an iteration is feminine.
  const polish = render(await polishPages());
  const pl = textOf(polish.html);
  assert.ok(pl.includes('Iteracja 1 zakończona: zrobione 3 (8 pkt), anulowane 1, przeniesione 3 — 2 do iteracji 2, '
    + '1 bez iteracji.'), pl);
  assert.ok(pl.includes('Iteracja 1 zakończona automatycznie: zrobione 3 (8 pkt), nic nie przeniesiono.'), pl);
  assert.ok(pl.includes('Otwórz raport'));
  assert.deepEqual(polish.printed, []);
});

test('the overview of a project with nothing planned offers the three steps, each a button', async () => {
  const { React, renderToStaticMarkup, ProjectOverview } = await pages();
  const page = React.createElement(ProjectOverview, pageProps({ project: BARE }));
  const { html, printed } = rendered(renderToStaticMarkup, page);
  const setup = html.slice(html.indexOf('pj-setup'));
  const steps = [...setup.matchAll(/<button[^>]*class="pj-step"[^>]*>(.*?)<\/button>/gs)]
    .map(([, inner]) => textOf(inner));
  assert.equal(steps.length, 3);
  assert.deepEqual(steps.map((step) => step.match(/Describe it|Add a milestone|Plan an iteration/)?.[0]),
    ['Describe it', 'Add a milestone', 'Plan an iteration']);
  assert.ok(textOf(html).includes('No tasks yet.'));
  assert.ok(textOf(html).includes('No updates yet.'));
  assert.ok(html.includes('aria-label="Status"') && html.includes('aria-label="Lead"'),
    'empty properties keep their names');
  assert.deepEqual(printed, []);
});

test('the project pages wait for their project', async () => {
  const { React, renderToStaticMarkup, ProjectOverview, CyclesPage } = await pages();
  const stand = { id: 'orders', name: 'New diagram', revision: 0, nodes: [], edges: [], tasks: [], history: [] };
  for (const Page of [ProjectOverview, CyclesPage]) {
    for (const snapshot of [null, { project: BARE, members: [], me: 'Alex', generation: 1 }]) {
      const page = React.createElement(Page, pageProps({ project: stand, snapshot }));
      const { html, printed } = rendered(renderToStaticMarkup, page);
      assert.match(html, /role="status"[^>]*>Loading…</);
      assert.ok(!html.includes('pj-setup') && !html.includes('pg-empty'));
      assert.deepEqual(printed, []);
    }
  }
});

test('Iterations shows the current, upcoming and past iterations, and the tasks of the current one by status', async () => {
  const { React, renderToStaticMarkup, CyclesPage, formatDay } = await pages();
  const { html, printed } = rendered(renderToStaticMarkup, React.createElement(CyclesPage, pageProps()));
  const sections = [...html.matchAll(/<h3 [^>]*class="pg-section-title"[^>]*>([^<]*)</g)].map(([, title]) => title);
  assert.deepEqual(sections, ['Current iteration', 'Upcoming', 'Past']);
  const cycles = pieces(html, 'data-cycle-id="');
  assert.deepEqual(cycles.map((piece) => piece.slice(0, 2)), ['c2', 'c3', 'c1']);
  const [current, upcoming, past] = cycles.map(textOf);
  assert.ok(current.includes('Iteration 2 Payments hardening') && current.includes('7 days left'), current);
  assert.ok(current.includes('1 of 4 tasks done') && current.includes('5 of 20 points'), current);
  assert.ok(upcoming.includes('Iteration 3') && upcoming.includes('Starts in 8 days'), upcoming);
  assert.ok(past.includes('Ended ' + formatDay('2026-11-29')), past);
  // A burn-up for the iterations that have begun.
  assert.deepEqual(cycles.map((piece) => piece.includes('class="pj-burnup"')), [true, false, true]);
  // The tasks of the current iteration, grouped by status in the order of the work; no task of another iteration.
  const heads = [...html.matchAll(/<h4 class="pj-group-head"[^>]*>(.*?)<\/h4>/gs)]
    .map(([, inner]) => textOf(inner).trim());
  assert.deepEqual(heads, ['To do 1', 'In progress 1', 'To review 1', 'Done 1', 'Canceled 1']);
  const rows = [...html.matchAll(/data-task-id="([^"]+)"/g)].map(([, id]) => id);
  assert.deepEqual(rows, ['ORD-2', 'ORD-1', 'ORD-6', 'ORD-5', 'ORD-8']);
  assert.ok(html.includes('aria-label="Edit Iteration 2"') && html.includes('aria-label="Delete Iteration 2"'));
  assert.ok(textOf(html).includes('New iteration'));
  assert.deepEqual(printed, []);
});

test('Iterations without an iteration says what an iteration is and offers the first', async () => {
  const { React, renderToStaticMarkup, CyclesPage } = await pages();
  const page = React.createElement(CyclesPage, pageProps({ project: BARE }));
  const { html, printed } = rendered(renderToStaticMarkup, page);
  assert.match(html, /<h3 class="pg-empty-title">No iterations yet<\/h3>/);
  assert.match(html, /<p class="pg-empty-text">An iteration is a week or two of work to finish together; its tasks show how it goes, day by day.<\/p>/);
  assert.match(html, /<button type="button" class="btn primary small">New iteration<\/button>/);
  assert.deepEqual(printed, []);
});

// Iteration 1 completed on 30 November: its task ORD-7 done, ORD-1 carried over to iteration 2.
const CLOSE = {
  at: '2026-11-30T09:00:00.000+00:00', by: 'Alex', auto: false, done: 1, done_points: 0, canceled: 0,
  carried: [{ task: 'ORD-1', to: 'c2' }],
};
const COMPLETED = {
  ...ORDERS,
  cycles: [{ ...CYCLES[0], closed: CLOSE }, CYCLES[1], CYCLES[2]],
  history: [{ event: 'task_edited', task_id: 'ORD-1', actor: 'Alex', time: CLOSE.at, fields: ['cycle'],
    before_after: { cycle: ['c1', 'c2'] }, carried_from: 'c1' }],
};
// The same close made by the server, in the owner's name.
const AUTO_COMPLETED = {
  ...COMPLETED, cycles: [{ ...CYCLES[0], closed: { ...CLOSE, auto: true } }, CYCLES[1], CYCLES[2]],
};

test('"Complete iteration" shows from an iteration’s last day and never on a completed one, whose title opens its report', async () => {
  const { React, renderToStaticMarkup, CyclesPage, formatDay } = await pages();
  const render = (project, day = DAY) => rendered(renderToStaticMarkup,
    React.createElement(CyclesPage, pageProps({ project, day })));
  const completes = (html) => [...html.matchAll(/aria-label="Complete iteration: (Iteration \d+)"/g)].map(([, name]) => name);
  // On 6 December iteration 2 has a week left; iteration 1 has ended and is not completed yet.
  const open = render(ORDERS).html;
  assert.deepEqual(completes(open), ['Iteration 1']);
  // Its name begins with its visible label, so speech input reaches it by what it shows (WCAG 2.5.3).
  assert.match(open, /<button type="button" class="btn small primary" data-focus="complete:c1" aria-label="Complete iteration: Iteration 1">Complete iteration<\/button>/);
  assert.ok(open.includes('aria-label="Report of Iteration 2"'), 'the current iteration’s report, a live preview');
  // On its last day iteration 2 can be completed.
  assert.deepEqual(completes(render(ORDERS, '2026-12-13').html), ['Iteration 2', 'Iteration 1']);
  // A completed iteration: no Complete and no Edit; its title opens its report; it says when it was completed.
  const { html, printed } = render(COMPLETED);
  assert.deepEqual(completes(html), []);
  const past = pieces(html, 'data-cycle-id="').find((piece) => piece.startsWith('c1'));
  assert.match(past, /title="Iteration 1 · Checkout basics: open the report of this iteration"/);
  assert.ok(!past.includes('aria-label="Edit Iteration 1"'), 'a completed iteration cannot be changed');
  assert.ok(past.includes('aria-label="Delete Iteration 1"'), 'it can still be deleted');
  assert.ok(!past.includes('aria-label="Report of Iteration 1"'), 'its title is the way to its report');
  // Completed by a person, it names them; completed by the server, it says so.
  assert.ok(textOf(past).includes('Completed ' + formatDay('2026-11-30') + ' by Alex'), textOf(past));
  const auto = pieces(render(AUTO_COMPLETED).html, 'data-cycle-id="').find((piece) => piece.startsWith('c1'));
  assert.ok(textOf(auto).includes('Completed automatically ' + formatDay('2026-11-30')), textOf(auto));
  assert.ok(textOf(past).includes('1 of 2 tasks done'), 'its numbers are those of its close: 1 done, 1 carried over');
  assert.deepEqual(printed, []);
});

test('the report of a completed iteration shows its numbers, its burndown and its tasks in place of the list', async () => {
  const { React, renderToStaticMarkup, CyclesPage, formatDay, formatRange } = await pages();
  const render = (report, project = COMPLETED) => rendered(renderToStaticMarkup,
    React.createElement(CyclesPage, pageProps({ project, params: { report } })));
  const { html, printed } = render('c1');
  const text = textOf(html);
  assert.ok(!html.includes('data-cycle-id='), 'the report in place of the list');
  assert.match(html, /<h2 class="pg-title">Report of Iteration 1 · Checkout basics<\/h2>/);
  // When it was completed, and by whom or automatically.
  const subtitle = (when) => '<span class="pg-subtitle">' + formatRange('2026-11-16', '2026-11-29') + ' · ' + when
    + '</span>';
  assert.ok(html.includes(subtitle('Completed ' + formatDay('2026-11-30') + ' by Alex')), html);
  assert.ok(render('c1', AUTO_COMPLETED).html.includes(subtitle('Completed automatically ' + formatDay('2026-11-30'))));
  assert.match(html, /<button type="button" class="btn small"[^>]*>.*?Back to iterations<\/button>/s);
  for (const part of ['Planned 2', 'Added 0', 'Taken out 0', 'Tasks done 1', 'Canceled 0', 'Carried over 1']) {
    assert.ok(text.includes(part), part);
  }
  assert.match(html, new RegExp('<svg class="pj-burndown" viewBox="0 0 \\d+ \\d+" preserveAspectRatio="none" role="img" '
    + 'aria-label="Burndown, ' + formatDay('2026-11-29') + ': 5 of 5 points remaining">'));
  assert.ok(html.includes('class="pj-bd-ideal"') && html.includes('class="pj-bd-remaining"'));
  assert.match(html, /aria-expanded="false" aria-controls="[^"]+">Show the numbers<\/button>/);
  // The tasks it did and carried over, each to where it went.
  const rows = [...html.matchAll(/data-task-id="([^"]+)"/g)].map(([, id]) => id);
  assert.deepEqual(rows, ['ORD-7', 'ORD-1']);
  assert.match(html, /<span class="pj-dest">.*?Iteration 2 · Payments hardening<\/span>/s);
  assert.deepEqual(printed, []);
  // The open current iteration has a live preview; an upcoming or unknown one shows the list.
  const live = textOf(render('c2').html);
  assert.ok(live.includes('Report of Iteration 2 · Payments hardening') && live.includes('Remaining 3'), live);
  for (const report of ['c3', 'nope']) assert.ok(render(report).html.includes('data-cycle-id="c2"'), report);
});

test('the report counts the tasks carried over by where they went, the ones deleted since too', async () => {
  const { React, renderToStaticMarkup, CyclesPage } = await pages();
  // ORD-1 and ORD-90 went to iteration 2, ORD-91 to an iteration deleted since, ORD-92 to none; only ORD-1 is left.
  const carried = [{ task: 'ORD-1', to: 'c2' }, { task: 'ORD-90', to: 'c2' }, { task: 'ORD-91', to: 'c9' },
    { task: 'ORD-92', to: null }];
  const project = { ...COMPLETED, cycles: [{ ...CYCLES[0], closed: { ...CLOSE, carried } }, CYCLES[1], CYCLES[2]] };
  const { html, printed } = rendered(renderToStaticMarkup,
    React.createElement(CyclesPage, pageProps({ project, params: { report: 'c1' } })));
  // Under the number, the iterations in the order of their numbers, a deleted one after them, none last.
  assert.ok(html.includes('<div class="pj-stat"><dt>Carried over</dt><dd>4</dd><dd class="pj-stat-split"><ul>'
    + '<li>2 to Iteration 2</li><li>1 to a deleted iteration</li><li>1 left without an iteration</li></ul></dd></div>'),
  html);
  // The list holds the tasks people can open, each with where it went.
  const rows = [...html.matchAll(/data-task-id="([^"]+)"/g)].map(([, id]) => id);
  assert.deepEqual(rows, ['ORD-7', 'ORD-1']);
  // Nothing carried over: no split, and an open iteration has none either.
  assert.ok(!rendered(renderToStaticMarkup, React.createElement(CyclesPage, pageProps({
    project: { ...COMPLETED, cycles: [{ ...CYCLES[0], closed: { ...CLOSE, carried: [] } }, CYCLES[1], CYCLES[2]] },
    params: { report: 'c1' } }))).html.includes('pj-stat-split'));
  assert.ok(!rendered(renderToStaticMarkup, React.createElement(CyclesPage, pageProps({ params: { report: 'c2' } })))
    .html.includes('pj-stat-split'));
  assert.deepEqual(printed, []);
});

test('in Polish an iteration that has ended reads apart from one that has been completed', async () => {
  const { React, renderToStaticMarkup, CyclesPage, formatDay } = await polishPages();
  const render = (project, params = {}) => rendered(renderToStaticMarkup,
    React.createElement(CyclesPage, pageProps({ project, params })));
  const item = (html, id) => textOf(pieces(html, 'data-cycle-id="').find((piece) => piece.startsWith(id)));
  // On 6 December iteration 1 has ended (on 29 November) and is not completed: it can be.
  const open = render(ORDERS);
  const ended = item(open.html, 'c1');
  assert.ok(ended.includes('Minęła ' + formatDay('2026-11-29')), ended);
  assert.ok(ended.includes('Zakończ iterację') && !ended.includes('Zakończona'), ended);
  // The name of its Complete button begins with its visible label, in Polish too (WCAG 2.5.3).
  assert.match(open.html, /data-focus="complete:c1" aria-label="Zakończ iterację: Iteracja 1">Zakończ iterację<\/button>/);
  assert.ok(textOf(render(ORDERS, { report: 'c1' }).html).includes('Minęła ' + formatDay('2026-11-29')),
    'the live report of an ended iteration');
  // Completed on 30 November by Alex, or by the server.
  const done = render(COMPLETED);
  const completed = item(done.html, 'c1');
  assert.ok(completed.includes('Zakończona ' + formatDay('2026-11-30') + ' przez Alex'), completed);
  assert.ok(item(render(AUTO_COMPLETED).html, 'c1').includes('Zakończona automatycznie ' + formatDay('2026-11-30')));
  // Its report: the tasks done are „Zrobione”, not the status „Zakończone” that reads as completed beside it.
  const report = render(COMPLETED, { report: 'c1' });
  const text = textOf(report.html);
  assert.ok(text.includes('Zakończona ' + formatDay('2026-11-30') + ' przez Alex'), text);
  assert.ok(text.includes('Zrobione 1') && !text.includes('Zakończone'), text);
  // Its burndown names the ideal line as a line, not „Idealnie” (perfectly), which reads as praise.
  assert.ok(report.html.includes('<span class="pj-legend-ideal">Linia idealna</span>'), report.html);
  for (const { printed } of [open, done, report]) assert.deepEqual(printed, []);
});

let dialogLoaded = null;
const dialogs = () => (dialogLoaded ??= bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import CompleteIteration from './src/projects/CompleteIteration.jsx';
export { React, renderToStaticMarkup, CompleteIteration };
`));

test('the close dialog counts the iteration’s work and offers where all and each unfinished task go', async () => {
  const { React, renderToStaticMarkup, CompleteIteration } = await dialogs();
  const noop = () => {};
  const props = { cycle: CYCLES[1], cycles: CYCLES, tasks: ORDER_TASKS, busy: false, onComplete: noop, onClose: noop };
  const render = (more) => rendered(renderToStaticMarkup,
    React.createElement(CompleteIteration, { ...props, ...more }));
  const { html, printed } = render({});
  const text = textOf(html);
  assert.match(html, /^<dialog class="pj-complete" aria-labelledby="[^"]+">/);
  assert.ok(text.includes('Complete Iteration 2 · Payments hardening'));
  for (const part of ['Tasks done 1', 'Points 5 of 20', 'Unfinished 3']) assert.ok(text.includes(part), part);
  assert.match(html, /<button type="button" class="pj-prop" aria-haspopup="menu" aria-expanded="false" aria-labelledby="[^"]+">.*?Iteration 3<\/span><\/button>/s,
    'the next iteration for all');
  const rows = [...html.matchAll(/data-task-id="([^"]+)"/g)].map(([, id]) => id);
  assert.deepEqual(rows, ['ORD-2', 'ORD-1', 'ORD-6'], 'the unfinished tasks in the order of the work');
  assert.ok(html.includes('aria-label="Where ORD-2 goes: Iteration 3"'));
  assert.match(html, /<button type="submit" class="btn primary">Complete iteration<\/button>/);
  assert.match(html, /<button type="button" class="btn">Cancel<\/button>/);
  assert.ok(!html.includes('<select'), 'no native select');
  assert.deepEqual(printed, []);
  // After the last iteration the tasks are left without an iteration, unless sent elsewhere.
  const last = render({ cycle: CYCLES[2] }).html;
  assert.ok(last.includes('aria-label="Where ORD-3 goes: No iteration"'));
  // An iteration whose every task is finished says so and has no destination to choose.
  const finished = render({ cycle: CYCLES[0] }).html;
  assert.ok(textOf(finished).includes('Every task of this iteration is finished.'));
  assert.ok(!finished.includes('aria-haspopup="menu"'));
});

test('a refused close shows the server’s answer in the dialog, by its buttons, and keeps the choices', async () => {
  const { React, renderToStaticMarkup, CompleteIteration } = await dialogs();
  const noop = () => {};
  const props = { cycle: CYCLES[1], cycles: CYCLES, tasks: ORDER_TASKS, busy: false, onComplete: noop, onClose: noop };
  const render = (more) => rendered(renderToStaticMarkup,
    React.createElement(CompleteIteration, { ...props, ...more }));
  const answer = 'Iteration 2 can be completed from its last day, 2026-12-13.';
  const line = '<p class="pj-problem" role="alert">' + answer + '</p>';
  const { html, printed } = render({ refusal: answer });
  // In the error style of the page's own forms, read out at once, in the dialog right before its buttons.
  assert.ok(html.includes(line + '<div class="form-actions">'), html);
  // The rest as before it: the destination of all and of each task, the tasks, and the buttons, none of them busy.
  const before = render({}).html;
  assert.equal(html.replace(line, ''), before);
  assert.ok(before.includes('aria-label="Where ORD-2 goes: Iteration 3"'));
  assert.ok(!before.includes('role="alert"'), 'no refusal, no message');
  assert.deepEqual(printed, []);
});

test('a refused close shows in its dialog while that is open, and in the app’s alert once it has gone', async () => {
  const page = await projectSource('CyclesPage.jsx');
  // The request tells the app to leave the refusal to the page while the dialog is open: the app's alert would sit
  // behind the dialog's backdrop. The dialog stays open, its choices kept; the next attempt or opening starts clean.
  const pattern = (...parts) => new RegExp(parts.join(''));
  assert.match(page, /const request = \(path, body\) => teamRequest\(path, body, \{ onRefusal \}\);/);
  assert.match(page, pattern(String.raw`const onRefusal = \(error\) => \{\s*`,
    String.raw`if \(showing\.current !== cycle\.id\) return false;\s*`,
    String.raw`setRefusal\(error\.message \|\| String\(error\)\);\s*return true;\s*\};`));
  assert.match(page, /<CompleteIteration cycle=\{closing\}[^>]* refusal=\{refusal\}/);
  assert.match(page, pattern(String.raw`showing\.current = closingId;\s*`,
    String.raw`return \(\) => \{\s*showing\.current = '';\s*\};\s*\}, \[closingId\]\);`));
  const { readFile } = await import('node:fs/promises');
  const app = await readFile(new URL('../src/app.jsx', import.meta.url), 'utf8');
  // The app: a refusal that onRefusal shows (answering true) stays out of the alert; else the alert shows it.
  assert.match(app, pattern(String.raw`function teamRequest\(path, body, \{ onRefusal \} = \{\}\) \{\s*`,
    String.raw`return run\(async \(\) => \{[^}]*\}, onRefusal\);`));
  assert.match(app, pattern(String.raw`async function run\(fn, onRefusal\) \{[^}]*\} catch \(e\) \{\s*`,
    String.raw`if \(!onRefusal\?\.\(e\)\) fail\(e\);`));
});

test('the close request names where all the unfinished tasks go and only the tasks that go elsewhere', async () => {
  const api = await import('../src/projects/projectsApi.mjs');
  const { closeMoves } = await import('../src/projects/iterations.mjs');
  const sent = [];
  const teamRequest = (path, body) => {
    sent.push([path, body]);
    return Promise.resolve({ cycle: {}, moved: [], update: {} });
  };
  await api.completeCycle(teamRequest, 'orders', 'c2', 'c3', closeMoves('c3', { 'ORD-1': null, 'ORD-2': 'c3' }));
  await api.completeCycle(teamRequest, 'orders', 'c2', null, {});
  await api.completeCycle(teamRequest, 'orders', 'c2');
  const meta = (body) => ['/api/project/meta', { project_id: 'orders', action: 'cycle_complete', ...body }];
  assert.deepEqual(sent, [
    meta({ cycle_id: 'c2', to: 'c3', moves: { 'ORD-1': null } }),
    meta({ cycle_id: 'c2', to: null }),
    meta({ cycle_id: 'c2' }),
  ]);
  // The dialog sends the destinations it shows, and the page sends them as the dialog gives them.
  assert.match(await projectSource('CompleteIteration.jsx'), /onComplete\(to, closeMoves\(to, own, unfinished\.map\(\(task\) => task\.id\)\)\)/);
  assert.match(await projectSource('CyclesPage.jsx'), /completeCycle\(request, pid, cycle\.id, to, moves\)/);
});

const LINES = [
  {
    id: 'orders', name: 'Order system', key: 'ORD', revision: 7, about: ABOUT,
    counts: { backlog: 1, todo: 2, in_progress: 1, review: 1, done: 2, canceled: 1 }, open: 5, waiting: 2,
    latest_update: UPDATES[1], next_milestone: { id: 'm1', name: 'Payments MVP', target: '2026-12-15' },
    current_cycle: { id: 'c2', number: 2, name: 'Payments hardening', start: '2026-11-30', end: '2026-12-13' },
  },
  { id: 'atlas', name: 'Atlas', key: 'ATL', revision: 2, counts: { todo: 3 }, open: 3, waiting: 0 },
  {
    id: 'billing', name: 'Billing', key: 'BIL', revision: 4,
    about: { status: 'completed', start: '2026-06-01', target: '2026-09-30' }, counts: { done: 4 }, open: 0, waiting: 0,
  },
];

test('Projects lists every project with its progress, and draws the dated ones on a timeline', async () => {
  const { React, renderToStaticMarkup, ProjectsView, formatDay } = await pages();
  const props = { items: LINES, day: DAY, current: ORDERS, sort: { key: 'name', direction: 'asc' }, onSort: () => {},
    openProject: () => {} };
  const { html, printed } = rendered(renderToStaticMarkup, React.createElement(ProjectsView, props));
  const rows = pieces(html, '<tr data-project-id="').map((row) => row.slice(0, row.indexOf('</tr>')));
  assert.deepEqual(rows.map((row) => row.slice(0, row.indexOf('"'))), ['atlas', 'billing', 'orders']);
  assert.match(html, /<th[^>]*aria-sort="ascending"[^>]*>.*?Name/s);
  assert.equal(html.split('aria-sort=').length - 1, 1, 'one sorted column');
  const orders = textOf(rows[2]);
  for (const part of ['Order system', 'ORD', 'In progress', 'At risk', 'Anna', formatDay('2027-01-20')]) {
    assert.ok(orders.includes(part), part + ' in ' + orders);
  }
  const values = rows.map((row) => row.match(/aria-valuenow="(\d+)"/)[1]);
  assert.deepEqual(values, ['0', '100', '29']);
  assert.match(rows[2], /<span class="pg-chip warn" title="At risk">/, 'a health cut short by its column names itself');
  // The number columns have short headers; the whole name is their title and what a screen reader hears.
  const head = (name) => html.match(new RegExp('<th[^>]*title="' + name + '"[^>]*>(.*?)</th>', 's'))?.[1] ?? '';
  assert.match(head('Open tasks'), /^<span aria-hidden="true">Tasks<\/span><span class="pj-sr">Open tasks<\/span>$/);
  assert.match(head('Waiting for you'),
    /^<span aria-hidden="true">Inbox<\/span><span class="pj-sr">Waiting for you<\/span>$/);
  // The timeline: a bar per dated project, the milestones of the open project as marks, today as a line.
  assert.equal(html.split('class="pj-tl-month"').length - 1, 10, 'May 2026 to February 2027');
  const bars = [...html.matchAll(/data-bar-id="([^"]+)"/g)].map(([, id]) => id);
  assert.deepEqual(bars, ['billing', 'orders']);
  assert.equal(html.split('class="pj-tl-mark"').length - 1, 2);
  assert.match(html, /<span class="pj-tl-today" style="left:[^"]*"><\/span>/,
    'one line for today, with no tooltip it can’t show');
  const undated = html.slice(html.indexOf('pj-tl-undated'));
  assert.ok(textOf(undated).includes('Atlas') && textOf(undated).includes('Set dates'));
  assert.deepEqual(printed, []);
});

test('Projects waits for the list, and keeps the app’s new-project window', async () => {
  const { React, renderToStaticMarkup, ProjectsPage } = await pages();
  const { html, printed } = rendered(renderToStaticMarkup, React.createElement(ProjectsPage, pageProps()));
  assert.match(html, /<h2 class="pg-title">Projects<\/h2>/);
  assert.match(html, /<button type="button" class="btn small primary"[^>]*>.*?New project<\/button>/s);
  assert.match(html, /role="status"[^>]*>Loading…</);
  assert.deepEqual(printed, []);
});

test('a control of the about card whose save is on its way says it is busy and takes no second edit', async () => {
  const { React, renderToStaticMarkup, Description, Properties, Summary } = await pages();
  const noop = () => {};
  const busy = (key) => key === 'status' || key === 'start';
  const props = { about: ABOUT, latest: UPDATES[1], members: MEMBERS, me: 'Alex', openDate: '', problem: '', busy,
    onDates: noop, onDateOpen: noop, onSave: noop, onLook: noop, lookOpen: false };
  const { html, printed } = rendered(renderToStaticMarkup, React.createElement(Properties, props));
  const control = (name) => html.match(new RegExp('<button[^>]*aria-label="' + name + '[^"]*"[^>]*>'))[0];
  for (const name of ['Status', 'Start date']) {
    assert.match(control(name), /aria-busy="true"/, name);
    assert.match(control(name), /aria-disabled="true"/, name);
  }
  for (const name of ['Lead', 'Target date', 'Icon and color']) assert.doesNotMatch(control(name), /aria-busy/, name);
  const summary = (value) => rendered(renderToStaticMarkup,
    React.createElement(Summary, { value: 'Orders.', editing: false, busy: value, onEdit: noop, onSave: noop })).html;
  assert.match(summary(true), /aria-busy="true"/);
  assert.doesNotMatch(summary(false), /aria-busy/);
  const description = rendered(renderToStaticMarkup, React.createElement(Description,
    { value: 'Text.', editing: false, busy: true, onEdit: noop, onSave: noop })).html;
  assert.match(description, /aria-label="Edit the description"[^>]*aria-busy="true"/);
  assert.deepEqual(printed, []);
});

test('“Set dates” opens the overview at the date that is missing, and opens nothing when both are set', async () => {
  const { React, renderToStaticMarkup, ProjectOverview } = await pages();
  const opened = (about) => {
    const page = React.createElement(ProjectOverview,
      pageProps({ project: { ...ORDERS, about }, params: { edit: 'dates' } }));
    const { html } = rendered(renderToStaticMarkup, page);
    return [...html.matchAll(/<input type="date"[^>]*aria-label="([^"]+)"/g)].map(([, label]) => label);
  };
  assert.deepEqual(opened({ ...ABOUT, target: undefined }), ['Target date']);
  assert.deepEqual(opened({ ...ABOUT, start: undefined, target: undefined }), ['Start date']);
  assert.deepEqual(opened(ABOUT), []);
});

test('Tab leaves an open date field for the next control: its clear button is out of the tab order', async () => {
  const { React, renderToStaticMarkup, DateField } = await pages();
  const { html } = rendered(renderToStaticMarkup, React.createElement(DateField,
    { value: '2026-11-02', label: 'Start date', placeholder: 'Start', open: true, onSave: () => {} }));
  assert.match(html, /<input type="date"[^>]*aria-label="Start date"/);
  assert.match(html.match(/<button[^>]*pj-date-clear[^>]*>/)[0], /tabindex="-1"/);
});

test('the question before a delete takes no second press while the delete is on its way', async () => {
  const { React, renderToStaticMarkup, Confirm } = await pages();
  const question = (busy) => rendered(renderToStaticMarkup, React.createElement(Confirm,
    { text: 'Delete “Iteration 2”?', confirm: 'Delete', busy, onConfirm: () => {}, onCancel: () => {} })).html;
  // Busy, not disabled: a disabled button would drop the focus it has to the page.
  assert.match(question(true),
    /<button type="button" class="btn small pj-danger" aria-busy="true" aria-disabled="true">Delete<\/button>/);
  assert.match(question(false), /<button type="button" class="btn small pj-danger">Delete<\/button>/);
});

// The rules of a stylesheet: [{media, selectors, declarations}], comments left out; media is the condition of the
// @media block a rule is in ('' at the top level).
function cssRules(text) {
  const source = text.replace(/\/\*[\s\S]*?\*\//g, '');
  const rules = [];
  const read = (from, to, media) => {
    let at = from;
    while (at < to) {
      const open = source.indexOf('{', at);
      if (open < 0 || open >= to) return;
      const head = source.slice(at, open).trim();
      if (head.startsWith('@media')) {
        let depth = 1;
        let close = open + 1;
        for (; depth > 0; close += 1) depth += source[close] === '{' ? 1 : source[close] === '}' ? -1 : 0;
        read(open + 1, close - 1, head.slice('@media'.length).trim());
        at = close;
        continue;
      }
      const close = source.indexOf('}', open);
      const declarations = {};
      for (const part of source.slice(open + 1, close).split(';')) {
        const colon = part.indexOf(':');
        if (colon > 0) declarations[part.slice(0, colon).trim()] = part.slice(colon + 1).trim();
      }
      rules.push({ media, selectors: head.split(',').map((selector) => selector.trim()), declarations });
      at = close + 1;
    }
  };
  read(0, source.length, '');
  return rules;
}

test('the timeline’s names column and its lines share one width, and the names stay over the marks', async () => {
  const { readFile } = await import('node:fs/promises');
  const rules = cssRules(await readFile(new URL('../src/projects/projects.css', import.meta.url), 'utf8'));
  const style = (selector, media = '') => Object.assign({}, ...rules
    .filter((rule) => rule.media === media && rule.selectors.includes(selector)).map((rule) => rule.declarations));
  // The column is as wide as the custom property says, padding and border included, and the box of the month lines
  // and today's line starts where the tracks of the bars do.
  const label = style('.pj-tl-label');
  assert.equal(label['box-sizing'], 'border-box');
  assert.equal(label.flex, '0 0 var(--pj-tl-label)');
  assert.equal(style('.pj-tl-lines').left, 'var(--pj-tl-label)');
  assert.match(style('.pj-tl-inner')['min-width'], /^calc\(var\(--pj-tl-label\) \+ /);
  assert.match(style('.pj-tl')['--pj-tl-label'], /^\d+px$/);
  // A narrower screen changes the width only, so the column and the lines move together there too.
  const narrow = rules.filter((rule) => rule.media && rule.selectors.some((selector) => selector.startsWith('.pj-tl')));
  assert.ok(narrow.length > 0);
  for (const rule of narrow) {
    assert.deepEqual(Object.keys(rule.declarations).filter((name) => !name.startsWith('--')), [],
      rule.selectors.join(', '));
  }
  // The month header over the names, the names over the marks and today's line, those over the bars.
  const z = (selector) => Number(style(selector)['z-index']);
  assert.ok(z('.pj-tl-head') > z('.pj-tl-label'));
  assert.ok(z('.pj-tl-label') > z('.pj-tl-mark') && z('.pj-tl-label') > z('.pj-tl-today'));
  assert.ok(z('.pj-tl-mark') > z('.pj-tl-bar') && z('.pj-tl-today') > z('.pj-tl-bar'));
});

// --- the fixes of the final review (FD2A) ----------------------------------------------------------------------------

const projectSource = async (name) => {
  const { readFile } = await import('node:fs/promises');
  return readFile(new URL('../src/projects/' + name, import.meta.url), 'utf8');
};

test('the question before a delete starts on Cancel, and a held Enter presses nothing', async () => {
  const { React, renderToStaticMarkup, Confirm, questionKeys } = await pages();
  const { html } = rendered(renderToStaticMarkup, React.createElement(Confirm,
    { text: 'Delete “Iteration 2”?', confirm: 'Delete', onConfirm: () => {}, onCancel: () => {} }));
  const buttons = [...html.matchAll(/<button([^>]*)>([^<]*)<\/button>/g)];
  assert.deepEqual(buttons.map(([, , text]) => text), ['Delete', 'Cancel'], 'Delete is still there, for Tab and Enter');
  assert.deepEqual(buttons.filter(([, attrs]) => /autofocus/.test(attrs)).map(([, , text]) => text), ['Cancel'],
    'a second Enter deletes nothing');

  let canceled = 0;
  const keys = questionKeys(() => {
    canceled += 1;
  });
  const press = (key, more = {}) => {
    const event = { key, repeat: false, defaultPrevented: false, prevented: false, ...more };
    event.preventDefault = () => {
      event.prevented = true;
    };
    event.stopPropagation = () => {};
    keys(event);
    return event;
  };
  assert.equal(press('Enter', { repeat: true }).prevented, true, 'the key held since the trash button presses nothing');
  assert.equal(press('Enter').prevented, false, 'a new press of Enter answers');
  assert.equal(canceled, 0);
  assert.equal(press('Escape').prevented, true);
  assert.equal(canceled, 1, 'Escape cancels');
  press('Escape', { defaultPrevented: true });
  assert.equal(canceled, 1, 'an Escape something inside took stays its own');
});

test('Escape in the description editor or a milestone form with unsaved text asks before it throws the text away', async () => {
  const about = await projectSource('About.jsx');
  const form = about.slice(about.indexOf('function DescriptionForm'));
  assert.match(form, /<InlineEditor onCancel=\{onClose\} dirty=\{draft\.trim\(\) !== initial\.trim\(\)\}>/);
  assert.doesNotMatch(form, /escapeCloses/, 'Escape is the inline editor’s: it asks first when the text changed');
  const milestones = await projectSource('Milestones.jsx');
  assert.match(milestones,
    /<InlineEditor className="pj-form" onCancel=\{onCancel\}\s+dirty=\{milestoneChanged\(milestone, \{ name, target, description \}\)\}>/);
  const { milestoneChanged } = await import('../src/projects/projects.mjs');
  const milestone = { id: 'm1', name: 'Payments MVP', target: '2026-12-15', description: 'Card payments end to end.' };
  const values = { name: 'Payments MVP', target: '2026-12-15', description: 'Card payments end to end.' };
  assert.equal(milestoneChanged(milestone, values), false);
  assert.equal(milestoneChanged(milestone, { ...values, name: 'Payments MVP ' }), false,
    'spaces around a name are no change: the form sends the name trimmed');
  assert.equal(milestoneChanged(milestone, { ...values, name: 'Payments' }), true);
  assert.equal(milestoneChanged(milestone, { ...values, target: '' }), true);
  assert.equal(milestoneChanged(null, { name: '', target: '', description: '' }), false, 'an empty new milestone');
  assert.equal(milestoneChanged(null, { name: '', target: '', description: 'Why' }), true);
  // The question speaks the inline editor's words, in Polish too.
  const { translator } = await import('../src/i18n.mjs');
  const pl = translator('pl');
  assert.equal(pl.t('Continue editing'), 'Kontynuuj edycję');
  assert.equal(pl.t('Discard changes'), 'Odrzuć zmiany');
});

test('the focus never drops to the page: a control that went falls back to its section’s first control', async () => {
  const { focusTarget } = await pages();
  globalThis.CSS ??= { escape: (value) => value };
  const element = (name) => ({ name });
  const root = (found) => ({
    querySelector: (selector) => {
      const key = /data-focus="([^"]+)"/.exec(selector)?.[1];
      if (key) return found[key] ?? null;
      return found.control ?? null;
    },
  });
  const add = element('Add milestone');
  const field = element('the name of the new milestone');
  assert.equal(focusTarget(root({ add, control: field }), 'add'), add);
  assert.equal(focusTarget(root({ control: field }), 'add'), field, 'Add milestone is hidden while its form is open');
  assert.equal(focusTarget(root({ next: add, control: field }), 'gone', 'next'), add, 'the keys in order');
  assert.equal(focusTarget(null, 'add'), null);

  const cycles = await projectSource('CyclesPage.jsx');
  assert.match(cycles, /focusTarget\(root\.current, removed \? 'new' : key\)/, 'after a delete of an iteration');
  assert.match(cycles, /focusTarget\(root\.current, 'open:' \+ groups\.past\[PAST_SHOWN\]\.id\)/, 'the first older iteration');
  assert.match(cycles, /\[data-task-id="\$\{CSS\.escape\(list\[shown\.length\]\.id\)\}"\] \.tk-open/,
    'the first task shown more');
  const milestones = await projectSource('Milestones.jsx');
  assert.match(milestones, /focusTarget\(root\.current, removed \? 'add' : key\)/);
  const updates = await projectSource('Updates.jsx');
  assert.match(updates, /focusTarget\(root\.current, removed \? 'post' : key\)/);
  assert.match(updates, /focusTarget\(root\.current, 'update:' \+ feed\[FEED_PAGE\]\.id\)/, 'the first older update');
  const overview = await projectSource('ProjectOverview.jsx');
  assert.match(overview, /focusKey\(root\.current, 'planning'\)/, 'the planning section in place of the last milestone');
  const projects = await projectSource('ProjectsPage.jsx');
  assert.match(projects, /retried\.current/, 'after Retry the focus goes to the list');
});

test('"Show more tasks" in the current iteration shows the next hundred, not the whole rest', async () => {
  const { moreRows } = await import('../src/projects/projects.mjs');
  assert.equal(moreRows(100, 350, 100), 200);
  assert.equal(moreRows(300, 350, 100), 350);
  const cycles = await projectSource('CyclesPage.jsx');
  assert.match(cycles, /moreRows\(shown\.length, list\.length, ROWS_SHOWN\)/);
  assert.doesNotMatch(cycles, /\[status\]: true/);
});

test('a milestone’s and an iteration’s whole name is in the tooltip of its link, cut or not', async () => {
  const { React, renderToStaticMarkup, ProjectOverview, CyclesPage } = await pages();
  const overview = rendered(renderToStaticMarkup, React.createElement(ProjectOverview, pageProps())).html;
  assert.match(overview, /title="Payments MVP: open the tasks of this milestone"/);
  const cycles = rendered(renderToStaticMarkup, React.createElement(CyclesPage, pageProps())).html;
  assert.match(cycles, /title="Iteration 2 · Payments hardening: open the tasks of this iteration"/);
  const { translator } = await import('../src/i18n.mjs');
  const pl = translator('pl');
  assert.equal(pl.t('{name}: open the tasks of this milestone', { name: 'MVP' }), 'MVP: otwórz zadania tego kamienia milowego');
  assert.equal(pl.t('{name}: open the tasks of this iteration', { name: 'Iteracja 2' }), 'Iteracja 2: otwórz zadania tej iteracji');
});

test('a server that cannot be reached says "Connection error." in the reader’s words, not the browser’s', async () => {
  const offline = async () => {
    throw new TypeError('Failed to fetch');
  };
  const { fetchProjects } = await import('../src/projects/projectsApi.mjs');
  await assert.rejects(fetchProjects(offline), { message: 'Connection error.', status: 0 });
  const { api } = await import('../src/request.mjs');
  await assert.rejects(api('/api/state', undefined, offline), { message: 'Connection error.', status: 0 });
  const calls = [];
  const answer = (ok, status, body) => async (url, options) => {
    calls.push([url, options]);
    return { ok, status, json: async () => (body instanceof Error ? Promise.reject(body) : body) };
  };
  assert.deepEqual(await api('/api/state', undefined, answer(true, 200, { ok: 1 })), { ok: 1 });
  assert.deepEqual(await api('/api/task', { id: 'A-1' }, answer(true, 200, { saved: true })), { saved: true });
  assert.deepEqual(calls[0], ['/api/state', {}]);
  assert.deepEqual(calls[1],
    ['/api/task', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{"id":"A-1"}' }]);
  await assert.rejects(api('/api/task', {}, answer(false, 409, { error: 'Changed meanwhile.' })),
    { message: 'Changed meanwhile.', status: 409 });
  await assert.rejects(api('/api/task', {}, answer(false, 502, new SyntaxError('not JSON'))),
    { message: 'Connection error.', status: 502 });
  const { readFile } = await import('node:fs/promises');
  const app = await readFile(new URL('../src/app.jsx', import.meta.url), 'utf8');
  assert.match(app, /import \{ api \} from '\.\/request\.mjs';/);
  assert.doesNotMatch(app, /async function api\(/);
});
