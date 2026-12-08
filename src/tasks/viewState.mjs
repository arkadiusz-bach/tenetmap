// What the Tasks page shows and how: the tab (Active, Backlog, All, Agents or a saved view), the layout,
// the grouping, the ordering, the filters and the display options; the groups of the list and the lanes of the board
// for a list of tasks; a saved view as the server keeps it; the filters the page's address starts it with; the views
// the old board kept in the browser. Pure, tested in tests/viewState.test.mjs.
//
// A state is {tab, layout, group, order, filters, display}:
// - tab: 'active' (the planned work that is not finished), 'backlog', 'all', 'agents', or the ID of a saved view;
// - layout: 'list' or 'board'; group: one of GROUPS; order: one of ORDERS;
// - filters: {key: [values]} for keys of FILTER_KEYS, AND across keys and OR within one; '' stands for "none" (no
//   assignee, no priority, no label, no cycle, no milestone, not on the map);
// - display: {subtasks (nest sub-tasks under their parent), empty (show groups without tasks), show (PROPERTIES a row
//   or a card shows)}.
// Every reader is tolerant: what another version of the app wrote, or what a browser kept, opens with unknown keys
// dropped and malformed values replaced by the defaults.
import { language, t } from '../i18n.mjs';
import {
  PRIORITIES,
  PRIORITY_NAMES,
  areaOf,
  boardColumns,
  matchesQuick,
  projectLabels,
  today,
} from '../taskBoard.mjs';
import { anchorAddress } from '../system.mjs';
import { elementName, memberByName } from '../team.mjs';
import { cycleTitle } from './fields.mjs';
import { ACTIVE, STATUSES, moveAllowed, statusName, unfinishedPrerequisites } from './status.mjs';

export const TABS = ['active', 'backlog', 'all', 'agents'];
const TAB_STATUSES = { active: ACTIVE, backlog: ['backlog'], agents: ACTIVE };
export const LAYOUTS = ['list', 'board'];
export const GROUPS = ['status', 'assignee', 'priority', 'cycle', 'milestone', 'area', 'label', 'none'];
export const ORDERS = ['rank', 'priority', 'due', 'updated', 'created', 'estimate'];
export const PROPERTIES = ['id', 'status', 'assignee', 'priority', 'labels', 'due', 'estimate', 'cycle', 'milestone', 'element', 'updated'];
export const DEFAULT_PROPERTIES = ['id', 'status', 'assignee', 'priority', 'labels', 'due', 'estimate', 'cycle', 'milestone'];
export const FILTER_KEYS = ['status', 'assignee', 'assigneeType', 'prerequisites', 'priority', 'label', 'cycle', 'milestone', 'creator', 'element', 'due', 'quick'];
const ASSIGNEE_TYPES = ['agent', 'human'];
const PREREQUISITES = ['ready', 'waiting'];
export const DUE_FILTERS = ['overdue', 'week', 'none'];
// The quick filters of the old board: a result waiting for my review, my open work, open work of agents, open work
// nobody took.
export const QUICK = ['waiting', 'mine', 'agents', 'unassigned'];
// The groups of the list by status: the work that needs a look first (a result to review, work under way, work that
// is stuck), then what is planned, then what waits for planning or a decision, the closed work last. A status the
// app does not know (a newer server's) gets a group after them, named with its word.
export const LIST_STATUS_ORDER = ['review', 'in_progress', 'blocked', 'todo', 'backlog', 'triage', 'done', 'canceled'];
// The statuses a new task can start in (store.AddTask): a group of one of them adds tasks in it.
export const CREATE_STATUSES = ['triage', 'backlog', 'todo'];
// The server's limits of saved views (team.MaxViews, team.MaxViewName).
export const MAX_VIEWS = 50;
export const VIEW_NAME_LIMIT = 60;

