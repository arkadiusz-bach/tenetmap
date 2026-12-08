// The pure parts of the task window's status and properties (src/TaskPanel.jsx): which statuses the status menu
// offers, the choices of the estimate, iteration and milestone menus (the iterations for the menus of the Tasks page
// and the command menu too), where Reopen takes a task, who canceled it and why, what Escape does in an inline editor,
// and what the Edit form and the inline editors send under which version. Tested in tests/taskWindow.test.mjs.
import { t } from '../i18n.mjs';
import { cycleTitle } from './fields.mjs';
import { STATUSES, isClosed, moveAllowed } from './status.mjs';

// The estimate menu is the Tasks page's too (src/tasks/fields.mjs).
export { estimateChoices } from './fields.mjs';

// The statuses the owner may move the task to, as moveAllowed (the mirror of team.MoveTask) decides it: [{status,
// kind, current}] in the order of the work, kind the kind of the move (move, accept, changes, cancel or reopen) and
// current the task's own status. tasks are the project's tasks, for the prerequisites of a move to In progress.
export function statusChoices(task, tasks) {
  return STATUSES.map((status) => [status, moveAllowed(task, status, { tasks })])
    .filter(([, answer]) => answer.ok)
    .map(([status, answer]) => ({ status, kind: answer.kind, current: status === task.status }));
}

// The iterations tasks can be given, for tasks whose iteration is value: the project's iterations by number, each
// checked when it is the value, but a completed one (the server's close left its record, closed, on it) only when it
// is the value, checked and disabled: a task keeps a completed iteration, and none can be given one. A value the
// project no longer has comes last, checked, as "(deleted)". value is an iteration's ID, null for none, and undefined
// for tasks whose iterations differ: then no choice is checked. The iteration menus of the task window, of the Tasks
// page and of the command menu (src/shell/taskCommands.mjs) offer these. [{id, value, label, checked, disabled?}]
export function iterationChoices(project, value) {
  const items = [...(project?.cycles || [])].sort((a, b) => (a.number ?? 0) - (b.number ?? 0));
  const choices = items
    .filter((item) => !item.closed || item.id === value)
    .map((item) => ({
      id: item.id,
      value: item.id,
      label: cycleTitle(item),
      checked: item.id === value,
      ...(item.closed ? { disabled: true } : {}),
    }));
  if (value && !items.some((item) => item.id === value)) choices.push({ id: value, value, label: t('(deleted)'), checked: true });
  return choices;
}

// The iteration menu (field 'cycle': iterationChoices) or the milestone menu ('milestone'): none first, then the
// project's; a value the project no longer has stays checked, as "(deleted)".
export function planChoices(project, field, value) {
  if (field === 'cycle') {
    return [{ id: 'none', value: null, label: t('No iteration'), checked: !value }, ...iterationChoices(project, value || null)];
  }
  const items = project?.milestones || [];
  const choices = [{ id: 'none', value: null, label: t('No milestone'), checked: !value }];
  for (const item of items) choices.push({ id: item.id, value: item.id, label: item.name || item.id, checked: item.id === value });
  if (value && !items.some((item) => item.id === value)) choices.push({ id: value, value, label: t('(deleted)'), checked: true });
  return choices;
}

// The last event of a kind about a task, read from the end of the history.
function lastEvent(history, taskId, event) {
  const all = history || [];
  for (let i = all.length - 1; i >= 0; i--) {
    if (all[i].event === event && all[i].task_id === taskId) return all[i];
  }
  return null;
}

// Where Reopen takes a closed task: a canceled one back to the status it had before the cancel when it may go there,
// else To do; a done one to To do. null for an open task.
export function reopenTarget(task, history, tasks) {
  if (!isClosed(task.status)) return null;
  if (task.status === 'canceled') {
    const before = lastEvent(history, task.id, 'task_canceled')?.before;
    if (before && !isClosed(before) && moveAllowed(task, before, { tasks }).ok) return before;
  }
  return 'todo';
}

// What Escape does in an inline editor (src/tasks/InlineEditor.jsx), from the editor's state and the press:
// - 'ignore': another part of the editor used the press (it prevented the default). ProseMirror, the text of the
//   description, the criterion and a comment (fromText), prevents the default of every Escape and uses none, so its
//   press is still the editor's;
// - 'stay': the question about unsaved text is open (asking): back to editing;
// - 'ask': typed text that is not saved (dirty) would be lost: ask first;
// - 'close': close the editor; the window around it stays, and a second Escape closes it.
export function escapeStep({ asking = false, dirty = false, prevented = false, fromText = false } = {}) {
  if (prevented && !fromText) return 'ignore';
  if (asking) return 'stay';
  return dirty ? 'ask' : 'close';
}

// The fields of the window's Edit form, as the task holds them.
export function editValues(task) {
  return {
    label: task.label || '',
    description: task.description || '',
    criteria: task.criteria || '',
    owner: task.owner || null,
    reviewer: task.reviewer || null,
    priority: task.priority || null,
    labels: task.labels || [],
    anchors: task.anchors || [],
    depends: task.depends || [],
    checklist: task.checklist || [],
    start: task.start || null,
    due: task.due || null,
    parent: task.parent || null,
  };
}

// The fields a form holds otherwise than the snapshot of the task it opened from (lists by their content). Only these
// are sent: a field an agent changed meanwhile is not in them, so it is not sent back with its old value.
export function formChanges(snapshot, form) {
  return Object.fromEntries(
    Object.entries(form).filter(([key, value]) => JSON.stringify(value) !== JSON.stringify(snapshot[key])),
  );
}

// The version an editor of the window saves under: the one it opened at (opened), so a change made while the person
// typed is refused by the server ("Someone changed this task in the meantime…", shown by the window) instead of being
// overwritten. A refusal sets opened to null and keeps what the person typed: their next save is the answer to that
// message and goes over the newest version (live).
export function savedVersion(opened, live) {
  return opened ?? live;
}

// What the Edit form's Save sends: the changes against the snapshot (base.values), under the snapshot's version
// (base.version), or the newest one after a refusal.
export function editRequest(base, form, liveVersion) {
  return { values: formChanges(base.values, form), expected_updated_at: savedVersion(base.version, liveVersion) };
}

// Whether the Edit form can save: a title, and a place on the map unless the project takes tasks without one
// (board.free_tasks, as the server's checkAnchors reads it).
export function editValid(form, board) {
  return Boolean(String(form.label ?? '').trim()) && (board?.free_tasks === true || (form.anchors?.length ?? 0) > 0);
}

// {by, at, reason, duplicateOf} of a canceled task ('' for what is not known), or null for a task that is not
// canceled. The task keeps who and when and the duplicate; the reason is in its last task_canceled event.
export function cancelInfo(task, history) {
  if (task.status !== 'canceled') return null;
  return {
    by: task.canceled_by || '',
    at: task.canceled_at || '',
    reason: lastEvent(history, task.id, 'task_canceled')?.reason || '',
    duplicateOf: task.duplicate_of || '',
  };
}
