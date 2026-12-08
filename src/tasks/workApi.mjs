// The owner's work across projects for My tasks (src/tasks/MyTasksPage.jsx): GET /api/work (internal/server/server.go)
// answers {items: [{project: {id, name, key}, task}]}, the most urgent first, then the most recently changed. Tested in
// tests/workApi.test.mjs.
import { language, t } from '../i18n.mjs';

// The query of a tab, or null while it cannot be asked yet: open tasks unless showClosed, so neither list grows with
// every task ever closed. assigned: the tasks assigned to the owner (the server reads "me" as the owner). created: the
// tasks the owner created; the server reads created_by as a name, so it gets the name the server itself gives the
// owner (snapshot.me).
export function workQuery(tab, { me = '', showClosed = false } = {}) {
  const open = showClosed ? '' : '&open=1';
  if (tab === 'created') return me ? new URLSearchParams({ created_by: me }).toString() + open : null;
  return 'assignee=me' + open;
}

// The items of the list. A refusal throws the server's message, with the HTTP status.
export async function loadWork(query, fetcher = fetch) {
  const res = await fetcher('/api/work?' + query);
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw Object.assign(new Error(data.error || t('Connection error.')), { status: res.status });
  return Array.isArray(data.items) ? data.items : [];
}

// The items grouped by project, [{project, tasks}]: the projects by name, the tasks of each in the server's order.
export function groupWork(items) {
  const groups = new Map();
  for (const item of items || []) {
    const id = item.project?.id;
    if (!groups.has(id)) groups.set(id, { project: item.project, tasks: [] });
    groups.get(id).tasks.push(item.task);
  }
  return [...groups.values()].sort((a, b) => String(a.project?.name ?? '').localeCompare(String(b.project?.name ?? ''), language));
}
