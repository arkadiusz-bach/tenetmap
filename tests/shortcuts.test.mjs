import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import {
  MODAL_SELECTOR,
  SEQUENCE_TIMEOUT,
  closesOverlay,
  createShortcuts,
  inMenu,
  isApplePlatform,
  isTyping,
  keyCaps,
  openDialogName,
  parseKeys,
  windowEscape,
} from '../src/shell/shortcuts.mjs';
import { buildBindings } from '../src/shell/buildCommands.mjs';

const binding = (id, keys, extra = {}) => ({ id, keys, run() {}, ...extra });
const bindings = [
  binding('inbox', 'g i'),
  binding('history', 'g h'),
  binding('new-task', 'c'),
  binding('help', '?', { dialog: 'shortcuts' }),
  binding('commands', 'mod+k'),
  binding('sidebar', 'mod+\\'),
  binding('search', 'mod+shift+k'),
];
const page = { tagName: 'BODY' };
// A key press as the browser reports it; the target is the page unless a test says otherwise.
const press = (key, extra = {}) => ({
  key, target: page, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, defaultPrevented: false, ...extra,
});

// Presses keys one after another and returns the IDs of the bindings they completed.
function play(steps, { list = bindings, dialog = null } = {}) {
  const shortcuts = createShortcuts();
  const fired = [];
  for (const [key, extra = {}, at = 0] of steps) {
    const found = shortcuts.match(press(key, extra), list, { now: at, dialog });
    if (found) fired.push(found.id);
  }
  return fired;
}

test('a single key and a two-key sequence fire their bindings', () => {
  assert.deepEqual(play([['c']]), ['new-task']);
  assert.deepEqual(play([['g', {}, 0], ['i', {}, 400]]), ['inbox']);
  assert.deepEqual(play([['?', { shiftKey: true }]]), ['help']);
  assert.deepEqual(play([['i'], ['h']]), []);
});

test('the second key of a sequence has to come within a second', () => {
  assert.deepEqual(play([['g', {}, 0], ['i', {}, SEQUENCE_TIMEOUT + 1]]), []);
  assert.deepEqual(play([['g', {}, 0], ['i', {}, SEQUENCE_TIMEOUT]]), ['inbox']);
  // Another key breaks the sequence, and that key is read on its own.
  assert.deepEqual(play([['g', {}, 0], ['x', {}, 100], ['i', {}, 200]]), []);
  assert.deepEqual(play([['g', {}, 0], ['c', {}, 100]]), ['new-task']);
  // Shift on its way to another key does not break it.
  assert.deepEqual(play([['g', {}, 0], ['Shift', { shiftKey: true }, 100], ['h', {}, 200]]), ['history']);
});

// An element as the registry reads it: its tag, its input type, whether it is editable, the chords it keeps for
// itself (data-own-keys), whether it is a menu (data-shell-menu) and its parent.
function element({ tagName = 'DIV', type, isContentEditable = false, ownKeys = null, menu = false, parent = null } = {}) {
  const attributes = { 'data-own-keys': ownKeys, 'data-shell-menu': menu ? '' : null };
  const node = {
    tagName,
    type,
    isContentEditable,
    parentElement: parent,
    getAttribute: (name) => attributes[name] ?? null,
    closest(selector) {
      const name = selector.slice(1, -1);
      assert.ok(name in attributes, selector);
      for (let at = node; at; at = at.parentElement) if (at.getAttribute(name) !== null) return at;
      return null;
    },
  };
  return node;
}
const textField = element({ tagName: 'INPUT', type: 'text' });
const typingTargets = [
  textField,
  element({ tagName: 'INPUT', type: 'search' }),
  element({ tagName: 'TEXTAREA' }),
  element({ tagName: 'SELECT' }),
  element({ isContentEditable: true }),
];

test('single keys and sequences stay quiet while the user types', () => {
  for (const target of typingTargets) {
    assert.deepEqual(play([['c', { target }]]), [], target.tagName);
    assert.deepEqual(play([['g', { target }], ['i']]), [], target.tagName);
  }
  assert.deepEqual(play([['c', { isComposing: true }]]), []);
});

test('a sequence started outside a field is dropped when its second key lands in one', () => {
  assert.deepEqual(play([['g'], ['i', { target: textField }]]), []);
  assert.deepEqual(play([['g'], ['i', { target: textField }], ['i']]), []);
});

