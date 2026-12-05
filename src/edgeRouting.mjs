// Orthogonal tracks and labels are planned together in diagram coordinates.
// The stored positions and the React Flow camera are independent of routing.
const outward = { top: [0, -1], right: [1, 0], bottom: [0, 1], left: [-1, 0] };
const opposite = { top: 'bottom', right: 'left', bottom: 'top', left: 'right' };
const sideways = (side) => side === 'right' || side === 'left';
const middle = (r) => ({ x: r.x + r.width / 2, y: r.y + r.height / 2 });
const distance = (a, b) => Math.abs(b.x - a.x) + Math.abs(b.y - a.y);
const overlap = (a, b, c, d) => Math.max(0, Math.min(b, d) - Math.max(a, c));
const box = (x1, y1, x2, y2) => ({
  left: Math.min(x1, x2),
  right: Math.max(x1, x2),
  top: Math.min(y1, y2),
  bottom: Math.max(y1, y2),
});
const intersects = (a, b, gap = 0) =>
  a.left < b.right + gap && a.right > b.left - gap && a.top < b.bottom + gap && a.bottom > b.top - gap;
const cmp = (a, b) => (a < b ? -1 : a > b ? 1 : 0);

function port(rect, side, offset) {
  const p = middle(rect);
  const [dx, dy] = outward[side];
  return {
    x: p.x + (dx * rect.width) / 2 + (dx ? 0 : offset),
    y: p.y + (dy * rect.height) / 2 + (dx ? offset : 0),
  };
}

// `spacing` scales every distance the router keeps: the stubs at the ends, the gaps between the ends on
// one side, the room around a card and between parallel lines. A map read from far away asks for more.
// An end can be narrower than its card: `sourceRect` and `targetRect` are a row of a collapsed group, or
// the point of a gate, and `sourceSide` and `targetSide` fix the side a line takes there.
function sideToward(rect, dx, dy, sidewaysOnly) {
  if (sidewaysOnly) return dx >= 0 ? 'right' : 'left';
  return Math.abs(dx) / rect.width >= Math.abs(dy) / rect.height
    ? dx >= 0
      ? 'right'
      : 'left'
    : dy >= 0
      ? 'bottom'
      : 'top';
}

function ports(edges, rectangles, spacing) {
  const bySide = new Map();
  // An arrow between the rows of two cards one above the other runs along the outer side of the map, so it
  // stays out of the corridors between the columns, where the arrows across the map run.
  let left = Infinity,
    right = -Infinity;
  for (const r of rectangles.values()) {
    left = Math.min(left, r.x);
    right = Math.max(right, r.x + r.width);
  }
  const centre = (left + right) / 2,
    reach = (right - left) / 6;
  function outerSide(cardA, cardB) {
    const overlap = Math.min(cardA.x + cardA.width, cardB.x + cardB.width) - Math.max(cardA.x, cardB.x);
    if (overlap <= 0) return null;
    const offset = cardA.x + cardA.width / 2 - centre;
    return Math.abs(offset) < reach ? null : offset < 0 ? 'left' : 'right';
  }
  function add(id, rect, tight, side, key, other, ends, name) {
    const group = id + '\0' + side;
    if (!bySide.has(group)) bySide.set(group, []);
    bySide.get(group).push({ rect, tight, side, key, other, ends, name });
  }
  const routed = edges.map((edge) => {
    const cardA = rectangles.get(edge.source) || edge.sourceRect,
      cardB = rectangles.get(edge.target) || edge.targetRect;
    const a = edge.sourceRect || cardA,
      b = edge.targetRect || cardB;
    const p = middle(a),
      q = middle(b);
    const dx = q.x - p.x,
      dy = q.y - p.y;
    const loop = edge.source === edge.target && !edge.sourceRect && !edge.targetRect;
    const custom = Boolean(edge.sourceRect || edge.targetRect || edge.sourceSide || edge.targetSide);
    const stacked = !loop && (edge.sourceRect || edge.targetRect) ? outerSide(cardA, cardB) : null;
    const side = loop
      ? 'right'
      : edge.sourceSide || (edge.sourceRect && stacked) || sideToward(a, dx, dy, Boolean(edge.sourceRect));
    const end = loop
      ? 'top'
      : edge.targetSide || (edge.targetRect && stacked) ||
        (custom ? sideToward(b, -dx, -dy, Boolean(edge.targetRect)) : opposite[side]);
    const result = { ...edge, side, end, sourceCenter: port(cardA, side, 0), targetCenter: port(cardB, end, 0) };
    add(edge.sourceKey || edge.source, a, Boolean(edge.sourceRect), side, edge.key, q, result, 'start');
    add(edge.targetKey || edge.target, b, Boolean(edge.targetRect), end, edge.key, p, result, 'finish');
    return result;
  });
  for (const list of bySide.values()) {
    const { rect, side, tight } = list[0];
    const axis = sideways(side) ? 'y' : 'x';
    list.sort((a, b) => a.other[axis] - b.other[axis] || cmp(a.key, b.key));
    const length = sideways(side) ? rect.height : rect.width;
    // The ends on a row stay within its height.
    const space = tight ? length - 6 : length - 22 * spacing;
    const step = Math.min((tight ? 8 : 20) * spacing, Math.max(0, space) / Math.max(1, list.length - 1));
    list.forEach(({ ends, name }, i) => {
      ends[name] = port(rect, side, (i - (list.length - 1) / 2) * step);
      ends[name + 'Stub'] = (list.length > 1 ? 9 + (i % 6) * 7 : 18) * spacing;
    });
  }
  return routed;
}

