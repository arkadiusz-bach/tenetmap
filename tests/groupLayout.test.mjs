import assert from 'node:assert/strict';
import test from 'node:test';
import { groupLayout } from '../src/groupLayout.mjs';

const item = (id, x, y, parent, type = 'action') => ({ id, x, y, parent, type, label: id });
const fixtures = [
  item('first', 100, 200, null, 'group'),
  item('second', 950, 200, null, 'group'),
  item('left', -370, -250, 'first'),
  item('right', 700, 280, 'first'),
  item('nested', 18, 50, 'second', 'group'),
  item('n1', 10, 10, 'nested'),
  item('n2', 480, 25, 'nested'),
];
function layout(items, closed = [], compact = false, assumptions = compact) {
  const nodes = new Map(items.map((n) => [n.id, n]));
  const children = new Map();
  for (const n of items) {
    if (!children.has(n.parent)) children.set(n.parent, []);
    children.get(n.parent).push(n.id);
  }
  return groupLayout(
    nodes,
    children,
    new Set(closed),
    { compactGroups: compact, compactAssumptions: assumptions },
    (n, expanded) => ({ width: 212, height: expanded ? 38 : 58 }),
  );
}
test('an open group is a fixed header independent of remote members in all directions', () => {
  for (const compact of [false, true]) {
    const before = layout(fixtures, [], compact);
    const moved = fixtures.map((n) => (n.id === 'left' ? { ...n, x: 12000, y: 8000 } : n));
    const after = layout(moved, [], compact);
    for (const id of ['first', 'second', 'nested']) {
      assert.deepEqual(after.rectangles.get(id), before.rectangles.get(id));
      assert.equal(after.rectangles.get(id).height, 38);
      assert.equal(after.rectangles.get(id).width, 212);
    }
    assert.ok(after.rectangles.get('left').x > after.rectangles.get('first').x + 212);
    if (!compact)
      assert.deepEqual(before.rectangles.get('first'), { x: 100, y: 200, width: 212, height: 38 });
  }
});
test('folding a nested group redirects hidden members to its visible header', () => {
  const inner = layout(fixtures, ['nested']);
  assert.equal(inner.visible.get('n1'), 'nested');
  assert.equal(inner.rectangles.has('n2'), false);
  assert.equal(inner.rectangles.get('nested').x, inner.rectangles.get('second').x + 18);
  const outer = layout(fixtures, ['second', 'nested']);
  assert.equal(outer.visible.get('n1'), 'second');
  assert.equal(outer.rectangles.has('nested'), false);
});

test('moving an expanded header through another lane lands at the indicated position', () => {
  const view = layout(fixtures, [], true);
  const old = view.rectangles.get('second');
  const axes = view.collectionAxes.get('second');
  for (const [dx, dy] of [
    [-60, 180],
    [250, 350],
    [-950, -400],
  ]) {
    const x = Math.round(axes.x.unprojectMove('second', old.x + dx));
    const y = Math.round(axes.y.unprojectMove('second', old.y + dy));
    const moved = fixtures.map((n) => (n.id === 'second' ? { ...n, x, y } : n));
    const rebuilt = layout(moved, [], true).rectangles;
    assert.ok(Math.abs(rebuilt.get('second').x - old.x - dx) <= 0.51);
    assert.ok(Math.abs(rebuilt.get('second').y - old.y - dy) <= 0.51);
    assert.equal(rebuilt.get('nested').x - rebuilt.get('second').x, view.rectangles.get('nested').x - old.x);
  }
});

const stages = [
  item('order', 60, 225, null, 'group'), item('cart', 60, 2227, null, 'group'),
  item('payment', 60, 3755, null, 'group'), item('shipping', 60, 6949, null, 'group'),
  item('returns', 60, 7773, null, 'group'), { ...item('notes', 1180, 225, null, 'group'), label: 'General assumptions' },
];
const steps = stages.slice(0, 5).flatMap(({id}, i) =>
  Array.from({length: [2, 4, 4, 2, 4][i]}, (_, j) => item(id + j, 22, 50 + 352*j, id, 'group')));
