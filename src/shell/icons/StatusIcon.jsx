import React from 'react';
import { statusName } from '../../tasks/status.mjs';

// The icon of a task's status, drawn as the plan's icons.md specifies: a ring that fills as the work moves on,
// a disc with a check for Done and with a cross for Canceled. The colour is the status token of src/shell/shell.css;
// the check and the cross are cut out with the surface's colour, so they read in both themes.
const COLORS = {
  triage: 'var(--st-triage)',
  backlog: 'var(--st-backlog)',
  todo: 'var(--st-todo)',
  in_progress: 'var(--st-progress)',
  blocked: 'var(--st-blocked)',
  review: 'var(--st-review)',
  done: 'var(--st-done)',
  canceled: 'var(--st-canceled)',
};
const B = 'var(--surface)';

function ring(color, extra = {}) {
  return <circle cx="7" cy="7" r="5.25" fill="none" stroke={color} strokeWidth="1.5" {...extra} />;
}

function shape(status, C) {
  switch (status) {
    case 'triage':
      return (
        <>
          {ring(C, { strokeDasharray: '2.2 1.925', strokeDashoffset: '1.1' })}
          <circle cx="7" cy="7" r="1.75" fill={C} />
        </>
      );
    case 'backlog':
      return ring(C, { strokeDasharray: '1.6 1.7', strokeLinecap: 'round' });
    case 'in_progress':
      return (
        <>
          {ring(C)}
          <path d="M7 4a3 3 0 0 1 0 6z" fill={C} />
        </>
      );
    case 'blocked':
      return (
        <>
          {ring(C)}
          <path d="M4.6 7h4.8" stroke={C} strokeWidth="1.7" strokeLinecap="round" />
        </>
      );
    case 'review':
      return (
        <>
          {ring(C)}
          <path d="M7 4a3 3 0 1 1-3 3h3z" fill={C} />
        </>
      );
    case 'done':
      return (
        <>
          <circle cx="7" cy="7" r="6" fill={C} />
          <path d="M4.4 7.2 6.2 9l3.5-3.8" fill="none" stroke={B} strokeWidth="1.6" strokeLinecap="round"
            strokeLinejoin="round" />
        </>
      );
    case 'canceled':
      return (
        <>
          <circle cx="7" cy="7" r="6" fill={C} />
          <path d="M5 5l4 4M9 5l-4 4" fill="none" stroke={B} strokeWidth="1.6" strokeLinecap="round" />
        </>
      );
    default:
      return ring(C);
  }
}

// <StatusIcon status size? />: size in px, 14 by default. A status the app does not know is a plain ring in the
// colour of To do, named by its own word.
export default function StatusIcon({ status, size = 14 }) {
  return (
    <svg className="sh-status-icon" width={size} height={size} viewBox="0 0 14 14" role="img"
      aria-label={statusName(status)}>
      {shape(status, COLORS[status] || COLORS.todo)}
    </svg>
  );
}
