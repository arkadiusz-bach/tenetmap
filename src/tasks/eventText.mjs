// The history of tasks as people read it: the name of every field an edit changes, its old and new value, the status
// an event leads to, the detail of an event and the one line of the project's History page. One module for the
// activity of the task window (src/TaskTimeline.jsx) and the History page (src/app.jsx), so the two never disagree.
// Tested in tests/eventText.test.mjs.
import { language, t, tn, translator } from '../i18n.mjs';

// Texts the server sends as templates: its catalog holds them, so they are translated as they come (no literal here).
const { t: translateSent } = translator(language);
import { PRIORITY_NAMES } from '../taskBoard.mjs';
import { anchorAddress } from '../system.mjs';
import { REVIEW_STAGES, TASK_EVENTS, VERDICTS, elementName } from '../team.mjs';
import { cycleTitle } from './fields.mjs';
import { statusName } from './status.mjs';

// Every field of team.TaskEditFields (internal/team/tasks.go), as a person names it in a sentence.
export const FIELD_NAMES = {
  label: t('title'),
  description: t('description'),
  criteria: t('acceptance criterion'),
  owner: t('assignee'),
  reviewer: t('reviewer'),
  anchors: t('elements of the System'),
  depends: t('prerequisites'),
  priority: t('priority'),
  labels: t('labels'),
  checklist: t('checklist'),
  start: t('start'),
  due: t('due date'),
  pulls: t('pull requests'),
  parent: t('parent task'),
  estimate: t('estimate'),
  related: t('related tasks'),
  cycle: t('iteration'),
  milestone: t('milestone'),
  code_ref: t('code branch'),
  no_code: t('no change in a repository'),
};

// The events of the project that are not about a task or a question.
const OTHER_EVENTS = { approved: t('Draft approved') };

// The status an event leads to when it does not say so itself (after): the server writes these events for these moves.
const IMPLIED = {
  task_claimed: 'in_progress',
  task_result: 'review',
  task_accepted: 'done',
  task_changes_requested: 'in_progress',
  task_canceled: 'canceled',
};

const EMPTY = '—';
const isEmpty = (value) => value === null || value === undefined || value === '' || (Array.isArray(value) && !value.length);
const list = (value) => (Array.isArray(value) ? value : [value]);

// The name of an event: a task's or a question's from TASK_EVENTS, else the event's own word.
export function eventName(e) {
  if (e?.event === 'task_accepted' && e.closed_by_owner) return t('Closed with a result');
  return TASK_EVENTS[e?.event] || OTHER_EVENTS[e?.event] || String(e?.event ?? '');
}

// The status the task is in after the event, or '' when the event moved nothing. task_created names one only when
// it carries one: the server writes none. A comment, a deletion and a restore carry the status the task had, which
// is no move.
export function statusAfter(e) {
  if (!e) return '';
  if (e.after) return e.after;
  if (e.event === 'task_created') return e.status || '';
  return IMPLIED[e.event] || '';
}

// {before, after} of a move ('' before when the event does not say), or null: no move, or a new place in a column.
export function statusChange(e) {
  const after = statusAfter(e);
  if (!after || e.before === after) return null;
  return { before: e.before || '', after };
}

// "To do → In progress", "→ Triage", or ''.
export function statusChangeText(e) {
  const change = statusChange(e);
  if (!change) return '';
  return (change.before ? statusName(change.before) + ' ' : '') + '→ ' + statusName(change.after);
}

// The contexts already built, by project document: a page that names a line per event asks for the same one again.
const contexts = new WeakMap();

// What the texts need of the project, by ID: its cycles, milestones, tasks (the trash too, for deleted ones) and the
// names of its map elements; without it a cycle or a milestone shows its ID. It is built once per project document
// (a new document from the next poll gets its own).
export function eventContext(project) {
  const known = project && typeof project === 'object' ? contexts.get(project) : null;
  if (known) return known;
  const byId = (items) => new Map((items || []).map((item) => [item.id, item]));
  const nodes = byId(project?.nodes);
  const labelOf = (id) => nodes.get(id)?.label || id;
  const elements = new Map();
  for (const element of [...(project?.nodes || []), ...(project?.edges || [])]) {
    elements.set(element.id, elementName(element, labelOf));
  }
  const ctx = {
    cycles: byId(project?.cycles),
    milestones: byId(project?.milestones),
    tasks: byId([...(project?.trash || []), ...(project?.tasks || [])]),
    elements,
  };
  if (project && typeof project === 'object') contexts.set(project, ctx);
  return ctx;
}

