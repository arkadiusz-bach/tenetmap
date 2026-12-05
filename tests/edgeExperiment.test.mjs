import test from 'node:test';
import assert from 'node:assert/strict';
import { routeEdges, routeStats, wallOf, withJumps } from '../src/edgeRouting.mjs';
import { EDGE_CHOICES, edgeChoices } from '../src/mapVariants.mjs';

// Whether a route runs through the inside of a box.
function through(points, w) {
  return points.slice(1).some((b, i) => {
    const a = points[i];
    const left = Math.min(a.x, b.x),
      right = Math.max(a.x, b.x),
      top = Math.min(a.y, b.y),
      bottom = Math.max(a.y, b.y);
    return left < w.right && right > w.left && top < w.bottom && bottom > w.top;
  });
}

test('a line keeps out of the frame of an open group that holds neither of its ends', () => {
  const rectangles = new Map([
    ['left', { x: 0, y: 0, width: 200, height: 60 }],
    ['right', { x: 800, y: 0, width: 200, height: 60 }],
    ['inside', { x: 420, y: 180, width: 160, height: 60 }],
  ]);
  const frame = wallOf({ x: 380, y: -120, width: 240, height: 400 });
  const edges = [
    { key: 'across', source: 'left', target: 'right', text: '' },
    { key: 'in', source: 'left', target: 'inside', text: '' },
  ];
  const plain = routeEdges(edges, rectangles);
  assert.equal(through(plain.get('across').points, frame), true);
  const walled = routeEdges(edges, rectangles, 1, { walls: [frame] });
  assert.equal(through(walled.get('across').points, frame), false);
  // A line to a card in the frame goes in.
  assert.equal(through(walled.get('in').points, frame), true);
  assert.equal(routeStats(plain, rectangles, [frame]).throughFrames, 1);
  assert.equal(routeStats(walled, rectangles, [frame]).throughFrames, 0);
});

test('where two lines cross, the level one jumps over the upright one, and the crossing is counted once', () => {
  const routes = new Map([
    ['level', { key: 'level', points: [{ x: 0, y: 100 }, { x: 300, y: 100 }] }],
    ['upright', { key: 'upright', points: [{ x: 150, y: 0 }, { x: 150, y: 300 }] }],
    ['apart', { key: 'apart', points: [{ x: 400, y: 0 }, { x: 400, y: 300 }] }],
  ]);
  assert.equal(routeStats(routes, new Map()).crossings, 1);
  withJumps(routes);
  assert.equal(routes.get('level').jumps, 1);
  assert.match(routes.get('level').path, / A 4\.5 4\.5 0 0 1 154\.5 100/);
  assert.equal(routes.get('upright').jumps, 0);
  // Close crossings make one wider jump.
  const pair = new Map([
    ['level', { key: 'level', points: [{ x: 0, y: 100 }, { x: 300, y: 100 }] }],
    ['a', { key: 'a', points: [{ x: 150, y: 0 }, { x: 150, y: 300 }] }],
    ['b', { key: 'b', points: [{ x: 156, y: 0 }, { x: 156, y: 300 }] }],
  ]);
  withJumps(pair);
  assert.equal((pair.get('level').path.match(/ A /g) || []).length, 1);
});

test('every way of drawing arrows is on until it is turned off', () => {
  assert.deepEqual([...edgeChoices(undefined)], EDGE_CHOICES);
  assert.deepEqual([...edgeChoices('walls,jumps,unknown')], ['walls', 'jumps']);
  assert.deepEqual([...edgeChoices('')], []);
});

test('arrows that leave a row on the same side share its point and run as one line until they part', () => {
  const rectangles = new Map([
    ['card', { x: 0, y: 0, width: 200, height: 110 }],
    ['up', { x: 600, y: -200, width: 200, height: 60 }],
    ['down', { x: 600, y: 250, width: 200, height: 60 }],
  ]);
  const row = { x: 0, y: 60, width: 200, height: 22 };
  const edges = ['up', 'down'].map((target) => ({
    key: target,
    source: 'card',
    target,
    text: '',
    sourceRect: row,
    sourceKey: 'card/row',
  }));
  const apart = routeEdges(edges, rectangles);
  assert.notDeepEqual(apart.get('up').start, apart.get('down').start);
  const merged = routeEdges(edges, rectangles, 1, { merge: true });
  const [a, b] = [merged.get('up'), merged.get('down')];
  assert.deepEqual(a.start, b.start);
  // They leave the row as one line and part at the same bend, well away from the row.
  assert.deepEqual(a.points.slice(0, 2), b.points.slice(0, 2));
  assert.ok(a.points[1].x > 300);
  assert.equal(routeStats(merged, rectangles).crossings, 0);
});

