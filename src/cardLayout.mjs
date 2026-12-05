import { groupLayout } from './groupLayout.mjs';
import { makeGroupIndex, makeGroupTrails } from './groupMembership.mjs';
import { isFolderHeader } from './submaps.mjs';

export const MEMBERSHIP_ROW_HEIGHT = 18;
const noTrail = [];

export function layoutCards(nodes, data, cardDetails) {
  const children = new Map();
  for (const n of nodes.values())
    if (n.parent) {
      if (!children.has(n.parent)) children.set(n.parent, []);
      children.get(n.parent).push(n.id);
    }

  const hideFolders = data.showGroupOutlines === false;
  const savedFolds = new Set(data.collapsed);
  const collapsed = hideFolders ? new Set() : savedFolds;
  const scheme = data.style === 'scheme';
  const sourceNodes = data.projectNodes ?? nodes;
  const groupIndex = data.groupIndex ?? makeGroupIndex([...sourceNodes.values()]);
  const groupTrails = data.groupTrails ?? makeGroupTrails(sourceNodes, groupIndex);
  // Tabs and linked assumptions can have a different layout parent from their project parent.
  const sourceParent = (item) => data.nodeParents ? data.nodeParents.get(item.id) : item.parent;
  const trailFor = (item) => groupTrails.get(sourceParent(item)) ?? noTrail;
  const ownerGroup = (item) => groupIndex.get(sourceParent(item));
  // Reserve space for the path in both layouts so toggling labels does not move open cards.
  const reservedRows = (item) => isFolderHeader(item, children) ? Number(!!ownerGroup(item)) : trailFor(item).length;
  const { expandedGroups, rectangles: layoutRects, visible, collectionAxes } = groupLayout(
    nodes,
    children,
    collapsed,
    { ...data, compactFoldedLayout: savedFolds.size > 0 },
    (item, expanded) => {
      const count =
        item.type === 'group' ? children.get(item.id)?.length || 0 : data.submapCounts?.[item.id] || 0;
      const details = cardDetails(item, count);
      // The title of an open group is one row, on the outline of its frame.
      const height = expanded
        ? 38
        : scheme
          ? details.visible
            ? 86
            : 64
          : details.caption
            ? 58
            : 48;
      return { width: scheme ? 184 : 212, height: height + reservedRows(item) * MEMBERSHIP_ROW_HEIGHT };
    },
  );
  const rectangles = new Map();
  for (const [id, rect] of layoutRects) {
    const item = nodes.get(id);
    if (hideFolders && isFolderHeader(item, children)) continue;
    // A frame names the group of its cards. Only a card shown outside its group keeps a row for that name.
    const spareRows = hideFolders ? 0 : reservedRows(item) - Number(!!(item.externalReference && ownerGroup(item)));
    rectangles.set(id, spareRows ? { ...rect, height: rect.height - spareRows * MEMBERSHIP_ROW_HEIGHT } : rect);
  }

  return { nodes, children, hideFolders, collapsed, groupIndex, groupTrails, trailFor, ownerGroup,
    expandedGroups, rectangles, visible, collectionAxes };
}

// A hidden folder has no card of its own. Its footprint follows the visible
// native descendants, including cards belonging to deeper nested folders.
function moveRectangles(ids, layout) {
  const result = new Map();
  const hiddenGroups = new Set();
  for (const id of ids) {
    const rect = layout.rectangles.get(id);
    if (rect) result.set(id, rect);
    else if (layout.hideFolders && layout.expandedGroups.has(id)) hiddenGroups.add(id);
  }
  if (!hiddenGroups.size) return result;
  for (const [id, rect] of layout.rectangles) {
    const node = layout.nodes.get(id);
    if (node.externalReference) continue;
    for (const group of layout.trailFor(node)) {
      if (!hiddenGroups.has(group.id)) continue;
      const previous = result.get(group.id);
      if (!previous) result.set(group.id, { ...rect });
      else {
        const right = Math.max(previous.x + previous.width, rect.x + rect.width);
        const bottom = Math.max(previous.y + previous.height, rect.y + rect.height);
        previous.x = Math.min(previous.x, rect.x);
        previous.y = Math.min(previous.y, rect.y);
        previous.width = right - previous.x;
        previous.height = bottom - previous.y;
      }
    }
  }
  return result;
}

export function compareCardPositions(base, data, displayed, cardDetails) {
  const before = layoutCards(base.nodes, {
    ...data, ...base, groupIndex: undefined, groupTrails: undefined,
    compactGroups: base.projectNodes.size > 100,
  }, cardDetails);
  const ids = base.moves.map((c) => c.id);
  const oldRects = moveRectangles(ids, before);
  const drawnRects = moveRectangles(ids, displayed);
  const moves = [];
  for (const change of base.moves) {
    const from = oldRects.get(change.id);
    const to = drawnRects.get(change.id);
    if (!from || !to || (Math.abs(to.x - from.x) < 0.001 && Math.abs(to.y - from.y) < 0.001)) continue;
    moves.push({ id: change.id, label: change.after.label, before: from, after: to });
  }
  return moves;
}
