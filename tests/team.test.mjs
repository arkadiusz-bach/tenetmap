import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle, quiet } from './render.mjs';
import {
  LOCAL_REVIEWER,
  connectionSnippets,
  elementName,
  filterTasks,
  groupByOwner,
  initials,
  isLocalReviewer,
  mentionStates,
  openAgentMentions,
  openQuestions,
  proposalForRevision,
  questionsFor,
  safeUrl,
  sinceText,
  waitingCount,
  waitingTotal,
} from '../src/team.mjs';

const members = [
  { id: 'owner', name: 'Alex', kind: 'human' },
  { id: 'claude-linux-shop', name: 'Claude · Linux · Shop', kind: 'agent' },
  { id: 'eve', name: 'Eve', kind: 'human' },
];
const tasks = [
  { id: 't1', status: 'review', owner: 'Claude · Linux · Shop' },
  { id: 't2', status: 'review', owner: 'Eve', reviewer: 'Eve' },
  { id: 't3', status: 'in_progress', owner: 'Alex' },
  { id: 't4', status: 'todo', owner: null },
  { id: 't5', status: 'blocked', owner: 'claude · linux · shop' },
  { id: 't7', status: 'done', owner: 'Claude · Linux · Shop' },
  { id: 't6', status: 'review', owner: 'Alex', reviewer: 'Alex' },
];

test('“Waiting for me” holds results without a reviewer or with the owner as the reviewer', () => {
  const ids = (list) => list.map((t) => t.id);
  assert.deepEqual(ids(filterTasks(tasks, 'waiting', { me: 'Alex', members })), ['t1', 't6']);
  assert.equal(waitingCount(tasks, 'Alex'), 2);
  assert.equal(waitingCount(undefined, 'Alex'), 0);
  assert.deepEqual(ids(filterTasks(tasks, 'mine', { me: 'Alex', members })), ['t3', 't6']);
  assert.deepEqual(ids(filterTasks(tasks, 'agents', { me: 'Alex', members })), ['t1', 't5']);
  assert.equal(filterTasks(tasks, 'all', {}).length, tasks.length);
});

test('Mine and Agents hold open work only: a canceled task is closed as a done one is', () => {
  const ids = (list) => list.map((t) => t.id);
  const closed = [
    ...tasks,
    { id: 't8', status: 'canceled', owner: 'Alex' },
    { id: 't9', status: 'canceled', owner: 'Claude · Linux · Shop' },
  ];
  assert.deepEqual(ids(filterTasks(closed, 'mine', { me: 'Alex', members })), ['t3', 't6']);
  assert.deepEqual(ids(filterTasks(closed, 'agents', { me: 'Alex', members })), ['t1', 't5']);
});