function segments(points) {
  return points.slice(1).map((b, i) => {
    const a = points[i];
    return { ...box(a.x, a.y, b.x, b.y), horizontal: a.y === b.y };
  });
}

function simplify(points) {
  const result = [];
  for (const point of points) {
    const a = result.at(-1),
      b = result.at(-2);
    if (a && point.x === a.x && point.y === a.y) continue;
    if (b && ((b.x === a.x && a.x === point.x) || (b.y === a.y && a.y === point.y))) {
      // A U-turn here would send the arrow through its own stem.
      if ((point.x - a.x) * (a.x - b.x) + (point.y - a.y) * (a.y - b.y) < 0) return null;
      result.pop();
    }
    result.push(point);
  }
  return result;
}

function obstruction(line, rect) {
  if (!intersects(line, rect)) return 0;
  return line.horizontal
    ? overlap(line.left, line.right, rect.left, rect.right)
    : overlap(line.top, line.bottom, rect.top, rect.bottom);
}

function interference(a, b, spacing) {
  if (a.horizontal !== b.horizontal) return intersects(a, b) ? 18 * spacing : 0;
  const gap = Math.abs(a.horizontal ? a.top - b.top : a.left - b.left) / spacing;
  if (gap >= 10) return 0;
  const shared = a.horizontal
    ? overlap(a.left, a.right, b.left, b.right)
    : overlap(a.top, a.bottom, b.top, b.bottom);
  return shared * (10 - gap);
}

