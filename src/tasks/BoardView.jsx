import React, { memo, useCallback, useRef, useState } from 'react';
import { Ellipsis, IterationCcw, ListTree, MapPin, Milestone, Plus } from 'lucide-react';
import { t, tn } from '../i18n.mjs';
import { Avatar, DueChip, LabelChip } from '../TaskFields.jsx';
import PriorityIcon from '../shell/icons/PriorityIcon.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { beforeOf, dropAction, overLimit, subtaskProgress } from '../taskBoard.mjs';
import { anchorAddress } from '../system.mjs';
import { elementName, sinceText } from '../team.mjs';
import { isClosed, statusName } from './status.mjs';
import TaskSignals from './TaskSignals.jsx';
import { GROUP_LIMIT, ParentChip } from './TaskList.jsx';
import { cycleTitle } from './fields.mjs';
import { CREATE_STATUSES } from './viewState.mjs';

// The board layout of the Tasks page: a column for each status of the tab, and with a grouping other than the status
// a lane for each group across the columns. A card moves by dragging: into another column (the server's rules say
// which columns take it: every column that refuses looks refused while the card is dragged, and a card dropped there
// says why), up or down within its column in the manual order, and into another lane, which gives it that lane's
// assignee, priority, cycle or milestone. The keys of the page do the same without a mouse (src/boardKeys.mjs).
// Done and Canceled fold away past FOLD_LIMIT cards, and a cell shows its first GROUP_LIMIT cards and a button for
// more. The columns sit side by side at least 264 px wide; a narrow window scrolls the board sideways in its own
// area.

export const FOLD_LIMIT = 30;
const FOLDING = ['done', 'canceled'];

function foldText(status, folded, count) {
  if (status === 'done') return folded ? t('Show the finished tasks ({count})', { count }) : t('Fold the finished tasks');
  return folded ? t('Show the canceled tasks ({count})', { count }) : t('Fold the canceled tasks');
}

function LaneIcon({ grouping, lane, members }) {
  if (grouping === 'assignee') return <Avatar name={lane.key} members={members} size={16} />;
  if (grouping === 'priority') return <PriorityIcon priority={lane.key} />;
  if (grouping === 'cycle') return <IterationCcw size={14} aria-hidden="true" />;
  if (grouping === 'milestone') return <Milestone size={14} aria-hidden="true" />;
  if (grouping === 'area') return <MapPin size={14} aria-hidden="true" />;
  return null;
}

// A chip with an icon and a text that ends with an ellipsis when it is too long; its title holds the whole text.
function TextChip({ icon: Icon, text, title = text }) {
  return (
    <span className="tk-chip" title={title}>
      <Icon size={11} aria-hidden="true" />
      <span className="tv-chip-text">{text}</span>
    </span>
  );
}

// The map element a task is pinned to.
function ElementChip({ anchor, ctx }) {
  const name = elementName(anchor, (id) => ctx.elements.get(id)?.label || id);
  return <TextChip icon={MapPin} text={name} title={t('Pinned to the System element') + ': ' + name} />;
}

// A card: the priority, the ID and the assignee, the title, then what the display shows and the signals. The card
// opens the task; with Shift, Ctrl or Cmd held it is ticked instead. Its menu button and its context menu hold the
// actions of the task. lane and next (the card after it in its cell, or null) tell a drag where it came from.
const Card = memo(function Card({ task, lane, next, ctx, focused, selected, dragging, onDragStart, onDragEnd }) {
  const has = (name) => ctx.show.includes(name);
  const cycle = has('cycle') && task.cycle ? ctx.project?.cycles?.find?.((item) => item.id === task.cycle) : null;
  const milestone = has('milestone') && task.milestone ? ctx.project?.milestones?.find?.((item) => item.id === task.milestone) : null;
  const anchor = has('element') && task.anchors?.length ? ctx.elements.get(anchorAddress(task.anchors[0])) : null;
  const subtasks = subtaskProgress(task, ctx.tasks);
  const labels = has('labels') ? (task.labels || []).slice(0, 3) : [];
  return (
    <li data-id={task.id} data-task-id={task.id}
      className={'tv-card' + (focused ? ' focused' : '') + (selected ? ' selected' : '') + (dragging ? ' dragging' : '')}
      draggable onDragStart={(event) => onDragStart(event, { task, lane, next })} onDragEnd={onDragEnd}
      onContextMenu={(event) => {
        event.preventDefault();
        ctx.context(task, { x: event.clientX, y: event.clientY });
      }}>
      <button type="button" className="tv-card-open"
        aria-label={t('Open the task {id}: {label}', { id: task.id, label: task.label || task.id })}
        onClick={(event) => {
          if (event.shiftKey || event.metaKey || event.ctrlKey) ctx.select(task, !selected);
          else ctx.open(task);
        }}>
        <span className="tv-card-top">
          {has('priority') && <PriorityIcon priority={task.priority} />}
          {has('id') && <span className="tv-card-id">{task.id}</span>}
          <span className="tv-fill" />
          {has('assignee') && <Avatar name={task.owner} members={ctx.members} size={18} />}
        </span>
        <span className={'tv-card-title' + (task.status === 'canceled' ? ' canceled' : '')}>{task.label || task.id}</span>
        <span className="tv-card-meta">
          {labels.map((name) => <LabelChip key={name} name={name} />)}
          {has('due') && <DueChip task={task} day={ctx.day} />}
          {has('estimate') && typeof task.estimate === 'number' && (
            <span className="tk-chip">{tn('{count} point', '{count} points', task.estimate)}</span>
          )}
          {cycle && <TextChip icon={IterationCcw} text={cycleTitle(cycle)} />}
          {milestone && <TextChip icon={Milestone} text={milestone.name} />}
          {anchor && <ElementChip anchor={anchor} ctx={ctx} />}
          {subtasks.total > 0 && (
            <span className={'tk-chip' + (subtasks.done === subtasks.total ? ' full' : '')}
              title={t('Subtasks: {done} of {all} done', { done: subtasks.done, all: subtasks.total })}>
              <ListTree size={11} aria-hidden="true" />
              {subtasks.done}/{subtasks.total}
            </span>
          )}
          <ParentChip task={task} ctx={ctx} />
          <TaskSignals task={task} ctx={ctx} checklist />
          {has('updated') && task.updated_at && <span className="tv-extra-updated">{sinceText(task.updated_at)}</span>}
        </span>
      </button>
      <button type="button" className="tv-card-menu" aria-haspopup="menu"
        aria-label={t('Actions of the task {id}', { id: task.id })} title={t('Actions')}
        onClick={(event) => ctx.menuFor(task, event.currentTarget)}>
        <Ellipsis size={14} aria-hidden="true" />
      </button>
    </li>
  );
});

