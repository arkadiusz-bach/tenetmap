import React, { useMemo } from 'react';
import { Bot, UserRound } from 'lucide-react';
import { WarnIcon } from './RuleStatus.jsx';
import { memberByName } from './team.mjs';
import { GRAPH_STATES, dependencyChain, edgePath, layoutTasks } from './taskGraph.mjs';
import { t } from './i18n.mjs';
import './team.css';

// Task dependencies as the owner reads them: what can start now, what waits for which task.
export function TaskGraph({ tasks, allTasks, members, onOpen, focusedId }) {
  const layout = useMemo(() => {
    const shown = focusedId ? dependencyChain(allTasks, focusedId) : tasks;
    return layoutTasks(shown, allTasks);
  }, [tasks, allTasks, focusedId]);
  const boxes = new Map(layout.boxes.map((box) => [box.task.id, box]));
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
      <div className="taskgraph-scroll">
        <div className="taskgraph" style={{ width: layout.width, height: layout.height }}>
          <svg width={layout.width} height={layout.height} aria-hidden="true">
            <defs>
              <marker id="tg-arrow" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto">
                <path d="M0 0 8 4 0 8z" />
              </marker>
            </defs>
            {layout.edges.map(({ from, to, met }) => (
              <path
                key={from + '>' + to}
                className={'tg-edge' + (met ? ' met' : '')}
                d={edgePath(boxes.get(from), boxes.get(to), layout)}
                markerEnd="url(#tg-arrow)"
              />
            ))}
          </svg>
          {layout.boxes.map(({ task, state, waitingOn, x, y, width, height }) => {
            const Icon = memberByName(members, task.owner)?.kind === 'agent' ? Bot : UserRound;
            const needs = (task.depends || []).map(label).join(', ');
            const status = state === 'waiting' ? t('Waits for: {tasks}', { tasks: waitingOn.map(label).join(', ') }) : GRAPH_STATES[state];
            return (
              <button
                type="button"
                key={task.id}
                className={'taskbox tg-' + state}
                style={{ left: x, top: y, width, height }}
                aria-label={task.label + ' · ' + status + (needs ? ' · ' + t('Requires: {tasks}', { tasks: needs }) : '')}
                aria-current={focusedId === task.id ? 'true' : undefined}
                title={needs ? t('Requires: {tasks}', { tasks: needs }) : t('No prerequisites')}
                onClick={() => onOpen(task)}
              >
                <strong>{task.label}</strong>
                <span>
                  <i aria-hidden="true" />
                  <span className="tg-status">{status}</span>
                  {task.owner && (
                    <small>
                      <Icon size={12} aria-hidden="true" /> {task.owner}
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