export const TAB_NAMES = { active: t('Active'), backlog: t('Backlog'), all: t('All'), agents: t('Agents') };
export const LAYOUT_NAMES = { list: t('List'), board: t('Board') };
export const GROUP_NAMES = {
  status: t('Status'),
  assignee: t('Assignee'),
  priority: t('Priority'),
  cycle: t('Iteration'),
  milestone: t('Milestone'),
  area: t('Map area'),
  label: t('Label'),
  none: t('No grouping'),
};
export const ORDER_NAMES = {
  rank: t('Manual'),
  priority: t('Priority'),
  due: t('Due date'),
  updated: t('Last updated'),
  created: t('Date created'),
  estimate: t('Estimate'),
};
export const PROPERTY_NAMES = {
  id: t('ID'),
  status: t('Status'),
  assignee: t('Assignee'),
  priority: t('Priority'),
  labels: t('Labels'),
  due: t('Due date'),
  estimate: t('Estimate'),
  cycle: t('Iteration'),
  milestone: t('Milestone'),
  element: t('Map element'),
  updated: t('Last updated'),
};
export const FILTER_NAMES = {
  status: t('Status'),
  assignee: t('Assignee'),
  assigneeType: t('Assignee type'),
  prerequisites: t('Task prerequisites'),
  priority: t('Priority'),
  label: t('Label'),
  cycle: t('Iteration'),
  milestone: t('Milestone'),
  creator: t('Created by'),
  element: t('Map element'),
  due: t('Due date'),
  quick: t('Quick filters'),
};
export const DUE_NAMES = { overdue: t('Overdue'), week: t('Due this week'), none: t('No due date') };
export const QUICK_NAMES = { waiting: t('Waiting for me'), mine: t('Mine'), agents: t('Agents'), unassigned: t('Unassigned') };
const ASSIGNEE_TYPE_NAMES = { agent: t('Agent'), human: t('Person') };
const PREREQUISITE_NAMES = { ready: t('Ready to claim'), waiting: t('Waits for other tasks') };

const isObject = (value) => value !== null && typeof value === 'object' && !Array.isArray(value);
const lower = (text) => String(text ?? '').toLocaleLowerCase(language);
const compareText = (a, b) => String(a).localeCompare(String(b), language);

// --- the state -------------------------------------------------------------------------------------------------------

// The page as it first opens: the Active tab, a list grouped by status in the queue order, sub-tasks nested.
export function defaultState() {
  return {
    tab: 'active',
    layout: 'list',
    group: 'status',
    order: 'rank',
    filters: {},
    display: { subtasks: true, empty: false, show: [...DEFAULT_PROPERTIES] },
  };
}

export function agentsState() {
  return { ...defaultState(), tab: 'agents', group: 'assignee' };
}

// Some filters offer a fixed set of values. A status, a priority or a person of a newer server still filters,
// and shows with its word.
const KNOWN_VALUES = { assigneeType: ASSIGNEE_TYPES, prerequisites: PREREQUISITES, due: DUE_FILTERS, quick: QUICK };

function readFilters(raw) {
  const filters = {};
  if (!isObject(raw)) return filters;
  for (const key of FILTER_KEYS) {
    const value = typeof raw[key] === 'string' ? [raw[key]] : raw[key];
    if (!Array.isArray(value)) continue;
    const known = KNOWN_VALUES[key];
    const values = [...new Set(value.filter((item) => typeof item === 'string' && item.length <= 200 && (!known || known.includes(item))))];
    if (values.length) filters[key] = values;
  }
  return filters;
}

function readDisplay(raw) {
  const display = defaultState().display;
  if (!isObject(raw)) return display;
  if (typeof raw.subtasks === 'boolean') display.subtasks = raw.subtasks;
  if (typeof raw.empty === 'boolean') display.empty = raw.empty;
  // The properties in their own order: a row always draws them in that order.
  if (Array.isArray(raw.show)) display.show = PROPERTIES.filter((name) => raw.show.includes(name));
  return display;
}

// A state from anything: what the browser kept, a state of another version, or nothing. A tab is any short text
// here; the page falls back to Active when the saved view it names is gone.
export function readState(raw) {
  const state = defaultState();
  if (!isObject(raw)) return state;
  return {
    tab: typeof raw.tab === 'string' && raw.tab && raw.tab.length <= 100 ? raw.tab : state.tab,
    layout: LAYOUTS.includes(raw.layout) ? raw.layout : state.layout,
    group: GROUPS.includes(raw.group) ? raw.group : state.group,
    order: ORDERS.includes(raw.order) ? raw.order : state.order,
    filters: readFilters(raw.filters),
    display: readDisplay(raw.display),
  };
}

// A saved view's settings as the server keeps them: {layout, group, order, filters, display}, flat objects of texts,
// booleans and lists of texts (team.SaveView adds the id and the name). The tab is not part of it: save viewOfTab of
// a state, so what a tab showed becomes a status filter.
export function encodeView(state) {
  const { layout, group, order, filters, display } = readState(state);
  return { layout, group, order, filters, display };
}

