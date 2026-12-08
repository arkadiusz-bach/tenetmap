import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { BOARD_SHORTCUTS, boardKeyAction, boardKeysQuiet } from '../src/boardKeys.mjs';
import { bindingsFor, buildBindings } from '../src/shell/buildCommands.mjs';
import { SEQUENCE_TIMEOUT, createShortcuts, isTyping } from '../src/shell/shortcuts.mjs';

const body = { tagName: 'BODY' };
const press = (target, extra = {}) => ({
  key: 'j', target, ctrlKey: false, metaKey: false, altKey: false, shiftKey: false, defaultPrevented: false, ...extra,
});
// A page without an open window, and one where the selector the board asks for finds the given one.
const closed = { querySelector: () => null };
const opened = (selector) => ({
  querySelector: (asked) => (asked.split(',').map((item) => item.trim()).includes(selector) ? {} : null),
});
const input = (type) => ({ tagName: 'INPUT', type });

test('the board keys take typing as the app shortcuts do: a checkbox, a radio button or a button is no typing', () => {
  for (const type of ['checkbox', 'radio', 'button', 'submit', 'reset']) {
    assert.equal(boardKeysQuiet(press(input(type)), closed), false, type);
    assert.equal(isTyping(input(type)), false, type);
  }
  const fields = [input(''), input('text'), input('search'), { tagName: 'TEXTAREA' }, { tagName: 'SELECT' }, { tagName: 'DIV', isContentEditable: true }];
  for (const target of fields) {
    assert.equal(boardKeysQuiet(press(target), closed), true, target.tagName + ' ' + (target.type ?? ''));
    assert.equal(isTyping(target), true);
  }
  assert.equal(boardKeysQuiet(press(body), closed), false);
});

test('the board keys stay quiet with Ctrl, Cmd or Alt, and for a key press something else has handled', () => {
  for (const extra of [{ ctrlKey: true }, { metaKey: true }, { altKey: true }, { defaultPrevented: true }]) {
    assert.equal(boardKeysQuiet(press(body, extra), closed), true, JSON.stringify(extra));
  }
  assert.equal(boardKeysQuiet(press(body, { shiftKey: true }), closed), false);
});

test('the board keys stay quiet while a window is open, the search of code and knowledge included', () => {
  for (const selector of ['dialog[open]', 'dialog:modal', '[aria-modal="true"]']) {
    assert.equal(boardKeysQuiet(press(body), opened(selector)), true, selector);
  }
});

test('Alt goes through for the two keys that move a task up or down, and an open menu keeps its keys', () => {
  for (const key of ['ArrowUp', 'ArrowDown']) {
    assert.equal(boardKeysQuiet(press(body, { key, altKey: true }), closed), false, key);
    assert.equal(boardKeysQuiet(press(body, { key, altKey: true, shiftKey: true }), closed), true, 'shift ' + key);
    assert.equal(boardKeysQuiet(press(body, { key, altKey: true, ctrlKey: true }), closed), true, 'ctrl ' + key);
  }
  for (const key of ['ArrowLeft', 'j', 's']) assert.equal(boardKeysQuiet(press(body, { key, altKey: true }), closed), true, key);
  const item = { tagName: 'BUTTON', closest: (selector) => (selector === '[data-shell-menu]' ? {} : null) };
  assert.equal(boardKeysQuiet(press(item), closed), true);
});

test('each key of the help does what the help says, in the list and on the board', () => {
  const action = (key, extra = {}) => boardKeyAction(press(body, { key, ...extra }));
  const expected = {
    n: 'new', '/': 'search', j: 'next', ArrowDown: 'next', k: 'previous', ArrowUp: 'previous',
    ArrowLeft: 'left', ArrowRight: 'right', Enter: 'open', x: 'select', s: 'status', a: 'assignee', p: 'priority',
    l: 'labels', e: 'estimate', i: 'iteration', '.': 'menu', v: 'layout', Escape: 'clear',
  };
  for (const [key, name] of Object.entries(expected)) assert.equal(action(key), name, key);
  assert.equal(action('ArrowUp', { shiftKey: true }), 'extend-up');
  assert.equal(action('ArrowDown', { shiftKey: true }), 'extend-down');
  assert.equal(action('ArrowLeft', { shiftKey: true }), 'move-left');
  assert.equal(action('ArrowRight', { shiftKey: true }), 'move-right');
  assert.equal(action('ArrowUp', { altKey: true }), 'move-up');
  assert.equal(action('ArrowDown', { altKey: true }), 'move-down');
  // A layout that types the slash with Shift still searches; H moves nowhere now, and a capital letter is no key of
  // the page.
  assert.equal(action('/', { shiftKey: true }), 'search');
  for (const key of ['h', 'N', 'S', 'I', 'g', 'c', 'Tab', ' ']) assert.equal(action(key, { shiftKey: key !== key.toLowerCase() }), null, key);
  // The help names exactly these keys.
  assert.deepEqual(BOARD_SHORTCUTS.map((item) => item.id), [
    'board:new', 'board:search', 'board:next', 'board:column', 'board:open', 'board:select', 'board:extend',
    'board:status', 'board:assignee', 'board:priority', 'board:labels', 'board:estimate', 'board:iteration',
    'board:move-column', 'board:move-row', 'board:menu', 'board:view', 'board:clear',
  ]);
});

test('I changes the iteration, as the help says, from the focused task or from the bar of the selected ones', () => {
  const help = BOARD_SHORTCUTS.find((item) => item.id === 'board:iteration');
  assert.deepEqual([help.keys, help.title], [['i'], 'Change the iteration']);
  // The page opens the menu of the kind the bar's Iteration button carries (data-bulk="cycle"): at the focused
  // task, else at that button, a place the focus can go back to.
  const board = readFileSync(new URL('../src/TaskBoard.jsx', import.meta.url), 'utf8');
  assert.match(board, /case 'iteration':\n\s+return keyMenu\('cycle', task, item\);/);
});

// The shell reads a key press first, on the window in the capture phase, and marks the one it acts on
// (src/shell/CommandShell.jsx); the page's keys come after it and stay quiet for that one (src/TaskBoard.jsx).
test('G then I still goes to the Inbox; only an I of its own opens the iteration menu', () => {
  const pages = [];
  const bindings = bindingsFor(buildBindings({ navigate: (page) => pages.push(page) }), 'board');
  const shortcuts = createShortcuts();
  const keyAt = (key, now) => {
    const event = press(body, { key });
    const binding = shortcuts.match(event, bindings, { now, dialog: null });
    if (binding) {
      event.defaultPrevented = true;
      binding.run();
    }
    return boardKeysQuiet(event, closed) ? 'quiet' : boardKeyAction(event);
  };
  assert.equal(keyAt('g', 1000), null, 'G alone does nothing on the page');
  assert.equal(keyAt('i', 1200), 'quiet', 'the I of G then I is the shell’s');
  assert.deepEqual(pages, ['inbox']);
  assert.equal(keyAt('i', 5000), 'iteration');
  // A G pressed longer ago than a sequence lasts starts nothing: the I is the page's.
  assert.equal(keyAt('g', 8000), null);
  assert.equal(keyAt('i', 8000 + SEQUENCE_TIMEOUT + 1), 'iteration');
  assert.deepEqual(pages, ['inbox']);
});
