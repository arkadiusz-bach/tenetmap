// The statuses of a task: their order, names and categories, and which moves between them the owner may make.
// One module for the whole interface, tested in tests/status.test.mjs. The server stays the authority: moveAllowed
// mirrors team.MoveTask (internal/team/tasks.go) so the interface can say no before it asks, and when the two ever
// disagree the server's message is what the person sees.
import { t } from '../i18n.mjs';

// Every status in the order of the work, the same as store.TaskStatusOrder. triage holds new tasks that wait for the
// owner's decision, backlog accepted tasks that are not planned yet; agents claim only from todo; done closes work a
// person accepted and canceled closes work that will not be done.
export const STATUSES = ['triage', 'backlog', 'todo', 'in_progress', 'blocked', 'review', 'done', 'canceled'];
// The statuses of planned work that is not finished.
export const ACTIVE = ['todo', 'in_progress', 'blocked', 'review'];

const NAMES = {
  triage: t('Triage'),
  backlog: t('Backlog'),
  todo: t('To do'),
  in_progress: t('In progress'),
  blocked: t('Blocked'),
  review: t('To review'),
  done: t('Done'),
  canceled: t('Canceled'),
};

const CATEGORIES = {
  triage: 'triage',
  backlog: 'backlog',
  todo: 'unstarted',
  in_progress: 'started',
  blocked: 'started',
  review: 'started',
  done: 'completed',
  canceled: 'canceled',
};

// The name a person reads; a status the app does not know keeps its own word.
export function statusName(status) {
  return NAMES[status] ?? String(status ?? '');
}

// triage, backlog, unstarted (todo), started (in_progress, blocked, review), completed (done) or canceled; null for a
// status the app does not know.
export function statusCategory(status) {
  return CATEGORIES[status] ?? null;
}

// Whether the task is closed: done, or canceled.
export function isClosed(status) {
  return status === 'done' || status === 'canceled';
}

// The prerequisites (depends) of a task that are not finished yet, as the server reads them (store.Prerequisites):
// a done or canceled task is finished, a task that is gone is not. byId maps the project's task IDs to the tasks.
export function unfinishedPrerequisites(task, byId) {
  return (task.depends || []).filter((id) => !isClosed(byId.get(id)?.status));
}

const allowed = (kind) => ({ ok: true, kind });
const refused = (reason) => ({ ok: false, reason });

// Whether the owner may move a task to a status, as team.MoveTask decides it, and what the move is:
// - move: a plain move, or a new place within the same status;
// - accept: To review → Done, accepting the result;
// - changes: To review → In progress, asking for changes, which needs feedback;
// - cancel: into Canceled, with an optional reason and an optional duplicate_of;
// - reopen: out of Done or Canceled.
// ctx.tasks are the project's tasks, for the prerequisites of a move to In progress (a prerequisite that is missing
// from them counts as unfinished, as on the server, so pass them all). ctx.feedback and ctx.duplicateOf, when given,
// are checked as the server checks them. The answer is {ok: true, kind} or {ok: false, reason}, the reason a
// translated sentence. Only the expected_updated_at check of the server has no mirror here.
export function moveAllowed(task, to, { tasks = [], feedback, duplicateOf } = {}) {
  const from = task.status;
  if (!STATUSES.includes(to)) return refused(t('Unknown task status.'));
  if (duplicateOf) {
    if (to !== 'canceled' || from === 'canceled') return refused(t('Only a task moved to Canceled is marked as a duplicate.'));
    if (duplicateOf === task.id) return refused(t('A task cannot be a duplicate of itself.'));
    if (!tasks.some((item) => item.id === duplicateOf)) {
      return refused(t('The task it duplicates does not exist: {id}.', { id: duplicateOf }));
    }
  }
  if (to === from) return allowed('move');
  if (from === 'review') {
    if (to === 'done') return allowed('accept');
    if (to !== 'in_progress') return refused(t('A result waits for review: accept it or ask for changes.'));
    if (feedback !== undefined && !String(feedback ?? '').trim()) return refused(t('Write what needs to change.'));
    return allowed('changes');
  }
  if (to === 'review') return refused(t('Only the assignee submits a result for review.'));
  if (to === 'done') return refused(t('A person closes a task by accepting its result in To review, or with a result of their own in the task window.'));
  if (to === 'canceled') {
    return from === 'done' ? refused(t('A task that is done cannot be canceled. Reopen it first.')) : allowed('cancel');
  }
  if (to === 'in_progress') {
    if (!task.owner) return refused(t('Assign the task to someone before it moves to In progress.'));
    const unfinished = unfinishedPrerequisites(task, new Map(tasks.map((item) => [item.id, item])));
    if (unfinished.length) return refused(t('Finish these tasks first: {tasks}.', { tasks: unfinished.join(', ') }));
  }
  return allowed(isClosed(from) ? 'reopen' : 'move');
}
