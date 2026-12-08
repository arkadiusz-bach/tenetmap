import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  CREATE_STATUSES,
  DEFAULT_PROPERTIES,
  FILTER_KEYS,
  GROUPS,
  LIST_STATUS_ORDER,
  ORDER_NAMES,
  ORDERS,
  PROPERTIES,
  TABS,
  addressWithout,
  agentsState,
  applyView,
  boardLanes,
  createValues,
  decodeView,
  defaultState,
  encodeView,
  filterOptions,
  filterTasks,
  laneValues,
  legacyView,
  readState,
  sameSettings,
  startState,
  statusChoices,
  tabCount,
  tabStatuses,
  toggleFilter,
  valueName,
  viewOfTab,
} from '../src/tasks/viewState.mjs';
import { STATUSES } from '../src/tasks/status.mjs';

const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
  { name: 'Bea', kind: 'human' },
  { name: 'Old', kind: 'human', revoked: true },
  { name: 'Helper', kind: 'agent', internal: true },
];
const project = {
  cycles: [
    { id: 'cy-1', number: 1, start: '2026-11-01', end: '2026-11-14' },
    { id: 'cy-2', number: 2, name: 'Payments', start: '2026-11-15', end: '2026-11-28' },
  ],
  milestones: [
    { id: 'ms-1', name: 'Beta', target: '2026-12-20' },
    { id: 'ms-2', name: 'Launch' },
  ],
};
const elements = new Map([
  ['shop', { id: 'shop', label: 'Shop' }],
  ['pay', { id: 'pay', label: 'Payment', parent: 'shop' }],
  ['ops', { id: 'ops', label: 'Operations' }],
]);
const day = '2026-12-05';
const ctx = { me: 'Alex', members, project, elements, day };

