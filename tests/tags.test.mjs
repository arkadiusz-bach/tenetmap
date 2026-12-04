import test from 'node:test';
import assert from 'node:assert/strict';
import { parseTags } from '../src/tags.mjs';
import { filterMapTags, mapTagIndex } from '../src/tagFilter.mjs';
import { searchMap } from '../src/mapSearch.mjs';

test('the actor Android and the topic Android have separate keys, also for tags with the prefix', () => {
  const project = {
    nodes: [
      { id: 'group', label: 'Process' },
      { id: 'release', label: 'Release', parent: 'group', tags: ['Android'] },
      { id: 'boot', label: 'Start', parent: 'group', actors: ['Android'] },
      { id: 'prompt', label: 'Question', parent: 'group', actors: ['android', 'Customer'] },
      { id: 'legacy', label: 'An older map', tags: ['\u0000ACTOR:Android'] },
    ],
    edges: [
      { id: 'visible', source: 'boot', target: 'prompt' },
      { id: 'hidden', source: 'release', target: 'boot' },
    ],
  };
  const index = mapTagIndex(project, []);
  const [android, customer] = index.actorKeys;
  assert.equal(index.actorKeys.size, 2);
  assert.equal(index.labels.get(android), 'Android');
  assert.equal(index.labels.get(customer), 'Customer');
  assert.equal(index.labels.get('android'), 'Android');
  assert.notEqual(android, 'android');
  assert.notEqual(android, '\u0000actor:android');
  assert.ok(!index.actorKeys.has('android'));
  const actors = filterMapTags(project, index, [android]);
  assert.deepEqual(actors.nodes.map((n) => n.id), ['group', 'boot', 'prompt']);
  assert.deepEqual(actors.edges, [project.edges[0]]);
  assert.deepEqual(filterMapTags(project, index, ['android']).nodes.map((n) => n.id), ['group', 'release']);
  assert.deepEqual(filterMapTags(project, index, ['\u0000actor:android']).nodes.map((n) => n.id), ['legacy']);
});

test('search shows where it matched and puts the name, actor and tag before the description', () => {
  const elements = [
    { id: 'doc', label: 'Document', description: 'Android and Customer' },
    { id: 'group', label: 'Stage' },
    { id: 'tag', label: 'Platform', tags: ['Android'], parent: 'group' },
    { id: 'actor', label: 'Show the cart', actors: ['Android', 'Customer'], tags: ['Android'], parent: 'group' },
    { id: 'name', label: 'Android TV', actors: ['Android'] },
  ];
  const nodes = new Map(elements.map((n) => [n.id, n]));
  const { results, matchingIds } = searchMap(elements, nodes, 'Project', ' aNdRoId ');
  assert.deepEqual(results.map((r) => [r.id, r.field, r.hit]), [
    ['name', 'Name', 'Android'],
    ['actor', 'Actor', 'Android'],
    ['tag', 'Tag', 'Android'],
    ['doc', 'Description', 'Android'],
  ]);
  assert.equal(results[1].path, 'Project › Stage');
  assert.ok(matchingIds.has('group'));
  assert.equal(searchMap(elements, nodes, 'Project', 'customer').results[0].field, 'Actor');
});

test('the filter keeps linked subdiagrams, their content and the path to a nested match', () => {
  const project = {
    nodes: [
      { id: 'rules', type: 'group', label: 'General assumptions', tags: ['Checkout'] },
      { id: 'start', type: 'diagram', label: 'Checkout flow', tags: ['checkout'] },
      { id: 'logic', parent: 'start', label: 'Logic', tags: ['Logic'] },
      { id: 'another', parent: 'start', label: 'Another step' },
      { id: 'other', label: 'Out of scope' },
    ],
    edges: [{ id: 'link', source: 'rules', target: 'start' }, { id: 'hidden', source: 'other', target: 'logic' }],
  };
  const index = mapTagIndex(project, []);
  const filtered = filterMapTags(project, index, ['checkout']);
  assert.deepEqual(filtered.nodes.map((n) => n.id), ['rules', 'start', 'logic', 'another']);
  assert.deepEqual(filtered.edges.map((e) => e.id), ['link']);
  assert.deepEqual(filterMapTags(project, index, ['logic']).nodes.map((n) => n.id), ['start', 'logic']);
  assert.deepEqual(filterMapTags(project, index, ['assumptions']).nodes.map((n) => n.id), ['rules']);
  assert.equal(filterMapTags(project, index, []), project);
});

test('empty entries and a different case do not make more tags', () => {
  assert.deepEqual(parseTags(' , Project A, ŻÓŁĆ, project a, ,żółć,UI'), ['Project A', 'ŻÓŁĆ', 'UI']);
  assert.deepEqual(parseTags(' , '), []);
});

test('the limits count distinct tags and Unicode characters', () => {
  const full = Array.from({ length: 32 }, (_, i) => String(i));
  assert.deepEqual(parseTags([...full, '0'].join(',')), full);
  assert.throws(() => parseTags([...full, 'one more'].join(',')), /32/);
  assert.deepEqual(parseTags('🟢'.repeat(48)), ['🟢'.repeat(48)]);
  assert.throws(() => parseTags('🟢'.repeat(49)), /48/);
});
