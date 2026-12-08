// The completion of an iteration and its report, for the Iterations page (src/projects/CyclesPage.jsx), its close
// dialog (CompleteIteration.jsx), its report (IterationReport.jsx) and the update a close posts (Updates.jsx). Pure:
// tested in tests/iterations.test.mjs.
//
// A completed iteration keeps the record of its close (cycle.closed: {at, by, auto, done, done_points, canceled,
// carried: [{task, to}]}, team.complete in internal/team/iterations.go). Its report never changes after: the numbers
// come from that record, the days from the history cut at the close (cycleDays with until), and the tasks it carried
// over from the record, so a task moved on, estimated anew, renamed or reopened since changes nothing. A task deleted
// since stays on the days and leaves the lists, which show tasks people can open: it is read from the trash, and once
// the trash lets it go (30 days after its delete) from its task_deleted event, which keeps its status, iteration and
// estimate, so the trash letting it go changes nothing either. An older server's event keeps neither the iteration
// nor the estimate, so the report can still lose a task that server deleted, once the trash lets it go.
import { t, tn } from '../i18n.mjs';
import { closedOf, cycleDays, dayNumber, dayOf, isDay, localDay, today } from './projects.mjs';

const amount = (value) => (Number.isFinite(value) && value > 0 ? value : 0);
const byStart = (a, b) => (a.start < b.start ? -1 : a.start > b.start ? 1 : 0);

// The carried tasks of a close record, each {task, to} with to an iteration's ID or null for none.
function carriedOf(closed) {
  return (Array.isArray(closed?.carried) ? closed.carried : [])
    .filter((item) => item && typeof item.task === 'string')
    .map((item) => ({ task: item.task, to: typeof item.to === 'string' && item.to ? item.to : null }));
}

// The report of an iteration: {days: [{day, remaining, remainingPoints, scope, scopePoints, added}], ideal: [{day,
// value}], unit, planned, added, removed, done, donePoints, canceled, carried: [{task, to}], lists: {done, carried,
// added, removed}}, cut at the close for a completed iteration and at the day for an open one (a live preview).
//
// days: per day of the iteration so far, the tasks in it (scope; a canceled one is in none), those left to do
// (remaining) and the same in points, and how many joined it that day (added). ideal: the straight line from what was
// planned on the first day to nothing on the last, over all the iteration's days, in the unit of the chart: points,
// or tasks when nothing has an estimate. planned: the tasks in it on its first day. added: those that joined it
// later; removed: those that left it before its end (moved out or deleted), the carried ones not among them. done,
// donePoints, canceled and carried: the close's record, or for an open iteration its tasks as they are. lists: the IDs
// of the tasks done, carried over, added and removed, of those the project still has.
//
// options: trash (the project's deleted tasks; a task the trash has let go keeps its days from the history, cycleDays)
// and day (today, in the person's calendar).
export function iterationReport(cycle, tasks, history, toDay = localDay, { trash = [], day = today() } = {}) {
  const closed = closedOf(cycle);
  // A completed iteration shows all its days, even to a calendar where its last day has not come yet.
  const shown = closed && isDay(cycle?.end) && day < cycle.end ? cycle.end : day;
  const { days, tasks: rows } = cycleDays(cycle, tasks, history, shown, toDay, { until: closed?.at, trash });
  const member = (state) => state.exists && state.inCycle;
  const counted = (state) => member(state) && !state.canceled;
  const points = days.map((point, index) => {
    const entry = { day: point, remaining: 0, remainingPoints: 0, scope: 0, scopePoints: 0, added: 0 };
    for (const { states } of rows) {
      const state = states[index];
      if (index > 0 && member(state) && !member(states[index - 1])) entry.added += 1;
      if (!counted(state)) continue;
      entry.scope += 1;
      entry.scopePoints += state.points;
      if (!state.done) {
        entry.remaining += 1;
        entry.remainingPoints += state.points;
      }
    }
    return entry;
  });
  const last = days.length - 1;
  const ids = (filter) => rows.filter((row) => row.present && filter(row)).map((row) => row.task.id);
  const joined = (row) => !member(row.states[0]) && row.states.some(member);
  const left = (row) => row.states.some(member) && !member(row.states[last]);
  const finished = (row) => counted(row.states[last]) && row.states[last].done;

  let done = 0;
  let donePoints = 0;
  let canceled = 0;
  let carried = [];
  if (closed) {
    done = amount(closed.done);
    donePoints = amount(closed.done_points);
    canceled = amount(closed.canceled);
    carried = carriedOf(closed);
  } else if (days.length) {
    for (const { states } of rows) {
      const state = states[last];
      if (finished({ states })) {
        done += 1;
        donePoints += state.points;
      } else if (member(state) && state.canceled) {
        canceled += 1;
      }
    }
  }
  const present = new Set((tasks || []).filter(Boolean).map((task) => task.id));

  const unit = points.some((point) => point.scopePoints > 0) || donePoints > 0 ? 'points' : 'tasks';
  const planned = points[0]?.scope ?? 0;
  const start = points.length ? (unit === 'points' ? points[0].scopePoints : points[0].scope) : 0;
  let ideal = [];
  if (points.length) {
    const first = dayNumber(cycle.start);
    const length = dayNumber(cycle.end) - first + 1;
    ideal = Array.from({ length }, (_, i) => ({
      day: dayOf(first + i),
      value: length > 1 ? (start * (length - 1 - i)) / (length - 1) : 0,
    }));
  }
  return {
    days: points,
    ideal,
    unit,
    planned,
    added: days.length ? rows.filter(joined).length : 0,
    removed: days.length ? rows.filter(left).length : 0,
    done,
    donePoints,
    canceled,
    carried,
    lists: {
      done: days.length ? ids(finished) : [],
      carried: carried.map((item) => item.task).filter((id) => present.has(id)),
      added: days.length ? ids(joined) : [],
      removed: days.length ? ids(left) : [],
    },
  };
}

