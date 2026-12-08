import { language, t } from '../i18n.mjs';
import { isClosed } from './status.mjs';
import { laneValues } from './viewState.mjs';

// The changes the Tasks page sends for its tasks, as bodies of /api/task. An edit names the version of the task it
// was chosen on (expected_updated_at): when someone changed the task in between (an agent added a label, say), the
// server refuses the edit and the app says so, instead of the edit undoing that change unseen. The Undo of a change
// names the version that change made (its answer is the task), so a change made after it (an agent claimed the task
// it moved) is refused too, and the page says the task changed in the meantime.

const sameValue = (a, b) => JSON.stringify(a ?? null) === JSON.stringify(b ?? null);
const lower = (text) => String(text).toLocaleLowerCase(language);

// The values a change replaces, for its Undo: an absent field comes back as cleared.
export function previous(task, values) {
  return Object.fromEntries(Object.keys(values).map((key) => [key, task[key] ?? null]));
}

// An edit of task to values, for its version: the task's own, or after a move the version the move's answer gave.
export function editBody(task, values, version = task.updated_at) {
  const body = { action: 'edit', task_id: task.id, values };
  if (version) body.expected_updated_at = version;
  return body;
}

// An Undo step for the version its change made: the change's answer is the task, with its new version.
export function withVersion(step, answer) {
  return answer?.updated_at ? { ...step, expected_updated_at: answer.updated_at } : step;
}

// The Undo of a move of task to status (moved: the move's answer, or null when the task stayed in its place) that also
// gave it the values of a lane (edited: the answer of that edit, or null): the lane's values back first, for the
// version their edit made, then the task back to its status and before the task that followed it there (next, null
// at the end). After the values' Undo the move back names no version: requestAll gives it the version that Undo makes
// (chainVersion).
export function undoMove(task, { status, next = null, moved = null, lane = null, edited = null }) {
  const steps = [];
  if (lane && edited) steps.push(editBody(task, previous(task, lane), edited.updated_at));
  if (moved) {
    const back = { action: 'move', task_id: task.id };
    if (status !== task.status) back.status = task.status;
    if (next) back.before = next;
    steps.push(lane && edited ? back : withVersion(back, moved));
  }
  return steps;
}

// A change sent after another one in the same series (requestAll; before: the change before it, answer: that change's
// answer): a change of the same task that names no version of its own goes to the version that change made.
export function chainVersion(body, before, answer) {
  if (!body?.task_id || body.expected_updated_at || before?.task_id !== body.task_id || !answer?.updated_at) return body;
  return { ...body, expected_updated_at: answer.updated_at };
}

// What changes sent together did, from the answer of requestAll, {answers, refused}: the answers of the changes that
// went through, in order, and the refused one that stopped the rest ({index, error}) or null. bodies are the changes
// sent. words: whole(count) says that all went through, part(done, count) that a part did, and back(body, answer,
// index), when given, is the Undo step of one that went through. The answer is {text, undo} for the page's notice:
// after a refusal the text names the refused task, changed in the meantime (the server refused its version) or left
// as it is (the app shows the server's reason), and undo holds the steps for what went through. Null when the changes
// could not be sent at all.
export function bulkOutcome(outcome, bodies, { whole, part, back = null }) {
  if (!Array.isArray(outcome?.answers)) return null;
  const { answers, refused } = outcome;
  const undo = back ? answers.map((answer, index) => back(bodies[index], answer, index)).filter(Boolean) : [];
  if (!refused) return { text: whole(answers.length), undo };
  const id = bodies[refused.index]?.task_id ?? '';
  const why = refused.error?.status === 409
    ? t('{id} changed in the meantime.', { id })
    : t('{id} was left as it is.', { id });
  return { text: [part(answers.length, bodies.length), why].filter(Boolean).join(' '), undo };
}

// The edits of a change of several tasks: valuesOf(task) gives a task's new values (or null), and a task they leave
// as it is gets no edit. [{task, body, back}]: each body names its own task's version; back is the edit of the Undo,
// which takes the version from the edit's answer (withVersion).
export function plannedEdits(targets, valuesOf) {
  const edits = [];
  for (const task of targets) {
    const values = valuesOf(task);
    if (!values || !Object.keys(values).some((key) => !sameValue(task[key], values[key]))) continue;
    edits.push({ task, body: editBody(task, values), back: { action: 'edit', task_id: task.id, values: previous(task, values) } });
  }
  return edits;
}

export const hasLabel = (task, name) => (task.labels || []).some((label) => lower(label) === lower(name));

// The labels of a task after the labels menu. draft maps the lower-case name of each label the menu changed to
// true (ticked) or false (unticked); names are the project's labels in their own spelling. A label the menu did not
// change stays, in its place; a ticked one the task lacks comes last.
export function labelsAfter(task, draft, names) {
  const kept = (task.labels || []).filter((label) => draft.get(lower(label)) !== false);
  const added = names.filter((name) => draft.get(lower(name)) === true && !hasLabel(task, name));
  return { labels: [...kept, ...added] };
}

// What a card dropped on the board changes. from: the cell it was dragged from, {status, lane, next} (next: the card
// after it in that cell, or null); to: the cell it was dropped on, {status, lane, before} (before: the card it was
// dropped in front of, or null for the end; the board finds a place only in the manual order). group: the grouping
// of the lanes; manual: the order is the manual one (the rank); project: the project, whose completed iterations
// take no card (their lanes only group, laneValues).
//
// The answer is null when nothing changes, else {move, lane}: move is null or the move to send ({status, before} to
// another status, {before} within its own), lane null or the fields the lane gives (laneValues). In its own status a
// drop only places the task, and only the manual order shows places: in another order, or in Done and Canceled, it
// changes the lane at most, as a move would put the task last in its status. Dropped where it was (before its own
// next card of the cell) it stays.
export function dropPlan(task, from, to, { group, manual, project = null }) {
  const lane = laneValues(task, group, to.lane, project);
  const before = to.before ?? null;
  if (to.status !== task.status) return { move: { status: to.status, before }, lane };
  const placed = manual && !isClosed(to.status);
  const where = from.status === to.status && from.lane === to.lane && before === (from.next ?? null);
  if (!placed || where) return lane ? { move: null, lane } : null;
  return { move: { before }, lane };
}
