// The fields of a task that the Tasks page (its menus, rows, cards, groups and filters), the task window and the
// history name alike: the scale of the estimate, the estimate menu and the name of a cycle. Tested in
// tests/fields.test.mjs.
import { t, tn } from '../i18n.mjs';

// The points the estimate menus offer. The server takes any whole number from 0 to store.MaxEstimate.
export const ESTIMATES = [1, 2, 3, 5, 8, 13, 21];

// The estimate menu of the Tasks page and of the task window: none first, then the usual points; a stored value
// outside them is offered (and checked) in its place. [{id, value, label, checked}]
export function estimateChoices(value) {
  const stored = typeof value === 'number' ? value : null;
  const values = [...ESTIMATES];
  if (stored !== null && !values.includes(stored)) values.push(stored);
  values.sort((a, b) => a - b);
  return [
    { id: 'none', value: null, label: t('No estimate'), checked: stored === null },
    ...values.map((n) => ({ id: 'points-' + n, value: n, label: tn('{count} point', '{count} points', n), checked: n === stored })),
  ];
}

// The name of an iteration (a cycle of the data): "Iteration 2 · Payments hardening", "Iteration 3" for one without a
// name, its name alone for one without a number (an older server's) and its ID for one with neither.
export function cycleTitle(cycle) {
  if (!cycle) return '';
  const number = cycle.number != null ? t('Iteration {number}', { number: cycle.number }) : '';
  return [number, cycle.name].filter(Boolean).join(' · ') || String(cycle.id ?? '');
}
