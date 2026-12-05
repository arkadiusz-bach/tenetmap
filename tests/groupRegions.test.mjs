import assert from 'node:assert/strict';
import test from 'node:test';
import { FRAME_PAD, buildGroupFrames, trailContours, trailMembers } from '../src/groupRegions.mjs';

function fixture(rows, expanded = ['g']) {
  const nodes = new Map(), rectangles = new Map();
  for (const [id, parent, x, y, type = 'action'] of rows) {
    nodes.set(id, { id, parent, type });
    rectangles.set(id, { x, y, width: 80, height: 40 });
  }
  return { nodes, rectangles, expandedGroups: new Set(expanded) };
}

test('path previews outline immediate folders or one selected ancestor, without headers', () => {
  const { rectangles } = fixture([['boot', 'start', 10, 0], ['read', 'docs', 300, 0]]);
  const cards = [['boot', ['stage', 'start']], ['read', ['stage', 'docs']]].map(([id, path]) => ({
    id, data: { membershipTrail: path.map((folder) => ({ id: folder })) },
  }));
  const direct = trailMembers(cards, false);
  const pencil = trailContours(direct, rectangles, direct.keys());
  assert.deepEqual(pencil.map((r) => r.id), ['start', 'docs']);
  assert.equal(contains(pencil[0].d, 310, 10), false);

  const all = trailMembers(cards, true);
  const [whole] = trailContours(all, rectangles, ['stage']);
  assert.ok(contains(whole.d, 20, 10) && contains(whole.d, 310, 10));
  // The empty canvas between sibling groups belongs to their parent.
  assert.ok(pencil.every(({ d }) => !contains(d, 185, 20)));
  assert.ok(contains(whole.d, 185, 20));
  assert.deepEqual(whole.box, { x: -8, y: -18, width: 406, height: 76 });
  assert.deepEqual(trailContours(all, rectangles, [null]), []);
});

// Sample the quadratic corners and count crossings using SVG's nonzero fill rule.
function contains(path, x, y) {
  let winding = 0, current, start;
  function line(next) {
    const [x0, y0] = current, [x1, y1] = next;
    if ((y0 > y) !== (y1 > y) && x0 + (y - y0) * (x1 - x0) / (y1 - y0) > x)
      winding += y1 > y0 ? 1 : -1;
    current = next;
  }
  for (const [, cmd, args] of path.matchAll(/([MLQZ])([^MLQZ]*)/g)) {
    const nums = args.split(/[, ]/).map(Number);
    if (cmd === 'M') start = current = nums;
    if (cmd === 'L') line(nums);
    if (cmd === 'Z') line(start);
    if (cmd === 'Q') {
      const [x0, y0] = current, [cx, cy, x1, y1] = nums;
      for (let i = 1; i <= 8; i++) {
        const t = i / 8, s = 1 - t;
        line([s*s*x0 + 2*s*t*cx + t*t*x1, s*s*y0 + 2*s*t*cy + t*t*y1]);
      }
    }
  }
  return winding !== 0;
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
