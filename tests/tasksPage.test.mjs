import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { tn } from '../src/i18n.mjs';
import { bulkOutcome, plannedEdits, withVersion } from '../src/tasks/taskChanges.mjs';
import { bundle, quiet } from './render.mjs';

// The Tasks page (src/TaskBoard.jsx) rendered to HTML on the server side of React: the tabs, the list and the board,
// saved views, filters from the address, the empty states and the views the old board kept in the browser. The
// state the browser remembers is read from a storage of the test's own.
const load = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import TaskBoard from './src/TaskBoard.jsx';
export { React, renderToStaticMarkup, TaskBoard };
`);

const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
];
const tasks = [
  { id: 'ORD-1', label: 'Idea', status: 'triage', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-2', label: 'Later', status: 'backlog', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-3', label: 'Retry the payment', status: 'todo', owner: 'Alex', priority: 'high', labels: ['ui'], updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-4', label: 'Authorize', status: 'in_progress', owner: 'Codex', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-5', label: 'Stuck', status: 'blocked', owner: 'Codex', parent: 'ORD-4', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-6', label: 'Check', status: 'review', owner: 'Codex', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-7', label: 'Cart', status: 'done', accepted_at: '2026-12-01T10:00:00Z', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-8', label: 'Dropped', status: 'canceled', canceled_at: '2026-12-01T10:00:00Z', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-9', label: 'From the future', status: 'later', updated_at: '2026-12-01T10:00:00Z' },
];
const views = [{ id: 'v-1234abcd', name: 'Agents at work', layout: 'list', group: 'assignee', filters: { quick: ['agents'] } }];
const project = { id: 'p1', name: 'Shop', revision: 1, nodes: [], edges: [], tasks, history: [], questions: [], board: {}, views };

// A storage of the browser's kind, with what the test puts in it.
function storage(values = {}) {
  const map = new Map(Object.entries(values).map(([key, value]) => [key, JSON.stringify(value)]));
  return { getItem: (key) => (map.has(key) ? map.get(key) : null), setItem: (key, value) => map.set(key, String(value)) };
}

let parts;
async function render(props = {}, stored = {}) {
  parts ??= await load();
  const { React, renderToStaticMarkup, TaskBoard } = parts;
  const printed = [];
  const { warn, error } = console;
  console.warn = (...args) => printed.push(args.join(' '));
  console.error = (...args) => printed.push(args.join(' '));
  globalThis.localStorage = storage(stored);
  try {
    const noop = () => {};
    const html = quiet(() => renderToStaticMarkup(React.createElement(TaskBoard, {
      tasks, project, members, me: 'Alex', pid: 'p1', busy: false, onOpen: noop, request: noop, requestAll: noop,
      teamRequest: noop, params: {}, ...props,
    })));
    assert.deepEqual(printed, [], 'nothing printed while rendering');
    return html;
  } finally {
    console.warn = warn;
    console.error = error;
    delete globalThis.localStorage;
  }
}

const rows = (html) => [...html.matchAll(/data-task-id="([^"]+)"/g)].map(([, id]) => id);
const tabs = (html) => [...html.matchAll(/<button[^>]*role="tab"[^>]*aria-selected="(true|false)"[^>]*>(.*?)<\/button>/g)]
  .map(([, selected, label]) => [label.replace(/<[^>]+>/g, ''), selected === 'true']);
const groups = (html) => [...html.matchAll(/data-group="([^"]*)"/g)].map(([, key]) => key);
const columns = (html) => [...html.matchAll(/<section class="board-column ([a-z_]+)[^"]*" aria-label="([^"]*)"/g)]
  .map(([, status, name]) => [status, name]);

test('the page opens on the Active tab as a list grouped by status, the result to review first', async () => {
  const html = await render();
  assert.deepEqual(tabs(html), [['Active', true], ['Backlog', false], ['All', false], ['Team work', false], ['Dependencies', false], ['Agents at work', false]]);
  assert.deepEqual(groups(html), ['review', 'in_progress', 'blocked', 'todo']);
  assert.deepEqual(rows(html), ['ORD-6', 'ORD-4', 'ORD-5', 'ORD-3']);
  assert.match(html, /role="grid"/);
  // To do is a status a task can be added in: its group has a button for it.
  assert.match(html, /aria-label="Add a task to To do"/);
  assert.doesNotMatch(html, /aria-label="Add a task to In progress"/);
});

test('All shows every status, a status the app does not know after Canceled, the closed groups folded', async () => {
  const html = await render({}, { 'tasks.view.p1': { tab: 'all' } });
  assert.deepEqual(groups(html), ['review', 'in_progress', 'blocked', 'todo', 'backlog', 'triage', 'done', 'canceled', 'later']);
  const shown = rows(html);
  for (const id of ['ORD-1', 'ORD-2', 'ORD-3', 'ORD-4', 'ORD-5', 'ORD-6', 'ORD-9']) assert.ok(shown.includes(id), id);
  assert.ok(!shown.includes('ORD-7') && !shown.includes('ORD-8'), 'Done and Canceled start folded');
  assert.match(html, /aria-expanded="false"[^>]*>(?:(?!<\/button>).)*Done/s);
});

test('the board has a column for each status of the tab and a card for each task', async () => {
  const html = await render({}, { 'tasks.view.p1': { tab: 'all', layout: 'board' } });
  assert.deepEqual(columns(html), [
    ['triage', 'Triage'], ['backlog', 'Backlog'], ['todo', 'To do'], ['in_progress', 'In progress'], ['blocked', 'Blocked'],
    ['review', 'To review'], ['done', 'Done'], ['canceled', 'Canceled'], ['later', 'later'],
  ]);
  for (const task of tasks) assert.ok(html.includes('data-id="' + task.id + '"'), task.id + ' is on the board');
  const active = await render({}, { 'tasks.view.p1': { tab: 'active', layout: 'board' } });
  assert.deepEqual(columns(active).map(([status]) => status), ['todo', 'in_progress', 'blocked', 'review']);
});

test('a saved view is a tab of its own, opened by the address too', async () => {
  const html = await render({ params: { view: 'v-1234abcd' } });
  assert.deepEqual(tabs(html).find(([, selected]) => selected), ['Agents at work', true]);
  assert.deepEqual(groups(html), ['Codex']);
  assert.deepEqual(rows(html), ['ORD-4', 'ORD-5', 'ORD-6']);
});

test('Team work and Dependencies open as tabs inside Tasks from ?tab=team and ?tab=deps', async () => {
  const teamHtml = await render({ params: { tab: 'team' } });
  assert.deepEqual(tabs(teamHtml).find(([, selected]) => selected), ['Team work', true]);
  assert.match(teamHtml, /workboard/);
  const depsHtml = await render({ params: { tab: 'deps' } });
  assert.deepEqual(tabs(depsHtml).find(([, selected]) => selected), ['Dependencies', true]);
  assert.match(depsHtml, /tv-subview/);
});

test('filters from the address show as chips that can be removed, over the remembered ones', async () => {
  const html = await render({ params: { assignee: 'Codex', status: 'review' } }, { 'tasks.view.p1': { tab: 'active', filters: { quick: ['mine'] } } });
  assert.deepEqual(rows(html), ['ORD-6']);
  assert.match(html, /class="pg-chip[^"]*"/);
  assert.match(html, /aria-label="Remove Assignee: Codex"/);
  assert.match(html, /aria-label="Remove Status: To review"/);
  assert.doesNotMatch(html, /Remove Quick filters/);
  assert.match(html, />Clear</);
});

test('a project without tasks says what a task is; a view without matches offers to clear the filters', async () => {
  const empty = await render({ tasks: [], project: { ...project, tasks: [] } });
  assert.match(empty, /class="pg-empty"/);
  assert.match(empty, /No tasks yet/);
  assert.match(empty, />New task</);
  const none = await render({ params: { assignee: 'Nobody' } });
  assert.match(none, /class="pg-empty"/);
  assert.match(none, />Clear filters</);
  assert.deepEqual(rows(none), []);
});

test('the display options hide properties and nest sub-tasks under their parent', async () => {
  const html = await render({}, { 'tasks.view.p1': { tab: 'all', display: { subtasks: true, show: ['assignee'] } } });
  assert.match(html, /class="tv-list[^"]*tv-hide-id/);
  assert.match(html, /tv-hide-priority/);
  // ORD-5 is in Blocked and its parent ORD-4 in In progress: not nested. Grouped by assignee they meet.
  const byOwner = await render({}, { 'tasks.view.p1': { tab: 'all', group: 'assignee' } });
  assert.match(byOwner, /data-task-id="ORD-5"[^>]*style="--tk-depth:1"/);
});

test('the views the old board kept in this browser are offered to the project once', async () => {
  const html = await render({}, { 'board.views': [{ name: 'Mine', quick: 'mine', view: 'list' }] });
  assert.match(html, /Save to the project/);
  assert.match(html, /Discard/);
  const none = await render({}, { 'board.views': [] });
  assert.doesNotMatch(none, /Save to the project/);
  // A project that keeps all the views it can: the old views wait, and saving them is off until there is room.
  const full = Array.from({ length: 50 }, (_, i) => ({ id: 'v-' + String(i).padStart(8, '0'), name: 'View ' + i }));
  const waiting = await render({ project: { ...project, views: full } }, { 'board.views': [{ name: 'Mine', quick: 'mine' }] });
  assert.match(waiting, /<button[^>]*disabled=""[^>]*>Save to the project<\/button>/);
  assert.match(waiting, /title="A project keeps at most 50 views\."/);
});

test('a filter that asks for Done or Canceled opens what it asks for, in the list and on the board', async () => {
  const html = await render({ params: { status: 'done,canceled' } });
  assert.deepEqual(groups(html), ['done', 'canceled']);
  assert.deepEqual(rows(html), ['ORD-7', 'ORD-8']);
  // The board folds Done past 30 cards, unless the filters ask for Done.
  const many = Array.from({ length: 31 }, (_, i) => ({ id: 'D-' + i, label: 'Done ' + i, status: 'done', accepted_at: '2026-12-01T10:00:00Z' }));
  const props = { tasks: many, project: { ...project, tasks: many } };
  const folded = await render(props, { 'tasks.view.p1': { tab: 'all', layout: 'board' } });
  assert.doesNotMatch(folded, /data-id="D-0"/);
  const asked = await render({ ...props, params: { status: 'done' } }, { 'tasks.view.p1': { layout: 'board' } });
  assert.match(asked, /data-id="D-0"/);
});

test('a long iteration, milestone or map element of a card ends with an ellipsis and keeps its whole text in a title', async () => {
  const long = { id: 'ORD-20', label: 'Harden', status: 'todo', cycle: 'cy-1', milestone: 'ms-1', anchors: ['n1'], updated_at: '2026-12-01T10:00:00Z' };
  const html = await render({
    tasks: [long],
    project: {
      ...project,
      tasks: [long],
      nodes: [{ id: 'n1', label: 'Payment gateway of the shop' }],
      cycles: [{ id: 'cy-1', number: 2, name: 'Payments hardening' }],
      milestones: [{ id: 'ms-1', name: 'Launch of the new checkout' }],
    },
  }, { 'tasks.view.p1': { layout: 'board', display: { show: ['id', 'cycle', 'milestone', 'element'] } } });
  assert.match(html, /<span class="tk-chip" title="Iteration 2 · Payments hardening">.*?<span class="tv-chip-text">Iteration 2 · Payments hardening<\/span>/);
  assert.match(html, /<span class="tk-chip" title="Launch of the new checkout">.*?<span class="tv-chip-text">Launch of the new checkout<\/span>/);
  assert.match(html, /title="Pinned to the System element: Payment gateway of the shop">.*?<span class="tv-chip-text">Payment gateway of the shop<\/span>/);
});

test('a task in To do waits for its unfinished prerequisites only: a canceled one is finished, a gone one is not', async () => {
  const at = '2026-12-01T10:00:00Z';
  const list = [
    { id: 'ORD-30', label: 'Dropped', status: 'canceled', canceled_at: at, updated_at: at },
    { id: 'ORD-31', label: 'Free to start', status: 'todo', depends: ['ORD-30'], updated_at: at },
    { id: 'ORD-32', label: 'Waits', status: 'todo', depends: ['ORD-30', 'ORD-99'], updated_at: at },
  ];
  const html = await render({ tasks: list, project: { ...project, tasks: list } });
  const chips = [...html.matchAll(/<span class="board-chip wait" title="([^"]*)">/g)].map(([, title]) => title);
  assert.deepEqual(chips, ['Waits for: ORD-99']);
  assert.match(html, /waits for 1/);
});

test('the same iteration has the same name in a row of the list and on a card of the board', async () => {
  const task = { id: 'ORD-40', label: 'Plan', status: 'todo', cycle: 'cy-4', updated_at: '2026-12-01T10:00:00Z' };
  const props = { tasks: [task], project: { ...project, tasks: [task], cycles: [{ id: 'cy-4', number: 4, name: 'Launch' }] } };
  const shown = { display: { show: ['id', 'cycle'] } };
  const list = await render(props, { 'tasks.view.p1': { layout: 'list', ...shown } });
  const board = await render(props, { 'tasks.view.p1': { layout: 'board', ...shown } });
  for (const html of [list, board]) assert.ok(html.replace(/<[^>]+>/g, ' ').includes('Iteration 4 · Launch'));
});

test('a completed iteration keeps its tasks on the page, but no new task and no dropped card goes into it', async () => {
  const closed = { at: '2026-12-01T10:00:00Z', by: 'Owner', auto: false };
  const list = [
    { id: 'ORD-60', label: 'Shipped', status: 'done', cycle: 'cy-1', accepted_at: '2026-11-27T10:00:00Z', updated_at: '2026-11-27T10:00:00Z' },
    { id: 'ORD-61', label: 'Next', status: 'todo', cycle: 'cy-2', updated_at: '2026-12-01T10:00:00Z' },
  ];
  const cycles = [
    { id: 'cy-1', number: 1, start: '2026-11-16', end: '2026-11-29', closed },
    { id: 'cy-2', number: 2, name: 'Payments', start: '2026-11-30', end: '2026-12-13' },
  ];
  const props = { tasks: list, project: { ...project, tasks: list, cycles } };
  // Grouped by iteration, the completed one shows the task that carries it, in the list and in a lane of the board.
  // A group or a lane of an iteration has no button for a new task: only a status does.
  const inList = await render(props, { 'tasks.view.p1': { tab: 'all', layout: 'list', group: 'cycle' } });
  assert.deepEqual(groups(inList), ['cy-2', 'cy-1']);
  assert.deepEqual(rows(inList), ['ORD-61', 'ORD-60']);
  assert.doesNotMatch(inList, /tv-group-add/);
  const onBoard = await render(props, { 'tasks.view.p1': { tab: 'all', layout: 'board', group: 'cycle' } });
  const lanes = [...onBoard.matchAll(/<div class="tv-lane-head">([\s\S]*?)<\/div>/g)].map(([, head]) => head);
  assert.deepEqual(lanes.map((head) => head.match(/tv-lane-title">([^<]*)<\/span><span class="tv-group-count">(\d+)/).slice(1)),
    [['Iteration 2 · Payments', '1'], ['Iteration 1', '1']]);
  assert.ok(lanes.every((head) => !head.includes('<button')), 'no lane has a button for a new task');
  assert.ok(columns(onBoard).some(([status, name]) => status === 'done' && name === 'Done · Iteration 1'));
  assert.ok(rows(onBoard).includes('ORD-60'));

  // The form for a new task takes the filters' values without a completed iteration of the project (createValues),
  // and a card dropped into a lane takes the lane's iteration only when it is not completed (dropPlan, laneValues).
  const page = readFileSync(new URL('../src/TaskBoard.jsx', import.meta.url), 'utf8');
  assert.match(page, /<QuickAdd [^>]*\n?\s*values=\{createValues\(current\.filters, project\)\}/);
  assert.match(page, /dropPlan\(task, from, to, \{ group: current\.group, manual: current\.order === 'rank', project \}\)/);
});

// The bar of the selected tasks and the menus of tasks (src/tasks/TaskMenus.jsx). The shared Menu renders in a portal
// of the browser, so a Menu that keeps what it was given stands in for it: the items it would show, and what choosing
// one does.
const loadMenus = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { BulkBar, TaskMenu } from './src/tasks/TaskMenus.jsx';
export { React, renderToStaticMarkup, BulkBar, TaskMenu };
`, { '/Menu.jsx': 'export default function Menu(props) { globalThis.shownMenu = props; return null; }' });

