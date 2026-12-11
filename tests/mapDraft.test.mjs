// A draft of the map (TEN-100, TEN-72): a page that draws a draft's model says so in a small label with the draft's
// title and Close, without a decision; the draft is decided on its own page, under its changes.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bundle } from './render.mjs';

let parts;
const load = async () => (parts ??= await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { MapDraftBar } from './src/ScenarioMapPage.jsx';
import { DraftDecision, DraftPreviewLabel, draftCounts, draftKinds, inTask, taskDrafts, taskLogicDraft } from './src/SystemPage.jsx';
import { draftOfTask } from './src/inbox.mjs';
import InboxPage, { DraftFacts } from './src/InboxPage.jsx';
export { React, renderToStaticMarkup, MapDraftBar, DraftDecision, DraftPreviewLabel, draftCounts, draftKinds, InboxPage, DraftFacts, inTask, taskDrafts, taskLogicDraft, draftOfTask };
`));

const proposal = (over = {}) => ({
  id: 'p1', version: 2, latest: 2, versions: [1, 2], status: 'pending', reason: 'Nowy krok startu serwera', author: 'Claude',
  changes: 2, base_revision: 7, ...over,
});

test('the map has no label while it draws the approved model', async () => {
  const { React, renderToStaticMarkup, MapDraftBar } = await load();
  const html = renderToStaticMarkup(React.createElement(MapDraftBar, { pid: 'tenetmap', data: { revision: 7, units: {} }, setDraft() {} }));
  assert.equal(html, '');
});

test('a draft on the map shows a small label with its title and Close, and no decision', async () => {
  const { React, renderToStaticMarkup, MapDraftBar } = await load();
  const html = renderToStaticMarkup(React.createElement(MapDraftBar, { pid: 'tenetmap',
    data: { revision: 7, units: {}, proposal: proposal() }, setDraft() {} }));
  assert.ok(html.includes('class="sys-draft-label"'));
  assert.ok(html.includes('Draft preview:') && html.includes('Nowy krok startu serwera'));
  assert.ok(html.includes('>Close<'));
  assert.ok(!html.includes('Approve') && !html.includes('Reject') && !html.includes('sys-draftbar'), 'no decision on the map');
  assert.ok(html.includes('#proposals'), 'the title leads to the page of the draft');
});

test('the page of a draft decides under its changes; a decided draft is read only', async () => {
  const { React, renderToStaticMarkup, DraftDecision } = await load();
  const draft = { pid: 'tenetmap', id: 'p1', version: null };
  const open = renderToStaticMarkup(React.createElement(DraftDecision, { pid: 'tenetmap',
    data: { revision: 7, proposal: proposal() }, draft, setDraft() {} }));
  assert.ok(open.includes('Approve version 2') && open.includes('Request changes') && open.includes('Reject the draft'));
  const done = renderToStaticMarkup(React.createElement(DraftDecision, { pid: 'tenetmap',
    data: { revision: 8, proposal: proposal({ status: 'approved', review: { at: '2026-12-10T01:00:00Z', reviewer: 'Arek' } }) },
    draft, setDraft() {} }));
  assert.ok(!done.includes('Approve version') && done.includes('Read only.'));
});

test('a draft names its kind and counts its changes', async () => {
  const { draftCounts, draftKinds } = await load();
  const logic = [{ address: 'w-zamowienie', type: 'diagram', change: 'changed', fields: ['unit'] }, { address: 'u-api', type: 'service', change: 'changed', fields: ['unit'] }];
  assert.deepEqual(draftKinds({ logic_source: [{ repo: 'a/b' }] }, logic), ['logic']);
  assert.deepEqual(draftKinds({}, [{ address: 'u-api', type: 'service', change: 'added' }]), ['elements']);
  assert.deepEqual(draftKinds({}, [{ address: 'z-a', type: 'assumption', change: 'added' }]), ['assumptions']);
  assert.deepEqual(draftCounts([...logic, { change: 'added' }, { change: 'removed' }]), { added: 1, changed: 2, removed: 1 });
});

test('the inbox names what a draft changes, its task and size, and leads to its page to decide', async () => {
  const { React, renderToStaticMarkup, InboxPage, DraftFacts } = await load();
  const item = { kind: 'draft', id: 'p1', project_id: 'tenetmap', label: 'Logika z gałęzi', draft_kinds: ['logic'],
    changes: 3, version: 2, task_id: 'TEN-89', task_label: 'Decyzje agenta' };
  const facts = renderToStaticMarkup(React.createElement(DraftFacts, { item }));
  assert.ok(facts.includes('Logic from the code') && facts.includes('TEN-89') && facts.includes('Decyzje agenta'));
  assert.ok(facts.includes('Version 2'));
  const inbox = { items: [item, { kind: 'triage', id: 'TEN-1', task_id: 'TEN-1', project_id: 'tenetmap', label: 'Nowe' }],
    counts: { tenetmap: 2 }, total: 2 };
  const page = renderToStaticMarkup(React.createElement(InboxPage, { inbox, current: 'tenetmap', kind: 'draft',
    busy: false, request() {}, onOpen() {} }));
  assert.ok(page.includes('Open the draft and decide') && !page.includes('Nowe'), 'opened on Drafts, without the task in Triage');
  assert.ok(!page.includes('Approve'), 'no decision in the row');
});

test('the logic of a task is its draft, decided in the task window; the inbox opens the task', async () => {
  const { React, renderToStaticMarkup, InboxPage, DraftPreviewLabel, inTask, taskDrafts, taskLogicDraft, draftOfTask } = await load();
  const drafts = [
    { id: 'm', logic_source: [{ repo: 'a/b' }] },
    { id: 'r', logic_source: [{ repo: 'a/b' }], task_id: 'SKL-1', logic_ref: 'a/b@x' },
    { id: 'e', task_id: 'SKL-1' },
    { id: 'b', logic_source: [{ repo: 'a/b' }], task_id: 'SKL-1' },
  ];
  assert.equal(taskLogicDraft(drafts, 'SKL-1')?.id, 'b', 'the branch, not another ref or a change of elements');
  assert.equal(taskLogicDraft(drafts, 'SKL-2'), null);
  assert.deepEqual(drafts.map(inTask), [false, true, true, true], 'every draft of a task is decided in the task');
  assert.deepEqual(taskDrafts(drafts, 'SKL-1').map((d) => d.id), ['b', 'r', 'e'], 'the logic of the branch first');
  const label = renderToStaticMarkup(React.createElement(DraftPreviewLabel, { pid: 'shop',
    data: { proposal: proposal({ logic_source: [{ repo: 'a/b' }], task_id: 'SKL-1' }) }, setDraft() {} }));
  assert.ok(label.includes('page=board') && label.includes('task=SKL-1') && !label.includes('#proposals'), 'the label leads to the task');
  const item = { kind: 'draft', id: 'b', project_id: 'shop', label: 'Logika', draft_kinds: ['logic'], task_id: 'SKL-1', in_task: true };
  assert.ok(draftOfTask(item) && !draftOfTask({ ...item, in_task: undefined }));
  const page = renderToStaticMarkup(React.createElement(InboxPage, { inbox: { items: [item], counts: { shop: 1 }, total: 1 },
    current: 'shop', kind: 'draft', busy: false, request() {}, onOpen() {} }));
  assert.ok(page.includes('Open the task and decide') && !page.includes('Open the draft and decide'));
});

test('the inbox names drafts by their short ID and keeps one entry for a task with its drafts', async () => {
  const { React, renderToStaticMarkup, InboxPage } = await load();
  const draft = { kind: 'draft', id: '545253e0aaaabbbbccccdddd', project_id: 'shop', label: 'Plan', draft_kinds: ['elements'] };
  const result = { kind: 'result', id: 'SKL-1', task_id: 'SKL-1', project_id: 'shop', label: 'Rabat',
    drafts: [{ id: '1b9a7270ffffeeee', draft_kinds: ['logic'] }], also: [{ kind: 'draft', id: '1b9a7270ffffeeee' }] };
  const page = renderToStaticMarkup(React.createElement(InboxPage, { inbox: { items: [draft, result], counts: { shop: 2 }, total: 2 },
    current: 'shop', kind: 'all', busy: false, request() {}, onOpen() {} }));
  // the whole ID is only in the address of the entry (its id and its link, TEN-125), never in the text
  const text = page.replace(/ (id|href)="[^"]*"/g, '');
  assert.ok(text.includes('>545253e0<') && !text.includes('545253e0aaaa'), 'the short ID of a draft');
  assert.ok(page.includes('Also waiting in this task:') && page.includes('1 draft') && page.includes('>1b9a7270<'), 'the result carries its draft');
  assert.ok(page.includes('History of the task'), 'the history of the task opens from its entry');
});

test('the steps a draft adds, changes and removes, and its drafts by task for the map', async () => {
  const { stepMarks, stepsChange, draftsByTask } = await import('../src/mapDraft.mjs');
  const step = (i, n, a, b, l) => ({ i, n, a, b, l });
  const before = [step(1, 1, 'web', 'api', 'Zamów'), step(2, 2, 'api', 'db', 'Zapisz'), step(3, 3, 'api', 'web', 'OK')];
  const after = [step(1, 1, 'web', 'api', 'Zamów'), step(2, 2, 'api', 'rabat', 'Policz rabat'), step(3, 3, 'api', 'db', 'Zapisz z rabatem'),
    step(4, 4, 'api', 'web', 'OK')];
  const { marks, removed } = stepMarks(before, after);
  assert.deepEqual([...marks], [[2, 'added'], [3, 'changed']]);
  assert.equal(removed, 0);
  assert.equal(stepMarks(before, before.slice(0, 2)).removed, 1);
  // the steps as a draft stores them, without numbers: counted for the review of the draft
  const raw = (list) => list.map(({ a, b, l }) => ({ a, b, l }));
  assert.deepEqual(stepsChange(raw(before), raw(after)), { added: 1, changed: 1, removed: 0 });
  assert.deepEqual(stepsChange(raw(before), null), { added: 0, changed: 0, removed: 3 });
  const list = draftsByTask([{ id: 'l', task_id: 'T-1', logic_source: [] }, { id: 'p', task_id: 'T-1' }, { id: 'x' }, { id: 'q', task_id: 'T-2' }]);
  assert.deepEqual(list.map((x) => [x.task_id, x.draft.id]), [['T-1', 'p'], ['T-2', 'q']], "the logic of a branch is the view Code's");
});

test('an assumption from the answer to a question reads in words in the Inbox, without JSON', async () => {
  const { React, renderToStaticMarkup, DraftFacts } = await load();
  const item = { kind: 'draft', id: 'a1', draft_kinds: ['elements'], changes: 1,
    assumption: { text: 'Rabat liczymy przed VAT.', group: 'Założenia projektu', question: 'Czy rabat liczymy przed VAT?', answer: 'Tak, przed VAT.' } };
  const html = renderToStaticMarkup(React.createElement(DraftFacts, { item }));
  for (const text of ['Rabat liczymy przed VAT.', 'Założenia projektu', 'Czy rabat liczymy przed VAT?', 'Tak, przed VAT.', 'From the question'])
    assert.ok(html.includes(text), text);
  assert.ok(!html.includes('{'), 'no JSON');
});

test('the map and the sequence list the draft of a task only in a scenario it changes (TEN-72)', async () => {
  const { draftsByTask } = await import('../src/mapDraft.mjs');
  const drafts = [
    { id: 'a', task_id: 'SKL-1', addresses: ['w-zamowienie'] },
    { id: 'b', task_id: 'SKL-3', addresses: ['u-api', 'w-koszyk', 'w-zamowienie'] },
    { id: 'c', task_id: 'SKL-5', addresses: ['u-web'] },
  ];
  assert.deepEqual(draftsByTask(drafts, 'koszyk').map((x) => x.task_id), ['SKL-3', 'SKL-5']);
  assert.deepEqual(draftsByTask(drafts, 'zamowienie').map((x) => x.task_id), ['SKL-1', 'SKL-3', 'SKL-5']);
  assert.equal(draftsByTask(drafts).length, 3, 'without a scenario every task');
});