// The state a saved view opens: its settings, with its ID as the tab. A view of an older or a newer version opens
// too (readState); a view without an ID is a state of the All tab.
export function decodeView(view) {
  const state = readState(isObject(view) ? { ...view, tab: undefined } : null);
  state.tab = isObject(view) && typeof view.id === 'string' && view.id ? view.id : 'all';
  return state;
}

// The saved views of a project that the page can show: those with an ID and a name.
export function savedViews(project) {
  const views = Array.isArray(project?.views) ? project.views : [];
  return views.filter((view) => isObject(view) && typeof view.id === 'string' && view.id && typeof view.name === 'string');
}

const settingsKey = (state) => {
  const view = encodeView(state);
  const filters = Object.fromEntries(Object.entries(view.filters).map(([key, values]) => [key, [...values].sort()]));
  return JSON.stringify({ ...view, filters });
};

// Whether two states show the same settings (the tab aside): a saved view needs no update when they do.
export function sameSettings(a, b) {
  return settingsKey(a) === settingsKey(b);
}

// The statuses a built-in tab shows, or null for a tab that restricts none (All, a saved view).
export function tabStatuses(tab) {
  return TAB_STATUSES[tab] ? [...TAB_STATUSES[tab]] : null;
}

// How many of the tasks a tab shows before any filter: the count of the Tasks page in the menu at the side is the one
// of the tab the page opens on.
export function tabCount(tasks, tab, ctx = {}) {
  return filterWith(tasks || [], { tab, filters: {} }, ctx).length;
}

// The state to save as a view from a tab: what the tab showed, its statuses turned into a status filter (kept within
// the statuses a status filter already chose), on the All tab.
export function viewOfTab(state) {
  const view = readState(state);
  const statuses = tabStatuses(view.tab);
  view.tab = 'all';
  if (!statuses) return view;
  const chosen = view.filters.status?.filter((status) => statuses.includes(status));
  view.filters = { ...view.filters, status: chosen?.length ? chosen : statuses };
  if (state.tab === 'agents') view.filters.assigneeType = ['agent'];
  return view;
}

// The filters with one value added, or removed when it was there; a filter without values is no filter.
export function toggleFilter(filters, key, value) {
  const values = filters?.[key] || [];
  const next = values.includes(value) ? values.filter((item) => item !== value) : [...values, value];
  const result = { ...filters };
  if (next.length) result[key] = next;
  else delete result[key];
  return result;
}

// --- filtering -------------------------------------------------------------------------------------------------------

function matcher(key, values, ctx) {
  const wanted = new Set(values);
  switch (key) {
    case 'status':
      return (task) => wanted.has(task.status);
    case 'assignee':
      return (task) => wanted.has(task.owner || '');
    case 'assigneeType':
      return (task) => wanted.has(memberByName(ctx.members, task.owner)?.kind);
    case 'prerequisites':
      return (task) => task.status === 'todo' && wanted.has(unfinishedPrerequisites(task, ctx.byId).length ? 'waiting' : 'ready');
    case 'priority':
      return (task) => wanted.has(task.priority || '');
    case 'cycle':
      return (task) => wanted.has(task.cycle || '');
    case 'milestone':
      return (task) => wanted.has(task.milestone || '');
    case 'creator':
      return (task) => wanted.has(task.created_by || '');
    case 'label': {
      // A label matches whatever its case, as labels do everywhere.
      const names = new Set(values.map(lower));
      return (task) => (task.labels?.length ? task.labels.some((name) => names.has(lower(name))) : names.has(''));
    }
    case 'element': {
      // A pin names its element by the id or, for an element of the System, as unit:<address>: both are one element,
      // and so are the values of a view saved with either form.
      const chosen = new Set(values.map(anchorAddress));
      return (task) => (task.anchors?.length ? task.anchors.some((id) => chosen.has(anchorAddress(id))) : chosen.has(''));
    }
    case 'due': {
      const options = { me: ctx.me, members: ctx.members || [], day: ctx.day || today() };
      return (task) => values.some((value) => (value === 'none' ? !task.due : matchesQuick(task, value, options)));
    }
    case 'quick': {
      const options = { me: ctx.me, members: ctx.members || [], day: ctx.day || today() };
      return (task) => values.some((value) => matchesQuick(task, value, options));
    }
    default:
      return () => true;
  }
}

