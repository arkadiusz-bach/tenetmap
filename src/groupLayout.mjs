import { collectionAxis } from './assumptionLayout.mjs';
import { isAssumptionHub } from './assumptions.mjs';
import { opensInPlace } from './containers.mjs';

const identity = { forward: (x) => x, unprojectMove: (_, x) => x };
const plainAxes = { x: identity, y: identity };

function includeBounds(box, child, x, y) {
  box.left = Math.min(box.left, x + child.left);
  box.top = Math.min(box.top, y + child.top);
  box.right = Math.max(box.right, x + child.right);
  box.bottom = Math.max(box.bottom, y + child.bottom);
}

// Preserve the occupied stretches of a column, including cards above a group
// header. Anchor the projection at zero so negative coordinates stay negative.
function footprintAxis(entries, inset, gutter) {
  function makeAxis(items) {
    const spans = items.map(({ id, anchor, min, max }) => ({ id, start: anchor + min, extent: max - min }));
    return collectionAxis(spans, inset, gutter);
  }
  const full = makeAxis(entries);
  const zero = full.forward(0);
  return {
    forward: (x) => full.forward(x) - zero,
    unprojectMove(id, position) {
      const own = entries.find((e) => e.id === id);
      const rest = own ? makeAxis(entries.filter((e) => e !== own)) : full;
      // The occupied part from the nearer edge to the moved header is always
      // drawn at full size. Invert the remaining distance against its peers.
      const offset = own ? (position < 0 ? own.max + gutter : own.min) : 0;
      const edge = position + offset;
      if (position === 0 || Math.sign(edge) !== Math.sign(position)) return position;
      return rest.unprojectMove(id, edge + rest.forward(0)) - offset;
    },
  };
}

function flowAxes(items, boundsOf, folded) {
  const process = items.filter((n) => !isAssumptionHub(n));
  const hasColumn = process.length > 1 && process.every((n) => n.x === process[0].x);
  if (!folded && !hasColumn) return plainAxes;
  function entries(group, axis, low, high) {
    return group.map((item) => {
      const box = boundsOf(item.id);
      return { id: item.id, anchor: item[axis], min: box[low], max: box[high] };
    });
  }
  // Aligned headers share axis projections, including a multi-column grid.
  // Reference material to the side must not reserve a whole lane of process Y.
  // A single column reads from top to bottom and stays tight. A grid leaves room between its cards
  // for the captions of the arrows that cross it.
  return {
    x: folded ? footprintAxis(entries(items, 'x', 'left', 'right'), 16, hasColumn ? 64 : 100) : identity,
    y: footprintAxis(entries(hasColumn ? process : items, 'y', 'top', 'bottom'), 24, hasColumn ? 52 : 64),
  };
}

// A flow diagram open in place keeps the layout of its own canvas, which is wider than a group usually is.
// What stands beside it in the same rows moves aside, so its frame never covers a neighbour. Groups keep
// their places: a group stays where it was put, however far its members reach.
const DIAGRAM_ROOM = 64;
function makeRoom(items, axes, boundsOf, isOpenDiagram) {
  if (!items.some((n) => isOpenDiagram(n.id))) return axes;
  const boxes = items.map((n) => {
    const box = boundsOf(n.id), x = axes.x.forward(n.x), y = axes.y.forward(n.y);
    return { id: n.id, start: x, left: x + box.left, right: x + box.right, top: y + box.top, bottom: y + box.bottom };
  });
  const starts = [...new Set(boxes.map((b) => b.start))].sort((a, b) => a - b);
  const shiftOf = new Map();
  const columns = [];
  let shift = 0;
  for (const start of starts) {
    for (const own of boxes) {
      if (own.start !== start) continue;
      for (const other of boxes)
        if (other.start < start && isOpenDiagram(other.id) && other.top < own.bottom && own.top < other.bottom)
          shift = Math.max(shift, other.right + shiftOf.get(other.id) + DIAGRAM_ROOM - own.left);
    }
    for (const own of boxes) if (own.start === start) shiftOf.set(own.id, shift);
    columns.push({ start, shift });
  }
  if (!shift) return axes;
  function shiftAt(value, moved) {
    let result = 0;
    for (const column of columns) if ((moved ? column.start + column.shift : column.start) <= value) result = column.shift;
    return result;
  }
  return {
    ...axes,
    x: {
      forward: (x) => {
        const value = axes.x.forward(x);
        return value + shiftAt(value, false);
      },
      unprojectMove: (id, position) => axes.x.unprojectMove(id, position - shiftAt(position, true)),
    },
  };
}