test('chords with Ctrl or Cmd fire from text fields too', () => {
  for (const target of typingTargets) {
    assert.deepEqual(play([['k', { target, ctrlKey: true }]]), ['commands'], target.tagName);
    assert.deepEqual(play([['k', { target, metaKey: true }]]), ['commands'], target.tagName);
    assert.deepEqual(play([['\\', { target, ctrlKey: true }]]), ['sidebar'], target.tagName);
    assert.deepEqual(play([['K', { target, ctrlKey: true, shiftKey: true }]]), ['search'], target.tagName);
  }
});

test('an element that owns a chord keeps it for its own, and only that chord', () => {
  const editor = element({ ownKeys: 'mod+k' });
  const target = element({ isContentEditable: true, parent: element({ parent: editor }) });
  assert.deepEqual(play([['k', { target, ctrlKey: true }]]), []);
  assert.deepEqual(play([['k', { target: editor, metaKey: true }]]), []);
  assert.deepEqual(play([['\\', { target, ctrlKey: true }]]), ['sidebar']);
  assert.deepEqual(play([['K', { target, ctrlKey: true, shiftKey: true }]]), ['search']);
  // A list of chords, and an owner further up that keeps another one.
  const list = element({ ownKeys: 'mod+\\  mod+shift+k' });
  assert.deepEqual(play([['\\', { target: list, ctrlKey: true }]]), []);
  assert.deepEqual(play([['K', { target: list, ctrlKey: true, shiftKey: true }]]), []);
  assert.deepEqual(play([['k', { target: list, ctrlKey: true }]]), ['commands']);
  const nested = element({ tagName: 'INPUT', type: 'text', parent: element({ ownKeys: 'mod+\\', parent: editor }) });
  assert.deepEqual(play([['k', { target: nested, ctrlKey: true }], ['\\', { target: nested, ctrlKey: true }]]), []);
});

test('the Markdown editor keeps Ctrl/Cmd+K in its rich editing area and in its source, not in its bar', async () => {
  // The editor as it renders: a bar, then the rich editing area or the source text area, both of which keep the
  // chord: it makes a link there.
  const root = element();
  const rich = element({ isContentEditable: true, parent: element({ ownKeys: 'mod+k', parent: root }) });
  const source = element({ tagName: 'TEXTAREA', ownKeys: 'mod+k', parent: root });
  const toggle = element({ tagName: 'BUTTON', parent: element({ parent: root }) });
  assert.deepEqual(play([['k', { target: rich, ctrlKey: true }]]), []);
  assert.deepEqual(play([['k', { target: source, ctrlKey: true }]]), []);
  assert.deepEqual(play([['k', { target: source, metaKey: true }]]), []);
  assert.deepEqual(play([['k', { target: toggle, metaKey: true }]]), ['commands']);
  // And the source of the editor puts the attribute there: on EditorContent and on the source's text area, and
  // nowhere else.
  const text = await readFile(new URL('../src/MarkdownEditor.jsx', import.meta.url), 'utf8');
  const owners = text.split('\n').filter((line) => line.includes('data-own-keys'));
  assert.equal(owners.length, 2);
  assert.ok(owners.some((line) => /<EditorContent\b[^>]*data-own-keys="mod\+k"/.test(line)), 'the rich editing area');
  assert.ok(owners.some((line) => /<textarea\b[^>]*data-own-keys="mod\+k"/.test(line)), 'the source');
});

test('a checkbox, a radio button or a button takes single keys as shortcuts', () => {
  for (const type of ['checkbox', 'radio', 'button', 'submit']) {
    const target = element({ tagName: 'INPUT', type });
    assert.deepEqual(play([['c', { target }]]), ['new-task'], type);
    assert.deepEqual(play([['g', { target }], ['i', { target }]]), ['inbox'], type);
  }
});

test('nothing fires while a dialog is open, except the bindings of that dialog', () => {
  assert.deepEqual(play([['c']], { dialog: '' }), []);
  assert.deepEqual(play([['k', { ctrlKey: true }]], { dialog: 'commands' }), []);
  assert.deepEqual(play([['g'], ['i']], { dialog: 'shortcuts' }), []);
  assert.deepEqual(play([['?', { shiftKey: true }]], { dialog: 'shortcuts' }), ['help']);
  assert.deepEqual(play([['?', { shiftKey: true }]], { dialog: 'commands' }), []);
});

// The app's own bindings (src/shell/buildCommands.mjs) under the windows that name themselves.
const app = buildBindings({});

