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
import { DraftDecision, DraftPreviewLabel, draftCounts, draftKinds } from './src/SystemPage.jsx';
export { React, renderToStaticMarkup, MapDraftBar, DraftDecision, DraftPreviewLabel, draftCounts, draftKinds };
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