// What the last count completed iterations did, the oldest first: [{id, number, donePoints, done}] from their close
// records, in the order of their dates.
export function velocity(cycles, count = 3) {
  if (!(count > 0)) return [];
  return (Array.isArray(cycles) ? cycles : [])
    .filter((cycle) => cycle && closedOf(cycle))
    .sort(byStart)
    .slice(-count)
    .map((cycle) => {
      const closed = closedOf(cycle);
      return { id: cycle.id, number: cycle.number, donePoints: amount(closed.done_points), done: amount(closed.done) };
    });
}

// Where the unfinished tasks of an iteration go unless told otherwise, as the server picks it: the iteration not
// completed with the earliest start after its end (nextIteration in internal/team/iterations.go), or null for none.
export function defaultDestination(cycles, cycle) {
  if (!cycle) return null;
  const later = (Array.isArray(cycles) ? cycles : [])
    .filter((other) => other && other.id !== cycle.id && !closedOf(other) && other.start > cycle.end)
    .sort(byStart);
  return later[0] ?? null;
}

// The destinations the close dialog offers, in its order: the next iteration, none (null: the tasks are left without
// an iteration), then the other iterations not completed by their start. The iteration itself is never one.
export function destinationChoices(cycles, cycle) {
  const next = defaultDestination(cycles, cycle);
  const others = (Array.isArray(cycles) ? cycles : [])
    .filter((other) => other && other.id !== cycle?.id && other !== next && !closedOf(other))
    .sort(byStart);
  return [...(next ? [next] : []), null, ...others];
}

// The moves of a close request: of the destinations chosen per task (own, by task ID: an iteration's ID or null), the
// ones that differ from to, the destination of all the others. tasks, when given, are the IDs of the unfinished tasks
// the dialog lists: a choice made for a task finished since is left out (the server would check its destination,
// which may have been completed or deleted meanwhile, though it moves no such task).
export function closeMoves(to, own, tasks) {
  const listed = tasks ? new Set(tasks) : null;
  const moves = {};
  for (const [task, place] of Object.entries(own || {})) {
    if (place !== to && (!listed || listed.has(task))) moves[task] = place;
  }
  return moves;
}

// When a completed iteration was completed and how, its date given as the person reads it: "Completed automatically
// {date}" when the server completed it (closed.auto), else "Completed {date} by {name}" (closed.by), or "Completed
// {date}" for a record that names nobody.
export function completedText(closed, date) {
  if (closed?.auto === true) return t('Completed automatically {date}', { date });
  const by = typeof closed?.by === 'string' ? closed.by.trim() : '';
  return by ? t('Completed {date} by {name}', { date, name: by }) : t('Completed {date}', { date });
}