test('the Team work page draws at most 50 tasks of an assignee until asked for all of them', async () => {
  const { React, renderToStaticMarkup, WorkBoard } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { WorkBoard } from './src/TaskPanel.jsx';
export { React, renderToStaticMarkup, WorkBoard };
`);
  const many = Array.from({ length: 60 }, (_, i) => ({ id: 'ORD-' + (i + 1), label: 'Task ' + (i + 1), status: 'todo', owner: 'Eve' }));
  const few = [{ id: 'ORD-99', label: 'Alone', status: 'todo', owner: 'Alex' }];
  const html = quiet(() => renderToStaticMarkup(React.createElement(WorkBoard, {
    tasks: [...many, ...few], total: 61, members, me: 'Alex', onOpen() {}, onDrafts() {},
  })));
  assert.equal((html.match(/<button class="task"/g) || []).length, 51, '50 of Eve and the one of Alex');
  assert.match(html, /<button type="button" class="btn small workgroup-more">Show all tasks \(60\)<\/button>/);
  assert.equal((html.match(/workgroup-more/g) || []).length, 1, 'only the group over the limit has the button');
});

test('team work starts with the owner, and unassigned tasks come last', () => {
  const work = tasks.filter((t) => t.id !== 't5');
  const groups = groupByOwner(work, 'Alex');
  assert.deepEqual(groups.map(([name]) => name), ['Alex', 'Claude · Linux · Shop', 'Eve', '']);
  assert.deepEqual(groups[0][1].map((t) => t.id), ['t3', 't6']);
  assert.deepEqual(groups[1][1].map((t) => t.id), ['t1', 't7']);
});

test('initials, the time since the last connection and the setup commands', () => {
  assert.equal(initials('Alex Morgan'), 'AM');
  assert.equal(initials(LOCAL_REVIEWER), 'LR');
  assert.equal(initials('Eve'), 'EV');
  assert.equal(initials('  '), '?');
  const now = Date.parse('2026-12-04T15:00:00Z');
  assert.equal(sinceText(null, now), 'has not connected yet');
  assert.equal(sinceText('2026-12-04T14:59:10Z', now), 'a moment ago');
  assert.equal(sinceText('2026-12-04T14:35:00Z', now), '25 min ago');
  assert.equal(sinceText('2026-12-04T12:00:00Z', now), '3 h ago');
  assert.equal(sinceText('2026-12-03T12:00:00Z', now), 'yesterday');
  assert.equal(sinceText('2026-12-01T12:00:00Z', now), '3 days ago');
  const snippets = connectionSnippets('http://127.0.0.1:8765', 'abc');
  assert.equal(
    snippets.claude,
    'claude mcp add --transport http tenetmap http://127.0.0.1:8765/mcp --header "Authorization: Bearer abc"',
  );
  assert.match(snippets.codex, /^\[mcp_servers\.tenetmap\]\nurl = "http:\/\/127\.0\.0\.1:8765\/mcp"\nbearer_token_env_var = "TENETMAP_TOKEN"$/);
  assert.equal(snippets.env, 'export TENETMAP_TOKEN="abc"');
});

test('drafts saved under the earlier name of the local owner still count as theirs', () => {
  assert.ok(isLocalReviewer(LOCAL_REVIEWER));
  assert.ok(isLocalReviewer('Recenzent lokalny'));
  assert.ok(!isLocalReviewer('Alex'));
});

test('a change of an assumption leads to the draft that made it', () => {
  const history = [
    { event: 'approved', revision: 4, proposal_id: 'p-4' },
    { event: 'task_claimed', revision: 4 },
    { event: 'approved', revision: 5, proposal_id: 'p-5' },
  ];
  assert.equal(proposalForRevision(history, 5), 'p-5');
  assert.equal(proposalForRevision(history, 6), null);
});

const questions = [
  { id: 'q1', status: 'answered', element_id: 'cart', asked_at: '2026-12-04T10:00:00.000+00:00' },
  { id: 'q2', status: 'open', element_id: 'cart', task_id: 't1', asked_at: '2026-12-04T09:00:00.000+00:00' },
  { id: 'q3', status: 'answered', element_id: 'cart', asked_at: '2026-12-04T11:00:00.000+00:00' },
  { id: 'q4', status: 'open', task_id: 't1', asked_at: '2026-12-04T12:00:00.000+00:00' },
  { id: 'q5', status: 'dismissed', element_id: 'pay', asked_at: '2026-12-04T13:00:00.000+00:00' },
];

test('questions about an element and a task: open ones first, then the newest', () => {
  const ids = (list) => list.map((q) => q.id);
  assert.deepEqual(ids(questionsFor(questions, { elementId: 'cart' })), ['q2', 'q3', 'q1']);
  assert.deepEqual(ids(questionsFor(questions, { taskId: 't1' })), ['q4', 'q2']);
  assert.deepEqual(questionsFor(undefined, { elementId: 'cart' }), []);
  assert.deepEqual(questionsFor(questions, {}), []);
});

test('results to accept and open questions wait for the owner', () => {
  assert.deepEqual(openQuestions(questions).map((q) => q.id), ['q2', 'q4']);
  assert.equal(waitingTotal({ tasks, questions }, 'Alex'), waitingCount(tasks, 'Alex') + 2);
  assert.equal(waitingTotal({ tasks }, 'Alex'), 2);
  assert.equal(waitingTotal(undefined, 'Alex'), 0);
});

test('an arrow without a label is named by the steps it joins', () => {
  const nodes = new Map([['fulfill', { id: 'fulfill', label: 'Fulfillment' }]]);
  const labelOf = (id) => nodes.get(id)?.label || id;
  assert.equal(elementName({ id: 'e-sms', source: 'fulfill', target: 'sms' }, labelOf), 'Fulfillment → sms');
  assert.equal(elementName({ id: 'e-ok', label: 'Accepted', source: 'fulfill', target: 'sms' }, labelOf), 'Accepted');
  assert.equal(elementName({ id: 'fulfill', label: 'Fulfillment' }), 'Fulfillment');
  assert.equal(elementName({ id: 'gone' }), 'gone');
});

test('a mention is answered only by a reply in its thread', () => {
  const events = [
    { event: 'task_comment', task_id: 'a', comment_id: 'c1', actor: 'Alex', mentions: ['Codex', 'Claude'],
      mention_states: { Claude: { state: 'seen' } } },
    { event: 'task_comment', task_id: 'a', comment_id: 'c2', actor: 'Codex', comment: 'log' },
    { event: 'task_comment', task_id: 'b', comment_id: 'c3', actor: 'Alex', mentions: ['Codex'] },
    { event: 'task_comment', task_id: 'b', comment_id: 'c4', actor: 'Codex', reply_to: 'c3' },
  ];
  const states = mentionStates(events);
  assert.deepEqual(states.get('c1'), [['Codex', 'open'], ['Claude', 'seen']]);
  assert.deepEqual(states.get('c3'), [['Codex', 'answered']]);
  const members = [{ name: 'Codex', kind: 'agent' }, { name: 'Claude', kind: 'agent' }];
  assert.deepEqual([...openAgentMentions(events, members)], [['a', ['Codex', 'Claude']]]);
});

test('only a plain web address from server data becomes a link', () => {
  assert.equal(safeUrl('https://github.com/acme/orders/pull/7'), 'https://github.com/acme/orders/pull/7');
  assert.equal(safeUrl('http://127.0.0.1:8765/'), 'http://127.0.0.1:8765/');
  for (const value of ['javascript:alert(1)', ' https://example.com', 'data:text/html,x', '//example.com', '', null, undefined])
    assert.equal(safeUrl(value), undefined);
});