// An old or a new value of a field, as the history shows it: a cycle by its number and name, a milestone by its
// name, related tasks, prerequisites and the parent by their IDs, map elements by their names, the estimate in
// points; a cycle or a milestone the project no longer has is "(deleted)". Empty values are a dash.
export function fieldValue(field, value, ctx) {
  if (isEmpty(value)) return EMPTY;
  if (field === 'priority') return PRIORITY_NAMES[value] || String(value);
  if (field === 'estimate') return typeof value === 'number' ? tn('{count} point', '{count} points', value) : String(value);
  if (field === 'cycle' || field === 'milestone') {
    if (!ctx) return String(value);
    const item = (field === 'cycle' ? ctx.cycles : ctx.milestones).get(value);
    if (!item) return t('(deleted)');
    return field === 'cycle' ? cycleTitle(item) : item.name || String(value);
  }
  if (field === 'anchors') return list(value).map((id) => ctx?.elements.get(anchorAddress(id)) || id).join(', ');
  if (field === 'code_ref') {
    return list(value).map((r) => [r?.repo, r?.branch, r?.commit && String(r.commit).slice(0, 7)].filter(Boolean).join(' · ')).join(', ');
  }
  if (field === 'no_code') return value === true ? t('yes') : t('no');
  return Array.isArray(value) ? value.join(', ') : String(value);
}

// The fields of an edit, each with its old and new value when the server kept them (the short fields).
export function editText(e, ctx) {
  return (e.fields || [])
    .map((field) => {
      const name = FIELD_NAMES[field] || field;
      const change = e.before_after?.[field];
      return change ? name + ': ' + fieldValue(field, change[0], ctx) + ' → ' + fieldValue(field, change[1], ctx) : name;
    })
    .join('; ');
}

// The edit of the close of an iteration (carried_from: the completed iteration), which moved an unfinished task on:
// "carried over from Iteration 2 to Iteration 3", or "left without an iteration when Iteration 2 was completed" (never
// "to the backlog": Backlog is a status, which the close does not change). When the server completed the iteration
// (closed.auto) the edit names the owner, so the text says it was automatic: "carried over automatically from …",
// "… was completed automatically". '' when an iteration is not one the project has (deleted since) or without the
// context: the edit then reads as any other.
function carriedText(e, ctx) {
  const change = e.before_after?.cycle;
  if (!e.carried_from || !ctx || !Array.isArray(change)) return '';
  const from = ctx.cycles.get(e.carried_from);
  if (from?.number == null) return '';
  const auto = from.closed?.auto === true;
  if (change[1] === null || change[1] === undefined || change[1] === '') {
    return auto
      ? t('left without an iteration when Iteration {number} was completed automatically', { number: from.number })
      : t('left without an iteration when Iteration {number} was completed', { number: from.number });
  }
  const to = ctx.cycles.get(change[1]);
  if (to?.number == null) return '';
  const params = { from: from.number, to: to.number };
  return auto
    ? t('carried over automatically from Iteration {from} to Iteration {to}', params)
    : t('carried over from Iteration {from} to Iteration {to}', params);
}

const itemText = (item) => (typeof item === 'string' ? item : item?.text || '');

// The first line of a text, at most max characters.
function excerpt(text, max = 80) {
  const line = String(text ?? '').split('\n').map((part) => part.trim()).find(Boolean) || '';
  const flat = line.replace(/\s+/g, ' ');
  return flat.length > max ? flat.slice(0, max - 1).trimEnd() + '…' : flat;
}

// What the activity of the task window shows under an event: the text of a comment, a result or feedback, the
// changed fields of an edit, what a canceled task duplicates and why. Markdown unless plain (the one-line events of
// the activity show plain text).
/** A text the server wrote on its own (TEN-103), in the reader's language: its English template and parameters. */
export function serverText(e) {
  return translateSent(e.i18n.text, e.i18n.params || {});
}

