import React, { useMemo, useState } from 'react';
import { ArrowUpRight, Bot, Check, Undo2, UserRound } from 'lucide-react';
import { WarnIcon } from './RuleStatus.jsx';
import { QuestionList } from './Questions.jsx';
import Markdown from './Markdown.jsx';
import MarkdownEditor from './MarkdownEditor.jsx';
import TaskTimeline, { duration, workTime } from './TaskTimeline.jsx';
import { safeUrl } from './GitHubSync.jsx';
import {
  WORK_FILTERS,
  elementName,
  filterTasks,
  groupByOwner,
  memberByName,
  proposalForRevision,
  questionsFor,
  taskHistory,
  waitsFor,
} from './team.mjs';
import { language, t, tn } from './i18n.mjs';
import './team.css';

export const TASK_STATUSES = {
  todo: t('To do'),
  in_progress: t('In progress'),
  blocked: t('Blocked'),
  review: t('To review'),
  done: t('Done'),
};
const when = (time) => (time ? new Date(time).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' }) : '');

function TaskStatus({ value }) {
  return (
    <span className={'status ' + value}>
      <i />
      {TASK_STATUSES[value] || value}
    </span>
  );
}

function Person({ name, members, empty = t('Unassigned') }) {
  if (!name) return <span className="muted">{empty}</span>;
  const Icon = memberByName(members, name)?.kind === 'agent' ? Bot : UserRound;
  return (
    <span className="taskperson">
      <Icon size={13} aria-hidden="true" />
      {name}
    </span>
  );
}

function Flags({ task, me }) {
  const flags = [];
  if (task.rules_drift?.length)
    flags.push(
      <span key="drift" className="taskflag drift" title={t('The assumptions this task builds on changed after it was claimed')}>
        <WarnIcon size={11} /> {t('To check again')}
      </span>,
    );
  if (waitsFor(task, me))
    flags.push(
      <span key="wait" className="taskflag waiting">
        {t('Waits for you')}
      </span>,
    );
  if (task.status === 'in_progress' && task.review_feedback)
    flags.push(
      <span key="fix" className="taskflag feedback">
        {t('Changes')}
      </span>,
    );
  return flags.length ? <span className="taskflags">{flags}</span> : null;
}

export function TaskCard({ task, open, me, members }) {
  return (
    <button className="task" onClick={open}>
      <span className="taskid">{task.id}</span>
      <strong>{task.label}</strong>
      <Flags task={task} me={me} />
      <span className="taskbottom">
        <TaskStatus value={task.status} />
        <small>
          <Person name={task.owner} members={members} />
        </small>
      </span>
    </button>
  );
}

// Work as the owner follows it: agents create and claim tasks over MCP, the owner accepts results here.
// inbox lists agents' open questions (inboxCount of them) above the tasks.
export function WorkBoard({ tasks, total, members, me, drafts = 0, inbox = null, inboxCount = 0, onDrafts, onOpen }) {
  const [filter, setFilter] = useState('all');
  const shown = filterTasks(tasks, filter, { me, members });
  return (
    <div className="workboard">
      <div className="worktools">
        <div className="workfilters" role="group" aria-label={t('Work view')}>
          {WORK_FILTERS.map(([key, label]) => {
            const count = key === 'waiting' ? filterTasks(tasks, key, { me, members }).length + drafts + inboxCount : 0;
            return (
              <button
                key={key}
                type="button"
                className={'workchip' + (filter === key ? ' sel' : '')}
                aria-pressed={filter === key}
                onClick={() => setFilter(key)}
              >
                {label}
                {count > 0 && <b>{count}</b>}
              </button>
            );
          })}
        </div>
      </div>
      {!total && (
        <p className="muted workempty">
          {t(
            'Agents save tasks over MCP, for example when you ask them in a terminal. Here you see who works on what, and results wait for your decision.',
          )}
        </p>
      )}
      {inboxCount > 0 && (filter === 'all' || filter === 'waiting') && (
        <section className="workgroup workinbox">
          <h3>
            {t('Questions for you')} <span className="count">{inboxCount}</span>
          </h3>
          {inbox}
        </section>
      )}
      {filter === 'waiting' && drafts > 0 && (
        <div className="workdrafts">
          <span>
            {tn('Map draft waiting for your review:', 'Map drafts waiting for your review:', drafts)} <b>{drafts}</b>
          </span>
          <button type="button" className="btn small" onClick={onDrafts}>
            {t('Open the proposals')}
          </button>
        </div>
      )}
      {groupByOwner(shown, me).map(([name, list]) => (
        <section className="workgroup" key={name || '-'}>
          <h3>
            <Person name={name} members={members} />
            {name && name === me && <small>{t('You')}</small>}
            <span className="count">{list.length}</span>
          </h3>
          <div className="tasklist">
            {list.map((task) => (
              <TaskCard key={task.id} task={task} me={me} members={members} open={() => onOpen(task)} />
            ))}
          </div>
        </section>
      ))}
      {tasks.length > 0 && !shown.length && !(filter === 'waiting' && (drafts || inboxCount)) && (
        <p className="muted workempty">
          {filter === 'waiting' ? t('Nothing waits for your decision.') : t('No tasks in this view.')}
        </p>
      )}
    </div>
  );
}

// One task in a dialog, kept current by the polled project, with the owner's decision on a result.
// issue is the task's issue on GitHub ({number, url}) when the project is mirrored there.
export function TaskModal({ task, project, members, me, busy, issue, request, onQuestion, onFocusElement, onProposal }) {
  const live = project.tasks.find((item) => item.id === task.id) || task;
  return (
    <TaskDetail
      task={live}
      issue={issue}
      project={project}
      members={members}
      me={me}
      busy={busy}
      onReview={(decision, feedback) =>
        request({ action: 'review', task_id: live.id, decision, feedback, expected_updated_at: live.updated_at })
      }
      onComment={(comment) => request({ action: 'comment', task_id: live.id, comment })}
      onQuestion={onQuestion}
      onFocusElement={onFocusElement}
      onProposal={onProposal}
    />
  );
}

function TaskDetail({ task, project, members, me, busy, issue, onReview, onComment, onQuestion, onFocusElement, onProposal }) {
  const [feedback, setFeedback] = useState('');
  const [comment, setComment] = useState('');
  const elements = useMemo(
    () => new Map([...project.nodes, ...project.edges].map((e) => [e.id, e])),
    [project.nodes, project.edges],
  );
  const labelOf = (id) => elements.get(id)?.label || id;
  const tasks = new Map(project.tasks.map((x) => [x.id, x]));
  const history = taskHistory(project.history, task.id);
  const questions = questionsFor(project.questions, { taskId: task.id });
  const baseline = Math.max(task.claimed_revision || 0, task.rules_revision || 0);
  const time = workTime(history);
  async function sendComment(e) {
    e?.preventDefault();
    const text = comment.trim();
    if (!text || busy) return;
    const saved = await onComment(text);
    if (saved) setComment('');
  }
  return (
    <div className="taskdetail">
      <div className="taskhead">
        <TaskStatus value={task.status} />
        <Flags task={task} me={me} />
        <code>{task.id}</code>
        {issue && safeUrl(issue.url) && (
          <a className="taskissue" href={safeUrl(issue.url)} target="_blank" rel="noreferrer"
            title={t('Open the issue of this task on GitHub')}>
            Issue #{issue.number} <ArrowUpRight size={12} aria-hidden="true" />
          </a>
        )}
      </div>
      <h3>{task.label}</h3>
      <dl className="taskfacts">
        <dt>{t('Assignee')}</dt>
        <dd>
          <Person name={task.owner} members={members} />
        </dd>
        <dt>{t('Accepts the result')}</dt>
        <dd>
          <Person name={task.reviewer || me} members={members} />
        </dd>
        {task.created_by && (
          <>
            <dt>{t('Created by')}</dt>
            <dd>{task.created_by}</dd>
          </>
        )}
        {(task.claimed_revision || task.rules_revision) && (
          <>
            <dt>{t('Assumptions')}</dt>
            <dd>
              {task.claimed_revision ? t('r{revision} when claimed', { revision: task.claimed_revision }) : ''}
              {task.claimed_revision && task.rules_revision ? ' · ' : ''}
              {task.rules_revision ? t('r{revision} at the result', { revision: task.rules_revision }) : ''}
            </dd>
          </>
        )}
        {(time.activeMinutes > 0 || time.reportedMinutes > 0 || time.running) && (
          <>
            <dt>{t('Working time')}</dt>
            <dd>
              {time.running
                ? t('{duration} in progress (still running)', { duration: duration(time.activeMinutes) })
                : t('{duration} in progress', { duration: duration(time.activeMinutes) })}
              {time.reportedMinutes > 0 &&
                ' · ' + t('{duration} by the work log', { duration: duration(time.reportedMinutes) })}
            </dd>
          </>
        )}
        {task.accepted_by && (
          <>
            <dt>{t('Accepted by')}</dt>
            <dd>
              {task.accepted_by} · {when(task.accepted_at)}
            </dd>
          </>
        )}
      </dl>
      {task.rules_drift?.length > 0 && (
        <div className="rule-alert" role="alert">
          <strong>
            <WarnIcon size={15} /> {t('To check again')}
          </strong>
          <p>{t('The assignee worked with the assumptions of revision r{revision}. Changed since then:', { revision: baseline })}</p>
          <ul>
            {task.rules_drift.map((d) => {
              const proposal = proposalForRevision(project.history, d.changed_revision);
              return (
                <li key={d.scope + d.id}>
                  <button type="button" className="textbtn" onClick={() => onFocusElement(d.id)}>
                    {d.label || d.id}
                  </button>
                  <small>
                    {d.scope === 'project' ? t('project assumption') : t('assumptions of the step')} · r{d.changed_revision}
                    {proposal && (
                      <>
                        {' · '}
                        <button type="button" className="textbtn" onClick={() => onProposal(proposal)}>
                          {t('see the change')} <ArrowUpRight size={11} />
                        </button>
                      </>
                    )}
                  </small>
                </li>
              );
            })}
          </ul>
        </div>
      )}
      {task.description && (
        <>
          <h4>{t('Description')}</h4>
          <Markdown className="tasktext">{task.description}</Markdown>
        </>
      )}
      {task.criteria && (
        <>
          <h4>{t('Acceptance criterion')}</h4>
          <Markdown className="tasktext">{task.criteria}</Markdown>
        </>
      )}
      <h4>{t('Map elements')}</h4>
      {task.anchors?.length ? (
        <div className="taskanchors">
          {task.anchors.map((a) => (
            <button type="button" key={a} className="btn small" onClick={() => onFocusElement(a)}>
              <ArrowUpRight size={14} /> {elementName(elements.get(a) || { id: a }, labelOf)}
            </button>
          ))}
        </div>
      ) : (
        <p>{t('The task is not pinned to the map.')}</p>
      )}
      {task.depends?.length > 0 && (
        <>
          <h4>{t('Requires the tasks')}</h4>
          <ul className="taskdepends">
            {task.depends.map((d) => (
              <li key={d}>
                {tasks.get(d)?.label || d} <TaskStatus value={tasks.get(d)?.status || 'todo'} />
              </li>
            ))}
          </ul>
        </>
      )}
      {task.note && (
        <>
          <h4>{t('Note of the assignee')}</h4>
          <Markdown className="tasktext">{task.note}</Markdown>
        </>
      )}
      {questions.length > 0 && (
        <>
          <h4>{t('Questions of the assignee')}</h4>
          <QuestionList
            questions={questions}
            project={project}
            members={members}
            busy={busy}
            request={onQuestion}
            onFocusElement={onFocusElement}
            onProposal={onProposal}
            showTask={false}
          />
        </>
      )}
      {task.review_feedback && (
        <>
          <h4>{t('Request for changes')}</h4>
          <Markdown className="tasktext taskfeedback">{task.review_feedback}</Markdown>
        </>
      )}
      {task.result && (
        <>
          <h4>{t('Result')}</h4>
          <Markdown className="tasktext taskresult">{task.result}</Markdown>
        </>
      )}
      {task.status === 'review' && (
        <div className="taskdecision">
          <h4>{t('Your decision')}</h4>
          {task.criteria && <p>{t('Check the result against the acceptance criterion.')}</p>}
          <MarkdownEditor label={t('What to change')} rows={3} value={feedback} onChange={setFeedback} disabled={busy}
            placeholder={t('What to change? The assignee gets this comment.')} />
          <div className="form-actions">
            <button
              type="button"
              className="btn primary"
              disabled={busy}
              onClick={() => onReview('accept', feedback.trim())}
            >
              <Check size={16} /> {t('Accept the result')}
            </button>
            <button
              type="button"
              className="btn"
              disabled={busy || !feedback.trim()}
              title={feedback.trim() ? '' : t('First write what to change')}
              onClick={() => onReview('request_changes', feedback.trim())}
            >
              <Undo2 size={16} /> {t('Request changes')}
            </button>
          </div>
        </div>
      )}
      <h4>{t('History and work log')}</h4>
      <form className="taskcomment" onSubmit={sendComment}>
        <MarkdownEditor label={t('Comment on the task')} value={comment} onChange={setComment} onSubmit={sendComment}
          disabled={busy} placeholder={t('Add a comment. It goes to the history of the task, and agents see it.')} />
        <button type="submit" className="btn small" disabled={busy || !comment.trim()}>{t('Add a comment')}</button>
      </form>
      <TaskTimeline events={history} />
    </div>
  );
}