const CLOSED = { at: '2026-12-01T10:00:00Z', by: 'Owner', auto: false };
const iterations = [
  { id: 'cy-1', number: 1, name: 'Basics', start: '2026-11-16', end: '2026-11-29', closed: CLOSED },
  { id: 'cy-3', number: 3, name: 'Launch', start: '2026-12-14', end: '2026-12-27' },
  { id: 'cy-2', number: 2, name: 'Payments', start: '2026-11-30', end: '2026-12-13' },
];
const picked = [
  { id: 'ORD-51', label: 'Retry', status: 'todo', updated_at: '2026-12-01T10:00:00Z' },
  { id: 'ORD-52', label: 'Refund', status: 'in_progress', owner: 'Codex', cycle: 'cy-2', updated_at: '2026-12-02T10:00:00Z' },
  { id: 'ORD-53', label: 'Receipt', status: 'backlog', cycle: 'cy-2', estimate: 3, updated_at: '2026-12-03T10:00:00Z' },
];

let menus;
// The menu of a kind for the targets, as the page opens it: what it shows, the edits it asked the page for (the
// targets and the values of each) and the menus it led to. cycles null: a project that has no iterations (no list).
async function menuOf(kind, targets, cycles = iterations) {
  menus ??= await loadMenus();
  const { React, renderToStaticMarkup, TaskMenu } = menus;
  const asked = [];
  const chained = [];
  globalThis.shownMenu = null;
  renderToStaticMarkup(React.createElement(TaskMenu, {
    menu: { kind, ids: targets.map((task) => task.id), anchor: {} },
    ctx: {
      tasks: targets, byId: new Map(targets.map((task) => [task.id, task])), members, me: 'Alex',
      project: cycles ? { ...project, cycles } : project, order: 'rank', selected: new Set(),
    },
    actions: { edit: (list, valuesOf) => asked.push([list, valuesOf]) },
    chain: (next) => chained.push(next),
    onClose: () => {},
  }));
  const shown = globalThis.shownMenu;
  const choose = (label) => shown.onSelect(shown.items.find((item) => item.label === label));
  return { shown, asked, chained, choose };
}
const rowsOf = (items) => items.map((item) => [item.label, item.checked, Boolean(item.disabled)]);

