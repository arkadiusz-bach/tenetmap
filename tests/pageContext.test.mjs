import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle } from './render.mjs';

// The props of a page through a context (src/shell/PageContext.jsx): for the task window, the knowledge slots and
// the older pages that get only a few props of their own.
const load = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { PageProvider, usePage } from './src/shell/PageContext.jsx';
export { React, renderToStaticMarkup, PageProvider, usePage };
`);

const KEYS = ['snapshot', 'project', 'projects', 'members', 'me', 'pid', 'request', 'teamRequest', 'navigate', 'openPage',
  'openTask', 'openElement', 'openProject', 'newProject', 'busy', 'params'];
const ACTIONS = ['request', 'teamRequest', 'navigate', 'openPage', 'openTask', 'openElement', 'openProject', 'newProject'];

test('usePage reads the page props inside a PageProvider, and a frozen default that does nothing outside one', async () => {
  const { React, renderToStaticMarkup, PageProvider, usePage } = await load();
  const h = React.createElement;
  let seen = null;
  function Probe() {
    seen = usePage();
    return null;
  }

  const value = { pid: 'orders', params: { cycle: 'c2' }, openPage() {} };
  renderToStaticMarkup(h(PageProvider, { value }, h('div', null, h(Probe))));
  assert.equal(seen, value, 'the value given, as it is');

  seen = null;
  renderToStaticMarkup(h(Probe));
  assert.ok(seen, 'a default outside a provider');
  assert.deepEqual(Object.keys(seen), KEYS);
  assert.ok(Object.isFrozen(seen));
  assert.deepEqual(
    { snapshot: seen.snapshot, project: seen.project, projects: seen.projects, members: seen.members, me: seen.me, pid: seen.pid, busy: seen.busy, params: seen.params },
    { snapshot: null, project: null, projects: [], members: [], me: null, pid: '', busy: false, params: {} },
  );
  for (const list of [seen.projects, seen.members, seen.params]) assert.ok(Object.isFrozen(list));
  for (const name of ACTIONS) {
    assert.equal(typeof seen[name], 'function', name);
    assert.doesNotThrow(() => seen[name]('x', 'y', {}), name);
  }
  assert.equal(await seen.request({ action: 'update' }), null);
  assert.equal(await seen.teamRequest('/api/task', {}), null);
});
