import React from 'react';
import { t } from '../../i18n.mjs';
import { PRIORITY_NAMES } from '../../taskBoard.mjs';

// The icon of a task's priority, drawn as the plan's icons.md specifies: three dots for none, one to three bars for
// low, medium and high, a red square with an exclamation mark for urgent. The bars and the dots take the text
// colour, which the class sets to --muted; the square takes the token of Blocked.
const B = 'var(--surface)';
const LIT = { low: 1, medium: 2, high: 3 };
const BARS = [
  [1.6, 4],
  [5.7, 7],
  [9.8, 10],
];

function shape(priority) {
  if (priority === 'urgent') {
    return (
      <>
        <rect x="1" y="1" width="12" height="12" rx="3" fill="var(--st-blocked)" />
        <path d="M7 3.9v3.9" stroke={B} strokeWidth="1.7" strokeLinecap="round" />
        <circle cx="7" cy="10" r="1" fill={B} />
      </>
    );
  }
  if (LIT[priority]) {
    return BARS.map(([x, height], index) => (
      <rect key={x} x={x} y={12 - height} width="2.6" height={height} rx="0.9"
        opacity={index < LIT[priority] ? undefined : '.28'} />
    ));
  }
  return [3, 7, 11].map((cx) => <circle key={cx} cx={cx} cy="7" r="1.1" opacity=".55" />);
}

// <PriorityIcon priority size? />: priority is urgent, high, medium, low, or empty for none; size in px, 14 by
// default.
export default function PriorityIcon({ priority, size = 14 }) {
  return (
    <svg className="sh-priority-icon" width={size} height={size} viewBox="0 0 14 14" fill="currentColor" role="img"
      aria-label={PRIORITY_NAMES[priority] || t('No priority')}>
      {shape(priority)}
    </svg>
  );
}