// `fixedRoot` keeps the coordinates of the outermost level as they are given: a layout that placed its
// areas itself (see mapVariants.mjs) needs no packing of their gaps.
export function groupLayout(nodes, children, collapsed, { compactGroups, compactAssumptions, compactFoldedLayout, fixedRoot }, sizeOf) {
  const largeMap = compactGroups || nodes.size > 100;
  const expandedGroups = new Set();
  const rectangles = new Map();
  const visible = new Map();
  const collectionAxes = new Map();
  const bounds = new Map();
  const offsets = new Map();
  const counts = new Map();
  const levels = new Map();
  const folded = compactFoldedLayout ?? (collapsed.size > 0);
  const roots = [...nodes.values()].filter((item) => !nodes.has(item.parent)).map((item) => item.id);
  const isOpenDiagram = (id) => expandedGroups.has(id) && nodes.get(id).type === 'diagram';

  function measure(id, hidden) {
    if (visible.has(id)) return;
    visible.set(id, hidden || id);
    const kids = children.get(id) || [];
    const expanded = opensInPlace(nodes.get(id)) && kids.length > 0 && !collapsed.has(id);
    if (!hidden && expanded) expandedGroups.add(id);
    const hiddenParent = hidden || (collapsed.has(id) ? id : null);
    for (const child of kids) measure(child, hiddenParent);
  }
  for (const id of roots) measure(id, null);
  // Reviews can temporarily disconnect a branch from its original root.
  for (const id of nodes.keys()) {
    if (visible.has(id)) continue;
    roots.push(id);
    measure(id, null);
  }

  function assumptionAxes(items) {
    const axes = {};
    for (const [axis, dimension, inset] of [['x', 'width', 16], ['y', 'height', 68]]) {
      const entries = items.map(({ id, [axis]: start }) => {
        const size = rectangles.get(id)[dimension];
        return { id, start, extent: expandedGroups.has(id) ? counts.get(id) * (size + 12) : size };
      });
      axes[axis] = collectionAxis(entries, inset);
    }
    return axes;
  }

  // First position each sibling set in its own local space. Its parent can
  // then reserve the actual visible footprint after all inner folds and gaps.
  const visited = new Set();
  function prepare(ids, assumptions, parent = null) {
    const items = [];
    for (const id of ids) {
      if (visited.has(id) || visible.get(id) !== id) continue;
      visited.add(id);
      const item = nodes.get(id);
      items.push(item);
      const expanded = expandedGroups.has(id);
      const { width, height } = sizeOf(item, expanded);
      rectangles.set(id, { x: 0, y: 0, width, height });
      const extent = { left: 0, top: 0, right: width, bottom: height };
      let count = 1;
      if (expanded) {
        const kids = prepare(children.get(id), assumptions || isAssumptionHub(item), id);
        for (const child of kids) {
          const offset = offsets.get(child.id);
          offset.y += height + 8;
          includeBounds(extent, bounds.get(child.id), offset.x, offset.y);
          count += counts.get(child.id);
        }
      }
      bounds.set(id, extent);
      counts.set(id, count);
    }
    let axes = plainAxes;
    // A collapsed group leaves the room of its content unused. Its level closes those gaps on any map,
    // around whatever stands beside the groups. A large map of open groups packs a single column too.
    const closed = items.some((n) => collapsed.has(n.id));
    const placed = fixedRoot && parent === null;
    const flowGroups = !assumptions && !placed && items.length > 1 &&
      (closed || (largeMap && items.every(opensInPlace)));
    const packed = folded || closed;
    if (assumptions && items.length > 1) {
      axes = assumptionAxes(items);
    } else if (flowGroups) {
      axes = flowAxes(items, (id) => bounds.get(id), packed);
    }
    if (!assumptions && !placed) axes = makeRoom(items, axes, (key) => bounds.get(key), isOpenDiagram);
    const level = { items, axes, flowGroups, packed, assumptions, parent };
    for (const item of items) {
      levels.set(item.id, level);
      offsets.set(item.id, { x: axes.x.forward(item.x), y: axes.y.forward(item.y) });
    }
    return items;
  }
  prepare(roots, compactAssumptions);
  // Rectangles were inserted parent-first, so absolute origins need one pass.
  for (const [id, rect] of rectangles) {
    const parent = rectangles.get(levels.get(id).parent);
    const { x, y } = offsets.get(id);
    rect.x = (parent?.x || 0) + x;
    rect.y = (parent?.y || 0) + y;
  }
  // Usually the inverse on the card's own level is sufficient. A drop above
  // an ancestor header can also alter that ancestor's projected position.
  // Reproject just the changed sibling sets on the path back to the root.
  function worldAfterMove(id, rawX, rawY) {
    const moved = { ...nodes.get(id), x: rawX, y: rawY };
    let current = id;
    let changedBox;
    let worldX = 0;
    let worldY = 0;
    for (;;) {
      const level = levels.get(current);
      const items = current === id ? level.items.map((n) => (n.id === id ? moved : n)) : level.items;
      const boundsOf = (key) => (key === current && changedBox ? changedBox : bounds.get(key));
      let axes = level.axes;
      if (level.flowGroups) axes = makeRoom(items, flowAxes(items, boundsOf, level.packed), boundsOf, isOpenDiagram);
      else if (current === id && level.assumptions && items.length > 1) axes = assumptionAxes(items);
      const header = current === id ? moved : nodes.get(current);
      worldX += axes.x.forward(header.x);
      worldY += axes.y.forward(header.y);
      if (level.parent == null) return { x: worldX, y: worldY };
      const { width, height } = rectangles.get(level.parent);
      const originY = height + 8;
      worldY += originY;
      const box = { left: 0, top: 0, right: width, bottom: height };
      for (const n of items) {
        includeBounds(box, boundsOf(n.id), axes.x.forward(n.x), originY + axes.y.forward(n.y));
      }
      changedBox = box;
      current = level.parent;
    }
  }

  const belowFlow = new Set();
  for (const id of rectangles.keys()) {
    const level = levels.get(id);
    const { axes, flowGroups } = level;
    const projectedParent = belowFlow.has(level.parent);
    if (!flowGroups && !projectedParent) {
      if (axes !== plainAxes) collectionAxes.set(id, axes);
      continue;
    }
    belowFlow.add(id);
    collectionAxes.set(id, {
      ...axes,
      unprojectPosition(_, delta) {
        const item = nodes.get(id);
        const original = rectangles.get(id);
        const x = delta.x ? axes.x.unprojectMove(id, axes.x.forward(item.x) + delta.x) : item.x;
        let nextAxes = axes;
        if (flowGroups && x !== item.x) {
          const moved = level.items.map((n) => (n.id === id ? { ...n, x: Math.round(x) } : n));
          nextAxes = makeRoom(moved, flowAxes(moved, (k) => bounds.get(k), level.packed), (k) => bounds.get(k), isOpenDiagram);
        }
        const y = nextAxes.y.unprojectMove(id, axes.y.forward(item.y) + delta.y);
        if (!projectedParent) return { x, y };
        // Correct X first: column membership may affect Y, but vertical
        // coordinates never participate in the horizontal projection.
        const correctedX = correctDrop(x, original.x + delta.x, (raw) => worldAfterMove(id, raw, y).x);
        const correctedY = correctDrop(y, original.y + delta.y, (raw) =>
          worldAfterMove(id, Math.round(correctedX), raw).y);
        return { x: correctedX, y: correctedY };
      },
    });
  }
  return { expandedGroups, rectangles, visible, collectionAxes };
}

// Bracket and invert a monotone projection only when an ancestor actually
// shifted. Integer persistence makes subpixel differences immaterial.
function correctDrop(guess, target, project) {
  const err = target - project(guess);
  if (Math.abs(err) < 0.001) return guess;
  let step = Math.sign(err) * Math.max(1, Math.abs(err));
  let end = guess + step;
  for (let i = 0; i < 50 && (target - project(end)) * err > 0; i++) {
    step *= 2;
    end = guess + step;
  }
  let lo = Math.min(end, guess);
  let hi = Math.max(end, guess);
  for (let i = 0; i < 60 && hi - lo > 0.001; i++) {
    const mid = (lo + hi) / 2;
    if (project(mid) < target) lo = mid;
    else hi = mid;
  }
  return (lo + hi) / 2;
}