// A task in every status, one of a status the app does not know (a newer server), and every field a filter, a
// grouping or an ordering reads. Their order in the list is the order they were created in.
const tasks = [
  { id: 'ORD-1', label: 'Idea', status: 'triage', created_by: 'Codex', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-2', label: 'Later', status: 'backlog', priority: 'low', labels: ['ui'], created_by: 'Alex', updated_at: '2026-12-02T10:00:00Z' },
  {
    id: 'ORD-3', label: 'Retry the payment', status: 'todo', rank: 2, owner: 'Alex', priority: 'high', cycle: 'cy-2', milestone: 'ms-1',
    labels: ['Backend', 'ui'], anchors: ['pay'], due: '2026-12-04', estimate: 3, created_by: 'Alex', updated_at: '2026-12-03T10:00:00Z',
  },
  {
    id: 'ORD-4', label: 'Authorize', status: 'in_progress', rank: 1, owner: 'Codex', priority: 'urgent', cycle: 'cy-2', anchors: ['ops'],
    due: '2026-12-08', estimate: 8, created_by: 'Codex', updated_at: '2026-12-04T10:00:00Z',
  },
  { id: 'ORD-5', label: 'Stuck', status: 'blocked', rank: 3, owner: 'Codex', estimate: 1, parent: 'ORD-4', created_by: 'Codex', updated_at: '2026-11-30T10:00:00Z' },
  { id: 'ORD-6', label: 'Check', status: 'review', rank: 4, owner: 'Codex', reviewer: 'Alex', milestone: 'ms-2', created_by: 'Alex', updated_at: '2026-12-05T09:00:00Z' },
  { id: 'ORD-7', label: 'Cart', status: 'done', accepted_at: '2026-12-01T10:00:00Z', owner: 'Bea', anchors: ['shop'], created_by: 'Bea', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-8', label: 'Dropped', status: 'canceled', canceled_at: '2026-12-02T10:00:00Z', created_by: 'Alex', updated_at: '2026-12-02T10:00:00Z' },
  { id: 'ORD-9', label: 'From the future', status: 'later', created_by: 'Codex', updated_at: '2026-11-29T10:00:00Z' },
];
const ids = (list) => list.map((task) => task.id);
const state = (change = {}) => ({ ...defaultState(), ...change });
const groups = (change, list = tasks, extra = {}) => applyView(list, state(change), { ...ctx, ...extra });
const keys = (result) => result.map((group) => group.key);

test('the tabs select their statuses, and every status is reachable in some tab', () => {
  assert.deepEqual(TABS, ['active', 'backlog', 'all', 'agents']);
  assert.deepEqual(ids(filterTasks(tasks, state({ tab: 'active' }), ctx)), ['ORD-3', 'ORD-4', 'ORD-5', 'ORD-6']);
  assert.deepEqual(ids(filterTasks(tasks, state({ tab: 'backlog' }), ctx)), ['ORD-2']);
  assert.deepEqual(ids(filterTasks(tasks, state({ tab: 'all' }), ctx)), ids(tasks));
  // A saved view's tab restricts nothing by itself: its filters do.
  assert.deepEqual(ids(filterTasks(tasks, state({ tab: 'v-1234abcd' }), ctx)), ids(tasks));
  assert.deepEqual(tabStatuses('active'), ['todo', 'in_progress', 'blocked', 'review']);
  assert.equal(tabStatuses('all'), null);
  assert.equal(tabStatuses('v-1234abcd'), null);
  for (const status of [...STATUSES, 'later']) {
    const reachable = TABS.some((tab) => filterTasks(tasks, state({ tab }), ctx).some((task) => task.status === status));
    assert.ok(reachable, status);
  }
});

test('the side menu counts the tasks of the Active tab, the tab the Tasks page opens on', () => {
  for (const tab of [...TABS, 'v-1234abcd']) {
    assert.equal(tabCount(tasks, tab, ctx), filterTasks(tasks, state({ tab }), ctx).length, tab);
  }
  assert.equal(defaultState().tab, 'active');
  assert.equal(tabCount(tasks, 'active'), 4, 'not triage, backlog, closed or a status the app does not know');
  assert.equal(tabCount(undefined, 'active'), 0);
  const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
  assert.match(app, /board: tabCount\(publishedProject\.tasks, defaultState\(\)\.tab\),/);
});

test('the Agents tab opens grouped by assignee and keeps its scope when saved as a view', () => {
  const view = startState({ view: 'agents', milestone: 'ms-2' }, state({ group: 'priority' }));
  assert.equal(view.group, 'assignee');
  assert.deepEqual(view.filters, { milestone: ['ms-2'] });
  assert.deepEqual(ids(filterTasks(tasks, view, ctx)), ['ORD-6']);
  assert.deepEqual(ids(filterTasks(tasks, agentsState(), ctx)), ['ORD-4', 'ORD-5', 'ORD-6']);
  assert.deepEqual(ids(filterTasks(tasks, viewOfTab(view), ctx)), ['ORD-6']);
  assert.equal(startState({ view: 'all', milestone: 'ms-2' }, agentsState()).tab, 'all');
});

test('prerequisite filters distinguish waiting and ready To do tasks even if a requirement is hidden', () => {
  const all = [
    { id: 'todo', status: 'todo' },
    { id: 'done', status: 'done' },
    { id: 'canceled', status: 'canceled' },
    { id: 'waiting', status: 'todo', depends: ['todo'] },
    { id: 'ready', status: 'todo', depends: ['done', 'canceled'] },
    { id: 'missing', status: 'todo', depends: ['gone'] },
    { id: 'blocked', status: 'blocked', depends: ['todo'] },
  ];
  const waiting = startState({ prerequisites: 'waiting' });
  assert.deepEqual(ids(filterTasks(all, waiting, ctx)), ['waiting', 'missing']);
  const ready = startState({ status: 'todo', prerequisites: 'ready' });
  assert.deepEqual(ids(filterTasks(all, ready, ctx)), ['todo', 'ready']);
  assert.equal(startState({ prerequisites: 'unknown' }), null);
});

test('grouping by status: the work that needs a look first, closed last, a status the app does not know after them', () => {
  const result = groups({ tab: 'all' });
  assert.deepEqual(keys(result), ['review', 'in_progress', 'blocked', 'todo', 'backlog', 'triage', 'done', 'canceled', 'later']);
  assert.deepEqual(LIST_STATUS_ORDER, ['review', 'in_progress', 'blocked', 'todo', 'backlog', 'triage', 'done', 'canceled']);
  assert.deepEqual(result.map((group) => group.title),
    ['To review', 'In progress', 'Blocked', 'To do', 'Backlog', 'Triage', 'Done', 'Canceled', 'later']);
  assert.deepEqual(result.map((group) => group.status), keys(result));
  assert.equal(result.reduce((sum, group) => sum + group.total, 0), tasks.length, 'no task vanishes');
  for (const group of result) assert.equal(group.total, group.tasks.length);
  assert.deepEqual(CREATE_STATUSES, ['triage', 'backlog', 'todo']);
});

test('each grouping, with a group for tasks without a value', () => {
  const all = { tab: 'all', group: 'assignee' };
  const byAssignee = groups(all);
  assert.deepEqual(keys(byAssignee), ['Alex', 'Bea', 'Codex', '']);
  assert.equal(byAssignee.at(-1).title, 'No assignee');
  assert.deepEqual(ids(byAssignee.at(-1).tasks), ['ORD-1', 'ORD-2', 'ORD-8', 'ORD-9']);
  assert.equal(byAssignee[0].status, undefined);

  assert.deepEqual(keys(groups({ ...all, group: 'priority' })), ['urgent', 'high', 'low', '']);
  assert.equal(groups({ ...all, group: 'priority' }).at(-1).title, 'No priority');

  const byCycle = groups({ ...all, group: 'cycle' });
  assert.deepEqual(keys(byCycle), ['cy-2', '']);
  assert.deepEqual(byCycle.map((group) => group.title), ['Iteration 2 · Payments', 'No iteration']);

  const byMilestone = groups({ ...all, group: 'milestone' });
  assert.deepEqual(keys(byMilestone), ['ms-1', 'ms-2', '']);
  assert.deepEqual(byMilestone.map((group) => group.title), ['Beta', 'Launch', 'No milestone']);

  const byArea = groups({ ...all, group: 'area' });
  assert.deepEqual(byArea.map((group) => [group.key, group.title, ids(group.tasks)]),
    [['ops', 'Operations', ['ORD-4']], ['shop', 'Shop', ['ORD-3', 'ORD-7']], ['', 'Not on the map', ['ORD-1', 'ORD-2', 'ORD-5', 'ORD-6', 'ORD-8', 'ORD-9']]]);

  // A task with two labels is in both groups; the name keeps the case it was first written in. ORD-5 nests under its
  // parent ORD-4, which is in the same group.
  const byLabel = groups({ ...all, group: 'label' });
  assert.deepEqual(byLabel.map((group) => [group.key, group.title, ids(group.tasks)]),
    [['backend', 'Backend', ['ORD-3']], ['ui', 'ui', ['ORD-2', 'ORD-3']], ['', 'No label', ['ORD-1', 'ORD-4', 'ORD-5', 'ORD-6', 'ORD-7', 'ORD-8', 'ORD-9']]]);

  const none = groups({ ...all, group: 'none' });
  assert.deepEqual(none.map((group) => [group.key, group.title, group.total]), [['all', 'All tasks', tasks.length]]);
  assert.deepEqual(GROUPS, ['status', 'assignee', 'priority', 'cycle', 'milestone', 'area', 'label', 'none']);
});

test('each ordering, ties in the order of the queue', () => {
  const flat = { ...defaultState().display, subtasks: false };
  const order = (name) => ids(groups({ tab: 'all', group: 'none', order: name, display: flat })[0].tasks);
  // The queue: by rank, a task without one by its place in the project's list (as store.TaskQueue).
  assert.deepEqual(order('rank'), ['ORD-1', 'ORD-2', 'ORD-4', 'ORD-3', 'ORD-5', 'ORD-6', 'ORD-7', 'ORD-8', 'ORD-9']);
  assert.deepEqual(order('priority'), ['ORD-4', 'ORD-3', 'ORD-2', 'ORD-1', 'ORD-5', 'ORD-6', 'ORD-7', 'ORD-8', 'ORD-9']);
  assert.deepEqual(order('due').slice(0, 2), ['ORD-3', 'ORD-4']);
  assert.deepEqual(order('updated').slice(0, 3), ['ORD-6', 'ORD-4', 'ORD-3']);
  assert.deepEqual(order('created'), ids(tasks).reverse());
  assert.deepEqual(order('estimate').slice(0, 3), ['ORD-4', 'ORD-3', 'ORD-5']);
  assert.deepEqual(ORDERS, ['rank', 'priority', 'due', 'updated', 'created', 'estimate']);
  // The ordering by creation has a name of its own, apart from the wiki's change log's "Created" (a first version).
  assert.equal(ORDER_NAMES.created, 'Date created');
  // In the rank order Done and Canceled keep the most recently closed first, as on the board.
  const closed = [
    { id: 'a', status: 'done', accepted_at: '2026-12-01T10:00:00Z' },
    { id: 'b', status: 'done', accepted_at: '2026-12-03T10:00:00Z' },
    { id: 'c', status: 'canceled', canceled_at: '2026-11-01T10:00:00Z' },
    { id: 'd', status: 'canceled', canceled_at: '2026-11-02T10:00:00Z' },
  ];
  assert.deepEqual(groups({ tab: 'all' }, closed).map((group) => ids(group.tasks)), [['b', 'a'], ['d', 'c']]);
});

test('filters combine with AND across properties and OR within one', () => {
  const found = (filters, tab = 'all', extra = {}) => ids(filterTasks(tasks, state({ tab, filters }), { ...ctx, ...extra }));
  assert.deepEqual(found({ assignee: ['Codex', 'Alex'] }), ['ORD-3', 'ORD-4', 'ORD-5', 'ORD-6']);
  assert.deepEqual(found({ assignee: ['Codex', 'Alex'], priority: ['urgent', 'high'] }), ['ORD-3', 'ORD-4']);
  assert.deepEqual(found({ assignee: [''] }), ['ORD-1', 'ORD-2', 'ORD-8', 'ORD-9']);
  assert.deepEqual(found({ priority: [''] }), ['ORD-1', 'ORD-5', 'ORD-6', 'ORD-7', 'ORD-8', 'ORD-9']);
  assert.deepEqual(found({ label: ['UI'] }), ['ORD-2', 'ORD-3'], 'labels match whatever their case');
  assert.deepEqual(found({ label: ['backend', ''] }), ['ORD-1', 'ORD-3', 'ORD-4', 'ORD-5', 'ORD-6', 'ORD-7', 'ORD-8', 'ORD-9']);
  assert.deepEqual(found({ cycle: ['cy-2'] }), ['ORD-3', 'ORD-4']);
  assert.deepEqual(found({ cycle: [''], milestone: ['ms-2'] }), ['ORD-6']);
  assert.deepEqual(found({ creator: ['Alex'] }), ['ORD-2', 'ORD-3', 'ORD-6', 'ORD-8']);
  assert.deepEqual(found({ element: ['pay', 'shop'] }), ['ORD-3', 'ORD-7']);
  assert.deepEqual(found({ element: [''] }), ['ORD-1', 'ORD-2', 'ORD-5', 'ORD-6', 'ORD-8', 'ORD-9']);
  assert.deepEqual(found({ due: ['overdue'] }), ['ORD-3']);
  assert.deepEqual(found({ due: ['week'] }), ['ORD-3', 'ORD-4']);
  assert.deepEqual(found({ due: ['none'] }).length, tasks.length - 2);
  assert.deepEqual(found({ status: ['done', 'canceled'] }), ['ORD-7', 'ORD-8']);
  // The quick filters of the old board: waiting for me (a result to review), mine, agents and unassigned (open work).
  assert.deepEqual(found({ quick: ['waiting'] }), ['ORD-6']);
  assert.deepEqual(found({ quick: ['mine', 'unassigned'] }), ['ORD-1', 'ORD-2', 'ORD-3', 'ORD-9']);
  assert.deepEqual(found({ quick: ['agents'] }), ['ORD-4', 'ORD-5', 'ORD-6']);
  // The tab and the filters combine too, and so does the text search.
  assert.deepEqual(found({ assignee: ['Codex'] }, 'active'), ['ORD-4', 'ORD-5', 'ORD-6']);
  assert.deepEqual(found({}, 'all', { query: 'retry' }), ['ORD-3']);
  assert.deepEqual(found({}, 'all', { query: 'ord-5' }), ['ORD-5']);
  assert.deepEqual(found({ assignee: ['Codex'] }, 'all', { query: 'ui' }), []);
  assert.deepEqual(FILTER_KEYS, ['status', 'assignee', 'assigneeType', 'prerequisites', 'priority', 'label', 'cycle', 'milestone', 'creator', 'element', 'due', 'quick']);
});

test('a filter is toggled value by value, and its last value removes it', () => {
  let filters = toggleFilter({}, 'status', 'todo');
  assert.deepEqual(filters, { status: ['todo'] });
  filters = toggleFilter(filters, 'status', 'review');
  assert.deepEqual(filters, { status: ['todo', 'review'] });
  filters = toggleFilter(filters, 'status', 'todo');
  assert.deepEqual(filters, { status: ['review'] });
  assert.deepEqual(toggleFilter(filters, 'status', 'review'), {});
});

test('the values a filter offers, and their names', () => {
  const values = (key) => filterOptions(key, tasks, ctx).map((item) => item.id);
  assert.deepEqual(values('status'), [...STATUSES, 'later']);
  // "None" first; active members only (no revoked or internal one), the viewer first, and owners the list holds.
  assert.deepEqual(values('assignee'), ['', 'Alex', 'Bea', 'Codex']);
  assert.deepEqual(values('priority'), ['', 'urgent', 'high', 'medium', 'low']);
  assert.deepEqual(values('label'), ['', 'Backend', 'ui']);
  assert.deepEqual(values('cycle'), ['', 'cy-2', 'cy-1']);
  assert.deepEqual(values('milestone'), ['', 'ms-1', 'ms-2']);
  assert.deepEqual(values('creator'), ['Alex', 'Bea', 'Codex']);
  assert.deepEqual(values('element'), ['', 'ops', 'pay', 'shop']);
  assert.deepEqual(values('due'), ['overdue', 'week', 'none']);
  assert.deepEqual(values('quick'), ['waiting', 'mine', 'agents', 'unassigned']);
  assert.equal(valueName('cycle', 'cy-2', { ...ctx, tasks }), 'Iteration 2 · Payments');
  assert.equal(valueName('assignee', '', { ...ctx, tasks }), 'No assignee');
  assert.equal(valueName('status', 'review', { ...ctx, tasks }), 'To review');
  assert.equal(valueName('cycle', 'cy-gone', { ...ctx, tasks }), 'cy-gone', 'a value that is gone keeps its word');
  assert.equal(valueName('element', 'pay', { ...ctx, tasks }), 'Payment');
});

// A task pins to an element of the System by its address (u-srv) or as unit:u-srv, the way "Pin a task" in the
// System does: both name the same element, so the element filter offers it once, by its name, and finds both tasks,
// also for a view saved with the unit: value.
test('a plain pin and a unit: pin of one element are one value of the element filter', () => {
  const system = new Map([['u-srv', { id: 'u-srv', label: 'Server' }]]);
  const pinned = [
    { id: 'A-1', label: 'Plain pin', status: 'todo', anchors: ['u-srv'] },
    { id: 'A-2', label: 'Unit pin', status: 'todo', anchors: ['unit:u-srv'] },
    { id: 'A-3', label: 'No pin', status: 'todo' },
  ];
  const context = { ...ctx, elements: system };
  assert.deepEqual(filterOptions('element', pinned, context), [
    { id: '', label: 'Not on the map' },
    { id: 'u-srv', label: 'Server' },
  ]);
  assert.equal(valueName('element', 'unit:u-srv', { ...context, tasks: pinned }), 'Server');
  const found = (values) => ids(filterTasks(pinned, state({ tab: 'all', filters: { element: values } }), context));
  assert.deepEqual(found(['u-srv']), ['A-1', 'A-2']);
  assert.deepEqual(found(['unit:u-srv']), ['A-1', 'A-2'], 'a view saved with the unit: value keeps working');
});

test('a saved view decodes to the state it was encoded from', () => {
  const x = {
    tab: 'all',
    layout: 'board',
    group: 'cycle',
    order: 'due',
    filters: { status: ['todo', 'review'], assignee: ['Codex', ''], due: ['overdue'], quick: ['mine'] },
    display: { subtasks: false, empty: true, show: ['id', 'assignee', 'element', 'updated'] },
  };
  assert.deepEqual(decodeView(encodeView(x)), x);
  // A saved view is a tab of its own: its id.
  assert.deepEqual(decodeView({ id: 'v-1234abcd', name: 'Mine', ...encodeView(x) }), { ...x, tab: 'v-1234abcd' });
  const defaults = defaultState();
  assert.deepEqual(decodeView(encodeView({ ...defaults, tab: 'all' })), { ...defaults, tab: 'all' });
  // What the server keeps: flat objects of texts, numbers, booleans and lists of texts, at most 4 KiB each.
  const saved = encodeView(x);
  assert.deepEqual(Object.keys(saved).sort(), ['display', 'filters', 'group', 'layout', 'order']);
  for (const object of [saved.filters, saved.display]) {
    assert.ok(JSON.stringify(object).length <= 4096);
    for (const value of Object.values(object)) {
      const flat = ['string', 'number', 'boolean'].includes(typeof value) ||
        (Array.isArray(value) && value.every((item) => typeof item === 'string'));
      assert.ok(flat, JSON.stringify(value));
    }
  }
});

test('a saved view of an older or newer version opens: unknown keys are dropped and malformed ones fall back to defaults', () => {
  const defaults = { ...defaultState(), tab: 'all' };
  for (const saved of [null, undefined, 42, 'view', [], {}, { id: 7 }]) assert.deepEqual(decodeView(saved), defaults, JSON.stringify(saved));
  const odd = decodeView({
    id: 'v-00000001',
    name: 'Odd',
    layout: 'timeline',
    group: 42,
    order: ['due'],
    filters: { status: 'todo', assignee: ['Alex', 7, null, 'Alex'], colour: ['red'], label: { x: 1 } },
    display: { subtasks: 'yes', empty: true, show: ['id', 'sparkle', 'due'], density: 'high' },
    future: { anything: true },
  });
  assert.deepEqual(odd, {
    tab: 'v-00000001',
    layout: defaults.layout,
    group: defaults.group,
    order: defaults.order,
    filters: { status: ['todo'], assignee: ['Alex'] },
    display: { subtasks: defaults.display.subtasks, empty: true, show: ['id', 'due'] },
  });
  // A view missing its display keeps the default properties.
  assert.deepEqual(decodeView({ id: 'v-1', layout: 'list' }).display.show, DEFAULT_PROPERTIES);
  assert.deepEqual(PROPERTIES, ['id', 'status', 'assignee', 'priority', 'labels', 'due', 'estimate', 'cycle', 'milestone', 'element', 'updated']);
  // The state the browser remembers is read the same tolerant way.
  assert.deepEqual(readState('[object Object]'), defaultState());
  assert.equal(readState({ tab: 'backlog', layout: 'board' }).tab, 'backlog');
  assert.equal(readState({ tab: '' }).tab, 'active');
});

test('the defaults: the Active tab, a list grouped by status in the queue order, sub-tasks nested', () => {
  assert.deepEqual(defaultState(), {
    tab: 'active',
    layout: 'list',
    group: 'status',
    order: 'rank',
    filters: {},
    display: { subtasks: true, empty: false, show: DEFAULT_PROPERTIES },
  });
  assert.notEqual(defaultState().display.show, defaultState().display.show, 'each state has its own list');
});

test('saving from a tab keeps what the tab showed: its statuses become a status filter', () => {
  assert.deepEqual(viewOfTab(state({ tab: 'active' })).filters, { status: ['todo', 'in_progress', 'blocked', 'review'] });
  assert.equal(viewOfTab(state({ tab: 'active' })).tab, 'all');
  assert.deepEqual(viewOfTab(state({ tab: 'active', filters: { status: ['todo', 'done'] } })).filters, { status: ['todo'] });
  assert.deepEqual(viewOfTab(state({ tab: 'backlog', filters: { assignee: ['Alex'] } })).filters,
    { assignee: ['Alex'], status: ['backlog'] });
  assert.deepEqual(viewOfTab(state({ tab: 'all', filters: { quick: ['mine'] } })).filters, { quick: ['mine'] });
  assert.ok(sameSettings(state({ tab: 'all' }), decodeView(encodeView(state({ tab: 'all' })))));
  assert.equal(sameSettings(state(), state({ order: 'due' })), false);
});

test('sub-tasks nest one level under their parent when both are in the group', () => {
  const family = [
    { id: 'p', label: 'Parent', status: 'todo', rank: 1 },
    { id: 'x', label: 'Other', status: 'todo', rank: 2 },
    { id: 'c1', label: 'Child one', status: 'todo', parent: 'p', rank: 3 },
    { id: 'g', label: 'Grandchild', status: 'todo', parent: 'c1', rank: 4 },
    { id: 'c2', label: 'Child two', status: 'in_progress', parent: 'p', owner: 'Codex', rank: 5 },
    { id: 'o', label: 'Orphan', status: 'todo', parent: 'gone', rank: 6 },
    { id: 'a', label: 'Loop A', status: 'todo', parent: 'b', rank: 7 },
    { id: 'b', label: 'Loop B', status: 'todo', parent: 'a', rank: 8 },
  ];
  const todo = groups({ tab: 'active' }, family).find((group) => group.key === 'todo');
  assert.deepEqual(ids(todo.tasks), ['p', 'c1', 'g', 'x', 'o', 'a', 'b']);
  assert.deepEqual([...todo.nested].sort(), ['b', 'c1', 'g']);
  // A sub-task whose parent sits in another group stays in its own group, unnested.
  const progress = groups({ tab: 'active' }, family).find((group) => group.key === 'in_progress');
  assert.deepEqual(ids(progress.tasks), ['c2']);
  assert.equal(progress.nested.size, 0);
  // With the switch off every task is a row of its own, in the order of the group.
  const flat = groups({ tab: 'active', display: { ...defaultState().display, subtasks: false } }, family).find((group) => group.key === 'todo');
  assert.deepEqual(ids(flat.tasks), ['p', 'x', 'c1', 'g', 'o', 'a', 'b']);
  assert.equal(flat.nested.size, 0);
});

test('empty groups show on request, limited to what the tab and the filters allow', () => {
  const quiet = groups({ tab: 'active' }, [{ id: 'a', status: 'todo' }]);
  assert.deepEqual(keys(quiet), ['todo']);
  const display = { ...defaultState().display, empty: true };
  assert.deepEqual(keys(groups({ tab: 'active', display }, [{ id: 'a', status: 'todo' }])), ['review', 'in_progress', 'blocked', 'todo']);
  assert.deepEqual(keys(groups({ tab: 'all', display, filters: { status: ['done', 'todo'] } }, [])), ['todo', 'done']);
  assert.deepEqual(keys(groups({ tab: 'all', group: 'assignee', display }, [])), ['Alex', 'Bea', 'Codex', '']);
  assert.deepEqual(keys(groups({ tab: 'all', group: 'cycle', display }, [])), ['cy-2', 'cy-1', '']);
  assert.deepEqual(keys(groups({ tab: 'all', group: 'none', display }, [])), ['all']);
  assert.deepEqual(keys(groups({ tab: 'all', group: 'none' }, [])), [], 'no rows, no group');
});

test('the board: columns of the tab, and rows of the grouping', () => {
  const lanes = (change, list = tasks) => boardLanes(list, state({ layout: 'board', ...change }), ctx);
  assert.deepEqual(lanes({ tab: 'active' }).columns, ['todo', 'in_progress', 'blocked', 'review']);
  assert.deepEqual(lanes({ tab: 'backlog' }).columns, ['backlog']);
  assert.deepEqual(lanes({ tab: 'all' }).columns, [...STATUSES, 'later']);
  // On All the five columns of the work always show; triage, backlog and canceled while the project has them.
  assert.deepEqual(lanes({ tab: 'all' }, [{ id: 'a', status: 'todo' }]).columns, ['todo', 'in_progress', 'blocked', 'review', 'done']);
  assert.deepEqual(lanes({ tab: 'all', filters: { status: ['canceled', 'todo'] } }, [{ id: 'a', status: 'todo' }]).columns, ['todo', 'canceled']);
  const plain = lanes({ tab: 'all' });
  assert.equal(plain.lanes.length, 1);
  assert.deepEqual(ids(plain.lanes[0].cells.todo), ['ORD-3']);
  assert.deepEqual(ids(plain.lanes[0].cells.later), ['ORD-9'], 'a status the app does not know keeps its column');
  const byAssignee = lanes({ tab: 'active', group: 'assignee' });
  assert.deepEqual(byAssignee.lanes.map((lane) => lane.key), ['Alex', 'Codex']);
  assert.deepEqual(ids(byAssignee.lanes[1].cells.in_progress), ['ORD-4']);
  assert.deepEqual(byAssignee.lanes[1].total, 3);
});

test('the address starts the page with filters of its own, which override the remembered ones for the visit', () => {
  const remembered = state({ tab: 'active', layout: 'board', filters: { quick: ['mine'] } });
  assert.equal(startState({}, remembered, []), null);
  assert.equal(startState({ unknown: 'x', view: 'v-gone' }, remembered, []), null);
  const cycle = startState({ cycle: 'cy-2' }, remembered, []);
  assert.deepEqual(cycle, { ...remembered, tab: 'all', filters: { cycle: ['cy-2'] } });
  assert.deepEqual(startState({ status: 'todo, review', assignee: 'Codex' }, remembered, []).filters,
    { status: ['todo', 'review'], assignee: ['Codex'] });
  assert.deepEqual(startState({ milestone: 'ms-1' }, remembered, []).filters, { milestone: ['ms-1'] });
  const views = [{ id: 'v-1', name: 'Mine', layout: 'list', group: 'priority', filters: { quick: ['mine'] } }];
  const view = startState({ view: 'v-1' }, remembered, views);
  assert.equal(view.tab, 'v-1');
  assert.equal(view.group, 'priority');
  assert.deepEqual(startState({ view: 'v-1', cycle: 'cy-1' }, remembered, views).filters, { quick: ['mine'], cycle: ['cy-1'] });
  assert.deepEqual(remembered.filters, { quick: ['mine'] }, 'the remembered state is left as it was');
});

test('a view the old board kept in this browser becomes a state to save', () => {
  assert.deepEqual(legacyView({ name: 'Late UI', query: 'x', owner: '-', priority: 'high', label: 'ui', quick: 'overdue', groupBy: 'owner', view: 'board' }), {
    ...defaultState(),
    tab: 'all',
    layout: 'board',
    group: 'assignee',
    filters: { assignee: [''], priority: ['high'], label: ['ui'], due: ['overdue'] },
  });
  assert.deepEqual(legacyView({ name: 'Mine', quick: 'mine', view: 'list', groupBy: '' }).filters, { quick: ['mine'] });
  assert.equal(legacyView({ name: 'Rows', groupBy: 'area' }).group, 'area');
  assert.equal(legacyView({ name: 'Odd', groupBy: 'colour', view: 7 }).group, 'status');
  assert.deepEqual(legacyView(null), { ...defaultState(), tab: 'all', layout: 'board' });
});

test('a card dropped into a lane takes its value, and a new task the value of a filter with one', () => {
  assert.deepEqual(laneValues({ owner: 'Alex' }, 'assignee', 'Codex'), { owner: 'Codex' });
  assert.equal(laneValues({ owner: 'Codex' }, 'assignee', 'Codex'), null, 'the same lane changes nothing');
  assert.deepEqual(laneValues({ owner: 'Codex' }, 'assignee', ''), { owner: null });
  assert.deepEqual(laneValues({}, 'priority', 'high'), { priority: 'high' });
  assert.deepEqual(laneValues({ cycle: 'cy-1' }, 'cycle', ''), { cycle: null });
  assert.deepEqual(laneValues({}, 'milestone', 'ms-1'), { milestone: 'ms-1' });
  // A lane of a map area or of a label only groups: a card cannot change those by moving.
  for (const group of ['status', 'area', 'label', 'none']) assert.equal(laneValues({}, group, 'x'), null, group);
  assert.deepEqual(createValues({ assignee: ['Codex'], priority: ['high', 'low'], cycle: ['cy-2'], milestone: [''], label: ['ui'] }),
    { owner: 'Codex', cycle: 'cy-2', labels: ['ui'] });
  assert.deepEqual(createValues({}), {});
});

test('a completed iteration takes no task: a filter on it gives a new task none, and its lane only groups', () => {
  const CLOSED = { at: '2026-12-01T10:00:00Z', by: 'Owner', auto: false };
  // Iteration 1 is completed, iteration 2 is open.
  const closing = { ...project, cycles: [{ ...project.cycles[0], closed: CLOSED }, project.cycles[1]] };
  assert.deepEqual(createValues({ assignee: ['Codex'], cycle: ['cy-1'], label: ['ui'] }, closing), { owner: 'Codex', labels: ['ui'] });
  assert.deepEqual(createValues({ cycle: ['cy-2'] }, closing), { cycle: 'cy-2' });
  // An iteration the project does not list (or no project at all) cannot be told completed: it stays, as before.
  assert.deepEqual(createValues({ cycle: ['cy-9'] }, closing), { cycle: 'cy-9' });
  assert.deepEqual(createValues({ cycle: ['cy-1'] }), { cycle: 'cy-1' });

  // A card dropped into the lane of a completed iteration keeps its own iteration, or none; out of one it changes.
  assert.equal(laneValues({ cycle: 'cy-2' }, 'cycle', 'cy-1', closing), null);
  assert.equal(laneValues({}, 'cycle', 'cy-1', closing), null);
  assert.equal(laneValues({ cycle: 'cy-1' }, 'cycle', 'cy-1', closing), null, 'the same lane changes nothing');
  assert.deepEqual(laneValues({ cycle: 'cy-1' }, 'cycle', 'cy-2', closing), { cycle: 'cy-2' });
  assert.deepEqual(laneValues({ cycle: 'cy-1' }, 'cycle', '', closing), { cycle: null });
  assert.deepEqual(laneValues({}, 'cycle', 'cy-1'), { cycle: 'cy-1' }, 'without the project every lane gives its value');
  assert.deepEqual(laneValues({}, 'milestone', 'cy-1', closing), { milestone: 'cy-1' }, 'only an iteration is completed');

  // Its group still shows the tasks that carry it, in its place among the others, on the board and in the list.
  const carried = [
    { id: 'ORD-20', label: 'Shipped', status: 'done', cycle: 'cy-1', accepted_at: '2026-11-13T10:00:00Z' },
    { id: 'ORD-21', label: 'Next', status: 'todo', cycle: 'cy-2' },
  ];
  const lanes = boardLanes(carried, state({ tab: 'all', layout: 'board', group: 'cycle' }), { ...ctx, project: closing }).lanes;
  assert.deepEqual(lanes.map((lane) => [lane.key, lane.title, lane.total]), [['cy-2', 'Iteration 2 · Payments', 1], ['cy-1', 'Iteration 1', 1]]);
  assert.deepEqual(ids(lanes[1].cells.done), ['ORD-20']);
  assert.deepEqual(keys(groups({ tab: 'all', group: 'cycle' }, carried, { project: closing })), ['cy-2', 'cy-1']);
});

test('the statuses a task can be moved to from its menu: the moves the server allows, and where it is', () => {
  assert.deepEqual(statusChoices({ id: 'a', status: 'review', owner: 'Codex' }, []), ['in_progress', 'review', 'done']);
  assert.deepEqual(statusChoices({ id: 'a', status: 'todo' }, []), ['triage', 'backlog', 'todo', 'blocked', 'canceled']);
  assert.deepEqual(statusChoices({ id: 'a', status: 'todo', owner: 'Codex' }, []),
    ['triage', 'backlog', 'todo', 'in_progress', 'blocked', 'canceled']);
  assert.deepEqual(statusChoices({ id: 'a', status: 'done' }, []), ['triage', 'backlog', 'todo', 'blocked', 'done']);
  assert.deepEqual(statusChoices({ id: 'a', status: 'later' }, []), ['triage', 'backlog', 'todo', 'blocked', 'canceled', 'later']);
});

// The brief asks for well under 50 ms on a desktop; the test allows several times that, so a loaded runner does not
// fail it, and still catches work that grows out of hand (a sort inside a loop over 5,000 tasks takes seconds).
const CEILING = 250;

test('5,000 tasks group within a generous ceiling over the 50 ms of the brief', () => {
  const many = Array.from({ length: 5000 }, (_, i) => ({
    id: 'ORD-' + (i + 1),
    label: 'Task number ' + i,
    status: STATUSES[i % STATUSES.length],
    owner: ['Alex', 'Codex', 'Bea', null][i % 4],
    priority: ['urgent', 'high', 'medium', 'low', null][i % 5],
    labels: i % 3 ? ['ui', 'Backend'].slice(0, i % 2 + 1) : [],
    parent: i % 7 === 0 && i > 0 ? 'ORD-' + i : undefined,
    cycle: i % 2 ? 'cy-2' : undefined,
    due: i % 6 ? '2026-12-' + String((i % 28) + 1).padStart(2, '0') : undefined,
    rank: 5000 - i,
    updated_at: '2026-11-' + String((i % 28) + 1).padStart(2, '0') + 'T10:00:00Z',
  }));
  const run = (change) => applyView(many, state({ tab: 'all', ...change }), ctx);
  run({});
  for (const change of [{}, { group: 'assignee', order: 'priority' }, { group: 'label', order: 'due' }, { filters: { quick: ['agents'] } }]) {
    const started = performance.now();
    const result = run(change);
    const took = performance.now() - started;
    assert.ok(result.length > 0);
    assert.ok(took < CEILING, JSON.stringify(change) + ' took ' + took.toFixed(1) + ' ms');
  }
  const started = performance.now();
  boardLanes(many, state({ tab: 'all', layout: 'board', group: 'priority' }), ctx);
  const took = performance.now() - started;
  assert.ok(took < CEILING, 'the board took ' + took.toFixed(1) + ' ms');
});

test('a filter of the address whose chip was removed leaves the address, so a reload does not bring it back', () => {
  const search = '?project=p1&page=board&status=done,canceled&assignee=Alex&view=v-1';
  assert.equal(addressWithout(search, { assignee: ['Alex'] }), 'project=p1&page=board&assignee=Alex&view=v-1');
  assert.equal(addressWithout(search, {}), 'project=p1&page=board&view=v-1');
  // A filter still in force stays as the address gave it; nothing to change gives null.
  assert.equal(addressWithout(search, { status: ['done'], assignee: ['Alex'] }), null);
  assert.equal(addressWithout('?project=p1&page=board', {}), null);
  // A filter the address did not give is no business of the address.
  assert.equal(addressWithout('?project=p1', { label: ['ui'] }), null);
});
