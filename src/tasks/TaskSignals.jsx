import React from 'react';
import { AtSign, FilePen, GitBranch, Hourglass, ListChecks, MessageCircleQuestion, ShieldCheck, TriangleAlert, Workflow } from 'lucide-react';
import { language, t, tn } from '../i18n.mjs';
import { pendingProposals, staleFor, staleHours } from '../taskBoard.mjs';
import { VERDICTS, currentReview, waitsFor } from '../team.mjs';
import { PullChip } from '../PullRequests.jsx';
import { logicHref } from '../logicDiff.mjs';
import { conflictSteps, logicTotals } from '../logicSignals.mjs';
import { unfinishedPrerequisites } from './status.mjs';
import { ageText } from './triage.mjs';

// The number of changes and comments by others on a task since this browser last opened it. seen is {since, tasks}:
// when the counting started, and when each task was last opened.
export function newsCount(history, task, seen, me) {
  const since = seen.tasks[task.id] || seen.since;
  let count = 0;
  for (const e of history) if (e.task_id === task.id && e.actor !== me && String(e.time || '') > since) count += 1;
  return count;
}

// The times of the events by others on each task, read once per history rather than once per row: task_id -> times.
export function newsIndex(history, me) {
  const index = new Map();
  for (const e of history || []) {
    if (!e.task_id || e.actor === me) continue;
    const times = index.get(e.task_id);
    if (times) times.push(String(e.time || ''));
    else index.set(e.task_id, [String(e.time || '')]);
  }
  return index;
}

const EMPTY = [];

// The nodes a task adds (+), changes (~) and removes (−) in the logic, the zeros left out.
export function LogicCounts({ counts }) {
  return (
    <>
      {counts.added > 0 && <span className="lc-n added"> +{counts.added}</span>}
      {counts.changed > 0 && <span className="lc-n changed"> ~{counts.changed}</span>}
      {counts.removed > 0 && <span className="lc-n removed"> −{counts.removed}</span>}
    </>
  );
}

