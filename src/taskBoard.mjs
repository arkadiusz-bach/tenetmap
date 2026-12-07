// Pure helpers of the task board: columns, the queue order, filters, rows, labels and what a dropped card means.
// Tested in tests/taskBoard.test.mjs.
import { language, t } from './i18n.mjs';
import { memberByName, waitsFor } from './team.mjs';
import { anchorAddress } from './system.mjs';

const SYSTEM_ROOT = 'system'; // the node that holds the System of a project (store.SystemRoot)

// Columns in the order of the work.
export const COLUMNS = ['todo', 'in_progress', 'blocked', 'review', 'done'];
// Most pressing first, the same values as store.TASK_PRIORITIES.
export const PRIORITIES = ['urgent', 'high', 'medium', 'low'];
export const PRIORITY_NAMES = {
  urgent: t('Urgent'),
  high: t('High'),
  medium: t('Medium'),
  low: t('Low'),
};
export const QUICK_FILTERS = [
  ['all', t('All')],
  ['waiting', t('Waiting for me')],
  ['mine', t('Mine')],
  ['agents', t('Agents')],
  ['unassigned', t('Unassigned')],
  ['overdue', t('Overdue')],
  ['week', t('Due this week')],
];
export const GROUPS = [
  ['', t('No rows')],
  ['owner', t('Assignee')],
  ['priority', t('Priority')],
  ['area', t('Map area')],
];
// Colors of labels; a label keeps its color everywhere because it comes from the name.
export const LABEL_COLORS = 8;

// The order the owner set on the board, the same as store.task_queue: by rank, a task without one by its place.
export function queueOrder(tasks) {
  return tasks
    .map((task, index) => [task, index])
    .sort(([a, i], [b, j]) => (a.rank ?? i) - (b.rank ?? j) || i - j)
    .map(([task]) => task);
}

const finished = (task) => String(task.accepted_at || task.updated_at || '');

// Tasks by column: the queue order, and in Done the most recently finished first.
export function columnsOf(tasks) {
  const groups = Object.fromEntries(COLUMNS.map((status) => [status, []]));
  for (const task of queueOrder(tasks)) (groups[task.status] || (groups[task.status] = [])).push(task);
  groups.done.sort((a, b) => finished(b).localeCompare(finished(a)));
  return groups;
}

// What dropping a task into a column means. A result in To review is accepted in Done and goes back with feedback
// to In progress; only an assignee submits a result, and a person closes a task only by accepting its result.
export function dropAction(task, status) {
  const from = task.status;
  if (status === from) return { kind: 'order' };
  if (from === 'review') {
    if (status === 'done') return { kind: 'accept' };
    if (status === 'in_progress') return { kind: 'changes' };
    return { kind: 'refuse', reason: t('A result waits for review: accept it or ask for changes.') };
  }
  if (status === 'review') return { kind: 'refuse', reason: t('Only the assignee submits a result for review.') };
  if (status === 'done') return { kind: 'refuse', reason: t('A person closes a task by accepting its result in To review.') };
  if (status === 'in_progress' && !task.owner)
    return { kind: 'refuse', reason: t('Assign the task to someone before it moves to In progress.') };
  return { kind: 'move' };
}

// The task a dropped card goes before, from the order of a column without the dragged card, or null for the end.
export function beforeOf(list, draggedId, index) {
  const rest = list.filter((task) => task.id !== draggedId);
  return rest[index]?.id ?? null;
}

// The id of the task right after this one in its column, or null at the end: dropping it there changes nothing.
export function nextInColumn(tasks, task) {
  const column = queueOrder(tasks).filter((item) => item.status === task.status);
  return column[column.indexOf(task) + 1]?.id ?? null;
}

export function labelColor(name) {
  let hash = 0;
  for (const char of String(name).toLocaleLowerCase(language)) hash = (hash * 31 + char.codePointAt(0)) >>> 0;
  return hash % LABEL_COLORS;
}

export function projectLabels(tasks) {
  const names = new Map();
  for (const task of tasks) for (const name of task.labels || []) {
    const key = name.toLocaleLowerCase(language);
    if (!names.has(key)) names.set(key, name);
  }
  return [...names.values()].sort((a, b) => a.localeCompare(b, language));
}

// The top of the map above the first element a task is pinned to: the part of the project it belongs to. In the
// System that is the service, below the root of the System; an anchor names its element in either form.
export function areaOf(task, elements) {
  let element = elements.get(anchorAddress(task.anchors?.[0]));
  if (element?.source) element = elements.get(element.source);
  const seen = new Set();
  while (element?.parent && elements.has(element.parent) && element.parent !== SYSTEM_ROOT && !seen.has(element.id)) {
    seen.add(element.id);
    element = elements.get(element.parent);
  }
  return element ? { id: element.id, label: element.label || element.id } : null;
}

// Today as YYYY-MM-DD in the viewer's own time zone, the form of the start and due days of a task.
export function today(now = new Date()) {
  const pad = (n) => String(n).padStart(2, '0');
  return now.getFullYear() + '-' + pad(now.getMonth() + 1) + '-' + pad(now.getDate());
}

// A day moved by a number of days, both as YYYY-MM-DD.
export function addDays(day, count) {
  const [y, m, d] = day.split('-').map(Number);
  return today(new Date(y, m - 1, d + count));
}

// How pressing the due day of an open task is: 'overdue' after it, 'today', 'soon' within a week, else ''.
export function dueState(task, day = today()) {
  if (!task.due || task.status === 'done') return '';
  if (task.due < day) return 'overdue';
  if (task.due === day) return 'today';
  return task.due <= addDays(day, 7) ? 'soon' : '';
}

