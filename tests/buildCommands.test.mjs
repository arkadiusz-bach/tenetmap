import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  ACTION_KEYS, GO_TO_KEYS, SYSTEM_KEYS, SYSTEM_SHORTCUTS, TRIAGE_SHORTCUTS, bindingsFor, buildBindings, buildCommands, helpSections,
} from '../src/shell/buildCommands.mjs';
import { BOARD_SHORTCUTS, boardKeyAction } from '../src/boardKeys.mjs';
import { keyCaps } from '../src/shell/shortcuts.mjs';
import { PAGES, SYSTEM_PLACES, pageTitle } from '../src/shell/pages.mjs';

const PAGE_KEYS = PAGES.map((page) => page.key);

// Actions that only record what they were asked to do.
function recorder() {
  const calls = [];
  const record = (name) => (...args) => calls.push([name, ...args]);
  const names = ['navigate', 'openSystem', 'switchProject', 'openTask', 'newTask', 'setTheme', 'showShortcuts', 'openMcp',
    'toggleSidebar', 'searchKnowledge', 'openCommands', 'toggleShortcuts'];
  return { calls, actions: Object.fromEntries(names.map((name) => [name, record(name)])) };
}

const projects = [{ id: 'orders', name: 'Orders' }, { id: 'notes', name: 'Notes' }];
const tasks = Array.from({ length: 20 }, (_, i) => ({ id: 'ORD-' + (i + 1), label: 'Check the payment ' + (i + 1), status: 'todo' }));
tasks.push({ id: 'ORD-99', label: 'Write the release notes', status: 'todo' });

function commandsFor(extra = {}) {
  const { calls, actions } = recorder();
  const commands = buildCommands({ query: '', projects, currentProject: 'orders', tasks, theme: 'system', repositoryBound: false, actions, ...extra });
  return { calls, commands, byId: new Map(commands.map((item) => [item.id, item])) };
}

test('every page has a command, with its shortcut where it has one', () => {
  const { byId, calls } = commandsFor();
  for (const page of PAGE_KEYS) {
    const item = byId.get('go:' + page);
    assert.ok(item, page);
    assert.equal(item.title, pageTitle(page));
    assert.equal(item.shortcut, GO_TO_KEYS[page]);
  }
  byId.get('go:atlas-wiki').run();
  byId.get('go:kb').run();
  assert.deepEqual(calls, [['navigate', 'atlas-wiki'], ['navigate', 'kb']]);
});

test('every command has an ID, a title, a section and something to run', () => {
  const { commands } = commandsFor({ query: 'a', repositoryBound: true });
  assert.equal(new Set(commands.map((item) => item.id)).size, commands.length);
  for (const item of commands) {
    assert.equal(typeof item.title, 'string', item.id);
    assert.ok(item.title && item.section, item.id);
    assert.equal(typeof item.run, 'function', item.id);
  }
});

test('the other projects can be switched to', () => {
  const { byId, calls } = commandsFor();
  assert.equal(byId.has('project:orders'), false);
  byId.get('project:notes').run();
  assert.deepEqual(calls, [['switchProject', 'notes']]);
  assert.equal(commandsFor({ projects: [] }).byId.has('go:settings'), false);
});

test('a workspace without projects has no task to make', () => {
  assert.equal(commandsFor({ projects: [] }).byId.has('new-task'), false);
  assert.ok(commandsFor().byId.has('new-task'));
});

test('the actions of the shell are all there', () => {
  const { byId, calls } = commandsFor({ theme: 'dark' });
  for (const id of ['new-task', 'theme:light', 'theme:dark', 'theme:system', 'shortcuts', 'mcp', 'sidebar']) byId.get(id).run();
  assert.deepEqual(calls, [['newTask'], ['setTheme', 'light'], ['setTheme', 'dark'], ['setTheme', 'system'], ['showShortcuts'],
    ['openMcp'], ['toggleSidebar']]);
  assert.equal(byId.get('new-task').shortcut, ACTION_KEYS.newTask);
  assert.equal(byId.get('shortcuts').shortcut, ACTION_KEYS.shortcuts);
  assert.equal(byId.get('sidebar').shortcut, ACTION_KEYS.sidebar);
  assert.ok(byId.get('theme:dark').hint);
  assert.equal(byId.get('theme:light').hint, undefined);
});

