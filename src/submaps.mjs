import { isAssumptionHub, nodeAppearanceKey } from './assumptions.mjs';

const collections = { node: 'nodes', edge: 'edges', task: 'tasks' };

export function pathTo(nodes, id) {
  const index = nodes instanceof Map ? nodes : new Map(nodes.map((node) => [node.id, node]));
  const path = [];
  const seen = new Set();
  for (let node = index.get(id); node && !seen.has(node.id); node = index.get(node.parent)) {
    path.push(node);
    seen.add(node.id);
  }
  return path.reverse();
}

export function containingLevel(nodes, id) {
  const path = pathTo(nodes, id);
  for (let i = path.length - 2; i >= 0; i--) {
    if (path[i].type !== 'group') return path[i].id;
  }
  return null;
}

function snapshot(project, changes, side) {
  const data = {};
  for (const [kind, field] of Object.entries(collections)) {
    const items = new Map((project[field] ?? []).map((item) => [item.id, item]));
    for (const change of changes) {
      if (change.kind !== kind) continue;
      if (change[side]) items.set(change.id, change[side]);
      else items.delete(change.id);
    }
    data[field] = items;
  }
  return data;
}

function linksByHub(data) {
  const links = new Map();
  function add(hubId, memberId) {
    if (!isAssumptionHub(data.nodes.get(hubId)) || !data.nodes.has(memberId)) return;
    if (!links.has(hubId)) links.set(hubId, new Set());
    links.get(hubId).add(memberId);
  }
  for (const edge of data.edges.values()) {
    if (edge.relation !== 'assumption' || edge.source === edge.target) continue;
    add(edge.source, edge.target);
    add(edge.target, edge.source);
  }
  return links;
}

function levelView(data, inside, referenceSlots) {
  const children = new Map();
  for (const node of data.nodes.values()) {
    const parent = node.parent ?? null;
    if (!children.has(parent)) children.set(parent, []);
    children.get(parent).push(node);
  }

  const links = linksByHub(data);
  function childCount(id) {
    const kids = children.get(id) || [];
    const linked = links.get(id);
    if (!linked) return kids.length;
    return linked.size + kids.filter((node) => !linked.has(node.id)).length;
  }

  const nodes = [];
  const edges = [];
  const tasks = [];
  const counts = new Map();
  const nodeParents = new Map();
  const anchors = new Map();
  // Group children share their parent's canvas. An ordinary node owns a separate canvas:
  // its deeper descendants are represented by that visible node on the current level.
  let referenceTop = 30;
  const queue = (children.get(inside) ?? []).map((node) => ({ node, representative: null, offsetY: 0 }));
  for (let i = 0; i < queue.length; i++) {
    const { node, representative, offsetY } = queue[i];
    if (anchors.has(node.id)) continue;
    anchors.set(node.id, representative ?? node.id);
    const kids = children.get(node.id) ?? [];
    if (!representative) {
      nodes.push(node.parent != null && node.parent === inside ? { ...node, parent: null } : node);
      nodeParents.set(node.id, node.parent ?? null);
      counts.set(node.id, childCount(node.id));
      referenceTop = Math.max(referenceTop, offsetY + node.y + 170);
    }
    const next = representative ?? (node.type === 'group' ? null : node.id);
    for (const child of kids) queue.push({ node: child, representative: next, offsetY: offsetY + node.y });
  }

  for (const edge of data.edges.values()) {
    const source = anchors.get(edge.source);
    const target = anchors.get(edge.target);
    if (!source || !target) continue;
    const projected = source !== edge.source || target !== edge.target;
    if (source === target && projected) {
      // Work on a hidden internal transition belongs to the visible step in this projection.
      anchors.set(edge.id, source);
      continue;
    }
    edges.push(projected ? { ...edge, source, target } : edge);
    anchors.set(edge.id, edge.id);
  }

  // References are shortcuts to the original node. Build them after the native edges so
  // displaying two linked nodes doesn't also import transitions from their original map.
  for (const id of [...(links.get(inside) || [])].sort()) {
    if (counts.has(id)) continue;
    if (!referenceSlots.has(id)) referenceSlots.set(id, referenceSlots.size);
    const slot = referenceSlots.get(id);
    const referenced = data.nodes.get(id);
    nodes.push({
      ...referenced, parent: null, externalReference: true,
      x: 30 + (slot % 3) * 260, y: referenceTop + Math.floor(slot / 3) * 150,
    });
    counts.set(id, childCount(id));
    nodeParents.set(id, referenced.parent ?? null);
    anchors.set(id, id);
  }
  for (const task of data.tasks.values()) {
    const original = task.anchors ?? [];
    const projected = [...new Set(original.map((id) => anchors.get(id)).filter(Boolean))];
    if (projected.length) {
      const unchanged =
        projected.length === original.length && projected.every((id, i) => original[i] === id);
      tasks.push(unchanged ? task : { ...task, anchors: projected });
    }
  }
  return { nodes, edges, tasks, counts, nodeParents, referenceTop, anchors };
}

