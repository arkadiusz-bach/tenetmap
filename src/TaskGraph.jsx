import React, { useId, useMemo, useState } from 'react';
import { Bot, UserRound } from 'lucide-react';
import { WarnIcon } from './RuleStatus.jsx';
import { memberByName } from './team.mjs';
import { GRAPH_STATES, dependencyChain, dependencyTrace, edgePath, layoutTasks } from './taskGraph.mjs';
import { t } from './i18n.mjs';
import './team.css';

// Task dependencies as the owner reads them: what can start now, what waits for which task.
export function TaskGraph({ tasks, allTasks, members, onOpen, focusedId }) {
  const markerId = useId();
  const [picked, setPicked] = useState(null);
  const scope = focusedId || '';
  const shown = useMemo(() => (focusedId ? dependencyChain(allTasks, focusedId) : tasks), [tasks, allTasks, focusedId]);
  const layout = useMemo(() => layoutTasks(shown, allTasks, { width: 248, height: 76, focusedId }), [shown, allTasks, focusedId]);
  const boxes = new Map(layout.boxes.map((box) => [box.task.id, box]));
  const selectedId = picked?.scope === scope && boxes.has(picked.id) ? picked.id : focusedId;
  const { before, after } = useMemo(() => dependencyTrace(shown, selectedId), [shown, selectedId]);
  const states = focusedId ? new Set(layout.boxes.map((box) => box.state)) : null;
  const label = (id) => allTasks.find((item) => item.id === id)?.label || id;
  if (!layout.boxes.length) return focusedId ? <p className="muted">{t('No matching tasks.')}</p> : null;
  return (
    <div className="taskgraph-wrap">
      <ul className="taskgraph-legend" aria-label={t('Legend of the task states')}>
        {Object.entries(GRAPH_STATES).filter(([key]) => !states || states.has(key)).map(([key, text]) => (
          <li key={key} className={'tg-' + key}>
            <i aria-hidden="true" />
            {text}
          </li>
        ))}
      </ul>
      {layout.cycle && (
        <p className="rule-alert" role="alert">
          <strong>
            <WarnIcon size={15} /> {t('The dependencies form a cycle: {tasks}', { tasks: layout.cycle.map(label).join(' → ') })}
          </strong>
          {t('None of these tasks can start. Remove one of the dependencies in the data of the project.')}
        </p>
      )}
      <div className="taskgraph-scroll" onClick={(event) => {
        if (!event.target.closest('.taskbox')) setPicked(null);
      }}>
        <div className="taskgraph" style={{ width: layout.width, height: layout.height }}>
          <svg width={layout.width} height={layout.height} aria-hidden="true">
            <defs>
              {['pending', 'met', 'path'].map((kind) => (
                <marker key={kind} id={markerId + kind} viewBox="0 0 8 8" refX="8" refY="4" markerWidth="9" markerHeight="9"
                  markerUnits="userSpaceOnUse" orient="auto">
                  <path className={'tg-arrow-' + kind} d="M0 0 8 4 0 8z" />
                </marker>
              ))}
            </defs>
            {layout.edges.map(({ from, to, met, endOffset }) => {
              const path = (before.has(from) && before.has(to)) || (after.has(from) && after.has(to));
              const marker = path ? 'path' : met ? 'met' : 'pending';
              return (
                <path
                  key={from + '>' + to}
                  className={'tg-edge' + (met ? ' met' : '') + (path ? ' tg-on-path' : before.size ? ' tg-outside-path' : '')}
                  d={edgePath(boxes.get(from), boxes.get(to), layout, endOffset)}
                  markerEnd={'url(#' + markerId + marker + ')'}
                />
              );
            })}
          </svg>
          {layout.boxes.map(({ task, state, waitingOn, x, y, width, height }) => {
            const Icon = memberByName(members, task.owner)?.kind === 'agent' ? Bot : UserRound;
            const needs = (task.depends || []).map(label).join(', ');
            const requirements = needs ? t('Requires: {tasks}', { tasks: needs }) : t('No prerequisites');
            const status = state === 'waiting' ? t('Waits for: {tasks}', { tasks: waitingOn.map(label).join(', ') }) : GRAPH_STATES[state];
            return (
              <button
                type="button"
                key={task.id}
                className={'taskbox tg-' + state + (before.has(task.id) || after.has(task.id) ? ' tg-on-path' : '')}
                style={{ left: x, top: y, width, height }}
                aria-label={task.label + ' · ' + status + (needs ? ' · ' + requirements : '')}
                aria-current={selectedId === task.id ? 'true' : undefined}
                title={task.label + '\n' + requirements}
                onClick={() => {
                  setPicked({ scope, id: task.id });
                  onOpen(task);
                }}
              >
                <strong>{task.label}</strong>
                <span>
                  <i aria-hidden="true" />
                  <span className="tg-status">{status}</span>
                  {task.owner && (
                    <small>
                      <Icon size={12} aria-hidden="true" /> <span>{task.owner}</span>
                    </small>
                  )}
                </span>
              </button>
            );
          })}
        </div>
      </div>
    </div>
  );
}
