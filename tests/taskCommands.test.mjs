import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { STATUSES, moveAllowed } from '../src/tasks/status.mjs';
import { TASK_PAGES, menuTarget, taskCommands } from '../src/shell/taskCommands.mjs';
import { bundle } from './render.mjs';

// What the command menu does for a task (src/shell/taskCommands.mjs): the task's own section, its lists of statuses,
// people and priorities, and what they send.
const members = [
  { name: 'Ada', kind: 'human' },
  { name: 'Ben', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
  { name: 'Old', kind: 'human', revoked: true },
  { name: 'system', kind: 'agent', internal: true },
];
const UPDATED = '2026-12-01T10:00:00Z';
const task = (id, status, extra = {}) => ({ id, label: 'Check the payment', status, owner: 'Ada', updated_at: UPDATED, ...extra });

// The commands for one task, with actions that record what they were asked to do. project is the current project
// (its iterations); none by default.
function commandsFor(target, { tasks = [target], me = 'Ben', isOpen = false, link = 'http://localhost/?project=orders&page=board&task=' + target.id, project = null } = {}) {
  const calls = [];
  const actions = {
    request: (body) => calls.push(['request', body]),
    copy: (text, message) => calls.push(['copy', text, message]),
    open: (id) => calls.push(['open', id]),
  };
  const commands = taskCommands({ task: target, tasks, members, me, isOpen, link, actions, project });
  const byId = new Map(commands.map((item) => [item.id, item]));
  const items = (id) => byId.get(id)?.items?.() ?? [];
  return { calls, commands, byId, items };
}
const enabled = (items) => items.filter((item) => !item.disabled).map((item) => item.id);
const after = (prefix) => (id) => id.slice(prefix.length);

test('the status list holds the moves the server takes, for a task in each status', () => {
  // As team.MoveTask decides them: from To review only an accept (asking for changes needs a comment the menu has no
  // field for); nothing goes into To review or Done but through a review; Done cannot be canceled.
  const expected = {
    triage: ['backlog', 'todo', 'in_progress', 'blocked', 'canceled'],
    backlog: ['triage', 'todo', 'in_progress', 'blocked', 'canceled'],
    todo: ['triage', 'backlog', 'in_progress', 'blocked', 'canceled'],
    in_progress: ['triage', 'backlog', 'todo', 'blocked', 'canceled'],
    blocked: ['triage', 'backlog', 'todo', 'in_progress', 'canceled'],
    review: ['done'],
    done: ['triage', 'backlog', 'todo', 'in_progress', 'blocked'],
    canceled: ['triage', 'backlog', 'todo', 'in_progress', 'blocked'],
  };
  assert.deepEqual(Object.keys(expected), STATUSES);
  for (const status of STATUSES) {
    const one = task('ORD-1', status);
    const statuses = commandsFor(one).items('task-action:status');
    assert.deepEqual(enabled(statuses).map(after('status:')), expected[status], status);
    // The same list moveAllowed gives without a comment, and never the status the task is in.
    const allowed = STATUSES.filter((to) => to !== status && moveAllowed(one, to, { tasks: [one], feedback: '' }).ok);
    assert.deepEqual(enabled(statuses).map(after('status:')), allowed, status);
    // The current status is in the list, marked and not a move.
    const current = statuses.find((item) => item.id === 'status:' + status);
    assert.equal(current.disabled, true, status);
    assert.equal(current.hint, 'Current', status);
    assert.deepEqual(statuses.map((item) => item.mark), statuses.map((item) => ({ status: after('status:')(item.id) })));
  }
});

test('In progress is not offered while a prerequisite is open or nobody is assigned', () => {
  const first = task('ORD-2', 'todo');
  const waiting = task('ORD-1', 'todo', { depends: ['ORD-2'] });
  const offered = (tasks, target = waiting) => enabled(commandsFor(target, { tasks }).items('task-action:status'));
  assert.ok(!offered([waiting, first]).includes('status:in_progress'));
  assert.ok(offered([waiting, { ...first, status: 'done' }]).includes('status:in_progress'));
  assert.ok(offered([waiting, { ...first, status: 'canceled' }]).includes('status:in_progress'));
  // A prerequisite missing from the project counts as unfinished, as on the server.
  assert.ok(!offered([waiting]).includes('status:in_progress'));
  const unassigned = task('ORD-3', 'todo', { owner: null });
  assert.ok(!offered([unassigned], unassigned).includes('status:in_progress'));
});

test('a status sends a move for the version of the task the menu read; Canceled goes without a reason', () => {
  const { calls, items } = commandsFor(task('ORD-1', 'todo'));
  items('task-action:status').find((item) => item.id === 'status:canceled').run();
  items('task-action:status').find((item) => item.id === 'status:blocked').run();
  assert.deepEqual(calls, [
    ['request', { action: 'move', task_id: 'ORD-1', status: 'canceled', expected_updated_at: UPDATED }],
    ['request', { action: 'move', task_id: 'ORD-1', status: 'blocked', expected_updated_at: UPDATED }],
  ]);
  // The task the menu acts on is read from the project's tasks: a newer version there wins over the one it came with.
  const newer = { ...task('ORD-1', 'todo'), updated_at: '2026-12-02T08:00:00Z' };
  const live = commandsFor(task('ORD-1', 'todo'), { tasks: [newer] });
  live.items('task-action:status').find((item) => item.id === 'status:backlog').run();
  assert.equal(live.calls[0][1].expected_updated_at, '2026-12-02T08:00:00Z');
});

test('the people to assign: Unassigned, the viewer, then the others by name; never an internal or revoked member', () => {
  const { items, calls } = commandsFor(task('ORD-1', 'todo', { owner: 'Ada' }));
  const people = items('task-action:assign');
  assert.deepEqual(people.map((item) => item.id), ['assign:', 'assign:Ben', 'assign:Ada', 'assign:Codex']);
  assert.deepEqual(people.map((item) => item.title), ['Unassigned', 'Ben', 'Ada', 'Codex']);
  assert.deepEqual(people.map((item) => item.mark), [{ avatar: '' }, { avatar: 'Ben' }, { avatar: 'Ada' }, { avatar: 'Codex' }]);
  assert.equal(people[1].hint, 'You');
  // The current owner is marked and is no change.
  assert.equal(people[2].disabled, true);
  assert.equal(people[2].hint, 'Current');
  assert.deepEqual(enabled(people), ['assign:', 'assign:Ben', 'assign:Codex']);
  people[3].run();
  people[0].run();
  assert.deepEqual(calls, [
    ['request', { action: 'edit', task_id: 'ORD-1', values: { owner: 'Codex' }, expected_updated_at: UPDATED }],
    ['request', { action: 'edit', task_id: 'ORD-1', values: { owner: null }, expected_updated_at: UPDATED }],
  ]);
  for (const owner of [null, 'Ada', 'Old', 'system']) {
    const offered = enabled(commandsFor(task('ORD-1', 'todo', { owner })).items('task-action:assign'));
    assert.ok(!offered.includes('assign:Old') && !offered.includes('assign:system'), String(owner));
  }
  // A task nobody owns: Unassigned is its current value.
  const free = commandsFor(task('ORD-1', 'todo', { owner: null })).items('task-action:assign');
  assert.equal(free[0].disabled, true);
  assert.equal(free[0].hint, 'Current');
  // An owner who left is shown as the current value, still no choice.
  const left = commandsFor(task('ORD-1', 'todo', { owner: 'Old' })).items('task-action:assign');
  assert.deepEqual(left.filter((item) => item.disabled).map((item) => [item.id, item.hint]), [['assign:Old', 'Current']]);
});

test('a task in progress or in review keeps an assignee: Unassigned is not offered', () => {
  for (const status of ['in_progress', 'review']) {
    const people = commandsFor(task('ORD-1', status)).items('task-action:assign');
    assert.ok(!people.some((item) => item.id === 'assign:'), status);
  }
  assert.ok(commandsFor(task('ORD-1', 'blocked')).items('task-action:assign').some((item) => item.id === 'assign:'));
});

test('Assign to me only when it changes something', () => {
  const has = (owner, me) => commandsFor(task('ORD-1', 'todo', { owner }), { me }).byId.has('task-action:assign-me');
  assert.equal(has('Ada', 'Ben'), true);
  assert.equal(has(null, 'Ben'), true);
  assert.equal(has('Ben', 'Ben'), false, 'the viewer owns it already');
  assert.equal(has('Ada', 'Old'), false, 'a revoked member');
  assert.equal(has('Ada', 'system'), false, 'an internal member');
  assert.equal(has('Ada', 'Stranger'), false, 'not a member');
  assert.equal(has('Ada', null), false);
  const { byId, calls } = commandsFor(task('ORD-1', 'todo', { owner: 'Ada' }));
  byId.get('task-action:assign-me').run();
  assert.deepEqual(calls, [['request', { action: 'edit', task_id: 'ORD-1', values: { owner: 'Ben' }, expected_updated_at: UPDATED }]]);
});

test('the priorities: none, urgent, high, medium and low, the current one marked', () => {
  const { items, calls } = commandsFor(task('ORD-1', 'todo', { priority: 'high' }));
  const priorities = items('task-action:priority');
  assert.deepEqual(priorities.map((item) => item.id), ['priority:', 'priority:urgent', 'priority:high', 'priority:medium', 'priority:low']);
  assert.deepEqual(priorities.map((item) => item.title), ['No priority', 'Urgent', 'High', 'Medium', 'Low']);
  assert.deepEqual(priorities.map((item) => item.mark.priority), ['', 'urgent', 'high', 'medium', 'low']);
  assert.deepEqual(enabled(priorities), ['priority:', 'priority:urgent', 'priority:medium', 'priority:low']);
  assert.equal(priorities[2].hint, 'Current');
  priorities[4].run();
  priorities[0].run();
  assert.deepEqual(calls.map(([, body]) => body.values), [{ priority: 'low' }, { priority: null }]);
  const none = commandsFor(task('ORD-1', 'todo')).items('task-action:priority');
  assert.deepEqual(none.filter((item) => item.disabled).map((item) => item.id), ['priority:']);
});

// Iterations of the project: a completed one carries the record of its close (closed).
const CLOSED = { at: '2026-12-01T10:00:00Z', by: 'Owner', auto: false };
const planned = {
  cycles: [
    { id: 'cy-3', number: 3, name: 'Launch', start: '2026-12-14', end: '2026-12-27' },
    { id: 'cy-1', number: 1, name: 'Basics', start: '2026-11-16', end: '2026-11-29', closed: CLOSED },
    { id: 'cy-2', number: 2, name: 'Payments', start: '2026-11-30', end: '2026-12-13' },
  ],
};

test('Move to iteration… offers the iterations a task can be given, then none, the current value marked', () => {
  const { byId, commands, items, calls } = commandsFor(task('ORD-1', 'todo', { cycle: 'cy-2' }), { project: planned });
  const command = byId.get('task-action:cycle');
  assert.equal(command.title, 'Move to iteration…');
  assert.deepEqual(command.crumbs, ['ORD-1', 'Iteration']);
  assert.deepEqual(command.keywords, ['Iteration']);
  assert.equal(command.icon, 'cycles');
  // After the priority, before copying.
  const ids = commands.map((item) => item.id);
  assert.equal(ids.indexOf('task-action:cycle'), ids.indexOf('task-action:priority') + 1);
  // The open iterations by number, then none; the completed one is no choice; the task's own is marked and no change.
  const rows = items('task-action:cycle');
  assert.deepEqual(rows.map((item) => [item.id, item.title]), [
    ['cycle:cy-2', 'Iteration 2 · Payments'], ['cycle:cy-3', 'Iteration 3 · Launch'], ['cycle:', 'No iteration'],
  ]);
  assert.deepEqual(rows.filter((item) => item.disabled).map((item) => [item.id, item.hint]), [['cycle:cy-2', 'Current value']]);
  assert.deepEqual(enabled(rows), ['cycle:cy-3', 'cycle:']);
  rows[1].run();
  rows[2].run();
  assert.deepEqual(calls, [
    ['request', { action: 'edit', task_id: 'ORD-1', values: { cycle: 'cy-3' }, expected_updated_at: UPDATED }],
    ['request', { action: 'edit', task_id: 'ORD-1', values: { cycle: null }, expected_updated_at: UPDATED }],
  ]);
  for (const nested of rows) assert.equal(nested.remember, false, nested.id);
  // A task in none: None is its current value.
  const free = commandsFor(task('ORD-2', 'todo'), { project: planned }).items('task-action:cycle');
  assert.deepEqual(free.filter((item) => item.disabled).map((item) => [item.id, item.hint]), [['cycle:', 'Current value']]);
  // A done task in a completed iteration keeps it as its current value; it can still leave it.
  const kept = commandsFor(task('ORD-3', 'done', { cycle: 'cy-1' }), { project: planned }).items('task-action:cycle');
  assert.deepEqual(kept.map((item) => [item.id, item.title, Boolean(item.disabled)]), [
    ['cycle:cy-1', 'Iteration 1 · Basics', true], ['cycle:cy-2', 'Iteration 2 · Payments', false],
    ['cycle:cy-3', 'Iteration 3 · Launch', false], ['cycle:', 'No iteration', false],
  ]);
});

test('Move to iteration… only when it has something to offer', () => {
  const has = (target, project) => commandsFor(target, { project }).byId.has('task-action:cycle');
  assert.equal(has(task('ORD-1', 'todo'), null), false, 'a project without iterations');
  assert.equal(has(task('ORD-1', 'todo'), { cycles: [planned.cycles[1]] }), false, 'only a completed one');
  assert.equal(has(task('ORD-1', 'done', { cycle: 'cy-1' }), { cycles: [planned.cycles[1]] }), true, 'the task can leave it');
  assert.equal(has(task('ORD-1', 'todo'), planned), true);
});

test('the section is named after the task, comes first in an empty menu and stays out of Recent', () => {
  const { commands, byId } = commandsFor(task('ORD-7', 'todo', { label: 'Check the\npayment   form' }));
  assert.deepEqual(commands.map((item) => item.id), [
    'task-action:status', 'task-action:assign', 'task-action:assign-me', 'task-action:priority', 'task-action:copy-id',
    'task-action:copy-link', 'task-action:open',
  ]);
  for (const item of commands) {
    assert.equal(item.section, 'ORD-7 · Check the payment form', item.id);
    assert.equal(item.lead, true, item.id);
    assert.equal(item.remember, false, item.id);
    assert.equal(typeof item.title, 'string', item.id);
    assert.equal(typeof (item.items || item.run), 'function', item.id);
    for (const nested of item.items?.() ?? []) assert.equal(nested.remember, false, nested.id);
  }
  assert.deepEqual(byId.get('task-action:status').crumbs, ['ORD-7', 'Status']);
  assert.deepEqual(byId.get('task-action:assign').crumbs, ['ORD-7', 'Assignee']);
  assert.deepEqual(byId.get('task-action:priority').crumbs, ['ORD-7', 'Priority']);
  assert.equal(commandsFor(task('ORD-7', 'todo', { label: '' })).commands[0].section, 'ORD-7');
});

test('copy the ID and the link; Open the task only when its window is not open', () => {
  const { byId, calls } = commandsFor(task('ORD-7', 'todo'), { link: 'http://localhost:8765/?project=orders&page=board&task=ORD-7' });
  byId.get('task-action:copy-id').run();
  byId.get('task-action:copy-link').run();
  byId.get('task-action:open').run();
  assert.deepEqual(calls, [
    ['copy', 'ORD-7', 'Copied the task ID ORD-7.'],
    ['copy', 'http://localhost:8765/?project=orders&page=board&task=ORD-7', 'Copied the link.'],
    ['open', 'ORD-7'],
  ]);
  assert.equal(commandsFor(task('ORD-7', 'todo'), { isOpen: true }).byId.has('task-action:open'), false);
});

test('a task the current project does not have gives no section', () => {
  const other = task('ORD-9', 'todo');
  assert.deepEqual(commandsFor(other, { tasks: [task('ORD-1', 'todo')] }).commands, []);
  assert.deepEqual(commandsFor(other, { tasks: [] }).commands, []);
  assert.deepEqual(taskCommands({ task: null, tasks: [other], members, me: 'Ben', actions: {} }), []);
});

test('every command of a task has an icon of the shell', () => {
  const source = readFileSync(new URL('../src/shell/icons.js', import.meta.url), 'utf8');
  const table = source.slice(source.indexOf('export const ICONS'));
  const names = new Set([...table.slice(0, table.indexOf('};')).matchAll(/^\s+'?([\w-]+)'?:/gm)].map((found) => found[1]));
  const commands = commandsFor(task('ORD-1', 'todo'), { project: planned }).commands;
  assert.ok(commands.some((item) => item.id === 'task-action:cycle'));
  for (const item of commands) assert.ok(names.has(item.icon), `${item.id}: ${item.icon}`);
});

test('the menu acts on the open task window, else on the row or card that has the focus on a page of tasks', () => {
  const row = (id) => ({ closest: (selector) => (selector === '[data-task-id]' ? { dataset: { taskId: id } } : null) });
  const loose = { closest: () => null };
  assert.deepEqual(TASK_PAGES, ['board', 'triage', 'my']);
  assert.deepEqual(menuTarget({ windowTask: 'ORD-1', page: 'board', focused: row('ORD-2') }), { id: 'ORD-1', fromRow: false });
  assert.deepEqual(menuTarget({ windowTask: 'ORD-1', page: 'map', focused: null }), { id: 'ORD-1', fromRow: false });
  for (const page of ['board', 'triage']) {
    assert.deepEqual(menuTarget({ windowTask: null, page, focused: row('ORD-2') }), { id: 'ORD-2', fromRow: true }, page);
  }
  for (const page of TASK_PAGES) assert.equal(menuTarget({ windowTask: null, page, focused: loose }), null, page);
  for (const page of ['map', 'overview', 'kb', 'inbox']) assert.equal(menuTarget({ windowTask: null, page, focused: row('ORD-2') }), null, page);
  assert.equal(menuTarget({ windowTask: null, page: 'board', focused: null }), null);
});

test('a row inside an element that names another project gives the menu no task, though its ID is one of this project', () => {
  // My tasks lists the tasks of every project, and an ID can repeat in two of them (ORD-3 in orders and in ordering:
  // the key comes from the project's ID). The menu changes tasks of the current project only.
  const row = (id, project) => {
    const named = project === undefined ? null : { dataset: { projectId: project } };
    const node = { dataset: { taskId: id }, closest: (selector) => (selector === '[data-project-id]' ? named : null) };
    return { closest: (selector) => (selector === '[data-task-id]' ? node : null) };
  };
  assert.equal(menuTarget({ page: 'my', focused: row('ORD-3', 'ordering'), project: 'orders' }), null);
  assert.deepEqual(menuTarget({ page: 'my', focused: row('ORD-3', 'orders'), project: 'orders' }), { id: 'ORD-3', fromRow: true });
  assert.deepEqual(menuTarget({ page: 'board', focused: row('ORD-3'), project: 'orders' }), { id: 'ORD-3', fromRow: true });
  assert.deepEqual(menuTarget({ page: 'triage', focused: row('ORD-3'), project: 'orders' }), { id: 'ORD-3', fromRow: true });
  // On My tasks the menu fails closed: a row that names no project, or no current project, gives no task, so a change
  // of the page's markup cannot open the way again.
  assert.equal(menuTarget({ page: 'my', focused: row('ORD-3'), project: 'orders' }), null);
  assert.equal(menuTarget({ page: 'my', focused: row('ORD-3', 'orders'), project: null }), null);
  assert.equal(menuTarget({ page: 'my', focused: row('ORD-3', ''), project: '' }), null);
  // The task window is always the current project's.
  assert.deepEqual(menuTarget({ windowTask: 'ORD-3', page: 'my', focused: row('ORD-3', 'ordering'), project: 'orders' }),
    { id: 'ORD-3', fromRow: false });
  // The shell gives the helper the current project.
  const shell = readFileSync(new URL('../src/shell/CommandShell.jsx', import.meta.url), 'utf8');
  assert.match(shell, /menuTarget\(\{ windowTask: taskWindow, page, focused: document\.activeElement, project \}\)/);
  assert.match(shell, /<CommandMenu page=\{page\} taskWindow=\{taskWindow\} project=\{currentProject\}/);
  // The commands of a task read the iterations of the page's project, the one whose tasks they change.
  assert.match(shell, /const \{ members, me, project, request, openTask \} = usePage\(\);/);
  assert.match(shell, /\.\.\.taskCommands\(\{\n\s+task: target,\n\s+tasks,\n\s+project,\n/);
});

// The menu itself, rendered on the server at a nested level: the breadcrumb before the field, the level's rows, the
// current value marked and out of reach of the keys.
test('a nested level of the menu shows its breadcrumb and its commands', async () => {
  const { html } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import CommandPalette from './src/shell/CommandPalette.jsx';
import { taskCommands } from './src/shell/taskCommands.mjs';
export function html(levels, recentIds = []) {
  const task = { id: 'ORD-7', label: 'Check the payment', status: 'todo', owner: 'Ada', updated_at: '1' };
  const members = [{ name: 'Ada', kind: 'human' }, { name: 'Ben', kind: 'human' }];
  const build = () => [
    ...taskCommands({ task, tasks: [task], members, me: 'Ben', isOpen: true, link: '', actions: {} }),
    { id: 'go:inbox', title: 'Inbox', section: 'Go to', icon: 'inbox', run() {} },
  ];
  return renderToStaticMarkup(React.createElement(CommandPalette, { build, recentIds, start: levels, onRun() {}, onClose() {} }));
}
`);
  const first = { id: null, crumbs: [], title: '', query: '', activeId: 'task-action:status' };
  const status = { id: 'task-action:status', crumbs: ['ORD-7', 'Status'], title: 'Change status…', query: '', activeId: null };
  const nested = html([first, status]);
  const crumb = nested.match(/<span class="sh-palette-crumb"[^>]*>([\s\S]*?)<\/span><input/);
  assert.ok(crumb, 'the breadcrumb comes before the field');
  assert.equal(crumb[1].replace(/<[^>]+>/g, ''), 'ORD-7›Status');
  assert.match(nested, /<input[^>]*value=""/, 'the field starts empty');
  assert.match(nested, /<input[^>]*placeholder="Change status…"/);
  const options = [...nested.matchAll(/<div id="[^"]*-option-(\d+)" role="option" aria-selected="(true|false)"( aria-disabled="true")?[^>]*>([\s\S]*?)<\/div>/g)]
    .map(([, , selected, disabled, body]) => ({ selected: selected === 'true', disabled: Boolean(disabled), text: body.replace(/<[^>]+>/g, '') }));
  assert.deepEqual(options.map((option) => option.text), ['Triage', 'Backlog', 'To doCurrent', 'In progress', 'Blocked', 'Canceled']);
  assert.deepEqual(options.filter((option) => option.disabled).map((option) => option.text), ['To doCurrent']);
  assert.deepEqual(options.filter((option) => option.selected).map((option) => option.text), ['Triage']);
  assert.doesNotMatch(nested, /Recent|Go to|ORD-7 · /, 'a nested level lists its own commands only');
  // The first level: the task's section first, before the recent commands.
  const top = html([{ ...first, activeId: null }], ['go:inbox']);
  const sections = [...top.matchAll(/class="sh-palette-section"[^>]*>([^<]*)</g)].map((found) => found[1]);
  assert.deepEqual(sections, ['ORD-7 · Check the payment', 'Recent']);
  assert.doesNotMatch(top, /sh-palette-crumb/);
});
