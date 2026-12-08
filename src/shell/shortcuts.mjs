// The app's keyboard shortcuts: single keys (C, ?), keys with a modifier (Ctrl/Cmd+K) and two-key sequences
// (G then I). A binding is {id, keys, title, section, dialog?, run}; keys are written as 'c', '?', 'g i',
// 'mod+k' or 'mod+shift+k', where mod is Cmd on a Mac and Ctrl elsewhere (either works on every system). dialog is
// the name of a dialog the binding also works under, or a list of such names.
//
// When a shortcut stays quiet:
// - Single keys and sequences stay quiet while the user types: in a text input, a text area, a select or editable
//   content, and in an open menu (src/shell/Menu.jsx), whose keys are its own. A checkbox, a radio button or a
//   button is no typing.
// - Chords with Ctrl or Cmd (Ctrl/Cmd+K, Ctrl/Cmd+\) fire from every element, text fields included, unless the
//   focus sits inside an element that keeps the chord for its own: data-own-keys="mod+k" (a space-separated list in
//   the notation above). The Markdown editor keeps Ctrl/Cmd+K in its rich editing area and in its source: it
//   makes a link there.
// - While a dialog is open only the bindings that name that dialog fire. The dialog on top is the one that holds the
//   focus (openDialogName); a dialog names itself with data-shell-dialog: the command menu (commands), the help
//   (shortcuts), the code search (search), the task window (task) and the window of a new task (new-task).
// - Ctrl, Cmd or Alt silence a binding that does not ask for them.
// - A key press something else has already handled (defaultPrevented) is left alone.
//
// The contract with the page: the shell reads key presses on the window in the capture phase
// (src/shell/CommandShell.jsx), before any handler of the page, and marks the ones it acts on with
// preventDefault(). A page handler that binds keys of its own skips presses that are defaultPrevented, as the task
// board does; a component that needs one of the shell's chords declares it with data-own-keys.
//
// Escape is no binding: an overlay that it closes wherever the focus is listens for it with useEscape
// (src/shell/useEscape.js), which asks closesOverlay below. The task window asks windowEscape below: Escape in a field
// with typed text leaves the field first.

// The second key of a sequence has to come within this many milliseconds of the first.
export const SEQUENCE_TIMEOUT = 1000;

const MODIFIER_KEYS = new Set(['Shift', 'Control', 'Alt', 'Meta', 'AltGraph', 'CapsLock']);
// The input types that take typed text. An input without a type is a text input.
const TEXT_INPUTS = new Set(['', 'text', 'search', 'email', 'url', 'tel', 'password', 'number', 'date', 'datetime-local', 'month', 'week', 'time']);

// Whether the element sits in an open menu (src/shell/Menu.jsx marks its root with data-shell-menu).
export function inMenu(target) {
  return Boolean(target?.closest?.('[data-shell-menu]'));
}

export function isTyping(target) {
  if (!target) return false;
  if (target.isContentEditable || target.tagName === 'TEXTAREA' || target.tagName === 'SELECT') return true;
  return target.tagName === 'INPUT' && TEXT_INPUTS.has(String(target.type ?? '').toLowerCase());
}

// The chords that the target and the elements around it keep for their own (data-own-keys="mod+k").
function ownedKeys(target) {
  const owned = new Set();
  for (let at = target?.closest?.('[data-own-keys]'); at; at = at.parentElement?.closest?.('[data-own-keys]')) {
    for (const keys of String(at.getAttribute('data-own-keys') || '').split(/\s+/)) if (keys) owned.add(keys.toLowerCase());
  }
  return owned;
}

// The steps of keys: 'g i' is two steps, 'mod+shift+k' one step with two modifiers. The + key itself cannot be bound.
export function parseKeys(keys) {
  return keys.split(' ').map((step) => {
    const parts = step.split('+');
    const key = parts.pop();
    return { key, mod: parts.includes('mod'), shift: parts.includes('shift'), alt: parts.includes('alt') };
  });
}

// Whether a key press is one step. Without a modifier the key is compared as typed, so ? (Shift and /) matches '?'
// and Shift+C does not match 'c'.
function matches(step, press) {
  if (step.mod !== (press.ctrlKey || press.metaKey) || step.alt !== press.altKey) return false;
  if (!step.mod && !step.alt) return press.key === step.key;
  return step.shift === press.shiftKey && press.key.toLowerCase() === step.key.toLowerCase();
}

