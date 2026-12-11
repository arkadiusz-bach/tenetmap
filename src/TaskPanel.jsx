import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowUpRight,
  AtSign,
  Paperclip,
  Bot,
  CalendarDays,
  Check,
  CheckCheck,
  Clock,
  Copy,
  Flag,
  Gauge,
  GitBranch,
  IterationCcw,
  ListChecks,
  ListTree,
  MapPin,
  MessageSquare,
  Milestone,
  Pencil,
  Plus,
  Send,
  ShieldCheck,
  Tag,
  Trash2,
  Undo2,
  UserRound,
} from 'lucide-react';
import { WarnIcon } from './RuleStatus.jsx';
import { QuestionList } from './Questions.jsx';
import Markdown from './Markdown.jsx';
import MarkdownEditor from './MarkdownEditor.jsx';
import TaskAttachments, { dropTarget, useAttachments } from './TaskAttachments.jsx';
import { attachFiles, filesOf, fileName, uploadingInto } from './attachments.mjs';
import TaskTimeline, { duration, workTime } from './TaskTimeline.jsx';
import TaskProposals from './TaskProposals.jsx';
import { TaskDrafts, useWaitingDrafts } from './SystemPage.jsx';
import PullRequests from './PullRequests.jsx';
import TaskCode from './TaskCode.jsx';
import TaskWork from './TaskWork.jsx';
import { resultPullShown } from './pulls.mjs';
import { anchorAddress } from './system.mjs';
import {
  Avatar,
  DateInput,
  DueChip,
  ChecklistEditor,
  LabelChip,
  LabelsInput,
  activeMembers,
  SearchPicker,
  elementOptions,
} from './TaskFields.jsx';
import { useConfirm } from './shell/ConfirmDialog.jsx';
import Menu from './shell/Menu.jsx';
import MentionBox from './MentionBox.jsx';
import { insertMention } from './textEdits.mjs';
import { parseQuick, projectLabels } from './taskBoard.mjs';
import { isClosed, statusName } from './tasks/status.mjs';
import { commentDraft } from './tasks/commentDraft.mjs';
import { editRequest, editValid, editValues, formChanges, savedVersion } from './tasks/taskWindow.mjs';
import { tabStorage } from './stored.mjs';
import InlineEditor from './tasks/InlineEditor.jsx';
import Relations from './tasks/Relations.jsx';
import {
  AssigneeMenu, CancelForm, CloseForm, ClosedBanner, EstimateMenu, PlanMenu, PriorityMenu, ReviewerMenu, StatusMenu,
} from './tasks/TaskWindowParts.jsx';
import TaskKnowledge from './knowledge/TaskKnowledge.jsx';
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