export function eventDetail(e, ctx, { plain = false } = {}) {
  if (e.i18n?.text && !e.edited_at) return serverText(e);
  switch (e.event) {
    case 'task_checked':
      return (e.done ? '☑ ' : '☐ ') + (e.text || '');
    case 'task_checklist_added':
      return (e.items || []).map((item) => '+ ' + itemText(item)).join('\n');
    case 'task_agent_review': {
      const strong = plain ? '' : '**';
      const head = (REVIEW_STAGES[e.stage] || e.stage) + ': ' + (VERDICTS[e.verdict] || e.verdict) + '.';
      return [strong + head + strong + (e.summary ? ' ' + e.summary : ''), ...(e.findings || []).map((item) => '- ' + item)]
        .join('\n');
    }
    case 'task_edited':
      return carriedText(e, ctx) || editText(e, ctx);
    case 'task_change_proposed':
      return [(e.fields || []).map((field) => FIELD_NAMES[field] || field).join(', '), e.reason].filter(Boolean).join(': ');
    case 'task_change_accepted':
    case 'task_change_rejected':
      return [t('by {name}', { name: e.author }), e.note].filter(Boolean).join(': ');
    case 'task_canceled':
      return [e.duplicate_of ? t('Duplicate of {id}', { id: e.duplicate_of }) : '', e.reason || ''].filter(Boolean).join(' · ');
    default:
      return e.comment || e.note || e.feedback || (e.event === 'task_result' || e.closed_by_owner ? e.result : '') || e.question || e.answer || '';
  }
}

// The part of a History line after the task: what the event did, in a few words.
function historyDetail(e, ctx) {
  switch (e.event) {
    case 'task_created':
      return e.status ? statusName(e.status) : '';
    case 'task_updated':
      return [statusChangeText(e), excerpt(e.i18n?.text ? serverText(e) : e.note)].filter(Boolean).join(' · ');
    case 'task_reopened':
      return statusChangeText(e);
    case 'task_canceled':
      return [e.duplicate_of ? t('Duplicate of {id}', { id: e.duplicate_of }) : '', excerpt(e.reason, 160)].filter(Boolean)
        .join(' · ');
    case 'task_edited':
      return carriedText(e, ctx) || editText(e, ctx);
    case 'task_result':
      return excerpt(e.result);
    case 'task_accepted':
      return excerpt(e.closed_by_owner ? e.result : e.feedback);
    case 'task_changes_requested':
      return excerpt(e.feedback);
    case 'task_comment':
      return excerpt(e.comment);
    case 'task_checked':
      return (e.done ? '☑ ' : '☐ ') + excerpt(e.text);
    case 'task_checklist_added':
      return excerpt((e.items || []).map(itemText).join(', '));
    case 'task_agent_review':
      return [REVIEW_STAGES[e.stage] || e.stage, VERDICTS[e.verdict] || e.verdict].filter(Boolean).join(': ');
    case 'task_change_proposed':
    case 'task_change_accepted':
    case 'task_change_rejected':
      return excerpt(eventDetail(e, ctx, { plain: true }));
    default:
      return '';
  }
}

// One line of the project's History: "Task canceled: Ship it — Duplicate of ORD-3 · Out of scope". A task's or a
// question's event names the task (its title, else its ID) or the question, then what happened; a task event this
// version does not know (a newer server's) does the same under its own word. The events of the map keep the line
// they had: the reason of the draft, else the name of the event.
export function historyLine(e, ctx) {
  const known = Boolean(TASK_EVENTS[e.event]);
  if (!known && !String(e.event ?? '').startsWith('task_')) return e.reason || e.note || e.result || eventName(e);
  const subject = e.event.startsWith('question_') ? e.label || '' : e.label || ctx?.tasks.get(e.task_id)?.label || e.task_id || '';
  const detail = known ? historyDetail(e, ctx) : excerpt(e.reason || e.note || e.result);
  return eventName(e) + (subject ? ': ' + subject : '') + (detail ? ' — ' + detail : '');
}
