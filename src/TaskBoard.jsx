import React, { useEffect, useMemo, useReducer, useRef, useState } from 'react';
import { flushSync } from 'react-dom';
import { Check, Columns3, Ellipsis, Gauge, Keyboard, List, ListTodo, Search, SearchX, Trash2, Undo2, X } from 'lucide-react';
import MarkdownEditor from './MarkdownEditor.jsx';
import { WorkBoard } from './TaskPanel.jsx';
import { TaskGraph } from './TaskGraph.jsx';
import { language, t, tn } from './i18n.mjs';
import { loadStored, saveStored } from './stored.mjs';
import { openAgentMentions, openQuestions } from './team.mjs';
import { COLUMNS, columnsOf, dropAction, nextInColumn, today, trashFocus } from './taskBoard.mjs';
import { boardKeyAction, boardKeysQuiet } from './boardKeys.mjs';
import { useConfirm } from './shell/ConfirmDialog.jsx';
import { giveFocusBack } from './shell/focus.mjs';
import Menu from './shell/Menu.jsx';
import { EmptyState } from './shell/Page.jsx';
import { newTaskRequests, shortcutHelpRequests } from './shell/requests.mjs';
import { STATUSES, isClosed, statusName } from './tasks/status.mjs';
import BoardView from './tasks/BoardView.jsx';
import DisplayMenu from './tasks/DisplayMenu.jsx';
import { FilterButton, FilterChips } from './tasks/FilterMenu.jsx';
import QuickAdd from './tasks/QuickAdd.jsx';
import { emptySelection, selectionReducer } from './tasks/selection.mjs';
import { bulkOutcome, dropPlan, editBody, plannedEdits, undoMove, withVersion } from './tasks/taskChanges.mjs';
import TaskList, { rowColumns } from './tasks/TaskList.jsx';
import { BulkBar, TaskMenu } from './tasks/TaskMenus.jsx';
import { newsIndex } from './tasks/TaskSignals.jsx';
import { useLogicChanges } from './logicSignals.mjs';
import ViewBar from './tasks/ViewBar.jsx';
import {
  MAX_VIEWS,
  TABS,
  TAB_NAMES,
  VIEW_NAME_LIMIT,
  addressWithout,
  applyView,
  boardLanes,
  createValues,
  decodeView,
  encodeView,
  filterTasks,
  legacyView,
  readState,
  sameSettings,
  savedViews,
  startState,
  tabStatuses,
  viewOfTab,
} from './tasks/viewState.mjs';
import './taskBoard.css';

// The Tasks page of a project: a bar of tabs (Active, Backlog, All and the project's saved views)
// with the search, the filters, the display options and the switch between the list and the board; the filters in
// force as chips; the tasks as a list grouped by status (or by another property) or as a board of columns. Tasks
// change from the keyboard (src/boardKeys.mjs lists the keys and the ? help shows them), from their menus, by
// dragging on the board and many at once from the bar of selected tasks. What the page shows is remembered per
// project in this browser (src/tasks/viewState.mjs); the address of the page can ask for a saved view or for filters
// for one visit. The rules of the work are the server's: a result in To review is accepted by moving it to Done and
// goes back with feedback to In progress, only an assignee submits a result, and the board's Undo takes a change
// back.
//
// Props: those of every page (pageProps of src/app.jsx: project, members, me, pid, teamRequest, params, busy, ...),
// then the board's own, which win: tasks, request (one change of a task, resolving to the answer, or undefined after
// an error, which the app shows), requestAll (several in order, stopped by the first refusal, which the app shows:
// resolving to {answers, refused}, the answers of the changes that went through and the refused one, {index, error}
// or null; undefined when they could not be sent), onOpen (the task window) and pulls (the pull requests the server
// read from GitHub).

const EMPTY = [];
const NO_PULLS = {};
const NO_LIMITS = {};

export { newsCount } from './tasks/TaskSignals.jsx';

// What happened on a task since this browser last opened it: comments and changes by others. The first visit
// starts the count, so an old project does not show everything as new.
function useSeen(projectId) {
  const key = 'board.seen.' + (projectId || '');
  const [state, setState] = useState(() => {
    const stored = loadStored(key, null);
    return stored?.since && stored.tasks && typeof stored.tasks === 'object'
      ? stored
      : { since: new Date().toISOString(), tasks: {} };
  });
  useEffect(() => saveStored(key, state), [key, state]);
  const mark = (id) => setState((s) => ({ ...s, tasks: { ...s.tasks, [id]: new Date().toISOString() } }));
  return [state, mark];
}

