import assert from 'node:assert/strict';
import test from 'node:test';
import { FRAME_PAD, buildGroupFrames } from '../src/groupRegions.mjs';

function fixture(rows, expanded = ['g']) {
  const nodes = new Map(), rectangles = new Map();
  for (const [id, parent, x, y, type = 'action'] of rows) {
    nodes.set(id, { id, parent, type });
    rectangles.set(id, { x, y, width: 80, height: 40 });
  }
  return { nodes, rectangles, expandedGroups: new Set(expanded) };
}

const inside = (outer, inner) => outer.x <= inner.x && outer.y <= inner.y &&
  outer.x + outer.width >= inner.x + inner.width && outer.y + outer.height >= inner.y + inner.height;

test('a frame surrounds the title of an open group and everything inside, however deep', () => {
  const layout = fixture([
    ['g', null, 0, 0, 'group'], ['a', 'g', 20, 90], ['sub', 'g', 300, 90, 'group'], ['deep', 'sub', 320, 400],
    ['left', 'g', -220, 200], ['loose', null, 900, 0],
  ], ['g', 'sub']);
  const snapshot = structuredClone(layout);
  const frames = buildGroupFrames(layout);
  assert.deepEqual(layout, snapshot);
  assert.deepEqual(frames.map(({ id, depth }) => [id, depth]), [['g', 0], ['sub', 1]]);
  const [outer, nested] = frames.map((frame) => frame.box);
  // The top edge runs through the middle of the title, so the title sits on the outline.
  assert.equal(outer.y, 20);
  assert.equal(nested.y, 110);
  for (const id of ['a', 'left', 'deep']) {
    const { x, y, width, height } = layout.rectangles.get(id);
    assert.ok(inside(outer, { x: x - FRAME_PAD, y: y - FRAME_PAD, width: width + 2 * FRAME_PAD, height: height + 2 * FRAME_PAD }), id);
  }
  assert.ok(inside(outer, { ...nested, x: nested.x - FRAME_PAD, width: nested.width + 2 * FRAME_PAD }));
  // The whole title of the nested group lies inside the frame of its parent, and so does its frame.
  assert.ok(inside(outer, layout.rectangles.get('sub')));
  assert.ok(inside(nested, layout.rectangles.get('deep')));
  assert.ok(!inside(nested, layout.rectangles.get('a')));
  assert.ok(!inside(outer, layout.rectangles.get('loose')));
  assert.equal(outer.x, -220 - FRAME_PAD);
  assert.equal(outer.x + outer.width, 320 + 80 + 2 * FRAME_PAD);
});

test('collapsed groups, references and hidden titles get no frame, and a cycle of parents ends', () => {
  const layout = fixture([
    ['g', null, 0, 0, 'group'], ['card', 'g', 20, 90], ['ref', 'g', -900, -900],
    ['closed', null, 500, 0, 'group'], ['hidden', 'closed', 520, 90],
  ], ['g']);
  layout.nodes.get('ref').externalReference = true;
  const [frame, ...rest] = buildGroupFrames(layout);
  assert.deepEqual(rest, []);
  assert.equal(frame.id, 'g');
  assert.ok(frame.box.x >= 0 && frame.box.y >= 0);
  // A group alone still frames its title.
  layout.rectangles.delete('card');
  assert.deepEqual(buildGroupFrames(layout)[0].box, { x: 0, y: 20, width: 80, height: 20 + FRAME_PAD });
  // Without its title on this level a group has no frame.
  layout.rectangles.delete('g');
  assert.deepEqual(buildGroupFrames(layout), []);

  const loop = fixture([['a', 'b', 0, 0, 'group'], ['b', 'a', 200, 0, 'group'], ['card', 'a', 20, 90]], ['a', 'b']);
  assert.deepEqual(buildGroupFrames(loop).map((frame) => frame.id).sort(), ['a', 'b']);
});
