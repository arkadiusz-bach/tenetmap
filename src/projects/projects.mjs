// The pure rules of the project pages (the overview, Iterations and the workspace's Projects), tested in
// tests/projects.test.mjs: the progress of a set of tasks, the state of a cycle on a day, the burn-up of a cycle from
// the history, the scale and the bars of the timeline, and the sorting of the projects table.
//
// Days are calendar days written YYYY-MM-DD, compared as text and counted as whole days in UTC, so no time zone and
// no change of daylight saving time moves them; a time of the history (an ISO text with an offset) becomes the day it
// was where the person is (localDay). The server is the authority on the plan: currentCycle and nextMilestone apply
// the rules of team.Summary and team.Plan (internal/team/planning.go), and progress counts as team.Plan does: a
// canceled task counts nowhere, every other task towards the total, and only done ones as done.
import { t } from '../i18n.mjs';
import { statusCategory } from '../tasks/status.mjs';

// The stages of a project on its about card and the healths of a status update, as the server accepts them
// (store.AboutStatuses, store.UpdateHealth).
export const ABOUT_STATUSES = ['backlog', 'planned', 'started', 'paused', 'completed', 'canceled'];
export const HEALTHS = ['on_track', 'at_risk', 'off_track'];
// The categories of the statuses (statusCategory of src/tasks/status.mjs), in the order of the work.
export const CATEGORIES = ['triage', 'backlog', 'unstarted', 'started', 'completed', 'canceled'];

// --- progress --------------------------------------------------------------------------------------------------------

// The category a task's status counts in. A task from before statuses is to do, as on the server, and a status of a
// newer server is open work not known to be started.
export function categoryOf(status) {
  return statusCategory(status || 'todo') ?? 'unstarted';
}

// The points of an estimate: a whole number of at least 0 (the server's rule), anything else none.
const pointsOf = (estimate) => (Number.isFinite(estimate) && estimate > 0 ? estimate : 0);

const zero = () => ({ triage: 0, backlog: 0, unstarted: 0, started: 0, completed: 0, canceled: 0 });

function emptyProgress() {
  return { counts: zero(), points: zero(), total: 0, done: 0, pointsTotal: 0, pointsDone: 0, ratio: 0 };
}

function count(progress, category, number, points) {
  progress.counts[category] += number;
  progress.points[category] += points;
  if (category === 'canceled') return;
  progress.total += number;
  progress.pointsTotal += points;
  if (category === 'completed') {
    progress.done += number;
    progress.pointsDone += points;
  }
}

function finish(progress) {
  progress.ratio = progress.total ? progress.done / progress.total : 0;
  return progress;
}

const progressCache = new WeakMap();

// The progress of a set of tasks: {counts, points} by category (CATEGORIES), total (every task but the canceled
// ones), done, pointsTotal, pointsDone (the estimates of the same tasks) and ratio (done of total, 0 for none). Kept
// per list, so the overview of a project with thousands of tasks counts them once a poll.
export function progressOf(tasks) {
  if (!Array.isArray(tasks)) return finish(emptyProgress());
  let progress = progressCache.get(tasks);
  if (!progress) {
    progress = emptyProgress();
    for (const task of tasks) count(progress, categoryOf(task.status), 1, pointsOf(task.estimate));
    progressCache.set(tasks, finish(progress));
  }
  return progress;
}

const byFieldCache = new WeakMap();

// The progress of the tasks that carry each value of a field (milestone, cycle): a Map from the id to its progress,
// in one pass over the tasks, kept per list and field. A task without the field is in no entry.
export function progressBy(tasks, field) {
  if (!Array.isArray(tasks)) return new Map();
  let fields = byFieldCache.get(tasks);
  if (!fields) byFieldCache.set(tasks, (fields = {}));
  if (!fields[field]) {
    const groups = new Map();
    for (const task of tasks) {
      const id = task[field];
      if (!id) continue;
      if (!groups.has(id)) groups.set(id, emptyProgress());
      count(groups.get(id), categoryOf(task.status), 1, pointsOf(task.estimate));
    }
    for (const progress of groups.values()) finish(progress);
    fields[field] = groups;
  }
  return fields[field];
}

const statusCache = new WeakMap();

