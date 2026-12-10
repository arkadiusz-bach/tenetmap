import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowUpRight, Check, ChevronDown, CopyCheck, ListFilter, X } from 'lucide-react';
import { language, t, tn } from '../i18n.mjs';
import Markdown from '../Markdown.jsx';
import { boardKeysQuiet } from '../boardKeys.mjs';
import { anchorAddress, isUnitAnchor } from '../system.mjs';
import { Avatar } from '../TaskFields.jsx';
import Menu from '../shell/Menu.jsx';
import { EmptyState, PageHeader } from '../shell/Page.jsx';
import { pageTitle } from '../shell/pages.mjs';
import { inMenu } from '../shell/shortcuts.mjs';
import { eventContext } from './eventText.mjs';
import InlineEditor from './InlineEditor.jsx';
import { boardOptions } from './projectOptions.mjs';
import { moveAllowed } from './status.mjs';
import TaskPicker from './TaskPicker.jsx';
import TaskRow from './TaskRow.jsx';
import { AssigneeMenu, PriorityMenu } from './TaskWindowParts.jsx';
import { ageText, createdTimes, filedAt, focusAfter, keyTarget, nextSelected, triageQueue } from './triage.mjs';
import './triage.css';

const ROW_SHOW = ['labels'];
// The rows the list draws at first; more come with a button, or as the keys move past them.
const LIMIT = 100;
const when = (time) => {
  const at = Date.parse(time || '');
  return Number.isNaN(at) ? '' : new Date(at).toLocaleString(language, { dateStyle: 'medium', timeStyle: 'short' });
};
// The task whose row holds the focus, inside the list (an element): its ID, else null.
function focusedRow(list) {
  const active = document.activeElement;
  if (!list || !active || !list.contains(active)) return null;
  return active.closest('[data-task-id]')?.dataset.taskId || null;
}

