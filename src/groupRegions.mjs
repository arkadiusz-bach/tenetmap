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
