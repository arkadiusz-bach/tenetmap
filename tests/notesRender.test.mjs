import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { bundle } from './render.mjs';

// The agents' memory rendered to HTML: a note card, the note form, the digest of what the next agent gets, the card
// of the task window and of the element panel, the search field, and the memory page as it first renders (before
// its list arrives).
// Bundled once for every test of the file.
let parts = null;
const load = () => (parts ??= bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { PageProvider } from './src/shell/PageContext.jsx';
import NoteCard from './src/knowledge/NoteCard.jsx';
import NoteForm from './src/knowledge/NoteForm.jsx';
import { KnowledgeDigest } from './src/knowledge/KnowledgeDigest.jsx';
import KnowledgeCard from './src/knowledge/KnowledgeCard.jsx';
import NoteSearch from './src/knowledge/NoteSearch.jsx';
import TaskKnowledge from './src/knowledge/TaskKnowledge.jsx';
import ElementKnowledge from './src/knowledge/ElementKnowledge.jsx';
import MemoryPage from './src/knowledge/MemoryPage.jsx';
import { elementIndex, taskIndex } from './src/knowledge/notes.mjs';
export { React, renderToStaticMarkup, PageProvider, NoteCard, NoteForm, KnowledgeDigest, KnowledgeCard, NoteSearch, TaskKnowledge,
  ElementKnowledge, MemoryPage, elementIndex, taskIndex };
`));

const project = {
  id: 'orders',
  revision: 4,
  tasks: [{ id: 'ORD-5', label: 'Handle a payment retry', updated_at: '2026-12-01T10:00:00Z', anchors: ['pay'] }],
  nodes: [{ id: 'pay', label: 'Payment' }, { id: 'ok', label: 'Paid' }],
  edges: [{ id: 'e1', source: 'pay', target: 'ok' }],
};
const members = [{ name: 'Codex', kind: 'agent' }, { name: 'Anna', kind: 'person' }];
const nothing = () => {};
const count = (html, text) => html.split(text).length - 1;

test('a note card shows what the note says and where it belongs, its content through the safe Markdown only', async () => {
  const { React, renderToStaticMarkup, NoteCard, elementIndex, taskIndex } = await load();
  const note = {
    id: 'mem-1', projectId: 'orders', scope: 'long_term', category: 'handoff', title: 'Retries left',
    content: 'Done: **backoff**. See [the runbook](https://example.com/run).\n\n<script>alert(1)</script>\n\n<img src="x" onerror="alert(2)">',
    citations: [{ path: 'pay/retry.go', startLine: 12 }], relatedPaths: ['docs/payments.md'], tags: ['payments', 'payments', ''],
    taskId: 'ORD-5', elementId: 'pay', confidence: 'verified', status: 'resolved', pinned: true,
    createdBy: 'Codex', createdAt: '2026-12-01T10:00:00Z', updatedBy: 'Anna', updatedAt: '2026-12-02T10:00:00Z',
    drift: { status: 'drifted', commitsBehind: 4 },
  };
  const html = renderToStaticMarkup(React.createElement(NoteCard, {
    note, projectId: 'orders', projectOf: () => project, tasks: taskIndex(project), elements: elementIndex(project), members, onChanged: nothing,
    onOpenTask: nothing, onOpenElement: nothing, onOpenCode: nothing,
  }));

  assert.match(html, /class="nt-note handoff resolved"/);
  assert.match(html, /class="nt-cat handoff">.*Handoff<\/span>/);
  assert.match(html, /<h4 id="[^"]+" class="nt-note-title">Retries left<\/h4>/);
  assert.match(html, /<strong>backoff<\/strong>/);
  assert.match(html, /<a href="https:\/\/example.com\/run" target="_blank" rel="noopener noreferrer">the runbook<\/a>/);
  for (const raw of ['<script', 'onerror', 'alert(', '<img']) assert.ok(!html.includes(raw), 'raw HTML is skipped: ' + raw);
  for (const text of ['pinned', 'resolved', '4 commits since the note', 'Confidence: verified', 'Codex · edited by Anna · ',
    'Handle a payment retry', 'Payment', 'payments', 'pay/retry.go:12', 'docs/payments.md']) {
    assert.ok(html.includes(text), text);
  }
  assert.match(html, /<code>ORD-5<\/code>/);
  // The element of the note opens in the System, and its button says so.
  assert.match(html, /<button type="button" class="nt-link" title="Show in the System"><svg[^>]*>.*?<\/svg> <span class="nt-link-text">Payment<\/span><\/button>/);
  assert.match(html, /class="tavatar agent"/, 'the author is marked as an agent');
  assert.match(html, /aria-label="Actions of the note “Retries left”" aria-haspopup="menu" aria-expanded="false"/);
  assert.ok(!html.includes('Show more'), 'short content is not folded');
  assert.equal(count(html, '<span class="pg-chip-text">payments</span>'), 1, 'a tag given twice is one chip (one key)');
  // A card renders again only when its own props change: typing in the search or opening a menu of the page leaves it.
  assert.equal(NoteCard.$$typeof, Symbol.for('react.memo'));
});

test('a note with only its id and a category of a newer server still renders, without empty parts', async () => {
  const { React, renderToStaticMarkup, NoteCard } = await load();
  const html = renderToStaticMarkup(React.createElement(NoteCard, {
    note: { id: 'mem-2', category: 'runbook' }, projectId: 'orders', projectOf: () => null, tasks: new Map(), elements: new Map(), members: [],
  }));
  assert.match(html, /class="nt-note"/);
  assert.match(html, /class="nt-cat">runbook<\/span>/);
  assert.match(html, /class="nt-note-title">mem-2<\/h4>/);
  for (const part of ['nt-content', 'nt-meta', 'nt-tags', 'nt-fold', 'Expires', 'Confidence']) assert.ok(!html.includes(part), part);

  // A link to a task or an element that is gone stays readable, without a button.
  const gone = renderToStaticMarkup(React.createElement(NoteCard, {
    note: { id: 'mem-3', title: 'Old', content: 'x', taskId: 'ORD-99', elementId: 'gone', ttlExpiresAt: 'soon' }, projectId: 'orders',
    projectOf: () => project, tasks: new Map(), elements: new Map(), members: [],
  }));
  assert.match(gone, /<span class="nt-link gone">.*<code>ORD-99<\/code><\/span>/);
  assert.match(gone, /<span class="nt-link gone">.*gone<\/span><\/span>/);
  assert.ok(!gone.includes('Expires'), 'an unreadable expiry is left out');
});

test('long content folds after eight lines', async () => {
  const { React, renderToStaticMarkup, NoteCard } = await load();
  const content = Array.from({ length: 12 }, (_, i) => `- line ${i + 1}`).join('\n');
  const html = renderToStaticMarkup(React.createElement(NoteCard, {
    note: { id: 'mem-4', title: 'Long', content }, projectId: 'orders', tasks: new Map(), elements: new Map(), members: [],
  }));
  assert.ok(html.includes('line 8') && !html.includes('line 9'));
  assert.match(html, /<button type="button" class="nt-fold" aria-expanded="false">Show more<\/button>/);
});

test('the digest: nothing for nothing, only pages for pages, and every note once in the order the server gave', async () => {
  const { React, renderToStaticMarkup, KnowledgeDigest } = await load();
  const render = (knowledge) => renderToStaticMarkup(React.createElement(KnowledgeDigest, {
    knowledge, onOpenNote: nothing, onOpenPage: nothing, onOpenArtifact: nothing,
  }));
  assert.equal(render({}), '');
  assert.equal(render(undefined), '');

  const pages = render({ pages: [{ slug: 'payments', kind: 'wiki', title: 'Payments', summary: 'How we take money.', updatedAt: '' }] });
  for (const text of ['Pages', 'Payments', 'How we take money.', 'Wiki', 'title="Open the wiki page"']) assert.ok(pages.includes(text), text);
  for (const text of ['Handoffs', 'Notes', 'Artifacts']) assert.ok(!pages.includes(text), text);

  const knowledge = {
    notes: [
      { id: 'n1', category: 'architecture', title: 'Ledger first', content: 'The ledger is written before the bank call.', updatedBy: 'Anna', updatedAt: '' },
      { id: 'h1', category: 'handoff', title: 'Retry half done', content: 'Left: the **5xx** case.', taskId: 'ORD-5', updatedBy: 'Codex', updatedAt: '' },
      { id: 'n2', category: 'pitfall', title: 'Idempotency keys', content: 'Cut by the server…', truncated: true, pinned: true, updatedBy: 'Codex', updatedAt: '' },
    ],
    artifacts: [{ slug: 'flow', kind: 'reactflow', title: 'Payment flow', version: 3 }],
  };
  const html = render(knowledge);
  for (const title of ['Ledger first', 'Retry half done', 'Idempotency keys', 'Payment flow']) assert.equal(count(html, title), 1, title);
  assert.ok(html.indexOf('Handoffs') < html.indexOf('Retry half done'));
  assert.ok(html.indexOf('Retry half done') < html.indexOf('Notes'), 'handoffs come first');
  assert.ok(html.indexOf('Ledger first') < html.indexOf('Idempotency keys'), 'the other notes keep the server order');
  assert.ok(html.indexOf('Idempotency keys') < html.indexOf('Artifacts'));
  assert.equal(count(html, '>truncated<'), 1, 'only the note the server cut is marked');
  assert.equal(count(html, '>pinned<'), 1);
  assert.match(html, /<strong>5xx<\/strong>/);
  assert.ok(html.includes('React Flow · version 3'));
  assert.match(html, /class="nt-item handoff"/);
});

test('the task window and the element panel get the card; a draft element and a missing task get nothing', async () => {
  const { React, renderToStaticMarkup, PageProvider, KnowledgeCard, TaskKnowledge, ElementKnowledge } = await load();
  const h = React.createElement;
  const value = { pid: 'orders', openPage: nothing };
  const render = (node) => renderToStaticMarkup(h(PageProvider, { value }, node));

  const task = render(h(TaskKnowledge, { project, task: project.tasks[0] }));
  assert.match(task, /<section class="cu-card nt-card" aria-labelledby="[^"]+"><div class="cu-card-head"><h4 id="[^"]+" tabindex="-1">/);
  for (const text of ['What the next agent will get', 'Reading what agents get…', 'Add a note for the next person or agent',
    'All notes for this task']) {
    assert.ok(task.includes(text), text);
  }
  assert.equal(render(h(TaskKnowledge, { project, task: null })), '');

  const element = render(h(ElementKnowledge, { project, element: project.nodes[0] }));
  assert.match(element, /<section class="nt-card panel" aria-labelledby="[^"]+"><h4 id="[^"]+" tabindex="-1" class="nt-card-title">/);
  assert.ok(element.includes('All notes for this element'));
  assert.equal(render(h(ElementKnowledge, { project, element: { id: 'draft-1', label: 'New' } })), '');

  // The card itself lives in its own file; its heading takes the focus when the button that had it goes away.
  const card = render(h(KnowledgeCard, {
    variant: 'task', projectId: 'orders', project, subject: { task: 'ORD-5' }, newNote: { category: 'handoff', taskId: 'ORD-5' },
    emptyText: 'Nothing yet.', allLabel: 'All notes for this task', allParams: { for_task: 'ORD-5' },
  }));
  assert.match(card, /<div class="cu-card-head"><h4 id="[^"]+" tabindex="-1">/);
});

test('the note form starts from the values it is given, and cannot be sent empty', async () => {
  const { React, renderToStaticMarkup, NoteForm } = await load();
  const html = renderToStaticMarkup(React.createElement(NoteForm, {
    project, compact: true, initial: { category: 'handoff', taskId: 'ORD-5' }, submitLabel: 'Add the note', onSubmit: nothing, onCancel: nothing,
  }));
  assert.match(html, /class="nt-form compact"/);
  for (const text of ['Handoff', 'ORD-5 · Handle a payment retry', 'No System element', 'rows="3"', 'placeholder="Tags separated by commas"',
    'aria-label="Category of the note: Handoff"', 'aria-label="Linked task: ORD-5"', 'aria-label="Linked System element: No System element"']) {
    assert.ok(html.includes(text), text);
  }
  assert.match(html, /<button type="submit" class="btn small primary" disabled="">Add the note<\/button>/);

  const unknown = renderToStaticMarkup(React.createElement(NoteForm, {
    project, initial: { category: 'runbook', title: 'T', content: 'C', elementId: 'e1' }, submitLabel: 'Save', onSubmit: nothing, onCancel: nothing,
  }));
  assert.ok(unknown.includes('runbook') && unknown.includes('aria-label="Linked System element: Payment → Paid"'));
  assert.match(unknown, /<button type="submit" class="btn small primary">Save<\/button>/);
});

test('the memory page starts with the filter of its address as a chip that removes itself', async () => {
  const { React, renderToStaticMarkup, PageProvider, MemoryPage } = await load();
  const h = React.createElement;
  const value = { project, members, pid: 'orders', openPage: nothing, openTask: nothing, openElement: nothing };
  const render = (params) => renderToStaticMarkup(h(PageProvider, { value }, h(MemoryPage, { params, projectId: 'orders' })));

  const html = render({ for_task: 'ORD-5' });
  for (const text of ['<h2 class="pg-title">Memory</h2>', 'New note', 'Status: Active', 'Category: All categories', 'Scope: All',
    'aria-label="Remove Task ORD-5"', 'Loading the notes…', 'aria-label="Search the notes"']) {
    assert.ok(html.includes(text), text);
  }
  const element = render({ for_element: 'e1' });
  assert.ok(element.includes('Payment → Paid') && element.includes('aria-label="Remove System element Payment → Paid"'));
  assert.ok(!render({}).includes('pg-chip-remove'), 'no chip without a filter in the address');
});

test('a poll that changed nothing a card shows leaves the memory cards alone, and the list is read again while the page is open', () => {
  const memory = readFileSync(new URL('../src/knowledge/MemoryPage.jsx', import.meta.url), 'utf8');
  // The indexes follow the names the cards read (the revision moves only with a published map, not with tasks).
  assert.match(memory, /const links = useMemo\(\(\) => linksKey\(project\), \[project\]\);/);
  assert.match(memory, /const tasks = useMemo\(\(\) => taskIndex\(project\), \[links\]\);/);
  assert.match(memory, /const elements = useMemo\(\(\) => elementIndex\(project\), \[links\]\);/);
  assert.match(memory, /const cardMembers = useMemo\(\(\) => members, \[JSON\.stringify\(members\)\]\);/);
  // The edit form gets the newest project through the page's ref, not as a prop that changes with each poll.
  assert.match(memory, /const projectOf = useCallback\(\(\) => latest\.current\.project, \[\]\);/);
  assert.match(memory, /<NoteCard note=\{note\} projectId=\{projectId\} projectOf=\{projectOf\} tasks=\{tasks\} elements=\{elements\} members=\{cardMembers\}/);
  // What agents write meanwhile shows: the list is read when the tab comes back and every half minute while in view.
  assert.match(memory, /listenForWake\(\(\) => setWakes\(\(count\) => count \+ 1\), \{ every: NOTES_REFRESH_MS \}\)/);
  assert.match(memory, /setList\(\(shown\) => wokenList\(shown, key, notes\)\)/);
  // A refused edit (someone changed the note meanwhile) has the list read again, so the card shows the newest note.
  const card = readFileSync(new URL('../src/knowledge/NoteCard.jsx', import.meta.url), 'utf8');
  assert.match(card, /updateNote\(projectId, note\.id, changes, opened\.updatedAt\)/);
  assert.match(card, /if \(failure\?\.status === 409\) onChanged\?\.\(note\.id\);/);
});

test('the search field of the memory page starts empty and names itself', async () => {
  const { React, renderToStaticMarkup, NoteSearch } = await load();
  const html = renderToStaticMarkup(React.createElement(NoteSearch, { onSearch: nothing }));
  assert.match(html, /^<input type="search" class="nt-search" placeholder="Search the notes" aria-label="Search the notes" value=""\/>$/);
});