// The number of tasks in each status ({status: n}, a task from before statuses counted as todo), kept per list: the
// overview's links to the Tasks page say how many tasks each one opens.
export function statusCounts(tasks) {
  if (!Array.isArray(tasks)) return {};
  let counts = statusCache.get(tasks);
  if (!counts) {
    counts = {};
    for (const task of tasks) {
      const status = task.status || 'todo';
      counts[status] = (counts[status] || 0) + 1;
    }
    statusCache.set(tasks, counts);
  }
  return counts;
}

// The progress of the counts by status a project's line in the workspace list gives ({status: n}); no points.
export function progressOfCounts(counts) {
  const progress = emptyProgress();
  for (const [status, number] of Object.entries(counts || {})) {
    if (Number.isFinite(number) && number > 0) count(progress, categoryOf(status), number, 0);
  }
  return finish(progress);
}

// --- days ------------------------------------------------------------------------------------------------------------

const DAY = /^(\d{4})-(\d{2})-(\d{2})$/;
const MS_PER_DAY = 86400000;
const pad = (n, width = 2) => String(n).padStart(width, '0');

// The number of a calendar day (days since 1970-01-01), or NaN for a text that is not a day.
export function dayNumber(day) {
  const match = DAY.exec(typeof day === 'string' ? day : '');
  if (!match) return NaN;
  const [year, month, date] = [Number(match[1]), Number(match[2]) - 1, Number(match[3])];
  const time = Date.UTC(year, month, date);
  const check = new Date(time);
  if (check.getUTCMonth() !== month || check.getUTCDate() !== date) return NaN;
  return Math.round(time / MS_PER_DAY);
}

// The day of a day number.
export function dayOf(number) {
  const date = new Date(number * MS_PER_DAY);
  return pad(date.getUTCFullYear(), 4) + '-' + pad(date.getUTCMonth() + 1) + '-' + pad(date.getUTCDate());
}

export const isDay = (day) => Number.isFinite(dayNumber(day));

// Whole days from one day to another (negative when the second comes first).
export const daysBetween = (from, to) => dayNumber(to) - dayNumber(from);

export const addDays = (day, count) => dayOf(dayNumber(day) + count);

// The day of the person's own calendar that a time (an ISO text, or a Date) falls on; '' when it is no time.
export function localDay(time) {
  if (!time) return '';
  const date = time instanceof Date ? time : new Date(time);
  if (Number.isNaN(date.getTime())) return '';
  return pad(date.getFullYear(), 4) + '-' + pad(date.getMonth() + 1) + '-' + pad(date.getDate());
}

// Today, on the person's own calendar.
export const today = (now = new Date()) => localDay(now);

// --- cycles and milestones -------------------------------------------------------------------------------------------

// Where a cycle stands on a day: {state: 'upcoming' | 'current' | 'past', length (its days), elapsed (days of it
// begun, today included), daysLeft (whole days after today, 0 on its last day as the server's days_left; all of them
// before it starts), daysUntil (days to its start), daysSince (days since its end)}. A cycle that ends today is current
// all day.
export function cycleState(cycle, day) {
  const length = daysBetween(cycle.start, cycle.end) + 1;
  if (day < cycle.start) {
    const daysUntil = daysBetween(day, cycle.start);
    return { state: 'upcoming', length, elapsed: 0, daysLeft: length, daysUntil, daysSince: 0 };
  }
  if (day > cycle.end) {
    const daysSince = daysBetween(cycle.end, day);
    return { state: 'past', length, elapsed: length, daysLeft: 0, daysUntil: 0, daysSince };
  }
  return {
    state: 'current',
    length,
    elapsed: daysBetween(cycle.start, day) + 1,
    daysLeft: daysBetween(day, cycle.end),
    daysUntil: 0,
    daysSince: 0,
  };
}

// The record of a completed iteration (a cycle's closed: {at, by, auto, done, done_points, canceled, carried}), or
// null for one still open.
export function closedOf(cycle) {
  const closed = cycle?.closed;
  return closed && typeof closed === 'object' && !Array.isArray(closed) ? closed : null;
}

