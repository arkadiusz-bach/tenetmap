// The task options of a project, for the "Tasks" section of its settings (src/ProjectSettings.jsx): the key of its
// task IDs and the example of the next ID, as the server numbers tasks (store.TaskKey and store.NumberTask in
// internal/store/tasks.go), the three switches and the hours after which a task in progress without movement is
// marked. Tested in tests/projectOptions.test.mjs.
import { DEFAULT_STALE_HOURS, MAX_STALE_HOURS } from '../taskBoard.mjs';

// A project key: 1 to 7 capital letters or digits, a letter first (store.ProjectKey).
export const KEY_PATTERN = /^[A-Z][A-Z0-9]{0,6}$/;

export function validKey(key) {
  return typeof key === 'string' && KEY_PATTERN.test(key);
}

// The prefix of the IDs the app gives new tasks: the project's key, or the first three letters and digits of the
// project's ID in upper case (orders: ORD), or T when those are none or start with a digit.
export function taskKey(project) {
  const own = project?.board?.key;
  if (validKey(own)) return own;
  let key = '';
  for (const c of String(project?.id ?? '')) {
    if (key.length === 3) break;
    const upper = c >= 'a' && c <= 'z' ? c.toUpperCase() : c;
    if ((upper >= 'A' && upper <= 'Z') || (upper >= '0' && upper <= '9')) key += upper;
  }
  return !key || key[0] <= '9' ? 'T' : key;
}

const OLD_ID = /^T-(\d+)$/;
const oldNumber = (id) => {
  const match = OLD_ID.exec(typeof id === 'string' ? id : '');
  return match ? Number(match[1]) : 0;
};

// The ID the next new task gets with key (the project's own key when key is not a valid one): the board's counter
// (board.last_number) plus one, or without a counter one past the highest T-<n> in the tasks, the trash and the
// history; an ID that is taken (a task's, present, deleted or named by the history, or a map element's) is skipped.
export function nextTaskId(project, key) {
  const prefix = validKey(key) ? key : taskKey(project);
  const taken = new Set();
  for (const field of ['tasks', 'trash', 'nodes', 'edges']) {
    for (const item of project?.[field] || []) taken.add(item.id);
  }
  for (const e of project?.history || []) {
    if (typeof e.task_id === 'string') taken.add(e.task_id);
  }
  let number = project?.board?.last_number;
  if (!Number.isInteger(number)) {
    number = 0;
    for (const field of ['tasks', 'trash']) {
      for (const item of project?.[field] || []) number = Math.max(number, oldNumber(item.id));
    }
    for (const e of project?.history || []) number = Math.max(number, oldNumber(e.task_id));
  }
  for (;;) {
    number += 1;
    const id = prefix + '-' + number;
    if (!taken.has(id)) return id;
  }
}

// A threshold of work without movement as the form holds it: '' (the default, DEFAULT_STALE_HOURS) or a whole
// number of hours from 1 to MAX_STALE_HOURS, as the server checks it (store.ValidStaleHours).
export function validStaleHours(text) {
  const value = String(text ?? '').trim();
  if (value === '') return true;
  if (!/^\d+$/.test(value)) return false;
  const hours = Number(value);
  return hours >= 1 && hours <= MAX_STALE_HOURS;
}

// The options as the form shows them: {key ('' for none), free_tasks, triage, keep_iterations_open, stale_hours (''
// for the default, else the hours as text)}. The server keeps keep_iterations_open only when it is true: ended
// iterations close by themselves unless it is.
export function boardOptions(project) {
  const board = project?.board || {};
  const hours = board.stale_hours;
  return {
    key: typeof board.key === 'string' ? board.key : '',
    free_tasks: board.free_tasks === true,
    triage: board.triage === true,
    keep_iterations_open: board.keep_iterations_open === true,
    stale_hours: Number.isInteger(hours) && hours >= 1 && hours <= MAX_STALE_HOURS ? String(hours) : '',
  };
}

export { DEFAULT_STALE_HOURS, MAX_STALE_HOURS };

// The values of the request that saves the options (POST /api/project/meta, action options) from the form: the key
// trimmed, or null for the default, the three switches, and the hours of work without movement as a number, or null
// for the default (an empty field or one the form refuses, validStaleHours).
export function optionValues(form) {
  const key = String(form?.key ?? '').trim();
  const hours = String(form?.stale_hours ?? '').trim();
  return {
    key: key || null,
    free_tasks: form?.free_tasks === true,
    triage: form?.triage === true,
    keep_iterations_open: form?.keep_iterations_open === true,
    stale_hours: hours && validStaleHours(hours) ? Number(hours) : null,
  };
}