test('Ctrl/Cmd+K opens the command menu over the task window and the new-task window, and only it', () => {
  for (const dialog of ['task', 'new-task']) {
    assert.deepEqual(play([['k', { ctrlKey: true }]], { list: app, dialog }), ['commands'], dialog);
    assert.deepEqual(play([['k', { metaKey: true, target: textField }]], { list: app, dialog }), ['commands'], dialog + ', from a field');
    assert.deepEqual(play([['c']], { list: app, dialog }), [], dialog);
    assert.deepEqual(play([['g'], ['i']], { list: app, dialog }), [], dialog);
    assert.deepEqual(play([['?', { shiftKey: true }]], { list: app, dialog }), [], dialog);
    assert.deepEqual(play([['\\', { ctrlKey: true }]], { list: app, dialog }), [], dialog);
    assert.deepEqual(play([['K', { ctrlKey: true, shiftKey: true }]], { list: app, dialog }), [], dialog);
  }
  // A dialog without a name, the command menu itself, the help and the code search stay as they were.
  for (const dialog of ['', 'commands', 'shortcuts', 'search']) {
    assert.deepEqual(play([['k', { ctrlKey: true }]], { list: app, dialog }), [], dialog || 'unnamed');
    assert.deepEqual(play([['c']], { list: app, dialog }), [], dialog || 'unnamed');
    assert.deepEqual(play([['g'], ['i']], { list: app, dialog }), [], dialog || 'unnamed');
  }
  assert.deepEqual(play([['?', { shiftKey: true }]], { list: app, dialog: 'shortcuts' }), ['shortcuts']);
  // The rich Markdown area of the task window keeps Ctrl/Cmd+K for its link.
  const editor = element({ isContentEditable: true, ownKeys: 'mod+k' });
  assert.deepEqual(play([['k', { ctrlKey: true, target: editor }]], { list: app, dialog: 'task' }), []);
  // With no dialog open every binding works as before.
  assert.deepEqual(play([['c']], { list: app }), ['new-task']);
  assert.deepEqual(play([['k', { ctrlKey: true }]], { list: app }), ['commands']);
});

test('a key pressed in an open menu is the menu\'s: only the chords with Ctrl or Cmd act', () => {
  const menu = element({ menu: true });
  const item = element({ parent: menu });
  assert.ok(inMenu(item));
  assert.ok(inMenu(menu));
  assert.ok(!inMenu(element()));
  assert.ok(!inMenu(null));
  assert.deepEqual(play([['c', { target: item }]]), []);
  assert.deepEqual(play([['g', { target: item }], ['i', { target: item }]]), []);
  assert.deepEqual(play([['?', { shiftKey: true, target: item }]]), []);
  assert.deepEqual(play([['k', { ctrlKey: true, target: item }]]), ['commands']);
});

test('Ctrl, Cmd and Alt keep single keys quiet unless the binding asks for them', () => {
  assert.deepEqual(play([['c', { ctrlKey: true }]]), []);
  assert.deepEqual(play([['c', { metaKey: true }]]), []);
  assert.deepEqual(play([['c', { altKey: true }]]), []);
  assert.deepEqual(play([['C', { shiftKey: true }]]), []);
  assert.deepEqual(play([['k']]), []);
  assert.deepEqual(play([['k', { ctrlKey: true }]]), ['commands']);
  assert.deepEqual(play([['k', { metaKey: true }]]), ['commands']);
  assert.deepEqual(play([['k', { ctrlKey: true, altKey: true }]]), []);
  assert.deepEqual(play([['K', { ctrlKey: true, shiftKey: true }]]), ['search']);
  assert.deepEqual(play([['\\', { ctrlKey: true }]]), ['sidebar']);
  assert.deepEqual(play([['g', { ctrlKey: true }], ['i']]), []);
});

test('a key press something else already handled is left alone', () => {
  assert.deepEqual(play([['c', { defaultPrevented: true }]]), []);
  assert.deepEqual(play([['k', { ctrlKey: true, defaultPrevented: true }]]), []);
  assert.deepEqual(play([['g'], ['i', { defaultPrevented: true }]]), []);
  assert.deepEqual(play([['c', { repeat: true }]]), []);
});

test('a key press without a key, as autofill sends, is left alone', () => {
  assert.deepEqual(play([[undefined, { ctrlKey: true }], [undefined], ['c']]), ['new-task']);
  assert.deepEqual(play([['g'], [undefined], ['i']]), ['inbox']);
});

