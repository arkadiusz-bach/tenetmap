import test from 'node:test';
import assert from 'node:assert/strict';
import {
  arrangeAreas,
  flowRows,
  mapVariant,
  openFocused,
  orderPortRows,
  placeTable,
  portRect,
  portRowOf,
  portRows,
  storedCells,
  withFlowRows,
} from '../src/mapVariants.mjs';
import { routeAreas, routeEdges } from '../src/edgeRouting.mjs';

const node = (id, parent, x = 0, y = 0, type = 'action') => ({ id, label: id.toUpperCase(), parent, x, y, type });
// Two groups side by side; "changes" holds a group of its own.
const nodes = new Map(
  [
    node('agents', null, 0, 0, 'group'),
    node('mcp', 'agents', 20, 90),
    node('panel', 'agents', 280, 90),
    node('idle', 'agents', 20, 210),
    node('changes', null, 620, 0, 'group'),
    node('review', 'changes', 20, 90),
    node('revision', 'changes', 20, 210),
    node('deep', 'changes', 280, 90, 'group'),
    node('inner', 'deep', 20, 90),
  ].map((n) => [n.id, n]),
);
const edges = [
  { id: 'e1', source: 'mcp', target: 'review', label: 'propose' },
  { id: 'e2', source: 'panel', target: 'review', label: 'draft' },
  { id: 'e3', source: 'review', target: 'revision', label: 'approve' },
  { id: 'e4', source: 'mcp', target: 'inner', label: 'deep link' },
];

test('a collapsed group lists the elements inside it that arrows join to the outside, and no others', () => {
  const { rows } = portRows(nodes, edges, new Set(['agents', 'changes', 'deep']));
  assert.deepEqual(rows.get('agents').map((r) => r.id), ['mcp', 'panel']);
  // An element of a group inside a collapsed group is listed by the outermost collapsed group.
  assert.deepEqual(rows.get('changes').map((r) => r.id).sort(), ['inner', 'review']);
  assert.equal(rows.has('deep'), false);
  // An arrow inside a collapsed group leaves no row: "revision" is joined only to "review".
  assert.equal(portRowOf(rows.get('changes'), 'revision'), -1);
  // With the inner group open, its own card is what the arrow reaches.
  const open = portRows(nodes, edges, new Set(['agents', 'deep']));
  assert.deepEqual(open.rows.get('deep').map((r) => r.id), ['inner']);
});

test('the rows of a card follow the height of what they lead to', () => {
  // The agents stand on their own here: "panel" high on the map, "mcp" low.
  const flat = new Map(nodes);
  flat.set('panel', { ...nodes.get('panel'), parent: null });
  flat.set('mcp', { ...nodes.get('mcp'), parent: null });
  const ports = portRows(flat, edges, new Set(['changes']));
  const rectangles = new Map([
    ['mcp', { x: 0, y: 300, width: 212, height: 58 }],
    ['panel', { x: 0, y: 0, width: 212, height: 58 }],
    ['changes', { x: 400, y: 0, width: 212, height: 110 }],
  ]);
  orderPortRows(ports, edges, rectangles);
  // "review" is reached from both cards, "inner" only from the low one, so "review" comes first.
  assert.deepEqual(ports.rows.get('changes').map((r) => r.id), ['review', 'inner']);
});

test('an arrow to a hidden element ends at its row, on the side of the card that faces the other end', () => {
  const card = { x: 400, y: 0, width: 212, height: 110 };
  const row = portRect(card, 1, 2);
  const rectangles = new Map([
    ['a', { x: 0, y: 200, width: 212, height: 58 }],
    ['g', card],
  ]);
  const routes = routeEdges([{ key: 'e', source: 'a', target: 'g', text: 'x', targetRect: row, targetKey: 'g/inner' }], rectangles);
  const r = routes.get('e');
  assert.equal(r.end, 'left');
  assert.equal(r.finish.x, card.x);
  assert.equal(r.finish.y, row.y + row.height / 2);
  // The handle React Flow knows stays the middle of the card's side.
  assert.deepEqual(r.targetCenter, { x: card.x, y: card.y + card.height / 2 });
});

