import React, { useMemo, useState } from 'react';
import { Bot, GitBranch, Search, UserRound, X } from 'lucide-react';
import { TASK_STATUSES } from './TaskPanel.jsx';
import { memberByName, waitsFor } from './team.mjs';
import { GitHubBadge } from './GitHubSync.jsx';
import { t } from './i18n.mjs';
import './taskBoard.css';

// Columns in the order of the work. Agents change the status over MCP, and a person accepts the result
// in the details of the task, so the board is for reading and its cards cannot be dragged.
const COLUMNS = ['todo', 'in_progress', 'blocked', 'review', 'done'];
const DONE_LIMIT = 30;

const newest = (a, b) => String(b.updated_at || '').localeCompare(String(a.updated_at || ''));

function Owner({ name, members }) {
  if (!name) return <span className="board-owner none">{t('Unassigned')}</span>;
  const Icon = memberByName(members, name)?.kind === 'agent' ? Bot : UserRound;
  return (
    <span className="board-owner" title={name}>
      <Icon size={12} aria-hidden="true" />
      <span>{name}</span>
    </span>
  );
}

function BoardCard({ task, byId, me, members, issue, onOpen }) {
  const unmet = (task.depends || []).filter((id) => byId.get(id)?.status !== 'done');
  return (
    <li>
      <button type="button" className={'board-card' + (waitsFor(task, me) ? ' waiting' : '')} onClick={() => onOpen(task)}>
        <span className="board-card-id">{task.id}</span>
        <strong>{task.label || task.id}</strong>
        <span className="board-card-meta">
          <Owner name={task.owner} members={members} />
          {unmet.length > 0 && task.status === 'todo' && (
            <span className="board-chip wait" title={t('Waits for: {tasks}', { tasks: unmet.join(', ') })}>
              <GitBranch size={11} aria-hidden="true" /> {t('waits for {count}', { count: unmet.length })}
            </span>
          )}
          {waitsFor(task, me) && <span className="board-chip you">{t('Waits for you')}</span>}
          {task.rules_drift?.length > 0 && <span className="board-chip drift">{t('To check')}</span>}
          {issue && <span className="board-chip issue" title={t('Issue #{number} on GitHub', { number: issue.number })}>#{issue.number}</span>}
        </span>
      </button>
    </li>
  );
}

// github is the state of the project's mirror on GitHub with the issue of each task, or null without a connection.
export default function TaskBoard({ tasks, members, me, github = null, onGitHub, onOpen }) {
  const [query, setQuery] = useState('');
  const [owner, setOwner] = useState('');
  const [allDone, setAllDone] = useState(false);
  const byId = useMemo(() => new Map(tasks.map((task) => [task.id, task])), [tasks]);
  const owners = useMemo(() => [...new Set(tasks.map((task) => task.owner).filter(Boolean))].sort(), [tasks]);
  const shown = useMemo(() => {
    const q = query.trim().toLowerCase();
    return tasks.filter((task) =>
      (!owner || (owner === '-' ? !task.owner : task.owner === owner)) &&
      (!q || [task.id, task.label, task.owner, task.description].some((v) => String(v || '').toLowerCase().includes(q))));
  }, [tasks, query, owner]);
  const columns = useMemo(() => {
    const groups = Object.fromEntries(COLUMNS.map((s) => [s, []]));
    for (const task of shown) (groups[task.status] || (groups[task.status] = [])).push(task);
    for (const list of Object.values(groups)) list.sort(newest);
    return groups;
  }, [shown]);

  if (!tasks.length) {
    return (
      <p className="muted board-empty">
        {t('This project has no tasks yet. Agents save tasks over MCP, and here you see them in columns by status.')}
      </p>
    );
  }
  return (
    <div className="task-board">
      <div className="board-tools">
        <label className="board-search">
          <Search size={14} aria-hidden="true" />
          <input value={query} onChange={(e) => setQuery(e.target.value)} placeholder={t('Search for a task')}
            aria-label={t('Search for a task')} />
          {query && (
            <button type="button" aria-label={t('Clear the search')} onClick={() => setQuery('')}>
              <X size={13} />
            </button>
          )}
        </label>
        <select aria-label={t('Assignee')} value={owner} onChange={(e) => setOwner(e.target.value)}>
          <option value="">{t('All assignees')}</option>
          <option value="-">{t('Unassigned')}</option>
          {owners.map((n) => <option key={n} value={n}>{n}</option>)}
        </select>
        <span className="muted">{t('{shown} of {count}', { shown: shown.length, count: tasks.length })}</span>
        <GitHubBadge summary={github} taskCount={tasks.length} onOpen={onGitHub} />
      </div>
      <div className="board-columns">
        {Object.entries(columns).map(([status, list]) => {
          const limited = status === 'done' && !allDone && list.length > DONE_LIMIT;
          const visible = limited ? list.slice(0, DONE_LIMIT) : list;
          return (
            <section className={'board-column ' + status} key={status} aria-label={TASK_STATUSES[status] || status}>
              <h3>
                <span className={'status ' + status}><i aria-hidden="true" />{TASK_STATUSES[status] || status}</span>
                <span className="count">{list.length}</span>
              </h3>
              <ul>
                {visible.map((task) => (
                  <BoardCard key={task.id} task={task} byId={byId} me={me} members={members} issue={github?.issues?.[task.id]}
                    onOpen={onOpen} />
                ))}
              </ul>
              {!list.length && <p className="board-column-empty">{t('No tasks')}</p>}
              {limited && (
                <button type="button" className="board-more" onClick={() => setAllDone(true)}>
                  {t('Show all ({count})', { count: list.length })}
                </button>
              )}
            </section>
          );
        })}
      </div>
    </div>
  );
}