test('typing targets are text inputs, text areas, selects and editable content', () => {
  assert.equal(isTyping({ tagName: 'INPUT' }), true);
  for (const type of ['text', 'search', 'email', 'url', 'tel', 'password', 'number', 'date', 'datetime-local', 'month', 'week', 'time']) {
    assert.equal(isTyping({ tagName: 'INPUT', type }), true, type);
  }
  for (const type of ['checkbox', 'radio', 'button', 'submit', 'reset', 'range', 'color', 'file']) {
    assert.equal(isTyping({ tagName: 'INPUT', type }), false, type);
  }
  assert.equal(isTyping({ tagName: 'TEXTAREA' }), true);
  assert.equal(isTyping({ tagName: 'SELECT' }), true);
  assert.equal(isTyping({ tagName: 'P', isContentEditable: true }), true);
  assert.equal(isTyping({ tagName: 'BUTTON' }), false);
  assert.equal(isTyping(null), false);
});

test('keys read as steps with their modifiers', () => {
  assert.deepEqual(parseKeys('g i'), [
    { key: 'g', mod: false, shift: false, alt: false },
    { key: 'i', mod: false, shift: false, alt: false },
  ]);
  assert.deepEqual(parseKeys('mod+shift+k'), [{ key: 'k', mod: true, shift: true, alt: false }]);
  assert.deepEqual(parseKeys('mod+\\'), [{ key: '\\', mod: true, shift: false, alt: false }]);
});

test('key caps follow the platform', () => {
  assert.deepEqual(keyCaps('mod+k', false), [['Ctrl', 'K']]);
  assert.deepEqual(keyCaps('mod+k', true), [['⌘', 'K']]);
  assert.deepEqual(keyCaps('mod+shift+k', true), [['⌘', '⇧', 'K']]);
  assert.deepEqual(keyCaps('mod+\\', false), [['Ctrl', '\\']]);
  assert.deepEqual(keyCaps('g i', false), [['G'], ['I']]);
  assert.deepEqual(keyCaps('?', false), [['?']]);
  assert.equal(isApplePlatform('MacIntel'), true);
  assert.equal(isApplePlatform('iPhone'), true);
  assert.equal(isApplePlatform('macOS'), true);
  assert.equal(isApplePlatform('Win32'), false);
  assert.equal(isApplePlatform('Linux x86_64'), false);
  assert.equal(isApplePlatform(undefined), false);
});

test('Escape closes an overlay wherever the focus is, unless a modal sits on top of it', () => {
  const escape = (extra = {}) => press('Escape', extra);
  // The mobile menu is no modal: it closes while none is open.
  assert.equal(closesOverlay(escape()), true);
  assert.equal(closesOverlay(escape({ target: textField })), true);
  assert.equal(closesOverlay(escape(), { dialog: '' }), false);
  assert.equal(closesOverlay(escape(), { dialog: 'commands' }), false);
  // The search of code and knowledge is the modal on top while it is open.
  assert.equal(closesOverlay(escape({ target: textField }), { dialog: 'search', own: 'search' }), true);
  assert.equal(closesOverlay(escape(), { dialog: 'search', own: 'search' }), true);
  assert.equal(closesOverlay(escape(), { dialog: 'shortcuts', own: 'search' }), false);
  // Not another key, not while an input method composes, not a press something else handled.
  assert.equal(closesOverlay(press('Enter')), false);
  assert.equal(closesOverlay(press('Esc')), false);
  assert.equal(closesOverlay(escape({ isComposing: true })), false);
  assert.equal(closesOverlay(escape({ defaultPrevented: true })), false);
});

test('the open dialog is the top modal dialog or modal overlay, by its shell name', () => {
  // A page that answers the selector with the elements given, in document order.
  const page = (...open) => ({
    querySelectorAll(selector) {
      assert.equal(selector, MODAL_SELECTOR);
      return open;
    },
  });
  assert.equal(openDialogName(page()), null);
  assert.equal(openDialogName(page({ dataset: {} })), '');
  assert.equal(openDialogName(page({ dataset: {} }, { dataset: { shellDialog: 'commands' } })), 'commands');
  // Modal dialogs and overlays that declare themselves modal count; a docked window opened with show() does not.
  assert.match(MODAL_SELECTOR, /dialog:modal/);
  assert.match(MODAL_SELECTOR, /\[aria-modal="true"\]/);
  assert.doesNotMatch(MODAL_SELECTOR, /dialog\[open\]/);
});

