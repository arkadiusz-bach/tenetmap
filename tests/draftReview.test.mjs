// The review of a draft (TEN-125, TEN-134): the mark of a draft read on an older revision of the project, the row of a
// draft in the inbox with its link, the decision card on the draft's page, and the heading of a draft. Each rule has
// its own test, rendered on the server as the app renders it.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { bundle } from './render.mjs';

let parts;
const load = async () => (parts ??= await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { DraftDecision, StaleBase, TaskDraft } from './src/SystemPage.jsx';
import InboxPage, { DraftFacts, DraftMarks } from './src/InboxPage.jsx';
export { React, renderToStaticMarkup, DraftDecision, StaleBase, TaskDraft, InboxPage, DraftFacts, DraftMarks };
`));

const render = async (name, props) => {
  const p = await load();
  return p.renderToStaticMarkup(p.React.createElement(p[name], props));
};

const proposal = (over = {}) => ({
  id: 'p1', version: 2, latest: 2, versions: [1, 2], status: 'pending', reason: 'Nowy krok startu serwera', author: 'Claude',
  changes: 2, base_revision: 7, ...over,
});

// --- 6. StaleBase -------------------------------------------------------------------------------------------------

test('a draft read on an older revision is marked stale only while it waits for a decision, and never a logic draft', async () => {
  const stale = (draft, revision = 9) => render('StaleBase', { draft, revision });
  for (const status of ['pending', 'changes_requested']) {
    const html = await stale(proposal({ status }));
    assert.ok(html.includes('sys-draft-stale') && html.includes('Old base: revision 7, project at 9'), status + ' is marked');
  }
  for (const status of ['approved', 'rejected']) assert.equal(await stale(proposal({ status })), '', status + ' is not marked');
  assert.equal(await stale(proposal({ logic_source: [{ repo: 'a/b' }] })), '', 'a logic draft is not marked');
  assert.equal(await stale(proposal(), 7), '', 'a draft on the current revision is not marked');
});

// --- 7. The inbox row of a draft ----------------------------------------------------------------------------------

const draftItem = (over = {}) => ({
  kind: 'draft', id: 'p1', project_id: 'tenetmap', label: 'Nowy krok startu serwera', draft_kinds: ['elements'],
  changes: 2, version: 1, task_id: 'TEN-89', ...over,
});

test('the row of a draft shows the stale chip and the trash chip from the facts of the entry', async () => {
  const plain = await render('DraftFacts', { item: draftItem({ base_revision: 7, revision: 7 }) });
  assert.ok(!plain.includes('inbox-chip stale') && !plain.includes('inbox-chip trashed'), 'nothing to mark');
  const stale = await render('DraftFacts', { item: draftItem({ base_revision: 7, revision: 9 }) });
  assert.ok(stale.includes('inbox-chip stale') && stale.includes('Old base: revision 7, project at 9'));
  assert.ok(!stale.includes('inbox-chip trashed'));
  const trashed = await render('DraftFacts', { item: draftItem({ task_deleted: true }) });
  assert.ok(trashed.includes('inbox-chip trashed') && trashed.includes('Task in the trash'));
  assert.ok(!trashed.includes('inbox-chip stale'));
});

const inboxOf = (items) => ({ items, counts: { tenetmap: items.length }, total: items.length });
const page = (props) => render('InboxPage', { current: 'tenetmap', busy: false, request() {}, onOpen() {}, ...props });

test('the row of a draft has its own id and a link that opens the inbox on this entry', async () => {
  const html = await page({ inbox: inboxOf([draftItem()]), kind: 'draft' });
  assert.ok(html.includes('id="inbox-tenetmap:draft:p1"'), 'the row is found by its key');
  const link = /<a class="inbox-link" href="([^"]+)"/.exec(html)?.[1];
  assert.ok(link, 'the row has a link');
  const q = new URLSearchParams(link.replaceAll('&amp;', '&').replace(/^\?/, ''));
  assert.equal(q.get('project'), 'tenetmap');
  assert.equal(q.get('page'), 'inbox');
  assert.equal(q.get('item'), 'tenetmap:draft:p1');
});

test('the entry the address names is marked and shown even when the filter or the project would hide it', async () => {
  const other = draftItem({ id: 'p2', project_id: 'crease', label: 'Szkic innego projektu' });
  const items = [draftItem(), other, { kind: 'triage', id: 'TEN-1', task_id: 'TEN-1', project_id: 'tenetmap', label: 'Nowe zadanie' }];
  // the filter Triage hides drafts; the scope This project hides the project crease
  const hidden = await page({ inbox: inboxOf(items), kind: 'triage' });
  assert.ok(!hidden.includes('Nowy krok startu serwera') && !hidden.includes('Szkic innego projektu'), 'the filter hides drafts');
  const shown = await page({ inbox: inboxOf(items), kind: 'triage', focus: 'tenetmap:draft:p1' });
  assert.match(shown, /<li class="inbox-row draft focused" id="inbox-tenetmap:draft:p1"/);
  assert.ok(!shown.includes('Szkic innego projektu'), 'only the named entry is let through');
  assert.equal((shown.match(/ focused"/g) || []).length, 1, 'one row is marked');
  const elsewhere = await page({ inbox: inboxOf(items), kind: 'triage', focus: 'crease:draft:p2' });
  assert.match(elsewhere, /<li class="inbox-row draft focused" id="inbox-crease:draft:p2"/, 'an entry of another project too');
});

// --- 8. The decision card -----------------------------------------------------------------------------------------

const decision = (p, revision = 7) => render('DraftDecision', { pid: 'tenetmap', data: { revision, proposal: p },
  draft: { pid: 'tenetmap', id: p.id, version: null }, setDraft() {} });
const buttonOf = (html, text) => [...html.matchAll(/<button[^>]*>.*?<\/button>/g)].map((m) => m[0]).find((b) => b.includes(text));

test('a waiting draft with rule changes asks for feedback in a textarea and a confirmation before Approve', async () => {
  const html = await decision(proposal({ rule_changes: [{ id: 'z-token' }] }));
  assert.ok(/<textarea[^>]*class="sys-draft-feedback"/.test(html), 'the feedback is a textarea');
  assert.ok(!/<input[^>]*sys-draft-feedback/.test(html) && !/<input[^>]*type="text"/.test(html), 'not an input');
  assert.ok(html.includes('I understand: it changes 1 binding assumption'), 'the short confirm label');
  assert.ok(/<input type="checkbox"(?![^>]*checked)/.test(html), 'the confirmation starts unchecked');
  const approve = buttonOf(html, 'Approve version 2');
  assert.ok(approve && / disabled=""/.test(approve), 'Approve waits for the confirmation');
});

test('without rule changes Approve needs no confirmation', async () => {
  const html = await decision(proposal());
  assert.ok(!html.includes('I understand'));
  const approve = buttonOf(html, 'Approve version 2');
  assert.ok(approve && !/ disabled=""/.test(approve));
});

test('Reject is a quiet text button, set apart from the main actions', async () => {
  const reject = buttonOf(await decision(proposal()), 'Reject the draft');
  assert.ok(reject && reject.includes('class="sys-decide-reject"'));
  assert.ok(!/class="[^"]*\bbtn\b/.test(reject) && !reject.includes('danger'), 'not a danger button');
});

test('the version can be chosen only when the draft has more than one', async () => {
  assert.ok(/<select aria-label="Version"/.test(await decision(proposal())), 'two versions');
  assert.ok(!(await decision(proposal({ version: 1, latest: 1, versions: [1] }))).includes('<select'), 'one version');
});

test('a draft written on an older revision is compared with the current System instead of approved', async () => {
  const html = await decision(proposal({ rule_changes: [{ id: 'z-token' }] }), 9);
  assert.ok(buttonOf(html, 'Compare with the current System'), 'the comparison');
  assert.ok(!html.includes('Approve version'), 'no Approve');
});

test('a decided draft shows who decided it, read only, without buttons', async () => {
  const html = await decision(proposal({ status: 'rejected', review: { at: '2026-12-10T01:00:00Z', reviewer: 'Arek' } }), 8);
  assert.ok(html.includes('Decided: rejected by Arek') && html.includes('Read only.'));
  assert.ok(!html.includes('<button') && !html.includes('<textarea'), 'nothing to press or write');
});

// --- 9. The heading of a draft ------------------------------------------------------------------------------------

const taskDraft = (found) => render('TaskDraft', { pid: 'tenetmap', task: { id: 'TEN-89', status: 'in_progress' },
  found: { id: 'p1abcdef99', version: 1, author: 'Claude', updated_at: '2026-12-10T01:00:00Z', ...found } });
const headOf = (html) => /<h4>(.*?)<\/h4>/.exec(html)?.[1] || '';

test('the task window heads a draft with its title and shows the whole reason under it', async () => {
  const html = await taskDraft({ title: 'Grupa Agenci', reason: 'TEN-81: decyzja. Długie uzasadnienie zmiany.' });
  assert.ok(headOf(html).includes('Grupa Agenci') && !headOf(html).includes('TEN-81'));
  assert.ok(html.includes('<p class="tld-reason">TEN-81: decyzja. Długie uzasadnienie zmiany.</p>'));
});

test('without a title the task window heads a draft with the first sentence of its reason', async () => {
  const html = await taskDraft({ reason: 'Nowy krok startu. Drugie zdanie wyjaśnia dlaczego.' });
  assert.ok(headOf(html).includes('Nowy krok startu.') && !headOf(html).includes('Drugie zdanie'));
  assert.ok(html.includes('<p class="tld-reason">Nowy krok startu. Drugie zdanie wyjaśnia dlaczego.</p>'));
  const one = await taskDraft({ reason: 'Jedno zdanie.' });
  assert.ok(headOf(one).includes('Jedno zdanie.') && !one.includes('tld-reason'), 'no repeat when the reason says nothing more');
});

// The page Proposals is built inside SystemPage, which reads the model over the network in an effect that a render on
// the server does not run; its lines that carry the rule are read from the source instead.
test('the page of a draft is titled with its heading and shows the whole reason when it says more', () => {
  const src = readFileSync(new URL('../src/SystemPage.jsx', import.meta.url), 'utf8');
  const at = src.indexOf("route === 'proposals'");
  assert.ok(at > 0, 'the route Proposals');
  const next = src.indexOf('} else if (route ===', at);
  const route = src.slice(at, next > 0 ? next : at + 6000);
  const titles = route.match(/title: t\('Draft: \{reason\}', \{ reason: ([^}]+) \}\)/g) || [];
  assert.equal(titles.length, 2, 'the page of a draft in a task and of one on its own');
  for (const title of titles) assert.ok(title.includes('reason: draftHeading(p)'), title);
  const reasons = route.match(/\{reasonBeyondHeading\(p\) && <span className="sys-draft-reason">\{p\.reason\}<\/span>\}/g) || [];
  assert.equal(reasons.length, 2, 'the whole reason under the heading on both');
});