test('the stats count lines that meet like a joint, but not lines that share an end', () => {
  const routes = new Map([
    // One line ends on the other.
    ['long', { key: 'long', points: [{ x: 0, y: 100 }, { x: 300, y: 100 }] }],
    ['onto', { key: 'onto', points: [{ x: 150, y: 0 }, { x: 150, y: 100 }] }],
    // A crossing 10 from the end of the long line.
    ['late', { key: 'late', points: [{ x: 290, y: 0 }, { x: 290, y: 200 }] }],
    // A line that leaves the same point as the long one.
    ['twin', { key: 'twin', points: [{ x: 0, y: 100 }, { x: 0, y: 300 }] }],
  ]);
  const stats = routeStats(routes, new Map(), [], true);
  assert.equal(stats.crossings, 1);
  assert.deepEqual(stats.where.map((w) => w.kind).sort(), ['near an end', 'touch']);
});

test('with a price for joints, a line keeps off the end of another one', () => {
  const rectangles = new Map([
    ['a', { x: 120, y: 200, width: 160, height: 60 }],
    ['b', { x: 200, y: 20, width: 160, height: 60 }],
    ['c', { x: 580, y: 80, width: 160, height: 60 }],
    ['d', { x: 60, y: 440, width: 160, height: 60 }],
  ]);
  const edges = [
    { key: 'one', source: 'a', target: 'c', text: '' },
    { key: 'two', source: 'b', target: 'd', text: '' },
  ];
  // Without the price, the second line runs down the side of card a, through the start of the first one.
  const plain = routeStats(routeEdges(edges, rectangles, 1, { crossing: 90 }), rectangles, [], true);
  assert.deepEqual(plain.where, [{ a: 'one', b: 'two', x: 280, y: 230, kind: 'touch' }]);
  const priced = routeStats(routeEdges(edges, rectangles, 1, { crossing: 90, touch: 120 }), rectangles);
  assert.equal(priced.joints, 0);
  assert.equal(priced.crossings, 0);
});

test('every crossing gets a jump, by the upright line when the level one has no room', () => {
  const routes = (x) =>
    new Map([
      ['level', { key: 'level', points: [{ x: 0, y: 100 }, { x: 300, y: 100 }] }],
      ['upright', { key: 'upright', points: [{ x, y: 0 }, { x, y: 300 }] }],
    ]);
  // The level arrow ends at x 300: 15 before its head the upright line jumps, 30 before it the level one.
  const close = withJumps(routes(285));
  assert.equal(close.get('level').jumps, 0);
  assert.equal(close.get('upright').jumps, 1);
  assert.match(close.get('upright').path, / A 4\.5 4\.5 0 0 1 285 104\.5/);
  assert.equal(withJumps(routes(270)).get('level').jumps, 1);
  assert.equal(routeStats(close, new Map()).unbridged, 0);
  // 8 before a bend the jump still fits: the bend gets sharper.
  const bend = new Map([
    ['level', { key: 'level', points: [{ x: 0, y: 100 }, { x: 200, y: 100 }, { x: 200, y: 300 }] }],
    ['upright', { key: 'upright', points: [{ x: 192, y: 0 }, { x: 192, y: 400 }] }],
  ]);
  const path = withJumps(bend).get('level').path;
  assert.match(path, / A 4\.5 4\.5 0 0 1 196\.5 100 L 197 100 Q 200 100 200 103 /);
  assert.equal(routeStats(bend, new Map()).unbridged, 0);
});

test('two lines round the same side of two cards nest, the outer one with the outer point at both ends', () => {
  const rectangles = new Map([
    ['upper', { x: 100, y: 0, width: 200, height: 120 }],
    ['lower', { x: 100, y: 400, width: 200, height: 120 }],
  ]);
  const row = (y) => ({ x: 100, y, width: 200, height: 27 });
  const line = (key, from, y) => ({
    key,
    source: 'upper',
    target: 'lower',
    sourceRect: row(y),
    targetRect: row(440),
    sourceKey: 'upper:' + from,
    targetKey: 'lower:p',
    sourceSide: 'left',
    targetSide: 'left',
    text: '',
  });
  const edges = [line('top', 'a', 40), line('next', 'b', 67)];
  const routes = routeEdges(edges, rectangles, 1, { crossing: 90, touch: 120, passes: 2, merge: true });
  assert.equal(routeStats(routes, rectangles).crossings, 0);
  for (const r of routes.values()) assert.equal(r.points.length, 4);
  // The line from the upper row runs outside and reaches the lower point of the row it ends at.
  assert.ok(routes.get('top').points[1].x < routes.get('next').points[1].x);
  assert.ok(routes.get('top').points.at(-1).y > routes.get('next').points.at(-1).y);
});

test('with a price for joints, lines both ways between two cards neither cross nor run on each other', () => {
  const rectangles = new Map([
    ['low', { x: 0, y: 200, width: 200, height: 60 }],
    ['high', { x: 420, y: 0, width: 200, height: 60 }],
    ['above', { x: 0, y: 0, width: 200, height: 60 }],
  ]);
  const edges = [
    { key: 'up', source: 'low', target: 'high', text: '' },
    { key: 'down', source: 'high', target: 'low', text: '' },
    { key: 'work', source: 'above', target: 'low', text: '' },
  ];
  const routes = routeEdges(edges, rectangles, 1, { crossing: 90, touch: 120, passes: 2, merge: true });
  const stats = routeStats(routes, rectangles);
  assert.equal(stats.crossings, 0);
  assert.equal(stats.overlap, 0);
});
