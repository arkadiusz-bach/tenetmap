import React from 'react';
import { TASK_STATUSES } from './TaskPanel.jsx';
import { t } from './i18n.mjs';

export default function SidebarTasks({ tasks, onTask, label = t('Tasks of the project') }) {
  if (!tasks.length) return <p className="sidebar-tasks-empty">{t('This project has no tasks yet.')}</p>;

  return (
    <ul className="sidebar-task-list" aria-label={label}>
      {tasks.map((task) => (
        <li key={task.id}>
          <button type="button" className="sidebar-task-row" onClick={() => onTask(task)}>
            <span className="sidebar-task-label">{task.label || task.id}</span>
            <span className={'status ' + task.status}>
              <i aria-hidden="true" />
              {TASK_STATUSES[task.status] || task.status}
            </span>
          </button>
        </li>
      ))}
    </ul>
  );
}