function filterWith(tasks, state, ctx) {
  const tests = [];
  const statuses = tabStatuses(state.tab);
  if (statuses) tests.push((task) => statuses.includes(task.status));
  if (state.tab === 'agents') tests.push(matcher('assigneeType', ['agent'], ctx));
  const filterCtx = state.filters.prerequisites ? { ...ctx, byId: new Map(tasks.map((task) => [task.id, task])) } : ctx;
  for (const [key, values] of Object.entries(state.filters)) tests.push(matcher(key, values, filterCtx));
  const query = lower(String(ctx.query || '').trim());
  if (query) {
    tests.push((task) => [task.id, task.label, task.owner, task.description, ...(task.labels || [])]
      .some((value) => lower(value).includes(query)));
  }
  return tests.length ? tasks.filter((task) => tests.every((test) => test(task))) : tasks.slice();
}

// The tasks the tab, the filters and the text search (ctx.query) leave, in the order given. ctx: {me, members, day
// (today as YYYY-MM-DD by default), query}.
export function filterTasks(tasks, state, ctx = {}) {
  return filterWith(tasks || [], readState(state), ctx);
}

// --- ordering --------------------------------------------------------------------------------------------------------

const finished = (task) => String(task.accepted_at || task.canceled_at || task.updated_at || '');

// The key a task sorts by in an ordering, smaller first; ties keep the queue order.
function orderKey(task, order, index) {
  switch (order) {
    case 'priority': {
      const at = PRIORITIES.indexOf(task.priority);
      return at < 0 ? PRIORITIES.length : at;
    }
    case 'due':
      return task.due ? String(task.due) : '￿';
    case 'updated': {
      const time = Date.parse(task.updated_at);
      return Number.isNaN(time) ? Infinity : -time;
    }
    case 'created':
      // The project's list keeps the tasks in the order they were created.
      return -index;
    case 'estimate':
      return typeof task.estimate === 'number' ? -task.estimate : Infinity;
    default:
      return 0;
  }
}

// Tasks in an ordering. at is the place of each task in the project's list: the queue is by rank, a task without
// one by that place (as store.TaskQueue).
function sortTasks(list, order, at) {
  return list
    .map((task) => {
      const index = at.get(task) ?? 0;
      return { task, index, rank: task.rank ?? index, key: orderKey(task, order, index) };
    })
    .sort((a, b) => (a.key < b.key ? -1 : a.key > b.key ? 1 : 0) || a.rank - b.rank || a.index - b.index)
    .map((row) => row.task);
}

// Done and Canceled in the queue order: the most recently closed first, as on the board (columnsOf).
function closedFirst(list) {
  return list.slice().sort((a, b) => {
    const x = finished(a);
    const y = finished(b);
    return x < y ? 1 : x > y ? -1 : 0;
  });
}

const placesOf = (tasks) => {
  const at = new Map();
  tasks.forEach((task, index) => at.set(task, index));
  return at;
};

// --- grouping --------------------------------------------------------------------------------------------------------

const validItems = (list) => (Array.isArray(list) ? list : []).filter((item) => isObject(item) && typeof item.id === 'string');

// The cycles of a project, the latest first.
function cyclesOf(project) {
  return validItems(project?.cycles).sort((a, b) => (Number(b.number) || 0) - (Number(a.number) || 0)
    || String(b.start || '').localeCompare(String(a.start || '')));
}

const activeNames = (members) => (members || []).filter((m) => m && !m.revoked && !m.internal && m.name).map((m) => m.name);

// Names without repeats, the viewer first, the others alphabetically.
function people(names, me) {
  const unique = [...new Set(names.filter((name) => typeof name === 'string' && name))];
  return unique.sort((a, b) => (b === me) - (a === me) || compareText(a, b));
}

// Each label by its name in lower case, written as the project first wrote it.
function labelNames(tasks) {
  const names = new Map();
  for (const task of tasks) {
    for (const name of task.labels || []) {
      const key = lower(name);
      if (!names.has(key)) names.set(key, String(name));
    }
  }
  return names;
}

const unknownStatuses = (tasks) => [...new Set(tasks.map((task) => task.status))]
  .filter((status) => typeof status === 'string' && status && !STATUSES.includes(status))
  .sort();

