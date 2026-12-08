// Task dependencies as a graph: prerequisites on the left, the tasks that need them to the right.
// Tested in tests/taskGraph.test.mjs.
import { t } from './i18n.mjs';
import { isClosed, unfinishedPrerequisites } from './tasks/status.mjs';

// The state of a task in the graph, by name: a task to do is ready or waiting, every other status is its own.
export const GRAPH_STATES = {
  triage: t('Triage'),
  backlog: t('Backlog'),
  ready: t('Ready to claim'),
  waiting: t('Waits for other tasks'),
  in_progress: t('In progress'),
  review: t('To review'),
  blocked: t('Blocked'),
  done: t('Done'),
  canceled: t('Canceled'),
};

// A task to do is ready once every prerequisite is finished; otherwise it waits for them.
export function taskState(task, byId) {
  if (task.status !== 'todo') return task.status;
  return unfinished(task, byId).length ? 'waiting' : 'ready';
}

// The prerequisites not finished yet, as the server reads them: a done or a canceled task is finished, since work
// that will not be done holds nothing up; a task that is gone is not.
export function unfinished(task, byId) {
  return unfinishedPrerequisites(task, byId);
}

// The selected task, everything it depends on, and everything that depends on it. Traversals in both directions
// follow the chain without adding other branches of a prerequisite or of a task farther downstream.
export function dependencyChain(tasks, id) {
  const prerequisites = new Map(tasks.map((task) => [task.id, task.depends || []]));
  if (!prerequisites.has(id)) return [];
  const dependents = new Map();
  for (const [taskId, requiredIds] of prerequisites) {
    for (const requiredId of requiredIds) {
      if (!dependents.has(requiredId)) dependents.set(requiredId, []);
      dependents.get(requiredId).push(taskId);
    }
  }
  function collect(links) {
    const seen = new Set([id]);
    const queue = [id];
    for (const key of queue) {
      for (const next of links.get(key) || []) {
        if (seen.has(next)) continue;
        seen.add(next);
        queue.push(next);
      }
    }
    return seen;
  }
  const before = collect(prerequisites);
  const after = collect(dependents);
  return tasks.filter((task) => before.has(task.id) || after.has(task.id));
}

/**
 * Columns by the longest chain of prerequisites, rows ordered to keep arrows short.
 * tasks: the tasks to draw; all: every task of the project, for the state of prerequisites outside the view.
 * A cycle cannot be created over MCP, but data from elsewhere could hold one: it is reported, not drawn.
 */
export function layoutTasks(tasks, all = tasks, { width = 232, height = 66, gapX = 64, gapY = 18 } = {}) {
  const byId = new Map(all.map((t) => [t.id, t]));
  const shown = new Map(tasks.map((t) => [t.id, t]));
  const level = new Map();
  const visiting = new Set();
  let cycle = null;
  function depth(id, path) {
    if (level.has(id)) return level.get(id);
    if (visiting.has(id)) {
      cycle ??= [...path.slice(path.indexOf(id)), id];
      return 0;
    }
    visiting.add(id);
    let value = 0;
    for (const key of shown.get(id).depends || [])
      if (shown.has(key)) value = Math.max(value, depth(key, [...path, id]) + 1);
    visiting.delete(id);
    level.set(id, value);
    return value;
  }
  for (const id of shown.keys()) depth(id, []);

  const columns = [];
  for (const [id, value] of level) (columns[value] ??= []).push(shown.get(id));
  const row = new Map();
  // A cycle can leave a column empty.
  for (const column of columns.filter(Boolean)) {
    const place = (t) => {
      const rows = (t.depends || []).filter((key) => row.has(key)).map((key) => row.get(key));
      return rows.length ? rows.reduce((a, b) => a + b, 0) / rows.length : -1;
    };
    column.sort((a, b) => place(a) - place(b) || a.label.localeCompare(b.label, 'pl'));
    column.forEach((t, i) => row.set(t.id, i));
  }

  const boxes = tasks.map((t) => ({
    task: t,
    state: taskState(t, byId),
    waitingOn: unfinished(t, byId),
    x: level.get(t.id) * (width + gapX),
    y: row.get(t.id) * (height + gapY),
    width,
    height,
  }));
  const edges = [];
  for (const t of tasks)
    for (const key of t.depends || [])
      if (shown.has(key) && key !== t.id) edges.push({ from: key, to: t.id, met: isClosed(byId.get(key)?.status) });
  const rows = Math.max(0, ...columns.map((column) => column?.length ?? 0));
  return {
    boxes,
    edges,
    width: columns.length ? columns.length * (width + gapX) - gapX : 0,
    height: rows ? rows * (height + gapY) - gapY : 0,
    gapX,
    gapY,
    cycle,
  };
}

// An arrow from the right side of a prerequisite to the left side of the task that needs it.
// Between neighbouring columns it is a curve. A longer arrow runs along the gap above or below the
// task's row, so it never passes behind the tasks in the columns between.
export function edgePoints(from, to, { gapX = 64, gapY = 18 } = {}) {
  const x1 = from.x + from.width,
    y1 = from.y + from.height / 2,
    x2 = to.x,
    y2 = to.y + to.height / 2;
  if (x2 - x1 <= gapX + 1) return null;
  const lane = to.y > 0 ? to.y - gapY / 2 : to.y + to.height + gapY / 2;
  return [
    { x: x1, y: y1 },
    { x: x1 + gapX / 2, y: y1 },
    { x: x1 + gapX / 2, y: lane },
    { x: x2 - gapX / 2, y: lane },
    { x: x2 - gapX / 2, y: y2 },
    { x: x2, y: y2 },
  ];
}

export function edgePath(from, to, gaps) {
  const points = edgePoints(from, to, gaps);
  if (points) return rounded(points);
  const x1 = from.x + from.width,
    y1 = from.y + from.height / 2,
    x2 = to.x,
    y2 = to.y + to.height / 2;
  const bend = Math.max(24, (x2 - x1) / 2);
  return `M${x1} ${y1} C${x1 + bend} ${y1} ${x2 - bend} ${y2} ${x2} ${y2}`;
}

function towards(from, to, distance) {
  const length = Math.hypot(to.x - from.x, to.y - from.y) || 1;
  return { x: from.x + ((to.x - from.x) * distance) / length, y: from.y + ((to.y - from.y) * distance) / length };
}

function rounded(points, radius = 6) {
  let d = `M${points[0].x} ${points[0].y}`;
  for (let i = 1; i < points.length - 1; i++) {
    const [a, b, c] = [points[i - 1], points[i], points[i + 1]];
    const p = towards(b, a, Math.min(radius, Math.hypot(b.x - a.x, b.y - a.y) / 2));
    const q = towards(b, c, Math.min(radius, Math.hypot(c.x - b.x, c.y - b.y) / 2));
    d += ` L${p.x} ${p.y} Q${b.x} ${b.y} ${q.x} ${q.y}`;
  }
  const last = points.at(-1);
  return d + ` L${last.x} ${last.y}`;
}
