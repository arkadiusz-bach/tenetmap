const point = ([x, y]) => Math.round(x * 10) / 10 + ',' + Math.round(y * 10) / 10;
const cross = (a, b, c) => (b[0] - a[0]) * (c[1] - a[1]) - (b[1] - a[1]) * (c[0] - a[0]);

function corners({ x, y, width, height }, pad) {
  return [[x - pad, y - pad], [x + width + pad, y - pad],
    [x + width + pad, y + height + pad], [x - pad, y + height + pad]];
}

function roundedPath(vertices, radius) {
  function towards(a, b) {
    const dx = b[0] - a[0], dy = b[1] - a[1];
    const fraction = Math.min(0.5, radius / Math.hypot(dx, dy));
    return [a[0] + dx * fraction, a[1] + dy * fraction];
  }
  const last = vertices.length - 1;
  return vertices.map((v, i) => {
    const before = towards(v, vertices[i ? i - 1 : last]);
    const after = towards(v, vertices[i === last ? 0 : i + 1]);
    return (i ? 'L' : 'M') + point(before) + 'Q' + point(v) + ' ' + point(after);
  }).join('') + 'Z';
}

function contour(rects) {
  const points = rects.flatMap((r) => corners(r, 18))
    .sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  function halfHull(points) {
    const hull = [];
    for (const p of points) {
      while (hull.length >= 2 && cross(hull.at(-2), hull.at(-1), p) <= 0) hull.pop();
      hull.push(p);
    }
    hull.pop();
    return hull;
  }
  const left = points[0][0], right = points.at(-1)[0];
  const upper = halfHull(points);
  const hull = upper.concat(halfHull(points.reverse()));
  let top = Infinity, bottom = -Infinity;
  for (const [, y] of hull) {
    top = Math.min(top, y);
    bottom = Math.max(bottom, y);
  }
  return { d: roundedPath(hull, 20), box: { x: left, y: top, width: right - left, height: bottom - top } };
}

export const FRAME_PAD = 12;

// The frame of an open group is the box around its title and everything visible inside it, however deep.
// Its top edge runs through the middle of the title, so the title sits on the outline, and the frame of a
// nested group lies inside the frame of its parent. Parents come first, so nested frames paint over them.
export function buildGroupFrames({ rectangles, nodes, expandedGroups }) {
  const framed = (id) => expandedGroups.has(id) && rectangles.has(id);
  const members = new Map();
  for (const id of rectangles.keys()) {
    const node = nodes.get(id);
    if (!node || node.externalReference || node.parent === id || !framed(node.parent)) continue;
    if (!members.has(node.parent)) members.set(node.parent, []);
    members.get(node.parent).push(id);
  }
  const frames = new Map();
  const open = new Set();
  function frame(id, depth) {
    // A review can show a cycle of parents for a moment. Each group still gets one frame.
    if (frames.has(id) || open.has(id)) return frames.get(id);
    open.add(id);
    const title = rectangles.get(id);
    let left = title.x,
      top = title.y + title.height / 2,
      right = title.x + title.width,
      bottom = title.y + title.height + FRAME_PAD;
    for (const member of members.get(id) || []) {
      const card = rectangles.get(member);
      const inner = framed(member) ? frame(member, depth + 1)?.box : null;
      for (const box of inner ? [card, inner] : [card]) {
        left = Math.min(left, box.x - FRAME_PAD);
        top = Math.min(top, box.y - FRAME_PAD);
        right = Math.max(right, box.x + box.width + FRAME_PAD);
        bottom = Math.max(bottom, box.y + box.height + FRAME_PAD);
      }
    }
    open.delete(id);
    const result = { id, depth, box: { x: left, y: top, width: right - left, height: bottom - top } };
    frames.set(id, result);
    return result;
  }
  for (const id of rectangles.keys()) if (framed(id) && !framed(nodes.get(id)?.parent)) frame(id, 0);
  for (const id of rectangles.keys()) if (framed(id)) frame(id, 0);
  return [...frames.values()].sort((a, b) => a.depth - b.depth);
}

// The path views have no folder headers. Use the cards that actually carry a label.
export function trailMembers(graphNodes, includeAncestors) {
  const members = new Map();
  for (const { id, data } of graphNodes) {
    const trail = data.membershipTrail;
    for (const group of includeAncestors ? trail : trail.slice(-1)) {
      if (!members.has(group.id)) members.set(group.id, []);
      members.get(group.id).push(id);
    }
  }
  return members;
}

export function trailContours(members, rectangles, ids) {
  const regions = [];
  for (const id of ids) {
    const cards = members.get(id);
    if (cards?.length) regions.push({ id, ...contour(cards.map((card) => rectangles.get(card))) });
  }
  return regions;
}