function choosePath(edge, cards, previous, loopIndex, spacing) {
  const { start, finish, side, end } = edge;
  // Keep the stubs short enough for closely spaced cards.
  function stub(point, direction, preferred) {
    const length = Math.min(preferred, Math.max(2, distance(start, finish) / 3));
    const [dx, dy] = outward[direction];
    return { x: point.x + length * dx, y: point.y + length * dy };
  }
  const p = stub(start, side, edge.startStub),
    q = stub(finish, end, edge.finishStub);
  const area = box(p.x, p.y, q.x, q.y);
  const nearby = cards.filter((r) => intersects(area, r, 180 * spacing));
  const lines = previous.filter((line) => intersects(area, line, 180 * spacing));
  let best = null,
    bestScore = Infinity;
  function tryPath(via) {
    const points = simplify([start, p, ...via, q, finish]);
    if (!points) return;
    let score = (points.length - 2) * 13 * spacing;
    for (const line of segments(points)) {
      score += line.right - line.left + line.bottom - line.top;
      for (const card of nearby) {
        const depth = obstruction(line, card);
        if (depth) score += 1e5 + depth * 100;
      }
      for (const other of lines) score += interference(line, other, spacing);
      if (score >= bestScore) return;
    }
    best = points;
    bestScore = score;
  }
  if (edge.source === edge.target) {
    for (let lane = 0; lane < 4; lane++) {
      const room = (17 + 17 * (lane + loopIndex)) * spacing;
      const x = p.x + room,
        y = q.y - room;
      tryPath([
        { x, y: p.y },
        { x, y },
        { x: q.x, y },
      ]);
    }
    return best;
  }
  if (p.x === q.x || p.y === q.y) {
    tryPath([]);
    if (bestScore === distance(start, finish)) return best;
  }
  tryPath([{ x: p.x, y: q.y }]);
  tryPath([{ x: q.x, y: p.y }]);
  const midX = (p.x + q.x) / 2,
    midY = (p.y + q.y) / 2;
  const xs = new Set([midX, midX - 14 * spacing, midX + 14 * spacing]);
  const ys = new Set([midY, midY - 14 * spacing, midY + 14 * spacing]);
  for (const r of nearby) {
    for (const margin of [14 * spacing, 30 * spacing]) {
      xs.add(r.left - margin);
      xs.add(r.right + margin);
      ys.add(r.top - margin);
      ys.add(r.bottom + margin);
    }
  }
  // Limit candidates even when the map has hundreds of visible nodes.
  function lanes(values, mid) {
    const ordered = [...values].sort((a, b) => Math.abs(a - mid) - Math.abs(b - mid));
    return [...new Set([...ordered.slice(0, 20), Math.min(...values), Math.max(...values)])];
  }
  for (const x of lanes(xs, midX))
    tryPath([
      { x, y: p.y },
      { x, y: q.y },
    ]);
  for (const y of lanes(ys, midY))
    tryPath([
      { x: p.x, y },
      { x: q.x, y },
    ]);
  return best;
}

// `soft` are boxes a label may cover when nothing better is near, such as the inside of an open frame.
function placeLabel(text, points, cards, previous, nearbyTracks, size, soft = []) {
  const width = size?.width ?? Math.min(146, Math.max(22, text.length * 6.4 + 12));
  const height = size?.height ?? (text.length * 6.4 + 12 > width ? 34 : 21);
  const lines = segments(points);
  let best,
    bestScore = Infinity;
  lines.forEach((line, i) => {
    const a = points[i],
      b = points[i + 1],
      length = distance(a, b);
    for (const fraction of [0.5, 0.28, 0.72]) {
      const anchor = { x: a.x + (b.x - a.x) * fraction, y: a.y + (b.y - a.y) * fraction };
      const spots = [anchor];
      for (const sign of [-1, 1]) {
        spots.push({
          x: anchor.x + (line.horizontal ? 0 : sign * (width / 2 + 5)),
          y: anchor.y + (line.horizontal ? sign * (height / 2 + 5) : 0),
        });
      }
      // A caption can be wider than the gap between adjacent cards. Place
      // it just beyond their outline and keep a leader back to the track.
      const candidate = box(
        anchor.x - width / 2,
        anchor.y - height / 2,
        anchor.x + width / 2,
        anchor.y + height / 2,
      );
      for (const rect of [...cards, ...previous, ...soft]) {
        if (!intersects(candidate, rect, 7)) continue;
        spots.push(
          { x: anchor.x, y: rect.top - height / 2 - 7 },
          { x: anchor.x, y: rect.bottom + height / 2 + 7 },
          { x: rect.left - width / 2 - 7, y: anchor.y },
          { x: rect.right + width / 2 + 7, y: anchor.y },
        );
      }
      for (const { x, y } of spots) {
        const bounds = box(x - width / 2, y - height / 2, x + width / 2, y + height / 2);
        const displacement = distance({ x, y }, anchor);
        let score =
          displacement * 0.9 + Math.abs(0.5 - fraction) * 10 + Math.abs(i - (lines.length - 1) / 2) * 4;
        score += Math.max(0, (line.horizontal ? width : height) + 10 - length);
        for (const r of cards) if (intersects(bounds, r, 2)) score += 1e4;
        for (const r of previous) if (intersects(bounds, r, 4)) score += 1e4;
        for (const r of soft) if (intersects(bounds, r, 4)) score += 1500;
        for (const track of nearbyTracks) score += obstruction(track, bounds) * 2;
        if (score < bestScore) {
          bestScore = score;
          best = {
            x,
            y,
            width,
            bounds,
            anchor,
            leader: displacement > (line.horizontal ? height / 2 : width / 2) + 6,
          };
        }
      }
    }
  });
  return best;
}

