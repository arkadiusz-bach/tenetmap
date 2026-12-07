import React, { useMemo, useState } from 'react';
import { ArrowUpRight, Bot, Check, ListChecks, Pencil, Trash2, Undo2, UserRound } from 'lucide-react';
import { WarnIcon } from './RuleStatus.jsx';
import { QuestionList } from './Questions.jsx';
import Markdown from './Markdown.jsx';
import MarkdownEditor from './MarkdownEditor.jsx';
import TaskTimeline, { duration, workTime } from './TaskTimeline.jsx';
import TaskProposals from './TaskProposals.jsx';
import PullRequests from './PullRequests.jsx';
import { resultPullShown } from './pulls.mjs';
import { anchorAddress } from './system.mjs';
import {
  DateInput,
  DueChip,
  ChecklistEditor,
  LabelChip,
  LabelsInput,
  activeMembers,
  MemberSelect,
  PriorityIcon,
  PrioritySelect,
  SearchPicker,
  elementOptions,
} from './TaskFields.jsx';
import { PRIORITY_NAMES, projectLabels } from './taskBoard.mjs';
import {
  REVIEW_STAGES,
  VERDICTS,
  currentReview,
  WORK_FILTERS,
  elementName,
  filterTasks,
  groupByOwner,
  memberByName,
  proposalForRevision,
  questionsFor,
  safeUrl,
  taskHistory,
  waitsFor,
} from './team.mjs';
import { language, t, tn } from './i18n.mjs';
import './team.css';

// Who should accept the result is information for the team; the app does not enforce it, any person in the app
// accepts (decision of the owner, task T-22).
const REVIEWER_HINT = t('Information for the team: who should accept the result. The app does not enforce it; any person working in the app can accept the result or return the task. Agents cannot.');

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
// pulls is what the server read about the project's pull requests on GitHub (`pulls` of /api/state).
export function TaskModal({ task, project, members, me, busy, request, pulls = null, onQuestion, onFocusElement, onProposal, onClose }) {
  const live = project.tasks.find((item) => item.id === task.id);
  const [editing, setEditing] = useState(false);
  if (!live) return <p className="muted">{t('This task no longer exists.')}</p>;
  if (editing)
    return (
      <TaskEditor
        task={live}
        project={project}
        members={members}
        busy={busy}
        onCancel={() => setEditing(false)}
        onSave={async (values) => {
          const saved = await request({ action: 'edit', task_id: live.id, values, expected_updated_at: live.updated_at });
          if (saved) setEditing(false);
        }}
        onDelete={async () => {
          if (!window.confirm(t('Delete the task “{label}”? Its history stays in the project history.', { label: live.label })))
            return;
          const deleted = await request({ action: 'delete', task_id: live.id, expected_updated_at: live.updated_at });
          if (deleted) onClose?.();
        }}
      />
    );
  return (
    <TaskDetail
      onEdit={() => setEditing(true)}
      task={live}
      project={project}
      members={members}
      me={me}
      busy={busy}
      onReview={(decision, feedback) =>
        request({ action: 'review', task_id: live.id, decision, feedback, expected_updated_at: live.updated_at })
      }
      onComment={(comment, replyTo) =>
        request({ action: 'comment', task_id: live.id, comment, ...(replyTo ? { reply_to: replyTo } : {}) })
      }
      request={request}
      pulls={pulls}
      onQuestion={onQuestion}
      onFocusElement={onFocusElement}
      onProposal={onProposal}
    />
  );
}