// The cycle whose dates hold the day and that is not completed, as the server finds it (cycles never overlap), or
// null: an iteration completed on its last day is no longer the current one.
export function currentCycle(cycles, day) {
  return (cycles || []).find((cycle) => cycle.start <= day && day <= cycle.end && !closedOf(cycle)) ?? null;
}

// The cycles by their state on the day: current, upcoming (the soonest first) and past (the latest first). A
// completed iteration is past, whatever its dates.
export function cycleGroups(cycles, day) {
  const groups = { current: [], upcoming: [], past: [] };
  for (const cycle of cycles || []) groups[closedOf(cycle) ? 'past' : cycleState(cycle, day).state].push(cycle);
  groups.upcoming.sort((a, b) => (a.start < b.start ? -1 : a.start > b.start ? 1 : 0));
  groups.past.sort((a, b) => (a.start > b.start ? -1 : a.start < b.start ? 1 : 0));
  return groups;
}

// The dates offered for a new cycle: from the day after the cycle that ends last (or from the day, when that is
// over), as long as that cycle, or two weeks for the first one.
export function nextCycleDates(cycles, day) {
  const last = (cycles || []).reduce((latest, cycle) => (!latest || cycle.end > latest.end ? cycle : latest), null);
  const length = last ? Math.max(1, daysBetween(last.start, last.end) + 1) : 14;
  const after = last ? addDays(last.end, 1) : day;
  const start = after > day ? after : day;
  return { start, end: addDays(start, length - 1) };
}

// The cycle that the dates {start, end} would overlap, as the server checks it, leaving out the cycle being changed
// (its id); null when none.
export function overlappingCycle(cycles, { start, end }, id = '') {
  return (cycles || []).find((other) => other.id !== id && start <= other.end && other.start <= end) ?? null;
}

// The milestone with the earliest target that is the day or later (the first of them on a tie), as the server
// finds it, or null. A milestone without a target is never next.
export function nextMilestone(milestones, day) {
  let next = null;
  for (const milestone of milestones || []) {
    if (milestone.target && milestone.target >= day && (!next || milestone.target < next.target)) next = milestone;
  }
  return next;
}

// --- checks before a save -------------------------------------------------------------------------------------------
// The server checks every save and its message is what the person sees when it refuses (the app shows it). These say
// the same in the same words before the request, next to the form, for the mistakes a form can make.

export const MAX_CYCLE_NAME = 80; // team.MaxCycleName
export const MAX_MILESTONE_NAME = 120; // team.MaxMilestoneName
export const MAX_SUMMARY = 280; // team.MaxAboutSummary
export const MAX_ICON = 8; // team.MaxAboutIcon

// The length of a text as the server counts it: characters (code points) without the spaces around it.
export const textLength = (text) => [...String(text ?? '').trim()].length;

// What is wrong with the values of an iteration ({name?, start, end}; id when it changes one), or ''.
export function cycleProblem(cycles, values, id = '') {
  if (textLength(values.name) > MAX_CYCLE_NAME) {
    return t('The name of an iteration has at most {count} characters.', { count: MAX_CYCLE_NAME });
  }
  if (!isDay(values.start) || !isDay(values.end)) return t('An iteration needs a start and an end.');
  if (values.start > values.end) return t('An iteration ends on or after its start.');
  const other = overlappingCycle(cycles, values, id);
  return other ? t('This iteration overlaps iteration {number}.', { number: other.number }) : '';
}

// What is wrong with the values of a milestone ({name}; id when it changes one), or ''. Names are unique whatever
// their letter case.
export function milestoneProblem(milestones, values, id = '') {
  const name = String(values.name ?? '').trim();
  if (!name || textLength(name) > MAX_MILESTONE_NAME) {
    return t('A milestone needs a name of at most {count} characters.', { count: MAX_MILESTONE_NAME });
  }
  const folded = name.toLocaleLowerCase();
  const folds = (other) => String(other.name ?? '').trim().toLocaleLowerCase() === folded;
  const taken = (milestones || []).some((other) => other.id !== id && folds(other));
  return taken ? t('Another milestone has this name.') : '';
}