// One grouping: the keys of a task's groups (a task with two labels is in both), the title of a group, its place
// [number, text] among the others, and the keys of the groups that show when empty groups are on. '' is the group
// of tasks without a value, last.
function grouping(name, all, ctx) {
  switch (name) {
    case 'status':
      return {
        keys: (task) => [String(task.status ?? '')],
        title: (key) => statusName(key),
        place: (key) => {
          const at = LIST_STATUS_ORDER.indexOf(key);
          return [at < 0 ? LIST_STATUS_ORDER.length : at, key];
        },
        empty: () => LIST_STATUS_ORDER,
      };
    case 'assignee':
      return {
        keys: (task) => [task.owner || ''],
        title: (key) => key || t('No assignee'),
        place: (key) => [key && key === ctx.me ? 0 : key ? 1 : 2, key],
        empty: () => [...activeNames(ctx.members), ''],
      };
    case 'priority':
      return {
        keys: (task) => [task.priority || ''],
        title: (key) => (key ? PRIORITY_NAMES[key] || key : t('No priority')),
        place: (key) => {
          const at = PRIORITIES.indexOf(key);
          return [!key ? PRIORITIES.length + 1 : at < 0 ? PRIORITIES.length : at, key];
        },
        empty: () => [...PRIORITIES, ''],
      };
    case 'cycle':
    case 'milestone': {
      const items = name === 'cycle' ? cyclesOf(ctx.project) : validItems(ctx.project?.milestones);
      const at = new Map(items.map((item, index) => [item.id, index]));
      const field = name === 'cycle' ? 'cycle' : 'milestone';
      return {
        keys: (task) => [task[field] || ''],
        title: (key) => {
          if (!key) return name === 'cycle' ? t('No iteration') : t('No milestone');
          const item = items[at.get(key)];
          if (!item) return key;
          return name === 'cycle' ? cycleTitle(item) : item.name || key;
        },
        place: (key) => [!key ? items.length + 1 : at.get(key) ?? items.length, key],
        empty: () => [...items.map((item) => item.id), ''],
      };
    }
    case 'area': {
      const elements = ctx.elements || new Map();
      const titles = new Map();
      const title = (key) => {
        if (!key) return t('Not on the map');
        return titles.get(key) ?? (elements.get(key)?.label || key);
      };
      return {
        keys: (task) => {
          const area = areaOf(task, elements);
          if (area) titles.set(area.id, area.label);
          return [area?.id || ''];
        },
        title,
        place: (key) => [key ? 0 : 1, key ? title(key) : ''],
        empty: () => [
          ...[...elements.values()]
            .filter((element) => element && !element.source && !(element.parent && elements.has(element.parent)))
            .map((element) => element.id),
          '',
        ],
      };
    }
    case 'label': {
      const names = labelNames(all);
      return {
        keys: (task) => {
          const keys = [...new Set((task.labels || []).map(lower))];
          return keys.length ? keys : [''];
        },
        title: (key) => (key ? names.get(key) ?? key : t('No label')),
        place: (key) => [key ? 0 : 1, key ? names.get(key) ?? key : ''],
        empty: () => [...names.keys(), ''],
      };
    }
    default:
      return { keys: () => ['all'], title: () => t('All tasks'), place: () => [0, ''], empty: () => ['all'] };
  }
}

// The filter on the property a grouping groups by: the empty groups it allows.
const GROUP_FILTERS = { status: 'status', assignee: 'assignee', priority: 'priority', cycle: 'cycle', milestone: 'milestone', label: 'label' };

function emptyKeys(groups, name, state) {
  let keys = groups.empty();
  const statuses = name === 'status' ? tabStatuses(state.tab) : null;
  if (statuses) keys = keys.filter((key) => statuses.includes(key));
  const chosen = state.filters[GROUP_FILTERS[name]];
  if (!chosen) return keys;
  if (name === 'status') return keys.filter((key) => chosen.includes(key));
  return name === 'label' ? chosen.map(lower) : chosen;
}

// The groups of a list in their order: [{key, title, tasks}], the tasks in the order of the list.
function groupList(list, name, state, ctx, all) {
  const groups = grouping(name, all, ctx);
  const buckets = new Map();
  for (const task of list) {
    for (const key of groups.keys(task)) {
      const bucket = buckets.get(key);
      if (bucket) bucket.push(task);
      else buckets.set(key, [task]);
    }
  }
  if (state.display.empty) for (const key of emptyKeys(groups, name, state)) if (!buckets.has(key)) buckets.set(key, []);
  return [...buckets.keys()]
    .map((key) => [key, groups.place(key)])
    .sort(([, [x, a]], [, [y, b]]) => x - y || compareText(a, b))
    .map(([key]) => ({ key, title: groups.title(key), tasks: buckets.get(key) }));
}

