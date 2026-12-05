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
function ports(edges, rectangles, spacing) {
  const bySide = new Map();
  function add(id, side, key, other, ends, name) {
    const group = id + '\0' + side;
    if (!bySide.has(group)) bySide.set(group, []);
    bySide.get(group).push({ id, side, key, other, ends, name });
  }
  const routed = edges.map((edge) => {
    const a = rectangles.get(edge.source),
      b = rectangles.get(edge.target);
    const p = middle(a),
      q = middle(b);
    const dx = q.x - p.x,
      dy = q.y - p.y;
    const loop = edge.source === edge.target;
    const side = loop
      ? 'right'
      : Math.abs(dx) / a.width >= Math.abs(dy) / a.height
        ? dx >= 0
          ? 'right'
          : 'left'
        : dy >= 0
          ? 'bottom'
          : 'top';
    const end = loop ? 'top' : opposite[side];
    const result = { ...edge, side, end, sourceCenter: port(a, side, 0), targetCenter: port(b, end, 0) };
    add(edge.source, side, edge.key, q, result, 'start');
    add(edge.target, end, edge.key, p, result, 'finish');
    return result;
  });
  for (const list of bySide.values()) {
    const { id, side } = list[0];
    const rect = rectangles.get(id);
    const axis = sideways(side) ? 'y' : 'x';
    list.sort((a, b) => a.other[axis] - b.other[axis] || cmp(a.key, b.key));
    const space = (sideways(side) ? rect.height : rect.width) - 22 * spacing;
    const step = Math.min(20 * spacing, Math.max(0, space) / Math.max(1, list.length - 1));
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

function placeLabel(text, points, cards, previous, nearbyTracks) {
  const width = Math.min(146, Math.max(22, text.length * 6.4 + 12));
  const height = text.length * 6.4 + 12 > width ? 34 : 21;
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
      for (const rect of [...cards, ...previous]) {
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

export function routeEdges(edges, rectangles, spacing = 1) {
  const cards = Array.from(rectangles.values(), (r) => box(r.x, r.y, r.x + r.width, r.y + r.height));
  const result = new Map(),
    tracks = [],
    labels = [],
    loops = new Map();
  const ordered = ports(edges, rectangles, spacing).sort(
    (a, b) => distance(a.start, a.finish) - distance(b.start, b.finish) || cmp(a.key, b.key),
  );
  for (const e of ordered) {
    const loopIndex = loops.get(e.source) || 0;
    if (e.source === e.target) loops.set(e.source, loopIndex + 1);
    const points = choosePath(e, cards, tracks, loopIndex, spacing);
    const lines = segments(points).map((line) => ({ ...line, key: e.key }));
    tracks.push(...lines);
    result.set(e.key, { ...e, points, path: roundedPath(points, 7 * spacing) });
  }
  for (const r of result.values()) {
    const range = box(
      Math.min(...r.points.map((p) => p.x)),
      Math.min(...r.points.map((p) => p.y)),
      Math.max(...r.points.map((p) => p.x)),
      Math.max(...r.points.map((p) => p.y)),
    );
    if (r.text) {
      r.label = placeLabel(
        r.text,
        r.points,
        cards.filter((c) => intersects(range, c, 200)),
        labels.filter((c) => intersects(range, c, 200)),
        tracks.filter((t) => t.key !== r.key && intersects(range, t, 200)),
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
  return result;
}