// Whether the fields of a milestone's form ({name, target, description}) differ from the milestone (null for a new
// one) as the form would send them (trimmed): with a change, Escape asks before the form closes.
export function milestoneChanged(milestone, values) {
  const same = (key) => String(values?.[key] ?? '').trim() === String(milestone?.[key] ?? '').trim();
  return !['name', 'target', 'description'].every(same);
}

// How many rows a list shows after one more press of its "Show more": step more, never past its length.
export const moreRows = (shown, length, step) => Math.min(length, shown + step);

// What is wrong with the start and target dates of a project, or ''.
export function datesProblem(start, target) {
  return start && target && start > target ? t('The start cannot come after the target date.') : '';
}

// Milestones by their target, the ones without a target last; otherwise in their own order.
export function sortMilestones(milestones) {
  return [...(milestones || [])].sort((a, b) => {
    if (!a.target || !b.target) return (a.target ? 0 : 1) - (b.target ? 0 : 1);
    return a.target < b.target ? -1 : a.target > b.target ? 1 : 0;
  });
}

// --- the burn-up of a cycle ------------------------------------------------------------------------------------------

// What the history can tell about a task's place in a cycle, per task: the events that change whether it exists, is
// in a cycle, how many points it has and whether it is done or canceled, in the order they happened.
const EVENTS = new Set(['task_created', 'task_restored', 'task_deleted', 'task_edited', 'task_accepted',
  'task_reopened', 'task_canceled']);
const eventsCache = new WeakMap();

// Kept per history and per way of turning a time into a day: the person's calendar is that of the time zone in
// force, which a laptop that travels (or a test) can change while the history stays the same.
function eventsByTask(history, toDay) {
  if (!Array.isArray(history)) return new Map();
  let byDay = eventsCache.get(history);
  if (!byDay) eventsCache.set(history, (byDay = new Map()));
  const key = toDay === localDay ? 'zone:' + Intl.DateTimeFormat().resolvedOptions().timeZone : toDay;
  let events = byDay.get(key);
  if (!events) {
    events = new Map();
    for (const entry of history) {
      if (!entry || !EVENTS.has(entry.event) || !entry.task_id) continue;
      const change = entry.before_after || {};
      if (entry.event === 'task_edited' && !Array.isArray(change.cycle) && !Array.isArray(change.estimate)) continue;
      const item = { event: entry.event, day: toDay(entry.time), time: Date.parse(entry.time), before: entry.before };
      if (entry.carried_from) item.carriedFrom = entry.carried_from;
      if (Array.isArray(change.cycle)) item.cycle = change.cycle;
      if (Array.isArray(change.estimate)) item.estimate = change.estimate;
      if (entry.event === 'task_deleted') item.deleted = deletedTask(entry);
      if (!events.has(entry.task_id)) events.set(entry.task_id, []);
      events.get(entry.task_id).push(item);
    }
    byDay.set(key, events);
  }
  return events;
}

// A task as its task_deleted event recorded it: {id, label, status, cycle?, estimate?}. The server names the
// iteration and the estimate when the task has them (team.DeleteTask); an older server named neither.
function deletedTask(entry) {
  const task = { id: entry.task_id, label: entry.label, status: entry.status };
  if (typeof entry.cycle === 'string' && entry.cycle) task.cycle = entry.cycle;
  if (entry.estimate !== undefined && entry.estimate !== null) task.estimate = entry.estimate;
  return task;
}

// The tasks the trash has let go, as their delete recorded them: those whose last event is their delete and that
// neither the tasks nor the trash hold (known: the IDs of both).
function purgedTasks(byTask, known) {
  const purged = [];
  for (const [id, events] of byTask) {
    const last = events.at(-1);
    if (!known.has(id) && last?.deleted) purged.push(last.deleted);
  }
  return purged;
}

// The state of a task before an event, from its state after it.
function undo(after, event, cycleId) {
  const before = { ...after };
  switch (event.event) {
    case 'task_created':
    case 'task_restored':
      before.exists = false;
      break;
    case 'task_deleted':
      before.exists = true;
      break;
    case 'task_edited':
      if (event.cycle) before.inCycle = event.cycle[0] === cycleId;
      if (event.estimate) before.points = pointsOf(event.estimate[0]);
      break;
    case 'task_accepted':
      before.done = false;
      break;
    case 'task_reopened':
      before.done = event.before === 'done';
      before.canceled = event.before === 'canceled';
      break;
    case 'task_canceled':
      before.canceled = false;
      break;
  }
  return before;
}

