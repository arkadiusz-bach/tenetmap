import test from 'node:test';
import assert from 'node:assert/strict';
import { makeGroupIndex, makeGroupTrails } from '../src/groupMembership.mjs';

const group = (id, label = id, parent = null) => ({ id, label, parent, type: 'group' });

test('tones are stable across renames, coordinates and input order, and distinct for up to ten siblings', () => {
  const children = Array.from({ length: 10 }, (_, i) => group('node-' + i, 'Section ' + i, 'root'));
  const nodes = [group('root'), ...children];
  const index = makeGroupIndex(nodes);
  const tones = children.map((g) => index.get(g.id).tone);
  assert.equal(new Set(tones).size, 10);
  assert.ok(tones.every((n) => Number.isInteger(n) && n >= 0 && n < 10));
  const changed = makeGroupIndex(nodes.map((n) => ({ ...n, label: n.label + ' after a change', x: 200 })).reverse());
  for (const { id } of nodes) assert.equal(changed.get(id).tone, index.get(id).tone);
  const small = makeGroupIndex(nodes.slice(0, 10));
  for (const child of children.slice(0, 9)) assert.notEqual(small.get(child.id).tone, small.get('root').tone);
});

test('when tones repeat, names remain visible and repeated titles carry their project context', () => {
  const nodes = [
    { id: 'notes', label: 'Documents', type: 'note' },
    group('billing', 'Payments', 'notes'), group('shop', 'Shop'),
    group('a', 'Tests', 'billing'), group('b', 'Tests', 'shop'),
    ...Array.from({ length: 21 }, (_, i) => group('area-' + i, 'Area ' + i, 'shop')),
  ];
  const index = makeGroupIndex(nodes);
  assert.equal(index.has('notes'), false);
  assert.equal(index.get('a').displayLabel, 'Tests · Payments');
  assert.equal(index.get('b').displayLabel, 'Tests · Shop');
  assert.equal(index.get('a').pathLabel, 'Documents › Payments › Tests');
  assert.equal(index.get('area-15').displayLabel, 'Area 15');
  const counts = Array(10).fill(0);
  for (const n of nodes.filter((n) => n.parent === 'shop')) counts[index.get(n.id).tone]++;
  assert.ok(Math.max(...counts) - Math.min(...counts) <= 1);
});

test('identical paths have distinguishable markers and incomplete hierarchies still render', () => {
  const nodes = [
    group('root', 'Project'), group('a', 'Tests', 'root'), group('b', 'Tests', 'root'),
    group('orphan', '  ', 'missing'), group('loop-a', 'A', 'loop-b'), group('loop-b', 'B', 'loop-a'),
  ];
  const index = makeGroupIndex(nodes);
  assert.notEqual(index.get('a').displayLabel, index.get('b').displayLabel);
  assert.notEqual(index.get('a').pathLabel, index.get('b').pathLabel);
  assert.equal(index.get('orphan').pathLabel, 'orphan');
  assert.equal(index.get('loop-a').pathLabel, 'B › A');
  assert.deepEqual(makeGroupIndex([...nodes].reverse()), index);
});

test('cards inherit all parent groups across ordinary nodes and diagram levels', () => {
  const nodes = [
    { id: 'card', parent: 'part', type: 'action' },
    group('part', 'Stage', 'canvas'),
    { id: 'canvas', parent: 'step', type: 'diagram' },
    { id: 'step', parent: 'map', type: 'action' },
    group('map', 'Checkout'),
    { id: 'standalone', type: 'note' },
  ];
  const index = makeGroupIndex(nodes);
  const trails = makeGroupTrails(nodes, index);
  assert.deepEqual(trails.get('card'), [index.get('map'), index.get('part')]);
  assert.strictEqual(trails.get('card')[1], index.get('part'));
  assert.strictEqual(trails.get('card'), trails.get('part'));
  assert.strictEqual(trails.get('canvas'), trails.get('step'));
  assert.strictEqual(trails.get('step'), trails.get('map'));
  assert.deepEqual(trails.get('standalone'), []);
});

test('deep ordinary branches can be indexed from the leaf without copying the inherited trail', () => {
  const nodes = [group('root')];
  for (let i = 0; i < 12000; i++) {
    nodes.push({ id: String(i), parent: nodes.at(-1).id, type: 'action' });
  }
  nodes.reverse();
  const index = makeGroupIndex(nodes);
  const trails = makeGroupTrails(nodes, index);
  assert.equal(trails.size, nodes.length);
  assert.strictEqual(trails.get('11999'), trails.get('root'));
  assert.strictEqual(trails.get('11999')[0], index.get('root'));
});

test('cycles include each reachable group once and missing parents end the trail', () => {
  const nodes = [
    { id: 'leaf', parent: 'plain', type: 'note' },
    group('a', 'Alpha', 'b'), group('b', 'Beta', 'plain'),
    { id: 'plain', parent: 'a', type: 'action' },
    { id: 'self', parent: 'self', type: 'diagram' },
    group('own', 'Separate', 'missing'),
    { id: 'orphan', parent: 'missing', type: 'action' },
  ];
  const index = makeGroupIndex(nodes);
  const trails = makeGroupTrails(nodes, index);
  assert.deepEqual(trails.get('a'), [index.get('b'), index.get('a')]);
  assert.deepEqual(trails.get('b'), [index.get('a'), index.get('b')]);
  assert.strictEqual(trails.get('plain'), trails.get('a'));
  assert.strictEqual(trails.get('leaf'), trails.get('plain'));
  assert.deepEqual(trails.get('self'), []);
  assert.deepEqual(trails.get('orphan'), []);
  assert.deepEqual(trails.get('own'), [index.get('own')]);
  assert.deepEqual(makeGroupTrails([...nodes].reverse(), index), trails);
});
