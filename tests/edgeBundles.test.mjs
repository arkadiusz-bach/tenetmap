import assert from 'node:assert/strict';
import test from 'node:test';
import { areaWires, bundleWires } from '../src/edgeBundles.mjs';

// An arrow as the map draws it: between visible ends, which differ from its real ends when a group hides them.
const wire = (id, source, target, realSource = source, realTarget = target, more = {}) => ({
  key: id,
  source,
  target,
  item: { id, source: realSource, target: realTarget },
  state: '',
  text: id,
  ...more,
});

test('arrows hidden in collapsed groups between the same two cards are one line with their count', () => {
  const single = wire('lone', 'A', 'card', 'a3', 'card');
  const plain = wire('plain', 'card', 'other');
  const result = bundleWires([
    wire('e1', 'A', 'B', 'a1', 'b1'),
    plain,
    wire('e2', 'A', 'B', 'a2', 'b1'),
    wire('e3', 'B', 'A', 'b2', 'a1'),
    single,
  ]);
  assert.equal(result.length, 3);
  const [bundle] = result;
  assert.equal(bundle.key, 'bundle/A/B');
  assert.deepEqual([bundle.source, bundle.target, bundle.both, bundle.text], ['A', 'B', true, '3']);
  assert.deepEqual(bundle.bundle.map((entry) => entry.item.id), ['e1', 'e2', 'e3']);
  // An arrow between two visible cards and a single hidden arrow stay as they are.
  assert.equal(result[1], plain);
  assert.equal(result[2], single);
});

test('the line points the way most of its arrows go, and one way when they all agree', () => {
  const [back] = bundleWires([
    wire('e1', 'A', 'B', 'a1', 'b1'),
    wire('e2', 'B', 'A', 'b1', 'a1'),
    wire('e3', 'B', 'A', 'b2', 'a2'),
  ]);
  assert.deepEqual([back.source, back.target, back.both], ['B', 'A', true]);
  const [oneWay] = bundleWires([wire('e1', 'B', 'A', 'b1', 'a1'), wire('e2', 'B', 'A', 'b2', 'a1')]);
  assert.deepEqual([oneWay.key, oneWay.source, oneWay.target, oneWay.both], ['bundle/B/A', 'B', 'A', false]);
});

test('parallel arrows between visible cards and earlier routes of a draft are never joined', () => {
  const wires = [
    wire('e1', 'x', 'y'),
    wire('e2', 'x', 'y'),
    wire('before/e3', 'A', 'B', 'a1', 'b1', { former: true }),
    wire('e3', 'A', 'B', 'a1', 'b2'),
  ];
  assert.deepEqual(bundleWires(wires), wires);
});

test('a draft that changes some arrows of a line marks the line as edited', () => {
  const added = (id) => wire(id, 'A', 'B', 'a1', id, { state: 'added' });
  assert.equal(bundleWires([added('b1'), added('b2')])[0].state, 'added');
  assert.equal(bundleWires([added('b1'), wire('e2', 'A', 'B', 'a1', 'b2')])[0].state, 'edited');
});

test('from far away one line joins each pair of areas that any arrow joins', () => {
  const area = { a1: 'A', a2: 'A', b1: 'B', b2: 'B', rule: 'Rules', lone: 'lone' };
  const edges = [
    { id: 'e1', source: 'a1', target: 'b1' },
    { id: 'e2', source: 'b2', target: 'a1' },
    { id: 'e3', source: 'a2', target: 'b2' },
    { id: 'inside', source: 'a1', target: 'a2' },
    { id: 'gone', source: 'a1', target: 'hidden' },
    { id: 'link', source: 'lone', target: 'rule', relation: 'assumption' },
  ];
  assert.deepEqual(areaWires(edges, (id) => area[id]), [
    { key: 'area/A/B', source: 'A', target: 'B', both: true, count: 3, reference: false },
    { key: 'area/lone/Rules', source: 'lone', target: 'Rules', both: false, count: 1, reference: true },
  ]);
});