test('tasks show only for a query, the best eight of them', () => {
  assert.equal(commandsFor().commands.some((item) => item.id.startsWith('task:')), false);
  const { commands, calls } = commandsFor({ query: 'payment' });
  const found = commands.filter((item) => item.id.startsWith('task:'));
  assert.equal(found.length, 8);
  assert.deepEqual(found.map((item) => item.hint), ['ORD-1', 'ORD-2', 'ORD-3', 'ORD-4', 'ORD-5', 'ORD-6', 'ORD-7', 'ORD-8']);
  found[0].run();
  assert.deepEqual(calls, [['openTask', tasks[0]]]);
  const byId = commandsFor({ query: 'ord-99' }).commands.filter((item) => item.id.startsWith('task:'));
  assert.deepEqual(byId.map((item) => item.id), ['task:ORD-99']);
  // A result of a query is not a command the empty menu can show again: it stays out of Recent.
  for (const item of found) assert.equal(item.remember, false, item.id);
});

test('code and knowledge are searched only with a query in a project with a repository', () => {
  assert.equal(commandsFor({ query: 'retry' }).byId.has('search'), false);
  assert.equal(commandsFor({ repositoryBound: true }).byId.has('search'), false);
  const { byId, calls } = commandsFor({ query: '  retry policy ', repositoryBound: true });
  assert.match(byId.get('search').title, /retry policy/);
  assert.equal(byId.get('search').remember, false, 'the search of one query stays out of Recent');
  byId.get('search').run();
  assert.deepEqual(calls, [['searchKnowledge', 'retry policy']]);
});

test('the shortcuts are the ones of the plan, each with a title', () => {
  const { actions, calls } = recorder();
  const bindings = buildBindings(actions);
  assert.deepEqual(bindings.map((item) => item.keys).sort(), [
    '?', 'c', 'mod+\\', 'mod+k', 'mod+shift+k',
    'g a', 'g b', 'g c', 'g d', 'g e', 'g h', 'g i', 'g m', 'g o', 'g p', 'g r', 'g t', 'g w', 'g y',
  ].sort());
  for (const item of bindings) assert.ok(item.title && item.section, item.id);
  assert.equal(bindings.find((item) => item.keys === '?').dialog, 'shortcuts');
  assert.deepEqual(bindings.find((item) => item.keys === 'mod+k').dialog, ['task', 'new-task']);
  for (const [page, keys] of Object.entries(GO_TO_KEYS)) {
    assert.ok(pageTitle(page), page);
    bindings.find((item) => item.keys === keys).run();
  }
  assert.deepEqual(calls.map(([, page]) => page), Object.keys(GO_TO_KEYS));
});

test('G and a letter: one letter per page, as the plan gives them', () => {
  assert.deepEqual(GO_TO_KEYS, {
    inbox: 'g i', my: 'g y', projects: 'g p', overview: 'g o', board: 'g b', triage: 'g t', cycles: 'g c', system: 'g m',
    kb: 'g w', 'atlas-wiki': 'g d', 'atlas-memory': 'g e', 'atlas-artifacts': 'g a',
  });
  // The Proposals and the History of the old map are places of the System now, under their old letters.
  assert.deepEqual(SYSTEM_KEYS, { proposals: 'g r', history: 'g h' });
  const letters = [...Object.values(GO_TO_KEYS), ...Object.values(SYSTEM_KEYS)];
  assert.equal(new Set(letters).size, letters.length, 'the letters are unique');
  for (const keys of letters) assert.match(keys, /^g [a-z]$/);
  // G P is Projects now and G R Proposals: in fact, in the command menu and in the help.
  const { actions, calls } = recorder();
  const bindings = buildBindings(actions);
  bindings.find((item) => item.keys === 'g p').run();
  bindings.find((item) => item.keys === 'g r').run();
  bindings.find((item) => item.keys === 'g h').run();
  bindings.find((item) => item.keys === 'g m').run();
  assert.deepEqual(calls, [['navigate', 'projects'], ['openSystem', 'proposals'], ['openSystem', 'history'], ['navigate', 'system']]);
  const { byId } = commandsFor();
  assert.equal(byId.get('go:projects').shortcut, 'g p');
  assert.equal(byId.get('system:proposals').shortcut, 'g r');
  assert.equal(byId.get('go:system').shortcut, 'g m');
  assert.equal(byId.get('go:projects').title, 'Projects');
  const help = helpSections(bindings).find((section) => section.section === 'Go to').items;
  assert.deepEqual(help.find((item) => item.keys === 'g p').title, 'Projects');
  assert.deepEqual(help.find((item) => item.keys === 'g r').title, 'Proposals');
  assert.deepEqual(help.find((item) => item.keys === 'g w').title, 'Wiki');
  assert.deepEqual(help.find((item) => item.keys === 'g d').title, 'Repository documentation');
  // No key of the board's own starts with G or is C.
  for (const item of BOARD_SHORTCUTS) for (const keys of item.keys) assert.ok(keys !== 'g' && keys !== 'c', keys);
});

