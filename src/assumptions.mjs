// Names that make an ordinary root node the global assumption collection of the project, in English and in Polish.
// internal/store keeps the same list.
const HUB_NAMES = [
  'assumptions',
  'project assumptions',
  'general assumptions',
  'założenia',
  'założenia projektu',
  'założenia ogólne',
];

export function isAssumptionHub(node) {
  if (!node) return false;
  if (node.type === 'diagram') return node.diagram_kind === 'assumptions';
  const label = node.label?.trim().toLocaleLowerCase('pl');
  return HUB_NAMES.includes(label);
}

export function nodeAppearanceKey(node) {
  return node?.type && node.type !== 'assumption' && isAssumptionHub(node) ? 'assumption_hub' : node?.type;
}

function memberFilter(project, hubIds, includeFreeRoots = false) {
  const groupsByParent = new Map();
  for (const node of project.nodes) {
    if (node.type !== 'group' || isAssumptionHub(node)) continue;
    if (!groupsByParent.has(node.parent)) groupsByParent.set(node.parent, []);
    groupsByParent.get(node.parent).push(node.id);
  }
  const containers = new Set(hubIds);
  for (const parent of containers) {
    for (const group of groupsByParent.get(parent) || []) containers.add(group);
  }
  const linked = new Set();
  for (const { relation, source, target } of project.edges || []) {
    if (relation !== 'assumption' || source === target) continue;
    if (hubIds.has(source)) linked.add(target);
    if (hubIds.has(target)) linked.add(source);
  }
  return (node) =>
    linked.has(node.id) ||
    (node.type === 'assumption' && (containers.has(node.parent) || (includeFreeRoots && !node.parent)));
}

export function assumptionsForHub(project, hubId) {
  if (!isAssumptionHub(project.nodes.find((node) => node.id === hubId))) return [];
  return project.nodes.filter(memberFilter(project, new Set([hubId])));
}

export function projectAssumptionFilter(project) {
  const global = project.nodes.filter((node) => !node.parent && isAssumptionHub(node));
  return memberFilter(project, new Set(global.map((node) => node.id)), true);
}

export function projectAssumptions(project) {
  return project.nodes.filter(projectAssumptionFilter(project));
}
