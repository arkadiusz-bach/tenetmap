import test from 'node:test';
import assert from 'node:assert/strict';
import { popstateAction, projectToOpen, stateQuery } from '../src/address.mjs';

const pages = ['board', 'system', 'people'];

test('a move of the hash alone keeps the page as it is', () => {
  assert.deepEqual(popstateAction('?project=a&page=system', '?project=a&page=system', pages), { action: 'stay' });
});

test('a step between pages of one project changes the page without a reload', () => {
  assert.deepEqual(popstateAction('?project=a&page=board', '?project=a&page=system', pages), { action: 'page', page: 'system' });
});

test('another project, the map or a deep link rehydrate the address', () => {
  assert.equal(popstateAction('?project=a&page=board', '?project=b&page=board', pages).action, 'reload');
  assert.equal(popstateAction('?project=a&page=board', '?project=a', pages).action, 'reload');
  assert.equal(popstateAction('?project=a&page=board', '?project=a&page=board&task=t-1', pages).action, 'reload');
  assert.equal(popstateAction('?project=a&page=board', '?project=a&page=nothing', pages).action, 'reload');
});

test('an address without a project asks for the state of no project, never for a project by a fixed name', () => {
  assert.equal(stateQuery(null, null), '');
  assert.equal(stateQuery('a', null), 'project=a');
  // The generation goes back only to the question it answered.
  assert.equal(stateQuery(null, { requested_id: '', generation: 7 }), 'since=7');
  assert.equal(stateQuery('a', { requested_id: 'a', generation: 7 }), 'project=a&since=7');
  assert.equal(stateQuery('a', { requested_id: '', generation: 7 }), 'project=a');
  assert.equal(stateQuery(null, { requested_id: 'a', generation: 7 }), '');
});

test('without a project in the address the first project of the list opens', () => {
  const projects = [{ id: 'first' }, { id: 'second' }];
  assert.equal(projectToOpen({ project: null, projects, proposals: [] }, null, null), 'first');
  assert.equal(projectToOpen({ project: null, projects: [], proposals: [] }, null, null), undefined);
});

test('an open project stays, a project that is gone gives way to the first one', () => {
  const projects = [{ id: 'first' }, { id: 'second' }];
  assert.equal(projectToOpen({ project: { id: 'second' }, projects, proposals: [] }, 'second', null), undefined);
  assert.equal(projectToOpen({ project: null, projects, proposals: [] }, 'gone', null), 'first');
  assert.equal(projectToOpen({ project: null, projects: [], proposals: [] }, 'gone', null), null);
});

test('a draft of a new project keeps its address, a link to a known draft waits for the project of the draft', () => {
  const projects = [{ id: 'first' }];
  const proposals = [{ id: 'd1', project_id: 'new', status: 'pending' }, { id: 'd2', project_id: 'first', status: 'approved' }];
  assert.equal(projectToOpen({ project: null, projects, proposals }, 'new', null), undefined);
  assert.equal(projectToOpen({ project: null, projects, proposals }, null, 'd2'), undefined);
  // A link to a draft the state does not know opens the first project; the app says that the draft is missing.
  assert.equal(projectToOpen({ project: null, projects, proposals }, null, 'nothing'), 'first');
});

test('changing the execution style keeps the System view and its navigation state', () => {
  const view = '?project=tenetmap&page=system&draft=review';
  assert.deepEqual(popstateAction(view + '&flowStyle=cards', view + '&flowStyle=lanes', ['system']), { action: 'stay' });
  assert.deepEqual(popstateAction(view + '&flowStyle=cards', view.replace('review', 'another') + '&flowStyle=lanes', ['system']), { action: 'reload' });
});