test('of several open dialogs, the one that holds the focus is on top', () => {
  // The command menu comes before the task window in the page, but opened over it, it holds the focus.
  const field = {};
  const input = {};
  const commands = { dataset: { shellDialog: 'commands' }, contains: (node) => node === commands || node === field };
  const task = { dataset: { shellDialog: 'task' }, contains: (node) => node === task || node === input };
  const page = (activeElement) => ({ activeElement, querySelectorAll: () => [commands, task] });
  assert.equal(openDialogName(page(field)), 'commands');
  assert.equal(openDialogName(page(input)), 'task');
  // The focus outside every dialog (a click on the backdrop leaves it on the body): the last one counts.
  assert.equal(openDialogName(page({})), 'task');
  assert.equal(openDialogName(page(null)), 'task');
});

// A part of the task window as windowEscape reads it: its tag, input type, value or text, whether it is editable or
// read only, the keys it keeps for its own (data-own-keys) and its parent. The dialog a part is in is the nearest
// DIALOG up from it, the part itself included.
function part({ tagName = 'DIV', type, value, text = '', isContentEditable = false, readOnly = false, ownKeys = null, parent = null } = {}) {
  const attributes = { 'data-own-keys': ownKeys };
  const node = {
    tagName,
    type,
    value,
    textContent: text,
    isContentEditable,
    readOnly,
    parentElement: parent,
    getAttribute: (name) => attributes[name] ?? null,
    closest(selector) {
      const found = selector === 'dialog'
        ? (at) => at.tagName === 'DIALOG'
        : (at) => at.getAttribute(selector.slice(1, -1)) !== null;
      for (let at = node; at; at = at.parentElement) if (found(at)) return at;
      return null;
    },
  };
  return node;
}

test('Escape in the task window: a field that holds typed text only leaves it, the next Escape closes the window', () => {
  const win = part({ tagName: 'DIALOG' });
  const body = part({ parent: win });
  const escape = (target, extra = {}) => windowEscape(press('Escape', { target, ...extra }), win);
  // Nothing typed: Escape closes the window, from the window itself, a button, an empty field or a select.
  assert.equal(escape(win), 'close');
  assert.equal(escape(part({ tagName: 'BUTTON', parent: body })), 'close');
  assert.equal(escape(part({ tagName: 'TEXTAREA', value: '', parent: body })), 'close');
  assert.equal(escape(part({ tagName: 'TEXTAREA', value: ' \n ', parent: body })), 'close', 'blanks are no text');
  assert.equal(escape(part({ tagName: 'SELECT', value: 'Ada', parent: body })), 'close');
  // Typed text: the new-comment box, a text input (one without a type too), the Markdown source of a text.
  assert.equal(escape(part({ tagName: 'TEXTAREA', value: 'Looks good', parent: body })), 'leave');
  assert.equal(escape(part({ tagName: 'INPUT', value: 'Write the tests', parent: body })), 'leave');
  assert.equal(escape(part({ tagName: 'INPUT', type: 'text', value: 'payments', parent: body })), 'leave');
  assert.equal(escape(part({ tagName: 'INPUT', type: 'search', value: 'x', parent: body })), 'leave');
  // The rich text of "Your decision": ProseMirror prevents the default of every Escape and uses none.
  assert.equal(escape(part({ isContentEditable: true, text: 'Change the colour', parent: body }), { defaultPrevented: true }), 'leave');
  assert.equal(escape(part({ isContentEditable: true, text: '', parent: body }), { defaultPrevented: true }), 'close');
  // A value that is no typed text: a day, a number, a check box, a field that cannot be edited.
  assert.equal(escape(part({ tagName: 'INPUT', type: 'date', value: '2026-12-24', parent: body })), 'close');
  assert.equal(escape(part({ tagName: 'INPUT', type: 'number', value: '3', parent: body })), 'close');
  assert.equal(escape(part({ tagName: 'INPUT', type: 'checkbox', value: 'on', parent: body })), 'close');
  assert.equal(escape(part({ tagName: 'INPUT', value: 'https://example.test/x', readOnly: true, parent: body })), 'close');
});

