import test from 'node:test';
import assert from 'node:assert/strict';
import { layoutCards, compareCardPositions } from '../src/cardLayout.mjs';
import { FRAME_PAD } from '../src/groupRegions.mjs';
import { positionOnlyChange, projectLevel } from '../src/submaps.mjs';

const node = (id, x, y, parent = null, type = 'action') => ({ id, parent, x, y, label: id, type });
const update = (before, patch) => ({ kind: 'node', id: before.id, before, after: { ...before, ...patch } });
const details = () => ({ visible: false, caption: false });
function scene(nodes, changes = [], view = {}) {
  const index = new Map(nodes.map((n) => [n.id, n]));
  const level = projectLevel({ nodes, edges: view.edges ?? [], tasks: [] }, changes, view.inside ?? null);
  const projected = new Map(level.nodes.map((n) => [n.id, n]));
  for (const c of changes.filter((c) => c.kind === 'node')) index.set(c.id, c.after ?? c.before);
  for (const c of level.changes.filter((c) => c.kind === 'node')) projected.set(c.id, c.after ?? c.before);
  const data = { ...level, projectNodes: index, compactGroups: nodes.length > 100, ...view };
  const display = layoutCards(projected, data, details);
  return {
    display, base: level.beforeLayout,
    moves: level.beforeLayout ? compareCardPositions(level.beforeLayout, data, display, details) : [],
  };
}

test('only actual moves of existing local nodes get world-coordinate endpoints', () => {
  const g = node('folder', 80, 90, null, 'group'), sub = node('sub', 20, 40, 'folder', 'group');
  const step = node('step', -10, 70, 'sub'), notes = node('notes', 500, 140), removed = node('old', -500, 20);
  const fresh = node('new', 420, 40);
  const changes = [update(step, { x: 110, y: -30 }), update(notes, { label: 'New title' }),
    { kind: 'node', id: removed.id, before: removed, after: null },
    { kind: 'node', id: fresh.id, before: null, after: fresh }];
  const nodes = [g, sub, step, notes, removed];
  const { moves, display } = scene(nodes, changes);
  const [move] = moves;
  assert.equal(moves.length, 1);
  assert.equal(move.id, 'step');
  // Each open group puts its content under a title of one row: 90 + 46 + 40 + 46 + 70.
  assert.deepEqual(move.before, { x: 90, y: 292, width: 212, height: 48 });
  assert.equal(move.after, display.rectangles.get('step'));
  assert.equal(move.after.x - move.before.x, 120);
  assert.equal(move.after.y - move.before.y, -100);
  assert.equal(scene(nodes).base, null);
  assert.equal(scene(nodes, changes.slice(1)).base, null);
});

test('moving an open group traces its whole frame, and a collapsed group its card', () => {
  const group = node('folder', 60, 80, null, 'group'), sub = node('deep', 30, 50, group.id, 'group');
  const first = node('first', -30, 20, group.id), last = node('last', 360, 190, sub.id);
  const nodes = [group, sub, first, last, node('loose', -1000, -1000)];
  const change = update(group, { x: -40, y: 180 });
  const { moves, display } = scene(nodes, [change]);
  const drawn = scene(nodes).display.rectangles;
  const title = drawn.get(group.id), start = drawn.get(first.id), end = drawn.get(last.id);
  assert.equal(display.rectangles.has(group.id), true);
  assert.deepEqual(moves.map(m => m.id), [group.id]);
  // The trace runs from the title to the last card inside, with the padding of every frame around it.
  const left = start.x - FRAME_PAD, right = end.x + end.width + 2 * FRAME_PAD;
  assert.deepEqual(moves[0].before, {
    x: left, y: title.y, width: right - left, height: end.y + end.height + 2 * FRAME_PAD - title.y,
  });
  assert.deepEqual(moves[0].after, { ...moves[0].before, x: left - 100, y: title.y + 100 });
  const folded = scene(nodes, [change], { collapsed: [group.id] });
  assert.equal(folded.moves[0].after, folded.display.rectangles.get(group.id));
  assert.deepEqual(scene(nodes, [update(last, { x: -20 })], { collapsed: [group.id] }).moves, []);
});

test('reparenting compares the drawn places in the old and the new group, and identical ones are skipped', () => {
  const a = node('a', 50, 50, null, 'group'), b = node('b', 500, 50, null, 'group');
  const sub = node('sub', 20, 20, a.id, 'group'), step = node('step', 15, 60, sub.id);
  const nodes = [a, b, sub, step];
  const { moves } = scene(nodes, [update(step, { parent: b.id })]);
  assert.deepEqual(moves[0].before, scene(nodes).display.rectangles.get(step.id));
  assert.equal(moves[0].after.x, 515);
  assert.equal(moves[0].before.y - moves[0].after.y, 20 + 46);
  const overlapping = [a, { ...b, x: a.x, y: a.y }, { ...step, parent: a.id }];
  assert.deepEqual(scene(overlapping, [update(overlapping[2], { parent: b.id })]).moves, []);
});

test('compression is calculated separately for the old and displayed layouts', () => {
  const a = node('a', 60, 250, null, 'group'), b = node('b', 60, 3500, null, 'group');
  const nodes = [a, b, ...Array.from({ length: 100 }, (_, i) => node('card' + i, 0, i * 120, i % 2 ? a.id : b.id))];
  const options = { collapsed: [a.id, b.id] };
  const { moves, display } = scene(nodes, [update(b, { y: 4500 })], options);
  assert.deepEqual(moves[0].before, scene(nodes, [], options).display.rectangles.get('b'));
  assert.equal(moves[0].after, display.rectangles.get('b'));
  assert.ok(moves[0].after.y - moves[0].before.y < 100);
});

test('reference-slot movement and switching diagram levels do not create move traces', () => {
  const hub = { ...node('rules', 0, 0), label: 'Assumptions' };
  const other = node('other', 0, 0), remote = node('remote', 200, 300, other.id);
  const nodes = [hub, other, remote];
  const options = { inside: hub.id, edges: [{ id: 'ref', source: hub.id, target: remote.id, relation: 'assumption' }] };
  assert.equal(scene(nodes, [update(remote, { x: 900 })], options).base, null);
  assert.equal(scene(nodes, [update(remote, { parent: hub.id })], options).base, null);
  assert.equal(scene(nodes, [update(remote, { parent: hub.id })], { inside: other.id }).base, null);
});

test('a single visible move stays unselected when the proposal also moves a card on another level', () => {
  const diagram = node('diagram', 0, 0), step = node('step', 0, 0, diagram.id);
  const peer = node('peer', 200, 200);
  const nodes = [diagram, step, peer];
  const move = update(step, { y: 80 });
  assert.equal(scene(nodes, [move], { inside: diagram.id }).base.singleMoveId, step.id);
  const batch = scene(nodes, [move, update(peer, { x: 300 })], { inside: diagram.id });
  assert.deepEqual(batch.moves.map(({ id }) => id), [step.id]);
  assert.equal(batch.base.singleMoveId, null);
});

test('the quiet position marker is reserved for changes to coordinates or parent alone', () => {
  const card = { ...node('card', 0, 0), tags: ['map'], description: 'Text' };
  assert.equal(positionOnlyChange(update(card, { x: 25, tags: ['map'] })), true);
  assert.equal(positionOnlyChange(update(card, { parent: 'group' })), true);
  assert.equal(positionOnlyChange(update(card, { x: 25, description: '' })), false);
  assert.equal(positionOnlyChange(update(card, { label: 'Card' })), false);
  assert.equal(positionOnlyChange({ kind: 'node', before: null, after: card }), false);
});