test('the elements of a group stand in rows along their arrows, and a return arrow does not turn them around', () => {
  const items = new Map(
    [
      node('edit', 'g', 20, 90),
      node('proposal', 'g', 280, 90),
      node('review', 'g', 20, 210),
      node('revision', 'g', 280, 210),
      node('history', 'g', 20, 330),
      node('alone', 'g', 280, 330),
      node('outside', 'g', 20, 450),
    ].map((n) => [n.id, n]),
  );
  const links = [
    { source: 'edit', target: 'review' },
    { source: 'proposal', target: 'review' },
    { source: 'review', target: 'revision' },
    { source: 'review', target: 'proposal' },
    { source: 'revision', target: 'history' },
    { source: 'outside', target: 'elsewhere' },
  ];
  const places = flowRows([...items.keys()], items, links);
  const row = (id) => places.get(id).y;
  assert.equal(row('edit'), row('proposal'));
  assert.ok(row('proposal') < row('review'));
  assert.ok(row('review') < row('revision'));
  assert.ok(row('revision') < row('history'));
  // Joined only to another area: a free place in the rows of the flow. Without arrows: below them.
  assert.ok(row('outside') <= row('history'));
  assert.ok(row('alone') > row('history'));
});

test('groups of plain elements are laid out by flow, diagrams and collections keep their own layout', () => {
  const items = new Map(nodes);
  items.set('plan', node('plan', null, 0, 500, 'diagram'));
  items.set('step', node('step', 'plan', 30, 30));
  const laid = withFlowRows(items, edges);
  assert.notDeepEqual([laid.get('mcp').x, laid.get('mcp').y], [20, 90]);
  assert.deepEqual([laid.get('step').x, laid.get('step').y], [30, 30]);
  // "changes" holds a group, so its own layout stays.
  assert.deepEqual([laid.get('review').x, laid.get('review').y], [20, 90]);
});

test('areas joined by arrows become neighbours, with the arrows going right and down', () => {
  const links = [
    { from: 'a', to: 'b' },
    { from: 'a', to: 'b' },
    { from: 'b', to: 'c' },
    { from: 'a', to: 'd' },
    { from: 'd', to: 'e' },
  ];
  const cells = arrangeAreas(['c', 'e', 'b', 'a', 'd', 'lonely'], links);
  const at = (id) => cells.get(id);
  const near = (x, y) => Math.abs(at(x).col - at(y).col) + Math.abs(at(x).row - at(y).row);
  for (const { from, to } of links) assert.equal(near(from, to), 1, from + ' and ' + to + ' are neighbours');
  assert.ok(at('a').col <= at('b').col && at('b').col <= at('c').col);
  assert.equal(at('lonely').rail, true);
  assert.ok(at('lonely').row > Math.max(...['a', 'b', 'c', 'd', 'e'].map((id) => at(id).row)));
});

test('a table gives each column the width of its widest box and leaves corridors between them', () => {
  const items = [
    { id: 'a', x: 0, y: 0 },
    { id: 'b', x: 620, y: 0 },
    { id: 'c', x: 0, y: 760 },
  ];
  const cells = storedCells(items);
  const extents = new Map([
    ['a', { left: -12, top: 0, right: 500, bottom: 700 }],
    ['b', { left: 0, top: 0, right: 212, bottom: 58 }],
    ['c', { left: 0, top: 0, right: 212, bottom: 58 }],
  ]);
  const places = placeTable(cells, extents, { x: 100, y: 80 });
  assert.deepEqual(places.get('a'), { x: 12, y: 0 });
  assert.deepEqual(places.get('b'), { x: 512 + 100, y: 0 });
  assert.deepEqual(places.get('c'), { x: 0, y: 700 + 80 });
});

test('a cable between two areas runs around a third one and reaches the cards inside an open area through a gate', () => {
  const rectangles = new Map([
    ['left', { x: 0, y: 0, width: 212, height: 58 }],
    ['middle', { x: 400, y: 0, width: 212, height: 58 }],
    ['right', { x: 800, y: -100, width: 212, height: 38 }],
    ['card', { x: 830, y: 0, width: 160, height: 58 }],
  ]);
  const areas = new Map([
    ['left', { box: rectangles.get('left'), open: false }],
    ['middle', { box: rectangles.get('middle'), open: false }],
    ['right', { box: { x: 800, y: -81, width: 220, height: 200 }, open: true, title: rectangles.get('right') }],
  ]);
  const cable = {
    key: 'cable/left/right',
    a: 'left',
    b: 'right',
    text: 'call',
    labelSize: { width: 120, height: 30 },
    branches: [{ key: 'right/card', card: 'card', area: 'right', toCard: true }],
  };
  const routes = routeAreas([], [cable], rectangles, areas);
  const r = routes.get(cable.key);
  const middle = rectangles.get('middle');
  for (let i = 1; i < r.points.length; i++) {
    const a = r.points[i - 1],
      b = r.points[i];
    assert.ok(a.x === b.x || a.y === b.y, 'orthogonal');
    const through = Math.max(a.x, b.x) > middle.x && Math.min(a.x, b.x) < middle.x + middle.width &&
      Math.max(a.y, b.y) > middle.y && Math.min(a.y, b.y) < middle.y + middle.height;
    assert.equal(through, false, 'the cable passes through the middle area');
  }
  const [gateA, gateB] = r.gates;
  assert.equal(gateA.x, 212);
  assert.equal(gateB.x, 800);
  // The branch starts at the gate and ends at the card, where the arrow points.
  const branch = r.branches[0];
  assert.deepEqual(branch.points[0], { x: gateB.x, y: gateB.y });
  assert.equal(branch.points.at(-1).x, 830);
});

