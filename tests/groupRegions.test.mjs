import assert from 'node:assert/strict';
import test from 'node:test';
import { buildGroupRegions, trailContours, trailMembers } from '../src/groupRegions.mjs';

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

test('one rounded outline follows the outer cards, preserving their world coordinates', () => {
  const layout = fixture([
    ['g', null, 0, 0, 'group'], ['a', 'g', -220, -80], ['b', 'g', 116, 87], ['far', 'g', 650, 0],
  ]);
  const [{ id, d }] = buildGroupRegions(layout);
  assert.equal(id, 'g');
  assert.match(d, /^M[^M]+Z$/);
  assert.ok(d.includes('Q'));
  for (const { x, y, width, height } of layout.rectangles.values()) {
    assert.ok(contains(d, x, y));
    assert.ok(contains(d, x + width, y + height));
  }
  assert.ok(contains(d, 350, 20));
  assert.ok(!contains(d, 700, -75)); // inside the bounding box but outside the hull
});

test('only visible direct members contribute; tab roots appear when no child regions are open', () => {
  const layout = fixture([
    ['g', null, 0, 0, 'group'], ['child', 'g', 10, 90, 'group'], ['deep', 'child', 500, 300],
    ['ref', 'g', -900, -900], ['loose', 'g', 50, 180],
  ], ['g', 'child']);
  layout.nodes.get('ref').externalReference = true;
  const snapshot = structuredClone(layout);
  const regions = buildGroupRegions(layout);
  assert.equal(regions.length, 2);
  const outer = regions.find((r) => r.id === 'g').d;
  assert.ok(contains(outer, 50, 110));
  assert.ok(!contains(outer, 540, 320));
  assert.ok(!contains(outer, -860, -880));
  assert.ok(contains(regions.find((r) => r.id === 'child').d, 540, 320));
  assert.deepEqual(layout, snapshot);
  const nodeParents = new Map([['child', 'g'], ['loose', 'g'], ['ref', 'unrelated']]);
  layout.rectangles.delete('g');
  const tab = { ...layout, scopeGroupId: 'g', nodeParents };
  assert.deepEqual(buildGroupRegions(tab).map((r) => r.id), ['child']);
  layout.rectangles.delete('deep');
  layout.nodes.get('child').parent = null;
  layout.nodes.get('loose').parent = null;
  tab.expandedGroups = new Set();
  const fallback = buildGroupRegions(tab);
  assert.deepEqual(fallback.map((r) => r.id), ['g']);
  assert.ok(contains(fallback[0].d, 90, 200));
  assert.ok(!contains(fallback[0].d, -860, -880));
  layout.rectangles.delete('loose');
  assert.deepEqual(buildGroupRegions(tab), []);
});