const actions = steps.flatMap(({id}) => [
  item(id + 'a', 18, 46, id), item(id + 'b', 756, 168, id),
]);
const tree = [...stages, ...steps, ...actions, item('note', 55, 60, 'notes')];
const flowLayout = (items, folded = []) => layout(items, folded, true, false);

test('a process column reserves its visible subtrees and keeps the separate assumptions lane nearby', () => {
  for (const folded of [[], ['notes'], steps.map(n => n.id), ['cart', 'shipping', steps[0].id]]) {
    const {rectangles} = flowLayout(tree, folded);
    const subtree = (id) => [...rectangles].filter(([key]) => key.startsWith(id)).map(([, r]) => r);
    for (let i = 0; i < 4; i++) {
      const current = subtree(stages[i].id);
      const next = rectangles.get(stages[i+1].id);
      const gap = next.y - Math.max(...current.map(r => r.y + r.height));
      assert.ok(gap >= 51 && gap < 140, 'vertical gap was ' + gap);
    }
    const notes = rectangles.get('notes');
    const right = Math.max(...stages.slice(0,5).flatMap(({id}) => subtree(id).map(r => r.x + r.width)));
    assert.ok(notes.x - right >= 63 && notes.x - right < (folded.length ? 100 : 150));
    assert.equal(notes.y, rectangles.get('order').y);
  }
  // With a manually remote card there is insufficient space for packing.
  // Stop shortening its lane gap once the original anchor distance is reached.
  const scattered = tree.map(n => n.id === 'payment0a' ? {...n, y: 12000} : n);
  const {rectangles} = flowLayout(scattered);
  assert.ok(rectangles.get('shipping').y - rectangles.get('payment').y <= 6949 - 3755);
});

test('independent axes and two-dimensional drops land on a moved group header', () => {
  const withNegative = tree.map(n => n.id === 'cart0b' ? {...n, x: -180, y: -230} : n);
  for (const [id, dx, dy] of [
    ['cart', 0, -1800], ['order', 0, 1800], ['order', -600, -950], ['notes', -560, -750],
    ['order1', 42, -60], ['payment2', 0, -42], ['cart0', 40, -1500],
  ]) {
    const previous = flowLayout(withNegative);
    const r = previous.rectangles.get(id), axes = previous.collectionAxes.get(id);
    const node = withNegative.find(n => n.id === id);
    const next = axes.unprojectPosition(id, {x: dx, y: dy});
    if (dx === 0) {
      const rawY = axes.y.unprojectMove(id, axes.y.forward(node.y) + dy);
      assert.ok(Math.abs(next.y - rawY) < 0.001);
    }
    const changed = withNegative.map(n => n.id === id ? {...n, x: Math.round(next.x), y: Math.round(next.y)} : n);
    const after = flowLayout(changed).rectangles.get(id);
    assert.ok(Math.abs(after.x - r.x - dx) <= 0.51, id + ' x: ' + (after.x - r.x - dx));
    assert.ok(Math.abs(after.y - r.y - dy) <= 0.51, id + ' y: ' + (after.y - r.y - dy));
  }
});

test('manual grids, horizontal groups and small maps keep their stored anchor positions', () => {
  const square = [
    item('a', -300, -70, null, 'group'), item('b', 400, -70, null, 'group'),
    item('c', -300, 600, null, 'group'), item('d', 400, 600, null, 'group'),
  ];
  for (const [items, compact] of [[square, true], [square.slice(0, 2), true], [stages, false]]) {
    const {rectangles} = layout(items, [], compact, false);
    for (const {id, x, y} of items) {
      assert.equal(rectangles.get(id).x, x);
      assert.equal(rectangles.get(id).y, y);
    }
  }
});

