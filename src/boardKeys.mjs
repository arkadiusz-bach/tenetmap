import { t } from './i18n.mjs';
import { MODAL_SELECTOR, inMenu, isTyping } from './shell/shortcuts.mjs';

// Whether the keys of the Tasks page stay quiet for a key press: one with Ctrl or Cmd; one with Alt, except
// Alt+↑ and Alt+↓, which move the focused task up or down; one something else has handled (the app's shortcuts);
// one while the user types, in the app's sense (isTyping: a checkbox, a radio button or a button is no typing); one
// in an open menu (src/shell/Menu.jsx), whose keys are its own; and one while a window is open over the page, docked
// or modal, the search of code and knowledge included. root is the document.
export function boardKeysQuiet(press, root) {
  if (press.defaultPrevented || press.ctrlKey || press.metaKey || isTyping(press.target) || inMenu(press.target)) return true;
  if (press.altKey && (press.shiftKey || (press.key !== 'ArrowUp' && press.key !== 'ArrowDown'))) return true;
  return Boolean(root.querySelector('dialog[open], ' + MODAL_SELECTOR));
}

// What a key press does on the Tasks page, the same in the list and on the board, or null: the names the handler of
// src/TaskBoard.jsx acts on. Ask boardKeysQuiet first. The slash and the dot count whatever Shift does, as some
// keyboard layouts type them with it; a capital letter is no key of the page.
export function boardKeyAction(press) {
  const { key } = press;
  if (key === '/' && !press.altKey) return 'search';
  if (key === '.' && !press.altKey) return 'menu';
  if (press.altKey) {
    if (press.shiftKey) return null;
    return key === 'ArrowUp' ? 'move-up' : key === 'ArrowDown' ? 'move-down' : null;
  }
  if (press.shiftKey) {
    return { ArrowUp: 'extend-up', ArrowDown: 'extend-down', ArrowLeft: 'move-left', ArrowRight: 'move-right' }[key] ?? null;
  }
  return PLAIN_KEYS[key] ?? null;
}

const PLAIN_KEYS = {
  n: 'new',
  j: 'next',
  ArrowDown: 'next',
  k: 'previous',
  ArrowUp: 'previous',
  ArrowLeft: 'left',
  ArrowRight: 'right',
  Enter: 'open',
  x: 'select',
  s: 'status',
  a: 'assignee',
  p: 'priority',
  l: 'labels',
  e: 'estimate',
  i: 'iteration',
  v: 'layout',
  Escape: 'clear',
};

// The keys of the Tasks page (boardKeyAction above), for the help of the ? key (src/shell/ShortcutsHelp.jsx). keys
// lists the alternatives in the notation of src/shell/shortcuts.mjs, so the help shows them as key caps like the
// app's own shortcuts. None starts with G or is C, the app's: I opens the iteration menu, and G then I stays the
// app's way to the Inbox, as the app reads its keys first. Keep this list in step with boardKeyAction.
export const BOARD_SHORTCUTS = [
  { id: 'board:new', keys: ['n'], title: t('New task') },
  { id: 'board:search', keys: ['/'], title: t('Search') },
  { id: 'board:next', keys: ['j', 'k', '↓', '↑'], title: t('Next or previous task') },
  { id: 'board:column', keys: ['←', '→'], title: t('Task in the column to the left or right') },
  { id: 'board:open', keys: ['Enter'], title: t('Open the focused task') },
  { id: 'board:select', keys: ['x'], title: t('Select the focused task') },
  { id: 'board:extend', keys: ['shift+↑', 'shift+↓'], title: t('Extend the selection up or down') },
  { id: 'board:status', keys: ['s'], title: t('Change the status') },
  { id: 'board:assignee', keys: ['a'], title: t('Change the assignee') },
  { id: 'board:priority', keys: ['p'], title: t('Change the priority') },
  { id: 'board:labels', keys: ['l'], title: t('Change the labels') },
  { id: 'board:estimate', keys: ['e'], title: t('Change the estimate') },
  { id: 'board:iteration', keys: ['i'], title: t('Change the iteration') },
  { id: 'board:move-column', keys: ['shift+←', 'shift+→'], title: t('Move the task to the column to the left or right') },
  { id: 'board:move-row', keys: ['alt+↑', 'alt+↓'], title: t('Move the task up or down') },
  { id: 'board:menu', keys: ['.'], title: t('Menu of the focused task') },
  { id: 'board:view', keys: ['v'], title: t('Switch between the list and the board') },
  { id: 'board:clear', keys: ['Escape'], title: t('Clear the selection') },
];