// One registry per window. match() reads a key press and returns the binding it completes, or null; it remembers
// the first key of a sequence until the next press. now is the time of the press in milliseconds; dialog is the name
// of the open dialog, '' for a dialog without a name, and null when none is open.
export function createShortcuts({ timeout = SEQUENCE_TIMEOUT } = {}) {
  let pending = null;
  return {
    match(press, bindings, { now = Date.now(), dialog = null } = {}) {
      // A modifier on its own, or an event without a key (autofill sends those), is no key press of its own.
      if (typeof press.key !== 'string' || MODIFIER_KEYS.has(press.key)) return null;
      const typing = isTyping(press.target) || inMenu(press.target);
      // A sequence whose second key lands in a field is dropped.
      const started = pending && now - pending.at <= timeout && !typing ? pending.press : null;
      pending = null;
      if (press.defaultPrevented || press.isComposing || press.repeat) return null;
      const owned = ownedKeys(press.target);
      const active = bindings
        .filter((item) => dialog === null || [].concat(item.dialog ?? []).includes(dialog))
        .filter((item) => !owned.has(item.keys.toLowerCase()))
        .map((item) => ({ item, steps: parseKeys(item.keys) }))
        // While the user types only the chords with Ctrl or Cmd act.
        .filter(({ steps }) => !typing || (steps.length === 1 && steps[0].mod));
      if (started) {
        const second = active.find(({ steps }) => steps.length === 2 && matches(steps[0], started) && matches(steps[1], press));
        if (second) return second.item;
      }
      const single = active.find(({ steps }) => steps.length === 1 && matches(steps[0], press));
      if (single) return single.item;
      if (active.some(({ steps }) => steps.length === 2 && matches(steps[0], press))) {
        const { key, ctrlKey, metaKey, altKey, shiftKey } = press;
        pending = { press: { key, ctrlKey, metaKey, altKey, shiftKey }, at: now };
      }
      return null;
    },
  };
}

// What counts as an open dialog: a dialog opened with showModal(), and an overlay that declares itself modal (the
// search of code and knowledge). A window docked beside the agent panel, opened with show(), leaves the page usable,
// so it does not.
export const MODAL_SELECTOR = 'dialog:modal, [aria-modal="true"]';

// The name of the dialog on top, from its data-shell-dialog: '' for a dialog of the page, null when none is open.
// The dialog on top is the innermost one that holds the focus: the command menu or the help opened over the task
// window comes before it in the page but has the focus. With the focus outside every one, the last one counts.
export function openDialogName(root) {
  const open = [...root.querySelectorAll(MODAL_SELECTOR)];
  if (!open.length) return null;
  const focused = root.activeElement;
  const top = (focused && open.filter((dialog) => dialog.contains?.(focused)).at(-1)) || open.at(-1);
  return top.dataset?.shellDialog || '';
}

// Whether a key press closes an overlay of the page wherever the focus is: Escape, unless an input method composes
// or something else has handled the press, and unless a modal is open on top of the overlay. dialog is
// openDialogName(document); own is the overlay's data-shell-dialog when it is a modal itself (the search of code and
// knowledge), and nothing for one that is no modal (the menu at the side on a narrow screen).
export function closesOverlay(press, { dialog = null, own } = {}) {
  if (press.key !== 'Escape' || press.isComposing || press.defaultPrevented) return false;
  return dialog === null || (own !== undefined && dialog === own);
}

// The input types whose value is text the user types; a day, a time or a number is a value of its own.
const FREE_TEXT_INPUTS = new Set(['', 'text', 'search', 'email', 'url', 'tel', 'password']);

// Whether the element holds text the user typed, more than blanks: a text area, a text input or editable content.
function holdsText(target) {
  if (target.isContentEditable) return String(target.textContent ?? '').trim() !== '';
  const field = target.tagName === 'TEXTAREA' || (target.tagName === 'INPUT' && FREE_TEXT_INPUTS.has(String(target.type ?? '').toLowerCase()));
  return field && !target.readOnly && String(target.value ?? '').trim() !== '';
}

// What Escape does in the task window, docked or modal (the Modal of src/app.jsx), from the key press and the
// window's dialog element:
// - 'ignore': no Escape, or one that belongs to something inside: an input method composes; a dialog opened inside
//   the window, or an element of another part of the page, has it; an element keeps Escape for its own
//   (data-own-keys="escape"); another part used the press and prevented its default (an open menu, the list of a
//   field; the inline editors stop it before it gets here). ProseMirror, the rich text of a Markdown editor, prevents
//   the default of every Escape and uses none, so its press still counts;
// - 'stay': the key is held and its press repeats: nothing more happens, so leaving a field and closing the window
//   take a press each;
// - 'leave': the focus is in a field that holds typed text: the focus goes to the window, the text stays;
// - 'close': close the window.
export function windowEscape(press, win) {
  if (press.key !== 'Escape' || press.isComposing) return 'ignore';
  const { target } = press;
  if (!win || target?.closest?.('dialog') !== win || ownedKeys(target).has('escape')) return 'ignore';
  if (press.defaultPrevented && !target.isContentEditable) return 'ignore';
  if (press.repeat) return 'stay';
  return holdsText(target) ? 'leave' : 'close';
}

export function isApplePlatform(platform) {
  return /mac|iphone|ipad|ipod/i.test(String(platform || ''));
}

// What the key caps show for keys: one list of caps per step, letters in capitals, modifiers as the platform
// names them.
export function keyCaps(keys, apple) {
  return parseKeys(keys).map(({ key, mod, shift, alt }) => [
    ...(mod ? [apple ? '⌘' : 'Ctrl'] : []),
    ...(alt ? [apple ? '⌥' : 'Alt'] : []),
    ...(shift ? [apple ? '⇧' : 'Shift'] : []),
    key.length === 1 ? key.toUpperCase() : key,
  ]);
}