test('folded groups in a five-column gallery retain their grid while empty bands shrink', () => {
  const groups = Array.from({ length: 20 }, (_, i) =>
    item('group-' + i, 100 + i % 5 * 4200, 100 + Math.floor(i / 5) * 3200, null, 'group'));
  const all = [...groups, ...groups.map(g => item('card-' + g.id, 100, 50, g.id))];
  const view = flowLayout(all, groups.map(g => g.id));
  const rects = groups.map(g => view.rectangles.get(g.id));
  assert.ok(rects[4].x - rects[0].x < 1650);
  assert.ok(rects[15].y - rects[0].y < 650);
  for (let i = 0; i < rects.length; i++) {
    assert.equal(rects[i].x, rects[i % 5].x);
    assert.equal(rects[i].y, rects[i - i % 5].y);
    if (i % 5) assert.ok(rects[i].x - rects[i - 1].x >= 212 + 63);
    if (i >= 5) assert.ok(rects[i].y - rects[i - 5].y >= 58 + 51);
  }
  const id = groups[6].id, delta = {x: 155, y: -290};
  const moved = view.collectionAxes.get(id).unprojectPosition(id, delta);
  const updated = all.map(n => n.id === id ? {...n, x: Math.round(moved.x), y: Math.round(moved.y)} : n);
  const after = flowLayout(updated, groups.map(g => g.id)).rectangles.get(id);
  assert.ok(Math.abs(after.x - rects[6].x - delta.x) <= 0.51);
  assert.ok(Math.abs(after.y - rects[6].y - delta.y) <= 0.51);
});

test('a level with a collapsed group closes its gaps around other cards, on a small map too', () => {
  const items = [
    item('a', 0, 0, null, 'group'), item('b', 620, 0, null, 'group'), item('plan', 1240, 0, null, 'diagram'),
    item('c', 0, 760, null, 'group'), item('a1', 20, 90, 'a'), item('a2', 280, 300, 'a'),
    item('b1', 20, 90, 'b'), item('c1', 20, 90, 'c'),
  ];
  const open = layout(items).rectangles;
  for (const { id, x, y } of items.slice(0, 4)) assert.deepEqual([open.get(id).x, open.get(id).y], [x, y]);
  const { rectangles } = layout(items, ['a', 'b', 'c']);
  // The grid keeps its order and its alignment, and only a gutter separates the cards.
  assert.equal(rectangles.get('a').x, rectangles.get('c').x);
  assert.equal(rectangles.get('a').y, rectangles.get('b').y);
  assert.equal(rectangles.get('b').y, rectangles.get('plan').y);
  for (const [left, right] of [['a', 'b'], ['b', 'plan']]) {
    const gap = rectangles.get(right).x - rectangles.get(left).x - 212;
    assert.ok(gap >= 99 && gap < 130, 'horizontal gap was ' + gap);
  }
  const gap = rectangles.get('c').y - rectangles.get('a').y - 58;
  assert.ok(gap >= 63 && gap < 95, 'vertical gap was ' + gap);
  // An open group keeps the whole room of its content.
  const mixed = layout(items, ['b', 'c']).rectangles;
  assert.ok(mixed.get('b').x - mixed.get('a2').x - 212 >= 63);
  assert.ok(mixed.get('c').y - mixed.get('a2').y - 58 >= 51);
  assert.equal(mixed.get('a1').x - mixed.get('a').x, 20);
});

test('a flow diagram opens in place, and what stands beside it in its rows moves aside', () => {
  const items = [
    item('area', 0, 0, null, 'group'), item('a1', 20, 90, 'area'),
    item('plan', 300, 0, null, 'diagram'), item('s1', 30, 30, 'plan'), item('s2', 670, 30, 'plan'),
    item('next', 620, 0, null, 'group'), item('n1', 20, 90, 'next'),
    item('below', 620, 600, null, 'group'), item('b1', 20, 90, 'below'),
  ];
  const open = layout(items);
  assert.ok(open.expandedGroups.has('plan'));
  const planRight = open.rectangles.get('s2').x + 212;
  // The group in the same row stands clear of the diagram, and its column keeps its own order.
  assert.ok(open.rectangles.get('next').x >= planRight + 12);
  assert.equal(open.rectangles.get('below').x, open.rectangles.get('next').x);
  const closed = layout(items, ['plan']);
  assert.equal(closed.expandedGroups.has('plan'), false);
  assert.equal(closed.visible.get('s2'), 'plan');
  assert.ok(closed.rectangles.get('next').x < planRight);
});
