import { pathTo } from './submaps.mjs';

const TONES = 10;

function chooseTone(id, usage, parentTone) {
  let hash = 0;
  for (const char of id) hash = (Math.imul(hash, 31) + char.codePointAt(0)) >>> 0;
  const first = hash % TONES;
  let best = first;
  for (let offset = 1; offset < TONES; offset++) {
    const tone = (first + offset) % TONES;
    if (usage[tone] < usage[best] || (usage[tone] === usage[best] && best === parentTone)) best = tone;
  }
  usage[best]++;
  return best;
}

function count(counts, name) {
  counts.set(name, (counts.get(name) || 0) + 1);
}

const nameOf = (node) => node.label?.trim() || node.id;
const keyOf = (name) => name.toLocaleLowerCase('pl');

export function makeGroupIndex(nodes) {
  const byId = new Map(nodes.map((node) => [node.id, node]));
  const groups = [];
  const names = new Map();
  const shortNames = new Map();
  const paths = new Map();
  for (const node of byId.values()) {
    if (node.type !== 'group') continue;
    const path = pathTo(byId, node.id);
    const label = nameOf(node);
    const parent = byId.get(node.parent);
    const short = parent ? label + ' · ' + nameOf(parent) : label;
    const full = path.map(nameOf).join(' › ');
    groups.push({ node, label, short, full, depth: path.length });
    count(names, keyOf(label));
    count(shortNames, keyOf(short));
    count(paths, keyOf(full));
  }

  // Parents have their own tone before allocating to siblings. Stable IDs break
  // ties independently of titles, coordinates and the server's display order.
  groups.sort((a, b) => {
    if (a.depth !== b.depth) return a.depth - b.depth;
    if (a.node.id === b.node.id) return 0;
    return a.node.id < b.node.id ? -1 : 1;
  });
  const index = new Map();
  const usages = new Map();
  const pathOrdinals = new Map();
  for (const { node, label, short, full } of groups) {
    const parentId = byId.has(node.parent) ? node.parent : null;
    if (!usages.has(parentId)) usages.set(parentId, Array(TONES).fill(0));
    const tone = chooseTone(node.id, usages.get(parentId), index.get(parentId)?.tone);
    let pathLabel = full;
    let displayLabel = label;
    if (names.get(keyOf(label)) > 1) {
      if (paths.get(keyOf(full)) > 1) {
        count(pathOrdinals, keyOf(full));
        pathLabel += ' (' + pathOrdinals.get(keyOf(full)) + ')';
      }
      displayLabel = shortNames.get(keyOf(short)) === 1 ? short : pathLabel;
    }
    index.set(node.id, { id: node.id, label, displayLabel, pathLabel, tone });
  }
  return index;
}

const noGroups = Object.freeze([]);

// Each list runs from the outermost group to the node's own group, inclusive.
// Ordinary nodes share their parent's list, including across diagram levels.
export function makeGroupTrails(nodes, groupIndex) {
  const byId = nodes instanceof Map ? nodes : new Map(nodes.map((n) => [n.id, n]));
  const trails = new Map();
  for (const start of byId.values()) {
    if (trails.has(start.id)) continue;
    const branch = [];
    const positions = new Map();
    let node = start;
    while (node && !trails.has(node.id) && !positions.has(node.id)) {
      positions.set(node.id, branch.length);
      branch.push(node);
      node = byId.get(node.parent);
    }

    if (node && positions.has(node.id)) {
      // Older hierarchies or a diff can temporarily form a cycle. Like pathTo,
      // visit each member once. Each group's own trail ends with that group.
      const cycle = branch.splice(positions.get(node.id)).reverse();
      const groups = cycle.map((member) => groupIndex.get(member.id)).filter(Boolean);
      let trail = groups.length ? groups : noGroups;
      let i = 0;
      for (const member of cycle) {
        if (groupIndex.has(member.id)) {
          i++;
          trail = i === groups.length ? groups : groups.slice(i).concat(groups.slice(0, i));
        }
        trails.set(member.id, trail);
      }
    }
    let trail = trails.get(node?.id) ?? noGroups;
    for (let i = branch.length - 1; i >= 0; i--) {
      const { id } = branch[i];
      const group = groupIndex.get(id);
      if (group) trail = [...trail, group];
      trails.set(id, trail);
    }
  }
  return trails;
}