// A task that is done or canceled without the event that made it so (an import, an older server) takes the time the
// task itself keeps (accepted_at, canceled_at) for that event.
function withKnownClose(task, events, toDay) {
  const missing = (status, event, time) => task.status === status && !events.some((e) => e.event === event) && time;
  const extra = [];
  if (missing('done', 'task_accepted', task.accepted_at)) {
    extra.push({ event: 'task_accepted', day: toDay(task.accepted_at), time: Date.parse(task.accepted_at) });
  }
  if (missing('canceled', 'task_canceled', task.canceled_at)) {
    extra.push({ event: 'task_canceled', day: toDay(task.canceled_at), time: Date.parse(task.canceled_at) });
  }
  if (!extra.length) return events;
  // Placed after every event of the same day or earlier: they are the latest change of their kind.
  const all = [...events];
  for (const item of extra) {
    const at = all.findIndex((e) => e.day > item.day);
    all.splice(at < 0 ? all.length : at, 0, item);
  }
  return all;
}

// The days of a cycle's chart and, for every task that is in it or that an edit moved into or out of it, its state on
// each of them: {days: [day, …], tasks: [{task, present, states: [{exists, inCycle, points, done, canceled}, …]}]},
// where present is false for a deleted task. The days run from the cycle's start to the day (or to its end, once it is
// over); there are none before it starts.
//
// The history is read backwards from the tasks as they are now (a deleted task as it was deleted), and the last day of
// a cycle that is over is the tasks as they are now, so it always agrees with the cycle's progress: whatever the
// history places after its end (a task done later, or put into it later) counts on its last day, and its chart never
// says less was done than its progress does. What the history can tell: when a task was created, deleted or restored;
// when an edit moved it into or out of the cycle and changed its estimate (task_edited keeps both before and after);
// when its result was accepted, when it was canceled and when it was reopened. What it cannot: a change the history
// does not keep the values of (an older server, an imported project without its history) is taken as it is now from
// the cycle's start; a task done or canceled without its event counts from its accepted_at or canceled_at, or as done
// or canceled from the start when it has neither.
//
// options.until (a time) ends what counts: a task's events from the first one later than it are left out, and its
// last state is the one it had then. The carry-over of the cycle's own close (an edit with carried_from equal to the
// cycle's ID) is left out always, with whatever followed it, so a completed iteration keeps the tasks it carried over.
// A task deleted since is on the days before its delete: as options.trash (the project's deleted tasks) keeps it, and
// once the trash has let it go (team.TrashDays after its delete), or without the trash, as its last task_deleted
// event recorded it: its status, iteration and estimate. So the trash letting a task go changes no report. An older
// server's task_deleted names neither the iteration nor the estimate, so such a task is read as deleted without
// either: it is in the cycle only before an edit that moved it out, and the report can still lose it, as before. toDay
// turns a time into a day (the person's calendar).
export function cycleDays(cycle, tasks, history, day, toDay = localDay, { until, trash } = {}) {
  if (!cycle || !isDay(cycle.start) || !isDay(cycle.end) || !isDay(day) || day < cycle.start) {
    return { days: [], tasks: [] };
  }
  const over = day > cycle.end;
  const first = dayNumber(cycle.start);
  const last = dayNumber(over ? cycle.end : day);
  const days = Array.from({ length: last - first + 1 }, (_, i) => dayOf(first + i));
  const cut = until ? Date.parse(until) : NaN;
  const byTask = eventsByTask(history, toDay);
  const live = (tasks || []).filter(Boolean);
  const ids = new Set(live.map((task) => task.id));
  const deleted = (Array.isArray(trash) ? trash : []).filter((task) => task && !ids.has(task.id));
  const purged = purgedTasks(byTask, new Set([...ids, ...deleted.map((task) => task.id)]));
  const rows = [];
  for (const task of [...live, ...deleted, ...purged]) {
    const present = ids.has(task.id);
    const own = byTask.get(task.id) || [];
    const touched = own.some((e) => e.cycle && (e.cycle[0] === cycle.id || e.cycle[1] === cycle.id));
    if (task.cycle !== cycle.id && !touched) continue;
    const events = withKnownClose(task, own, toDay);
    // states[k] is the task after its first k events; the last is the task as it is now.
    const states = new Array(events.length + 1);
    states[events.length] = {
      exists: present,
      inCycle: task.cycle === cycle.id,
      points: pointsOf(task.estimate),
      done: task.status === 'done',
      canceled: task.status === 'canceled',
    };
    for (let k = events.length - 1; k >= 0; k -= 1) states[k] = undo(states[k + 1], events[k], cycle.id);
    let end = events.findIndex((e) => e.carriedFrom === cycle.id || e.time > cut);
    if (end < 0) end = events.length;
    let applied = 0;
    const daily = days.map((point, index) => {
      if (over && index === days.length - 1) applied = end;
      else while (applied < end && events[applied].day <= point) applied += 1;
      return states[applied];
    });
    rows.push({ task, present, states: daily });
  }
  return { days, tasks: rows };
}

