import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle, quiet } from './render.mjs';

// My tasks rendered to HTML on the server side of React, before its list arrives from the server: the two tabs from
// the address and the switch for the closed tasks, with nothing printed on the way.
const load = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import MyTasksPage from './src/tasks/MyTasksPage.jsx';
export { React, renderToStaticMarkup, MyTasksPage };
`);

const noop = () => {};
const text = (html) => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ');

test('My tasks opens on the tasks assigned to the owner, with the switch for the closed ones on both tabs', async () => {
  const { React, renderToStaticMarkup, MyTasksPage } = await load();
  const printed = [];
  const render = (node) => {
    const { warn, error } = console;
    console.warn = (...args) => printed.push(args.join(' '));
    console.error = (...args) => printed.push(args.join(' '));
    try {
      return quiet(() => renderToStaticMarkup(node));
    } finally {
      console.warn = warn;
      console.error = error;
    }
  };
  const h = React.createElement;
  const members = [{ name: 'Alex', kind: 'human' }];
  const props = { snapshot: { generation: 1 }, members, me: 'Alex', pid: 'orders', openPage: noop, openTask: noop, openProject: noop };

  const assigned = render(h(MyTasksPage, { ...props, params: {} }));
  const tabs = [...assigned.matchAll(/role="tab"[^>]*aria-selected="(true|false)"[^>]*>([^<]+)</g)].map(([, on, name]) => [name, on]);
  assert.deepEqual(tabs, [['Assigned to me', 'true'], ['Created by me', 'false']]);
  assert.match(assigned, /<input type="checkbox" role="switch"/);
  assert.ok(text(assigned).includes('Show closed tasks'));
  assert.ok(text(assigned).includes('Loading the tasks…'), 'the list comes from the server');

  const created = render(h(MyTasksPage, { ...props, params: { tab: 'created', closed: '1' } }));
  assert.match(created, /role="tab"[^>]*aria-selected="true"[^>]*>Created by me</);
  assert.match(created, /<input type="checkbox" role="switch"[^>]*checked=""/, 'the second tab shows closed tasks with the switch on');
  assert.match(render(h(MyTasksPage, { ...props, params: { tab: 'created' } })), /<input type="checkbox" role="switch"(?![^>]*checked)/,
    'the tasks the owner created are the open ones at first');
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});

// The groups of the page once its list is there. The page reads the list in an effect, which the server renderer
// never runs, so the test draws the page's own groups (WorkGroup, which the page exports for it).
const loadGroups = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { WorkGroup } from './src/tasks/MyTasksPage.jsx';
export { React, renderToStaticMarkup, WorkGroup };
`);

test('every group of My tasks names its project, so the command menu acts on a row of the current project only', async () => {
  const { React, renderToStaticMarkup, WorkGroup } = await loadGroups();
  const h = React.createElement;
  const members = [{ name: 'Alex', kind: 'human' }];
  // Two projects whose tasks share their IDs: their keys come from their IDs (orders and ordering are both ORD).
  const groups = [
    { project: { id: 'orders', name: 'Orders', key: 'ORD' }, tasks: [{ id: 'ORD-3', label: 'Pay', status: 'todo' }] },
    { project: { id: 'ordering', name: 'Ordering', key: 'ORD' }, tasks: [{ id: 'ORD-3', label: 'Sort', status: 'todo' }] },
  ];
  const html = groups.map((group) => quiet(() => renderToStaticMarkup(h(WorkGroup, {
    group, members, show: ['labels'], onOpenTask: noop, onOpenProject: noop,
  })))).join('');
  const named = [...html.matchAll(/<section class="my-group"[^>]*>/g)].map(([tag]) => tag.match(/data-project-id="([^"]*)"/)?.[1]);
  assert.deepEqual(named, ['orders', 'ordering']);
  // Each row sits inside its project's group.
  const rows = [...html.matchAll(/data-project-id="([^"]*)"[\s\S]*?data-task-id="([^"]*)"/g)].map(([, project, task]) => [project, task]);
  assert.deepEqual(rows, [['orders', 'ORD-3'], ['ordering', 'ORD-3']]);
});
