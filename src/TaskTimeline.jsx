import React, { useMemo, useRef, useState } from 'react';
import { mentionStates, sinceText } from './team.mjs';
import { Avatar } from './TaskFields.jsx';
import Markdown from './Markdown.jsx';
import MarkdownEditor from './MarkdownEditor.jsx';
import { language, t } from './i18n.mjs';
import { usePage } from './shell/PageContext.jsx';
import InlineEditor from './tasks/InlineEditor.jsx';
import { FIELD_NAMES, eventContext, eventDetail, eventName, fieldValue, statusAfter, statusChangeText } from './tasks/eventText.mjs';
import './taskTimeline.css';

// The names of the fields and their values as the history shows them (src/tasks/eventText.mjs), for the proposed
// changes of a task too (src/TaskProposals.jsx).
export { FIELD_NAMES, fieldValue as shown };

const COMMENT_KINDS = {
  comment: t('Comment'),
  progress: t('Progress'),
  finding: t('Finding'),
  decision: t('Decision'),
  summary: t('Summary'),
};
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
    const after = statusAfter(e);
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

function Entry({ e, ctx, taskLabel, onTask, me, actions, replies = [], mentions }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState('');
  const editButton = useRef(null);
  const after = statusAfter(e);
  const comment = e.event === 'task_comment';
  const text = eventDetail(e, ctx);
  const change = comment ? '' : statusChangeText(e);
  const own = comment && actions && e.comment_id && e.actor === me && !e.deleted_at;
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
          <b>{comment ? (e.reply_to ? t('Reply') : COMMENT_KINDS[e.kind] || t('Comment')) : eventName(e)}</b>
          {change && <span className="tl-change">{change}</span>}
        </div>
        {taskLabel && (
          <button type="button" className="tl-task" onClick={() => onTask?.(e.task_id)}>{taskLabel(e.task_id)}</button>
        )}
        {e.deleted_at ? (
          <p className="tl-text tl-deleted">{t('Comment deleted')}</p>
        ) : editing ? (
          <InlineEditor className="tl-edit" onCancel={() => setEditing(false)} returnTo={editButton}
            dirty={draft.trim() !== (e.comment || '').trim()}>
            <MarkdownEditor label={t('Edit the comment')} value={draft} onChange={setDraft} onSubmit={save} onAttach={actions?.attach} />
            <div className="tl-actions">
              <button type="button" className="btn small primary" disabled={!draft.trim()} onClick={save}>{t('Save')}</button>
              <button type="button" className="btn small" onClick={() => setEditing(false)}>{t('Cancel')}</button>
            </div>
          </InlineEditor>
        ) : (
          text && <Markdown className="tl-text" mentions={comment ? e.mentions : undefined}>{text}</Markdown>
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
          {comment && actions && e.comment_id && !e.reply_to && !e.deleted_at && (
            <button type="button" className="tl-act" onClick={() => actions.reply(e)}>{t('Reply')}</button>
          )}
          {own && !editing && (
            <>
              <button ref={editButton} type="button" className="tl-act" onClick={() => { setDraft(e.comment); setEditing(true); }}>{t('Edit')}</button>
              <button type="button" className="tl-act danger" onClick={() => actions.remove(e)}>{t('Delete')}</button>
            </>
          )}
        </small>
        {replies.length > 0 && (
          <ol className="task-timeline tl-replies">
            {replies.map((r, i) => <Entry key={r.comment_id || i} e={r} ctx={ctx} me={me} actions={actions} mentions={mentions} />)}
          </ol>
        )}
      </div>
    </li>
  );
}

// One entry in the activity pane: comments stand out as clean cards with the author's avatar,
// while status and field changes stay compact one-line notes so the conversation stays easy to scan.
function ChatEntry({ e, ctx, me, members, actions, replies = [], mentions, isReply = false }) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState('');
  const editButton = useRef(null);
  const after = statusAfter(e);
  const comment = e.event === 'task_comment';
  // The one-line events show their detail as plain text; a comment is Markdown.
  const text = eventDetail(e, ctx, { plain: !comment });
  const own = comment && actions && e.comment_id && e.actor === me && !e.deleted_at;
  async function save() {
    const value = draft.trim();
    if (!value) return;
    if (await actions.edit(e, value)) setEditing(false);
  }
  if (!comment) {
    const statusDelta = statusChangeText(e);
    return (
      <li className="cu-event">
        <i className={'cu-event-dot ' + (after || '')} aria-hidden="true" />
        <div className="cu-event-body">
          <span className="cu-event-line">
            <b>{e.actor}</b>{' '}
            <span>{eventName(e)}</span>
            {statusDelta && <span className="cu-event-delta">{statusDelta}</span>}
          </span>
          {text && <div className="cu-event-detail">{text}</div>}
        </div>
        <time title={when(e.time)}>{e.time ? sinceText(e.time) : ''}</time>
      </li>
    );
  }
  const kindBadge = !e.reply_to && e.kind && e.kind !== 'comment' ? COMMENT_KINDS[e.kind] : null;
  return (
    <li className={'cu-comment' + (isReply ? ' is-reply' : '')}>
      <div className="cu-comment-head">
        <Avatar name={e.actor} members={members} size={isReply ? 20 : 24} />
        <strong className="cu-comment-author">{e.actor}</strong>
        {kindBadge && <span className={'cu-comment-kind ' + e.kind}>{kindBadge}</span>}
        {e.minutes > 0 && <span className="cu-comment-min">{duration(e.minutes)}</span>}
        <time title={when(e.time)}>
          {e.time ? sinceText(e.time) : ''}
          {e.edited_at && !e.deleted_at ? ' · ' + t('edited') : ''}
        </time>
      </div>
      {e.deleted_at ? (
        <p className="cu-comment-body tl-deleted">{t('Comment deleted')}</p>
      ) : editing ? (
        <InlineEditor className="tl-edit" onCancel={() => setEditing(false)} returnTo={editButton}
          dirty={draft.trim() !== (e.comment || '').trim()}>
          <MarkdownEditor label={t('Edit the comment')} value={draft} onChange={setDraft} onSubmit={save} onAttach={actions?.attach} />
          <div className="tl-actions">
            <button type="button" className="btn small primary" disabled={!draft.trim()} onClick={save}>{t('Save')}</button>
            <button type="button" className="btn small" onClick={() => setEditing(false)}>{t('Cancel')}</button>
          </div>
        </InlineEditor>
      ) : (
        text && <Markdown className="cu-comment-body" mentions={e.mentions}>{text}</Markdown>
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
      {!editing && !e.deleted_at && (own || (actions && e.comment_id && !e.reply_to)) && (
        <div className="cu-comment-actions">
          {actions && e.comment_id && !e.reply_to && (
            <button type="button" className="tl-act" onClick={() => actions.reply(e)}>{t('Reply')}</button>
          )}
          {own && (
            <>
              <button ref={editButton} type="button" className="tl-act" onClick={() => { setDraft(e.comment); setEditing(true); }}>{t('Edit')}</button>
              <button type="button" className="tl-act danger" onClick={() => actions.remove(e)}>{t('Delete')}</button>
            </>
          )}
        </div>
      )}
      {replies.length > 0 && (
        <ol className="cu-replies">
          {replies.map((r, i) => (
            <ChatEntry key={r.comment_id || i} e={r} ctx={ctx} me={me} members={members} actions={actions} mentions={mentions} isReply />
          ))}
        </ol>
      )}
    </li>
  );
}

// The work log: changes of state and comments of agents, the newest on top (or oldest-to-newest in chat variant).
// taskLabel shows which task an entry belongs to (the view of a map element with many tasks).
// me and actions ({reply, edit, remove, attach}: attach sends a file pasted into a comment being corrected) turn on replies and corrections of one's own comments; replies show
// under the comment they answer, oldest first. project names the cycles, milestones, tasks and map elements in the
// texts of the entries (src/tasks/eventText.mjs); the page's project (usePage) when not given.
export default function TaskTimeline({ events, taskLabel, onTask, limit = 20, me = null, actions = null, variant = 'default', members = [], project = null }) {
  const [all, setAll] = useState(false);
  const page = usePage();
  const source = project || page.project;
  const ctx = useMemo(() => (source ? eventContext(source) : null), [source]);
  if (!events.length) return <p className="muted cu-empty">{t('No entries.')}</p>;
  const ids = new Set(events.map((e) => e.comment_id).filter(Boolean));
  const replies = new Map();
  for (const e of events) {
    if (e.reply_to && ids.has(e.reply_to)) {
      if (!replies.has(e.reply_to)) replies.set(e.reply_to, []);
      replies.get(e.reply_to).push(e);
    }
  }
  const roots = events.filter((e) => !(e.reply_to && ids.has(e.reply_to)));
  const mentions = mentionStates(events);
  if (variant === 'chat') {
    const hidden = all ? 0 : Math.max(0, roots.length - limit);
    const shown = hidden > 0 ? roots.slice(hidden) : roots;
    return (
      <>
        {hidden > 0 && (
          <button type="button" className="textbtn tl-more" onClick={() => setAll(true)}>
            {t('Show older entries ({count})', { count: hidden })}
          </button>
        )}
        <ol className="cu-feed">
          {shown.map((e, i) => (
            <ChatEntry key={e.comment_id || i} e={e} ctx={ctx} me={me} members={members} actions={actions}
              replies={replies.get(e.comment_id) || []} mentions={mentions} />
          ))}
        </ol>
      </>
    );
  }
  const ordered = [...roots].reverse();
  const shown = all ? ordered : ordered.slice(0, limit);
  return (
    <>
      <ol className="task-timeline">
        {shown.map((e, i) => (
          <Entry key={e.comment_id || i} e={e} ctx={ctx} taskLabel={taskLabel} onTask={onTask} me={me} actions={actions}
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
