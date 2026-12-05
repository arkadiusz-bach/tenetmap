// Progress of the tasks pinned to a map element or to everything inside a group: done out of all,
// with the tasks under way and the blocked ones counted apart. Tested in tests/taskProgress.test.mjs.
import { t } from './i18n.mjs';

export function taskProgress(tasks) {
  const progress = { total: 0, done: 0, active: 0, blocked: 0, todo: 0 };
  for (const task of tasks || []) {
    progress.total += 1;
    if (task.status === 'done') progress.done += 1;
    else if (task.status === 'blocked') progress.blocked += 1;
    else if (task.status === 'in_progress' || task.status === 'review') progress.active += 1;
    else progress.todo += 1;
  }
  return progress;
}

// One line for a tooltip and for screen readers. The parts avoid plural forms because a count follows them.
export function progressText(progress) {
  if (!progress?.total) return '';
  const parts = [t('Tasks done: {done} of {total}', progress)];
  if (progress.active) parts.push(t('in progress: {count}', { count: progress.active }));
  if (progress.blocked) parts.push(t('blocked: {count}', { count: progress.blocked }));
  if (progress.todo) parts.push(t('to do: {count}', { count: progress.todo }));
  return parts.join(', ');
}
