// The pure parts of one row of a task list (src/tasks/TaskRow.jsx). Tested in tests/taskRow.test.mjs.

// The due-day rule and the sub-task rule are the board's (src/taskBoard.mjs), so a card and a row never disagree:
// dueState(task, today) is 'overdue', 'today', 'soon' (within a week) or '' (no due day, or a closed task), and
// subtaskProgress(task, tasks) is {done, total} of the task's sub-tasks, canceled ones left out.
export { dueState, subtaskProgress } from '../taskBoard.mjs';

// What a row shows right of the title, in this order, when the task has it.
export const DEFAULT_SHOW = ['labels', 'cycle', 'milestone', 'estimate', 'subtasks', 'due', 'assignee'];

// The labels a row shows (at most max) and how many more the task has.
export function shownLabels(labels, max = 2) {
  const list = Array.isArray(labels) ? labels : [];
  return { shown: list.slice(0, max), more: Math.max(0, list.length - max) };
}
