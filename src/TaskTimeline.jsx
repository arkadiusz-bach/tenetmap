import React, { useState } from 'react';
import { REVIEW_STAGES, TASK_EVENTS, VERDICTS, mentionStates } from './team.mjs';
import { PRIORITY_NAMES } from './taskBoard.mjs';
import Markdown from './Markdown.jsx';
import MarkdownEditor from './MarkdownEditor.jsx';
import { safeUrl } from './GitHubSync.jsx';
import { language, t } from './i18n.mjs';
import './taskTimeline.css';

const STATUS = {
  todo: t('To do'),
  in_progress: t('In progress'),
  blocked: t('Blocked'),
  review: t('To review'),
  done: t('Done'),
};
const COMMENT_KINDS = {
  comment: t('Comment'),
  progress: t('Progress'),
  finding: t('Finding'),
  decision: t('Decision'),
  summary: t('Summary'),
};
const AFTER = { task_created: 'todo', task_claimed: 'in_progress', task_result: 'review', task_accepted: 'done',
  task_changes_requested: 'in_progress' };
const when = (time) => (time ? new Date(time).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' }) : '');

// Working time from the history: the periods in the state “In progress” (until now while the task goes on)
// and the minutes the assignee gave with the entries of the work log.
export function workTime(events, now = Date.now()) {
  let since = null;
  let active = 0;
  let reported = 0;
  for (const e of events) {
    if (e.event === 'task_comment') {
      reported += e.minutes || 0;
      continue;
    }
    const after = e.after || AFTER[e.event];
    if (!after || !e.time) continue;
    const at = Date.parse(e.time);
    if (since !== null) active += at - since;
    since = after === 'in_progress' ? at : null;
  }
  if (since !== null) active += now - since;
  return { activeMinutes: Math.round(active / 60000), reportedMinutes: reported, running: since !== null };
}

export function duration(minutes) {
  if (minutes < 1) return t('under a minute');
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  if (h >= 24) return Math.floor(h / 24) + ' d ' + (h % 24) + ' h';
  return (h ? h + ' h ' : '') + (m || !h ? m + ' min' : '');
}

export function timelineEvents(history, taskIds) {
  const ids = new Set(taskIds);
  return (history || []).filter((e) => e.task_id && ids.has(e.task_id) && (e.event.startsWith('task_') || e.event.startsWith('question_')));
}

export const FIELD_NAMES = {
  label: t('title'),
  description: t('description'),
  criteria: t('acceptance criterion'),
  owner: t('assignee'),
  reviewer: t('reviewer'),
  anchors: t('map elements'),
  depends: t('prerequisites'),
  priority: t('priority'),
  labels: t('labels'),
  checklist: t('checklist'),
  start: t('start'),
  due: t('due date'),
};

// An old or a new value of a field in the history of edits.
export function shown(field, value) {
  if (value == null || value === '' || (Array.isArray(value) && !value.length)) return '—';
  if (field === 'priority') return PRIORITY_NAMES[value] || value;
  return Array.isArray(value) ? value.join(', ') : String(value);
}

function entryText(e) {
  if (e.event === 'task_checked') return (e.done ? '☑ ' : '☐ ') + e.text;
  if (e.event === 'task_agent_review')
    return ['**' + (REVIEW_STAGES[e.stage] || e.stage) + ': ' + (VERDICTS[e.verdict] || e.verdict) + '.** ' + e.summary,
      ...(e.findings || []).map((item) => '- ' + item)].join('\n');
  if (e.event === 'task_edited')
    return (e.fields || [])
      .map((f) => {
        const change = e.before_after?.[f];
        const name = FIELD_NAMES[f] || f;
        return change ? name + ': ' + shown(f, change[0]) + ' → ' + shown(f, change[1]) : name;
      })
      .join('; ');
  if (e.event === 'task_change_proposed')
    return [(e.fields || []).map((f) => FIELD_NAMES[f] || f).join(', '), e.reason].filter(Boolean).join(': ');
  if (e.event === 'task_change_accepted' || e.event === 'task_change_rejected')
    return [t('by {name}', { name: e.author }), e.note].filter(Boolean).join(': ');
  return e.comment || e.note || e.feedback || (e.event === 'task_result' ? e.result : '') || e.question || e.answer;
}

// One entry. Comments with an ID can be answered, and their author (me) can correct or delete them.
const MENTION_NAMES = {
  open: t('waiting'),
  seen: t('seen'),
  answered: t('answered'),
  done: t('done'),
};
const MENTION_HINTS = {
  open: (name) => t('{name} has not seen this yet.', { name }),
  seen: (name) => t('{name} saw it and is on it.', { name }),
  answered: (name) => t('{name} answered in this thread.', { name }),
  done: (name) => t('{name} handled it without a reply.', { name }),
};

function Entry({ e, taskLabel, onTask, me, actions, replies = [], mentions }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState('');
  const after = e.after || AFTER[e.event];
  const comment = e.event === 'task_comment';
  const text = entryText(e);
  const own = comment && actions && e.comment_id && e.actor === me && !e.deleted_at && !e.origin;
  async function save() {
    const value = draft.trim();
    if (!value) return;
    if (await actions.edit(e, value)) setEditing(false);
  }
  return (
    <li className={'tl-entry ' + (comment ? 'comment ' + (e.kind || 'progress') : 'status-change') + (e.reply_to ? ' reply' : '')}>
      <i className={'tl-dot ' + (after || '')} aria-hidden="true" />
      <div>
        <div className="tl-head">
          <b>{comment ? (e.reply_to ? t('Reply') : COMMENT_KINDS[e.kind] || t('Comment')) : TASK_EVENTS[e.event] || e.event}</b>
          {!comment && e.before && after && e.before !== after && (
            <span className="tl-change">{STATUS[e.before] || e.before} → {STATUS[after] || after}</span>
          )}
          {!comment && !e.before && after && e.event !== 'task_updated' && (
            <span className="tl-change">→ {STATUS[after] || after}</span>
          )}
        </div>
        {taskLabel && (
          <button type="button" className="tl-task" onClick={() => onTask?.(e.task_id)}>{taskLabel(e.task_id)}</button>
        )}
        {e.deleted_at ? (
          <p className="tl-text tl-deleted">{t('Comment deleted')}</p>
        ) : editing ? (
          <div className="tl-edit">
            <MarkdownEditor label={t('Edit the comment')} value={draft} onChange={setDraft} onSubmit={save} />
            <div className="tl-actions">
              <button type="button" className="btn small primary" disabled={!draft.trim()} onClick={save}>{t('Save')}</button>
              <button type="button" className="btn small" onClick={() => setEditing(false)}>{t('Cancel')}</button>
            </div>
          </div>
        ) : (
          text && <Markdown className="tl-text">{text}</Markdown>
        )}
        {mentions?.get(e.comment_id)?.length > 0 && (
          <span className="tl-mentions">
            {mentions.get(e.comment_id).map(([name, state]) => (
              <span key={name} className={'tl-mention ' + state} title={MENTION_HINTS[state]?.(name)}>
                @{name} · {MENTION_NAMES[state] || state}
              </span>
            ))}
          </span>
        )}
        <small>
          {e.actor} · {when(e.time)}
          {e.edited_at && !e.deleted_at ? ' · ' + t('edited') : ''}
          {e.minutes ? ' · ' + t('{duration} of work', { duration: duration(e.minutes) }) : ''}
          {e.origin?.service === 'github' && (
            <>
              {' · '}
              {safeUrl(e.origin.url) ? (
                <a className="tl-origin" href={safeUrl(e.origin.url)} target="_blank" rel="noreferrer"
                  title={t('A comment written on GitHub. Change it there.')}>{t('from GitHub')}</a>
              ) : (
                <span className="tl-origin">{t('from GitHub')}</span>
              )}
            </>
          )}
          {comment && actions && e.comment_id && !e.reply_to && !e.deleted_at && (
            <button type="button" className="tl-act" onClick={() => actions.reply(e)}>{t('Reply')}</button>
          )}
          {own && !editing && (
            <>
              <button type="button" className="tl-act" onClick={() => { setDraft(e.comment); setEditing(true); }}>{t('Edit')}</button>
              <button type="button" className="tl-act danger" onClick={() => actions.remove(e)}>{t('Delete')}</button>
            </>
          )}
        </small>
        {replies.length > 0 && (
          <ol className="task-timeline tl-replies">
            {replies.map((r, i) => <Entry key={r.comment_id || i} e={r} me={me} actions={actions} mentions={mentions} />)}
          </ol>
        )}
      </div>
    </li>
  );
}

// The work log: changes of state and comments of agents, the newest on top.
// taskLabel shows which task an entry belongs to (the view of a map element with many tasks).
// me and actions ({reply, edit, remove}) turn on replies and corrections of one's own comments; replies show
// under the comment they answer, oldest first.
export default function TaskTimeline({ events, taskLabel, onTask, limit = 20, me = null, actions = null }) {
  const [all, setAll] = useState(false);
  if (!events.length) return <p className="muted">{t('No entries.')}</p>;
  const ids = new Set(events.map((e) => e.comment_id).filter(Boolean));
  const replies = new Map();
  for (const e of events) {
    if (e.reply_to && ids.has(e.reply_to)) {
      if (!replies.has(e.reply_to)) replies.set(e.reply_to, []);
      replies.get(e.reply_to).push(e);
    }
  }
  const ordered = events.filter((e) => !(e.reply_to && ids.has(e.reply_to))).reverse();
  const mentions = mentionStates(events);
  const shown = all ? ordered : ordered.slice(0, limit);
  return (
    <>
      <ol className="task-timeline">
        {shown.map((e, i) => (
          <Entry key={e.comment_id || i} e={e} taskLabel={taskLabel} onTask={onTask} me={me} actions={actions}
            replies={replies.get(e.comment_id) || []} mentions={mentions} />
        ))}
      </ol>
      {ordered.length > shown.length && (
        <button type="button" className="textbtn tl-more" onClick={() => setAll(true)}>
          {t('Show older entries ({count})', { count: ordered.length - shown.length })}
        </button>
      )}
    </>
  );
}