test('the bar of the selected tasks changes their iteration, with a button after Estimate', async () => {
  menus ??= await loadMenus();
  const { React, renderToStaticMarkup, BulkBar } = menus;
  const noop = () => {};
  const html = renderToStaticMarkup(React.createElement(BulkBar, { count: 3, busy: false, onMenu: noop, onDelete: noop, onClear: noop }));
  assert.deepEqual([...html.matchAll(/data-bulk="([^"]+)"/g)].map(([, kind]) => kind),
    ['status', 'assignee', 'priority', 'labels', 'estimate', 'cycle', 'delete']);
  assert.match(html, /<button type="button" class="tv-tool" aria-haspopup="menu" data-bulk="cycle">Iteration<\/button>/);
});

test('an iteration chosen for three selected tasks goes out as an edit of each, and its Undo puts each one back', async () => {
  const { shown, asked, choose } = await menuOf('cycle', picked);
  // The iterations a task can be given, by number, then none; tasks in different iterations have none checked.
  assert.equal(shown.title, 'Iteration');
  assert.deepEqual(rowsOf(shown.items), [
    ['Iteration 2 · Payments', false, false], ['Iteration 3 · Launch', false, false], ['No iteration', false, false],
  ]);
  choose('Iteration 3 · Launch');
  assert.equal(asked.length, 1);
  const [[targets, valuesOf]] = asked;
  assert.deepEqual(targets.map((task) => task.id), ['ORD-51', 'ORD-52', 'ORD-53']);
  // What the page's edit does with them (src/TaskBoard.jsx): an edit of each task for the version it was chosen on,
  // sent in a row (requestAll), and the notice's Undo of each for the version its edit made.
  const edits = plannedEdits(targets, valuesOf);
  const bodies = edits.map((item) => item.body);
  assert.deepEqual(bodies, [
    { action: 'edit', task_id: 'ORD-51', values: { cycle: 'cy-3' }, expected_updated_at: '2026-12-01T10:00:00Z' },
    { action: 'edit', task_id: 'ORD-52', values: { cycle: 'cy-3' }, expected_updated_at: '2026-12-02T10:00:00Z' },
    { action: 'edit', task_id: 'ORD-53', values: { cycle: 'cy-3' }, expected_updated_at: '2026-12-03T10:00:00Z' },
  ]);
  const answers = bodies.map((body, index) => ({ id: body.task_id, cycle: 'cy-3', updated_at: '2026-12-07T09:00:0' + index + 'Z' }));
  const notice = bulkOutcome({ answers, refused: null }, bodies, {
    whole: (count) => tn('{count} task changed.', '{count} tasks changed.', count),
    part: (done, count) => tn('{done} of {count} task changed.', '{done} of {count} tasks changed.', count, { done }),
    back: (body, answer, index) => withVersion(edits[index].back, answer),
  });
  assert.equal(notice.text, '3 tasks changed.');
  assert.deepEqual(notice.undo, [
    { action: 'edit', task_id: 'ORD-51', values: { cycle: null }, expected_updated_at: '2026-12-07T09:00:00Z' },
    { action: 'edit', task_id: 'ORD-52', values: { cycle: 'cy-2' }, expected_updated_at: '2026-12-07T09:00:01Z' },
    { action: 'edit', task_id: 'ORD-53', values: { cycle: 'cy-2' }, expected_updated_at: '2026-12-07T09:00:02Z' },
  ]);
  // The page opens the menus with its project and its own edit, the one that offers that Undo.
  const board = readFileSync(new URL('../src/TaskBoard.jsx', import.meta.url), 'utf8');
  assert.match(board, /<TaskMenu key=\{menu\.n\}[\s\S]*?ctx=\{\{ tasks, byId, members, me, project, order: current\.order, selected \}\}\n\s+actions=\{\{ open, setStatus, edit, reorder, select: toggle, remove \}\} \/>/);
});