export function roundedPath(points, corner = 7) {
  let path = 'M ' + points[0].x + ' ' + points[0].y;
  for (let i = 1; i < points.length - 1; i++) {
    const a = points[i - 1],
      b = points[i],
      c = points[i + 1];
    const d1 = distance(a, b),
      d2 = distance(b, c);
    const radius = Math.min(corner, d1 / 2, d2 / 2);
    const x = b.x + ((a.x - b.x) * radius) / d1,
      y = b.y + ((a.y - b.y) * radius) / d1;
    const tx = b.x + ((c.x - b.x) * radius) / d2,
      ty = b.y + ((c.y - b.y) * radius) / d2;
    path += ' L ' + x + ' ' + y + ' Q ' + b.x + ' ' + b.y + ' ' + tx + ' ' + ty;
  }
  const last = points.at(-1);
  return path + ' L ' + last.x + ' ' + last.y;
}

// The routes of ordinary arrows, shortest first, so the short ones take the direct tracks.
function routeAll(edges, rectangles, cards, tracks, spacing, result) {
  const loops = new Map();
  const ordered = ports(edges, rectangles, spacing).sort(
    (a, b) => distance(a.start, a.finish) - distance(b.start, b.finish) || cmp(a.key, b.key),
  );
  for (const e of ordered) {
    const loopIndex = loops.get(e.source) || 0;
    if (e.source === e.target) loops.set(e.source, loopIndex + 1);
    const points = choosePath(e, cards, tracks, loopIndex, spacing) || [e.start, e.finish];
    const lines = segments(points).map((line) => ({ ...line, key: e.key }));
    tracks.push(...lines);
    result.set(e.key, { ...e, points, path: roundedPath(points, 7 * spacing) });
  }
}

function extent(points) {
  return box(
    Math.min(...points.map((p) => p.x)),
    Math.min(...points.map((p) => p.y)),
    Math.max(...points.map((p) => p.x)),
    Math.max(...points.map((p) => p.y)),
  );
}

function labelRoute(r, points, cards, labels, tracks, soft = []) {
  const range = extent(points);
  if (r.text) {
    r.label = placeLabel(
      r.text,
      r.points,
      cards.filter((c) => intersects(range, c, 200)),
      labels.filter((c) => intersects(range, c, 200)),
      tracks.filter((t) => t.key !== r.key && intersects(range, t, 200)),
      r.labelSize,
      soft.filter((c) => intersects(range, c, 200)),
    );
    labels.push(r.label.bounds);
  }
  const labelBounds = r.label?.bounds ?? range;
  const x = Math.min(range.left, labelBounds.left),
    y = Math.min(range.top, labelBounds.top);
  r.box = {
    x,
    y,
    width: Math.max(range.right, labelBounds.right) - x,
    height: Math.max(range.bottom, labelBounds.bottom) - y,
  };
}

export function routeEdges(edges, rectangles, spacing = 1) {
  const cards = Array.from(rectangles.values(), (r) => box(r.x, r.y, r.x + r.width, r.y + r.height));
  const result = new Map(),
    tracks = [],
    labels = [];
  routeAll(edges, rectangles, cards, tracks, spacing, result);
  for (const r of result.values()) labelRoute(r, r.points, cards, labels, tracks);
  return result;
}