test('Escape that belongs to something inside the task window is left to it, and a held Escape does nothing more', () => {
  const win = part({ tagName: 'DIALOG' });
  const body = part({ parent: win });
  const escape = (target, extra = {}) => windowEscape(press('Escape', { target, ...extra }), win);
  const field = part({ tagName: 'TEXTAREA', value: 'Draft', parent: body });
  // Another key; a press while an input method composes.
  assert.equal(windowEscape(press('Enter', { target: field }), win), 'ignore');
  assert.equal(windowEscape(press('Esc', { target: field }), win), 'ignore');
  assert.equal(escape(field, { isComposing: true }), 'ignore');
  // A press something inside used: an open menu, or the list of a field, prevents the default of its Escape.
  assert.equal(escape(field, { defaultPrevented: true }), 'ignore');
  assert.equal(escape(part({ tagName: 'BUTTON', parent: body }), { defaultPrevented: true }), 'ignore');
  // An element that keeps Escape for its own (data-own-keys, in any case), and only Escape.
  assert.equal(escape(part({ tagName: 'INPUT', value: 'x', parent: part({ ownKeys: 'mod+k Escape', parent: body }) })), 'ignore');
  assert.equal(escape(part({ tagName: 'INPUT', value: 'x', parent: part({ ownKeys: 'mod+k', parent: body }) })), 'leave');
  // A dialog opened inside the window has the press; so has an element of another part of the page.
  const inner = part({ tagName: 'DIALOG', parent: body });
  assert.equal(escape(part({ tagName: 'TEXTAREA', value: 'Why', parent: inner })), 'ignore');
  assert.equal(escape(inner), 'ignore');
  assert.equal(escape(part({ tagName: 'BUTTON' })), 'ignore');
  assert.equal(escape(page), 'ignore');
  assert.equal(windowEscape(press('Escape', { target: field }), null), 'ignore');
  // A held key repeats its press: the window keeps it and stays, so leaving the field and closing take a press each.
  assert.equal(escape(field, { repeat: true }), 'stay');
  assert.equal(escape(win, { repeat: true }), 'stay');
});

test('the task window, docked or modal, asks windowEscape and takes the focus itself when Escape leaves a field', async () => {
  const text = await readFile(new URL('../src/app.jsx', import.meta.url), 'utf8');
  const modal = text.slice(text.indexOf('function Modal('), text.indexOf('function MapSearchResults('));
  assert.match(text, /import \{[^}]*\bwindowEscape\b[^}]*\} from '\.\/shell\/shortcuts\.mjs';/);
  // Only the task window: the other windows keep their Escape (the cancel of a modal dialog). The task window is the
  // only one that docks, so no second Escape path for a docked window is left beside windowEscape.
  assert.match(modal, /onKeyDown=\{\(e\) => \{\n(\s+\/\/[^\n]*\n)*\s+if \(dialog !== 'task'\) return;\n\s+const step = windowEscape\(e\.nativeEvent, ref\.current\);/);
  assert.match(modal, /if \(step === 'ignore'\) return;\n\s+e\.preventDefault\(\);\n\s+if \(step === 'leave'\) ref\.current\.focus\(\);\n\s+else if \(step === 'close'\) onClose\(\);/);
  assert.doesNotMatch(modal, /e\.key === 'Escape'/);
  // The window can take the focus (not by Tab), and a cancel that comes from a dialog inside it is not its own.
  assert.match(modal, /tabIndex=\{dialog === 'task' \? -1 : undefined\}/);
  assert.match(modal, /onCancel=\{\(e\) => \{\n\s+if \(e\.target !== ref\.current\) return;\n\s+e\.preventDefault\(\);\n\s+onClose\(\);/);
});

test('Escape over the System closes its panel only when no window of ours and no open menu at the side takes it', async () => {
  const system = await readFile(new URL('../src/SystemPage.jsx', import.meta.url), 'utf8');
  const guard = system.match(/ev\.key === 'Escape' && !document\.querySelector\('([^']+)'\)\) setPanel\(false\);/);
  assert.ok(guard, 'the panel closes on Escape behind a guard');
  // The System's own windows and popovers (role dialog), a window marked .modal, our dialogs (the help of the
  // shortcuts, a confirmation, the command menu, the task window: <dialog> elements, open while they show) and the
  // menu at the side while it is open over the page on a narrow screen. useEscape of the shell listens after the
  // System's handler, so the guard has to see them itself.
  assert.deepEqual(guard[1].split(',').map((part) => part.trim()), ['.modal', '[role="dialog"]', 'dialog[open]', '.sidebar.mobile-open']);
  const sidebar = await readFile(new URL('../src/shell/Sidebar.jsx', import.meta.url), 'utf8');
  assert.match(sidebar, /className=\{'sidebar ' \+ \(mobileOpen \? 'mobile-open' : ''\)\}/);
  for (const file of ['shell/ShortcutsHelp.jsx', 'shell/ConfirmDialog.jsx', 'shell/CommandPalette.jsx']) {
    assert.match(await readFile(new URL('../src/' + file, import.meta.url), 'utf8'), /<dialog\b/, file);
  }
});
