// A group shares the canvas of its level, and so does a flow diagram: both open in place as a frame
// around what they hold. A diagram also keeps its own tab. Sequence and assumption diagrams are drawn
// in their own way, so they open only in a tab, like any card with a subdiagram.
export function opensInPlace(node) {
  return node?.type === 'group' || (node?.type === 'diagram' && (node.diagram_kind ?? 'flow') === 'flow');
}