// The signals of a task that ask for attention, as small chips: a result that waits for the viewer, proposed
// changes, a result sent back for changes, work in progress without movement for longer than the project's threshold,
// assumptions to check again, an agent's review, the pull request,
// unfinished prerequisites of a task in To do, the checklist, news since this browser last opened the task, agents
// asked by name and open questions. Most tasks have none, so a row or a card stays quiet. ctx: {me, byId, pulls,
// news (newsIndex), seen, mentioned (task_id -> names), asked (task_id -> open questions), logic (task_id -> the
// scenarios whose logic the task's branch changes, src/logicSignals.mjs), work (task_id -> its scenarios and
// conflicts, TEN-103), project, now (the time in milliseconds, Date.now() by default)}.
export default function TaskSignals({ task, ctx, checklist = false }) {
  const items = [];
  if (waitsFor(task, ctx.me)) items.push(<span key="you" className="board-chip you">{t('Waits for you')}</span>);
  const proposals = pendingProposals(task);
  if (proposals > 0) {
    items.push(
      <span key="proposals" className="board-chip you" title={t('Proposed changes')}>
        <FilePen size={11} aria-hidden="true" /> {tn('{count} proposal', '{count} proposals', proposals)}
      </span>,
    );
  }
  if (task.status === 'in_progress' && task.review_feedback) items.push(<span key="fix" className="board-chip fix">{t('Changes')}</span>);
  const now = ctx.now ?? Date.now();
  const idle = staleFor(task, { now, hours: staleHours(ctx.project) });
  if (idle > 0) {
    const since = new Date(Date.parse(task.updated_at)).toLocaleString(language, { dateStyle: 'medium', timeStyle: 'short' });
    items.push(
      <span key="stale" className="board-chip stale" title={t('No entry in the task history since {time}', { time: since })}>
        <Hourglass size={11} aria-hidden="true" /> {t('No movement for {time}', { time: ageText(task.updated_at, now) })}
      </span>,
    );
  }
  if (task.rules_drift?.length > 0) items.push(<span key="drift" className="board-chip drift">{t('To check')}</span>);
  const review = currentReview(task);
  if (review) {
    items.push(
      <span key="review" className={'board-chip review ' + review.verdict}
        title={t('Agent review by {name}: {summary}', { name: review.reviewer, summary: review.summary })}>
        <ShieldCheck size={11} aria-hidden="true" /> {VERDICTS[review.verdict]}
      </span>,
    );
  }
  const conflicts = ctx.work?.get(String(task.id))?.conflicts || EMPTY;
  if (conflicts.length) {
    const lines = conflicts.map((c) => (c.main
      ? t('Conflict with main: {steps} ({scenario})', { steps: conflictSteps(c), scenario: c.scenario_label })
      : t('Conflict with {task}: {steps} ({scenario})', { task: c.other, steps: conflictSteps(c), scenario: c.scenario_label })));
    items.push(
      <span key="conflict" className={'board-chip conflict' + (conflicts.some((c) => c.main) ? ' main' : '')} title={lines.join('\n')}>
        <TriangleAlert size={11} aria-hidden="true" /> {conflicts.some((c) => c.main)
          ? t('Conflict with main')
          : t('Conflict with {tasks}', { tasks: [...new Set(conflicts.map((c) => c.other))].join(', ') })}
      </span>,
    );
  }
  const logic = ctx.logic?.get(String(task.id));
  if (logic?.length) {
    const names = logic.map((s) => s.label).join(', ');
    const n = logicTotals(logic);
    items.push(
      <a key="logic" className="board-chip logic" href={logicHref(ctx.project?.id || '', logic[0].id, { kind: 'tasks', tasks: [String(task.id)] })}
        title={t('The code of this task changes the logic of: {names}', { names })}
        onClick={(ev) => ev.stopPropagation()}>
        <Workflow size={11} aria-hidden="true" /> {t('Logic')}
        <LogicCounts counts={n} />
      </a>,
    );
  }
  const pull = ctx.pulls?.[task.id];
  if (pull) items.push(<PullChip key="pull" pulls={pull} />);
  if (task.status === 'todo' && task.depends?.length) {
    const unmet = unfinishedPrerequisites(task, ctx.byId);
    if (unmet.length) {
      items.push(
        <span key="wait" className="board-chip wait" title={t('Waits for: {tasks}', { tasks: unmet.join(', ') })}>
          <GitBranch size={11} aria-hidden="true" /> {t('waits for {count}', { count: unmet.length })}
        </span>,
      );
    }
  }
  if (checklist && task.checklist?.length > 0) {
    const done = task.checklist.filter((item) => item.done).length;
    items.push(
      <span key="check" className={'board-chip check' + (done === task.checklist.length ? ' full' : '')} title={t('Checklist')}>
        <ListChecks size={11} aria-hidden="true" /> {done}/{task.checklist.length}
      </span>,
    );
  }
  if (ctx.seen && ctx.news) {
    const since = ctx.seen.tasks[task.id] || ctx.seen.since;
    const count = (ctx.news.get(task.id) || EMPTY).filter((time) => time > since).length;
    if (count) {
      items.push(
        <span key="news" className="board-chip news" title={t('Changes and comments by others since you last opened the task')}>
          {tn('{count} new', '{count} new', count)}
        </span>,
      );
    }
  }
  const asked = ctx.mentioned?.get(task.id);
  if (asked?.length) {
    items.push(
      <span key="mentions" className="board-chip ask" title={t('Waits for an answer from {names}', { names: [...new Set(asked)].join(', ') })}>
        <AtSign size={11} aria-hidden="true" /> {asked.length}
      </span>,
    );
  }
  const questions = ctx.asked?.get(task.id) || 0;
  if (questions > 0) {
    items.push(
      <span key="questions" className="board-chip ask" title={tn('{count} open question', '{count} open questions', questions)}>
        <MessageCircleQuestion size={11} aria-hidden="true" /> {questions}
      </span>,
    );
  }
  return items.length ? <span className="tv-signals">{items}</span> : null;
}
