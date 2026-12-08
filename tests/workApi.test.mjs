import test from 'node:test';
import assert from 'node:assert/strict';
import { groupWork, loadWork, workQuery } from '../src/tasks/workApi.mjs';

test('each tab asks the server for its own list', () => {
  assert.equal(workQuery('assigned', { me: 'Alex' }), 'assignee=me&open=1');
  assert.equal(workQuery('assigned', { me: 'Alex', showClosed: true }), 'assignee=me');
  // The server maps "me" for the assignee only; the name it gives the owner (snapshot.me) stands in for the creator.
  // Both tabs ask for the open tasks unless the switch shows the closed ones too, so neither list grows without end.
  assert.equal(workQuery('created', { me: 'Alex Kowalski' }), 'created_by=Alex+Kowalski&open=1');
  assert.equal(workQuery('created', { me: 'Alex', showClosed: true }), 'created_by=Alex');
  assert.equal(workQuery('created', { me: '' }), null, 'without the owner’s name there is nothing to ask yet');
});

test('the list is read from GET /api/work, and a refusal keeps the server’s message', async () => {
  const asked = [];
  const items = [{ project: { id: 'p1', name: 'Shop', key: 'SHOP' }, task: { id: 'SHOP-1' } }];
  const ok = async (url) => {
    asked.push(url);
    return { ok: true, json: async () => ({ items }) };
  };
  assert.deepEqual(await loadWork('assignee=me&open=1', ok), items);
  assert.deepEqual(asked, ['/api/work?assignee=me&open=1']);
  const refused = async () => ({ ok: false, status: 403, json: async () => ({ error: 'Only the owner sees the work across projects.' }) });
  await assert.rejects(loadWork('assignee=me', refused), /Only the owner sees the work across projects\./);
  const empty = async () => ({ ok: true, json: async () => ({}) });
  assert.deepEqual(await loadWork('assignee=me', empty), []);
});

test('the tasks are grouped by project, the projects by name, each group in the server’s order', () => {
  const shop = { id: 'p1', name: 'Shop', key: 'SHOP' };
  const atlas = { id: 'p2', name: 'Atlas', key: 'ATL' };
  const items = [
    { project: shop, task: { id: 'SHOP-3' } },
    { project: atlas, task: { id: 'ATL-1' } },
    { project: shop, task: { id: 'SHOP-1' } },
  ];
  const groups = groupWork(items);
  assert.deepEqual(groups.map((group) => group.project.id), ['p2', 'p1']);
  assert.deepEqual(groups[1].tasks.map((task) => task.id), ['SHOP-3', 'SHOP-1']);
  assert.deepEqual(groupWork([]), []);
  assert.deepEqual(groupWork(undefined), []);
});
