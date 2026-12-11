import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { alsoCounts, inboxKinds, inboxRowKey, inboxTime, timelineName, triageMove } from '../src/inbox.mjs';
import { bundle, quiet } from './render.mjs';

// The inbox page (src/InboxPage.jsx): the rows of several projects, the decisions on new tasks in Triage, the dates.
const page = readFileSync(new URL('../src/InboxPage.jsx', import.meta.url), 'utf8');

test('rows of two projects whose tasks share an ID keep keys of their own', () => {
  const item = (project, kind, id) => ({ project_id: project, kind, id });
  const keys = [
    item('tenetmap', 'triage', 'TEN-1'),
    item('tenetmap-docs', 'triage', 'TEN-1'),
    item('tenetmap', 'result', 'TEN-1'),
    item('tenetmap', 'triage', 'TEN-2'),
  ].map(inboxRowKey);
  assert.equal(new Set(keys).size, keys.length);
  assert.match(page, /<InboxRow key=\{inboxRowKey\(item\)\}/);
});

test('Accept and Decline of a new task in Triage send the version the row shows', () => {
  const item = { project_id: 'orders', kind: 'triage', id: 'ORD-1', task_id: 'ORD-1', updated_at: '2026-12-06T10:00:00Z' };
  assert.deepEqual(triageMove(item, 'todo'),
    { action: 'move', task_id: 'ORD-1', status: 'todo', expected_updated_at: '2026-12-06T10:00:00Z' });
  assert.deepEqual(triageMove(item, 'canceled', { feedback: 'Out of scope' }),
    { action: 'move', task_id: 'ORD-1', status: 'canceled', expected_updated_at: '2026-12-06T10:00:00Z', feedback: 'Out of scope' });
  assert.match(page, /send\('\/api\/task', triageMove\(item, status, extra\)\)/);
});

test('the date of an item is in the app\'s language, as the trash shows its dates', () => {
  const at = '2026-12-01T09:00:00Z';
  assert.match(inboxTime(at, 'pl'), /^\d{1,2}\.\d{1,2}\.2026, \d{2}:\d{2}$/);
  assert.match(inboxTime(at, 'en'), /^\d{1,2}\/\d{1,2}\/26, \d{1,2}:\d{2}[\s ][AP]M$/);
  assert.equal(inboxTime(''), '');
  assert.doesNotMatch(page, /toLocaleString\(\)/);
});

test('the empty inbox names every kind that can wait in it, Triage too', async () => {
  const { React, renderToStaticMarkup, InboxPage } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import InboxPage from './src/InboxPage.jsx';
export { React, renderToStaticMarkup, InboxPage };
`);
  const html = quiet(() => renderToStaticMarkup(React.createElement(InboxPage, {
    inbox: { items: [], counts: {}, total: 0 }, current: 'orders', busy: false, request() {}, onOpen() {},
  })));
  assert.match(html, /Drafts, results, proposed changes of tasks, questions from agents and new tasks in Triage show up here\./);
  const pl = JSON.parse(readFileSync(new URL('../locales/pl.json', import.meta.url), 'utf8'));
  assert.match(pl['Drafts, results, proposed changes of tasks, questions from agents and new tasks in Triage show up here.'], /triażu/);
});

test('one entry of a task stands for all that waits in it, and its history is named in words (TEN-72)', () => {
  const item = { kind: 'question', task_id: 'T-3', also: [{ kind: 'draft' }, { kind: 'draft' }, { kind: 'task_change' }] };
  assert.deepEqual(inboxKinds(item), ['question', 'draft', 'task_change']);
  assert.deepEqual(alsoCounts(item), [{ kind: 'task_change', count: 1 }, { kind: 'draft', count: 2 }]);
  assert.deepEqual(alsoCounts({ kind: 'result' }), []);
  assert.equal(timelineName({ event: 'draft', kind: 'logic', status: 'pending' }), 'Logic from the code · waits for a decision');
  assert.equal(timelineName({ event: 'task_comment', kind: 'decision' }), 'Decision');
  assert.equal(timelineName({ event: 'question_answered' }), 'Question answered');
  assert.equal(timelineName({ event: 'something_new' }), 'something new');
});

test('a draft is headed by its short title, or by the first sentence of its reason (TEN-125)', async () => {
  const { draftHeading, reasonBeyondHeading, staleBase, inboxItemHref, subjectsText } = await import('../src/inbox.mjs');
  assert.equal(draftHeading({ title: 'Grupa Agenci', reason: 'TEN-81, decyzja. Długie uzasadnienie.' }), 'Grupa Agenci');
  assert.equal(draftHeading({ reason: 'z-token: serwer blokuje decyzje agentów. Jedno zdanie zastąpione.' }), 'z-token: serwer blokuje decyzje agentów.');
  assert.equal(draftHeading({ label: 'x'.repeat(200) }).length, 90);
  assert.ok(reasonBeyondHeading({ reason: 'Jedno. Drugie.' }));
  assert.ok(!reasonBeyondHeading({ reason: 'Jedno zdanie.' }));
  assert.ok(staleBase({ base_revision: 27, revision: 48 }));
  assert.ok(!staleBase({ base_revision: 48, revision: 48 }));
  assert.ok(!staleBase({ base_revision: 27 }));
  assert.equal(subjectsText(['A', 'B', '+3']), 'A, B, +3');
  assert.equal(inboxItemHref({ project_id: 'tenetmap', kind: 'draft', id: 'abc' }, '?project=x&page=board&task=T-1'),
    '?project=tenetmap&page=inbox&item=tenetmap%3Adraft%3Aabc');
});