const when = (time) => (time ? new Date(time).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' }) : '');

function TaskStatus({ value }) {
  return (
    <span className={'status ' + value}>
      <i />
      {statusName(value)}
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

// How many tasks of one assignee the Team work page draws until it is asked for all of them.
const WORK_GROUP_CAP = 50;

// The tasks of one assignee, the first WORK_GROUP_CAP of them until "Show all"; the focus then goes to the first task
// that was not shown, as the button that had it goes away.
function WorkGroup({ name, list, members, me, onOpen }) {
  const [all, setAll] = useState(false);
  const cards = useRef(null);
  const shown = all ? list : list.slice(0, WORK_GROUP_CAP);
  function showAll() {
    setAll(true);
    requestAnimationFrame(() => cards.current?.children[WORK_GROUP_CAP]?.focus());
  }
  return (
    <section className="workgroup">
      <h3>
        <Person name={name} members={members} />
        {name && name === me && <small>{t('You')}</small>}
        <span className="count">{list.length}</span>
      </h3>
      <div className="tasklist" ref={cards}>
        {shown.map((task) => (
          <TaskCard key={task.id} task={task} me={me} members={members} open={() => onOpen(task)} />
        ))}
      </div>
      {shown.length < list.length && (
        <button type="button" className="btn small workgroup-more" onClick={showAll}>
          {t('Show all tasks ({count})', { count: list.length })}
        </button>
      )}
    </section>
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
            {tn('Draft waiting for your review:', 'Drafts waiting for your review:', drafts)} <b>{drafts}</b>
          </span>
          <button type="button" className="btn small" onClick={onDrafts}>
            {t('Open the proposals')}
          </button>
        </div>
      )}
      {groupByOwner(shown, me).map(([name, list]) => (
        <WorkGroup key={name || '-'} name={name} list={list} members={members} me={me} onOpen={onOpen} />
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
export function TaskModal({ task, project, members, me, busy, request, pulls = null, onQuestion, onFocusElement, onProposal, onClose, onOpenTask }) {
  const live = project.tasks.find((item) => item.id === task.id);
  const [editing, setEditing] = useState(false);
  // The Edit button, which gets the focus back when the Edit form closes.
  const editButton = useRef(null);
  // The question of the Edit form (deleting the task). Its dialog is drawn whatever the window shows, so a question
  // still open when the task goes, or when the form closes, stays to be answered: it never waits unseen and comes
  // back later.
  const [confirmDialog, askToConfirm] = useConfirm();
  let body;
  if (!live) body = <p className="muted">{t('This task no longer exists.')}</p>;
  else if (editing)
    body = (
      <TaskEditor
        task={live}
        project={project}
        members={members}
        me={me}
        busy={busy}
        returnTo={editButton}
        onCancel={() => setEditing(false)}
        onSave={async (values, version) => {
          const saved = await request({ action: 'edit', task_id: live.id, values, expected_updated_at: version });
          if (saved) setEditing(false);
          return saved;
        }}
        onDelete={async () => {
          const yes = await askToConfirm({
            title: t('Delete the task “{label}”? Its history stays in the project history.', { label: live.label }),
            confirmLabel: t('Delete the task'),
            danger: true,
          });
          if (!yes) return;
          const deleted = await request({ action: 'delete', task_id: live.id, expected_updated_at: live.updated_at });
          if (deleted) onClose?.();
        }}
      />
    );
  else
    body = (
      <TaskDetail
        onEdit={() => setEditing(true)}
        editRef={editButton}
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
        onOpenTask={onOpenTask}
      />
    );
  return (
    <>
      {body}
      {confirmDialog}
    </>
  );
}

function TaskDetail({ task, project, members, me, busy, onEdit, editRef, onReview, onComment, request, pulls, onQuestion, onFocusElement, onProposal, onOpenTask }) {
  const [replyTo, setReplyTo] = useState(null);
  const [feedback, setFeedback] = useState('');
  // The comment is the draft of this task until it is sent (src/tasks/commentDraft.mjs): the app gives every task a
  // window of its own (the key of TaskModal), which reads the task's draft when it opens.
  const draft = useMemo(() => commentDraft(tabStorage(), project.id, task.id), [project.id, task.id]);
  const [comment, setComment] = useState(() => draft.read());
  // The files of the task (TEN-132): pasted or dropped into the description, a comment or the window.
  const files = useAttachments(project.id, task.id, project.revision);
  // A screenshot pasted or a file dropped into the comment box goes in as GitHub puts it: a place holder at the caret
  // at once, then the Markdown of the file (src/attachments.mjs).
  const commentPicker = useRef(null);
  const [commentRefusal, setCommentRefusal] = useState('');
  function attachToComment(list) {
    setCommentRefusal('');
    const area = commentRef.current;
    attachFiles(list, {
      upload: files.upload,
      update: setComment,
      selection: () => (area ? { start: area.selectionStart, end: area.selectionEnd } : {}),
      onCaret: (caret) => requestAnimationFrame(() => {
        area?.focus();
        area?.setSelectionRange(caret, caret);
      }),
      onError: (err, file) => setCommentRefusal(t('{name} was not attached: {reason}', { name: fileName(file), reason: err.message })),
    });
  }
  useEffect(() => {
    draft.keep(comment);
  }, [draft, comment]);
  const [feedTab, setFeedTab] = useState('all');
  const [newCheck, setNewCheck] = useState('');
  const [newSub, setNewSub] = useState('');
  const [copiedId, setCopiedId] = useState(false);
  const [editingTitle, setEditingTitle] = useState(false);
  const [titleDraft, setTitleDraft] = useState('');
  const [editingDesc, setEditingDesc] = useState(false);
  const [descDraft, setDescDraft] = useState('');
  const [editingCriteria, setEditingCriteria] = useState(false);
  const [criteriaDraft, setCriteriaDraft] = useState('');
  const [canceling, setCanceling] = useState(false);
  const [closing, setClosing] = useState(false);
  // a change of the task's diagrams that waits for a decision keeps the task open (TEN-72)
  const waiting = useWaitingDrafts(project.id, task.id);
  const waitingText = tn('A change of the diagrams waits for your decision below: approve or reject it before the task is closed.',
    '{count} changes of the diagrams wait for your decision below: approve or reject them before the task is closed.', waiting.length);
  const closeButton = useRef(null);
  const feedRef = useRef(null);
  const commentRef = useRef(null);
  // What opened each inline editor, which gets the focus back when the editor closes; and the decision on a result,
  // where the status menu's "In progress" of a result in To review leads.
  const statusButton = useRef(null);
  const titleButton = useRef(null);
  const titleClosed = useRef(true);
  const descOpener = useRef(null);
  const criteriaOpener = useRef(null);
  const decisionRef = useRef(null);
  // The menu of the people to mention in a comment, and the caret the comment box takes once the mention is in.
  const [mentioning, setMentioning] = useState(false);
  const mentionButton = useRef(null);
  const mentionCaret = useRef(null);
  const [confirmDialog, askToConfirm] = useConfirm();

  useLayoutEffect(() => {
    const area = commentRef.current;
    const next = mentionCaret.current;
    if (!area || !next || area.value !== next.text) return;
    mentionCaret.current = null;
    area.setSelectionRange(next.caret, next.caret);
  }, [comment]);

  useEffect(() => {
    setReplyTo(null);
    titleClosed.current = true;
    setEditingTitle(false);
    setEditingDesc(false);
    setEditingCriteria(false);
    setCanceling(false);
    setClosing(false);
    setNewCheck('');
    setNewSub('');
  }, [task.id]);
  // A task closed elsewhere while the cancel form was open: the form is gone for good, not back after a reopen.
  useEffect(() => {
    if (isClosed(task.status)) {
      setCanceling(false);
      setClosing(false);
    }
  }, [task.status]);

  const elements = useMemo(
    () => new Map([...project.nodes, ...project.edges].map((e) => [e.id, e])),
    [project.nodes, project.edges],
  );
  const labelOf = (id) => elements.get(id)?.label || id;
  const subtasks = project.tasks.filter((x) => x.parent === task.id);
  const allLabels = useMemo(() => projectLabels(project.tasks), [project.tasks]);
  const history = taskHistory(project.history, task.id);
  const questions = questionsFor(project.questions, { taskId: task.id });
  const baseline = Math.max(task.claimed_revision || 0, task.rules_revision || 0);
  const time = workTime(history);
  const commentEvents = history.filter((e) => e.event === 'task_comment');
  const changeEvents = history.filter((e) => e.event !== 'task_comment');
  const shownHistory = feedTab === 'comments' ? commentEvents : feedTab === 'changes' ? changeEvents : history;

  useEffect(() => {
    const el = feedRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [task.id, shownHistory.length, feedTab]);

  async function sendComment(e) {
    e?.preventDefault();
    const text = comment.trim();
    if (!text || busy || uploadingInto(text)) return;
    const saved = await onComment(text, replyTo?.comment_id);
    if (saved) {
      draft.clear();
      setComment('');
      setReplyTo(null);
      if (feedTab === 'changes') setFeedTab('all');
    }
  }
  const quickEdit = (values, version = task.updated_at) =>
    request && request({ action: 'edit', task_id: task.id, values, expected_updated_at: version });
  // The version each inline editor (the title, the description, the criterion) opened at: its save sends that one
  // (savedVersion), so an agent's change made while the person typed is refused rather than overwritten. A refusal
  // keeps the typed text and clears the version: the next save answers the server's message over the newest version.
  const openedAt = useRef({});
  async function saveField(field, values) {
    const saved = await quickEdit(values, savedVersion(openedAt.current[field], task.updated_at));
    if (!saved) openedAt.current[field] = null;
    return saved;
  }
  // A move as the server makes it (team.MoveTask): the status menu offers only what moveAllowed allows, and a refusal
  // that comes anyway (the task changed meanwhile) is the server's message, shown by the window.
  const move = (status, extra = {}) =>
    request && request({ action: 'move', task_id: task.id, status, expected_updated_at: task.updated_at, ...extra });
  function chooseStatus({ status, kind }) {
    if (kind === 'cancel') setCanceling(true);
    else if (kind === 'changes') askForChanges();
    else move(status);
  }
  // A result sent back needs what to change: the decision under the result takes it.
  function askForChanges() {
    const box = decisionRef.current;
    if (!box) return;
    box.scrollIntoView({ block: 'center', behavior: 'smooth' });
    requestAnimationFrame(() => box.querySelector('[contenteditable="true"]')?.focus());
  }
  function openTitle() {
    if (!request || busy) return;
    titleClosed.current = false;
    openedAt.current.title = task.updated_at;
    setTitleDraft(task.label || '');
    setEditingTitle(true);
  }
  // Escape closes the title without saving; the blur of the field that follows saves nothing then.
  function cancelTitle() {
    titleClosed.current = true;
    setEditingTitle(false);
  }
  // The title saves on Enter and when its field loses the focus, and closes once the server took it: a refusal keeps
  // what was typed (the window shows the server's message). titleClosed stops a second save meanwhile.
  async function saveTitle() {
    if (titleClosed.current) return;
    const next = titleDraft.trim();
    if (!next || next === task.label) {
      cancelTitle();
      return;
    }
    titleClosed.current = true;
    const saved = await saveField('title', { label: next });
    if (saved) setEditingTitle(false);
    else titleClosed.current = false;
  }
  function openDesc() {
    if (!request || busy) return;
    openedAt.current.description = task.updated_at;
    setDescDraft(task.description || '');
    setEditingDesc(true);
  }
  function openCriteria() {
    if (!request || busy) return;
    openedAt.current.criteria = task.updated_at;
    setCriteriaDraft(task.criteria || '');
    setEditingCriteria(true);
  }
  async function saveDesc() {
    const next = descDraft.trim();
    const saved = await saveField('description', { description: next || null });
    if (saved) setEditingDesc(false);
  }
  async function saveCriteria() {
    const next = criteriaDraft.trim();
    const saved = await saveField('criteria', { criteria: next || null });
    if (saved) setEditingCriteria(false);
  }
  async function addChecklistItem(e) {
    e.preventDefault();
    const text = newCheck.trim();
    if (!text || busy || !request) return;
    const saved = await request({ action: 'add_checklist_items', task_id: task.id, items: [text] });
    if (saved) setNewCheck('');
  }
  async function addSubtask(e) {
    e.preventDefault();
    const parsed = parseQuick(newSub, members);
    if (!parsed.label || busy || !request) return;
    const body = { action: 'create', parent: task.id, anchors: task.anchors || [], label: parsed.label };
    if (parsed.owner) body.owner = parsed.owner;
    if (parsed.priority) body.priority = parsed.priority;
    if (parsed.labels.length) body.labels = parsed.labels;
    const saved = await request(body);
    if (saved) setNewSub('');
  }
  const commentActions = request && {
    reply(e) {
      setReplyTo(e);
      commentRef.current?.focus();
    },
    edit: (e, text) => request({ action: 'edit_comment', task_id: task.id, comment_id: e.comment_id, comment: text }),
    attach: files.upload,
    async remove(e) {
      const yes = await askToConfirm({
        title: t('Delete this comment? Replies to it stay.'),
        confirmLabel: t('Delete'),
        danger: true,
      });
      if (yes) request({ action: 'delete_comment', task_id: task.id, comment_id: e.comment_id });
    },
  };
  const mentionable = activeMembers(members).filter((m) => m.name !== me);
  // A person picked in the mention menu: @name at the caret of the comment box, which gets the focus back.
  function mention(name) {
    const area = commentRef.current;
    const at = area ? [area.selectionStart, area.selectionEnd] : [comment.length, comment.length];
    const next = insertMention(comment, at[0], at[1], name);
    mentionCaret.current = next;
    setComment(next.text);
    area?.focus();
  }
  const subDone = subtasks.filter((x) => x.status === 'done').length;
  const checkItems = task.checklist || [];
  const checkDone = checkItems.filter((item) => item.done).length;

  function copyId() {
    navigator.clipboard?.writeText(task.id).then(() => {
      setCopiedId(true);
      setTimeout(() => setCopiedId(false), 1400);
    }, () => {});
  }

  return (
    <div className="taskdetail tasksplit">
      <div className="taskmain" {...dropTarget(files, Boolean(request))}>
        <div className="cu-toprow">
          {request ? (
            <StatusMenu task={task} tasks={project.tasks} busy={busy} buttonRef={statusButton} onChoose={chooseStatus} />
          ) : (
            <TaskStatus value={task.status} />
          )}
          <button type="button" className="cu-idbtn" onClick={copyId} title={t('Copy')}>
            <code>{task.id}</code>
            {copiedId ? <Check size={11} aria-hidden="true" /> : <Copy size={11} aria-hidden="true" />}
          </button>
          <Flags task={task} me={me} />
          {onEdit && (
            <button ref={editRef} type="button" className="cu-ghostbtn taskedit-btn" aria-disabled={busy || undefined}
              onClick={() => !busy && onEdit()}>
              <Pencil size={13} aria-hidden="true" /> {t('Edit')}
            </button>
          )}
          {request && !isClosed(task.status) && (
            <button ref={closeButton} type="button" className="cu-ghostbtn taskclose-btn" aria-disabled={busy || waiting.length > 0 || undefined}
              aria-expanded={closing} title={waiting.length ? waitingText : t('Closes the task as done with a result you write, whatever its state.')}
              onClick={() => !busy && !waiting.length && setClosing((open) => !open)}>
              <CheckCheck size={13} aria-hidden="true" /> {t('Close with a result')}
            </button>
          )}
        </div>

        {canceling && request && !isClosed(task.status) && (
          <CancelForm task={task} tasks={project.tasks} busy={busy} returnTo={statusButton}
            onSubmit={({ reason, duplicateOf }) =>
              move('canceled', { feedback: reason, ...(duplicateOf ? { duplicate_of: duplicateOf } : {}) })}
            onClose={() => setCanceling(false)} />
        )}
        {closing && request && !isClosed(task.status) && (
          <CloseForm busy={busy} returnTo={closeButton}
            onSubmit={(result) =>
              request({ action: 'close', task_id: task.id, result, expected_updated_at: task.updated_at })}
            onClose={() => setClosing(false)} />
        )}
        <ClosedBanner task={task} tasks={project.tasks} history={project.history} busy={busy}
          onReopen={request ? async (status) => {
            // The strip goes with the reopen: the focus goes to the status, which stays.
            if (await move(status)) statusButton.current?.focus();
          } : null} onOpenTask={onOpenTask} />

        {editingTitle ? (
          <InlineEditor onCancel={cancelTitle} returnTo={titleButton} dirty={titleDraft.trim() !== (task.label || '')}>
            <input
              className="cu-title-input"
              value={titleDraft}
              maxLength={300}
              aria-label={t('Title')}
              onChange={(e) => setTitleDraft(e.target.value)}
              onBlur={(e) => {
                // The focus gone to the editor's own question (Escape with a changed title) saves nothing.
                if (!e.currentTarget.parentElement?.contains(e.relatedTarget)) saveTitle();
              }}
              onKeyDown={(e) => {
                if (e.key === 'Enter') { e.preventDefault(); saveTitle(); }
              }}
            />
          </InlineEditor>
        ) : request ? (
          <h3 className="cu-title editable">
            <button ref={titleButton} type="button" className="tw-title-btn" onClick={openTitle}>
              {task.label}
            </button>
          </h3>
        ) : (
          <h3 className="cu-title">{task.label}</h3>
        )}

        <div className="cu-props">
          <div className="cu-prop">
            <span className="cu-prop-label"><UserRound size={13} aria-hidden="true" /> {t('Assignee')}</span>
            <div className="cu-prop-val">
              <AssigneeMenu value={task.owner} members={members} busy={busy}
                onChange={request ? (owner) => quickEdit({ owner }) : null} />
            </div>
          </div>

          <div className="cu-prop">
            <span className="cu-prop-label"><Flag size={13} aria-hidden="true" /> {t('Priority')}</span>
            <div className="cu-prop-val">
              <PriorityMenu value={task.priority} busy={busy}
                onChange={request ? (priority) => quickEdit({ priority }) : null} />
            </div>
          </div>

          <div className="cu-prop">
            <span className="cu-prop-label"><CalendarDays size={13} aria-hidden="true" /> {t('Due')}</span>
            <div className="cu-prop-val">
              {request ? (
                <DateInput value={task.due} min={task.start} label={t('Due')} disabled={busy}
                  onChange={(due) => quickEdit({ due })} />
              ) : (
                <span>{task.due || '—'}</span>
              )}
              {task.due && <DueChip task={task} />}
            </div>
          </div>

          <div className="cu-prop">
            <span className="cu-prop-label"><Gauge size={13} aria-hidden="true" /> {t('Estimate')}</span>
            <div className="cu-prop-val">
              <EstimateMenu value={task.estimate} busy={busy}
                onChange={request ? (estimate) => quickEdit({ estimate }) : null} />
            </div>
          </div>

          <div className="cu-prop">
            <span className="cu-prop-label"><IterationCcw size={13} aria-hidden="true" /> {t('Iteration')}</span>
            <div className="cu-prop-val">
              <PlanMenu project={project} field="cycle" value={task.cycle} busy={busy}
                onChange={request ? (cycle) => quickEdit({ cycle }) : null} />
            </div>
          </div>

          <div className="cu-prop">
            <span className="cu-prop-label"><Milestone size={13} aria-hidden="true" /> {t('Milestone')}</span>
            <div className="cu-prop-val">
              <PlanMenu project={project} field="milestone" value={task.milestone} busy={busy}
                onChange={request ? (milestone) => quickEdit({ milestone }) : null} />
            </div>
          </div>

          <div className="cu-prop">
            <span className="cu-prop-label" title={REVIEWER_HINT}><ShieldCheck size={13} aria-hidden="true" /> {t('Accepts the result')}</span>
            <div className="cu-prop-val">
              <ReviewerMenu value={task.reviewer} members={members} me={me} busy={busy}
                onChange={request ? (reviewer) => quickEdit({ reviewer }) : null} />
            </div>
          </div>

          <div className="cu-prop cu-prop-wide">
            <span className="cu-prop-label"><Tag size={13} aria-hidden="true" /> {t('Labels')}</span>
            <div className="cu-prop-val cu-labels-wrap">
              {request ? (
                <LabelsInput value={task.labels || []} suggestions={allLabels} disabled={busy}
                  onChange={(labels) => quickEdit({ labels })} />
              ) : (
                (task.labels || []).length
                  ? (task.labels || []).map((name) => <LabelChip key={name} name={name} />)
                  : <span className="muted">—</span>
              )}
            </div>
          </div>

          <div className="cu-prop cu-prop-wide">
            <span className="cu-prop-label"><MapPin size={13} aria-hidden="true" /> {t('System elements')}</span>
            <div className="cu-prop-val cu-anchors-wrap">
              {task.anchors?.length ? (
                task.anchors.map((a) => (
                  <button type="button" key={a} className="cu-anchor-pill" onClick={() => onFocusElement(a)}>
                    <span>{elementName(elements.get(anchorAddress(a)) || { id: a }, labelOf)}</span>
                    <ArrowUpRight size={12} aria-hidden="true" />
                  </button>
                ))
              ) : (
                <span className="muted">{t('The task is not pinned to the System.')}</span>
              )}
            </div>
          </div>

          <div className="cu-prop cu-prop-wide">
            <span className="cu-prop-label"><GitBranch size={13} aria-hidden="true" /> {t('Code')}</span>
            <TaskCode task={task} projectId={project.id} busy={busy} onSave={request ? (values) => quickEdit(values) : null}
              subtasks={(project.tasks || []).filter((x) => x.parent === task.id && !x.deleted_at).map((x) => String(x.id))} />
          </div>

          <TaskWork task={task} projectId={project.id} />

          {(time.activeMinutes > 0 || time.reportedMinutes > 0 || time.running || task.created_by || task.claimed_revision || task.rules_revision || task.accepted_by) && (
            <div className="cu-prop cu-prop-wide cu-prop-meta">
              <span className="cu-prop-label"><Clock size={13} aria-hidden="true" /> {t('Details')}</span>
              <div className="cu-meta-line">
                {task.created_by && <span>{t('Created by')}: <b>{task.created_by}</b></span>}
                {(time.activeMinutes > 0 || time.reportedMinutes > 0 || time.running) && (
                  <span>
                    {time.running
                      ? t('{duration} in progress (still running)', { duration: duration(time.activeMinutes) })
                      : t('{duration} in progress', { duration: duration(time.activeMinutes) })}
                    {time.reportedMinutes > 0 && ' · ' + t('{duration} by the work log', { duration: duration(time.reportedMinutes) })}
                  </span>
                )}
                {(task.claimed_revision || task.rules_revision) && (
                  <span>
                    {t('Assumptions')}:{' '}
                    {task.claimed_revision ? t('r{revision} when claimed', { revision: task.claimed_revision }) : ''}
                    {task.claimed_revision && task.rules_revision ? ' · ' : ''}
                    {task.rules_revision ? t('r{revision} at the result', { revision: task.rules_revision }) : ''}
                  </span>
                )}
                {task.accepted_by && <span>{t('Accepted by')}: <b>{task.accepted_by}</b> · {when(task.accepted_at)}</span>}
              </div>
            </div>
          )}
        </div>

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
        {waiting.length > 0 && !isClosed(task.status) && (
          <p className="task-waiting" role="status">{waitingText}</p>
        )}
        <TaskDrafts pid={project.id} task={task} />

        <section className="cu-section">
          {editingDesc ? (
            <InlineEditor className="cu-inline-edit" onCancel={() => setEditingDesc(false)} returnTo={descOpener}
              dirty={descDraft.trim() !== (task.description || '').trim()}>
              <MarkdownEditor label={t('Description')} rows={5} value={descDraft} onChange={setDescDraft} onAttach={files.upload}
                disabled={busy} placeholder={t('What to do. Agents read it before they start.')} />
              <div className="cu-inline-actions">
                <button type="button" className="btn small primary" disabled={busy} onClick={saveDesc}>{t('Save')}</button>
                <button type="button" className="btn small" onClick={() => setEditingDesc(false)}>{t('Cancel')}</button>
              </div>
            </InlineEditor>
          ) : task.description ? (
            <div className={'cu-desc' + (request ? ' editable tw-editable' : '')} onClick={openDesc}>
              {request && (
                <button ref={descOpener} type="button" className="tw-edit-corner" aria-label={t('Edit the description')}
                  title={t('Edit the description')}
                  onClick={(e) => {
                    e.stopPropagation();
                    openDesc();
                  }}>
                  <Pencil size={13} aria-hidden="true" />
                </button>
              )}
              <Markdown className="tasktext">{task.description}</Markdown>
            </div>
          ) : request ? (
            <button ref={descOpener} type="button" className="cu-desc-empty" disabled={busy} onClick={openDesc}>
              {t('Add a description…')}
            </button>
          ) : null}

          {editingCriteria ? (
            <InlineEditor className="cu-inline-edit cu-criteria-edit" onCancel={() => setEditingCriteria(false)}
              returnTo={criteriaOpener} dirty={criteriaDraft.trim() !== (task.criteria || '').trim()}>
              <label className="cu-sublabel">{t('Acceptance criterion')}</label>
              <MarkdownEditor label={t('Acceptance criterion')} rows={3} value={criteriaDraft} onChange={setCriteriaDraft} onAttach={files.upload}
                disabled={busy} placeholder={t('When the result is good enough to accept.')} />
              <div className="cu-inline-actions">
                <button type="button" className="btn small primary" disabled={busy} onClick={saveCriteria}>{t('Save')}</button>
                <button type="button" className="btn small" onClick={() => setEditingCriteria(false)}>{t('Cancel')}</button>
              </div>
            </InlineEditor>
          ) : task.criteria ? (
            <div className={'cu-criteria' + (request ? ' editable tw-editable' : '')} onClick={openCriteria}>
              {request && (
                <button ref={criteriaOpener} type="button" className="tw-edit-corner"
                  aria-label={t('Edit the acceptance criterion')} title={t('Edit the acceptance criterion')}
                  onClick={(e) => {
                    e.stopPropagation();
                    openCriteria();
                  }}>
                  <Pencil size={13} aria-hidden="true" />
                </button>
              )}
              <span className="cu-sublabel">{t('Acceptance criterion')}</span>
              <Markdown className="tasktext">{task.criteria}</Markdown>
            </div>
          ) : request ? (
            <button ref={criteriaOpener} type="button" className="cu-add-link" disabled={busy} onClick={openCriteria}>
              <Plus size={13} aria-hidden="true" /> {t('Add acceptance criterion')}
            </button>
          ) : null}
        </section>

        <TaskAttachments files={files} canEdit={Boolean(request)} busy={busy} />

        {(subtasks.length > 0 || request) && (
          <section className="cu-card">
            <div className="cu-card-head">
              <h4>
                <ListTree size={14} aria-hidden="true" /> {t('Subtasks')}
                {subtasks.length > 0 && <span className="cu-count">{subDone}/{subtasks.length}</span>}
              </h4>
              {subtasks.length > 0 && (
                <div className="cu-bar" aria-hidden="true">
                  <i style={{ width: (100 * subDone) / subtasks.length + '%' }} />
                </div>
              )}
            </div>
            {subtasks.length > 0 && (
              <ul className="cu-table">
                {subtasks.map((sub) => (
                  <li key={sub.id} className={sub.status === 'done' ? 'done' : ''}>
                    <i className={'cu-dot ' + sub.status} aria-hidden="true" />
                    <button type="button" className="cu-row-open" onClick={() => onOpenTask?.(sub)}>
                      <span className="cu-row-title">{sub.label || sub.id}</span>
                      <code>{sub.id}</code>
                    </button>
                    <Avatar name={sub.owner} members={members} size={20} />
                    <TaskStatus value={sub.status} />
                  </li>
                ))}
              </ul>
            )}
            {request && (
              <form className="cu-row-add" onSubmit={addSubtask}>
                <Plus size={14} aria-hidden="true" />
                <input
                  value={newSub}
                  disabled={busy}
                  maxLength={300}
                  aria-label={t('Add a subtask')}
                  placeholder={t('Add a subtask… (#label @person !high)')}
                  onChange={(e) => setNewSub(e.target.value)}
                />
                {newSub.trim() && (
                  <button type="submit" className="btn small primary" disabled={busy}>{t('Add')}</button>
                )}
              </form>
            )}
          </section>
        )}

        {(checkItems.length > 0 || request) && (
          <section className="cu-card">
            <div className="cu-card-head">
              <h4>
                <ListChecks size={14} aria-hidden="true" /> {t('Checklist')}
                {checkItems.length > 0 && <span className="cu-count">{checkDone}/{checkItems.length}</span>}
              </h4>
              {checkItems.length > 0 && (
                <div className="cu-bar" aria-hidden="true">
                  <i style={{ width: (100 * checkDone) / checkItems.length + '%' }} />
                </div>
              )}
            </div>
            {checkItems.length > 0 && (
              <ul className="cu-checklist">
                {checkItems.map((item) => (
                  <li key={item.id} className={item.done ? 'done' : ''}>
                    <label>
                      <input type="checkbox" checked={item.done} disabled={busy || !request}
                        onChange={(e) => request({ action: 'check', task_id: task.id, item_id: item.id, done: e.target.checked })} />
                      <span>{item.text}</span>
                    </label>
                  </li>
                ))}
              </ul>
            )}
            {request && (
              <form className="cu-row-add" onSubmit={addChecklistItem}>
                <Plus size={14} aria-hidden="true" />
                <input
                  value={newCheck}
                  disabled={busy}
                  maxLength={240}
                  aria-label={t('Add a checklist item')}
                  placeholder={t('Add a checklist item…')}
                  onChange={(e) => setNewCheck(e.target.value)}
                />
                {newCheck.trim() && (
                  <button type="submit" className="btn small primary" disabled={busy}>{t('Add')}</button>
                )}
              </form>
            )}
          </section>
        )}

        <TaskKnowledge project={project} task={task} />

        <Relations task={task} project={project} busy={busy} request={request} onOpenTask={onOpenTask} />

        {task.note && (
          <section className="tasksection">
            <h4>{t('Note of the assignee')}</h4>
            <Markdown className="tasktext">{task.note}</Markdown>
          </section>
        )}
        {questions.length > 0 && (
          <section className="tasksection">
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
          </section>
        )}
        {task.review_feedback && (
          <section className="tasksection">
            <h4>{t('Request for changes')}</h4>
            <Markdown className="tasktext taskfeedback">{task.review_feedback}</Markdown>
          </section>
        )}
        {task.result && (
          <section className="tasksection">
            <h4>{t('Result')}</h4>
            <Markdown className="tasktext taskresult">{task.result}</Markdown>
          </section>
        )}
        {task.code && <CodeChanges code={task.code} hidePull={resultPullShown(task, pulls?.tasks?.[task.id])} />}
        <PullRequests task={task} summary={pulls} busy={busy} request={request} />
        {task.agent_reviews?.length > 0 && <AgentReviews task={task} />}
        {task.status === 'review' && (
          <div className="taskdecision" ref={decisionRef}>
            <h4>{t('Your decision')}</h4>
            {task.criteria && <p>{t('Check the result against the acceptance criterion.')}</p>}
            <MarkdownEditor label={t('What to change')} rows={3} value={feedback} onChange={setFeedback} disabled={busy}
              placeholder={t('What to change? The assignee gets this comment.')} />
            <div className="form-actions">
              <button
                type="button"
                className="btn primary"
                disabled={busy || waiting.length > 0}
                title={waiting.length ? waitingText : undefined}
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
      </div>

      <aside className="taskside" aria-label={t('Activity')}>
        <div className="taskside-head">
          <h4>
            <MessageSquare size={14} aria-hidden="true" /> {t('Activity')}
          </h4>
          <div className="taskside-tabs" role="tablist" aria-label={t('Activity')}>
            <button type="button" role="tab" aria-selected={feedTab === 'all'}
              className={feedTab === 'all' ? 'sel' : ''} onClick={() => setFeedTab('all')}>
              {t('All')} <b>{history.length}</b>
            </button>
            <button type="button" role="tab" aria-selected={feedTab === 'comments'}
              className={feedTab === 'comments' ? 'sel' : ''} onClick={() => setFeedTab('comments')}>
              {t('Comments')} <b>{commentEvents.length}</b>
            </button>
            <button type="button" role="tab" aria-selected={feedTab === 'changes'}
              className={feedTab === 'changes' ? 'sel' : ''} onClick={() => setFeedTab('changes')}>
              {t('History')} <b>{changeEvents.length}</b>
            </button>
          </div>
        </div>
        <div className="taskside-feed" ref={feedRef}>
          <TaskTimeline events={shownHistory} limit={60} me={me} members={members} actions={commentActions} variant="chat" />
        </div>
        <form className="cu-composer" onSubmit={sendComment}>
          {replyTo && (
            <div className="cu-composer-reply">
              <span>{t('Reply to {name}', { name: replyTo.actor })}</span>
              <button type="button" className="textbtn" onClick={() => setReplyTo(null)}>{t('Cancel')}</button>
            </div>
          )}
          <div className="cu-composer-box">
            <MentionBox
              textareaRef={commentRef}
              rows={2}
              value={comment}
              disabled={busy}
              aria-label={t('Comment on the task')}
              placeholder={t('Write a comment…')}
              people={mentionable}
              names={activeMembers(members).map((m) => m.name)}
              members={members}
              onChange={setComment}
              onPaste={(e) => {
                const list = filesOf(e.clipboardData);
                if (!list.length || !request) return;
                e.preventDefault();
                attachToComment(list);
              }}
              onDrop={(e) => {
                const list = filesOf(e.dataTransfer);
                if (!list.length || !request) return;
                e.preventDefault();
                attachToComment(list);
              }}
              onKeyDown={(e) => {
                if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
                  e.preventDefault();
                  sendComment();
                }
              }}
            />
            <div className="cu-composer-bar">
              {mentionable.length > 0 && (
                <button ref={mentionButton} type="button" className="cu-mention-btn" aria-label={t('Mention someone')}
                  title={t('A mentioned agent finds the comment with list_mentions.')} aria-haspopup="menu"
                  aria-expanded={mentioning} aria-disabled={busy || undefined}
                  onClick={() => setMentioning((open) => !open && !busy)}>
                  <AtSign size={13} aria-hidden="true" /> {t('Mention')}
                </button>
              )}
              {mentioning && (
                <Menu anchor={mentionButton.current} title={t('Mention someone')} search
                  items={mentionable.map((m) => ({
                    id: m.name,
                    value: m.name,
                    label: m.name,
                    hint: m.kind === 'agent' ? t('agent') : undefined,
                    icon: <span className="tw-menu-icon" aria-hidden="true"><Avatar name={m.name} members={members} size={14} /></span>,
                  }))}
                  onSelect={(item) => mention(item.value)}
                  onClose={() => setMentioning(false)} />
              )}
              {request && (
                <>
                  <button type="button" className="cu-mention-btn" disabled={busy}
                    aria-label={t('Attach a file or a screenshot (you can also paste or drop one)')}
                    title={t('Attach a file or a screenshot (you can also paste or drop one)')}
                    onClick={() => commentPicker.current?.click()}>
                    <Paperclip size={13} aria-hidden="true" /> {t('Attach')}
                  </button>
                  <input ref={commentPicker} type="file" multiple hidden tabIndex={-1} aria-hidden="true"
                    accept="image/png,image/jpeg,image/gif,image/webp,application/pdf,.txt,.md,.log,.json,.csv,.yaml,.yml,.diff,.patch"
                    onChange={(e) => {
                      const list = Array.from(e.target.files || []);
                      e.target.value = '';
                      if (list.length) attachToComment(list);
                    }} />
                </>
              )}
              <span className="cu-composer-hint">Ctrl+Enter</span>
              <button type="submit" className="cu-send-btn" disabled={busy || !comment.trim() || uploadingInto(comment)}
                title={uploadingInto(comment) ? t('Wait until the files are attached') : undefined}>
                <Send size={13} aria-hidden="true" /> {replyTo ? t('Reply') : t('Send')}
              </button>
            </div>
          </div>
          {commentRefusal && <p className="cu-composer-refusal" role="alert">{commentRefusal}</p>}
        </form>
      </aside>
      {confirmDialog}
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

// The window's Edit form. The people and the priority are the menus of the window's properties grid
// (src/tasks/TaskWindowParts.jsx); me is the owner of the project, who accepts the result when no one else is set.
// The form holds the task as it opened (base, src/tasks/taskWindow.mjs): Save sends what the person changed against it,
// under its version, so a change an agent made meanwhile is neither sent back with its old value nor overwritten
// without a word; the server refuses the save, the window shows its message, and the form keeps the person's changes
// for their next Save (onSave resolves to whether the task took them).
export function TaskEditor({ task, project, members, me, busy, returnTo, onSave, onCancel, onDelete }) {
  const [base, setBase] = useState(() => ({ values: editValues(task), version: task.updated_at }));
  const [form, setForm] = useState(base.values);
  const set = (field) => (value) => setForm((f) => ({ ...f, [field]: value }));
  const elements = useMemo(() => elementOptions(project.nodes, project.edges), [project.nodes, project.edges]);
  const others = useMemo(
    () => project.tasks.filter((x) => x.id !== task.id).map((x) => ({ id: x.id, label: x.label || x.id, hint: x.id })),
    [project.tasks, task.id],
  );
  const labels = useMemo(() => projectLabels(project.tasks), [project.tasks]);
  const changed = formChanges(base.values, form);
  // A project with free tasks takes a task without a place on the map, as the server does.
  const free = project.board?.free_tasks === true;
  const valid = editValid(form, project.board);
  async function save() {
    const { values, expected_updated_at: version } = editRequest(base, form, task.updated_at);
    const saved = await onSave(values, version);
    if (!saved) setBase((old) => ({ ...old, version: null }));
  }
  // Escape closes the form and nothing more: the window stays, and a second Escape closes it. A change that is not
  // saved asks first (InlineEditor). The focus goes back to the Edit button (returnTo).
  return (
    <InlineEditor onCancel={onCancel} returnTo={returnTo} dirty={Object.keys(changed).length > 0}>
      <form
        className="taskeditor"
        onSubmit={(e) => {
          e.preventDefault();
          if (valid && Object.keys(changed).length) save();
        }}
      >
        <label className="field">
          {t('Title')}
          <input value={form.label} onChange={(e) => set('label')(e.target.value)} maxLength={300} required autoFocus />
        </label>
        <div className="taskeditor-grid">
          <div className="field">
            {t('Assignee')}
            <AssigneeMenu value={form.owner} members={members} onChange={set('owner')} />
          </div>
          <div className="field" title={REVIEWER_HINT}>
            {t('Accepts the result')}
            <ReviewerMenu value={form.reviewer} members={members} me={me} onChange={set('reviewer')} />
          </div>
          <div className="field">
            {t('Priority')}
            <PriorityMenu value={form.priority} onChange={set('priority')} />
          </div>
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
          {t('System elements')}
          <SearchPicker options={elements} value={form.anchors} onChange={set('anchors')} label={t('System elements')}
            placeholder={t('Find a step or an arrow')} />
          {!free && !form.anchors.length && <small className="muted">{t('A task needs at least one System element.')}</small>}
        </div>
        <div className="field">
          {t('Requires the tasks')}
          <SearchPicker options={others} value={form.depends} onChange={set('depends')} label={t('Requires the tasks')}
            placeholder={t('Find a task')} />
        </div>
        <div className="field">
          {t('Subtask of')}
          <SearchPicker options={others} value={form.parent} single onChange={set('parent')} label={t('Subtask of')}
            placeholder={t('Find a task')} />
          <small className="muted">{t('A subtask without its own System elements takes the parent’s.')}</small>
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
    </InlineEditor>
  );
}

// Steps of the work. The owner ticks them here, the assignee over MCP (check_item).
function Checklist({ items, busy, onCheck }) {
  const done = items.filter((item) => item.done).length;
  return (
    <>
      <h4 className="taskchecklist-head">
        <ListChecks size={15} aria-hidden="true" /> {t('Checklist')}
        {items.length > 0 && <span className="muted">{done}/{items.length}</span>}
      </h4>
      {items.length > 0 && (
        <>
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
      )}
    </>
  );
}
