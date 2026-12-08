// The pure parts of the inbox page (src/InboxPage.jsx). Tested in tests/inbox.test.mjs.
import { language } from './i18n.mjs';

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
