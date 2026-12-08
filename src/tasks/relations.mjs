// The links between tasks, from the project's task list alone, as team.taskRelations (internal/team/tasks.go) gives
// them to agents: what a task waits for and what waits for it, the tasks related to it both ways, what it duplicates
// and what duplicates it; and the edits that relate two tasks or part them. For the Relations card of the task window
// (src/tasks/Relations.jsx). Tested in tests/relations.test.mjs.
import { t } from '../i18n.mjs';
import { isClosed } from './status.mjs';

// The most tasks one task names as related (store.MaxTaskRelated).
export const MAX_RELATED = 20;

const list = (value) => (Array.isArray(value) ? value : []);

// {blockedBy, blocks, related, duplicateOf, duplicatedBy}: each link is {id, task}, task null for an ID the list
// lacks (a task that is gone). blockedBy: the task's prerequisites (depends); blocks: the tasks whose prerequisites
// hold it; related: the tasks it names, then the tasks that name it, each once; duplicateOf: the task it was canceled
// as a duplicate of, or null; duplicatedBy: the tasks canceled as its duplicates.
export function relationsOf(task, tasks) {
  const all = tasks || [];
  const index = new Map(all.map((item) => [item.id, item]));
  const link = (id) => ({ id, task: index.get(id) || null });
  const blocks = [];
  const related = [];
  const duplicatedBy = [];
  const seen = new Set([task.id]);
  for (const id of list(task.related)) {
    if (!seen.has(id)) {
      seen.add(id);
      related.push(link(id));
    }
  }
  for (const other of all) {
    if (other.id === task.id) continue;
    if (list(other.depends).includes(task.id)) blocks.push(link(other.id));
    if (list(other.related).includes(task.id) && !seen.has(other.id)) {
      seen.add(other.id);
      related.push(link(other.id));
    }
    if (other.duplicate_of === task.id) duplicatedBy.push(link(other.id));
  }
  return {
    blockedBy: list(task.depends).map(link),
    blocks,
    related,
    duplicateOf: task.duplicate_of ? link(task.duplicate_of) : null,
    duplicatedBy,
  };
}

// Tasks in the order a picker offers them: open ones first, then the most recently changed, the same time in the
// given order. The times are ISO texts, which plain < and > order as times: no collator over thousands of tasks.
export function pickOrder(tasks) {
  return tasks
    .map((task, index) => [task, index, isClosed(task.status), String(task.updated_at || '')])
    .sort(([, i, closedA, timeA], [, j, closedB, timeB]) =>
      closedA - closedB || (timeA > timeB ? -1 : timeA < timeB ? 1 : i - j))
    .map(([task]) => task);
}

// The tasks that can become related to task: every other task not related to it yet, in pick order.
export function relatedCandidates(task, tasks) {
  const taken = new Set([task.id, ...relationsOf(task, tasks).related.map((link) => link.id)]);
  return pickOrder((tasks || []).filter((item) => !taken.has(item.id)));
}

// The edits ([{task_id, values}]) that make id related to task: none when task names it already. A task names at
// most MAX_RELATED others: one more throws the server's message.
export function relateEdits(task, id) {
  const current = list(task.related);
  if (current.includes(id)) return [];
  if (current.length >= MAX_RELATED) {
    throw new Error(t('A task relates to at most {count} other tasks.', { count: MAX_RELATED }));
  }
  return [{ task_id: task.id, values: { related: [...current, id] } }];
}

// The edits that part task and id: each of the two that names the other loses it.
export function unrelateEdits(task, id, tasks) {
  const edits = [];
  if (list(task.related).includes(id)) {
    edits.push({ task_id: task.id, values: { related: list(task.related).filter((other) => other !== id) } });
  }
  const other = (tasks || []).find((item) => item.id === id);
  if (other && list(other.related).includes(task.id)) {
    edits.push({ task_id: other.id, values: { related: list(other.related).filter((item) => item !== task.id) } });
  }
  return edits;
}
