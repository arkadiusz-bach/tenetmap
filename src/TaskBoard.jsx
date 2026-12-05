import React, { useEffect, useMemo, useRef, useState } from 'react';
import {
  AtSign,
  Bookmark,
  Check,
  Columns3,
  Gauge,
  Rows3,
  Ellipsis,
  FilePen,
  GitBranch,
  Keyboard,
  ListChecks,
  List,
  MapPin,
  MessageCircleQuestion,
  Plus,
  Search,
  ShieldCheck,
  Trash2,
  Undo2,
  X,
} from 'lucide-react';
import { TASK_STATUSES } from './TaskPanel.jsx';
import { VERDICTS, currentReview, openAgentMentions, openQuestions, sinceText, waitsFor } from './team.mjs';
import { GitHubBadge } from './GitHubSync.jsx';
import MarkdownEditor from './MarkdownEditor.jsx';
import {
  Avatar,
  DueChip,
  LabelChip,
  MemberSelect,
  PriorityIcon,
  PrioritySelect,
  SearchPicker,
  activeMembers,
  elementOptions,
} from './TaskFields.jsx';
import {
  COLUMNS,
  GROUPS,
  PRIORITIES,
  PRIORITY_NAMES,
  QUICK_FILTERS,
  beforeOf,
  columnsOf,
  dropAction,
  filterBoard,
  laneChange,
  lanesOf,
  dueState,
  nextInColumn,
  overLimit,
  parseQuick,
  pendingProposals,
  projectLabels,
  sortList,
  today,
} from './taskBoard.mjs';
import { language, t, tn } from './i18n.mjs';
import './taskBoard.css';

// The owner's board of the project's tasks. Cards move between columns and within a column by dragging, or with
// the card's menu on a keyboard or a touch screen. The order of To do is the queue agents take work from. A result
// in To review is accepted by moving it to Done and goes back with feedback to In progress; only an assignee
// submits a result, so no card moves into To review, and a task is closed only by accepting its result.
const DONE_LIMIT = 30;
const EMPTY = [];

// The values a change replaces, for its Undo: an absent field comes back as cleared.
function previous(task, values) {
  return Object.fromEntries(Object.keys(values).map((key) => [key, task[key] ?? null]));
}

// What happened on a task since this browser last opened it: comments and changes by others. The first visit
// starts the count, so an old project does not show everything as new.
function useSeen(projectId, tasks) {
  const key = 'board.seen.' + (projectId || '');
  const [state, setState] = useState(() => {
    try {
      const stored = JSON.parse(localStorage.getItem(key) || 'null');
      if (stored?.since) return stored;
    } catch {
      /* Storage may be off; the counts then start now. */
    }
    return { since: new Date().toISOString(), tasks: {} };
  });
  useEffect(() => {
    try {
      localStorage.setItem(key, JSON.stringify(state));
    } catch {
      /* As above. */
    }
  }, [key, state]);
  const mark = (id) => setState((s) => ({ ...s, tasks: { ...s.tasks, [id]: new Date().toISOString() } }));
  return [state, mark];
}

export function newsCount(history, task, seen, me) {
  const since = seen.tasks[task.id] || seen.since;
  let count = 0;
  for (const e of history) if (e.task_id === task.id && e.actor !== me && String(e.time || '') > since) count += 1;
  return count;
}

function News({ task, ctx }) {
  const count = newsCount(ctx.history, task, ctx.seen, ctx.me);
  if (!count) return null;
  return (
    <span className="board-chip news" title={t('Changes and comments by others since you last opened the task')}>
      {tn('{count} new', '{count} new', count)}
    </span>
  );
}

