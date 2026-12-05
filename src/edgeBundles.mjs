// Arrows joined into one line where single arrows cannot be read.

function pairOf(source, target) {
  return source < target ? [source, target] : [target, source];
}

// One line stands for the arrows of both directions. It points the way most of them go.
function summary(a, b, forward, backward) {
  const [source, target] = forward >= backward ? [a, b] : [b, a];
  return { source, target, both: forward > 0 && backward > 0 };
}

// From far away the arrows between single cards cannot be read. Every outermost box of the level then
// stands for all it holds: one line is drawn for each pair of boxes that any arrow joins.
// `areaOf` gives the outermost box of an element, or nothing for an element that is not drawn.
export function areaWires(edges, areaOf) {
  const pairs = new Map();
  for (const edge of edges) {
    const source = areaOf(edge.source),
      target = areaOf(edge.target);
    if (!source || !target || source === target) continue;
    const [a, b] = pairOf(source, target);
    const key = a + '\0' + b;
    if (!pairs.has(key)) pairs.set(key, { a, b, forward: 0, backward: 0, links: 0 });
    const pair = pairs.get(key);
    pair[source === a ? 'forward' : 'backward']++;
    if (edge.relation === 'assumption') pair.links++;
  }
  return Array.from(pairs.values(), ({ a, b, forward, backward, links }) => {
    const { source, target, both } = summary(a, b, forward, backward);
    const count = forward + backward;
    // Links to assumptions have no direction. A line of nothing else is drawn like them.
    return { key: 'area/' + source + '/' + target, source, target, both, count, reference: links === count };
  });
}