// The selected task, in the pane on the right: what it says and where it belongs, the assignee and the priority to
// set before accepting, and the three decisions. The page's keys 2 and 3 open the duplicate picker and the decline
// form here: asks is {kind, at} from the page, a new object per press.
// onUndecided runs when the duplicate picker or the decline form closes without a decision: the page then forgets
// the task its key 2 or 3 opened them for.
function TriageDetail({ task, project, members, busy, request, openTask, openElement, asks, filed, now, onUndecided }) {
  const [declining, setDeclining] = useState(false);
  const [reason, setReason] = useState('');
  const [picking, setPicking] = useState(false);
  const [acceptMenu, setAcceptMenu] = useState(false);
  const [problem, setProblem] = useState('');
  const duplicateButton = useRef(null);
  const declineButton = useRef(null);
  const acceptMore = useRef(null);
  // A task picked in the duplicate picker went out as the decision, until the picker closes.
  const duplicateSent = useRef(false);
  const mounted = useRef(Date.now());
  const elements = eventContext(project).elements;
  const parent = task.parent ? project.tasks.find((item) => item.id === task.parent) || null : null;

  useEffect(() => {
    setDeclining(false);
    setReason('');
    setPicking(false);
    setAcceptMenu(false);
    setProblem('');
  }, [task.id]);
  // A press from before this pane was shown (the queue was empty meanwhile) asks nothing.
  useEffect(() => {
    if (!asks || asks.at < mounted.current) return;
    if (asks.kind === 'duplicate') setPicking(true);
    if (asks.kind === 'decline') setDeclining(true);
  }, [asks]);

  const move = (status, extra = {}) =>
    request({ action: 'move', task_id: task.id, status, expected_updated_at: task.updated_at, ...extra });
  const edit = (values) => request({ action: 'edit', task_id: task.id, values, expected_updated_at: task.updated_at });
  function accept(status) {
    if (!busy) move(status);
  }
  function duplicate(original) {
    const check = moveAllowed(task, 'canceled', { tasks: project.tasks, duplicateOf: original.id });
    if (!check.ok) {
      setProblem(check.reason);
      return;
    }
    setProblem('');
    duplicateSent.current = true;
    move('canceled', { duplicate_of: original.id });
  }
  function closePicker() {
    setPicking(false);
    if (!duplicateSent.current) onUndecided();
    duplicateSent.current = false;
  }
  const keepTask = () => {
    setDeclining(false);
    onUndecided();
  };
  async function decline(event) {
    event?.preventDefault();
    if (busy) return;
    if (await move('canceled', { feedback: reason.trim() })) setDeclining(false);
  }

  return (
    <section className="tr-detail" aria-label={t('Selected task')}>
      <header className="tr-detail-head">
        <span className="tr-detail-id">{task.id}</span>
        <h3 className="tr-detail-title">{task.label || task.id}</h3>
        <p className="tr-detail-meta">
          {task.created_by ? t('Filed by {name}', { name: task.created_by }) : t('Filed')}
          {filed && (
            <>
              {' · '}
              <time dateTime={filed} title={when(filed)}>{ageText(filed, now)}</time>
            </>
          )}
        </p>
      </header>

      <div className="tr-detail-props">
        <span className="tr-prop-label">{t('Assignee')}</span>
        <AssigneeMenu value={task.owner} members={members} busy={busy} onChange={(owner) => edit({ owner })} />
        <span className="tr-prop-label">{t('Priority')}</span>
        <PriorityMenu value={task.priority} busy={busy} onChange={(priority) => edit({ priority })} />
      </div>

      <div className="tr-actions" role="group" aria-label={t('Decision')}>
        <span className="tr-split-btn">
          <button type="button" className="btn small primary" aria-disabled={busy || undefined} aria-keyshortcuts="1"
            onClick={() => accept('todo')}>
            <Check size={14} aria-hidden="true" /> {t('Accept')}
          </button>
          <button ref={acceptMore} type="button" className="btn small primary tr-split-more" aria-haspopup="menu"
            aria-expanded={acceptMenu} aria-label={t('Accept into…')} title={t('Accept into…')}
            onClick={() => setAcceptMenu((open) => !open)}>
            <ChevronDown size={14} aria-hidden="true" />
          </button>
        </span>
        {acceptMenu && (
          <Menu anchor={acceptMore.current} title={t('Accept into…')} width={200}
            items={[
              { id: 'todo', label: t('Accept to To do'), hint: '1' },
              { id: 'backlog', label: t('Accept to Backlog') },
            ]}
            onSelect={(item) => accept(item.id)} onClose={() => setAcceptMenu(false)} />
        )}
        <button ref={duplicateButton} type="button" className="btn small" aria-haspopup="menu" aria-expanded={picking}
          aria-keyshortcuts="2" onClick={() => setPicking((open) => !open)}>
          <CopyCheck size={14} aria-hidden="true" /> {t('Mark as duplicate')}
        </button>
        <button ref={declineButton} type="button" className="btn small" aria-expanded={declining} aria-keyshortcuts="3"
          onClick={() => (declining ? keepTask() : setDeclining(true))}>
          <X size={14} aria-hidden="true" /> {t('Decline')}
        </button>
      </div>
      {picking && (
        <TaskPicker anchor={duplicateButton.current} tasks={project.tasks} exclude={[task.id]} title={t('Duplicate of')}
          onPick={duplicate} onClose={closePicker} />
      )}
      {problem && <p className="tr-problem" role="alert">{problem}</p>}
      {declining && (
        <InlineEditor className="tr-decline" onCancel={keepTask} returnTo={declineButton}
          dirty={reason.trim() !== ''}>
          <form onSubmit={decline} aria-label={t('Decline the task')}>
            <textarea className="tr-reason" rows={2} value={reason} aria-label={t('Reason (optional)')}
              placeholder={t('Why it will not be done (optional)')} onChange={(event) => setReason(event.target.value)}
              onKeyDown={(event) => {
                if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') decline(event);
              }} />
            <div className="tr-form-actions">
              <button type="submit" className="btn small danger" aria-disabled={busy || undefined}>{t('Decline')}</button>
              <button type="button" className="btn small" onClick={keepTask}>{t('Keep the task')}</button>
            </div>
          </form>
        </InlineEditor>
      )}

      {task.description ? (
        <Markdown className="tasktext tr-text">{task.description}</Markdown>
      ) : (
        <p className="tr-none">{t('No description.')}</p>
      )}
      {task.criteria && (
        <div className="tr-block">
          <h4 className="tr-block-head">{t('Acceptance criterion')}</h4>
          <Markdown className="tasktext">{task.criteria}</Markdown>
        </div>
      )}
      {task.anchors?.length > 0 && (
        <div className="tr-block">
          <h4 className="tr-block-head">{t('System elements')}</h4>
          <div className="tr-links">
            {task.anchors.map((id) => (
              // An element the map no longer has stays as its ID and opens nothing; an element of the System
              // (unit:<address>) opens in the System even before the map holds it.
              <button key={id} type="button" className="tr-link" disabled={!elements.has(anchorAddress(id)) && !isUnitAnchor(id)}
                onClick={() => openElement(id)}>
                <span className="tr-link-text">{elements.get(anchorAddress(id)) || id}</span> <ArrowUpRight size={12} aria-hidden="true" />
              </button>
            ))}
          </div>
        </div>
      )}
      {task.parent && (
        <div className="tr-block">
          <h4 className="tr-block-head">{t('Parent task')}</h4>
          <button type="button" className="tr-link" disabled={!parent} onClick={() => openTask(task.parent)}>
            <span className="tr-link-id">{task.parent}</span>
            <span className="tr-link-text">{parent ? parent.label || parent.id : t('(deleted)')}</span>
          </button>
        </div>
      )}
      <p className="tr-open-line">
        <button type="button" className="textbtn" onClick={() => openTask(task.id)}>
          {t('Open the task')} <ArrowUpRight size={12} aria-hidden="true" />
        </button>
      </p>
    </section>
  );
}