function Trash({ items, busy, request, onClose }) {
  return (
    <section className="board-trash" aria-label={t('Trash')}>
      <header>
        <strong>{t('Trash')}</strong>
        <span className="muted">{t('Deleted tasks wait here for 30 days')}</span>
        <button type="button" className="textbtn" onClick={onClose}>{t('Close')}</button>
      </header>
      {items.length ? (
        <ul>
          {[...items].reverse().map((task) => (
            <li key={task.id + task.deleted_at}>
              <code>{task.id}</code> <span>{task.label}</span>
              <small className="muted">
                {task.deleted_by} · {new Date(task.deleted_at).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' })}
              </small>
              <button type="button" className="btn small" disabled={busy}
                onClick={() => request({ action: 'restore', task_id: task.id })}>
                <Undo2 size={14} aria-hidden="true" /> {t('Restore')}
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p className="muted">{t('The trash is empty.')}</p>
      )}
    </section>
  );
}

const SHORTCUTS = [
  ['n', t('New task in To do')],
  ['/', t('Search')],
  ['j / k', t('Next or previous card')],
  ['h / l', t('Card in the column to the left or right')],
  ['Enter', t('Open the focused card')],
  ['Shift + ←/→', t('Move the focused card to the next column')],
  ['Shift + ↑/↓', t('Move the focused card up or down')],
  ['.', t('Menu of the focused card')],
  ['v', t('Switch between the board and the list')],
  ['?', t('This help')],
];

function ShortcutHelp({ onClose }) {
  const ref = useRef(null);
  useEffect(() => {
    ref.current?.showModal();
    return () => ref.current?.close();
  }, []);
  return (
    <dialog ref={ref} className="board-decision" aria-label={t('Keyboard shortcuts')}
      onCancel={(e) => { e.preventDefault(); onClose(); }} onClick={(e) => e.target === ref.current && onClose()}>
      <h3>{t('Keyboard shortcuts')}</h3>
      <table className="board-keys">
        <tbody>
          {SHORTCUTS.map(([key, what]) => (
            <tr key={key}><td><kbd>{key}</kbd></td><td>{what}</td></tr>
          ))}
        </tbody>
      </table>
      <div className="form-actions">
        <button type="button" className="btn" onClick={onClose}>{t('Close')}</button>
      </div>
    </dialog>
  );
}

const typing = (el) => el && (el.isContentEditable || ['INPUT', 'TEXTAREA', 'SELECT'].includes(el.tagName));

// Keys of the board while no field has the focus and no window is open.
function useBoardKeys({ view, setView, setHelp, setAdding, tasks, move, ctx }) {
  const latest = useRef(null);
  latest.current = { view, tasks, move, ctx };
  useEffect(() => {
    function cards() {
      return [...document.querySelectorAll('.task-board .board-card-open')];
    }
    function focusCard(button) {
      button?.focus();
      button?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
    }
    function onKey(e) {
      if (e.ctrlKey || e.metaKey || e.altKey || typing(e.target) || document.querySelector('dialog[open]')) return;
      const { view: shownView, tasks: byId, move: moveTask } = latest.current;
      const current = document.activeElement?.closest?.('.task-board li[data-id]');
      const task = current && byId.get(current.dataset.id);
      const list = cards();
      const index = current ? list.indexOf(current.querySelector('.board-card-open')) : -1;
      const key = e.key;
      let handled = true;
      if (key === 'n') {
        setView('board');
        setAdding(true);
      } else if (key === '/') document.querySelector('[data-board-search]')?.focus();
      else if (key === '?') setHelp(true);
      else if (key === 'v') setView(shownView === 'board' ? 'list' : 'board');
      else if ((key === 'j' || key === 'k') && list.length) focusCard(list[index < 0 ? 0 : index + (key === 'j' ? 1 : -1)] || list[index]);
      else if ((key === 'h' || key === 'l') && current) {
        const column = current.closest('.board-column');
        const columns = [...current.closest('.board-columns').querySelectorAll(':scope > .board-column')];
        const target = columns[columns.indexOf(column) + (key === 'l' ? 1 : -1)];
        const row = [...column.querySelectorAll('.board-card-open')].indexOf(current.querySelector('.board-card-open'));
        const there = target ? [...target.querySelectorAll('.board-card-open')] : [];
        focusCard(there[Math.min(row, there.length - 1)]);
      } else if (key === '.' && task) current.querySelector('.board-card-menu')?.click();
      else if (e.shiftKey && task && (key === 'ArrowLeft' || key === 'ArrowRight')) {
        const next = COLUMNS[COLUMNS.indexOf(task.status) + (key === 'ArrowRight' ? 1 : -1)];
        if (next) moveTask(task, next, null);
      } else if (e.shiftKey && task && (key === 'ArrowUp' || key === 'ArrowDown') && task.status !== 'done') {
        const column = columnsOf([...byId.values()])[task.status];
        const at = column.indexOf(task);
        if (key === 'ArrowUp' && at > 0) moveTask(task, task.status, column[at - 1].id);
        if (key === 'ArrowDown' && at < column.length - 1) moveTask(task, task.status, column[at + 2]?.id ?? null);
      } else handled = false;
      if (handled) e.preventDefault();
    }
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);
}

function remember(key, fallback) {
  try {
    return localStorage.getItem('board.' + key) ?? fallback;
  } catch {
    return fallback;
  }
}
function keep(key, value) {
  try {
    localStorage.setItem('board.' + key, value);
  } catch {
    /* Private windows refuse storage; the board still works. */
  }
}

function useStored(key, fallback) {
  const [value, setValue] = useState(() => remember(key, fallback));
  return [value, (next) => { setValue(next); keep(key, next); }];
}

const MENU_WIDTH = 236;

// The menu sits over the page, so a column's scrolling never cuts it; near the bottom it opens upwards.
function menuPlace(rect) {
  const left = Math.max(8, Math.min(rect.right - MENU_WIDTH, window.innerWidth - MENU_WIDTH - 8));
  return rect.bottom + 320 > window.innerHeight
    ? { left, bottom: window.innerHeight - rect.top + 4 }
    : { left, top: rect.bottom + 4 };
}

function CardMenu({ task, tasks, members, me, place, onClose, onMove, onEdit, onOpen, onDelete }) {
  const root = useRef(null);
  useEffect(() => {
    const outside = (e) => { if (!root.current?.contains(e.target)) onClose(); };
    const escape = (e) => { if (e.key === 'Escape') onClose(); };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', escape);
    root.current?.querySelector('button, select')?.focus();
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('keydown', escape);
    };
  }, []);
  const column = useMemo(() => columnsOf(tasks)[task.status] || [], [tasks, task.status]);
  const queued = task.status !== 'done';
  return (
    <div className="card-menu" role="menu" ref={root} style={place} aria-label={t('Actions of the task {id}', { id: task.id })}>
      <button type="button" role="menuitem" onClick={() => { onClose(); onOpen(task); }}>{t('Open the task')}</button>
      <div className="card-menu-section">
        <span>{t('Move to')}</span>
        <div className="card-menu-chips">
          {COLUMNS.map((status) => {
            const action = dropAction(task, status);
            return (
              <button key={status} type="button" role="menuitem" className={'status-chip ' + status}
                disabled={action.kind === 'refuse' || action.kind === 'order'} title={action.reason || ''}
                onClick={() => { onClose(); onMove(task, status, null); }}>
                <i aria-hidden="true" />{TASK_STATUSES[status]}
              </button>
            );
          })}
        </div>
      </div>
      {queued && column.length > 1 && (
        <div className="card-menu-row">
          <button type="button" role="menuitem" disabled={column[0]?.id === task.id}
            onClick={() => { onClose(); onMove(task, task.status, column[0].id); }}>
            {task.status === 'todo' ? t('First in the queue') : t('To the top')}
          </button>
          <button type="button" role="menuitem" disabled={column.at(-1)?.id === task.id}
            onClick={() => { onClose(); onMove(task, task.status, null); }}>
            {t('To the bottom')}
          </button>
        </div>
      )}
      <label className="card-menu-field">
        <span>{t('Assignee')}</span>
        <MemberSelect value={task.owner} members={members} label={t('Assignee')}
          onChange={(owner) => { onClose(); onEdit(task, { owner }); }} />
      </label>
      {task.owner !== me && activeMembers(members).some((m) => m.name === me) && (
        <button type="button" role="menuitem" onClick={() => { onClose(); onEdit(task, { owner: me }); }}>
          {t('Assign to me')}
        </button>
      )}
      <label className="card-menu-field">
        <span>{t('Priority')}</span>
        <PrioritySelect value={task.priority} onChange={(priority) => { onClose(); onEdit(task, { priority }); }} />
      </label>
      <button type="button" role="menuitem" className="danger-item" onClick={() => { onClose(); onDelete(task); }}>
        <Trash2 size={14} aria-hidden="true" /> {t('Delete the task…')}
      </button>
    </div>
  );
}

function BoardCard({ task, ctx, dragging, onDragStart, onDragEnd }) {
  const { byId, me, members, github, elements, questions, menu, setMenu } = ctx;
  const unmet = (task.depends || []).filter((id) => byId.get(id)?.status !== 'done');
  const anchor = task.anchors?.length ? elements.get(task.anchors[0]) : null;
  const asked = questions.filter((q) => q.task_id === task.id).length;
  const issue = github?.issues?.[task.id];
  const waiting = waitsFor(task, me);
  const [place, setPlace] = useState(null);
  return (
    <li
      data-id={task.id}
      className={'board-card' + (waiting ? ' waiting' : '') + (dragging ? ' dragging' : '') +
        (task.priority ? ' p-' + task.priority : '') + (ctx.compact ? ' slim' : '')}
      draggable={menu !== task.id}
      onDragStart={(e) => onDragStart(e, task)}
      onDragEnd={onDragEnd}
    >
      <button type="button" className="board-card-open" onClick={() => ctx.onOpen(task)}
        aria-label={t('Open the task {id}: {label}', { id: task.id, label: task.label || task.id })}>
        <span className="board-card-top">
          <PriorityIcon value={task.priority} />
          <span className="board-card-id">{task.id}</span>
          {issue && <span className="board-chip issue" title={t('Issue #{number} on GitHub', { number: issue.number })}>#{issue.number}</span>}
        </span>
        <strong>{task.label || task.id}</strong>
        {task.labels?.length > 0 && !ctx.compact && (
          <span className="board-card-labels">
            {task.labels.map((name) => <LabelChip key={name} name={name} />)}
          </span>
        )}
        {anchor && !ctx.compact && (
          <span className="board-card-anchor" title={t('Pinned to the map element')}>
            <MapPin size={11} aria-hidden="true" />
            <span>{anchor.label || anchor.id}</span>
            {task.anchors.length > 1 && <small>+{task.anchors.length - 1}</small>}
          </span>
        )}
        <span className="board-card-meta">
          <span className="board-owner">
            <Avatar name={task.owner} members={members} size={18} />
            <span className={task.owner ? '' : 'none'}>{task.owner || t('Unassigned')}</span>
          </span>
          {unmet.length > 0 && task.status === 'todo' && (
            <span className="board-chip wait" title={t('Waits for: {tasks}', { tasks: unmet.join(', ') })}>
              <GitBranch size={11} aria-hidden="true" /> {t('waits for {count}', { count: unmet.length })}
            </span>
          )}
          <DueChip task={task} day={ctx.day} />
          {currentReview(task) && (
            <span className={'board-chip review ' + currentReview(task).verdict}
              title={t('Agent review by {name}: {summary}', { name: currentReview(task).reviewer, summary: currentReview(task).summary })}>
              <ShieldCheck size={11} aria-hidden="true" /> {VERDICTS[currentReview(task).verdict]}
            </span>
          )}
          {waiting && <span className="board-chip you">{t('Waits for you')}</span>}
          {pendingProposals(task) > 0 && (
            <span className="board-chip you" title={t('Proposed changes')}>
              <FilePen size={11} aria-hidden="true" /> {tn('{count} proposal', '{count} proposals', pendingProposals(task))}
            </span>
          )}
          {task.status === 'in_progress' && task.review_feedback && <span className="board-chip fix">{t('Changes')}</span>}
          {task.rules_drift?.length > 0 && <span className="board-chip drift">{t('To check')}</span>}
          {task.checklist?.length > 0 && (
            <span className={'board-chip check' + (task.checklist.every((item) => item.done) ? ' full' : '')}
              title={t('Checklist')}>
              <ListChecks size={11} aria-hidden="true" /> {task.checklist.filter((item) => item.done).length}/{task.checklist.length}
            </span>
          )}
          <News task={task} ctx={ctx} />
          {ctx.mentioned.get(task.id)?.length > 0 && (
            <span className="board-chip ask" title={t('Waits for an answer from {names}', { names: [...new Set(ctx.mentioned.get(task.id))].join(', ') })}>
              <AtSign size={11} aria-hidden="true" /> {ctx.mentioned.get(task.id).length}
            </span>
          )}
          {asked > 0 && (
            <span className="board-chip ask" title={tn('{count} open question', '{count} open questions', asked)}>
              <MessageCircleQuestion size={11} aria-hidden="true" /> {asked}
            </span>
          )}
          {task.updated_at && !ctx.compact && <span className="board-card-age">{sinceText(task.updated_at)}</span>}
        </span>
      </button>
      <button type="button" className="board-card-menu" aria-haspopup="menu" aria-expanded={menu === task.id}
        aria-label={t('Actions of the task {id}', { id: task.id })} title={t('Actions')}
        onPointerDown={(e) => menu === task.id && e.stopPropagation()}
        onClick={(e) => {
          setPlace(menuPlace(e.currentTarget.getBoundingClientRect()));
          setMenu(menu === task.id ? null : task.id);
        }}>
        <Ellipsis size={15} aria-hidden="true" />
      </button>
      {menu === task.id && (
        <CardMenu task={task} tasks={ctx.tasks} members={members} me={me} place={place} onClose={() => setMenu(null)}
          onMove={ctx.move} onEdit={ctx.edit} onOpen={ctx.onOpen} onDelete={ctx.remove} />
      )}
    </li>
  );
}

// A short form at the top of To do: a title, the map element and the assignee are enough to start.
function QuickAdd({ ctx, lane, onDone }) {
  const [label, setLabel] = useState('');
  const [anchor, setAnchor] = useState(ctx.lastAnchor);
  const [owner, setOwner] = useState(ctx.groupBy === 'owner' ? lane || null : null);
  const [priority, setPriority] = useState(ctx.groupBy === 'priority' ? lane || null : null);
  const ready = label.trim() && anchor;
  async function submit(e) {
    e.preventDefault();
    if (!ready || ctx.busy) return;
    const typed = parseQuick(label, activeMembers(ctx.members));
    if (!typed.label) return;
    const body = { action: 'create', label: typed.label, anchors: [anchor] };
    if (typed.owner || owner) body.owner = typed.owner || owner;
    if (typed.priority || priority) body.priority = typed.priority || priority;
    if (typed.labels.length) body.labels = typed.labels;
    const created = await ctx.request(body);
    if (created) {
      ctx.setLastAnchor(anchor);
      setLabel('');
    }
  }
  return (
    <form className="board-add" onSubmit={submit} onKeyDown={(e) => e.key === 'Escape' && onDone()}>
      <input autoFocus value={label} onChange={(e) => setLabel(e.target.value)} aria-label={t('Title of the task')}
        placeholder={t('What needs to be done?')} maxLength={300}
        title={t('Words like #label, @person and !high set the labels, the assignee and the priority.')} />
      <SearchPicker single options={ctx.elementChoices} value={anchor} onChange={setAnchor}
        label={t('Map element')} placeholder={t('Map element (required)')} />
      <div className="board-add-row">
        <MemberSelect value={owner} members={ctx.members} onChange={setOwner} label={t('Assignee')} />
        <PrioritySelect value={priority} onChange={setPriority} />
      </div>
      <div className="board-add-row">
        <button type="submit" className="btn small primary" disabled={!ready || ctx.busy}
          title={anchor ? '' : t('Choose the map element the task belongs to')}>
          {t('Add')}
        </button>
        <button type="button" className="btn small" onClick={onDone}>{t('Close')}</button>
      </div>
    </form>
  );
}

function ColumnHead({ status, count, limit, onAdd }) {
  const over = overLimit(count, limit);
  return (
    <h3>
      <span className={'status ' + status}><i aria-hidden="true" />{TASK_STATUSES[status] || status}</span>
      <span className="board-column-tools">
        <span className={'count' + (over ? ' over' : '')}
          title={limit ? (over ? t('More than the limit of {limit}', { limit }) : t('Limit: {limit}', { limit })) : ''}>
          {limit ? count + ' / ' + limit : count}
        </span>
        {status === 'todo' && (
          <button type="button" className="board-add-btn" aria-label={t('Add a task')} title={t('Add a task')}
            onClick={onAdd}>
            <Plus size={14} aria-hidden="true" />
          </button>
        )}
      </span>
    </h3>
  );
}

// One column, or with rows one cell of a column: the column's heading is then shown once above the rows.
function Column({ status, lane, list, ctx, compact = false }) {
  const { drag, over, setOver } = ctx;
  const [all, setAll] = useState(false);
  const adding = ctx.adding && status === 'todo';
  const setAdding = ctx.setAdding;
  const limited = status === 'done' && !all && list.length > DONE_LIMIT;
  const visible = limited ? list.slice(0, DONE_LIMIT) : list;
  const here = over && over.status === status && over.lane === lane;
  const action = drag ? dropAction(drag, status) : null;
  const ordered = status !== 'done';
  function dragOver(e) {
    if (!drag) return;
    e.preventDefault();
    e.dataTransfer.dropEffect = action?.kind === 'refuse' ? 'none' : 'move';
    let index = visible.filter((task) => task.id !== drag.id).length;
    if (ordered) {
      const cards = [...e.currentTarget.querySelectorAll(':scope > li[data-id]')].filter((li) => li.dataset.id !== drag.id);
      const at = cards.findIndex((li) => {
        const box = li.getBoundingClientRect();
        return e.clientY < box.top + box.height / 2;
      });
      if (at >= 0) index = at;
    }
    const before = ordered ? beforeOf(visible, drag.id, index) : null;
    if (!here || over.before !== before) setOver({ status, lane, before });
  }
  const marker = here && ordered && action?.kind !== 'refuse';
  return (
    <section className={'board-column ' + status + (compact ? ' compact' : '') + (here ? ' over' + (action?.kind === 'refuse' ? ' refuse' : '') : '')}
      aria-label={TASK_STATUSES[status] || status}>
      {!compact && <ColumnHead status={status} count={list.length} limit={ctx.wip[status]} onAdd={() => setAdding((v) => !v)} />}
      {adding && !compact && <QuickAdd ctx={ctx} lane={lane} onDone={() => setAdding(false)} />}
      {here && action?.kind === 'refuse' && <p className="board-drop-note" role="status">{action.reason}</p>}
      {here && action?.kind === 'accept' && <p className="board-drop-note ok">{t('Drop to accept the result')}</p>}
      {here && action?.kind === 'changes' && <p className="board-drop-note">{t('Drop to ask for changes')}</p>}
      <ul onDragOver={dragOver} onDragLeave={(e) => !e.currentTarget.contains(e.relatedTarget) && here && setOver(null)}
        onDrop={(e) => {
          e.preventDefault();
          ctx.drop(status, lane, here ? over.before : null);
        }}>
        {visible.map((task) => (
          <React.Fragment key={task.id}>
            {marker && over.before === task.id && <li className="board-drop-line" aria-hidden="true" />}
            <BoardCard task={task} ctx={ctx} dragging={drag?.id === task.id}
              onDragStart={ctx.dragStart} onDragEnd={ctx.dragEnd} />
          </React.Fragment>
        ))}
        {marker && over.before === null && <li className="board-drop-line" aria-hidden="true" />}
        {!list.length && !here && !compact && <li className="board-column-empty">{t('No tasks')}</li>}
      </ul>
      {limited && (
        <button type="button" className="board-more" onClick={() => setAll(true)}>
          {t('Show all ({count})', { count: list.length })}
        </button>
      )}
    </section>
  );
}

// A decision the board asks before it acts: accepting a result, asking for changes, deleting a task.
function Decision({ decision, busy, onClose, onDone, onOpen }) {
  const [feedback, setFeedback] = useState('');
  const { kind, task } = decision;
  const ref = useRef(null);
  useEffect(() => {
    ref.current?.showModal();
    return () => ref.current?.close();
  }, []);
  return (
    <dialog ref={ref} className="board-decision" aria-label={task.label}
      onCancel={(e) => { e.preventDefault(); onClose(); }}>
      <form method="dialog" onSubmit={(e) => {
        e.preventDefault();
        if (kind === 'changes' && !feedback.trim()) return;
        onDone(feedback.trim());
      }}>
        <h3>
          {kind === 'accept' && t('Accept the result?')}
          {kind === 'changes' && t('Ask for changes')}
          {kind === 'delete' && t('Delete the task?')}
        </h3>
        <p><code>{task.id}</code> {task.label}</p>
        {kind === 'accept' && <p className="muted">{t('Accepting closes the task as done. Read the result first if you have not.')}</p>}
        {kind === 'delete' && <p className="muted">{t('The task leaves the board and the map. Its history stays in the project history.')}</p>}
        {kind === 'changes' && (
          <MarkdownEditor label={t('What to change')} rows={3} value={feedback} onChange={setFeedback} disabled={busy}
            placeholder={t('What to change? The assignee gets this comment.')} />
        )}
        <div className="form-actions">
          <button type="submit" className={'btn ' + (kind === 'delete' ? 'danger' : 'primary')}
            disabled={busy || (kind === 'changes' && !feedback.trim())}>
            {kind === 'accept' && <><Check size={16} /> {t('Accept the result')}</>}
            {kind === 'changes' && <><Undo2 size={16} /> {t('Request changes')}</>}
            {kind === 'delete' && <><Trash2 size={16} /> {t('Delete')}</>}
          </button>
          {kind !== 'delete' && (
            <button type="button" className="btn" onClick={() => { onClose(); onOpen(task); }}>{t('Open the task')}</button>
          )}
          <button type="button" className="btn" onClick={onClose}>{t('Cancel')}</button>
        </div>
      </form>
    </dialog>
  );
}

function ListView({ tasks, ctx, selected, setSelected }) {
  const [sort, setSort] = useState(['', false]);
  const rows = useMemo(() => sortList(tasks, sort[0], sort[1]), [tasks, sort]);
  const all = rows.length > 0 && rows.every((task) => selected.has(task.id));
  const header = (key, label) => (
    <th aria-sort={sort[0] === key ? (sort[1] ? 'descending' : 'ascending') : 'none'}>
      <button type="button" onClick={() => setSort(([k, d]) => (k === key ? (d ? ['', false] : [key, true]) : [key, false]))}>
        {label}{sort[0] === key ? (sort[1] ? ' ↓' : ' ↑') : ''}
      </button>
    </th>
  );
  const toggle = (id) => {
    const next = new Set(selected);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setSelected(next);
  };
  if (!rows.length) return <p className="muted board-empty">{t('No tasks in this view.')}</p>;
  return (
    <div className="board-list-wrap">
      <table className="board-list">
        <thead>
          <tr>
            <th className="pick">
              <input type="checkbox" checked={all} aria-label={t('Select all')}
                onChange={() => setSelected(all ? new Set() : new Set(rows.map((task) => task.id)))} />
            </th>
            <th>{t('ID')}</th>
            {header('label', t('Title'))}
            {header('status', t('State'))}
            {header('priority', t('Priority'))}
            {header('owner', t('Assignee'))}
            {header('due', t('Due'))}
            <th>{t('Labels')}</th>
            <th>{t('Map element')}</th>
            {header('updated', t('Changed'))}
          </tr>
        </thead>
        <tbody>
          {rows.map((task) => {
            const anchor = task.anchors?.length ? ctx.elements.get(task.anchors[0]) : null;
            return (
              <tr key={task.id} className={selected.has(task.id) ? 'sel' : ''}>
                <td className="pick">
                  <input type="checkbox" checked={selected.has(task.id)} onChange={() => toggle(task.id)}
                    aria-label={t('Select {id}', { id: task.id })} />
                </td>
                <td><code>{task.id}</code></td>
                <td>
                  <button type="button" className="textbtn" onClick={() => ctx.onOpen(task)}>{task.label || task.id}</button>
                  <News task={task} ctx={ctx} />
                  {waitsFor(task, ctx.me) && <span className="board-chip you">{t('Waits for you')}</span>}
                </td>
                <td><span className={'status ' + task.status}><i aria-hidden="true" />{TASK_STATUSES[task.status] || task.status}</span></td>
                <td>{task.priority ? <><PriorityIcon value={task.priority} /> {PRIORITY_NAMES[task.priority]}</> : <span className="muted">—</span>}</td>
                <td>
                  <span className="board-owner">
                    <Avatar name={task.owner} members={ctx.members} size={18} />
                    <span className={task.owner ? '' : 'none'}>{task.owner || t('Unassigned')}</span>
                  </span>
                </td>
                <td>{task.due ? <DueChip task={task} day={ctx.day} /> : <span className="muted">—</span>}</td>
                <td><span className="board-card-labels">{(task.labels || []).map((name) => <LabelChip key={name} name={name} />)}</span></td>
                <td className="muted">{anchor ? anchor.label || anchor.id : '—'}</td>
                <td className="muted">{task.updated_at ? sinceText(task.updated_at) : '—'}</td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}

// Changes to many tasks at once in the list view. Each change goes through the same rules as a dragged card.
function BulkBar({ tasks, ctx, selected, setSelected }) {
  const chosen = tasks.filter((task) => selected.has(task.id));
  const [label, setLabel] = useState('');
  if (!chosen.length) return null;
  async function apply(bodies, confirmText) {
    if (!bodies.length) return;
    if (confirmText && !window.confirm(confirmText)) return;
    const ok = await ctx.requestAll(bodies);
    if (ok) setSelected(new Set());
  }
  function moveAll(status) {
    if (!status) return;
    const allowed = chosen.filter((task) => ['move', 'accept'].includes(dropAction(task, status).kind));
    const accepted = allowed.filter((task) => dropAction(task, status).kind === 'accept').length;
    const skipped = chosen.length - allowed.length;
    if (skipped) ctx.notify(tn('{count} task cannot move there and stays where it is.',
      '{count} tasks cannot move there and stay where they are.', skipped));
    apply(allowed.map((task) => ({ action: 'move', task_id: task.id, status, expected_updated_at: task.updated_at })),
      accepted ? tn('Accept {count} result without reading it?', 'Accept {count} results without reading them?', accepted) : '');
  }
  const edit = (values) => apply(chosen.map((task) => ({ action: 'edit', task_id: task.id, values: values(task) })));
  return (
    <div className="board-bulk" role="toolbar" aria-label={t('Change the selected tasks')}>
      <b>{tn('{count} selected', '{count} selected', chosen.length)}</b>
      <select aria-label={t('Move to')} value="" onChange={(e) => moveAll(e.target.value)} disabled={ctx.busy}>
        <option value="">{t('Move to…')}</option>
        {COLUMNS.filter((s) => s !== 'review').map((s) => <option key={s} value={s}>{TASK_STATUSES[s]}</option>)}
      </select>
      <select aria-label={t('Assignee')} value="-" onChange={(e) => e.target.value !== '-' && edit(() => ({ owner: e.target.value || null }))}
        disabled={ctx.busy}>
        <option value="-">{t('Assign to…')}</option>
        <option value="">{t('Unassigned')}</option>
        {activeMembers(ctx.members).map((m) => <option key={m.name} value={m.name}>{m.name}</option>)}
      </select>
      <select aria-label={t('Priority')} value="-" onChange={(e) => e.target.value !== '-' && edit(() => ({ priority: e.target.value || null }))}
        disabled={ctx.busy}>
        <option value="-">{t('Priority…')}</option>
        <option value="">{t('No priority')}</option>
        {PRIORITIES.map((p) => <option key={p} value={p}>{PRIORITY_NAMES[p]}</option>)}
      </select>
      <form onSubmit={(e) => {
        e.preventDefault();
        const name = label.trim();
        if (!name) return;
        edit((task) => ({ labels: [...(task.labels || []).filter((l) => l.toLowerCase() !== name.toLowerCase()), name] }));
        setLabel('');
      }}>
        <input value={label} onChange={(e) => setLabel(e.target.value)} placeholder={t('Add a label')} aria-label={t('Add a label')}
          list="board-label-list" maxLength={40} />
      </form>
      <button type="button" className="btn small danger" disabled={ctx.busy}
        onClick={() => apply(chosen.map((task) => ({ action: 'delete', task_id: task.id, expected_updated_at: task.updated_at })),
          tn('Delete {count} task?', 'Delete {count} tasks?', chosen.length))}>
        <Trash2 size={14} aria-hidden="true" /> {t('Delete')}
      </button>
      <button type="button" className="btn small" onClick={() => setSelected(new Set())}>{t('Clear the selection')}</button>
    </div>
  );
}

// github is the state of the project's mirror on GitHub with the issue of each task, or null without a connection.
// Filters, rows and the view saved under a name, in this browser only.
function SavedViews({ views, setViews, current, onApply }) {
  const save = () => {
    const name = window.prompt(t('Name of the view'))?.trim();
    if (!name) return;
    setViews([...views.filter((v) => v.name !== name), { ...current, name: name.slice(0, 40) }]);
  };
  return (
    <span className="board-views">
      <Bookmark size={14} aria-hidden="true" />
      <select aria-label={t('Saved views')} value="" onChange={(e) => {
        const value = e.target.value;
        if (value === '+') save();
        else if (value.startsWith('-')) setViews(views.filter((v) => v.name !== value.slice(1)));
        else if (value) onApply(views.find((v) => v.name === value));
      }}>
        <option value="">{t('Views')}</option>
        {views.map((v) => <option key={v.name} value={v.name}>{v.name}</option>)}
        <option value="+">{t('Save this view…')}</option>
        {views.length > 0 && (
          <optgroup label={t('Delete a view')}>
            {views.map((v) => <option key={'-' + v.name} value={'-' + v.name}>{t('Delete {name}', { name: v.name })}</option>)}
          </optgroup>
        )}
      </select>
    </span>
  );
}

// The owner's work-in-progress limits: a column over its limit turns red, and an agent with as many tasks in
// progress as the limit per assignee cannot take another one.
function Limits({ board, busy, request, onClose, notify }) {
  const [wip, setWip] = useState(() => ({ ...(board?.wip || {}) }));
  const [perOwner, setPerOwner] = useState(board?.wip_per_owner || '');
  const number = (value) => (value === '' || value == null ? null : Math.max(1, Math.min(99, Number(value) || 1)));
  async function save(e) {
    e.preventDefault();
    const limits = Object.fromEntries(COLUMNS.filter((c) => c !== 'done').map((c) => [c, number(wip[c])]));
    const saved = await request({ action: 'board', wip: limits, wip_per_owner: number(perOwner) });
    if (saved) {
      notify(t('Limits saved.'));
      onClose();
    }
  }
  return (
    <form className="board-limits" onSubmit={save} onKeyDown={(e) => e.key === 'Escape' && onClose()}>
      <strong>{t('Work-in-progress limits')}</strong>
      <p className="muted">{t('A column over its limit turns red. An assignee at the limit cannot take one more task.')}</p>
      <div className="board-limits-grid">
        {COLUMNS.filter((c) => c !== 'done').map((status) => (
          <label key={status}>
            <span>{TASK_STATUSES[status]}</span>
            <input type="number" min="1" max="99" value={wip[status] ?? ''} placeholder={t('none')}
              onChange={(e) => setWip({ ...wip, [status]: e.target.value })} />
          </label>
        ))}
        <label>
          <span>{t('In progress per assignee')}</span>
          <input type="number" min="1" max="99" value={perOwner} placeholder={t('none')}
            onChange={(e) => setPerOwner(e.target.value)} />
        </label>
      </div>
      <div className="board-add-row">
        <button type="submit" className="btn small primary" disabled={busy}>{t('Save')}</button>
        <button type="button" className="btn small" onClick={onClose}>{t('Close')}</button>
      </div>
    </form>
  );
}

// request sends one change of a task and resolves to the answer (undefined after an error, which the app shows);
// requestAll sends several in order and resolves to true when all were saved.
export default function TaskBoard({ tasks, project, members, me, busy, github = null, onGitHub, onOpen, request, requestAll }) {
  const [query, setQuery] = useState('');
  const [owner, setOwner] = useState('');
  const [priority, setPriority] = useState('');
  const [label, setLabel] = useState('');
  const [quick, setQuick] = useStored('quick', 'all');
  const [groupBy, setGroupBy] = useStored('group', '');
  const [view, setView] = useStored('view', 'board');
  const [drag, setDrag] = useState(null);
  const [over, setOver] = useState(null);
  const [menu, setMenu] = useState(null);
  const [decision, setDecision] = useState(null);
  const [notice, setNotice] = useState(null);
  const notify = (text, undo = null) => setNotice({ text, undo });
  const [showTrash, setShowTrash] = useState(false);
  const [help, setHelp] = useState(false);
  const [seen, markSeen] = useSeen(project?.id, tasks);
  const [selected, setSelected] = useState(() => new Set());
  const [lastAnchor, setLastAnchor] = useState(null);
  const [adding, setAdding] = useState(false);
  const [compact, setCompact] = useStored('compact', false);
  const [views, setViews] = useStored('views', []);
  const [showLimits, setShowLimits] = useState(false);
  const day = today();
  const wip = project?.board?.wip || {};
  const nodes = project?.nodes || [];
  const edges = project?.edges || [];
  const elements = useMemo(() => new Map([...nodes, ...edges].map((e) => [e.id, e])), [nodes, edges]);
  const elementChoices = useMemo(() => elementOptions(nodes, edges), [nodes, edges]);
  const questions = useMemo(() => openQuestions(project?.questions), [project?.questions]);
  const byId = useMemo(() => new Map(tasks.map((task) => [task.id, task])), [tasks]);
  const owners = useMemo(() => [...new Set(tasks.map((task) => task.owner).filter(Boolean))].sort(), [tasks]);
  const labels = useMemo(() => projectLabels(tasks), [tasks]);
  const shown = useMemo(
    () => filterBoard(tasks, { query, owner, priority, label, quick, me, members, day }),
    [tasks, query, owner, priority, label, quick, me, members, day],
  );
  const lanes = useMemo(() => lanesOf(shown, groupBy, { me, elements }), [shown, groupBy, me, elements]);
  const waiting = useMemo(() => tasks.filter((task) => waitsFor(task, me) || pendingProposals(task) > 0).length, [tasks, me]);
  const mentioned = useMemo(() => openAgentMentions(project?.history, members), [project?.history, members]);
  useEffect(() => {
    if (!notice) return undefined;
    const timer = setTimeout(() => setNotice(null), notice.undo ? 10000 : 6000);
    return () => clearTimeout(timer);
  }, [notice]);
  useEffect(() => {
    // Selected tasks that were deleted or filtered out leave the selection.
    const ids = new Set(shown.map((task) => task.id));
    if ([...selected].some((id) => !ids.has(id))) setSelected(new Set([...selected].filter((id) => ids.has(id))));
  }, [shown]);

  const send = (body) => request(body);
  async function move(task, status, before, lane = null) {
    const action = dropAction(task, status);
    if (action.kind === 'refuse') {
      notify(action.reason);
      return;
    }
    if (action.kind === 'accept' || action.kind === 'changes') {
      setDecision({ kind: action.kind, task, status });
      return;
    }
    const change = lane === null ? null : laneChange(task, groupBy, lane);
    const sameSpot = status === task.status && (status === 'done' || before === nextInColumn(tasks, task));
    const undo = [];
    if (!sameSpot) {
      const body = { action: 'move', task_id: task.id, expected_updated_at: task.updated_at };
      if (status !== task.status) body.status = status;
      if (before) body.before = before;
      const back = { action: 'move', task_id: task.id };
      if (status !== task.status) back.status = task.status;
      const next = nextInColumn(tasks, task);
      if (next) back.before = next;
      const moved = await send(body);
      if (!moved) return;
      undo.push(back);
    }
    if (change) {
      const edited = await send({ action: 'edit', task_id: task.id, values: change });
      if (edited) undo.push({ action: 'edit', task_id: task.id, values: previous(task, change) });
    }
    if (undo.length) notify(t('{id} moved.', { id: task.id }), undo.reverse());
  }
  async function edit(task, values) {
    const saved = await send({ action: 'edit', task_id: task.id, values });
    if (saved) notify(t('{id} changed.', { id: task.id }), [{ action: 'edit', task_id: task.id, values: previous(task, values) }]);
    return saved;
  }
  async function undo() {
    const steps = notice?.undo;
    setNotice(null);
    if (steps?.length) await requestAll(steps);
  }
  function open(task) {
    markSeen(task.id);
    onOpen(task);
  }
  const ctx = {
    tasks,
    byId,
    me,
    members,
    github,
    elements,
    elementChoices,
    questions,
    busy,
    groupBy,
    menu,
    setMenu,
    drag,
    over,
    setOver,
    lastAnchor,
    setLastAnchor,
    onOpen: open,
    request: send,
    requestAll,
    notify,
    move,
    edit,
    adding,
    setAdding,
    compact,
    mentioned,
    day,
    wip,
    seen,
    history: project?.history || EMPTY,
    remove: (task) => setDecision({ kind: 'delete', task }),
    dragStart(e, task) {
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', task.id);
      setMenu(null);
      // The browser takes the picture of the card first; hiding it right away would leave nothing to drag.
      requestAnimationFrame(() => setDrag(task));
    },
    dragEnd() {
      setDrag(null);
      setOver(null);
    },
    drop(status, lane, before) {
      const task = drag;
      setDrag(null);
      setOver(null);
      if (task) move(task, status, before, groupBy ? lane : null);
    },
  };
  async function decide(feedback) {
    const { kind, task, status } = decision;
    const body =
      kind === 'delete'
        ? { action: 'delete', task_id: task.id, expected_updated_at: task.updated_at }
        : { action: 'move', task_id: task.id, status, feedback, expected_updated_at: task.updated_at };
    const saved = await send(body);
    if (!saved) return;
    setDecision(null);
    if (kind === 'delete')
      notify(t('{id} is in the trash.', { id: task.id }), [{ action: 'restore', task_id: task.id }]);
  }
  useBoardKeys({ view, setView, setHelp, setAdding, tasks: byId, move, open, ctx });

  if (!tasks.length) {
    return (
      <div className="task-board">
        <p className="muted board-empty">
          {t('This project has no tasks yet. Add the first one here, or ask an agent to plan the work over MCP.')}
        </p>
        <div className="board-columns">
          {COLUMNS.map((status) => <Column key={status} status={status} lane="" list={[]} ctx={ctx} />)}
        </div>
      </div>
    );
  }
  const filtered = query || owner || priority || label || quick !== 'all';
  const current = { query, owner, priority, label, quick, groupBy, view };
  const applyView = (saved) => {
    setQuery(saved.query || '');
    setOwner(saved.owner || '');
    setPriority(saved.priority || '');
    setLabel(saved.label || '');
    setQuick(saved.quick || 'all');
    setGroupBy(saved.groupBy || '');
    setView(saved.view || 'board');
  };
  return (
    <div className="task-board">
      <div className="board-tools">
        <label className="board-search">
          <Search size={14} aria-hidden="true" />
          <input data-board-search value={query} onChange={(e) => setQuery(e.target.value)} placeholder={t('Search for a task')}
            aria-label={t('Search for a task')} />
          {query && (
            <button type="button" aria-label={t('Clear the search')} onClick={() => setQuery('')}>
              <X size={13} />
            </button>
          )}
        </label>
        <div className="board-quick" role="group" aria-label={t('Quick filters')}>
          {QUICK_FILTERS.map(([key, name]) => (
            <button key={key} type="button" className={'workchip' + (quick === key ? ' sel' : '')} aria-pressed={quick === key}
              onClick={() => setQuick(key)}>
              {name}
              {key === 'waiting' && waiting > 0 && <b>{waiting}</b>}
            </button>
          ))}
        </div>
        <select aria-label={t('Assignee')} value={owner} onChange={(e) => setOwner(e.target.value)}>
          <option value="">{t('All assignees')}</option>
          <option value="-">{t('Unassigned')}</option>
          {owners.map((n) => <option key={n} value={n}>{n}</option>)}
        </select>
        <select aria-label={t('Priority')} value={priority} onChange={(e) => setPriority(e.target.value)}>
          <option value="">{t('All priorities')}</option>
          {PRIORITIES.map((p) => <option key={p} value={p}>{PRIORITY_NAMES[p]}</option>)}
          <option value="-">{t('No priority')}</option>
        </select>
        {labels.length > 0 && (
          <select aria-label={t('Label')} value={label} onChange={(e) => setLabel(e.target.value)}>
            <option value="">{t('All labels')}</option>
            {labels.map((name) => <option key={name} value={name}>{name}</option>)}
          </select>
        )}
        {view === 'board' && (
          <select aria-label={t('Rows')} value={groupBy} onChange={(e) => setGroupBy(e.target.value)}>
            {GROUPS.map(([key, name]) => <option key={key} value={key}>{key ? t('Rows: {name}', { name }) : name}</option>)}
          </select>
        )}
        <SavedViews views={views} setViews={setViews} current={current} onApply={applyView} />
        <span className="muted">{filtered ? t('{shown} of {count}', { shown: shown.length, count: tasks.length }) : ''}</span>
        <div className="board-view" role="group" aria-label={t('View')}>
          <button type="button" aria-pressed={view === 'board'} className={view === 'board' ? 'sel' : ''}
            onClick={() => setView('board')} title={t('Board')} aria-label={t('Board')}>
            <Columns3 size={15} aria-hidden="true" />
          </button>
          <button type="button" aria-pressed={view === 'list'} className={view === 'list' ? 'sel' : ''}
            onClick={() => setView('list')} title={t('List')} aria-label={t('List')}>
            <List size={15} aria-hidden="true" />
          </button>
        </div>
        {view === 'board' && (
          <button type="button" className={'board-icon-btn' + (compact ? ' sel' : '')} aria-pressed={compact}
            onClick={() => setCompact(!compact)} title={t('Compact cards')} aria-label={t('Compact cards')}>
            <Rows3 size={15} aria-hidden="true" />
          </button>
        )}
        <button type="button" className={'board-icon-btn' + (showLimits ? ' sel' : '')} aria-pressed={showLimits}
          onClick={() => setShowLimits((v) => !v)} title={t('Work-in-progress limits')} aria-label={t('Work-in-progress limits')}>
          <Gauge size={15} aria-hidden="true" />
        </button>
        {project?.trash?.length > 0 && (
          <button type="button" className={'board-trash-btn' + (showTrash ? ' sel' : '')} aria-pressed={showTrash}
            onClick={() => setShowTrash((v) => !v)} title={t('Deleted tasks wait here for 30 days')}>
            <Trash2 size={14} aria-hidden="true" /> {t('Trash ({count})', { count: project.trash.length })}
          </button>
        )}
        <button type="button" className="board-help-btn" onClick={() => setHelp(true)} title={t('Keyboard shortcuts')}
          aria-label={t('Keyboard shortcuts')}>
          <Keyboard size={15} aria-hidden="true" />
        </button>
        <GitHubBadge summary={github} taskCount={tasks.length} onOpen={onGitHub} />
      </div>
      {notice && (
        <p className="board-notice" role="status">
          {notice.text}
          {notice.undo && (
            <button type="button" className="textbtn" disabled={busy} onClick={undo}>
              <Undo2 size={13} aria-hidden="true" /> {t('Undo')}
            </button>
          )}
        </p>
      )}
      {showLimits && (
        <Limits board={project?.board} busy={busy} request={send} onClose={() => setShowLimits(false)} notify={notify} />
      )}
      {showTrash && <Trash items={project?.trash || []} busy={busy} request={send} onClose={() => setShowTrash(false)} />}
      {help && <ShortcutHelp onClose={() => setHelp(false)} />}
      <datalist id="board-label-list">{labels.map((name) => <option key={name} value={name} />)}</datalist>
      {view === 'list' ? (
        <>
          <BulkBar tasks={shown} ctx={ctx} selected={selected} setSelected={setSelected} />
          <ListView tasks={shown} ctx={ctx} selected={selected} setSelected={setSelected} />
        </>
      ) : (
        <div className={'board-lanes' + (groupBy ? ' grouped' : '')}>
          {groupBy && (
            <div className="board-columns board-heads">
              {COLUMNS.map((status) => (
                <section key={status} className={'board-column ' + status} aria-label={TASK_STATUSES[status]}>
                  <ColumnHead status={status} count={shown.filter((task) => task.status === status).length}
                    limit={wip[status]} onAdd={() => setAdding((v) => !v)} />
                  {status === 'todo' && adding && <QuickAdd ctx={ctx} lane="" onDone={() => setAdding(false)} />}
                </section>
              ))}
            </div>
          )}
          {lanes.map(([key, title, list]) => {
            const columns = columnsOf(list);
            return (
              <div className="board-lane" key={key || '-'}>
                {groupBy && (
                  <h4 className="board-lane-title">
                    {groupBy === 'owner' && <Avatar name={key} members={members} size={18} />}
                    {groupBy === 'priority' && <PriorityIcon value={key} />}
                    <span>{title}</span>
                    {groupBy === 'owner' && key === me && <small>{t('You')}</small>}
                    <span className="count">{list.length}</span>
                  </h4>
                )}
                <div className="board-columns">
                  {COLUMNS.map((status) => (
                    <Column key={status} status={status} lane={key} list={columns[status] || []} ctx={ctx}
                      compact={Boolean(groupBy)} />
                  ))}
                </div>
              </div>
            );
          })}
          {!shown.length && <p className="muted board-empty">{t('No tasks in this view.')}</p>}
        </div>
      )}
      {decision && (
        <Decision decision={decision} busy={busy} onClose={() => setDecision(null)} onDone={decide} onOpen={onOpen} />
      )}
    </div>
  );
}