// Deleted tasks, newest first. A restored task leaves the list with the button that had the focus: the focus goes to
// the Restore button now at its place, or to Close once the trash is empty (trashFocus). Escape closes the trash, as
// it closes the limits.
function Trash({ items, busy, request, onClose }) {
  const list = useRef(null);
  const closeButton = useRef(null);
  // The row being restored (its key and place) until the trash shows it gone.
  const restoring = useRef(null);
  const shown = [...items].reverse();
  const keyOf = (task) => task.id + task.deleted_at;
  useEffect(() => {
    const row = restoring.current;
    if (!row || items.some((task) => keyOf(task) === row.key)) return;
    restoring.current = null;
    const buttons = list.current?.querySelectorAll('.board-trash-restore') ?? [];
    const at = trashFocus(row.index, buttons.length);
    (at < 0 ? closeButton.current : buttons[at])?.focus();
  }, [items]);
  async function restore(task, index) {
    restoring.current = { key: keyOf(task), index };
    const saved = await request({ action: 'restore', task_id: task.id });
    if (saved) return;
    // Refused: the row stays, and its button, disabled while the request ran, gets the focus back.
    restoring.current = null;
    requestAnimationFrame(() => list.current?.querySelectorAll('.board-trash-restore')[index]?.focus());
  }
  return (
    <section className="board-trash" aria-label={t('Trash')}
      onKeyDown={(event) => {
        if (event.key !== 'Escape') return;
        event.stopPropagation();
        onClose();
      }}>
      <header>
        <strong>{t('Trash')}</strong>
        <span className="muted">{t('Deleted tasks wait here for 30 days')}</span>
        <button ref={closeButton} type="button" className="textbtn" onClick={onClose}>{t('Close')}</button>
      </header>
      {shown.length ? (
        <ul ref={list}>
          {shown.map((task, index) => (
            <li key={keyOf(task)}>
              <code>{task.id}</code> <span>{task.label}</span>
              <small className="muted">
                {task.deleted_by} · {new Date(task.deleted_at).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' })}
              </small>
              <button type="button" className="btn small board-trash-restore" disabled={busy}
                onClick={() => restore(task, index)}>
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

// The owner's work-in-progress limits: a column over its limit turns red, and an agent with as many tasks in
// progress as the limit per assignee cannot take another one.
function Limits({ board, busy, request, onClose, notify }) {
  const [wip, setWip] = useState(() => ({ ...(board?.wip || {}) }));
  const [perOwner, setPerOwner] = useState(board?.wip_per_owner || '');
  const number = (value) => (value === '' || value == null ? null : Math.max(1, Math.min(99, Number(value) || 1)));
  async function save(event) {
    event.preventDefault();
    const limits = Object.fromEntries(COLUMNS.filter((c) => c !== 'done').map((c) => [c, number(wip[c])]));
    const saved = await request({ action: 'board', wip: limits, wip_per_owner: number(perOwner) });
    if (saved) {
      notify(t('Limits saved.'));
      onClose();
    }
  }
  return (
    <form className="board-limits" onSubmit={save}
      onKeyDown={(event) => {
        if (event.key !== 'Escape') return;
        event.stopPropagation();
        onClose();
      }}>
      <strong>{t('Work-in-progress limits')}</strong>
      <p className="muted">{t('A column over its limit turns red. An assignee at the limit cannot take one more task.')}</p>
      <div className="board-limits-grid">
        {COLUMNS.filter((c) => c !== 'done').map((status) => (
          <label key={status}>
            <span>{statusName(status)}</span>
            <input type="number" min="1" max="99" value={wip[status] ?? ''} placeholder={t('none')}
              onChange={(event) => setWip({ ...wip, [status]: event.target.value })} />
          </label>
        ))}
        <label>
          <span>{t('In progress per assignee')}</span>
          <input type="number" min="1" max="99" value={perOwner} placeholder={t('none')}
            onChange={(event) => setPerOwner(event.target.value)} />
        </label>
      </div>
      <div className="form-actions">
        <button type="submit" className="btn small primary" disabled={busy}>{t('Save')}</button>
        <button type="button" className="btn small" onClick={onClose}>{t('Close')}</button>
      </div>
    </form>
  );
}

// A decision the page asks before it acts: accepting a result, asking for changes, deleting a task. Deleting starts
// on Cancel, so a stray Enter deletes nothing; asking for changes starts in the text of what to change, and leaving
// it with text typed in asks first. When it closes, the focus goes back to what had it before it opened (the bar's
// Delete button of the one selected task, say); when that has left the page, the page puts it on the task
// (rememberFocus).
function Decision({ decision, busy, onClose, onDone, onOpen }) {
  const [feedback, setFeedback] = useState('');
  const { kind, task } = decision;
  const ref = useRef(null);
  const cancelButton = useRef(null);
  const [confirmDialog, askToConfirm] = useConfirm();
  useEffect(() => {
    // The element itself: React lets go of the ref before this cleanup runs.
    const dialog = ref.current;
    const opener = document.activeElement;
    dialog?.showModal();
    // MarkdownEditor puts its editable text on the page a moment after itself, so the text is looked for over a few
    // frames; the focus would otherwise start on the editor's toolbar.
    let frame = 0;
    let tries = 0;
    const focusText = () => {
      const text = dialog?.querySelector('[contenteditable="true"]');
      if (text) text.focus();
      else if (tries++ < 30) frame = requestAnimationFrame(focusText);
    };
    if (kind === 'delete') cancelButton.current?.focus();
    else if (kind === 'changes') focusText();
    return () => {
      cancelAnimationFrame(frame);
      dialog?.close();
      giveFocusBack(opener);
    };
  }, []);
  // Escape, Cancel and "Open the task" leave the decision; typed feedback is asked about first, the question
  // starting on its Cancel (back to the text).
  async function leave(then) {
    if (kind === 'changes' && feedback.trim()) {
      const yes = await askToConfirm({
        title: t('Discard the feedback you typed?'),
        confirmLabel: t('Discard changes'),
        danger: true,
      });
      if (!yes) return;
    }
    onClose();
    then?.();
  }
  return (
    <dialog ref={ref} className="board-decision" aria-label={task.label}
      onCancel={(event) => { event.preventDefault(); leave(); }}>
      <form method="dialog" onSubmit={(event) => {
        event.preventDefault();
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
        {kind === 'delete' && <p className="muted">{t('The task leaves the board and the System. Its history stays in the project history.')}</p>}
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
            <button type="button" className="btn" onClick={() => leave(() => onOpen(task))}>{t('Open the task')}</button>
          )}
          <button ref={cancelButton} type="button" className="btn" onClick={() => leave()}>{t('Cancel')}</button>
        </div>
      </form>
      {confirmDialog}
    </dialog>
  );
}

// The short question before tasks move to Canceled: the reason is optional, and the history keeps it.
function CancelForm({ targets, busy, onDone, onClose }) {
  const [reason, setReason] = useState('');
  return (
    <form className="tv-form tv-cancel" onSubmit={(event) => { event.preventDefault(); onDone(reason.trim()); }}
      onKeyDown={(event) => {
        if (event.key !== 'Escape') return;
        event.preventDefault();
        event.stopPropagation();
        onClose();
      }}>
      <span className="tv-form-text">
        {targets.length === 1
          ? t('Cancel {id}?', { id: targets[0].id })
          : tn('Cancel {count} task?', 'Cancel {count} tasks?', targets.length)}
      </span>
      <input autoFocus value={reason} maxLength={2000} placeholder={t('Reason (optional)')} aria-label={t('Reason (optional)')}
        onChange={(event) => setReason(event.target.value)} />
      <button type="submit" className="btn small danger" disabled={busy}>{t('Move to Canceled')}</button>
      <button type="button" className="btn small" onClick={onClose}>{t('Close')}</button>
    </form>
  );
}

// The state the page opens with: the one this browser remembers for the project, or for this visit the saved view or
// the filters the address asks for (startState). page.stored is what the browser keeps (its tab is the tab to open
// next time); page.draft holds the settings of the tab shown when they are not the stored ones: a visit's, or a saved
// view's that were changed and not saved yet.
function firstPage(key, params, views) {
  const remembered = loadStored(key, null);
  const stored = readState(remembered);
  const visit = startState(params, remembered, views);
  return visit ? { tab: visit.tab, stored, draft: visit } : { tab: stored.tab, stored, draft: null };
}

// A new visit (another project, or another address of the page) starts the page afresh. So does the arrival of the
// project: after a switch the app shows a stand-in without a revision until the project comes, and only then can a
// saved view the address asks for be found.
export default function TaskBoard(props) {
  const pid = props.pid || props.project?.id || '';
  const arrived = (props.project?.revision ?? 0) > 0 ? '1' : '0';
  return <TasksPage key={[pid, JSON.stringify(props.params || {}), arrived].join('\u0000')} {...props} pid={pid} />;
}

function TasksPage({ tasks: given, project, members: people, me, pid, busy, onOpen, request, requestAll, teamRequest, params, pulls = null, onNewTask = null, draftsCount = 0, onDrafts = null, inbox = null, inboxCount = 0 }) {
  const tasks = given || EMPTY;
  const members = people || EMPTY;
  const views = useMemo(() => savedViews(project), [project?.views]);
  const storeKey = 'tasks.view.' + pid;
  const [page, setPage] = useState(() => firstPage(storeKey, params, savedViews(project)));
  const [specialTab, setSpecialTab] = useState(() => (params?.tab === 'team' || params?.tab === 'deps' ? params.tab : ''));
  const view = views.find((item) => item.id === page.tab) || null;
  const builtIn = TABS.includes(page.tab);
  const current = useMemo(() => {
    if (page.draft && page.draft.tab === page.tab && (builtIn || view)) return page.draft;
    if (view) return decodeView(view);
    // A saved view that is gone opens Active.
    return { ...page.stored, tab: builtIn ? page.tab : 'active' };
  }, [page, view, builtIn]);
  const dirty = Boolean(view) && !sameSettings(current, decodeView(view));
  useEffect(() => saveStored(storeKey, page.stored), [storeKey, page.stored]);

  const [query, setQuery] = useState('');
  // The ticked tasks and the question of their bar (src/tasks/selection.mjs).
  const [selection, dispatchSelection] = useReducer(selectionReducer, undefined, emptySelection);
  const selected = selection.ids;
  const [focusedId, setFocusedId] = useState(null);
  const [menu, setMenu] = useState(null);
  const [adding, setAdding] = useState(null);
  const [lastAnchor, setLastAnchor] = useState('');
  const [decision, setDecision] = useState(null);
  const [cancel, setCancel] = useState(null);
  const [notice, setNotice] = useState(null);
  const [panel, setPanel] = useState(null);
  const [moreOpen, setMoreOpen] = useState(false);
  const [folds, setFolds] = useState(() => loadStored('tasks.fold.' + pid, {}));
  const [doneOpen, setDoneOpen] = useState(() => loadStored('board.doneopen', 'auto'));
  const [canceledOpen, setCanceledOpen] = useState(() => loadStored('board.canceledopen', 'auto'));
  const [legacy, setLegacy] = useState(() => {
    const old = loadStored('board.views', []);
    return old.filter((item) => item && typeof item === 'object' && typeof item.name === 'string' && item.name.trim());
  });
  const [seen, markSeen] = useSeen(pid);
  const root = useRef(null);
  const moreButton = useRef(null);
  const focusRef = useRef(null);
  const restore = useRef(null);
  const latest = useRef(null);

  // --- what the page shows ---------------------------------------------------------------------------------------
  const nodes = project?.nodes || EMPTY;
  const edges = project?.edges || EMPTY;
  const elements = useMemo(() => new Map([...nodes, ...edges].map((item) => [item.id, item])), [nodes, edges]);
  const day = today();
  const viewCtx = useMemo(() => ({ me, members, project, elements, day, query }), [me, members, project, elements, day, query]);
  const layout = current.layout;
  const shown = useMemo(
    () => (layout === 'board' ? { board: boardLanes(tasks, current, viewCtx) } : { groups: applyView(tasks, current, viewCtx) }),
    [tasks, current, viewCtx, layout],
  );
  const specialTasks = useMemo(
    () => (specialTab ? filterTasks(tasks, { ...current, tab: 'all' }, viewCtx) : EMPTY),
    [specialTab, tasks, current, viewCtx],
  );
  const shownIds = useMemo(() => {
    const ids = new Set();
    if (shown.board) for (const lane of shown.board.lanes) for (const list of Object.values(lane.cells)) for (const task of list) ids.add(task.id);
    else for (const group of shown.groups) for (const task of group.tasks) ids.add(task.id);
    return ids;
  }, [shown]);
  const filtered = Object.keys(current.filters).length > 0 || query.trim() !== '';
  const tabCount = useMemo(
    () => (filtered ? filterTasks(tasks, { ...current, filters: {} }, { ...viewCtx, query: '' }).length : 0),
    [filtered, tasks, current, viewCtx],
  );
  const byId = useMemo(() => new Map(tasks.map((task) => [task.id, task])), [tasks]);
  const totals = useMemo(() => {
    const counts = new Map();
    for (const task of tasks) counts.set(task.status, (counts.get(task.status) || 0) + 1);
    return counts;
  }, [tasks]);
  const news = useMemo(() => newsIndex(project?.history, me), [project?.history, me]);
  const mentioned = useMemo(() => openAgentMentions(project?.history, members), [project?.history, members]);
  const asked = useMemo(() => {
    const counts = new Map();
    for (const question of openQuestions(project?.questions)) {
      if (question.task_id) counts.set(question.task_id, (counts.get(question.task_id) || 0) + 1);
    }
    return counts;
  }, [project?.questions]);
  const wip = project?.board?.wip || NO_LIMITS;
  const show = current.display.show;
  const { byTask: logic, work } = useLogicChanges(pid);
  const ctx = useMemo(() => ({
    logic,
    work,
    tasks,
    byId,
    members,
    me,
    project,
    elements,
    day,
    show,
    rowShow: rowColumns(show),
    pulls: pulls?.tasks || NO_PULLS,
    news,
    seen,
    mentioned,
    asked,
    wip,
    totals,
    open: (task) => latest.current.open(task),
    select: (task, checked) => latest.current.select(task, checked),
    context: (task, point) => latest.current.showMenu('actions', latest.current.targetIds(task), point),
    menuFor: (task, anchor) => latest.current.showMenu('actions', latest.current.targetIds(task), anchor),
    drop: (task, from, to) => latest.current.drop(task, from, to),
    notify: (text) => latest.current.notify(text),
  }), [logic, work, tasks, byId, members, me, project, elements, day, show, pulls, news, seen, mentioned, asked, wip, totals]);
  const filterCtx = useMemo(() => ({ me, members, project, elements }), [me, members, project, elements]);

  // --- notices, focus and selection ------------------------------------------------------------------------------
  const notify = (text, undo = null) => setNotice({ text, undo, at: Date.now() });
  useEffect(() => {
    if (!notice) return undefined;
    const timer = setTimeout(() => setNotice(null), notice.undo ? 10000 : 6000);
    return () => clearTimeout(timer);
  }, [notice]);
  // Changes sent together (requestAll): the notice says what went through and, when one was refused, which task
  // stopped the rest and why, with the Undo (or the Restore) of what went through (bulkOutcome).
  function report(outcome, bodies, words) {
    const result = bulkOutcome(outcome, bodies, words);
    if (result?.text) notify(result.text, result.undo.length ? result.undo : null);
  }
  // Each step of an Undo names the version its change made: a task someone changed since is refused, not changed
  // back unseen, and the notice says it changed in the meantime.
  async function undo() {
    const steps = notice?.undo;
    setNotice(null);
    if (!steps?.length) return;
    report(await requestAll(steps), steps, {
      whole: () => '',
      part: (done, count) => (done && count > 1
        ? tn('{done} of {count} change taken back.', '{done} of {count} changes taken back.', count, { done })
        : ''),
    });
  }

  // The button that opens a task, and all of them in the order of the page.
  const openers = () => [...(root.current?.querySelectorAll('[data-task-id] .tk-open, [data-task-id] .tv-card-open') || [])];
  const openerOf = (id) => openers().find((button) => button.closest('[data-task-id]').dataset.taskId === id) || null;
  function focusOpener(button) {
    if (!button) return;
    button.focus({ preventScroll: true });
    button.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }
  // A change can move the task the focus is on (to another group, out of the filters, into the trash): the focus
  // then follows it, or goes to the task now at its place, and never falls back to the page. Until the change is
  // settled (its answer came) the focus is brought back as often as it falls: a closing form drops it before the task
  // moves. With no focus to keep (a card dragged with the mouse) nothing is remembered. With the focus on no task (on
  // the bar of selected tasks, its question, a form of the page) the first of the tasks the change is about that the
  // page shows (about) is remembered: when the bar, its question or the form leaves the page, the focus goes to that
  // task, or to the one now at its place, not to the page's body.
  function rememberFocus(id = focusRef.current, about = EMPTY) {
    const active = document.activeElement;
    if (!active || active === document.body) return;
    const list = openers();
    const taskOf = (button) => button.closest('[data-task-id]').dataset.taskId;
    let task = id;
    let at = task ? list.indexOf(openerOf(task)) : -1;
    if (!task) {
      const wanted = new Set(about);
      at = list.findIndex((button) => wanted.has(taskOf(button)));
      if (at < 0) return;
      task = taskOf(list[at]);
    }
    restore.current = { id: task, index: Math.max(0, at), settled: false };
  }
  function settle() {
    if (restore.current) restore.current.settled = true;
  }
  useEffect(() => {
    const want = restore.current;
    if (!want) return;
    const active = document.activeElement;
    if (!active || active === document.body) {
      const list = openers();
      focusOpener(openerOf(want.id) || list[Math.min(want.index, list.length - 1)]);
    }
    if (want.settled) restore.current = null;
  });
  // The task the keyboard is on. A menu renders outside the page (a portal) and its focus still reaches this handler
  // through React: it leaves the task as it was, so the menu acts on it and the focus can come back to it.
  function trackFocus(event) {
    if (!root.current?.contains(event.target)) return;
    const id = event.target.closest?.('[data-task-id]')?.dataset.taskId ?? null;
    if (id === focusRef.current) return;
    focusRef.current = id;
    setFocusedId(id);
  }
  // Selected tasks that a filter, another tab or a deletion took away leave the selection (and its question goes).
  useEffect(() => dispatchSelection({ type: 'keep', shown: shownIds }), [shownIds]);
  const select = (task, checked) => dispatchSelection({ type: 'toggle', id: task.id, on: checked });
  const toggle = (task) => dispatchSelection({ type: 'toggle', id: task.id });
  // The selection goes (Escape, the bar's ×), and the bar with it: the focus goes to the first selected task the page
  // shows, not to the page's body (rememberFocus).
  function clearSelection() {
    rememberFocus(focusRef.current, [...selected]);
    settle();
    dispatchSelection({ type: 'clear' });
  }
  // The tasks an action of a task acts on: all the selected ones when the task is one of them, else the task alone.
  const targetIds = (task) => (task ? (selected.has(task.id) ? [...selected] : [task.id]) : [...selected]);
  const showMenu = (kind, ids, anchor) => setMenu((old) => ({ kind, ids, anchor, n: (old?.n || 0) + 1 }));

  // --- the state and the saved views -----------------------------------------------------------------------------
  // A change of what the page shows: a saved view and a visit keep it as a draft, a tab of the page remembers it. A
  // filter the address gave that the change removes leaves the address too, in place of its entry of the history, so
  // a reload does not bring it back.
  function change(patch) {
    if ((page.draft && page.draft.tab === current.tab) || view) setPage({ ...page, draft: { ...current, ...patch } });
    else setPage({ ...page, stored: { ...page.stored, ...patch } });
    if (patch.filters) {
      const search = addressWithout(location.search, patch.filters);
      if (search !== null) history.replaceState(history.state, '', location.pathname + (search ? '?' + search : '') + location.hash);
    }
  }
  function selectTab(id) {
    setPage((old) => ({ tab: id, stored: { ...old.stored, tab: id }, draft: null }));
    dispatchSelection({ type: 'clear' });
    setAdding(null);
    setCancel(null);
  }
  const meta = (body) => (teamRequest ? teamRequest('/api/project/meta', { project_id: pid, ...body }) : Promise.resolve(undefined));
  async function saveView(name) {
    const saved = await meta({ action: 'view_save', values: { name, ...encodeView(viewOfTab(current)) } });
    if (saved?.id) selectTab(saved.id);
    return saved;
  }
  const renameView = (item, name) => meta({ action: 'view_save', values: { id: item.id, name } });
  async function updateView(item) {
    const saved = await meta({ action: 'view_save', values: { id: item.id, ...encodeView(viewOfTab(current)) } });
    if (saved) setPage((old) => ({ ...old, draft: null }));
    return saved;
  }
  async function deleteView(item) {
    const done = await meta({ action: 'view_delete', view_id: item.id });
    if (done) selectTab('active');
    return done;
  }
  // The views the old board kept in this browser: offered to the project once, then dropped from the browser. They
  // wait while the project has no room for them (MAX_VIEWS).
  const room = Math.max(0, MAX_VIEWS - views.length);
  function dropLegacy(rest = []) {
    saveStored('board.views', rest);
    setLegacy(rest);
  }
  // When the offer goes, or its button turns off, the focus goes to the offer's other button or to the open tab.
  function focusAfterOffer() {
    requestAnimationFrame(() => {
      const active = document.activeElement;
      if (active && active !== document.body) return;
      (root.current?.querySelector('.tv-offer button:not(:disabled)') || root.current?.querySelector('.pg-tab.selected'))?.focus();
    });
  }
  async function keepLegacy() {
    if (!room) return;
    let saved = 0;
    for (const old of legacy.slice(0, room)) {
      const name = old.name.trim().slice(0, VIEW_NAME_LIMIT);
      if (!(await meta({ action: 'view_save', values: { name, ...encodeView(legacyView(old)) } }))) break;
      saved += 1;
    }
    // What was not saved (after a refusal, or past the limit of views) stays offered.
    dropLegacy(legacy.slice(saved));
    if (saved) {
      const text = tn('{count} view saved to the project.', '{count} views saved to the project.', saved);
      notify(saved === room && saved < legacy.length ? text + ' ' + t('A project keeps at most {count} views.', { count: MAX_VIEWS }) : text);
    }
    focusAfterOffer();
  }

  // --- changes of tasks ------------------------------------------------------------------------------------------
  // Moves a task to a status, before another task of it (null: last) and into a lane (the fields laneValues gives).
  // A result to accept or send back asks first, and so does a move to Canceled, for its optional reason (feedback).
  async function move(task, status, { before = null, lane = null, feedback } = {}) {
    const action = dropAction(task, status, tasks);
    if (action.kind === 'refuse') {
      notify(action.reason);
      return;
    }
    if (action.kind === 'accept' || action.kind === 'changes') {
      setDecision({ kind: action.kind, task, status, focus: focusRef.current });
      return;
    }
    if (status === 'canceled' && task.status !== 'canceled' && feedback === undefined) {
      setCancel({ id: task.id, lane, focus: focusRef.current });
      return;
    }
    const sameSpot = status === task.status && (isClosed(status) || before === nextInColumn(tasks, task));
    const next = nextInColumn(tasks, task);
    let moved = null;
    rememberFocus();
    if (!sameSpot) {
      const body = { action: 'move', task_id: task.id, expected_updated_at: task.updated_at };
      if (status !== task.status) body.status = status;
      if (before) body.before = before;
      if (feedback) body.feedback = feedback;
      moved = await request(body);
      if (!moved) {
        settle();
        return;
      }
    }
    // The lane's values go to the version the move made (its answer is the task).
    const edited = lane ? await request(editBody(task, lane, moved?.updated_at ?? task.updated_at)) : null;
    settle();
    // The Undo puts the lane's values back, then the task where it was, each for the version its change made.
    const steps = undoMove(task, { status, next, moved, lane, edited });
    if (steps.length) notify(t('{id} moved.', { id: task.id }), steps);
  }
  // Changes fields of tasks: valuesOf(task) gives each task's new values; a task they do not change is left alone.
  // Each edit names the version of its task (plannedEdits), so a change made meanwhile is refused, not undone.
  // The Undo of each edit names the version the edit made (its answer).
  async function edit(targets, valuesOf) {
    const edits = plannedEdits(targets, valuesOf);
    if (!edits.length) return;
    rememberFocus(focusRef.current, edits.map((item) => item.task.id));
    if (edits.length === 1) {
      const [{ task, body, back }] = edits;
      const saved = await request(body);
      settle();
      if (saved) notify(t('{id} changed.', { id: task.id }), [withVersion(back, saved)]);
      return;
    }
    const bodies = edits.map((item) => item.body);
    const outcome = await requestAll(bodies);
    settle();
    report(outcome, bodies, {
      whole: (count) => tn('{count} task changed.', '{count} tasks changed.', count),
      part: (done, count) => tn('{done} of {count} task changed.', '{done} of {count} tasks changed.', count, { done }),
      back: (body, answer, index) => withVersion(edits[index].back, answer),
    });
  }
  // Moves tasks to a status; with several, those the rules keep where they are stay, and accepting results unread
  // asks first.
  function setStatus(targets, status) {
    if (targets.length === 1) {
      if (targets[0].status !== status) move(targets[0], status);
      return;
    }
    const moving = targets.filter((task) => task.status !== status);
    const kinds = moving.map((task) => [task, dropAction(task, status, tasks).kind]);
    const allowed = kinds.filter(([, kind]) => kind === 'move' || kind === 'accept').map(([task]) => task);
    const skipped = moving.length - allowed.length;
    if (skipped) {
      notify(tn('{count} task cannot move there and stays where it is.', '{count} tasks cannot move there and stay where they are.', skipped));
    }
    if (!allowed.length) return;
    const ids = allowed.map((task) => task.id);
    // The reason to cancel several tasks is asked under the bar as the selection's question, which any change of the
    // selection takes away (src/tasks/selection.mjs): it never cancels a task that left the selection meanwhile.
    if (status === 'canceled') {
      setCancel(null);
      dispatchSelection({ type: 'ask', question: { kind: 'cancel', ids, status, from: 'status' } });
      return;
    }
    // Accepting results unread asks first, in the bar of the selected tasks.
    const accepted = kinds.filter(([, kind]) => kind === 'accept').length;
    if (accepted) dispatchSelection({ type: 'ask', question: { kind: 'accept', ids, status, accepted, from: 'status' } });
    else moveAll(ids, status);
  }
  // Several tasks to one status at once, with the reason of a cancel as their feedback; the rules were checked before.
  async function moveAll(ids, status, feedback = '') {
    const targets = ids.map((id) => byId.get(id)).filter(Boolean);
    if (!targets.length) return;
    rememberFocus(focusRef.current, ids);
    const bodies = targets.map((task) => {
      const body = { action: 'move', task_id: task.id, status, expected_updated_at: task.updated_at };
      if (feedback) body.feedback = feedback;
      return body;
    });
    const outcome = await requestAll(bodies);
    settle();
    report(outcome, bodies, {
      whole: (count) => tn('{count} task moved.', '{count} tasks moved.', count),
      part: (done, count) => tn('{done} of {count} task moved.', '{done} of {count} tasks moved.', count, { done }),
    });
  }
  // One task to Canceled (a drop, a row's menu), with its reason.
  async function confirmCancel(reason) {
    const { id, lane, focus } = cancel;
    const task = byId.get(id);
    setCancel(null);
    focusRef.current = focus;
    if (task) await move(task, 'canceled', { lane, feedback: reason });
  }
  function closeCancel() {
    const back = cancel?.focus;
    setCancel(null);
    requestAnimationFrame(() => focusOpener(back ? openerOf(back) : null));
  }
  // First in its status (the top of the queue of To do) or last.
  function reorder(task, where) {
    const queue = columnsOf(tasks)[task.status] || [];
    if (where === 'top' && queue[0] && queue[0].id !== task.id) move(task, task.status, { before: queue[0].id });
    if (where === 'bottom' && queue.at(-1) && queue.at(-1).id !== task.id) move(task, task.status, { before: null });
  }
  // One task asks in a window; several ask in the bar of the selected tasks.
  function remove(targets) {
    if (targets.length === 1) {
      setDecision({ kind: 'delete', task: targets[0], focus: focusRef.current });
      return;
    }
    dispatchSelection({ type: 'ask', question: { kind: 'delete', ids: targets.map((task) => task.id), from: 'delete' } });
  }
  // The tasks that went to the trash leave the selection; those a refusal kept stay selected.
  async function deleteAll(ids) {
    const targets = ids.map((id) => byId.get(id)).filter(Boolean);
    if (!targets.length) return;
    rememberFocus(focusRef.current, ids);
    const bodies = targets.map((task) => ({ action: 'delete', task_id: task.id, expected_updated_at: task.updated_at }));
    const outcome = await requestAll(bodies);
    settle();
    if (outcome && !outcome.refused) dispatchSelection({ type: 'clear' });
    report(outcome, bodies, {
      whole: (count) => tn('{count} task is in the trash.', '{count} tasks are in the trash.', count),
      part: (done, count) => tn('{done} of {count} task moved to the trash.', '{done} of {count} tasks moved to the trash.',
        count, { done }),
      back: (body) => ({ action: 'restore', task_id: body.task_id }),
    });
  }
  // The question of the bar (or the reason to cancel under it). Answered, it acts on the tasks it was asked about,
  // which are still the selection (any change of the selection drops the question). Cancelled, the focus goes back
  // to the bar's button that asked, at once: the question's buttons leave the page with it, and the focus does not
  // wait on the page's body for the next frame.
  function answer(question, reason = '') {
    dispatchSelection({ type: 'close' });
    if (question.kind === 'delete') deleteAll(question.ids);
    else moveAll(question.ids, question.status, reason);
  }
  function dismiss(question, refocus) {
    flushSync(() => dispatchSelection({ type: 'close' }));
    if (refocus) root.current?.querySelector('[data-bulk="' + question.from + '"]')?.focus();
  }
  // The window of a decision takes the focus; when it closes, the focus goes back to the task it was on (or to the
  // task now at its place).
  async function decide(feedback) {
    const { kind, task, status, focus } = decision;
    const body = kind === 'delete'
      ? { action: 'delete', task_id: task.id, expected_updated_at: task.updated_at }
      : { action: 'move', task_id: task.id, status, feedback, expected_updated_at: task.updated_at };
    rememberFocus(focus);
    const saved = await request(body);
    settle();
    if (!saved) return;
    setDecision(null);
    if (kind === 'delete') notify(t('{id} is in the trash.', { id: task.id }), [{ action: 'restore', task_id: task.id }]);
  }
  function closeDecision() {
    rememberFocus(decision?.focus);
    settle();
    setDecision(null);
  }
  function open(task) {
    markSeen(task.id);
    onOpen?.(task);
  }
  // The keys Shift+← and Shift+→: the status before or after in the columns of the board (the statuses of the tab
  // in the list).
  function shiftStatus(task, step) {
    const order = shown.board ? shown.board.columns : tabStatuses(current.tab) || STATUSES;
    const at = order.indexOf(task.status);
    const next = at < 0 ? null : order[at + step];
    if (next) move(task, next);
  }
  // The keys Alt+↑ and Alt+↓: one place up or down among the tasks of its status the page shows, in the manual order.
  function shiftPlace(task, step) {
    if (current.order !== 'rank') {
      notify(t('Tasks move up and down by hand in the manual order only.'));
      return;
    }
    if (isClosed(task.status)) return;
    const queue = (columnsOf(tasks)[task.status] || []).filter((item) => shownIds.has(item.id));
    const at = queue.findIndex((item) => item.id === task.id);
    if (step < 0 && at > 0) move(task, task.status, { before: queue[at - 1].id });
    if (step > 0 && at >= 0 && at < queue.length - 1) move(task, task.status, { before: nextInColumn(tasks, queue[at + 1]) });
  }
  // A card dropped on the board (dropPlan): a move with the values of its new lane, those values alone (in its own
  // status outside the manual order), or nothing (where it was). The lane of a completed iteration gives no values.
  function drop(task, from, to) {
    const plan = dropPlan(task, from, to, { group: current.group, manual: current.order === 'rank', project });
    if (!plan) return;
    if (plan.move) move(task, plan.move.status ?? task.status, { before: plan.move.before, lane: plan.lane });
    else edit([task], () => plan.lane);
  }

  // --- the form for a new task -------------------------------------------------------------------------------------
  // The form opens at the top of the list, in a group of a status, or under a column of the board; its task starts
  // in that status and with the values of the filters in force (createValues), never in a completed iteration.
  function startAdd(where = null) {
    const status = where?.status || (current.tab === 'backlog' ? 'backlog' : 'todo');
    if (typeof onNewTask === 'function') {
      onNewTask({ status, values: createValues(current.filters, project) });
      return;
    }
    const from = document.activeElement;
    let place = where;
    if (!place) {
      place = body === 'board' && shown.board.columns.includes(status) ? { where: 'column', status } : { where: 'top', status };
    }
    setAdding({ ...place, from });
  }
  function closeAdd() {
    const from = adding?.from;
    setAdding(null);
    requestAnimationFrame(() => {
      if (from?.isConnected) from.focus();
    });
  }
  const addForm = adding && (
    <QuickAdd key={adding.where + '\u0000' + adding.status + '\u0000' + (adding.key ?? '')} status={adding.status}
      values={createValues(current.filters, project)} request={request} onClose={closeAdd}
      ctx={{ members, me, project, busy, lastAnchor, setLastAnchor }} />
  );

  // --- the keys ----------------------------------------------------------------------------------------------------
  // ↓ and ↑ (j and k): from a task, the next or the previous one (in its column on the board). From elsewhere in the
  // page, the nearest task after or before the focus: the first row of a group from its heading, the first card of a
  // column from its head. With the focus nowhere (on the body), the first or the last task.
  function step(item, direction) {
    if (item) {
      const cell = shown.board ? item.closest('section.board-column') : null;
      const list = cell ? [...cell.querySelectorAll('.tv-card-open')] : openers();
      const at = list.indexOf(item.querySelector('.tk-open, .tv-card-open'));
      if (at >= 0) {
        focusOpener(list[at + direction]);
        return true;
      }
    }
    const list = openers();
    if (!list.length) return false;
    const active = document.activeElement;
    if (!active || active === document.body) {
      focusOpener(direction > 0 ? list[0] : list.at(-1));
      return true;
    }
    const head = active.closest('.tv-col-head');
    if (head) {
      if (direction > 0) focusOpener(root.current.querySelector('section.board-column[data-status="' + CSS.escape(head.dataset.status) + '"] .tv-card-open'));
      return true;
    }
    focusOpener(direction > 0
      ? list.find((button) => active.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING)
      : list.findLast((button) => active.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_PRECEDING));
    return true;
  }
  // ← and → on the board: the card at the same height in the nearest column of the lane that has cards.
  function sideways(item, direction) {
    const cell = item?.closest('section.board-column');
    if (!cell) return false;
    const cells = [...root.current.querySelectorAll('section.board-column')].filter((other) => other.dataset.lane === cell.dataset.lane);
    const row = [...cell.querySelectorAll('.tv-card-open')].indexOf(item.querySelector('.tv-card-open'));
    for (let at = cells.indexOf(cell) + direction; at >= 0 && at < cells.length; at += direction) {
      const cards = [...cells[at].querySelectorAll('.tv-card-open')];
      if (cards.length) {
        focusOpener(cards[Math.min(row, cards.length - 1)]);
        break;
      }
    }
    return true;
  }
  // Shift+↑ and Shift+↓: the selection grows to the next task, or shrinks when it comes back.
  function extend(item, direction) {
    if (!item) return step(null, direction);
    const id = item.dataset.taskId;
    const cell = shown.board ? item.closest('section.board-column') : null;
    const list = [...(cell || root.current).querySelectorAll('[data-task-id]')];
    const next = list[list.indexOf(item) + direction];
    dispatchSelection({ type: 'extend', id, next: next?.dataset.taskId ?? null });
    if (next) focusOpener(next.querySelector('.tk-open, .tv-card-open'));
    return true;
  }
  // A menu from the keys opens at the focused task, else at the bar's button of its kind (or its first button):
  // a button the focus can go back to.
  function keyMenu(kind, task, item) {
    const ids = targetIds(task);
    if (!ids.length) return false;
    const anchor = item?.querySelector('.tk-open, .tv-card-open')
      || root.current.querySelector('.tv-bulk [data-bulk="' + kind + '"]')
      || root.current.querySelector('.tv-bulk [data-bulk]');
    if (!anchor) return false;
    showMenu(kind, ids, anchor);
    return true;
  }
  // The page's keys. Those that move the focus from task to task start in the page or nowhere (on the body): in the
  // app's sidebar or another part of the window they are left to it and the browser. The others act from anywhere a
  // key of the page reaches (boardKeysQuiet).
  function act(action) {
    if (!root.current) return false;
    const active = document.activeElement;
    const nowhere = !active || active === document.body;
    const inside = !nowhere && root.current.contains(active);
    const item = inside ? active.closest('[data-task-id]') : null;
    const task = item ? byId.get(item.dataset.taskId) : null;
    switch (action) {
      case 'search':
        root.current.querySelector('[data-board-search]')?.focus();
        return true;
      case 'new':
        startAdd();
        return true;
      case 'layout':
        // The focus stays with its task: on its card after the switch to the board, on its row after the way back.
        rememberFocus(task?.id);
        settle();
        change({ layout: layout === 'board' ? 'list' : 'board' });
        return true;
      case 'clear':
        // Escape closes the top-most thing only: the bar's question (the reason to cancel several tasks among them),
        // else the selection.
        if (selection.question) {
          dismiss(selection.question, false);
          return true;
        }
        if (!selected.size) return false;
        clearSelection();
        return true;
      case 'next':
      case 'previous':
        return (inside || nowhere) && step(item, action === 'next' ? 1 : -1);
      case 'left':
      case 'right':
        return Boolean(shown.board) && sideways(item, action === 'right' ? 1 : -1);
      case 'select':
        if (!task) return false;
        toggle(task);
        return true;
      case 'extend-up':
      case 'extend-down':
        return (inside || nowhere) && extend(item, action === 'extend-down' ? 1 : -1);
      case 'status':
      case 'assignee':
      case 'priority':
      case 'labels':
      case 'estimate':
      case 'menu':
        return keyMenu(action === 'menu' ? 'actions' : action, task, item);
      // The iteration is the field cycle of a task, and the menu and the bar's button are of that kind.
      case 'iteration':
        return keyMenu('cycle', task, item);
      case 'move-left':
      case 'move-right':
        if (!task) return false;
        shiftStatus(task, action === 'move-right' ? 1 : -1);
        return true;
      case 'move-up':
      case 'move-down':
        if (!task) return false;
        shiftPlace(task, action === 'move-down' ? 1 : -1);
        return true;
      default:
        // Enter is the focused button's own: it opens its task.
        return false;
    }
  }
  latest.current = { open, select, showMenu, targetIds, drop, notify, act, startAdd };
  // The page's keys while no field has the focus and no window is open (boardKeysQuiet); a key it does not use is
  // left to the browser and the app.
  useEffect(() => {
    function onKey(event) {
      if (boardKeysQuiet(event, document)) return;
      const action = boardKeyAction(event);
      if (action && latest.current.act(action)) event.preventDefault();
    }
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);
  // The C key, the New task button of the sidebar and the command menu open the form for a new task here.
  useEffect(() => newTaskRequests.receive(() => latest.current.startAdd()), []);

  // --- the page ----------------------------------------------------------------------------------------------------
  // A tab's name in a span of its own, which ends with an ellipsis when the bar is narrow (the title keeps it whole).
  const tabs = [
    ...TABS.map((id) => ({ id, label: <span className="tv-tab-name">{TAB_NAMES[id]}</span> })),
    { id: 'team', label: <span className="tv-tab-name">{t('Team work')}</span> },
    { id: 'deps', label: <span className="tv-tab-name">{t('Dependencies')}</span> },
    ...views.map((item) => ({ id: item.id, label: <span className="tv-tab-name" title={item.name}>{item.name}</span> })),
  ];
  function handleTab(id) {
    if (id === 'team' || id === 'deps') {
      setSpecialTab(id);
      clearSelection();
      setAdding(null);
      return;
    }
    setSpecialTab('');
    selectTab(id);
  }
  const trash = project?.trash || EMPTY;
  const moreItems = [
    { id: 'limits', label: t('Work-in-progress limits'), icon: Gauge },
    ...(trash.length ? [{ id: 'trash', label: t('Trash ({count})', { count: trash.length }), icon: Trash2 }] : []),
    { id: 'keys', label: t('Keyboard shortcuts'), icon: Keyboard, hint: '?' },
  ];
  // A button that goes away gives the focus to the button that brought it: the Filter button after "Clear filters",
  // the page's menu button after its panels.
  const focusLater = (selector) => requestAnimationFrame(() => root.current?.querySelector(selector)?.focus());
  const clearFilters = () => {
    change({ filters: {} });
    setQuery('');
    focusLater('[data-tv-filter]');
  };
  const closePanel = () => {
    setPanel(null);
    requestAnimationFrame(() => moreButton.current?.focus());
  };
  let body = layout;
  if (specialTab) body = specialTab;
  else if (!tasks.length) body = 'none';
  else if (!shownIds.size && filtered) body = 'nomatch';
  else if (layout === 'list' && !shown.groups.length) body = 'empty';
  // Done and Canceled start folded, unless the filters ask for them (a link to the finished tasks, say).
  const wanted = current.filters.status || EMPTY;
  const folded = (group) => {
    const saved = folds[current.group + ':' + group.key];
    if (typeof saved === 'boolean') return saved;
    return (group.status === 'done' || group.status === 'canceled') && !wanted.includes(group.status);
  };
  const columnFold = (status, value) => (value === 'auto' && wanted.includes(status) ? 'open' : value);
  function fold(group, value) {
    const next = { ...folds, [current.group + ':' + group.key]: value };
    setFolds(next);
    saveStored('tasks.fold.' + pid, next);
  }
  function foldColumn(status, value) {
    if (status === 'done') {
      setDoneOpen(value);
      saveStored('board.doneopen', value);
    } else {
      setCanceledOpen(value);
      saveStored('board.canceledopen', value);
    }
  }
  const tabEmpty = {
    active: t('Tasks show here while they are planned or under way: in To do, In progress, Blocked and To review.'),
    backlog: t('Accepted tasks wait here until they are planned.'),
  };
  const menuTargets = menu ? menu.ids.map((id) => byId.get(id)).filter(Boolean) : EMPTY;
  const question = selection.question;
  const confirm = question && question.kind !== 'cancel' && {
    text: question.kind === 'delete'
      ? tn('Delete {count} task?', 'Delete {count} tasks?', question.ids.length)
      : tn('Accept {count} result without reading it?', 'Accept {count} results without reading them?', question.accepted),
    label: question.kind === 'delete' ? t('Delete') : t('Accept the result'),
    danger: question.kind === 'delete',
    run: () => answer(question),
    cancel: () => dismiss(question, true),
  };

  return (
    <div className="tv-page" ref={root} onFocus={trackFocus}>
      <ViewBar tabs={tabs} tab={specialTab || current.tab} onTab={handleTab} view={specialTab ? null : view}
        dirty={specialTab ? false : dirty} busy={busy}
        canAdd={!specialTab && Boolean(teamRequest) && views.length < MAX_VIEWS} onSave={saveView} onRename={renameView}
        onUpdate={updateView} onReset={() => setPage((old) => ({ ...old, draft: null }))} onDelete={deleteView}>
        <label className="tv-search">
          <Search size={14} aria-hidden="true" />
          <input data-board-search value={query} placeholder={t('Search for a task')} aria-label={t('Search for a task')}
            onChange={(event) => setQuery(event.target.value)}
            onKeyDown={(event) => {
              if (event.key !== 'Escape') return;
              event.stopPropagation();
              if (query) setQuery('');
              else event.currentTarget.blur();
            }} />
          {query && (
            <button type="button" aria-label={t('Clear the search')} title={t('Clear the search')} onClick={() => setQuery('')}>
              <X size={13} aria-hidden="true" />
            </button>
          )}
        </label>
        <FilterButton filters={current.filters} onChange={(filters) => change({ filters })} tasks={tasks} ctx={filterCtx} />
        {!specialTab && <DisplayMenu state={current} onChange={change} />}
        {!specialTab && (
          <div className="tv-switch" role="group" aria-label={t('Layout')}>
            <button type="button" aria-pressed={layout === 'list'} aria-label={t('List')} title={t('List')}
              onClick={() => change({ layout: 'list' })}>
              <List size={15} aria-hidden="true" />
            </button>
            <button type="button" aria-pressed={layout === 'board'} aria-label={t('Board')} title={t('Board')}
              onClick={() => change({ layout: 'board' })}>
              <Columns3 size={15} aria-hidden="true" />
            </button>
          </div>
        )}
        <button ref={moreButton} type="button" className="tv-icon" aria-haspopup="menu" aria-expanded={moreOpen}
          aria-label={t('More actions')} title={t('More actions')} onClick={() => setMoreOpen((value) => !value)}>
          <Ellipsis size={15} aria-hidden="true" />
        </button>
      </ViewBar>
      {moreOpen && (
        <Menu anchor={moreButton.current} items={moreItems} onClose={() => setMoreOpen(false)}
          onSelect={(item) => {
            if (item.id === 'keys') shortcutHelpRequests.send();
            else setPanel(panel === item.id ? null : item.id);
          }} />
      )}
      <FilterChips filters={current.filters} onChange={(filters) => change({ filters })} tasks={tasks} ctx={filterCtx}
        summary={filtered ? t('{shown} of {count}', { shown: specialTab ? specialTasks.length : shownIds.size, count: specialTab ? tasks.length : tabCount }) : ''} />
      {legacy.length > 0 && (
        <div className="tv-offer" role="group" aria-label={t('Views of the old board')}>
          <span>
            {tn('This browser keeps {count} view of the old board. Saved to the project, it becomes a tab for everyone.',
              'This browser keeps {count} views of the old board. Saved to the project, they become tabs for everyone.', legacy.length)}
          </span>
          <button type="button" className="btn small primary" disabled={busy || !teamRequest || !room}
            title={room ? undefined : t('A project keeps at most {count} views.', { count: MAX_VIEWS })} onClick={keepLegacy}>
            {t('Save to the project')}
          </button>
          <button type="button" className="btn small" onClick={() => { dropLegacy(); focusAfterOffer(); }}>{t('Discard')}</button>
        </div>
      )}
      {panel === 'limits' && (
        <Limits board={project?.board} busy={busy} request={request} onClose={closePanel} notify={notify} />
      )}
      {panel === 'trash' && <Trash items={trash} busy={busy} request={request} onClose={closePanel} />}
      {cancel && byId.has(cancel.id) && (
        <CancelForm targets={[byId.get(cancel.id)]} busy={busy} onDone={confirmCancel} onClose={closeCancel} />
      )}
      {question?.kind === 'cancel' && (
        <CancelForm targets={question.ids.map((id) => byId.get(id)).filter(Boolean)} busy={busy}
          onDone={(reason) => answer(question, reason)} onClose={() => dismiss(question, true)} />
      )}
      {selected.size > 0 && (
        <BulkBar count={selected.size} busy={busy} confirm={confirm}
          onMenu={(kind, anchor) => showMenu(kind, [...selected], anchor)}
          onDelete={() => remove([...selected].map((id) => byId.get(id)).filter(Boolean))}
          onSelectAll={selected.size < shownIds.size ? () => dispatchSelection({ type: 'set', ids: shownIds }) : null}
          onClear={clearSelection} />
      )}
      {adding?.where === 'top' && <div className="tv-add-top">{addForm}</div>}
      {body === 'none' && (
        <EmptyState icon={ListTodo} title={t('No tasks yet')}
          text={t('A task is a piece of work in the System: agents take tasks from To do and bring the results back for review. Add the first one, or ask an agent to plan the work.')}
          action={{ label: t('New task'), onClick: () => startAdd({ where: 'top', status: current.tab === 'backlog' ? 'backlog' : 'todo' }) }} />
      )}
      {body === 'nomatch' && (
        <EmptyState icon={SearchX} title={t('No tasks match')}
          text={t('No task of this tab matches the filters and the search.')}
          action={{ label: t('Clear filters'), onClick: clearFilters }} />
      )}
      {body === 'empty' && (
        <EmptyState icon={ListTodo} title={t('No tasks here')} text={tabEmpty[current.tab] || t('No tasks in this view.')}
          action={{ label: t('New task'), onClick: () => startAdd({ where: 'top', status: current.tab === 'backlog' ? 'backlog' : 'todo' }) }} />
      )}
      {body === 'list' && (
        <TaskList groups={shown.groups} grouping={current.group} ctx={ctx} folded={folded} onFold={fold}
          onAdd={(group) => startAdd({ where: 'group', key: group.key, status: group.status })}
          adding={adding?.where === 'group' ? adding.key : null} addForm={addForm} focusedId={focusedId} selected={selected} />
      )}
      {body === 'board' && (
        <BoardView board={shown.board} grouping={current.group} manual={current.order === 'rank'} ctx={ctx}
          folds={{ done: columnFold('done', doneOpen), canceled: columnFold('canceled', canceledOpen) }} onFold={foldColumn}
          onAdd={(status) => startAdd({ where: 'column', status })}
          adding={adding?.where === 'column' ? adding.status : null} addForm={addForm} focusedId={focusedId} selected={selected} />
      )}
      {body === 'team' && (
        <div className="tv-subview">
          <WorkBoard
            tasks={specialTasks}
            members={members}
            me={me}
            total={tasks.length}
            drafts={draftsCount}
            onDrafts={onDrafts}
            inbox={inbox}
            inboxCount={inboxCount}
            onOpen={open}
          />
          {!specialTasks.length && <p className="muted">{t('No matching tasks.')}</p>}
        </div>
      )}
      {body === 'deps' && (
        <div className="tv-subview">
          <TaskGraph
            tasks={specialTasks}
            allTasks={tasks}
            members={members}
            onOpen={open}
          />
          {!specialTasks.length && <p className="muted">{t('No matching tasks.')}</p>}
        </div>
      )}
      <div className="tv-toast" role="status">
        {notice && (
          <p className="tv-notice">
            <span>{notice.text}</span>
            {notice.undo && (
              <button type="button" className="textbtn" disabled={busy} onClick={undo}>
                <Undo2 size={13} aria-hidden="true" /> {t('Undo')}
              </button>
            )}
          </p>
        )}
      </div>
      {menu && menuTargets.length > 0 && (
        <TaskMenu key={menu.n} menu={menu} onClose={() => setMenu((old) => (old && old.n === menu.n ? null : old))}
          chain={(kind) => setMenu((old) => ({ ...menu, kind, n: (old?.n || menu.n) + 1 }))}
          ctx={{ tasks, byId, members, me, project, order: current.order, selected }}
          actions={{ open, setStatus, edit, reorder, select: toggle, remove }} />
      )}
      {decision && (
        <Decision decision={decision} busy={busy} onClose={closeDecision} onDone={decide} onOpen={open} />
      )}
    </div>
  );
}