// Sub-tasks under their parent, one level deep: a task whose parent is in the same group follows it, and so do its
// own sub-tasks, at the same level. A task whose parent is elsewhere stays where its group put it; parents that go
// round in a loop leave the first of them on top. nested holds the IDs of the tasks drawn under a parent.
function nest(rows) {
  const byId = new Map(rows.map((task) => [task.id, task]));
  const children = new Map();
  for (const task of rows) {
    if (!task.parent || task.parent === task.id || !byId.has(task.parent)) continue;
    const list = children.get(task.parent);
    if (list) list.push(task);
    else children.set(task.parent, [task]);
  }
  const nested = new Set();
  if (!children.size) return { rows, nested };
  const placed = new Set();
  const out = [];
  const place = (top) => {
    const stack = [[top, false]];
    while (stack.length) {
      const [task, under] = stack.pop();
      if (placed.has(task.id)) continue;
      placed.add(task.id);
      out.push(task);
      if (under) nested.add(task.id);
      const kids = children.get(task.id) || [];
      for (let i = kids.length - 1; i >= 0; i -= 1) if (!placed.has(kids[i].id)) stack.push([kids[i], true]);
    }
  };
  for (const task of rows) {
    if (placed.has(task.id)) continue;
    let top = task;
    const seen = new Set([task.id]);
    while (top.parent && byId.has(top.parent) && !seen.has(top.parent)) {
      top = byId.get(top.parent);
      seen.add(top.id);
    }
    place(top.parent && byId.has(top.parent) ? task : top);
  }
  return { rows: out, nested };
}

// The groups of the list: [{key, title, status?, tasks, total, nested}], each a heading with its rows. tasks are the
// project's tasks; the tab, the filters and ctx.query choose among them. status is the status of a group by status;
// nested the IDs of the sub-tasks drawn under their parent (display.subtasks). ctx: {me, members, project (cycles,
// milestones), elements (the map's nodes and arrows by ID), day, query}.
export function applyView(tasks, state, ctx = {}) {
  const view = readState(state);
  const all = tasks || [];
  const list = sortTasks(filterWith(all, view, ctx), view.order, placesOf(all));
  return groupList(list, view.group, view, ctx, all).map(({ key, title, tasks: items }) => {
    let rows = items;
    if (view.group === 'status' && view.order === 'rank' && (key === 'done' || key === 'canceled')) rows = closedFirst(rows);
    const nested = view.display.subtasks ? nest(rows) : { rows, nested: new Set() };
    const group = { key, title, tasks: nested.rows, total: nested.rows.length, nested: nested.nested };
    if (view.group === 'status') group.status = key;
    return group;
  });
}

// The columns of the board: the statuses of the tab, within a status filter when there is one. On All (and a saved
// view) the five columns of the work always show, triage, backlog and canceled while the project has tasks in them
// (all of them with empty groups on), and a status the app does not know after Canceled (boardColumns).
function columnsOf(tasks, state) {
  const statuses = tabStatuses(state.tab);
  const chosen = state.filters.status;
  if (chosen) {
    const known = (statuses || STATUSES).filter((status) => chosen.includes(status));
    return statuses ? known : [...known, ...chosen.filter((status) => !STATUSES.includes(status)).sort()];
  }
  if (statuses) return statuses;
  return state.display.empty ? [...STATUSES, ...unknownStatuses(tasks)] : boardColumns(tasks);
}

// The board: {columns, lanes: [{key, title, cells: {status: tasks}, total}]}. Grouping by status (or none) gives one
// lane; another grouping gives a lane per group, in the order of the list's groups.
export function boardLanes(tasks, state, ctx = {}) {
  const view = readState(state);
  const all = tasks || [];
  const columns = columnsOf(all, view);
  const list = sortTasks(filterWith(all, view, ctx), view.order, placesOf(all));
  const name = view.group === 'status' || view.group === 'none' ? null : view.group;
  const groups = name ? groupList(list, name, view, ctx, all) : [{ key: '', title: '', tasks: list }];
  const lanes = groups.map(({ key, title, tasks: items }) => {
    const cells = Object.fromEntries(columns.map((status) => [status, []]));
    for (const task of items) cells[task.status]?.push(task);
    if (view.order === 'rank') for (const status of ['done', 'canceled']) if (cells[status]) cells[status] = closedFirst(cells[status]);
    return { key, title, cells, total: items.length };
  });
  return { columns, lanes };
}

// --- changes ---------------------------------------------------------------------------------------------------------

