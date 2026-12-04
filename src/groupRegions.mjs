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

export function buildGroupRegions({ rectangles, nodes, expandedGroups, scopeGroupId, nodeParents }) {
  const members = new Map();
  const scope = [];
  let scopeHasCard = false;
  for (const [id, rect] of rectangles) {
    const node = nodes.get(id);
    if (!node || node.externalReference) continue;
    if (id !== node.parent && expandedGroups.has(node.parent) && rectangles.has(node.parent)) {
      if (!members.has(node.parent)) members.set(node.parent, [rectangles.get(node.parent)]);
      members.get(node.parent).push(rect);
    }
    if (scopeGroupId != null && (nodeParents?.get(id) ?? node.parent) === scopeGroupId) {
      scope.push(rect);
      if (node.type !== 'group') scopeHasCard = true;
    }
  }
  if (!members.size && scopeHasCard) members.set(scopeGroupId, scope);
  return [...members].map(([id, rects]) => ({ id, ...contour(rects) }));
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
