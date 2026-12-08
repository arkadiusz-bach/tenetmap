import React, { useMemo } from 'react';
import Menu from '../shell/Menu.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { pickOrder } from './relations.mjs';

// The tasks a picker draws at once: a project of thousands is a search away, and the Menu says how many more match.
const LIMIT = 100;

// <TaskPicker anchor tasks exclude? title onPick onClose />: a Menu over tasks with a search by ID or title. Each
// item is the task's status icon, its title and its ID on the right; open tasks come first, then the most recently
// changed, and the first 100 matches of the search are drawn. tasks: the tasks to offer (the project's); exclude: IDs
// left out (the task itself, the ones linked already), so they cannot be picked at all; onPick(task) runs with the
// chosen one, and the menu closes (onClose).
export default function TaskPicker({ anchor, tasks, exclude = [], title, onPick, onClose }) {
  const items = useMemo(() => {
    const left = new Set(exclude);
    return pickOrder((tasks || []).filter((task) => !left.has(task.id))).map((task) => ({
      id: task.id,
      label: task.label || task.id,
      hint: task.id,
      icon: <span className="tw-menu-icon" aria-hidden="true"><StatusIcon status={task.status} /></span>,
      task,
    }));
  }, [tasks, exclude.join('\n')]);
  return (
    <Menu anchor={anchor} items={items} search title={title} width={360} limit={LIMIT}
      onSelect={(item) => onPick(item.task)} onClose={onClose} />
  );
}