// The task's fields a lane of the board stands for: a card dropped into another lane takes them on.
const LANE_FIELDS = { assignee: 'owner', priority: 'priority', cycle: 'cycle', milestone: 'milestone' };

// Whether id names a completed iteration of the project (one with a closed record). No task is given one; the tasks
// that carry it keep it, and its group still shows them.
const completedCycle = (project, id) => validItems(project?.cycles).some((item) => item.id === id && Boolean(item.closed));

// What a card dropped into the lane key of a grouping changes besides its column ({field: value}, null for "none"), or
// null when nothing changes: a lane of a map area or of a label only groups, and so does the lane of a completed
// iteration of the project (project, whose cycles say which).
export function laneValues(task, group, key, project = null) {
  const field = LANE_FIELDS[group];
  if (!field || (task[field] || '') === (key || '')) return null;
  if (field === 'cycle' && key && completedCycle(project, key)) return null;
  return { [field]: key || null };
}

// The fields a new task starts with under the filters: the value of a filter on the assignee, the priority, the
// iteration, the milestone or a label that holds just one, so the task shows where it was added. A completed
// iteration of the project (project, whose cycles say which) takes no new task: a filter on it adds none.
export function createValues(filters, project = null) {
  const one = (key) => (filters?.[key]?.length === 1 && filters[key][0] ? filters[key][0] : null);
  const values = {};
  for (const [key, field] of [['assignee', 'owner'], ['priority', 'priority'], ['cycle', 'cycle'], ['milestone', 'milestone']]) {
    if (one(key)) values[field] = one(key);
  }
  if (values.cycle && completedCycle(project, values.cycle)) delete values.cycle;
  if (one('label')) values.labels = [one('label')];
  return values;
}

// The statuses the menu of a task offers: those the server lets the owner move it to (moveAllowed), and the one it
// is in, which a status the app does not know ends.
export function statusChoices(task, tasks) {
  const allowed = STATUSES.filter((status) => status === task.status || moveAllowed(task, status, { tasks }).ok);
  return STATUSES.includes(task.status) ? allowed : [...allowed, task.status];
}

// --- the filter menu -------------------------------------------------------------------------------------------------

// The name of a filter's value as a chip and the menu show it. ctx: {project, elements, tasks}. A value that is gone
// (a deleted cycle, say) keeps its word.
export function valueName(key, value, ctx = {}) {
  const text = String(value ?? '');
  switch (key) {
    case 'status':
      return statusName(text);
    case 'assignee':
      return text || t('No assignee');
    case 'assigneeType':
      return ASSIGNEE_TYPE_NAMES[text] || text;
    case 'prerequisites':
      return PREREQUISITE_NAMES[text] || text;
    case 'creator':
      return text || '—';
    case 'priority':
      return text ? PRIORITY_NAMES[text] || text : t('No priority');
    case 'label':
      return text || t('No label');
    case 'cycle': {
      if (!text) return t('No iteration');
      const cycle = validItems(ctx.project?.cycles).find((item) => item.id === text);
      return cycle ? cycleTitle(cycle) : text;
    }
    case 'milestone': {
      if (!text) return t('No milestone');
      const milestone = validItems(ctx.project?.milestones).find((item) => item.id === text);
      return milestone?.name || text;
    }
    case 'element': {
      if (!text) return t('Not on the map');
      const elements = ctx.elements || new Map();
      const element = elements.get(anchorAddress(text));
      return element ? elementName(element, (id) => elements.get(id)?.label || id) : text;
    }
    case 'due':
      return DUE_NAMES[text] || text;
    case 'quick':
      return QUICK_NAMES[text] || text;
    default:
      return text;
  }
}