test('the pages of the old map are places of the System, in the command menu of a project', () => {
  const { byId, calls } = commandsFor();
  assert.deepEqual(SYSTEM_PLACES.map((place) => place.route), ['scenarios', 'assumptions', 'proposals', 'history']);
  for (const { route, title } of SYSTEM_PLACES) {
    const item = byId.get('system:' + route);
    assert.equal(item.title, title);
    assert.equal(item.section, 'Go to');
    assert.equal(item.shortcut, SYSTEM_KEYS[route]);
    // The command menu finds them under the System's name too.
    assert.ok(item.keywords.includes(pageTitle('system')), route);
    item.run();
  }
  assert.deepEqual(calls, [['openSystem', 'scenarios'], ['openSystem', 'assumptions'], ['openSystem', 'proposals'], ['openSystem', 'history']]);
  for (const page of ['map', 'assumptions', 'proposals', 'history']) assert.equal(byId.has('go:' + page), false, page);
  // A workspace without projects has no System to open.
  assert.equal([...commandsFor({ projects: [] }).byId.keys()].some((id) => id.startsWith('system:')), false);
  // No binding of the window belongs to one page: the slash is the board's own, which focuses its search.
  const bindings = buildBindings(recorder().actions);
  for (const page of ['board', 'system', 'inbox', 'atlas-wiki']) assert.deepEqual(bindingsFor(bindings, page), bindings, page);
  assert.equal(bindings.some((item) => item.keys === '/'), false);
});

test('every command has an icon of the shell, a page the one the menu at the side shows', () => {
  // The table imports lucide-react and the page modules, which Node cannot load, so its names are read from the source.
  const source = readFileSync(new URL('../src/shell/icons.js', import.meta.url), 'utf8');
  const table = source.slice(source.indexOf('export const ICONS'));
  const names = new Set([...table.slice(0, table.indexOf('};')).matchAll(/^\s+'?([\w-]+)'?:/gm)].map((found) => found[1]));
  const { commands } = commandsFor({ query: 'payment', repositoryBound: true });
  assert.ok(commands.some((item) => item.id.startsWith('task:')) && commands.some((item) => item.id === 'search'));
  for (const item of commands) {
    assert.ok(names.has(item.icon), `${item.id}: ${item.icon}`);
    if (item.id.startsWith('go:')) assert.equal(item.icon, item.id.slice(3));
    if (item.id.startsWith('system:')) assert.equal(item.icon, item.id.slice(7));
  }
  for (const page of PAGE_KEYS) assert.ok(names.has(page), page);
});

test('the help lists every shortcut as key caps, letters in upper case, the keys of the Tasks, Triage and System pages last', () => {
  const sections = helpSections(buildBindings(recorder().actions));
  // The keys of a page are under its name: the Tasks page has a list and a board.
  assert.deepEqual(sections.map((section) => section.section), ['Go to', 'General', 'Tasks', 'Triage', 'System']);
  assert.deepEqual(sections.slice(-3).map((section) => section.section), [pageTitle('board'), pageTitle('triage'), pageTitle('system')]);
  assert.equal(sections.at(-3).items, BOARD_SHORTCUTS);
  assert.equal(sections.at(-2).items, TRIAGE_SHORTCUTS);
  assert.equal(sections.at(-1).items, SYSTEM_SHORTCUTS);
  assert.deepEqual(SYSTEM_SHORTCUTS.map((item) => [item.keys, item.title]), [
    [['\\'], 'Show or hide the panel'],
    [['Escape'], 'Close the panel, then go one level up'],
  ]);
  assert.deepEqual(TRIAGE_SHORTCUTS.map((item) => [item.keys, item.title]), [
    [['j', 'k'], 'Next or previous task'],
    [['1'], 'Accept to To do'],
    [['2'], 'Mark as duplicate'],
    [['3'], 'Decline'],
    [['Enter'], 'Open the focused task'],
  ]);
  for (const { items } of sections) {
    for (const item of items) {
      assert.ok(item.id && item.title, item.id);
      for (const keys of [].concat(item.keys)) {
        const caps = keyCaps(keys, false).flat();
        assert.ok(caps.length, item.id);
        for (const cap of caps) if (cap.length === 1) assert.equal(cap, cap.toUpperCase(), item.id);
      }
    }
  }
  // The keys of the Tasks page, as boardKeyAction in src/boardKeys.mjs reads them.
  assert.deepEqual(BOARD_SHORTCUTS.map((item) => item.keys), [
    ['n'], ['/'], ['j', 'k', '↓', '↑'], ['←', '→'], ['Enter'], ['x'], ['shift+↑', 'shift+↓'], ['s'], ['a'], ['p'], ['l'],
    ['e'], ['i'], ['shift+←', 'shift+→'], ['alt+↑', 'alt+↓'], ['.'], ['v'], ['Escape'],
  ]);
});

