// Where the System's editors put new elements of the map (task T-28).
import { isAssumptionHub } from './assumptions.mjs';

/** The places of the project's assumptions: each top-level collection and the groups inside it, with their paths. */
export function assumptionPlaces(nodes) {
  const byParent = new Map();
  for (const n of nodes) {
    const k = n.parent ?? null;
    if (!byParent.has(k)) byParent.set(k, []);
    byParent.get(k).push(n);
  }
  const out = [];
  const walk = (n, path) => {
    out.push({ id: n.id, path: path.concat(n.label || n.id).join(' › ') });
    for (const c of byParent.get(n.id) || []) if (c.type === 'group') walk(c, path.concat(n.label || n.id));
  };
  for (const hub of byParent.get(null) || []) if (isAssumptionHub(hub)) walk(hub, []);
  return out;
}

/** The groups of product functions, with their paths, from the features the System lists. */
export function featureGroups(features) {
  return (features || [])
    .filter((f) => f.type === 'group')
    .map((f) => ({ id: f.id, path: [...(f.path || []), f.label].join(' › ') }));
}

/** A free place for a new node among `nodes`: rows of three cards, clear of the ones already there. */
export function freePosition(nodes) {
  for (let i = 0; ; i++) {
    const x = 30 + (i % 3) * 270;
    const y = 20 + Math.floor(i / 3) * 164;
    // Leave room between the 212 px cards for arrows when adding to an existing row.
    if (nodes.every((node) => Math.abs(node.x - x) >= 238 || Math.abs(node.y - y) >= 95)) {
      return { x, y };
    }
  }
}