// The numbers of the project's iterations, by ID, for the texts that name an iteration by its number.
const numbersOf = (cycles) => new Map((Array.isArray(cycles) ? cycles : []).filter(Boolean)
  .filter((cycle) => cycle.number != null).map((cycle) => [cycle.id, cycle.number]));

// Where tasks went, in words: "{tasks} to Iteration {number}", "{tasks} to a deleted iteration" (an ID numbers does
// not know) or "{tasks} left without an iteration" (id null).
function tasksTo(id, tasks, numbers) {
  if (!id) return t('{tasks} left without an iteration', { tasks });
  if (!numbers.has(id)) return t('{tasks} to a deleted iteration', { tasks });
  return t('{tasks} to Iteration {number}', { tasks, number: numbers.get(id) });
}

// The tasks a completed iteration carried over (carried: [{task, to}], as iterationReport gives them), counted by
// where they went, each in words (tasksTo): the iterations in the order of their numbers, then the ones deleted since,
// none last, as the update of the close orders them (closeUpdate in internal/team/iterations.go). A task deleted since
// counts too. cycles: the project's.
export function carriedPlaces(carried, cycles) {
  const numbers = numbersOf(cycles);
  const counts = new Map();
  for (const item of Array.isArray(carried) ? carried : []) {
    const to = typeof item?.to === 'string' && item.to ? item.to : null;
    counts.set(to, (counts.get(to) ?? 0) + 1);
  }
  const rank = (id) => (id === null ? [2, 0] : numbers.has(id) ? [0, Number(numbers.get(id))] : [1, 0]);
  return [...counts.keys()]
    .sort((a, b) => {
      const [first, second] = [rank(a), rank(b)];
      return first[0] - second[0] || first[1] - second[1];
    })
    .map((id) => tasksTo(id, counts.get(id), numbers));
}

// The close of an iteration in one line, from the iteration record of its update ({cycle, number, name?, done,
// done_points, canceled, carried, to: [{cycle, count}], auto}), in the person's language: "Iteration 2 completed:
// 7 done (29 points), 4 carried over — 3 to Iteration 3, 1 left without an iteration." as closeText in
// internal/team/iterations.go writes it, but every destination named; an iteration deleted since is "a deleted
// iteration". cycles: the project's, for the numbers. '' for a record that is not one.
export function closeSummary(record, cycles) {
  if (!record || typeof record !== 'object' || Array.isArray(record)) return '';
  const numbers = numbersOf(cycles);
  const known = (id) => numbers.has(id);
  const done = amount(record.done);
  const points = amount(record.done_points);
  const canceled = amount(record.canceled);
  const carried = amount(record.carried);
  const to = (Array.isArray(record.to) ? record.to : []).filter((place) => place && typeof place === 'object');
  const parts = [
    points > 0
      ? t('{done} done ({points})', { done, points: tn('{count} point', '{count} points', points) })
      : t('{done} done', { done }),
  ];
  if (canceled > 0) parts.push(t('{canceled} canceled', { canceled }));
  const place = (item) => tasksTo(typeof item.cycle === 'string' && item.cycle ? item.cycle : null,
    amount(item.count), numbers);
  if (!carried) {
    parts.push(t('nothing carried over'));
  } else if (to.length === 1) {
    const id = typeof to[0].cycle === 'string' && to[0].cycle ? to[0].cycle : null;
    if (!id) parts.push(t('{carried} left without an iteration', { carried }));
    else if (!known(id)) parts.push(t('{carried} carried over to a deleted iteration', { carried }));
    else parts.push(t('{carried} carried over to Iteration {number}', { carried, number: numbers.get(id) }));
  } else if (to.length) {
    parts.push(t('{carried} carried over — {destinations}', { carried, destinations: to.map(place).join(', ') }));
  } else {
    parts.push(t('{carried} carried over', { carried }));
  }
  const params = { number: record.number ?? '', summary: parts.join(', ') };
  return record.auto === true
    ? t('Iteration {number} completed automatically: {summary}.', params)
    : t('Iteration {number} completed: {summary}.', params);
}
