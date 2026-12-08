import React from 'react';
import { IterationCcw, ListTree, Milestone } from 'lucide-react';
import { language, t, tn } from '../i18n.mjs';
import { today } from '../taskBoard.mjs';
import { Avatar, LabelChip } from '../TaskFields.jsx';
import PriorityIcon from '../shell/icons/PriorityIcon.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { cycleTitle } from './fields.mjs';
import { isClosed } from './status.mjs';
import { DEFAULT_SHOW, dueState, shownLabels, subtaskProgress } from './taskRow.mjs';
import './tasks.css';

// One row of a task list, shared by the Tasks list, My tasks, Triage and Cycles:
//
//   <TaskRow task members project? show? focused? selected? onOpen onSelect? onContext? depth? trailing? />
//
// Left to right: the priority, the ID (as it is: an old ID or an agent's own has no project key, and a list of
// several projects names the project in the header of its group), the status, the title, then (each only when the
// task has it and show names it) the labels, the cycle (cycleTitle, as the board's cards name it), the milestone,
// the estimate, the sub-tasks, the due day and the assignee (with
// assignee in show always: a task nobody owns gets the empty avatar of the board's cards, named "Unassigned" for
// screen readers, so the due days of the rows line up). The row is
// role="row" with role="gridcell" cells, for a list of role="grid" or "treegrid" around it; the whole row is one
// button that calls onOpen(task).
// - members: snapshot.members, for the assignee's avatar (an agent gets the bot mark of the board's cards).
// - project: the project document, for the names of the cycle and the milestone and for the sub-tasks; without it
//   those three show nothing (My tasks lists tasks of other projects).
// - show: the columns right of the title, DEFAULT_SHOW by default (src/tasks/taskRow.mjs).
// - focused: the row the keyboard is on (--hover with a bar on the left); selected: ticked for a bulk action.
// - onSelect(task, checked): adds a check box, shown on hover, on focus and while selected.
// - onContext(task, {x, y}): the context menu was asked for at that point (open a Menu there).
// - depth: the level of a sub-task, indented by 20 px a level. trailing: a node after the assignee, outside the
//   button (a menu button, say).
export default function TaskRow({
  task,
  members,
  project = null,
  show = DEFAULT_SHOW,
  focused = false,
  selected = false,
  onOpen,
  onSelect,
  onContext,
  depth = 0,
  trailing = null,
}) {
  const has = (column) => show.includes(column);
  const closed = isClosed(task.status);
  const { id } = task;
  const labels = has('labels') ? shownLabels(task.labels, 2) : { shown: [], more: 0 };
  const cycle = has('cycle') && task.cycle ? project?.cycles?.find((item) => item.id === task.cycle) : null;
  const milestone = has('milestone') && task.milestone ? project?.milestones?.find((item) => item.id === task.milestone) : null;
  const estimate = has('estimate') && typeof task.estimate === 'number' ? task.estimate : null;
  const subtasks = has('subtasks') && project ? subtaskProgress(task, project.tasks) : { done: 0, total: 0 };
  const due = has('due') && task.due ? dueState(task, today()) : '';
  const owner = has('assignee') ? task.owner : '';
  return (
    <div role="row" className={'tk-row' + (focused ? ' focused' : '') + (selected ? ' selected' : '')} data-task-id={task.id}
      aria-selected={onSelect ? selected : undefined} style={depth ? { '--tk-depth': depth } : undefined}
      onContextMenu={onContext ? (event) => {
        event.preventDefault();
        onContext(task, { x: event.clientX, y: event.clientY });
      } : undefined}>
      {onSelect && (
        <div role="gridcell" className="tk-check">
          <input type="checkbox" checked={selected} aria-label={t('Select {id}', { id })}
            onChange={(event) => onSelect(task, event.target.checked)} />
        </div>
      )}
      <div role="gridcell" className="tk-cell">
        <button type="button" className="tk-open" onClick={() => onOpen(task)}>
          <PriorityIcon priority={task.priority} />
          <span className="tk-id">{id}</span>
          <StatusIcon status={task.status} />
          <span className={'tk-title' + (closed ? ' closed' : '') + (task.status === 'canceled' ? ' canceled' : '')}>
            {task.label || task.id}
          </span>
          <span className="tk-fill" />
          {labels.shown.map((name) => <LabelChip key={name} name={name} />)}
          {labels.more > 0 && <span className="tk-more">+{labels.more}</span>}
          {cycle && (
            <span className="tk-chip">
              <IterationCcw size={11} aria-hidden="true" />
              {cycleTitle(cycle)}
            </span>
          )}
          {milestone && (
            <span className="tk-chip">
              <Milestone size={11} aria-hidden="true" />
              {milestone.name}
            </span>
          )}
          {estimate !== null && <span className="tk-chip">{tn('{count} point', '{count} points', estimate)}</span>}
          {subtasks.total > 0 && (
            <span className={'tk-chip' + (subtasks.done === subtasks.total ? ' full' : '')}
              title={t('Subtasks: {done} of {all} done', { done: subtasks.done, all: subtasks.total })}>
              <ListTree size={11} aria-hidden="true" />
              {subtasks.done}/{subtasks.total}
            </span>
          )}
          {task.due && has('due') && (
            <span className={'tk-due' + (due ? ' ' + due : '')} title={t('Due {date}', { date: task.due })}>
              {new Date(task.due + 'T12:00:00').toLocaleDateString(language, { day: 'numeric', month: 'short' })}
            </span>
          )}
          {has('assignee') && (
            <>
              <Avatar name={owner || ''} members={members} size={18} />
              <span className="tk-sr">{owner || t('Unassigned')}</span>
            </>
          )}
        </button>
      </div>
      {trailing && <div role="gridcell" className="tk-trailing">{trailing}</div>}
    </div>
  );
}
