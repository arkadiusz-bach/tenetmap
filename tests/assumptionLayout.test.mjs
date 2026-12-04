import assert from 'node:assert/strict';
import test from 'node:test';
import { collectionAxis } from '../src/assumptionLayout.mjs';

const row = [50, 50, 178, 306, 434].map((start, index) => ({ id: index, start, extent: 58 }));

test('assumption rows retain card height and a gutter across overlapping lanes', () => {
  const axis = collectionAxis(row, 68);
  const pitch = axis.forward(178) - axis.forward(50);
  assert.ok(pitch >= 70 && pitch < 74);
  assert.equal(axis.forward(50), 50);
});

test('a saved move returns to the drop target after rebuilding the collection', () => {
  const axis = collectionAxis(row, 68);
  for (const id of [0, 2, 4]) {
    for (const target of [-75, 0, 64, 107, 215, 540]) {
      const start = Math.round(axis.unprojectMove(id, target));
      const moved = row.map((entry) => (entry.id === id ? { ...entry, start } : entry));
      assert.ok(Math.abs(collectionAxis(moved, 68).forward(start) - target) <= 0.51);
    }
  }
});
