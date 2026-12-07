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