// Triage: the new tasks of the project that wait for the owner's decision, the oldest first, and the selected one
// beside them with the three decisions: Accept (into To do, or Backlog from its menu), Mark as duplicate (canceled
// as the duplicate of a task picked here) and Decline (canceled, with a reason). The focus drives the selection: a
// row that gets the focus is the selected one. After a decision the next task is selected; after one taken with a
// key the focus goes to its row, or to the empty state when none is left. Keys: j and k move, 1 accepts, 2 marks a
// duplicate, 3 declines, Enter opens the task window. It receives the props of every page (pageProps in
// src/app.jsx).
export default function TriagePage({ project, members, busy, request, openTask, openElement, openPage }) {
  const times = useMemo(() => createdTimes(project.history), [project.history]);
  const queue = useMemo(() => triageQueue(project.tasks, project.history, times), [project.tasks, project.history, times]);
  const [picked, setPicked] = useState(null);
  const [asks, setAsks] = useState(null);
  const [limit, setLimit] = useState(LIMIT);
  const [now, setNow] = useState(() => Date.now());
  const before = useRef(queue);
  const list = useRef(null);
  const empty = useRef(null);
  // The task of a decision taken with a key (1, or 2 and 3 with what they open), until it leaves the queue, or until
  // what 2 or 3 opened closes without a decision (onUndecided).
  const decided = useRef(null);
  const selectedId = nextSelected(queue, before.current, picked);
  const at = queue.findIndex((task) => task.id === selectedId);
  const selected = at < 0 ? null : queue[at];
  const shown = queue.slice(0, Math.max(limit, at + 1));
  const latest = useRef(null);
  latest.current = { queue, selected, busy, request, openTask };

  // The queue changed (a decision here, or elsewhere and seen at the next poll): the selection moves on with it.
  // After a decision taken with a key the focus goes to the row now selected, or to the empty state; a focus lost
  // with a row that left goes to the selected one.
  useEffect(() => {
    before.current = queue;
    if (selectedId !== picked) setPicked(selectedId);
    const after = focusAfter(queue, decided.current, selectedId);
    if (after) {
      decided.current = null;
      if (after.row) focusRow(after.row);
      else empty.current?.focus();
    } else if (selectedId && document.activeElement === document.body) {
      focusRow(selectedId);
    }
  }, [queue, selectedId]);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 60000);
    return () => clearInterval(timer);
  }, []);

  function focusRow(id) {
    const row = [...(list.current?.querySelectorAll('[data-task-id]') || [])].find((node) => node.dataset.taskId === id);
    row?.querySelector('.tk-open')?.focus();
  }
  function select(id, focus = false) {
    setPicked(id);
    if (focus) requestAnimationFrame(() => focusRow(id));
  }

  useEffect(() => {
    function onKeyDown(event) {
      if (boardKeysQuiet(event, document) || inMenu(event.target) || event.shiftKey) return;
      const { queue: current, selected, busy: working, request: send, openTask: open } = latest.current;
      if (!current.length) return;
      // The keys act on the focused row, else on the selected task.
      const id = keyTarget(current, selected?.id ?? null, focusedRow(list.current));
      const index = current.findIndex((item) => item.id === id);
      const task = index < 0 ? null : current[index];
      const key = event.key;
      if (key === 'j' || key === 'k') {
        event.preventDefault();
        const next = current[Math.min(current.length - 1, Math.max(0, index + (key === 'j' ? 1 : -1)))];
        select(next.id, true);
      } else if (!task) {
        return;
      } else if (key === '1') {
        event.preventDefault();
        if (working) return;
        if (task.id !== selected?.id) setPicked(task.id);
        decided.current = task.id;
        send({ action: 'move', task_id: task.id, status: 'todo', expected_updated_at: task.updated_at });
      } else if (key === '2' || key === '3') {
        event.preventDefault();
        if (task.id !== selected?.id) setPicked(task.id);
        decided.current = task.id;
        setAsks({ kind: key === '2' ? 'duplicate' : 'decline', at: Date.now() });
      } else if (key === 'Enter') {
        // Enter opens the window from the list or from the page itself; elsewhere it belongs to the focused control.
        const target = event.target;
        if (target !== document.body && !list.current?.contains(target)) return;
        event.preventDefault();
        open(task.id);
      }
    }
    document.addEventListener('keydown', onKeyDown);
    return () => document.removeEventListener('keydown', onKeyDown);
  }, []);

  const title = pageTitle('triage');
  if (!queue.length) {
    const on = boardOptions(project).triage;
    const emptyTitle = on ? t('Nothing waits for a decision') : t('Triage is off');
    return (
      <section className="tr-page">
        <PageHeader title={title} />
        {/* After the last decision the focus comes here: the group can hold it, named by its title. */}
        <div ref={empty} className="tr-empty" tabIndex={-1} role="group" aria-label={emptyTitle}>
          <EmptyState icon={ListFilter} title={emptyTitle}
            text={on
              ? t('New tasks from agents wait here until you accept them, mark them as duplicates or decline them.')
              : t('Turn on “{option}” in the project settings, and new tasks from agents wait here for your decision.',
                { option: t('New tasks from agents wait in Triage') })}
            action={{ label: t('Project settings'), onClick: () => openPage('settings') }} />
        </div>
      </section>
    );
  }
  return (
    <section className="tr-page">
      <PageHeader title={title} subtitle={tn('{count} task waits', '{count} tasks wait', queue.length)} />
      <div className="tr-split">
        <div className="tr-list">
          <div ref={list} role="grid" aria-label={t('Tasks in triage')}
            onFocus={(event) => {
              // The focus drives the selection: a row reached with Tab, a click or the keys is the selected one.
              const id = keyTarget(queue, selectedId, event.target.closest?.('[data-task-id]')?.dataset.taskId);
              if (id && id !== selectedId) setPicked(id);
            }}>
            {shown.map((task) => {
              const filed = filedAt(task, times);
              return (
                <TaskRow key={task.id} task={task} members={members} project={project} show={ROW_SHOW}
                  focused={task.id === selectedId} onOpen={() => select(task.id)}
                  trailing={
                    <span className="tr-row-meta">
                      {task.created_by && (
                        <>
                          <Avatar name={task.created_by} members={members} size={16} />
                          <span className="tr-row-by">{task.created_by}</span>
                        </>
                      )}
                      <time className="tr-row-age" dateTime={filed} title={when(filed)}>{ageText(filed, now)}</time>
                    </span>
                  } />
              );
            })}
          </div>
          {shown.length < queue.length && (
            <div className="tr-more">
              <button type="button" className="btn small" onClick={() => setLimit(shown.length + LIMIT)}>
                {t('Show more tasks ({count})', { count: queue.length - shown.length })}
              </button>
            </div>
          )}
        </div>
        <div className="tr-side">
          {selected && (
            <TriageDetail task={selected} project={project} members={members} busy={busy} request={request}
              openTask={openTask} openElement={openElement} asks={asks} filed={filedAt(selected, times)} now={now}
              onUndecided={() => {
                decided.current = null;
              }} />
          )}
        </div>
      </div>
    </section>
  );
}
