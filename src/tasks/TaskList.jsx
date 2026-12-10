import React, { memo, useState } from 'react';
import { ChevronRight, CornerDownRight, IterationCcw, MapPin, Milestone, Plus } from 'lucide-react';
import { t } from '../i18n.mjs';
import { Avatar } from '../TaskFields.jsx';
import PriorityIcon from '../shell/icons/PriorityIcon.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { anchorAddress } from '../system.mjs';
import { elementName, sinceText } from '../team.mjs';
import TaskRow from './TaskRow.jsx';
import TaskSignals from './TaskSignals.jsx';
import { LabelDot } from './TaskMenus.jsx';
import { CREATE_STATUSES } from './viewState.mjs';

// The list layout of the Tasks page: a heading for each group (its icon, its name, how many tasks it holds, the
// fold, and a + where a task can start in the group's status) and the rows of TaskRow under it, a sub-task one level
// in under its parent. A group shows its first GROUP_LIMIT rows and a button for more, so a group of thousands stays
// quick. The rows are a grid for a screen reader; the page's keys move through them (src/boardKeys.mjs).

export const GROUP_LIMIT = 100;

// The columns of TaskRow right of the title that the display's shown properties ask for; the sub-tasks always show.
const ROW_COLUMNS = ['labels', 'cycle', 'milestone', 'estimate', 'due', 'assignee'];
export const rowColumns = (show) => [...show.filter((name) => ROW_COLUMNS.includes(name)), 'subtasks'];

// The parts TaskRow always draws (the ID, the status, the priority) that the display can hide, as classes of the
// list.
export function hiddenParts(show) {
  return ['id', 'status', 'priority'].filter((name) => !show.includes(name)).map((name) => ' tv-hide-' + name).join('');
}

function GroupIcon({ grouping, group, members }) {
  switch (grouping) {
    case 'status':
      return <StatusIcon status={group.key} />;
    case 'assignee':
      return <Avatar name={group.key} members={members} size={16} />;
    case 'priority':
      return <PriorityIcon priority={group.key} />;
    case 'cycle':
      return <IterationCcw size={14} aria-hidden="true" />;
    case 'milestone':
      return <Milestone size={14} aria-hidden="true" />;
    case 'area':
      return <MapPin size={14} aria-hidden="true" />;
    case 'label':
      return group.key ? <LabelDot name={group.key} /> : null;
    default:
      return null;
  }
}

// The parent of a sub-task that is not drawn under it (another group, another column, or nesting off).
export function ParentChip({ task, ctx }) {
  const parent = task.parent ? ctx.byId.get(task.parent) : null;
  if (!parent) return null;
  return (
    <span className="board-chip" title={t('Subtask of {label}', { label: parent.label || parent.id })}>
      <CornerDownRight size={11} aria-hidden="true" /> {parent.id}
    </span>
  );
}

// What a row shows after the assignee: the signals that ask for attention, the parent of a sub-task shown on its
// own, then the map element and the time of the last change when the display shows them.
export function RowExtras({ task, ctx, nested }) {
  const anchor = ctx.show.includes('element') && task.anchors?.length ? ctx.elements.get(anchorAddress(task.anchors[0])) : null;
  const name = anchor ? elementName(anchor, (id) => ctx.elements.get(id)?.label || id) : '';
  return (
    <span className="tv-extras">
      <TaskSignals task={task} ctx={ctx} />
      {!nested && <ParentChip task={task} ctx={ctx} />}
      {anchor && (
        <span className="tv-extra-element" title={t('Pinned to the System element') + ': ' + name}>
          <MapPin size={11} aria-hidden="true" />
          <span className="tv-chip-text">{name}</span>
        </span>
      )}
      {ctx.show.includes('updated') && task.updated_at && <span className="tv-extra-updated">{sinceText(task.updated_at)}</span>}
    </span>
  );
}

// One row; drawn again only when its task, its place or its state changes, so moving the focus through a long list
// redraws two rows, not all of them.
const ListRow = memo(function ListRow({ task, ctx, depth, focused, selected }) {
  return (
    <TaskRow task={task} members={ctx.members} project={ctx.project} show={ctx.rowShow} focused={focused}
      selected={selected} onOpen={ctx.open} onSelect={ctx.select} onContext={ctx.context} depth={depth}
      trailing={<RowExtras task={task} ctx={ctx} nested={depth > 0} />} />
  );
});

// groups: applyView of src/tasks/viewState.mjs. grouping: the state's group. ctx: the page's (members, project,
// elements, show, rowShow, open, select, context and the signals' maps). folded(group) and onFold(group, folded) keep
// the folds; onAdd(group) opens the form for a new task under the group's heading, adding is the key of that group
// and addForm the form. focusedId and selected: the row the keyboard is on and the ticked ones.
export default function TaskList({ groups, grouping, ctx, folded, onFold, onAdd, adding, addForm, focusedId, selected }) {
  // How many rows each group shows beyond the first GROUP_LIMIT, by its key.
  const [more, setMore] = useState({});
  return (
    <div className={'tv-list' + hiddenParts(ctx.show)} role="grid" aria-label={t('Tasks')}>
      {groups.map((group) => {
        const closed = folded(group);
        const limit = GROUP_LIMIT + (more[group.key] || 0);
        const rows = closed ? [] : group.tasks.slice(0, limit);
        const addable = group.status && CREATE_STATUSES.includes(group.status);
        return (
          <div key={group.key} role="rowgroup" className="tv-group" data-group={group.key}>
            <div role="row" className="tv-group-head">
              <div role="gridcell" className="tv-group-cell">
                <button type="button" className="tv-group-fold" aria-expanded={!closed} onClick={() => onFold(group, !closed)}>
                  <ChevronRight className="tv-chevron" size={14} aria-hidden="true" />
                  <GroupIcon grouping={grouping} group={group} members={ctx.members} />
                  <span className="tv-group-title">{group.title}</span>
                  <span className="tv-group-count">{group.total}</span>
                </button>
                {addable && (
                  <button type="button" className="tv-icon tv-group-add" onClick={() => onAdd(group)}
                    aria-label={t('Add a task to {status}', { status: group.title })}
                    title={t('Add a task to {status}', { status: group.title })}>
                    <Plus size={14} aria-hidden="true" />
                  </button>
                )}
              </div>
            </div>
            {adding === group.key && (
              <div role="row" className="tv-add-row-wrap">
                <div role="gridcell" className="tv-add-cell">{addForm}</div>
              </div>
            )}
            {rows.map((task) => (
              <ListRow key={task.id} task={task} ctx={ctx} depth={group.nested.has(task.id) ? 1 : 0}
                focused={focusedId === task.id} selected={selected.has(task.id)} />
            ))}
            {!closed && group.tasks.length > limit && (
              <div role="row" className="tv-more-row">
                <div role="gridcell">
                  <button type="button" className="tv-more"
                    onClick={() => setMore({ ...more, [group.key]: (more[group.key] || 0) + GROUP_LIMIT })}>
                    {t('Show more tasks ({count})', { count: group.tasks.length - limit })}
                  </button>
                </div>
              </div>
            )}
          </div>
        );
      })}
    </div>
  );
}