test('arrows between areas do not cross corner to corner when another arrangement is as good', () => {
  // The areas of the tenetmap project and the arrows between them.
  const links = [
    ['agents', 'changes'], ['agents', 'changes'], ['agents', 'rules'], ['agents', 'tasks'], ['agents', 'rules'],
    ['changes', 'rules'], ['rules', 'changes'], ['rules', 'tasks'], ['tasks', 'rules'], ['tasks', 'map'],
    ['tasks', 'code'], ['changes', 'code'], ['code', 'map'],
  ].map(([from, to]) => ({ from, to }));
  const cells = arrangeAreas(['agents', 'changes', 'rules', 'tasks', 'code', 'map'], links);
  const corners = [];
  for (const { from, to } of links) {
    const p = cells.get(from),
      q = cells.get(to);
    if (Math.abs(p.col - q.col) === 1 && Math.abs(p.row - q.row) === 1)
      corners.push({ block: Math.min(p.row, q.row) + ',' + Math.min(p.col, q.col), main: (q.row - p.row) * (q.col - p.col) > 0 });
  }
  for (const a of corners)
    for (const b of corners) assert.ok(a.block !== b.block || a.main === b.main, 'two arrows cross in block ' + a.block);
});

test('an arrow between the rows of two cards one above the other runs on the outer side of the map', () => {
  const rectangles = new Map([
    ['top', { x: 0, y: 0, width: 212, height: 110 }],
    ['bottom', { x: 0, y: 300, width: 212, height: 110 }],
    ['far', { x: 1000, y: 0, width: 212, height: 58 }],
  ]);
  const edge = {
    key: 'e',
    source: 'top',
    target: 'bottom',
    text: '',
    sourceRect: portRect(rectangles.get('top'), 0, 2),
    targetRect: portRect(rectangles.get('bottom'), 1, 2),
    sourceKey: 'top/a',
    targetKey: 'bottom/b',
  };
  const r = routeEdges([edge], rectangles).get('e');
  assert.equal(r.side, 'left');
  assert.equal(r.end, 'left');
  // On the right of the map the outer side is the right one.
  const mirrored = new Map([
    ['top', { x: 1000, y: 0, width: 212, height: 110 }],
    ['bottom', { x: 1000, y: 300, width: 212, height: 110 }],
    ['far', { x: 0, y: 0, width: 212, height: 58 }],
  ]);
  const m = routeEdges([{ ...edge, sourceRect: portRect(mirrored.get('top'), 0, 2), targetRect: portRect(mirrored.get('bottom'), 1, 2) }], mirrored).get('e');
  assert.equal(m.side, 'right');
  assert.equal(m.end, 'right');
});

test('A + C draws the arrows of the former edges variant, which old links still open', () => {
  assert.equal(mapVariant('edges'), 'mix');
  assert.equal(mapVariant('mix'), 'mix');
  assert.equal(mapVariant('nonsense'), 'classic');
});

test('opening a group collapses the other groups, keeps the ones around it open and the ones inside it as they were', () => {
  const foldable = ['agents', 'changes', 'deep'];
  // "changes" opens and "agents" collapses; "deep" inside it stays open.
  assert.deepEqual(openFocused(nodes, foldable, ['changes'], 'changes'), ['agents']);
  // A group inside another: its parent stays open, the other area collapses.
  assert.deepEqual(openFocused(nodes, foldable, ['deep'], 'deep'), ['agents']);
  // The groups inside the one that opens keep their state, open or collapsed.
  assert.deepEqual(openFocused(nodes, foldable, ['changes', 'deep'], 'changes'), ['deep', 'agents']);
  assert.deepEqual(openFocused(nodes, foldable, ['agents', 'changes'], 'changes'), ['agents']);
  // Nothing else to collapse: the same list without the opened group.
  assert.deepEqual(openFocused(nodes, foldable, ['agents', 'changes', 'deep'], 'agents'), ['changes', 'deep']);
});
