import { language, t } from '../i18n.mjs';
import { PRIORITIES, PRIORITY_NAMES } from '../taskBoard.mjs';
import { STATUSES, moveAllowed, statusName } from '../tasks/status.mjs';
import { iterationChoices } from '../tasks/taskWindow.mjs';

// The commands of the command menu (src/shell/CommandShell.jsx) for the task it acts on. Pure; tested in
// tests/taskCommands.test.mjs. The menu offers only what the server takes (moveAllowed mirrors team.MoveTask), and a
// change goes out for the version of the task the menu read (expected_updated_at), so a task changed meanwhile is
// refused with the server's message instead of being overwritten.

// The pages whose rows and cards (data-task-id) the menu can act on: Tasks, Triage and My tasks.
export const TASK_PAGES = ['board', 'triage', 'my'];

// The task the menu acts on, read when it opens: the task of the open task window (windowTask, its ID), else the
// task of the row or card that has the focus (focused, the element) on a page of TASK_PAGES, else none. The answer
// is {id, fromRow} or null. Whether the current project has that task is taskCommands' to check. An ID can repeat
// in two projects, so a row inside an element that names its project (data-project-id) counts only when that is the
// current project (project, its ID). My tasks lists the tasks of every project (each group names its project), so
// there a row counts only when it names the current project: one that names none gives no task.
export function menuTarget({ windowTask = null, page, focused = null, project = null }) {
  if (windowTask) return { id: windowTask, fromRow: false };
  if (!TASK_PAGES.includes(page)) return null;
  const row = focused?.closest?.('[data-task-id]');
  const id = row?.dataset?.taskId;
  if (!id) return null;
  const named = row.closest?.('[data-project-id]')?.dataset?.projectId;
  const ours = page === 'my' ? Boolean(project) && named === project : named === undefined || named === project;
  return ours ? { id, fromRow: true } : null;
}

// The people a task can be assigned to: the members that are neither internal nor revoked, the viewer first, then
// the others by name.
function assignees(members, me) {
  const names = (members || []).filter((member) => !member.revoked && !member.internal).map((member) => member.name);
  return names.sort((a, b) => (b === me) - (a === me) || a.localeCompare(b, language));
}

// One row of a list of values: the current value is marked and cannot be chosen; the others run the change.
function choice(id, title, mark, current, run, hint) {
  if (current) return { id, title, section: '', mark, hint: t('Current'), disabled: true, remember: false };
  return { id, title, section: '', mark, ...(hint ? { hint } : {}), remember: false, run };
}

// For the task it acts on, the command menu changes the status, assignee, priority or iteration, copies the ID or
// link, opens it. project is the current project, whose iterations the menu offers.
export function taskCommands({ task, tasks = [], members = [], me = null, isOpen = false, link = '', actions, project = null }) {
  const live = task ? tasks.find((item) => item.id === task.id) : null;
  if (!live) return [];
  const { id } = live;
  const label = String(live.label || '').replace(/\s+/g, ' ').trim();
  const section = label ? id + ' · ' + label : id;
  const version = { expected_updated_at: live.updated_at };
  const move = (status) => () => actions.request({ action: 'move', task_id: id, status, ...version });
  const edit = (values) => () => actions.request({ action: 'edit', task_id: id, values, ...version });
  const owner = live.owner || '';
  const people = assignees(members, me);
  const command = (name, title, icon, extra) => ({ id: 'task-action:' + name, title, section, icon, lead: true, remember: false, ...extra });

  // Without a comment the menu cannot ask for changes to a result (To review → In progress), so feedback is empty.
  const statuses = () => STATUSES
    .filter((status) => status === live.status || moveAllowed(live, status, { tasks, feedback: '' }).ok)
    .map((status) => choice('status:' + status, statusName(status), { status }, status === live.status, move(status)));
  // A task in progress or in review keeps an assignee (the server refuses to clear it). An owner who is no longer
  // offered (revoked) still shows as the current value.
  const assign = () => {
    const names = people.includes(owner) || !owner ? people : [...people, owner];
    return [
      ...(['in_progress', 'review'].includes(live.status) ? [] : [choice('assign:', t('Unassigned'), { avatar: '' }, !owner, edit({ owner: null }))]),
      ...names.map((name) => choice('assign:' + name, name, { avatar: name }, name === owner, edit({ owner: name }), name === me ? t('You') : '')),
    ];
  };
  const priorities = () => ['', ...PRIORITIES].map((priority) =>
    choice('priority:' + priority, PRIORITY_NAMES[priority] || t('No priority'), { priority }, priority === (live.priority || ''),
      edit({ priority: priority || null })));
  // The iterations the task can be given (iterationChoices: a completed one only as the task's own), then none. The
  // current value has a hint of its own: the shared "Current" agrees in Polish with a masculine noun, and an
  // iteration called current is the one under way. The menu offers the list only when it holds a change.
  const cycle = live.cycle || null;
  const offered = iterationChoices(project, cycle);
  const iterations = () => [...offered, { value: null, label: t('No iteration'), checked: !cycle }].map((item) => ({
    ...choice('cycle:' + (item.value ?? ''), item.label, undefined, item.checked, edit({ cycle: item.value })),
    ...(item.checked ? { hint: t('Current value') } : {}),
  }));

  return [
    command('status', t('Change status…'), 'status', { crumbs: [id, t('Status')], keywords: [t('Status')], items: statuses }),
    command('assign', t('Assign to…'), 'assign', { crumbs: [id, t('Assignee')], keywords: [t('Assignee')], items: assign }),
    ...(me && people.includes(me) && owner !== me ? [command('assign-me', t('Assign to me'), 'assign-me', { run: edit({ owner: me }) })] : []),
    command('priority', t('Change priority…'), 'priority', { crumbs: [id, t('Priority')], keywords: [t('Priority')], items: priorities }),
    ...(cycle || offered.length
      ? [command('cycle', t('Move to iteration…'), 'cycles', { crumbs: [id, t('Iteration')], keywords: [t('Iteration')], items: iterations })]
      : []),
    command('copy-id', t('Copy task ID'), 'copy', { run: () => actions.copy(id, t('Copied the task ID {id}.', { id })) }),
    command('copy-link', t('Copy link to the task'), 'link', { run: () => actions.copy(link, t('Copied the link.')) }),
    ...(isOpen ? [] : [command('open', t('Open the task'), 'open-task', { run: () => actions.open(id) })]),
  ];
}
