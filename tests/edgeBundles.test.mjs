import assert from 'node:assert/strict';
import test from 'node:test';
import { areaWires } from '../src/edgeBundles.mjs';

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