// The side of box `a` that faces box `b`. Boxes side by side face each other sideways, boxes above one
// another vertically, and boxes apart on both axes sideways too: their lines then run down the corridor
// between the columns.
function facing(a, b) {
  const besideY = Math.min(a.bottom, b.bottom) - Math.max(a.top, b.top) > 0;
  const besideX = Math.min(a.right, b.right) - Math.max(a.left, b.left) > 0;
  if (besideX && !besideY) return b.top + b.bottom >= a.top + a.bottom ? 'bottom' : 'top';
  return b.left + b.right >= a.left + a.right ? 'right' : 'left';
}

function gatePoint(wall, side, at) {
  return side === 'left' ? { x: wall.left, y: at }
    : side === 'right' ? { x: wall.right, y: at }
      : side === 'top' ? { x: at, y: wall.top } : { x: at, y: wall.bottom };
}

// The gates of one side of an area. In an open area each gate stands across from the cards its cable
// reaches, so the lines inside stay short. On a card they share the side, in the order of their partners.
function placeGates(list, spacing) {
  const { side, wall, open, title } = list[0];
  const along = sideways(side) ? 'y' : 'x';
  const [low, high] = along === 'y' ? [wall.top, wall.bottom] : [wall.left, wall.right];
  const margin = (open ? 30 : 10) * spacing;
  let lo = low + margin;
  const hi = high - margin;
  // The title of an open group sits on its top outline. Gates stay clear of it.
  if (open && side === 'top' && title) lo = Math.max(lo, title.right + 16 * spacing);
  const partner = (e) => (along === 'y' ? (e.other.top + e.other.bottom) / 2 : (e.other.left + e.other.right) / 2);
  for (const e of list) {
    const wanted = e.reached.length
      ? e.reached.reduce((sum, p) => sum + p[along], 0) / e.reached.length
      : (lo + hi) / 2;
    e.want = Math.min(hi, Math.max(lo, wanted));
  }
  if (!open) {
    list.sort((a, b) => partner(a) - partner(b) || cmp(a.key, b.key));
    const step = Math.min(18 * spacing, Math.max(0, hi - lo) / Math.max(1, list.length - 1));
    list.forEach((e, i) => (e.at = (lo + hi) / 2 + (i - (list.length - 1) / 2) * step));
    return;
  }
  list.sort((a, b) => a.want - b.want || partner(a) - partner(b) || cmp(a.key, b.key));
  const gap = 30 * spacing;
  let previous = -Infinity;
  for (const e of list) previous = e.at = Math.max(e.want, previous + gap);
  const over = list.at(-1).at - hi;
  if (over > 0) for (const e of list) e.at = Math.max(lo, e.at - over);
}