test('the iteration menu checks the iteration the tasks share, and a completed one they keep cannot be chosen', async () => {
  // One task: its own iteration; tasks that share one: that one; tasks in none: None.
  const one = await menuOf('cycle', [picked[1]]);
  assert.equal(one.shown.title, 'Iteration · ORD-52');
  assert.deepEqual(rowsOf(one.shown.items).filter(([, checked]) => checked), [['Iteration 2 · Payments', true, false]]);
  const shared = await menuOf('cycle', picked.slice(1));
  assert.deepEqual(rowsOf(shared.shown.items).filter(([, checked]) => checked), [['Iteration 2 · Payments', true, false]]);
  const none = await menuOf('cycle', [picked[0], { ...picked[0], id: 'ORD-54' }]);
  assert.deepEqual(rowsOf(none.shown.items).filter(([, checked]) => checked), [['No iteration', true, false]]);
  none.choose('Iteration 2 · Payments');
  assert.deepEqual(none.asked[0][0].map((task) => none.asked[0][1](task)), [{ cycle: 'cy-2' }, { cycle: 'cy-2' }]);
  // A done task keeps its completed iteration: shown checked, out of reach. None takes it out.
  const kept = await menuOf('cycle', [{ id: 'ORD-55', label: 'Shipped', status: 'done', cycle: 'cy-1', updated_at: '2026-12-01T10:00:00Z' }]);
  assert.deepEqual(rowsOf(kept.shown.items), [
    ['Iteration 1 · Basics', true, true], ['Iteration 2 · Payments', false, false], ['Iteration 3 · Launch', false, false],
    ['No iteration', false, false],
  ]);
  kept.choose('No iteration');
  assert.deepEqual(kept.asked[0][1](kept.asked[0][0][0]), { cycle: null });
  // A project without iterations offers None alone.
  assert.deepEqual(rowsOf((await menuOf('cycle', [picked[0]], null)).shown.items), [['No iteration', true, false]]);
});

test('the menu of a task leads to its iteration after its estimate, with the key I', async () => {
  const { shown, chained, choose } = await menuOf('actions', [picked[0]]);
  const rows = shown.items.map((item) => [item.label, item.hint]);
  const at = rows.findIndex(([label]) => label === 'Estimate…');
  assert.deepEqual(rows.slice(at, at + 2), [['Estimate…', 'E'], ['Iteration…', 'I']]);
  choose('Iteration…');
  assert.deepEqual(chained, ['cycle']);
});
