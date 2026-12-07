// Filters of the project history in the System (task T-29).

const fold = (s) => String(s || '').toLocaleLowerCase('pl').normalize('NFD').replace(/\p{M}/gu, '').replace(/ł/g, 'l');

/** The people of the history: authors, reviewers and actors, each once, by name. */
export function historyPeople(entries) {
  const names = new Set();
  for (const e of entries || []) for (const n of [e.author, e.reviewer, e.actor]) if (n) names.add(n);
  return [...names].sort((a, b) => a.localeCompare(b));
}

/**
 * The entries that match: every word of q in the reason, the task or the label, address or label of a changed
 * element; who as author, reviewer or actor; the day of the entry (YYYY-MM-DD) within from and to.
 */
export function filterHistory(entries, { q = '', who = '', from = '', to = '' } = {}) {
  const words = fold(q).split(/\s+/).filter(Boolean);
  return (entries || []).filter((e) => {
    if (who && e.author !== who && e.reviewer !== who && e.actor !== who) return false;
    const day = String(e.time || '').slice(0, 10);
    if (from && day < from) return false;
    if (to && day > to) return false;
    if (!words.length) return true;
    const text = fold([e.reason, e.task_id, e.label, e.comment, e.result, ...(e.changes || []).flatMap((c) => [c.address, c.label])].join(' '));
    return words.every((w) => text.includes(w));
  });
}

const DAY = /^\d{4}-\d{2}-\d{2}$/;

/** History filters from the query of the hash (#history?q=…&who=…&from=…&to=…&tasks=1&open=13,12). */
export function readHistoryFilters(query) {
  const q = new URLSearchParams(query || '');
  const day = (k) => (DAY.test(q.get(k) || '') ? q.get(k) : '');
  const open = (q.get('open') || '').split(',').map(Number).filter((n) => Number.isInteger(n) && n > 0);
  return { q: q.get('q') || '', who: q.get('who') || '', from: day('from'), to: day('to'), tasks: q.get('tasks') === '1', open };
}

/** The query of the hash for history filters and open revisions; empty when nothing is set. */
export function writeHistoryFilters(f) {
  const q = new URLSearchParams();
  if (f.q) q.set('q', f.q);
  if (f.who) q.set('who', f.who);
  if (f.from) q.set('from', f.from);
  if (f.to) q.set('to', f.to);
  if (f.tasks) q.set('tasks', '1');
  if (f.open?.length) q.set('open', [...f.open].sort((a, b) => b - a).join(','));
  return q.toString();
}

// The events of tasks beside the revisions: those without a draft, and those of tasks that name the draft they came
// with (a change of a task proposed and accepted, tasks pinned to the System), which the old Activity showed too. The
// events of map drafts themselves are the revisions.
export const isTaskEvent = (h) => h.event !== 'approved' && (!h.proposal_id || /^(tasks?|question)_/.test(h.event || ''));