// The burn-up of a cycle: for every day of its chart (cycleDays), the tasks in it (scope) and the done ones among
// them, and the same in points: [{day, scope, done, scopePoints, donePoints}]; [] before it starts. A canceled task
// is in neither on the days it is canceled. options: {until, trash}, as cycleDays reads them.
export function burnUp(cycle, tasks, history, day, toDay = localDay, options = {}) {
  const { days, tasks: rows } = cycleDays(cycle, tasks, history, day, toDay, options);
  const points = days.map((point) => ({ day: point, scope: 0, done: 0, scopePoints: 0, donePoints: 0 }));
  for (const { states } of rows) {
    states.forEach((state, index) => {
      if (!state.exists || !state.inCycle || state.canceled) return;
      const point = points[index];
      point.scope += 1;
      point.scopePoints += state.points;
      if (state.done) {
        point.done += 1;
        point.donePoints += state.points;
      }
    });
  }
  return points;
}

// --- the timeline ----------------------------------------------------------------------------------------------------

const monthIndex = (day) => Number(day.slice(0, 4)) * 12 + Number(day.slice(5, 7)) - 1;
const monthStart = (index) => pad(Math.floor(index / 12), 4) + '-' + pad((index % 12) + 1) + '-01';

// Whether a project (a line of the workspace list) has both dates of its about card, so it has a bar on the timeline.
export function hasDates(item) {
  return isDay(item?.about?.start) && isDay(item?.about?.target);
}

// How far the timeline reaches from the month of today: a date mistyped by decades (2062 for 2026) cuts its bar at the
// edge, it does not stretch the scale over tens of thousands of pixels.
export const TIMELINE_MONTHS_BEFORE = 36;
export const TIMELINE_MONTHS_AFTER = 60;

// The month scale of the timeline: whole months from the one before the earliest date to the one after the latest,
// over the rows that have both dates ({start, target, marks?: [day]}, marks being their milestones) and the day
// (today), so a scale with nothing dated is the month of the day with one on each side; never more than
// TIMELINE_MONTHS_BEFORE months before the month of the day or TIMELINE_MONTHS_AFTER after it. {start, end (the last
// day), days, months: [{year, month (1–12), offset, width}], today}: offsets and widths are fractions of the whole.
export function timelineScale(rows, day) {
  let earliest = day;
  let latest = day;
  for (const row of rows || []) {
    if (!isDay(row.start) || !isDay(row.target)) continue;
    for (const date of [row.start, row.target, ...(row.marks || [])]) {
      if (!isDay(date)) continue;
      if (date < earliest) earliest = date;
      if (date > latest) latest = date;
    }
  }
  const now = monthIndex(day);
  const from = Math.max(monthIndex(earliest) - 1, now - TIMELINE_MONTHS_BEFORE);
  const to = Math.min(monthIndex(latest) + 1, now + TIMELINE_MONTHS_AFTER);
  const start = monthStart(from);
  const end = addDays(monthStart(to + 1), -1);
  const days = daysBetween(start, end) + 1;
  const months = [];
  for (let index = from; index <= to; index += 1) {
    const first = monthStart(index);
    months.push({
      year: Math.floor(index / 12),
      month: (index % 12) + 1,
      offset: daysBetween(start, first) / days,
      width: daysBetween(first, monthStart(index + 1)) / days,
    });
  }
  const scale = { start, end, days, months };
  scale.today = pointOf(scale, day);
  return scale;
}