// Variant B. The frame of an area is a wall. Arrows inside one area are routed as routeEdges routes them.
// The arrows between two areas are one cable: it leaves each area through a gate in its outline, runs in
// the corridors between the areas, and inside an open area it branches to each card it joins.
//   cables: [{ key, a, b, text, labelSize, branches: [{ key, card, area, toCard }] }]
//   areas: Map of area id → { box, open, title }, where title is the rectangle of an open group's title.
export function routeAreas(wires, cables, rectangles, areas, spacing = 1) {
  const cards = Array.from(rectangles.values(), (r) => box(r.x, r.y, r.x + r.width, r.y + r.height));
  const walls = new Map(Array.from(areas, ([id, area]) => {
    const r = area.box;
    return [id, box(r.x, r.y, r.x + r.width, r.y + r.height)];
  }));
  // The title of an open group stands half outside its frame, so it is a wall too.
  const wallList = [...walls.values()];
  for (const area of areas.values())
    if (area.title) wallList.push(box(area.title.x, area.title.y, area.title.x + area.title.width, area.title.y + area.title.height));
  const result = new Map(),
    tracks = [],
    labels = [];
  const sides = new Map();
  const plans = cables.map((cable) => {
    const plan = { cable, gates: [] };
    for (const [i, id, other] of [[0, cable.a, cable.b], [1, cable.b, cable.a]]) {
      const wall = walls.get(id),
        side = facing(wall, walls.get(other));
      const key = id + '\0' + side;
      if (!sides.has(key)) sides.set(key, []);
      const entry = {
        key: cable.key,
        plan,
        i,
        side,
        wall,
        other: walls.get(other),
        open: areas.get(id).open,
        title: areas.get(id).title && box(
          areas.get(id).title.x, areas.get(id).title.y,
          areas.get(id).title.x + areas.get(id).title.width, areas.get(id).title.y + areas.get(id).title.height,
        ),
        reached: cable.branches.filter((b) => b.area === id).map((b) => middle(rectangles.get(b.card))),
      };
      sides.get(key).push(entry);
      plan.gates[i] = entry;
    }
    return plan;
  });
  for (const list of sides.values()) placeGates(list, spacing);
  for (const plan of plans)
    for (const gate of plan.gates) Object.assign(gate, gatePoint(gate.wall, gate.side, gate.at));
  // Inside the areas: the arrows of one area and the branches of the cables, around the cards.
  const branches = [];
  for (const plan of plans)
    for (const branch of plan.cable.branches) {
      const gate = plan.gates[branch.area === plan.cable.a ? 0 : 1];
      const gateKey = 'gate/' + plan.cable.key + '/' + branch.area;
      branches.push({
        key: plan.cable.key + '/' + branch.key,
        source: branch.card,
        target: gateKey,
        targetRect: { x: gate.x, y: gate.y, width: 0, height: 0 },
        targetSide: opposite[gate.side],
        targetKey: gateKey,
        branch,
        plan,
      });
    }
  const inner = new Map();
  routeAll([...wires, ...branches], rectangles, cards, tracks, spacing, inner);
  // Between the areas: each cable from gate to gate, around the walls of the other areas.
  const ordered = [...plans].sort((p, q) =>
    distance(p.gates[0], p.gates[1]) - distance(q.gates[0], q.gates[1]) || cmp(p.cable.key, q.cable.key));
  for (const plan of ordered) {
    const [g, h] = plan.gates;
    const trunk = {
      key: plan.cable.key,
      source: plan.cable.a,
      target: plan.cable.b,
      start: { x: g.x, y: g.y },
      finish: { x: h.x, y: h.y },
      side: g.side,
      end: h.side,
      startStub: 22 * spacing,
      finishStub: 22 * spacing,
    };
    const points = choosePath(trunk, wallList, tracks, 0, spacing) ||
      [trunk.start, trunk.finish];
    tracks.push(...segments(points).map((line) => ({ ...line, key: plan.cable.key })));
    plan.points = points;
  }
  for (const [key, r] of inner) if (!r.branch) result.set(key, r);
  for (const r of result.values()) labelRoute(r, r.points, cards, labels, tracks);
  for (const plan of plans) {
    const { cable, gates, points } = plan;
    const route = {
      key: cable.key,
      text: cable.text,
      labelSize: cable.labelSize,
      points,
      path: roundedPath(points, 9 * spacing),
      gates: gates.map(({ x, y, side, open }) => ({ x, y, side, open })),
      branches: [],
    };
    for (const branch of cable.branches) {
      const r = inner.get(cable.key + '/' + branch.key);
      // A branch runs from the gate to a card an arrow of the cable ends at, else from the card to the gate.
      const way = branch.toCard ? [...r.points].reverse() : r.points;
      route.branches.push({ key: branch.key, card: branch.card, toCard: branch.toCard, points: way,
        path: roundedPath(way, 7 * spacing) });
    }
    // The list of a cable keeps to the corridors where it can.
    labelRoute(route, points, cards, labels, tracks, [...walls.values()]);
    const all = [points, ...route.branches.map((b) => b.points)].flat();
    const range = extent(all);
    const x = Math.min(range.left, route.box.x),
      y = Math.min(range.top, route.box.y);
    route.box = {
      x,
      y,
      width: Math.max(range.right, route.box.x + route.box.width) - x,
      height: Math.max(range.bottom, route.box.y + route.box.height) - y,
    };
    result.set(cable.key, route);
  }
  return result;
}
