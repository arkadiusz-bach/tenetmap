import { nodeAppearanceKey } from './assumptions.mjs';

export function hierarchyOf(nodes) {
  const index = new Map();
  for (const node of nodes) {
    // Linked copies use the owner's ID. Keep its original place in the project.
    if (!node.externalReference || !index.has(node.id)) index.set(node.id, node);
  }
  // Place disconnected or cyclic branches under the root so their entries
  // can still be found in a draft with an incomplete parent relationship.
  const done = new Set();
  for (const start of index.keys()) {
    const branch = new Set();
    let node = index.get(start);
    while (node && !done.has(node.id)) {
      if (branch.has(node.id)) {
        index.set(node.id, { ...node, parent: null });
        break;
      }
      branch.add(node.id);
      node = index.get(node.parent);
    }
    for (const id of branch) done.add(id);
  }
  const children = new Map();
  for (const node of index.values()) {
    const parent = index.has(node.parent) ? node.parent : null;
    if (!children.has(parent)) children.set(parent, []);
    children.get(parent).push(node);
  }
  return { index, children };
}

export function visibleBranches(children, expanded) {
  const result = [];
  const stack = (children.get(null) ?? []).map((node) => ({ node, depth: 0 })).reverse();
  while (stack.length) {
    const row = stack.pop();
    result.push(row);
    const nested = children.get(row.node.id);
    if (nested && expanded.get(row.node.id)) {
      for (let i = nested.length - 1; i >= 0; i--) stack.push({ node: nested[i], depth: row.depth + 1 });
    }
  }
  return result;
}

export function opensDiagram(node, children) {
  if (node.type === 'group') return false;
  return node.type === 'diagram' || nodeAppearanceKey(node) === 'assumption_hub' || children.has(node.id);
}

export function tasksByNode(nodesById, tasks) {
  const result = new Map();
  for (const task of tasks) {
    for (const id of new Set(task.anchors ?? [])) {
      if (!nodesById.has(id)) continue;
      if (!result.has(id)) result.set(id, []);
      result.get(id).push(task);
    }
  }
  return result;
}
