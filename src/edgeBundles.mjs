// An arrow whose end hides in a collapsed group is drawn to the card of that group. Several of them between
// the same two cards used to be parallel lines that pointed at nothing a reader could see. They are drawn as
// one line with their count, and the line lists what it stands for.

function pairOf(source, target) {
  return source < target ? [source, target] : [target, source];
}

// One line stands for the arrows of both directions. It points the way most of them go.
function summary(a, b, forward, backward) {
  const [source, target] = forward >= backward ? [a, b] : [b, a];
  return { source, target, both: forward > 0 && backward > 0 };
}

// `wires` are the arrows between visible ends: { key, source, target, item, former, state, text }.
// An arrow is lifted when one of its real ends is hidden: item.source or item.target is not what is drawn.
export function bundleWires(wires) {
  const result = [];
  const bundles = new Map();
  for (const wire of wires) {
    const lifted = wire.item.source !== wire.source || wire.item.target !== wire.target;
    // The earlier route of a rerouted arrow is shown by itself in a review.
    if (!lifted || wire.former) {
      result.push(wire);
      continue;
    }
    const [a, b] = pairOf(wire.source, wire.target);
    const key = a + '\0' + b;
    if (!bundles.has(key)) {
      bundles.set(key, { a, b, wires: [] });
      result.push(bundles.get(key));
    }
    bundles.get(key).wires.push(wire);
  }
  return result.map((entry) => {
    if (!entry.wires) return entry;
    if (entry.wires.length === 1) return entry.wires[0];
    const forward = entry.wires.filter((wire) => wire.source === entry.a).length;
    const { source, target, both } = summary(entry.a, entry.b, forward, entry.wires.length - forward);
    const states = new Set(entry.wires.map((wire) => wire.state || ''));
    return {
      key: 'bundle/' + source + '/' + target,
      source,
      target,
      both,
      bundle: entry.wires,
      // A draft that changes some of the arrows shows on the line as an edit of it.
      state: states.size === 1 ? entry.wires[0].state : 'edited',
      text: String(entry.wires.length),
    };
  });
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
