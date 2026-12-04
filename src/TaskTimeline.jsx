import React, { useState } from 'react';
import { TASK_EVENTS } from './team.mjs';
import Markdown from './Markdown.jsx';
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

function Entry({ e, taskLabel, onTask }) {
  const after = e.after || AFTER[e.event];
  const comment = e.event === 'task_comment';
  const text = e.comment || e.note || e.feedback || (e.event === 'task_result' ? e.result : '') || e.question || e.answer;
  return (
    <li className={'tl-entry ' + (comment ? 'comment ' + (e.kind || 'progress') : 'status-change')}>
      <i className={'tl-dot ' + (after || '')} aria-hidden="true" />
      <div>
        <div className="tl-head">
          <b>{comment ? COMMENT_KINDS[e.kind] || t('Comment') : TASK_EVENTS[e.event] || e.event}</b>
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
        {text && <Markdown className="tl-text">{text}</Markdown>}
        <small>
          {e.actor} · {when(e.time)}
          {e.minutes ? ' · ' + t('{duration} of work', { duration: duration(e.minutes) }) : ''}
          {e.origin?.service === 'github' && (
            <>
              {' · '}
              {safeUrl(e.origin.url) ? (
                <a className="tl-origin" href={safeUrl(e.origin.url)} target="_blank" rel="noreferrer"
                  title={t('A comment written on GitHub')}>{t('from GitHub')}</a>
              ) : (
                <span className="tl-origin">{t('from GitHub')}</span>
              )}
            </>
          )}
        </small>
      </div>
    </li>
  );
}

// The work log: changes of state and comments of agents, the newest on top.
// taskLabel shows which task an entry belongs to (the view of a map element with many tasks).
export default function TaskTimeline({ events, taskLabel, onTask, limit = 20 }) {
  const [all, setAll] = useState(false);
  if (!events.length) return <p className="muted">{t('No entries.')}</p>;
  const ordered = [...events].reverse();
  const shown = all ? ordered : ordered.slice(0, limit);
  return (
    <>
      <ol className="task-timeline">
        {shown.map((e, i) => <Entry key={i} e={e} taskLabel={taskLabel} onTask={onTask} />)}
      </ol>
      {ordered.length > shown.length && (
        <button type="button" className="textbtn tl-more" onClick={() => setAll(true)}>
          {t('Show older entries ({count})', { count: ordered.length - shown.length })}
        </button>
      )}
    </>
  );
}
