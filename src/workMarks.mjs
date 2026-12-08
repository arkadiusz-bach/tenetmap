// Work shown on the map: who works on an element and what waits for the owner there.
// The map shows one level at a time, so each item is pinned to the card or arrow that represents
// its element on that level. Tested in tests/workMarks.test.mjs.
import { isLocalReviewer, memberByName, waitsFor } from './team.mjs';
import { t } from './i18n.mjs';
import { isClosed } from './tasks/status.mjs';

// Marks in the order a card shows them. The labels avoid plural forms because a count follows them.
export const WORK_MARKS = {
  agent: t('Tasks in progress (agent)'),
  human: t('Tasks in progress (human)'),
  review: t('Results to accept'),
  blocked: t('Blocked tasks'),
  question: t('Questions for you'),
  draft: t('Drafts to review'),
};

export const WORK_LENSES = [
  ['waiting', t('Waiting for me')],
  ['mine', t('My work')],
  ['agents', t('Agents')],
];

const FIELDS = ['tasks', 'questions', 'drafts'];

function emptyWork() {
  return { tasks: new Map(), questions: new Map(), drafts: new Map(), agents: new Set() };
}

// Drafts that agents sent for review in this project. The owner's own drafts from the editor do not wait for anyone.
export function agentDrafts(proposals, projectId) {
  return (proposals || []).filter(
    (p) =>
      p.project_id === projectId && p.status === 'pending' && p.source !== 'ui' && !isLocalReviewer(p.author),
  );
}

/**
 * Work on one map level, by the element that shows it.
 * tasks: the level's tasks, whose anchors already point at elements visible on the level.
 * anchors: element id -> visible element on the level, for questions and drafts.
 * Finished tasks (done or canceled), answered questions and decided drafts leave no mark.
 */
export function workIndex({ tasks = [], questions = [], drafts = [], anchors = new Map(), members = [] } = {}) {
  const index = new Map();
  function add(id, field, item) {
    if (!id) return;
    if (!index.has(id)) index.set(id, emptyWork());
    const entry = index.get(id);
    entry[field].set(item.id, item);
    if (field === 'tasks' && memberByName(members, item.owner)?.kind === 'agent') entry.agents.add(item.id);
  }
  const taskPlaces = new Map();
  for (const task of tasks) {
    taskPlaces.set(task.id, task.anchors || []);
    if (!isClosed(task.status)) for (const id of new Set(task.anchors || [])) add(id, 'tasks', task);
  }
  for (const q of questions || []) {
    if (q.status !== 'open') continue;
    const place = q.element_id && anchors.get(q.element_id);
    for (const id of new Set(place ? [place] : taskPlaces.get(q.task_id) || [])) add(id, 'questions', q);
  }
  for (const draft of drafts || [])
    for (const id of new Set((draft.elements || []).map((key) => anchors.get(key)))) add(id, 'drafts', draft);
  return index;
}

// A collapsed group shows the work of everything inside it. Items are counted once, by ID,
// so a task pinned to two children of the group counts as one.
export function mergeWork(into, entry) {
  if (!entry) return into;
  const target = into || emptyWork();
  for (const field of FIELDS) for (const [id, item] of entry[field]) target[field].set(id, item);
  for (const id of entry.agents) target.agents.add(id);
  return target;
}

export function workMarks(entry) {
  if (!entry) return [];
  const count = { agent: 0, human: 0, review: 0, blocked: 0, question: entry.questions.size, draft: entry.drafts.size };
  for (const task of entry.tasks.values()) {
    if (task.status === 'in_progress') count[entry.agents.has(task.id) ? 'agent' : 'human'] += 1;
    else if (task.status === 'review') count.review += 1;
    else if (task.status === 'blocked') count.blocked += 1;
  }
  return Object.keys(WORK_MARKS)
    .filter((key) => count[key])
    .map((key) => ({ key, count: count[key], label: WORK_MARKS[key] }));
}

// Work under way right now. Its cards and arrows pulse on the map, so they are easy to find.
export function inProgress(entry) {
  if (!entry) return false;
  for (const task of entry.tasks.values()) if (task.status === 'in_progress') return true;
  return false;
}

export function workText(entry) {
  return workMarks(entry)
    .map((mark) => mark.label + ': ' + mark.count)
    .join(', ');
}

/**
 * Elements a work filter highlights on the level, and how many distinct items it found.
 * waiting: results the owner accepts, questions and agents' drafts; mine: the owner's tasks;
 * agents: tasks of agent connections.
 */
export function workLens(index, lens, { me } = {}) {
  const ids = new Set(),
    items = new Set();
  for (const [id, entry] of index || []) {
    const found = [];
    for (const task of entry.tasks.values())
      if (
        (lens === 'waiting' && waitsFor(task, me)) ||
        (lens === 'mine' && task.owner === me) ||
        (lens === 'agents' && entry.agents.has(task.id))
      )
        found.push('task:' + task.id);
    if (lens === 'waiting') {
      for (const key of entry.questions.keys()) found.push('question:' + key);
      for (const key of entry.drafts.keys()) found.push('draft:' + key);
    }
    if (!found.length) continue;
    ids.add(id);
    for (const key of found) items.add(key);
  }
  return { ids, count: items.size };
}

// Where to put the marks of an arrow without a label: halfway along its route.
export function midpoint(points) {
  if (!points?.length) return null;
  const lengths = points.slice(1).map((p, i) => Math.hypot(p.x - points[i].x, p.y - points[i].y));
  let rest = lengths.reduce((sum, length) => sum + length, 0) / 2;
  for (let i = 0; i < lengths.length; i++) {
    if (rest <= lengths[i] && lengths[i] > 0) {
      const a = points[i],
        b = points[i + 1],
        share = rest / lengths[i];
      return { x: a.x + (b.x - a.x) * share, y: a.y + (b.y - a.y) * share };
    }
    rest -= lengths[i];
  }
  return { ...points[0] };
}
