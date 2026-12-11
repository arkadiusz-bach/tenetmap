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

// The kinds an entry stands for (TEN-72): one entry of a task holds the rest of what waits in it (also), so the
// filters of the page find it under each of them.
export function inboxKinds(item) {
  return [...new Set([item.kind, ...(item.also || []).map((x) => x.kind)])];
}

// What else waits in the task of an entry, counted by kind: [{kind, count}], in the order of the filters.
export function alsoCounts(item) {
  const order = ['result', 'conflict', 'triage', 'task_change', 'question', 'draft'];
  const n = {};
  for (const x of item.also || []) n[x.kind] = (n[x.kind] || 0) + 1;
  return order.filter((k) => n[k]).map((kind) => ({ kind, count: n[kind] }));
}

// What an entry of a task's timeline (GET /api/inbox/task) was, in words.
export function timelineName(e) {
  if (e.event === 'draft') {
    const what = e.kind === 'logic' ? t('Logic from the code') : t('Draft of the plan');
    const state = { pending: t('waits for a decision'), changes_requested: t('changes requested'), approved: t('approved'),
      rejected: t('rejected') }[e.status] || e.status || '';
    return state ? what + ' · ' + state : what;
  }
  if (e.event === 'task_comment') {
    return { decision: t('Decision'), finding: t('Finding'), summary: t('Summary'), progress: t('Comment') }[e.kind] || t('Comment');
  }
  return {
    task_created: t('Task filed'), task_edited: t('Task edited'), task_moved: t('Status changed'),
    task_result: t('Result recorded'), task_accepted: t('Result accepted'), task_changes_requested: t('Changes requested'),
    task_canceled: t('Task canceled'), task_change_proposed: t('Change of the task proposed'),
    task_change_accepted: t('Change of the task accepted'), task_change_rejected: t('Change of the task rejected'),
    question_asked: t('Question asked'), question_answered: t('Question answered'), question_dismissed: t('Question dismissed'),
    task_agent_review: t('Reviewed by an agent'), task_updated: t('Task updated'), task_reopened: t('Task reopened'),
    task_checked: t('Item of the checklist checked'), task_restored: t('Task restored'),
  }[e.event] || String(e.event || '').replace(/_/g, ' ');
}

// How long a heading made from the reason of a draft without a title may be.
const HEADING_MAX = 90;

// The heading of a draft (TEN-125): its short title, or for a draft without one the first sentence of its reason, cut
// to HEADING_MAX characters, so the whole reason is not the title of the row or of the page.
export function draftHeading(draft) {
  const title = String(draft?.title || '').trim();
  if (title) return title;
  const reason = String(draft?.reason ?? draft?.label ?? '').replace(/\s+/g, ' ').trim();
  const sentence = /^(.+?[.!?])(\s|$)/.exec(reason)?.[1] || reason;
  return sentence.length > HEADING_MAX ? sentence.slice(0, HEADING_MAX - 1).trimEnd() + '…' : sentence;
}

// Whether the reason of a draft says more than its heading, so it is shown whole under it.
export function reasonBeyondHeading(draft) {
  const reason = String(draft?.reason ?? draft?.label ?? '').replace(/\s+/g, ' ').trim();
  return Boolean(reason) && reason !== draftHeading(draft);
}

// The names of what a draft changes, from the inbox (subjects: up to three names and "+N"), as one line.
export function subjectsText(subjects) {
  return (subjects || []).join(', ');
}

// Whether a draft was read on an older revision of the map than the one it would change now.
export const staleBase = (draft, revision = draft?.revision) =>
  Number.isInteger(draft?.base_revision) && Number.isInteger(revision) && draft.base_revision < revision;

// The address of one entry of the inbox (TEN-125): the inbox page with the entry to show.
export function inboxItemHref(item, search = '') {
  const q = new URLSearchParams(search);
  for (const k of [...q.keys()]) if (k !== 'project') q.delete(k);
  q.set('project', item.project_id);
  q.set('page', 'inbox');
  q.set('item', inboxRowKey(item));
  return '?' + q.toString();
}
