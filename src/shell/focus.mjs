// React takes a dialog off the page before it closes, so the browser cannot give the focus back to what had it
// before. Unless something took the focus meanwhile (the form of a new task, say), this does.
export function giveFocusBack(opener) {
  if (document.activeElement === document.body && opener?.isConnected) opener.focus();
}

// The focus after a change the command menu made to a task. The change can take the element with the focus off the
// page, and the focus falls to the body: a control is disabled while the change is saved, a row moves to another
// group or column and is drawn anew, a row leaves its list (Triage, My tasks, a filtered view), a control of the task
// window is rebuilt. Before the change focusPlace reads where the focus is; after it focusAfterChange picks where it
// goes back to, and keepFocus puts it there. Tested in tests/focus.test.mjs.

// The lists a row of a task stands in: a group of rows, a grid, a list.
const LISTS = '[role="rowgroup"], [role="grid"], [role="treegrid"], [role="list"], [role="listbox"], ul, ol';
const rowsOf = (element) => [...element.querySelectorAll('[data-task-id]')];
const projectOf = (row) => row.closest('[data-project-id]')?.dataset.projectId ?? null;

// Where the focus is (doc.activeElement): the element (opener; null on the body), the ID of the task whose row or card
// holds it and the project that row names (task and project, null outside one), each list around that row with the
// row's place in it (places, the nearest first), the window it is in (dialog) and the parts of the page around it
// (region: its ancestors up to the page itself, the part of the main region that holds it; none outside that region).
export function focusPlace(doc) {
  const active = doc.activeElement;
  const opener = active && active !== doc.body ? active : null;
  const row = opener?.closest('[data-task-id]') ?? null;
  const places = [];
  for (let list = row?.parentElement?.closest(LISTS); list; list = list.parentElement?.closest(LISTS)) {
    places.push({ list, index: rowsOf(list).indexOf(row) });
  }
  const main = doc.querySelector('main');
  const region = [];
  if (opener && main?.contains(opener)) {
    for (let node = opener.parentElement; node && node !== main; node = node.parentElement) region.push(node);
  }
  return {
    opener,
    task: row?.dataset.taskId ?? null,
    project: row ? projectOf(row) : null,
    places,
    dialog: opener?.closest('dialog') ?? null,
    region,
  };
}

// Where the focus goes back to once the page shows the change, for the place focusPlace read before it; null while an
// element has the focus (it never left, or something took it on purpose) or nothing is left to take it. In order:
// - the element itself while it is on the page (it was only disabled while the change was saved);
// - the task's row or card as it is now, in the same project (the change moved it to another group or column);
// - the row that now stands at the row's place in its list, or the last row of that list when it was the last (the
//   task left the list), the nearest list first;
// - the task window it was in (a control of the window was rebuilt);
// - the nearest part of the page around it that is still there, up to the page itself. Never the main region around
//   every page: the keys of the Tasks page work from inside the page or from nowhere (the body), and a page that
//   opened meanwhile places its own focus.
// In a row the focus goes to the element of the same kind as before (its first class: the button that opens the
// task), else to the row's first button, else to the row.
export function focusAfterChange(doc, place) {
  const active = doc.activeElement;
  if (active && active !== doc.body) return null;
  const { opener, task, project, places = [], dialog, region = [] } = place;
  if (opener?.isConnected) return opener;
  const kind = opener?.classList?.[0];
  const inRow = (row) => (kind && row.getElementsByClassName(kind)[0]) || row.querySelector('button') || row;
  if (task) {
    const found = rowsOf(doc).find((row) => row.dataset.taskId === task && projectOf(row) === project);
    if (found) return inRow(found);
  }
  for (const { list, index } of places) {
    const rows = list.isConnected ? rowsOf(list) : [];
    if (rows.length) return inRow(rows[Math.min(index, rows.length - 1)]);
  }
  if (dialog?.isConnected) return dialog;
  return region.find((node) => node.isConnected) ?? null;
}

// Gives the focus to an element. One that cannot take it as it is (a list, a part of the page) takes it until it
// loses it again: a tabindex of -1, gone on blur. A control that is disabled, or an element with a tabindex of its own
// that cannot take it now, is left as it is.
export function focusOn(element) {
  if (!element?.isConnected) return;
  const doc = element.ownerDocument;
  element.focus();
  if (doc.activeElement === element || element.hasAttribute('tabindex') || 'disabled' in element) return;
  element.setAttribute('tabindex', '-1');
  element.focus();
  if (doc.activeElement !== element) {
    element.removeAttribute('tabindex');
    return;
  }
  element.addEventListener('blur', () => element.removeAttribute('tabindex'), { once: true });
}

// Puts the focus back after a change (focusAfterChange, focusOn): now, and for ms after it whenever the page changes
// while the element that holds the focus has left it, or while the focus has found no place yet. A page that reads its
// list again after the change (My tasks) drops the row a moment later. A focus that is on an element stays there.
// Observer is the MutationObserver that watches the page, timers what sets and clears the timeout; the answer stops
// the watch.
export function keepFocus(doc, place, { ms = 3000, Observer = globalThis.MutationObserver, timers = globalThis } = {}) {
  let holder = null;
  const restore = () => {
    focusOn(focusAfterChange(doc, place));
    const active = doc.activeElement;
    holder = active && active !== doc.body ? active : null;
  };
  restore();
  if (!Observer) return () => {};
  const observer = new Observer(() => {
    if (!holder?.isConnected) restore();
  });
  observer.observe(doc.body, { childList: true, subtree: true, attributes: true, attributeFilter: ['disabled'] });
  const timer = timers.setTimeout(() => observer.disconnect(), ms);
  return () => {
    timers.clearTimeout(timer);
    observer.disconnect();
  };
}
