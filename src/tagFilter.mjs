import { isAssumptionHub } from './assumptions.mjs';
import { t } from './i18n.mjs';

export function mapTagIndex(project, assumptions) {
  const keys = new Map();
  const labels = new Map();
  const actorKeys = new Set();
  const rules = new Set(assumptions.map((n) => n.id));
  for (const node of project.nodes) {
    const values = new Set();
    function add(label, actor = false) {
      const name = label.trim();
      if (!name) return;
      const normalized = name.toLocaleLowerCase('pl');
      // Tag keys from older sessions are always lowercase, even for a literal
      // tag beginning with the reserved prefix. Uppercase keeps them disjoint.
      const key = actor ? '\u0000ACTOR:' + normalized : normalized;
      if (actor) actorKeys.add(key);
      values.add(key);
      if (!labels.has(key)) labels.set(key, name);
    }
    for (const tag of node.tags || []) add(tag);
    if (node.type === 'assumption' || rules.has(node.id) || isAssumptionHub(node)) add(t('Assumptions'));
    for (const actor of node.actors || []) add(actor, true);
    keys.set(node.id, values);
  }
  return { keys, labels, actorKeys };
}

export function filterMapTags(project, index, selected) {
  if (!selected.length) return project;
  const parents = new Map(),
    children = new Map(),
    matched = new Set();
  for (const n of project.nodes) {
    parents.set(n.id, n.parent);
    if (!children.has(n.parent)) children.set(n.parent, []);
    children.get(n.parent).push(n.id);
    if (selected.some((key) => index.keys.get(n.id)?.has(key))) matched.add(n.id);
  }
  // Keep the contents of a tagged diagram and the path to nested matches.
  // Ancestors kept only for navigation must not pull in unrelated siblings.
  const visible = new Set(matched);
  for (const id of visible) for (const child of children.get(id) || []) visible.add(child);
  for (const id of matched) {
    for (let parent = parents.get(id); parent && !visible.has(parent); parent = parents.get(parent))
      visible.add(parent);
  }
  return {
    ...project,
    nodes: project.nodes.filter((n) => visible.has(n.id)),
    edges: project.edges.filter((e) => visible.has(e.source) && visible.has(e.target)),
  };
}
