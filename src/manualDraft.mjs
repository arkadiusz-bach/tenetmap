import { t } from './i18n.mjs';

// The working copy is local to the editor. The server validates and commits the
// compiled operations against the revision of the original project.
const collections = { node: 'nodes', edge: 'edges', task: 'tasks' };

function index(items) {
  return new Map(items.map((item) => [item.id, item]));
}

function sameValue(a, b) {
  if (a === b) return true;
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object') return false;
  if (Array.isArray(a) !== Array.isArray(b)) return false;
  const keys = Object.keys(a);
  return (
    keys.length === Object.keys(b).length &&
    keys.every((key) => Object.hasOwn(b, key) && sameValue(a[key], b[key]))
  );
}

function newElement(kind, id, count) {
  const element = { id, label: '', description: '', assumptions: [] };
  if (kind === 'edge') return { ...element, condition: '' };
  return {
    ...element,
    type: 'action',
    parent: null,
    owner: null,
    x: (count % 4) * 260,
    y: Math.floor(count / 4) * 150,
  };
}

export function previewDraft(project, operations) {
  if (!operations.length) return project;
  const tables = {
    node: index(project.nodes),
    edge: index(project.edges),
    task: index(project.tasks),
  };
  for (const { kind, id, op, values = {} } of operations) {
    if (!Object.hasOwn(collections, kind) || !['add', 'update', 'remove'].includes(op))
      throw new Error(t('Unknown draft operation.'));
    if (kind === 'task' && (op !== 'update' || Object.keys(values).some((key) => key !== 'anchors')))
      throw new Error(t('On the map, only the pins of a task can change.'));
    const table = tables[kind];
    const current = table.get(id);
    if (op === 'add' && current) throw new Error(t('Element {id} already exists.', { id }));
    if (op !== 'add' && !current) throw new Error(t('Element {id} no longer exists.', { id }));
    if (op === 'remove') {
      table.delete(id);
    } else {
      const updated = { ...(current || newElement(kind, id, table.size)), ...values, id };
      if (kind === 'node' && updated.sequence == null) delete updated.sequence;
      table.set(id, updated);
    }
  }

  // Cascade after applying the complete batch. A child moved out of a removed
  // group, or an edge rerouted away from a removed node, must survive.
  const children = new Map();
  for (const node of tables.node.values()) {
    if (node.parent == null) continue;
    if (!children.has(node.parent)) children.set(node.parent, []);
    children.get(node.parent).push(node.id);
  }
  const removed = new Set(project.nodes.filter((n) => !tables.node.has(n.id)).map((n) => n.id));
  const queue = [...removed];
  for (let i = 0; i < queue.length; i++) {
    for (const id of children.get(queue[i]) || []) {
      if (!tables.node.delete(id)) continue;
      removed.add(id);
      queue.push(id);
    }
  }
  for (const edge of tables.edge.values()) {
    if (removed.has(edge.source) || removed.has(edge.target)) tables.edge.delete(edge.id);
  }
  for (const edge of project.edges) if (!tables.edge.has(edge.id)) removed.add(edge.id);
  for (const task of tables.task.values()) {
    const anchors = task.anchors || [];
    if (!task.anchors || anchors.some((id) => removed.has(id)))
      tables.task.set(task.id, { ...task, anchors: anchors.filter((id) => !removed.has(id)) });
  }
  return {
    ...project,
    nodes: [...tables.node.values()],
    edges: [...tables.edge.values()],
    tasks: [...tables.task.values()],
  };
}

export function compileDraft(baseProject, workingProject) {
  if (baseProject.id !== workingProject.id) throw new Error(t('The draft belongs to another project.'));
  if (baseProject.revision !== workingProject.revision) throw new Error(t('The base revision of the draft changed.'));
  const result = [];
  const deleted = new Set();
  for (const kind of ['node', 'edge']) {
    const field = collections[kind];
    const before = index(baseProject[field]);
    const after = index(workingProject[field]);
    for (const item of before.values()) {
      if (after.has(item.id)) continue;
      deleted.add(item.id);
      // The server removes descendants and incident edges in the same change.
      if (kind === 'node' && before.has(item.parent) && !after.has(item.parent)) continue;
      if (kind === 'edge' && (deleted.has(item.source) || deleted.has(item.target))) continue;
      result.push({ kind, id: item.id, op: 'remove' });
    }
    for (const { id, ...fields } of after.values()) {
      const original = before.get(id);
      if (!original) {
        result.push({ kind, id, op: 'add', values: fields });
        continue;
      }
      const values = {};
      for (const [key, value] of Object.entries(fields))
        if (!sameValue(original[key], value)) values[key] = value;
      if (kind === 'node' && original.sequence && !fields.sequence) values.sequence = null;
      if (Object.keys(values).length) result.push({ kind, id, op: 'update', values });
    }
  }
  const tasks = index(baseProject.tasks);
  for (const task of workingProject.tasks) {
    const original = tasks.get(task.id);
    if (!original) continue;
    const retained = (original.anchors || []).filter((id) => !deleted.has(id));
    if (!sameValue(retained, task.anchors || []))
      result.push({ kind: 'task', id: task.id, op: 'update', values: { anchors: task.anchors || [] } });
  }
  return result;
}
