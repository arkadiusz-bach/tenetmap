import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle, quiet } from './render.mjs';

// The board, the task window and the timeline rendered to HTML on the server side of React, with a project whose
// tasks hold all eight statuses: every task shows up, under its status's name, and no status falls back to its raw
// word.
const load = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import TaskBoard from './src/TaskBoard.jsx';
import { TaskEditor, TaskModal } from './src/TaskPanel.jsx';
import TaskTimeline from './src/TaskTimeline.jsx';
export { React, renderToStaticMarkup, TaskBoard, TaskEditor, TaskModal, TaskTimeline };
`);

const NAMES = ['Triage', 'Backlog', 'To do', 'In progress', 'Blocked', 'To review', 'Done', 'Canceled'];
const STATUSES = ['triage', 'backlog', 'todo', 'in_progress', 'blocked', 'review', 'done', 'canceled'];
const members = [
  { name: 'Alex', kind: 'human' },
  { name: 'Codex', kind: 'agent' },
];
const tasks = STATUSES.map((status, index) => ({
  id: 'ORD-' + (index + 1),
  label: 'Task ' + status,
  status,
  owner: index % 2 ? 'Codex' : null,
  updated_at: '2026-12-0' + (index + 1) + 'T10:00:00Z',
}));
const history = [
  { event: 'task_created', actor: 'Alex', task_id: 'ORD-8', label: 'Task canceled', time: '2026-12-01T09:00:00Z' },
  { event: 'task_updated', actor: 'Alex', task_id: 'ORD-8', before: 'todo', after: 'triage', time: '2026-12-01T09:10:00Z' },
  { event: 'task_updated', actor: 'Alex', task_id: 'ORD-8', before: 'triage', after: 'backlog', time: '2026-12-01T09:20:00Z' },
  { event: 'task_canceled', actor: 'Alex', task_id: 'ORD-8', before: 'backlog', time: '2026-12-01T09:30:00Z' },
  { event: 'task_reopened', actor: 'Alex', task_id: 'ORD-8', before: 'canceled', after: 'todo', time: '2026-12-01T09:40:00Z' },
];
const project = { id: 'p1', name: 'Shop', revision: 1, nodes: [], edges: [], tasks, history, questions: [], board: {} };
const text = (html) => html.replace(/<[^>]+>/g, ' ');

test('all eight statuses render on the board, in the task window and on the timeline', async () => {
  const { React, renderToStaticMarkup, TaskBoard, TaskEditor, TaskModal, TaskTimeline } = await load();
  // Every warning React or a component prints while rendering is a finding, so the run stays quiet; tiptap's
  // notice that its editor does not render on the server is the one expected (quiet in tests/render.mjs).
  const printed = [];
  function render(node) {
    const { warn, error } = console;
    console.warn = (...args) => printed.push(args.join(' '));
    console.error = (...args) => printed.push(args.join(' '));
    try {
      return quiet(() => renderToStaticMarkup(node));
    } finally {
      console.warn = warn;
      console.error = error;
    }
  }
  const h = React.createElement;
  const noop = () => {};

  // The Tasks page opens on the Active list; this browser remembers the board of all the tasks for the project.
  const remembered = { 'tasks.view.p1': JSON.stringify({ tab: 'all', layout: 'board' }) };
  globalThis.localStorage = { getItem: (key) => remembered[key] ?? null, setItem: noop };
  let board;
  try {
    board = render(h(TaskBoard, {
      tasks, project, members, me: 'Alex', busy: false, onOpen: noop, request: noop, requestAll: noop,
    }));
  } finally {
    delete globalThis.localStorage;
  }
  const heads = [...board.matchAll(/<section class="board-column ([a-z_]+)[^"]*" aria-label="([^"]*)"/g)];
  assert.deepEqual(heads.map(([, status]) => status), STATUSES, 'one column per status, in the order of the work');
  assert.deepEqual(heads.map(([, , name]) => name), NAMES);
  for (const task of tasks) assert.ok(board.includes('data-id="' + task.id + '"'), task.id + ' is on the board');

  // The status is a button that opens the menu of the moves the server allows (src/tasks/taskWindow.mjs tests which),
  // with the status's icon and name; a done or canceled task says so above its title and offers Reopen.
  for (const [index, task] of tasks.entries()) {
    const window = render(h(TaskModal, {
      task, project, members, me: 'Alex', busy: false, request: noop, onClose: noop,
    }));
    const status = window.match(/<button[^>]*class="tw-status ([a-z_]+)"[^>]*>(.*?)<\/button>/s);
    assert.ok(status, task.id + ' has the status menu');
    assert.equal(status[1], task.status);
    assert.match(status[2], /class="sh-status-icon/, task.id + ' shows the status icon');
    assert.equal(text(status[2]).trim(), NAMES[index]);
    // No native select is left in the window: the assignee and the one who accepts the result are menus with
    // avatars, and the comment box's "Mention someone" is a menu too.
    assert.ok(!window.includes('<select'), task.id + ' no native select');
    const mention = window.match(/<button[^>]*aria-label="Mention someone"[^>]*>/);
    assert.ok(mention, task.id + ' the mention picker is a button');
    assert.match(mention[0], /aria-haspopup="menu"/, task.id + ' that opens a menu');
    const person = (label) => window.match(new RegExp('<button[^>]*aria-label="' + label + ': ([^"]*)"[^>]*>(.*?)</button>', 's'));
    const assignee = person('Assignee');
    assert.ok(assignee, task.id + ' the assignee is a menu');
    assert.equal(assignee[1], task.owner || 'Unassigned');
    assert.match(assignee[2], /class="tavatar/, task.id + ' with the avatar');
    const reviewer = person('Accepts the result');
    assert.ok(reviewer, task.id + ' the one who accepts the result is a menu');
    assert.equal(reviewer[1], 'The owner of the project');
    assert.match(reviewer[2], /class="tavatar[^"]*" [^>]*title="Alex"/, task.id + ' with the avatar of the owner');
    assert.equal(window.includes('class="tw-closed '), ['done', 'canceled'].includes(task.status), task.id + ' closed strip');
    assert.equal(text(window).includes('Reopen'), ['done', 'canceled'].includes(task.status), task.id + ' Reopen');
  }

  // A task created with no status names none: the timeline shows only the moves.
  const timeline = render(h(TaskTimeline, { events: history, members }));
  const changes = [...timeline.matchAll(/class="tl-change">([^<]*)</g)].map(([, change]) => change);
  assert.deepEqual(changes.sort(), ['Backlog → Canceled', 'Canceled → To do', 'To do → Triage', 'Triage → Backlog'].sort());
  assert.ok(text(timeline).includes('Task canceled'), 'the cancel has its name');

  // The window's Edit form asks for the people and the priority with the window's menus: each a button with the
  // current value, the avatar or the priority's icon, that opens a menu.
  const form = render(h(TaskEditor, {
    task: { ...tasks[1], priority: 'high', anchors: ['n1'] }, project, members, me: 'Alex', busy: false,
    returnTo: { current: null }, onSave: noop, onCancel: noop, onDelete: noop,
  }));
  assert.ok(!form.includes('<select'), 'no native select in the Edit form');
  const field = (label) => form.match(new RegExp('<button[^>]*aria-label="' + label + ': ([^"]*)"[^>]*>(.*?)</button>', 's'));
  const assignee = field('Assignee');
  assert.ok(assignee, 'the assignee is a menu');
  assert.equal(assignee[1], 'Codex');
  assert.match(assignee[0], /aria-haspopup="menu"/);
  assert.match(assignee[2], /class="tavatar agent"/, 'with the avatar of an agent');
  const reviewer = field('Accepts the result');
  assert.ok(reviewer, 'the one who accepts the result is a menu');
  assert.equal(reviewer[1], 'The owner of the project');
  assert.match(reviewer[2], /class="tavatar[^"]*" [^>]*title="Alex"/, 'with the avatar of the owner');
  const priority = field('Priority');
  assert.ok(priority, 'the priority is a menu');
  assert.equal(priority[1], 'High');
  assert.match(priority[2], /class="sh-priority-icon"/, 'with the priority icon');
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});
