// The pure parts of the Triage page (src/tasks/TriagePage.jsx): the order of the queue, which task is selected once
// one leaves it, which task the keys act on, where the focus goes after a decision, and how long a task has waited.
// Tested in tests/triage.test.mjs.
import { t, tn } from '../i18n.mjs';

// task_id -> the time of its last task_created, as the inbox counts the time a task in triage was filed
// (internal/inbox/inbox.go).
export function createdTimes(history) {
  const times = new Map();
  for (const e of history || []) {
    if (e.event === 'task_created' && e.task_id) times.set(e.task_id, e.time);
  }
  return times;
}

// When a task was filed: its task_created, else its updated_at (a task imported without its history).
export function filedAt(task, times) {
  return times.get(task.id) || task.updated_at || '';
}

const ms = (time) => {
  const at = Date.parse(time || '');
  return Number.isNaN(at) ? Infinity : at;
};
const byId = (a, b) => String(a.id).localeCompare(String(b.id), 'en', { numeric: true });

// The tasks waiting in triage, the oldest first; tasks filed at the same moment in the order of their IDs.
export function triageQueue(tasks, history, times = createdTimes(history)) {
  return (tasks || [])
    .filter((task) => task.status === 'triage')
    .map((task) => [ms(filedAt(task, times)), task])
    .sort(([a, x], [b, y]) => (a === b ? byId(x, y) : a < b ? -1 : 1))
    .map(([, task]) => task);
}

// The task to select in queue when id was selected in before (the queue as it was): id itself while it still waits,
// else the first task after it that still waits, else the nearest one before it, else the first of the queue; null
// for an empty queue. A decision taken here, or elsewhere and seen at the next poll, moves the selection the same way.
export function nextSelected(queue, before, id) {
  if (!queue?.length) return null;
  const waiting = new Set(queue.map((task) => task.id));
  if (id && waiting.has(id)) return id;
  const old = (before || []).map((task) => task.id);
  const at = id ? old.indexOf(id) : -1;
  if (at >= 0) {
    for (let i = at + 1; i < old.length; i++) if (waiting.has(old[i])) return old[i];
    for (let i = at - 1; i >= 0; i--) if (waiting.has(old[i])) return old[i];
  }
  return queue[0].id;
}

// The task the page's keys act on, as an ID: the focused row (focusedId), when its task waits in the queue, else the
// selected task; null when neither waits. The focus drives the selection: a row that gets the focus becomes the
// selected one, so Enter, 1, 2 and 3 never act on a task other than the one the focus is on.
export function keyTarget(queue, selectedId, focusedId) {
  const waiting = new Set((queue || []).map((task) => task.id));
  if (focusedId && waiting.has(focusedId)) return focusedId;
  return selectedId && waiting.has(selectedId) ? selectedId : null;
}

// Where the focus goes once the queue changed after a decision taken with a key (decided: that task's ID): to the
// row now selected ({row: id}) once the task has left the queue, or to the empty state ({empty: true}) when no task
// is left; null while the task still waits (the answer has not come yet) and without such a decision.
export function focusAfter(queue, decided, selectedId) {
  if (!decided || (queue || []).some((task) => task.id === decided)) return null;
  return selectedId ? { row: selectedId } : { empty: true };
}

// How long a task has waited, short: "just now", "45 min", "3 h", "10 days". '' for a time it cannot read.
export function ageText(time, now = Date.now()) {
  const at = Date.parse(time || '');
  if (Number.isNaN(at)) return '';
  const minutes = Math.floor(Math.max(0, now - at) / 60000);
  if (minutes < 1) return t('just now');
  if (minutes < 60) return t('{count} min', { count: minutes });
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return t('{count} h', { count: hours });
  return tn('{count} day', '{count} days', Math.floor(hours / 24));
}
