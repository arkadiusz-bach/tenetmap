// A draft of the map on the System map (TEN-100, TEN-64): the page that draws a draft's model says so with the bar of
// the draft, its version, the decision and Close the preview.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { bundle } from './render.mjs';

let parts;
const load = async () => (parts ??= await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { MapDraftBar } from './src/ScenarioMapPage.jsx';
export { React, renderToStaticMarkup, MapDraftBar };
`));

const proposal = (over = {}) => ({
  id: 'p1', version: 2, latest: 2, versions: [1, 2], status: 'pending', reason: 'Nowy krok startu serwera', author: 'Claude',
  changes: 2, base_revision: 7, ...over,
});

test('the map has no bar while it draws the approved model', async () => {
  const { React, renderToStaticMarkup, MapDraftBar } = await load();
  const html = renderToStaticMarkup(React.createElement(MapDraftBar, { pid: 'tenetmap', data: { revision: 7, units: {} },
    draft: null, setDraft() {} }));
  assert.equal(html, '');
});

test('a draft on the map shows its bar with the reason, the version, the decision and Close the preview', async () => {
  const { React, renderToStaticMarkup, MapDraftBar } = await load();
  const html = renderToStaticMarkup(React.createElement(MapDraftBar, { pid: 'tenetmap',
    data: { revision: 7, units: {}, proposal: proposal() }, draft: { pid: 'tenetmap', id: 'p1', version: null }, setDraft() {} }));
  assert.ok(html.includes('class="sys-draftbar"'));
  assert.ok(html.includes('Nowy krok startu serwera'));
  assert.ok(html.includes('sys-draft-close') && html.includes('Close the preview'));
  assert.ok(html.includes('Approve version 2') && html.includes('Reject the draft'));
  assert.ok(html.includes('The map shows the System as this draft would leave it.'), 'the map says whose model it draws');
});

test('a decided draft stays marked on the map, read only, until the preview is closed', async () => {
  const { React, renderToStaticMarkup, MapDraftBar } = await load();
  const html = renderToStaticMarkup(React.createElement(MapDraftBar, { pid: 'tenetmap',
    data: { revision: 8, units: {}, proposal: proposal({ status: 'approved', review: { at: '2026-12-10T01:00:00Z', reviewer: 'Arek' } }) },
    draft: { pid: 'tenetmap', id: 'p1', version: null }, setDraft() {} }));
  assert.ok(html.includes('sys-draft-close'));
  assert.ok(!html.includes('Approve version'), 'no decision on a decided draft');
  assert.ok(html.includes('Read only.'));
});