// board: boardLanes of src/tasks/viewState.mjs. grouping: the state's group; manual: the state orders by hand (the
// rank), so a card can move up and down. ctx: the page's (tasks, members, project, elements, show, day, wip, totals
// (status -> how many tasks of the project have it), open, select, context, menuFor, drop(task, from, to), notify and
// the signals' maps); drop gets the cell the card came from ({status, lane, next}) and the one it was dropped on
// ({status, lane, before}), as dropPlan of src/tasks/taskChanges.mjs reads them. folds: {done, canceled} as 'auto',
// 'open' or 'closed'; onFold(status, value). onAdd(status) opens the form for a new task in a column, adding is that
// status and addForm the form.
export default function BoardView({ board, grouping, manual, ctx, folds, onFold, onAdd, adding, addForm, focusedId, selected }) {
  // The card being dragged: {task, lane, next}, where it came from.
  const [drag, setDrag] = useState(null);
  // The cell under the dragged card: {status, lane, before}.
  const [over, setOver] = useState(null);
  // Why the last cell the card was over refuses it. A refused drop ends with the browser leaving that cell, so only a
  // cell that takes the card, or leaving for another element, forgets the reason; the end of the drag says it.
  const refused = useRef('');
  // How many cards each cell shows beyond the first GROUP_LIMIT, by lane and status.
  const [more, setMore] = useState({});
  const grouped = grouping !== 'status' && grouping !== 'none';
  const counts = Object.fromEntries(board.columns.map((status) => [
    status,
    board.lanes.reduce((sum, lane) => sum + (lane.cells[status]?.length || 0), 0),
  ]));
  const dragged = drag?.task;
  const actions = dragged ? Object.fromEntries(board.columns.map((status) => [status, dropAction(dragged, status, ctx.tasks)])) : {};
  const foldable = (status) => FOLDING.includes(status) && counts[status] > FOLD_LIMIT;
  const folded = (status) => foldable(status) && folds[status] !== 'open';

  // The handlers of the cards stay the same functions from one drawing to the next, so a card that did not change is
  // not drawn again (Card is memo).
  const latest = useRef(null);
  latest.current = { notify: ctx.notify };
  const dragStart = useCallback((event, from) => {
    event.dataTransfer.effectAllowed = 'move';
    event.dataTransfer.setData('text/plain', from.task.id);
    refused.current = '';
    // The browser takes its picture of the card first; marking it at once would leave nothing to drag.
    requestAnimationFrame(() => setDrag(from));
  }, []);
  const dragEnd = useCallback(() => {
    const reason = refused.current;
    refused.current = '';
    setDrag(null);
    setOver(null);
    // A card let go over a column that refuses it: the drop never happened, so say why.
    if (reason) latest.current.notify(reason);
  }, []);

  function cell(lane, status) {
    const list = lane.cells[status] || [];
    const action = actions[status];
    const refuse = action?.kind === 'refuse';
    const here = over && over.status === status && over.lane === lane.key;
    const ordered = manual && !isClosed(status);
    const key = lane.key + '\u0000' + status;
    const limit = GROUP_LIMIT + (more[key] || 0);
    const cards = folded(status) ? [] : list.slice(0, limit);
    const name = statusName(status) + (grouped ? ' · ' + lane.title : '');
    function dragOver(event) {
      if (!drag) return;
      event.preventDefault();
      event.dataTransfer.dropEffect = refuse ? 'none' : 'move';
      refused.current = refuse ? action.reason : '';
      let before = null;
      if (ordered && !refuse) {
        const items = [...event.currentTarget.querySelectorAll('li[data-id]')].filter((item) => item.dataset.id !== dragged.id);
        const at = items.findIndex((item) => {
          const box = item.getBoundingClientRect();
          return event.clientY < box.top + box.height / 2;
        });
        before = beforeOf(cards, dragged.id, at < 0 ? items.length : at);
      }
      if (!here || over.before !== before) setOver({ status, lane: lane.key, before });
    }
    return (
      <section key={key} className={'board-column ' + status + (refuse ? ' refuse' : '') + (here ? ' over' : '')}
        aria-label={name} data-status={status} data-lane={lane.key} title={refuse ? action.reason : undefined}
        onDragOver={dragOver}
        onDragLeave={(event) => {
          const to = event.relatedTarget;
          if (to && event.currentTarget.contains(to)) return;
          if (here) setOver(null);
          // Left for another element: no refused drop here. (Without one, the drag left the window or a refused drop
          // ended it.)
          if (to) refused.current = '';
        }}
        onDrop={(event) => {
          event.preventDefault();
          const from = drag;
          const before = here ? over.before : null;
          refused.current = '';
          setDrag(null);
          setOver(null);
          if (from && !refuse) ctx.drop(from.task, { status: from.task.status, lane: from.lane, next: from.next }, { status, lane: lane.key, before });
        }}>
        {here && refuse && <p className="tv-drop-note" role="status">{action.reason}</p>}
        {here && action?.kind === 'accept' && <p className="tv-drop-note ok">{t('Drop to accept the result')}</p>}
        {here && action?.kind === 'changes' && <p className="tv-drop-note">{t('Drop to ask for changes')}</p>}
        <ul className="tv-cards">
          {cards.map((task, at) => (
            <React.Fragment key={task.id}>
              {here && ordered && !refuse && over.before === task.id && <li className="tv-drop-line" aria-hidden="true" />}
              <Card task={task} lane={lane.key} next={cards[at + 1]?.id ?? null} ctx={ctx} focused={focusedId === task.id}
                selected={selected.has(task.id)} dragging={dragged?.id === task.id} onDragStart={dragStart} onDragEnd={dragEnd} />
            </React.Fragment>
          ))}
          {here && ordered && !refuse && over.before === null && <li className="tv-drop-line" aria-hidden="true" />}
        </ul>
        {!folded(status) && list.length > limit && (
          <button type="button" className="tv-more" onClick={() => setMore({ ...more, [key]: (more[key] || 0) + GROUP_LIMIT })}>
            {t('Show more tasks ({count})', { count: list.length - limit })}
          </button>
        )}
      </section>
    );
  }

  return (
    <div className={'tv-board' + (drag ? ' dragging' : '')} role="region" aria-label={t('Board')}>
      <div className="tv-board-grid" style={{ '--tv-columns': board.columns.length }}>
        {board.columns.map((status) => {
          const limit = ctx.wip[status];
          const total = ctx.totals.get(status) || 0;
          const full = overLimit(total, limit);
          return (
            <div key={status} className={'tv-col-head ' + status} data-status={status}>
              <div className="tv-col-line">
                <StatusIcon status={status} />
                <span className="tv-col-name">{statusName(status)}</span>
                <span className={'tv-col-count' + (full ? ' over' : '')}
                  title={limit ? (full ? t('More than the limit of {limit}', { limit }) : t('Limit: {limit}', { limit })) : undefined}>
                  {limit ? total + ' / ' + limit : counts[status]}
                </span>
                <span className="tv-fill" />
                {CREATE_STATUSES.includes(status) && (
                  <button type="button" className="tv-icon" onClick={() => onAdd(status)}
                    aria-label={t('Add a task to {status}', { status: statusName(status) })}
                    title={t('Add a task to {status}', { status: statusName(status) })}>
                    <Plus size={14} aria-hidden="true" />
                  </button>
                )}
              </div>
              {foldable(status) && (
                <button type="button" className="tv-col-fold" aria-expanded={!folded(status)}
                  onClick={() => onFold(status, folded(status) ? 'open' : 'closed')}>
                  {foldText(status, folded(status), counts[status])}
                </button>
              )}
              {adding === status && addForm}
            </div>
          );
        })}
        {board.lanes.map((lane) => (
          <React.Fragment key={lane.key || '\u0000'}>
            {grouped && (
              <div className="tv-lane-head">
                <LaneIcon grouping={grouping} lane={lane} members={ctx.members} />
                <span className="tv-lane-title">{lane.title}</span>
                <span className="tv-group-count">{lane.total}</span>
              </div>
            )}
            {board.columns.map((status) => cell(lane, status))}
          </React.Fragment>
        ))}
      </div>
    </div>
  );
}