// Changes of the task's fields that members proposed and the owner has not decided yet.
export function pendingProposals(task) {
  return (task.proposals || []).filter((p) => p.state === 'pending').length;
}

export function matchesQuick(task, quick, { me, members, day }) {
  if (quick === 'overdue') return dueState(task, day) === 'overdue';
  if (quick === 'week') return Boolean(dueState(task, day));
  if (quick === 'waiting') return waitsFor(task, me) || pendingProposals(task) > 0;
  if (quick === 'mine') return task.owner === me && task.status !== 'done';
  if (quick === 'agents') return memberByName(members, task.owner)?.kind === 'agent' && task.status !== 'done';
  if (quick === 'unassigned') return !task.owner && task.status !== 'done';
  return true;
}

// The tasks a set of filters leaves on the board.
export function filterBoard(tasks, { query = '', owner = '', priority = '', label = '', quick = 'all', me, members, day } = {}) {
  const q = query.trim().toLocaleLowerCase(language);
  const wanted = label.toLocaleLowerCase(language);
  return tasks.filter(
    (task) =>
      (!owner || (owner === '-' ? !task.owner : task.owner === owner)) &&
      (!priority || (priority === '-' ? !task.priority : task.priority === priority)) &&
      (!label || (task.labels || []).some((name) => name.toLocaleLowerCase(language) === wanted)) &&
      matchesQuick(task, quick, { me, members, day: day || today() }) &&
      (!q ||
        [task.id, task.label, task.owner, task.description, ...(task.labels || [])].some((v) =>
          String(v || '').toLocaleLowerCase(language).includes(q),
        )),
  );
}

// Rows of the board: [key, title, tasks] in a stable order. key is what a card dropped into the row takes on
// (an assignee or a priority); for areas it only groups.
export function lanesOf(tasks, groupBy, { me, elements } = {}) {
  if (!groupBy) return [['', '', tasks]];
  const lanes = new Map();
  const add = (key, title, task) => {
    if (!lanes.has(key)) lanes.set(key, [key, title, []]);
    lanes.get(key)[2].push(task);
  };
  for (const task of tasks) {
    if (groupBy === 'owner') add(task.owner || '', task.owner || t('Unassigned'), task);
    else if (groupBy === 'priority') add(task.priority || '', PRIORITY_NAMES[task.priority] || t('No priority'), task);
    else {
      const area = areaOf(task, elements || new Map());
      add(area?.id || '', area?.label || t('Not on the map'), task);
    }
  }
  const rank = ([key, title]) => {
    if (groupBy === 'priority') return [key ? PRIORITIES.indexOf(key) : PRIORITIES.length, ''];
    if (groupBy === 'owner') return [key === me ? 0 : key ? 1 : 2, title];
    return [key ? 0 : 1, title];
  };
  return [...lanes.values()].sort((a, b) => {
    const [x, s] = rank(a);
    const [y, u] = rank(b);
    return x - y || s.localeCompare(u, language);
  });
}

// What a card dropped into another row changes besides its column.
export function laneChange(task, groupBy, key) {
  if (groupBy === 'owner' && (task.owner || '') !== key) return { owner: key || null };
  if (groupBy === 'priority' && (task.priority || '') !== key) return { priority: key || null };
  return null;
}

// Sorting of the list view by a column; ties keep the queue order.
const STATUS_ORDER = Object.fromEntries(COLUMNS.map((status, index) => [status, index]));
export function sortList(tasks, key, descending = false) {
  const value = {
    status: (task) => STATUS_ORDER[task.status] ?? COLUMNS.length,
    priority: (task) => (task.priority ? PRIORITIES.indexOf(task.priority) : PRIORITIES.length),
    owner: (task) => (task.owner || '￿').toLocaleLowerCase(language),
    label: (task) => (task.label || '').toLocaleLowerCase(language),
    updated: (task) => String(task.updated_at || ''),
    due: (task) => task.due || '9999',
  }[key];
  const ordered = queueOrder(tasks);
  if (!value) return ordered;
  const sign = descending ? -1 : 1;
  return ordered
    .map((task, index) => [task, index])
    .sort(([a, i], [b, j]) => {
      const x = value(a);
      const y = value(b);
      return (x < y ? -1 : x > y ? 1 : 0) * sign || i - j;
    })
    .map(([task]) => task);
}

// The quick-add line: a title with #label, @person and !priority among its words, as on many boards.
// A person or a priority that does not exist stays part of the title.
export function parseQuick(text, members = []) {
  const result = { labels: [], owner: null, priority: null };
  const names = new Map(members.map((m) => [m.name.toLocaleLowerCase(language), m.name]));
  const priorities = new Map([
    ...PRIORITIES.map((p) => [p, p]),
    ...PRIORITIES.map((p) => [PRIORITY_NAMES[p].toLocaleLowerCase(language), p]),
    ['1', 'urgent'], ['2', 'high'], ['3', 'medium'], ['4', 'low'],
  ]);
  const words = [];
  for (const word of text.trim().split(/\s+/)) {
    const rest = word.slice(1);
    const key = rest.toLocaleLowerCase(language);
    if (word[0] === '#' && rest) {
      if (!result.labels.some((name) => name.toLocaleLowerCase(language) === key)) result.labels.push(rest.slice(0, 40));
    } else if (word[0] === '@' && names.has(key)) result.owner = names.get(key);
    else if (word[0] === '!' && priorities.has(key)) result.priority = priorities.get(key);
    else words.push(word);
  }
  result.label = words.join(' ');
  return result;
}

// Number of cards in a column against the owner's limit for it.
export function overLimit(count, limit) {
  return Boolean(limit) && count > limit;
}