// A key of the help, in the notation of src/shell/shortcuts.mjs, as the key press it stands for.
function pressOf(keys) {
  const parts = keys.split('+');
  const key = parts.at(-1);
  const arrows = { '↑': 'ArrowUp', '↓': 'ArrowDown', '←': 'ArrowLeft', '→': 'ArrowRight' };
  return { key: arrows[key] ?? key, shiftKey: parts.includes('shift'), altKey: parts.includes('alt') };
}

test('the help of the Tasks page lists every key the page acts on, and each key it lists acts', () => {
  const listed = new Set();
  for (const item of BOARD_SHORTCUTS) {
    for (const keys of item.keys) {
      const action = boardKeyAction(pressOf(keys));
      assert.ok(action, keys);
      listed.add(action);
    }
  }
  // Every key press the page could read: the printable characters and the named keys, alone, with Shift, with Alt
  // and with both.
  const named = ['ArrowUp', 'ArrowDown', 'ArrowLeft', 'ArrowRight', 'Enter', 'Escape', 'Tab', 'Backspace', 'Delete', 'Home', 'End'];
  const keys = [...Array.from({ length: 95 }, (_, at) => String.fromCharCode(32 + at)), ...named];
  const acted = new Set();
  for (const key of keys) {
    for (const [shiftKey, altKey] of [[false, false], [true, false], [false, true], [true, true]]) {
      const action = boardKeyAction({ key, shiftKey, altKey });
      if (action) acted.add(action);
    }
  }
  assert.deepEqual([...listed].sort(), [...acted].sort());
});

test('the help of the Triage page lists the keys its handler reads', () => {
  const source = readFileSync(new URL('../src/tasks/TriagePage.jsx', import.meta.url), 'utf8');
  const start = source.indexOf('function onKeyDown(event) {');
  const handler = source.slice(start, source.indexOf("document.addEventListener('keydown', onKeyDown);", start));
  assert.ok(start > 0 && handler.includes("key === 'Enter'"));
  const read = new Set([...handler.matchAll(/\bkey === '([^']+)'/g)].map((found) => found[1]));
  assert.deepEqual([...read].sort(), TRIAGE_SHORTCUTS.flatMap((item) => item.keys).sort());
});

test('the help of the System page lists the keys its handlers read', () => {
  // The panel: the backslash shows or hides it, Escape closes it (src/SystemPage.jsx).
  const page = readFileSync(new URL('../src/SystemPage.jsx', import.meta.url), 'utf8');
  const at = page.indexOf('togglePanel();');
  const start = page.lastIndexOf('const key = (ev) => {', at);
  const panel = page.slice(start, page.indexOf("addEventListener('keydown', key);", at));
  assert.ok(at > 0 && start > 0 && panel.includes('setPanel(false)'));
  const read = new Set([...panel.matchAll(/\bev\.key === '((?:\\\\|[^'])+)'/g)].map((found) => JSON.parse('"' + found[1] + '"')));
  assert.deepEqual([...read].sort(), SYSTEM_SHORTCUTS.flatMap((item) => item.keys).sort());
  // With the panel closed, Escape goes one level up (src/SystemTree.jsx).
  const tree = readFileSync(new URL('../src/SystemTree.jsx', import.meta.url), 'utf8');
  assert.match(tree, /if \(ev\.key !== 'Escape' \|\| ev\.defaultPrevented\) return;[\s\S]{0,300}\.sys-panel[\s\S]{0,300}const up = navParent\(ix, route\);\n\s+if \(up\) move\(up, 'up'\);/);
});