// The values a filter offers, [{id, label}], "none" first where a task can lack the property: every status; the
// active members and the assignees of the tasks, the viewer first; every priority; the project's labels; its cycles
// (the latest first) and milestones; the people who created tasks; the map elements tasks are pinned to.
export function filterOptions(key, tasks, ctx = {}) {
  const list = tasks || [];
  const named = { ...ctx, tasks: list };
  const items = (ids) => ids.map((id) => ({ id, label: valueName(key, id, named) }));
  const unknown = (field, known) => [...new Set(list.map((task) => task[field]))]
    .filter((id) => typeof id === 'string' && id && !known.includes(id))
    .sort();
  switch (key) {
    case 'status':
      return items([...STATUSES, ...unknownStatuses(list)]);
    case 'assignee':
      return items(['', ...people([...activeNames(ctx.members), ...list.map((task) => task.owner)], ctx.me)]);
    case 'assigneeType':
      return items(ASSIGNEE_TYPES);
    case 'prerequisites':
      return items(PREREQUISITES);
    case 'priority':
      return items(['', ...PRIORITIES]);
    case 'label':
      return items(['', ...projectLabels(list)]);
    case 'cycle': {
      const ids = cyclesOf(ctx.project).map((cycle) => cycle.id);
      return items(['', ...ids, ...unknown('cycle', ids)]);
    }
    case 'milestone': {
      const ids = validItems(ctx.project?.milestones).map((milestone) => milestone.id);
      return items(['', ...ids, ...unknown('milestone', ids)]);
    }
    case 'creator':
      return items(people(list.map((task) => task.created_by), ctx.me));
    case 'element': {
      // A unit:<address> pin and a pin by the address are one element, offered once by its address.
      const pins = list.flatMap((task) => task.anchors || []).filter((id) => typeof id === 'string' && id);
      const ids = [...new Set(pins.map(anchorAddress))];
      const options = items(ids).sort((a, b) => compareText(a.label, b.label));
      return [...items(['']), ...options];
    }
    case 'due':
      return items(DUE_FILTERS);
    case 'quick':
      return items(QUICK);
    default:
      return [];
  }
}

// --- the address and the old board ---------------------------------------------------------------------------------

// The filters of the page's address (several values separated by commas).
const ADDRESS_FILTERS = ['status', 'assignee', 'cycle', 'milestone', 'prerequisites'];

// The state a visit starts with when the address asks for one, or null: ?view= opens a built-in or saved view.
// Address filters join its filters, or replace the remembered ones on the All tab.
export function startState(params, remembered, views = []) {
  const given = isObject(params) ? params : {};
  const filters = {};
  for (const key of ADDRESS_FILTERS) {
    const raw = given[key];
    const known = KNOWN_VALUES[key];
    const values = (Array.isArray(raw) ? raw : typeof raw === 'string' ? raw.split(',') : [])
      .map((value) => String(value).trim())
      .filter((value) => value && (!known || known.includes(value)));
    if (values.length) filters[key] = [...new Set(values)];
  }
  const view = typeof given.view === 'string' && Array.isArray(views) ? views.find((item) => item?.id === given.view) : null;
  if (given.view === 'agents') return { ...agentsState(), filters };
  if (TABS.includes(given.view)) {
    const state = readState(remembered);
    return { ...state, tab: given.view, filters: { ...state.filters, ...filters } };
  }
  if (view) {
    const state = decodeView(view);
    return { ...state, filters: { ...state.filters, ...filters } };
  }
  if (!Object.keys(filters).length) return null;
  return { ...readState(remembered), tab: 'all', filters };
}

// The address after the page's filters changed to filters: a filter of the address (ADDRESS_FILTERS) that is no
// longer in force leaves it, so a reload does not bring back a chip the person removed. search is the address's query
// (location.search); the answer is the new query, or null when the address stays as it is.
export function addressWithout(search, filters) {
  const query = new URLSearchParams(search);
  const gone = ADDRESS_FILTERS.filter((key) => query.has(key) && !filters?.[key]?.length);
  if (!gone.length) return null;
  for (const key of gone) query.delete(key);
  return query.toString();
}

// A view the old board kept in the browser ({name, query, owner, priority, label, quick, groupBy, view}) as a state
// to save to the project: its filters (owner '-' was "nobody"), its rows as the grouping, its layout. Its text search
// is not part of a view any more.
export function legacyView(old) {
  const state = { ...defaultState(), tab: 'all', layout: 'board' };
  if (!isObject(old)) return state;
  state.layout = old.view === 'list' ? 'list' : 'board';
  state.group = { owner: 'assignee', priority: 'priority', area: 'area' }[old.groupBy] || 'status';
  const filters = {};
  const value = (text) => (text === '-' ? '' : text);
  if (typeof old.owner === 'string' && old.owner) filters.assignee = [value(old.owner)];
  if (typeof old.priority === 'string' && old.priority) filters.priority = [value(old.priority)];
  if (typeof old.label === 'string' && old.label) filters.label = [old.label];
  if (old.quick === 'overdue' || old.quick === 'week') filters.due = [old.quick];
  else if (QUICK.includes(old.quick)) filters.quick = [old.quick];
  state.filters = filters;
  return state;
}
