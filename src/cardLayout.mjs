import { opensInPlace } from './containers.mjs';
import { groupLayout } from './groupLayout.mjs';
import { makeGroupIndex } from './groupMembership.mjs';
import { buildGroupFrames } from './groupRegions.mjs';

export const MEMBERSHIP_ROW_HEIGHT = 18;
// A collapsed group lists the elements inside it that arrows reach, one row each.
export const PORT_ROW_HEIGHT = 22;
export const PORT_PADDING = 10;
export function portSpace(rows) {
  return rows ? PORT_PADDING + rows * PORT_ROW_HEIGHT : 0;
}

export function layoutCards(nodes, data, cardDetails) {
  const children = new Map();
  for (const n of nodes.values())
    if (n.parent) {
      if (!children.has(n.parent)) children.set(n.parent, []);
      children.get(n.parent).push(n.id);
    }

  const collapsed = new Set(data.collapsed);
  const scheme = data.style === 'scheme';
  const sourceNodes = data.projectNodes ?? nodes;
  const groupIndex = data.groupIndex ?? makeGroupIndex([...sourceNodes.values()]);
  // Tabs and linked assumptions can have a different layout parent from their project parent.
  const sourceParent = (item) => data.nodeParents ? data.nodeParents.get(item.id) : item.parent;
  const ownerGroup = (item) => groupIndex.get(sourceParent(item));
  const { expandedGroups, rectangles, visible, collectionAxes } = groupLayout(
    nodes,
    children,
    collapsed,
    { ...data, compactFoldedLayout: collapsed.size > 0 },
    (item, expanded) => {
      const count =
        opensInPlace(item) ? children.get(item.id)?.length || 0 : data.submapCounts?.[item.id] || 0;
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
      // A frame names the group of its cards. Only a card shown outside its group has a row for that name.
      const named = item.externalReference && ownerGroup(item);
      const ports = expanded ? 0 : portSpace(data.portRows?.get(item.id)?.length || 0);
      return { width: scheme ? 184 : 212, height: height + ports + (named ? MEMBERSHIP_ROW_HEIGHT : 0) };
    },
  );

  return { nodes, children, collapsed, groupIndex, ownerGroup, expandedGroups, rectangles, visible, collectionAxes };
}

// A card moves as its own rectangle. An open group moves with everything inside it, so its trace is its frame.
function moveRectangles(ids, layout) {
  const result = new Map();
  let frames;
  for (const id of ids) {
    const rect = layout.rectangles.get(id);
    if (!rect) continue;
    if (layout.expandedGroups.has(id)) {
      frames ??= new Map(buildGroupFrames(layout).map((frame) => [frame.id, frame.box]));
      const frame = frames.get(id);
      // The frame starts at the middle of the title. The trace takes the whole title in.
      result.set(id, frame ? { ...frame, y: rect.y, height: frame.y + frame.height - rect.y } : rect);
    } else result.set(id, rect);
  }
  return result;
}

// `layout` places the cards before the draft as the map places them now, `layoutCards` unless the map has
// a layout of its own.
export function compareCardPositions(base, data, displayed, cardDetails, layout = layoutCards) {
  const before = layout(base.nodes, {
    ...data, ...base, groupIndex: undefined,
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
