import test from 'node:test';
import assert from 'node:assert/strict';
import { routeEdges } from '../src/edgeRouting.mjs';

const rect = (x, y) => ({ x, y, width: 184, height: 80 });
const wire = (key, source, target, text = '') => ({ key, source, target, text });

function enters(a, b, r) {
  return (
    Math.max(a.x, b.x) > r.x &&
    Math.min(a.x, b.x) < r.x + r.width &&
    Math.max(a.y, b.y) > r.y &&
    Math.min(a.y, b.y) < r.y + r.height
  );
}
function assertClear(route, cards) {
  assert.doesNotMatch(route.path, /NaN|Infinity/);
  for (let i = 1; i < route.points.length; i++) {
    const a = route.points[i - 1],
      b = route.points[i];
    assert.ok(a.x === b.x || a.y === b.y);
    for (const r of cards.values())
      assert.equal(enters(a, b, r), false, route.key + ' passes through a card');
  }
}
function collides(a, b) {
  return a.left < b.right && a.right > b.left && a.top < b.bottom && a.bottom > b.top;
}

test('repeated, reciprocal and branching edges use distinct ports and go around a card on the direct line', () => {
  const cards = new Map([
    ['a', rect(0, 0)],
    ['c', rect(240, 0)],
    ['b', rect(500, 0)],
    ['d', rect(510, 160)],
  ]);
  const wires = [
    wire('ab1', 'a', 'b', 'Main route'),
    wire('ba', 'b', 'a', 'Return'),
    wire('ab2', 'a', 'b', 'Second route'),
    wire('ad', 'a', 'd', 'New branch'),
  ];
  const routes = routeEdges(wires, cards);
  assert.deepEqual(routes, routeEdges(wires.toReversed(), cards));
  for (const r of routes.values()) assertClear(r, cards);
  const aPorts = [...routes.values()].map((r) => (r.source === 'a' ? r.start.y : r.finish.y));
  assert.equal(new Set(aPorts).size, 4);
  const trunk = (r) =>
    r.points
      .slice(1)
      .map((b, i) => ({ a: r.points[i], b }))
      .sort((u, v) => Math.abs(v.b.x - v.a.x) - Math.abs(u.b.x - u.a.x))[0].a.y;
  assert.equal(new Set(['ab1', 'ba', 'ab2'].map((id) => trunk(routes.get(id)))).size, 3);
  const labels = [...routes.values()].map((r) => r.label.bounds);
  for (let i = 0; i < labels.length; i++)
    for (let j = 0; j < i; j++) assert.equal(collides(labels[i], labels[j]), false);
});

test('each self-loop retains direction, its own track, label and fit bounds', () => {
  const cards = new Map([['a', rect(0, 0)]]);
  const routes = [
    ...routeEdges(
      [wire('retry', 'a', 'a', 'Try again'), wire('again', 'a', 'a', 'Check it later')],
      cards,
    ).values(),
  ];
  for (const r of routes) {
    assertClear(r, cards);
    assert.ok(r.points[1].x > r.start.x);
    assert.ok(r.points.at(-2).y < r.finish.y);
    assert.ok(r.box.y <= r.label.bounds.top && r.box.x + r.box.width >= r.label.bounds.right);
    assert.ok(r.box.y < 0 && r.box.x + r.box.width > 184);
  }
  assert.notEqual(routes[0].box.y, routes[1].box.y);
  assert.equal(collides(routes[0].label.bounds, routes[1].label.bounds), false);
});

test('a long label fits outside a narrow gap without covering neighbouring cards', () => {
  const cards = new Map([
    ['a', rect(0, 0)],
    ['b', rect(214, 0)],
  ]);
  const r = routeEdges([wire('yes', 'a', 'b', 'The payment is confirmed')], cards).get('yes');
  assert.equal(r.label.leader, true);
  for (const n of cards.values())
    assert.equal(
      collides(r.label.bounds, { left: n.x, right: n.x + n.width, top: n.y, bottom: n.y + n.height }),
      false,
    );
});

test('a map read from far away keeps every distance of its lines a few times larger', () => {
  const big = (x, y) => ({ x, y, width: 500, height: 400 });
  const areas = new Map([
    ['a', big(0, 0)],
    ['wall', big(700, 0)],
    ['b', big(1400, 0)],
  ]);
  const wires = [wire('ab', 'a', 'b'), wire('ba', 'b', 'a')];
  const near = routeEdges(wires, areas),
    far = routeEdges(wires, areas, 3);
  // How far the lines pass from the area that stands in their way.
  const clearance = (routes) =>
    Math.min(
      ...[...routes.values()].flatMap((r) =>
        r.points.filter((p) => p.x > 700 && p.x < 1200).map((p) => Math.min(Math.abs(p.y), Math.abs(p.y - 400))),
      ),
    );
  for (const r of far.values()) assertClear(r, areas);
  assert.ok(clearance(near) >= 14);
  assert.ok(clearance(far) >= 42);
  // The ends on one side of an area and the parallel lines stand further apart too.
  const gap = (routes) => Math.abs(routes.get('ab').start.y - routes.get('ba').finish.y);
  assert.equal(gap(near), 20);
  assert.equal(gap(far), 60);
});