export function movedNode(change) {
  const { before, after } = change;
  return change.kind === 'node' && before && after && !before.externalReference && !after.externalReference &&
    (before.x !== after.x || before.y !== after.y || (before.parent ?? null) !== (after.parent ?? null));
}

export function positionOnlyChange(change) {
  if (!change || !movedNode(change)) return false;
  const { before, after } = change;
  const keys = new Set([...Object.keys(before), ...Object.keys(after)]);
  for (const key of keys) {
    if (key === 'x' || key === 'y' || key === 'parent') continue;
    if (before[key] !== after[key] && JSON.stringify(before[key]) !== JSON.stringify(after[key])) return false;
  }
  return true;
}

export function projectLevel(project, changes = [], inside = null) {
  // The same referenced node keeps its slot on both sides of a review.
  const referenceSlots = new Map();
  const base = snapshot(project, changes, 'before');
  const before = levelView(base, inside, referenceSlots);
  let beforeLayout = null;
  const localChanges = [];
  const counts = new Map(before.counts);
  // Removed cards keep their original group in the review of this level.
  const nodeParents = changes.length ? new Map(before.nodeParents) : before.nodeParents;
  if (changes.length) {
    const after = levelView(snapshot(project, changes, 'after'), inside, referenceSlots);
    if (referenceSlots.size && before.referenceTop !== after.referenceTop) {
      const top = Math.max(before.referenceTop, after.referenceTop);
      for (const side of [before, after]) {
        for (const n of side.nodes) if (n.externalReference) n.y += top - side.referenceTop;
      }
    }
    for (const [id, count] of after.counts) counts.set(id, count);
    for (const [id, parent] of after.nodeParents) nodeParents.set(id, parent);
    // Compare the projected worlds, including derived reroutes after a move. A moved
    // vertex leaves one level and appears on the other, while retaining its project ID.
    for (const [kind, field] of Object.entries(collections)) {
      const old = new Map(before[field].map((item) => [item.id, item]));
      const next = new Map(after[field].map((item) => [item.id, item]));
      for (const id of new Set([...old.keys(), ...next.keys()])) {
        const a = old.get(id) ?? null;
        const b = next.get(id) ?? null;
        if (a !== b && JSON.stringify(a) !== JSON.stringify(b)) {
          localChanges.push({ kind, id, before: a, after: b });
        }
      }
    }
    const movedIds = new Set(changes.filter(movedNode).map((change) => change.id));
    const moves = localChanges.filter((change) => movedIds.has(change.id) && movedNode(change));
    if (moves.length) {
      const context = pathTo(base.nodes, inside).findLast((node) => isAssumptionHub(node) || node.type !== 'group');
      beforeLayout = {
        moves,
        singleMoveId: movedIds.size === 1 ? moves[0].id : null,
        nodes: new Map(before.nodes.map((node) => [node.id, node])),
        projectNodes: base.nodes,
        nodeParents: before.nodeParents,
        submapCounts: Object.fromEntries(before.counts),
        compactAssumptions: isAssumptionHub(context),
      };
    }
  }
  return {
    nodes: before.nodes,
    edges: before.edges,
    tasks: before.tasks,
    // Where each element of the project shows on this level, for questions and drafts on the map.
    anchors: before.anchors,
    changes: localChanges,
    beforeLayout,
    submapCounts: Object.fromEntries(counts),
    nodeParents,
  };
}

export function highlightedGroupNodes(nodes, children, collapsed, selected) {
  const related = new Set();
  const item = nodes.get(selected);
  if (!item) return related;
  for (const parent of pathTo(nodes, item.parent)) {
    if (parent.type === 'group') related.add(parent.id);
  }
  if (item.type === 'group') {
    const pending = [item.id];
    for (let i = 0; i < pending.length; i++) {
      if (collapsed.has(pending[i])) continue;
      for (const child of children.get(pending[i]) || []) {
        if (child === selected || related.has(child)) continue;
        related.add(child);
        if (nodes.get(child)?.type === 'group') pending.push(child);
      }
    }
  }
  return related;
}

export function isFolderHeader(item, children) {
  return item.type === 'group' && !item.externalReference && (children.get(item.id)?.length ?? 0) > 0;
}

export function visibleNodeTypes(level, collapsed, hideFolders = false) {
  const nodes = new Map(level.nodes.map((node) => [node.id, node]));
  for (const change of level.changes) {
    if (change.kind === 'node') nodes.set(change.id, change.after || change.before);
  }
  const folded = new Set(collapsed);
  const children = new Map();
  const visible = [];
  for (const node of nodes.values()) {
    if (!nodes.has(node.parent)) visible.push(node);
    else {
      if (!children.has(node.parent)) children.set(node.parent, []);
      children.get(node.parent).push(node);
    }
  }
  const types = new Set();
  for (let i = 0; i < visible.length; i++) {
    const node = visible[i];
    const hiddenHeader = hideFolders && isFolderHeader(node, children);
    if (!hiddenHeader) types.add(nodeAppearanceKey(node));
    if (hiddenHeader || !folded.has(node.id)) {
      for (const child of children.get(node.id) || []) visible.push(child);
    }
  }
  return types;
}
