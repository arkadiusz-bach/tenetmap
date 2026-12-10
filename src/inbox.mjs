// The pure parts of the inbox page (src/InboxPage.jsx). Tested in tests/inbox.test.mjs.
import { language, t } from './i18n.mjs';

// The key of a row. Items of two projects share task IDs (every older project numbers its tasks T-n, and two projects
// can derive the same key), so the project is part of it.
export function inboxRowKey(item) {
  return item.project_id + ':' + item.kind + ':' + item.id;
}

// The move a decision on a new task in Triage sends (Accept to To do, Decline to Canceled), under the version the row
// shows: a row one poll out of date cannot undo a decision taken elsewhere, as the server refuses it.
export function triageMove(item, status, extra = {}) {
  return { action: 'move', task_id: item.task_id, status, expected_updated_at: item.updated_at, ...extra };
}

// When an item came, in the app's language (lang), as the trash of the Tasks page shows its dates.
export function inboxTime(at, lang = language) {
  return at ? new Date(at).toLocaleString(lang, { dateStyle: 'short', timeStyle: 'short' }) : '';
}

// Whether a draft of the inbox is a task's logic, which is decided in the task's window: the item opens the task.
export const draftOfTask = (item) => Boolean(item?.kind === 'draft' && item.in_task && item.task_id);

// What a draft in the inbox is called: by what it changes (logic from the code, assumptions, elements of the System),
// a draft of several kinds or of none named just a draft to decide.
export function draftKindText(item) {
  const kinds = item?.draft_kinds || [];
  if (kinds.length !== 1) return t('Draft to decide');
  return { logic: t('Logic draft to decide'), assumptions: t('Assumptions draft to decide'),
    elements: t('System elements draft to decide') }[kinds[0]] || t('Draft to decide');
}