function TaskDetail({ task, project, members, me, busy, onEdit, onReview, onComment, request, pulls, onQuestion, onFocusElement, onProposal }) {
  const [replyTo, setReplyTo] = useState(null);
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
    const saved = await onComment(text, replyTo?.comment_id);
    if (saved) {
      setComment('');
      setReplyTo(null);
    }
  }
  const commentActions = request && {
    reply(e) {
      setReplyTo(e);
      document.querySelector('.taskcomment .ProseMirror')?.focus();
    },
    edit: (e, text) => request({ action: 'edit_comment', task_id: task.id, comment_id: e.comment_id, comment: text }),
    remove(e) {
      if (window.confirm(t('Delete this comment? Replies to it stay.')))
        request({ action: 'delete_comment', task_id: task.id, comment_id: e.comment_id });
    },
  };
  const mentionable = activeMembers(members).filter((m) => m.name !== me);
  return (
    <div className="taskdetail">
      <div className="taskhead">
        <TaskStatus value={task.status} />
        <Flags task={task} me={me} />
        <code>{task.id}</code>
        {onEdit && (
          <button type="button" className="btn small taskedit-btn" onClick={onEdit} disabled={busy}>
            <Pencil size={14} aria-hidden="true" /> {t('Edit')}
          </button>
        )}
      </div>
      <h3>{task.label}</h3>
      {(task.priority || task.labels?.length > 0 || task.due || task.start) && (
        <div className="taskmarks">
          {task.start && <span className="taskprio">{t('Starts {date}', { date: task.start })}</span>}
          <DueChip task={task} />
          {task.priority && (
            <span className="taskprio">
              <PriorityIcon value={task.priority} /> {PRIORITY_NAMES[task.priority] || task.priority}
            </span>
          )}
          {(task.labels || []).map((name) => <LabelChip key={name} name={name} />)}
        </div>
      )}
      <dl className="taskfacts">
        <dt>{t('Assignee')}</dt>
        <dd>
          <Person name={task.owner} members={members} />
        </dd>
        <dt title={REVIEWER_HINT}>{t('Accepts the result')}</dt>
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
      <TaskProposals task={task} busy={busy} request={request} />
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
      {task.checklist?.length > 0 && (
        <Checklist items={task.checklist} busy={busy}
          onCheck={request && ((item, done) => request({ action: 'check', task_id: task.id, item_id: item.id, done }))} />
      )}
      <h4>{t('Map elements')}</h4>
      {task.anchors?.length ? (
        <div className="taskanchors">
          {task.anchors.map((a) => (
            <button type="button" key={a} className="btn small" onClick={() => onFocusElement(a)}>
              <ArrowUpRight size={14} /> {elementName(elements.get(anchorAddress(a)) || { id: a }, labelOf)}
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
      {task.code && <CodeChanges code={task.code} hidePull={resultPullShown(task, pulls?.tasks?.[task.id])} />}
      <PullRequests task={task} summary={pulls} busy={busy} request={request} />
      {task.agent_reviews?.length > 0 && <AgentReviews task={task} />}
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
        {replyTo && (
          <div className="taskreplyto">
            {t('Reply to {name}', { name: replyTo.actor })}
            <button type="button" className="textbtn" onClick={() => setReplyTo(null)}>{t('Cancel')}</button>
          </div>
        )}
        <MarkdownEditor label={t('Comment on the task')} value={comment} onChange={setComment} onSubmit={sendComment}
          disabled={busy} placeholder={t('Add a comment. It goes to the history of the task, and agents see it.')} />
        <div className="taskcomment-row">
          <button type="submit" className="btn small" disabled={busy || !comment.trim()}>
            {replyTo ? t('Reply') : t('Add a comment')}
          </button>
          {mentionable.length > 0 && (
            <select className="taskmention" aria-label={t('Mention someone')} value="" disabled={busy}
              onChange={(e) => e.target.value && setComment((c) => (c && !/\s$/.test(c) ? c + ' ' : c) + '@' + e.target.value + ' ')}>
              <option value="">{t('@ Mention…')}</option>
              {mentionable.map((m) => <option key={m.name} value={m.name}>{m.name}{m.kind === 'agent' ? ' · ' + t('agent') : ''}</option>)}
            </select>
          )}
          <small className="muted">{t('A mentioned agent finds the comment with list_mentions.')}</small>
        </div>
      </form>
      <TaskTimeline events={history} me={me} actions={commentActions} />
    </div>
  );
}

// The owner's form for what a task says and who works on it. Only the changed fields are sent.
// What changed in the code for the result, as the assignee reported it. hidePull leaves the link to the pull
// request out when the section of pull requests shows it with its state.
function CodeChanges({ code, hidePull = false }) {
  const url = hidePull ? undefined : safeUrl(code.pull_request);
  if (!url && !code.commits?.length && !code.summary) return null;
  return (
    <>
      <h4>{t('Changes in code')}</h4>
      <div className="taskcode">
        {url && (
          <a href={url} target="_blank" rel="noreferrer">
            <ArrowUpRight size={13} aria-hidden="true" /> {t('Pull request')}
          </a>
        )}
        {code.commits?.length > 0 && (
          <ul>
            {code.commits.map((line) => {
              const [sha, ...rest] = line.split(' ');
              return <li key={line}><code>{sha}</code> {rest.join(' ')}</li>;
            })}
          </ul>
        )}
        {code.summary && <Markdown className="tasktext">{code.summary}</Markdown>}
      </div>
    </>
  );
}

// Reviews of agents the people run themselves: the newest of each stage, older ones in the history.
function AgentReviews({ task }) {
  const latest = ['result', 'plan']
    .map((stage) => [...task.agent_reviews].reverse().find((review) => review.stage === stage))
    .filter(Boolean);
  const current = currentReview(task);
  return (
    <>
      <h4>{t('Agent review')}</h4>
      {latest.map((review) => (
        <div key={review.stage} className={'taskreview ' + review.verdict + (review === current ? '' : ' old')}>
          <div className="taskreview-head">
            <span className={'verdict ' + review.verdict}>{VERDICTS[review.verdict] || review.verdict}</span>
            <b>{REVIEW_STAGES[review.stage]}</b>
            <small className="muted">
              {review.reviewer} · {new Date(review.time).toLocaleString(language)}
              {review === current ? '' : ' · ' + t('before the last change')}
            </small>
          </div>
          <p>{review.summary}</p>
          {review.findings?.length > 0 && <ul>{review.findings.map((item, i) => <li key={i}>{item}</li>)}</ul>}
        </div>
      ))}
    </>
  );
}

function TaskEditor({ task, project, members, busy, onSave, onCancel, onDelete }) {
  const initial = {
    label: task.label || '',
    description: task.description || '',
    criteria: task.criteria || '',
    owner: task.owner || null,
    reviewer: task.reviewer || null,
    priority: task.priority || null,
    labels: task.labels || [],
    anchors: task.anchors || [],
    depends: task.depends || [],
    checklist: task.checklist || [],
    start: task.start || null,
    due: task.due || null,
  };
  const [form, setForm] = useState(initial);
  const set = (field) => (value) => setForm((f) => ({ ...f, [field]: value }));
  const elements = useMemo(() => elementOptions(project.nodes, project.edges), [project.nodes, project.edges]);
  const others = useMemo(
    () => project.tasks.filter((x) => x.id !== task.id).map((x) => ({ id: x.id, label: x.label || x.id, hint: x.id })),
    [project.tasks, task.id],
  );
  const labels = useMemo(() => projectLabels(project.tasks), [project.tasks]);
  const changed = Object.fromEntries(
    Object.entries(form).filter(([key, value]) => JSON.stringify(value) !== JSON.stringify(initial[key])),
  );
  const valid = form.label.trim() && form.anchors.length > 0;
  return (
    <form
      className="taskeditor"
      onSubmit={(e) => {
        e.preventDefault();
        if (valid && Object.keys(changed).length) onSave(changed);
      }}
    >
      <label className="field">
        {t('Title')}
        <input value={form.label} onChange={(e) => set('label')(e.target.value)} maxLength={300} required autoFocus />
      </label>
      <div className="taskeditor-grid">
        <label className="field">
          {t('Assignee')}
          <MemberSelect value={form.owner} members={members} onChange={set('owner')} label={t('Assignee')} />
        </label>
        <label className="field" title={REVIEWER_HINT}>
          {t('Accepts the result')}
          <MemberSelect value={form.reviewer} members={members} kind="human" onChange={set('reviewer')}
            label={t('Accepts the result')} empty={t('The owner of the project')} />
        </label>
        <label className="field">
          {t('Priority')}
          <PrioritySelect value={form.priority} onChange={set('priority')} />
        </label>
        <label className="field">
          {t('Start')}
          <DateInput value={form.start} max={form.due} onChange={set('start')} label={t('Start')} />
        </label>
        <label className="field">
          {t('Due')}
          <DateInput value={form.due} min={form.start} onChange={set('due')} label={t('Due')} />
        </label>
      </div>
      <div className="field">
        {t('Labels')}
        <LabelsInput value={form.labels} onChange={set('labels')} suggestions={labels} />
      </div>
      <div className="field">
        {t('Description')}
        <MarkdownEditor label={t('Description')} rows={5} value={form.description} onChange={set('description')}
          placeholder={t('What to do. Agents read it before they start.')} />
      </div>
      <div className="field">
        {t('Acceptance criterion')}
        <MarkdownEditor label={t('Acceptance criterion')} rows={3} value={form.criteria} onChange={set('criteria')}
          placeholder={t('When the result is good enough to accept.')} />
      </div>
      <div className="field">
        {t('Checklist')}
        <ChecklistEditor value={form.checklist} onChange={set('checklist')} />
      </div>
      <div className="field">
        {t('Map elements')}
        <SearchPicker options={elements} value={form.anchors} onChange={set('anchors')} label={t('Map elements')}
          placeholder={t('Find a step or an arrow')} />
        {!form.anchors.length && <small className="muted">{t('A task needs at least one place on the map.')}</small>}
      </div>
      <div className="field">
        {t('Requires the tasks')}
        <SearchPicker options={others} value={form.depends} onChange={set('depends')} label={t('Requires the tasks')}
          placeholder={t('Find a task')} />
      </div>
      <div className="form-actions taskeditor-actions">
        <button type="submit" className="btn primary" disabled={busy || !valid || !Object.keys(changed).length}>
          <Check size={16} /> {t('Save')}
        </button>
        <button type="button" className="btn" onClick={onCancel}>
          {t('Cancel')}
        </button>
        <button type="button" className="btn danger" disabled={busy} onClick={onDelete}>
          <Trash2 size={16} /> {t('Delete the task')}
        </button>
      </div>
    </form>
  );
}

// Steps of the work. The owner ticks them here, the assignee over MCP (check_item).
function Checklist({ items, busy, onCheck }) {
  const done = items.filter((item) => item.done).length;
  return (
    <>
      <h4 className="taskchecklist-head">
        <ListChecks size={15} aria-hidden="true" /> {t('Checklist')}
        <span className="muted">{done}/{items.length}</span>
      </h4>
      <div className="taskprogress" aria-hidden="true"><i style={{ width: (100 * done) / items.length + '%' }} /></div>
      <ul className="taskchecklist">
        {items.map((item) => (
          <li key={item.id} className={item.done ? 'done' : ''}>
            <label>
              <input type="checkbox" checked={item.done} disabled={busy || !onCheck}
                onChange={(e) => onCheck(item, e.target.checked)} />
              <span>{item.text}</span>
            </label>
          </li>
        ))}
      </ul>
    </>
  );
}
