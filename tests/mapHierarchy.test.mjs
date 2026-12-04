import assert from 'node:assert/strict';
import test from 'node:test';
import { hierarchyOf, tasksByNode } from '../src/mapHierarchy.mjs';

test('tree task counts use only direct node anchors and count a shared task once per node', () => {
  const { index } = hierarchyOf([
    { id: 'map', type: 'diagram' },
    { id: 'group', parent: 'map', type: 'group' },
    { id: 'step', parent: 'group', type: 'action' },
  ]);
  const shared = { id: 'both', anchors: ['step', 'map', 'edge', 'step'] };
  const nested = { id: 'nested', anchors: ['step'] };
  const tasks = [shared, nested, { id: 'loose' }, { id: 'edge-only', anchors: ['edge'] }];

  assert.deepEqual(tasksByNode(index, tasks), new Map([
    ['map', [shared]],
    ['step', [shared, nested]],
  ]));
});
