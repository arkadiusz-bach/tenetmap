// Reading the knowledge again while a page of it stays open. Agents write pages and notes meanwhile, and nothing
// else wakes these pages: Atlas writes do not move the store's generation the app's poll follows. So the wiki reads
// its catalog again on each move and when the tab comes back, and the memory page its list when the tab comes back
// and every half minute while it is in view. A read that brings what the page has already keeps the objects the page
// has, so what depends on them (a memo, the links of a page) is not built again. Tested in tests/fresh.test.mjs.

// How often the memory page reads its list again while the tab is in view.
export const NOTES_REFRESH_MS = 30_000;

// The value to keep after a read: old when next holds the same data (compared as JSON), next otherwise.
export function keepSame(old, next) {
  if (old === next) return old;
  if (old == null || next == null) return next;
  try {
    return JSON.stringify(old) === JSON.stringify(next) ? old : next;
  } catch {
    return next;
  }
}

// Calls onWake when the tab comes back into view (visibilitychange to visible) or the window gets the focus, and,
// with every (ms), at that interval while the tab is in view. Wakes closer than gap ms to the one before (or to the
// start: the page has just read what it shows) are one: coming back to a tab fires both events. Returns the function
// that stops listening. doc, win, timers ({setInterval, clearInterval}) and now are the browser's unless given.
export function listenForWake(onWake, options = {}) {
  const { every = 0, gap = 1000, doc = globalThis.document, win = globalThis.window, timers = globalThis, now = () => Date.now() } =
    options;
  let last = now();
  const wake = () => {
    if (doc?.visibilityState === 'hidden') return;
    const at = now();
    if (at - last < gap) return;
    last = at;
    onWake();
  };
  const shown = () => {
    if (doc.visibilityState === 'visible') wake();
  };
  doc?.addEventListener('visibilitychange', shown);
  win?.addEventListener('focus', wake);
  const timer = every > 0 ? timers.setInterval(wake, every) : null;
  return () => {
    doc?.removeEventListener('visibilitychange', shown);
    win?.removeEventListener('focus', wake);
    if (timer !== null) timers.clearInterval(timer);
  };
}

// The wiki's catalog after a read of the project's pages (answer: {pages}, or {error} when the read failed): pages
// the same as before stay the same object, and a failed read keeps the pages read before beside its error. current
// itself when nothing changed, so the page does not render again. A catalog is {pid, pages, error}.
export function nextCatalog(current, pid, answer) {
  const before = current.pid === pid ? current.pages : null;
  const next = answer.error ? { pid, pages: before, error: answer.error } : { pid, pages: keepSame(before, answer.pages), error: '' };
  return next.pid === current.pid && next.pages === current.pages && next.error === current.error ? current : next;
}

// The memory page's list after a read on a wake (shown: {key, notes, error}; key: the query the read asked): the notes
// the same as before stay the same object, and an error shown before goes. A read of another query than the one shown
// (the filter changed meanwhile) changes nothing.
export function wokenList(shown, key, notes) {
  if (shown.key !== key) return shown;
  const kept = keepSame(shown.notes, notes);
  return kept === shown.notes && !shown.error ? shown : { key, notes: kept, error: '' };
}