// The bar of the days from one day to another, both included, kept on the scale: {left, width} as fractions of it,
// and cutStart, cutEnd when the bar runs past its start or its end (a bar wholly past an edge is a day at that edge).
export function spanOf(scale, from, to) {
  const [a, b] = from <= to ? [from, to] : [to, from];
  const onScale = (date) => (date < scale.start ? scale.start : date > scale.end ? scale.end : date);
  const [first, last] = [onScale(a), onScale(b)];
  return {
    left: daysBetween(scale.start, first) / scale.days,
    width: (daysBetween(first, last) + 1) / scale.days,
    cutStart: a < scale.start,
    cutEnd: b > scale.end,
  };
}

// The middle of a day on the scale, as a fraction of it.
export function pointOf(scale, day) {
  return (daysBetween(scale.start, day) + 0.5) / scale.days;
}

// --- the projects table ----------------------------------------------------------------------------------------------

const collator = new Intl.Collator(undefined, { sensitivity: 'base', numeric: true });

// The progress of a line of the workspace list (done of every task but the canceled ones), or null when it has no
// such task.
export function projectProgress(item) {
  const progress = progressOfCounts(item?.counts);
  return progress.total ? progress.ratio : null;
}

const SORT_VALUES = {
  name: (item) => item.name || item.id || null,
  target: (item) => (isDay(item.about?.target) ? item.about.target : null),
  progress: projectProgress,
};

// The lines of the workspace list sorted by name, target or progress (direction 'asc' or 'desc'), as a new list. A
// line without the value (no target, no counted task) comes last whichever the direction; ties and those lines keep
// the order of their names.
export function sortProjects(items, key, direction = 'asc') {
  const value = SORT_VALUES[key] || SORT_VALUES.name;
  const sign = direction === 'desc' ? -1 : 1;
  const nameOf = (entry) => entry.item.name || entry.item.id || '';
  const byName = (a, b) => collator.compare(nameOf(a), nameOf(b)) || a.index - b.index;
  return (items || [])
    .map((item, index) => ({ item, index, value: value(item) }))
    .sort((a, b) => {
      const missingA = a.value === null || a.value === undefined || a.value === '';
      const missingB = b.value === null || b.value === undefined || b.value === '';
      if (missingA || missingB) return missingA === missingB ? byName(a, b) : missingA ? 1 : -1;
      const order = typeof a.value === 'string' && key === 'name' ? collator.compare(a.value, b.value)
        : a.value < b.value ? -1 : a.value > b.value ? 1 : 0;
      return order ? sign * order : byName(a, b);
    })
    .map((entry) => entry.item);
}

// --- saves -----------------------------------------------------------------------------------------------------------

// A queue of saves: each job (a function returning a promise) starts when the one before it has finished, so two
// edits in quick succession reach the server one after the other, each after the reload that followed the one before.
// The answer is the job's own promise; a refused job does not stop the next.
export function createQueue() {
  let tail = Promise.resolve();
  return function enqueue(job) {
    const run = tail.then(() => job());
    tail = run.then(() => {}, () => {});
    return run;
  };
}

// The requests of a page that are on their way, by key (an about key such as 'status', or 'delete:' and an id), for
// the controls that wait for them: has(key) says whether the control is busy; run(keys, request) marks the keys,
// runs request() and frees them when its promise settles, answering its answer. When one of the keys is already
// marked (a double click, a held Enter) it runs nothing and answers undefined. onChange runs after every mark and
// every release, so the page draws the change.
export function createWaiting(onChange = () => {}) {
  const marked = new Set();
  return {
    has: (key) => marked.has(key),
    async run(keys, request) {
      if (keys.some((key) => marked.has(key))) return undefined;
      for (const key of keys) marked.add(key);
      onChange();
      try {
        return await request();
      } finally {
        for (const key of keys) marked.delete(key);
        onChange();
      }
    },
  };
}
