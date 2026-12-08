import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import {
  MAX_ROWS,
  MENU_START,
  RECENT_COMMANDS,
  RECENT_KEPT,
  RECENT_SECTION,
  activeIndex,
  backspaceStep,
  goesBack,
  groupCommands,
  levelCommands,
  menuLevels,
  menuSections,
  rankCommands,
  rememberCommand,
} from '../src/shell/commands.mjs';

const command = (id, title, section = 'Go to', extra = {}) => ({ id, title, section, run() {}, ...extra });
const commands = [
  command('inbox', 'Inbox'),
  command('board', 'Tasks'),
  command('settings', 'Project settings'),
  command('memory', 'Pamięć projektu'),
  command('sources', 'Źródła'),
  command('complex', 'Złożone zadania'),
  command('theme', 'Switch to the dark theme', 'Actions'),
  command('task:ORD-12', 'Fix the login form', 'Tasks', { keywords: ['ORD-12'], hint: 'ORD-12' }),
];
const ids = (list) => list.map((item) => item.id);

test('without a query every command shows, the recent ones first', () => {
  assert.deepEqual(ids(rankCommands(commands, '', [])), ids(commands));
  assert.deepEqual(ids(rankCommands(commands, '  ', ['theme', 'gone', 'board'])).slice(0, 3), ['theme', 'board', 'inbox']);
  assert.equal(rankCommands(commands, '', ['theme']).length, commands.length);
});

test('case and diacritics do not matter, Polish ł included', () => {
  assert.deepEqual(ids(rankCommands(commands, 'PAMIEC', [])), ['memory']);
  assert.deepEqual(ids(rankCommands(commands, 'zrodla', [])), ['sources']);
  assert.deepEqual(ids(rankCommands(commands, 'zlozone', [])), ['complex']);
  assert.deepEqual(ids(rankCommands(commands, 'Źród', [])), ['sources']);
});

test('the letters of the query only have to come in order', () => {
  assert.deepEqual(ids(rankCommands(commands, 'prst', [])), ['settings']);
  assert.deepEqual(ids(rankCommands(commands, 'xyz', [])), []);
  assert.deepEqual(ids(rankCommands(commands, 'tsk', [])), ['board']);
});

test('keywords find a command too, such as a task by its ID', () => {
  assert.deepEqual(ids(rankCommands(commands, 'ord-12', [])), ['task:ORD-12']);
  assert.deepEqual(ids(rankCommands(commands, 'ord12', [])), ['task:ORD-12']);
});

test('a match at the start of a word ranks above one inside a word', () => {
  const list = [command('a', 'Settings'), command('b', 'Go to Inbox'), command('c', 'Interesting')];
  assert.deepEqual(ids(rankCommands(list, 'in', [])), ['c', 'b', 'a']);
  const words = [command('artists', 'Artists'), command('task-settings', 'Task settings')];
  assert.deepEqual(ids(rankCommands(words, 'ts', [])), ['task-settings', 'artists']);
});

test('commands that match equally keep their order', () => {
  const list = [command('one', 'Open A'), command('two', 'Open B'), command('three', 'Open C')];
  assert.deepEqual(ids(rankCommands(list, 'open', [])), ['one', 'two', 'three']);
});

test('sections come in the order of their best command, each with its commands in order', () => {
  const ranked = [command('t1', 'A', 'Tasks'), command('p1', 'B', 'Go to'), command('t2', 'C', 'Tasks')];
  assert.deepEqual(groupCommands(ranked).map(({ section, items }) => [section, ids(items)]),
    [['Tasks', ['t1', 't2']], ['Go to', ['p1']]]);
  assert.deepEqual(groupCommands([]), []);
});

test('an empty menu starts with the recent commands, newest first, each shown once', () => {
  const list = [
    command('inbox', 'Inbox'),
    command('board', 'Tasks'),
    command('mcp', 'Connect an agent', 'Actions'),
    command('light', 'Light', 'Theme'),
    command('dark', 'Dark', 'Theme'),
  ];
  const shown = (query, recent) => menuSections(list, query, recent).map(({ section, items }) => [section, ids(items)]);
  // A recent Dark does not lift its section: Go to, Actions and Theme keep their order.
  assert.deepEqual(shown('', ['dark', 'gone', 'board']),
    [[RECENT_SECTION, ['dark', 'board']], ['Go to', ['inbox']], ['Actions', ['mcp']], ['Theme', ['light']]]);
  assert.deepEqual(shown(' ', []), [['Go to', ['inbox', 'board']], ['Actions', ['mcp']], ['Theme', ['light', 'dark']]]);
  // At most five, and none while there is a query.
  assert.deepEqual(shown('', ['light', 'dark', 'mcp', 'board', 'inbox', 'x'])[0][1], ['light', 'dark', 'mcp', 'board', 'inbox']);
  assert.equal(shown('', ['inbox', 'board', 'mcp', 'light', 'dark']).length, 1);
  assert.deepEqual(shown('dark', ['dark']), [['Theme', ['dark']]]);
  assert.equal(RECENT_SECTION, 'Recent');
});

test('recent commands that are gone do not take a place among the five', () => {
  const list = ['a', 'b', 'c', 'd', 'e', 'f'].map((id) => command(id, id.toUpperCase()));
  // Tasks and searches need a query, and a project may be gone: their IDs are skipped, not counted.
  const recent = ['task:ORD-1', 'a', 'search', 'b', 'project:old', 'c', 'd', 'e', 'f'];
  assert.deepEqual(ids(menuSections(list, '', recent)[0].items), ['a', 'b', 'c', 'd', 'e']);
  // So more IDs are kept than the menu shows.
  let kept = [];
  for (let i = 0; i < RECENT_KEPT + 3; i++) kept = rememberCommand(kept, 'id' + i);
  assert.equal(kept.length, RECENT_KEPT);
  assert.equal(kept[0], 'id' + (RECENT_KEPT + 2));
  assert.ok(RECENT_KEPT > RECENT_COMMANDS);
});

test('the chosen row is kept by its command and falls back to the first row', () => {
  const rows = [command('a', 'A'), command('b', 'B'), command('c', 'C')];
  assert.equal(activeIndex(rows, 'b'), 1);
  assert.equal(activeIndex([rows[2], rows[1]], 'b'), 1);
  assert.equal(activeIndex(rows, 'gone'), 0);
  assert.equal(activeIndex(rows, null), 0);
  assert.equal(activeIndex([], 'a'), -1);
});

test('a row that cannot be run (the current value of a list) is never the chosen one', () => {
  const rows = [command('a', 'A', 'Status', { disabled: true }), command('b', 'B'), command('c', 'C', 'Status', { disabled: true })];
  assert.equal(activeIndex(rows, null), 1);
  assert.equal(activeIndex(rows, 'a'), 1);
  assert.equal(activeIndex(rows, 'c'), 1);
  assert.equal(activeIndex(rows, 'b'), 1);
  assert.equal(activeIndex([rows[0]], null), -1);
});

test('the commands of a task come first in an empty menu, before the recent ones, and rank with the rest for a query', () => {
  const list = [
    command('inbox', 'Inbox'),
    command('dark', 'Dark', 'Theme'),
    command('task-action:status', 'Change status…', 'ORD-7 · Fix the login', { lead: true }),
    command('task-action:copy-id', 'Copy task ID', 'ORD-7 · Fix the login', { lead: true }),
  ];
  const shown = (query, recent) => menuSections(list, query, recent).map(({ section, items }) => [section, ids(items)]);
  assert.deepEqual(shown('', ['dark']), [
    ['ORD-7 · Fix the login', ['task-action:status', 'task-action:copy-id']],
    [RECENT_SECTION, ['dark']],
    ['Go to', ['inbox']],
  ]);
  assert.deepEqual(shown('', []), [['ORD-7 · Fix the login', ['task-action:status', 'task-action:copy-id']], ['Go to', ['inbox']], ['Theme', ['dark']]]);
  // An ID of a lead command among the recent ones takes no place there.
  assert.deepEqual(shown('', ['task-action:status', 'dark'])[1], [RECENT_SECTION, ['dark']]);
  assert.deepEqual(shown('copy', ['dark']), [['ORD-7 · Fix the login', ['task-action:copy-id']]]);
  // Inbox starts with the I, Copy task ID only has it at the start of a word: the task's section comes second.
  assert.deepEqual(shown('i', []), [['Go to', ['inbox']], ['ORD-7 · Fix the login', ['task-action:copy-id']]]);
  // The limit of rows holds with them too.
  const many = Array.from({ length: 80 }, (_, i) => command('c' + i, 'Command ' + i));
  const lead = Array.from({ length: 6 }, (_, i) => command('t' + i, 'Task action ' + i, 'ORD-7', { lead: true }));
  assert.equal(menuSections([...many, ...lead], '', ['c3']).flatMap((section) => section.items).length, MAX_ROWS);
});

// The levels of the menu: a command with items opens a level of its own in the same menu, with the field cleared and
// a breadcrumb; Backspace in the empty field goes back to where the level below was.
const status = command('task-action:status', 'Change status…', 'ORD-7', {
  crumbs: ['ORD-7', 'Status'],
  items: () => [command('status:todo', 'To do', '', { disabled: true }), command('status:done', 'Done', ''), command('status:blocked', 'Blocked', '')],
});

test('a command with items opens its level, and Backspace on its empty field goes back where the menu was', () => {
  let levels = MENU_START;
  assert.deepEqual(levels, [{ id: null, crumbs: [], title: '', query: '', activeId: null, selected: false }]);
  levels = menuLevels(levels, { type: 'type', query: 'sta' });
  assert.deepEqual(levels.at(-1), { id: null, crumbs: [], title: '', query: 'sta', activeId: null, selected: false });
  levels = menuLevels(levels, { type: 'choose', id: 'inbox' });
  levels = menuLevels(levels, { type: 'open', command: status });
  assert.equal(levels.length, 2);
  assert.deepEqual(levels[1], { id: 'task-action:status', crumbs: ['ORD-7', 'Status'], title: 'Change status…', query: '', activeId: null, selected: false });
  assert.equal(levels[0].activeId, 'task-action:status', 'the command it came from stays chosen below');
  assert.equal(levels[0].query, 'sta', 'and so does what was typed there');
  levels = menuLevels(levels, { type: 'type', query: 'd' });
  levels = menuLevels(levels, { type: 'choose', id: 'status:done' });
  assert.equal(levels[1].query, 'd');
  assert.equal(levels[1].activeId, 'status:done');
  // Back where the menu was, with what was typed there selected: the next letter replaces it.
  levels = menuLevels(levels, { type: 'back' });
  assert.deepEqual(levels, [{ id: null, crumbs: [], title: '', query: 'sta', activeId: 'task-action:status', selected: true }]);
  assert.equal(menuLevels(levels, { type: 'choose', id: 'inbox' })[0].selected, true, 'the arrow keys keep the selection');
  assert.deepEqual(menuLevels(levels, { type: 'type', query: 'p' })[0], { id: null, crumbs: [], title: '', query: 'p', activeId: null, selected: false });
  assert.equal(menuLevels(levels, { type: 'back' }), levels, 'the first level stays');
  assert.deepEqual(menuLevels(MENU_START, { type: 'open', command: command('x', 'Plain') })[1].crumbs, ['Plain']);
});

test('a level lists the items of its command, read again from a fresh build', () => {
  let round = 0;
  const build = (query) => {
    round++;
    return [command('inbox', 'Inbox ' + query), { ...status, items: () => status.items().map((item) => ({ ...item, title: item.title + ' ' + round })) }];
  };
  const open = menuLevels(MENU_START, { type: 'open', command: status });
  assert.deepEqual(ids(levelCommands(MENU_START, build)), ['inbox', 'task-action:status']);
  assert.deepEqual(ids(levelCommands(open, build)), ['status:todo', 'status:done', 'status:blocked']);
  assert.equal(levelCommands(open, build)[1].title, 'Done 3', 'the items of this build, not of an older one');
  // The command is gone (its task was deleted meanwhile): the level is empty.
  assert.deepEqual(levelCommands(open, () => [command('inbox', 'Inbox')]), []);
  assert.deepEqual(levelCommands(menuLevels(MENU_START, { type: 'open', command: command('inbox', 'Inbox') }), build), []);
});

test('Backspace goes back only in the empty field of a nested level, and never deletes a character on the way', () => {
  const nested = menuLevels(MENU_START, { type: 'open', command: status });
  const typed = menuLevels(nested, { type: 'type', query: 'd' });
  const key = (extra = {}) => ({ key: 'Backspace', repeat: false, isComposing: false, ctrlKey: false, metaKey: false, altKey: false, ...extra });
  assert.equal(goesBack(nested, key()), true);
  assert.equal(goesBack(typed, key()), false, 'a character to delete');
  assert.equal(goesBack(MENU_START, key()), false, 'no level to go back to');
  assert.equal(goesBack(nested, key({ repeat: true })), false, 'a held key stops at the empty field');
  assert.equal(goesBack(nested, key({ isComposing: true })), false);
  for (const modifier of ['ctrlKey', 'metaKey', 'altKey']) assert.equal(goesBack(nested, key({ [modifier]: true })), false, modifier);
  assert.equal(goesBack(nested, key({ key: 'Delete' })), false);
  assert.equal(goesBack(nested, key({ key: 'Escape' })), false, 'Escape closes the whole menu');
});

// Backspace held down, one key event at a time: a keydown with repeat for each repeat, then a keyup.
const backspace = (extra = {}) => ({ type: 'keydown', key: 'Backspace', repeat: false, isComposing: false, ctrlKey: false, metaKey: false, altKey: false, ...extra });
const release = { type: 'keyup', key: 'Backspace' };

test('a Backspace that went back holds until the key is released, and a non-empty field deletes as usual', () => {
  const below = menuLevels(MENU_START, { type: 'type', query: 'sta' });
  const nested = menuLevels(below, { type: 'open', command: status });
  const typed = menuLevels(nested, { type: 'type', query: 'd' });
  const back = menuLevels(nested, { type: 'back' });
  // A fresh press in the empty field of a nested level goes back, and holds.
  assert.deepEqual(backspaceStep(nested, backspace(), false), { step: 'back', held: true });
  // Its repeats land on the level below: they do nothing at all, until the key is released.
  assert.deepEqual(backspaceStep(back, backspace({ repeat: true }), true), { step: 'hold', held: true });
  assert.deepEqual(backspaceStep(back, release, true), { step: null, held: false });
  // Then a press deletes as usual, and so does one in a field with text, held or not.
  assert.deepEqual(backspaceStep(back, backspace(), false), { step: null, held: false });
  assert.deepEqual(backspaceStep(typed, backspace(), false), { step: null, held: false });
  assert.deepEqual(backspaceStep(typed, backspace({ repeat: true }), false), { step: null, held: false });
  // A held key that emptied the field of a nested level stops there: a repeat never goes back.
  assert.deepEqual(backspaceStep(nested, backspace({ repeat: true }), false), { step: null, held: false });
  // A press that is not a repeat starts afresh, even when the release was missed (it went to another window).
  assert.deepEqual(backspaceStep(back, backspace(), true), { step: null, held: false });
  assert.deepEqual(backspaceStep(nested, backspace(), true), { step: 'back', held: true });
  // Other keys leave it alone.
  assert.deepEqual(backspaceStep(back, backspace({ key: 'a' }), true), { step: null, held: true });
  assert.deepEqual(backspaceStep(back, { type: 'keyup', key: 'a' }, true), { step: null, held: true });
});

test('Backspace held down in the empty field of a nested level goes back one level and eats nothing there', () => {
  // The menu and its field as the browser keeps it: a Backspace the menu leaves to the field deletes the selected
  // text, else the last character; one the menu holds does nothing.
  const press = ({ levels, held }, event) => {
    const next = backspaceStep(levels, event, held);
    const top = levels.at(-1);
    if (next.step === 'back') levels = menuLevels(levels, { type: 'back' });
    else if (!next.step && event.type === 'keydown' && event.key === 'Backspace' && top.query) {
      levels = menuLevels(levels, { type: 'type', query: top.selected ? '' : top.query.slice(0, -1) });
    }
    return { levels, held: next.held };
  };
  const hold = (state, repeats) => {
    state = press(state, backspace());
    for (let i = 0; i < repeats; i++) state = press(state, backspace({ repeat: true }));
    return press(state, release);
  };
  const below = menuLevels(MENU_START, { type: 'type', query: 'sta' });
  const nested = menuLevels(below, { type: 'open', command: status });
  let state = hold({ levels: nested, held: false }, 8);
  assert.deepEqual(state.levels, [{ ...below[0], activeId: 'task-action:status', selected: true }], 'back once, "sta" kept');
  // The next press deletes the selected query as a whole.
  state = hold(state, 0);
  assert.equal(state.levels.at(-1).query, '');
  // Held down on a nested level with text: the text goes, the key stops at the empty field, and the next press goes
  // back.
  state = hold({ levels: menuLevels(nested, { type: 'type', query: 'do' }), held: false }, 8);
  assert.deepEqual(state.levels.map((level) => level.query), ['sta', '']);
  state = hold(state, 8);
  assert.deepEqual(state.levels.map((level) => level.query), ['sta']);
});

test('the menu swallows what backspaceStep holds, and selects the query of a level it came back to', async () => {
  const source = await readFile(new URL('../src/shell/CommandPalette.jsx', import.meta.url), 'utf8');
  assert.match(source, /const held = useRef\(false\);/);
  assert.match(source, /const backspace = backspaceStep\(levels, \{ type: 'keydown', key, repeat, ctrlKey, metaKey, altKey, isComposing: false \}, held\.current\);\n\s+held\.current = backspace\.held;\n\s+if \(backspace\.step\) \{\n(\s+\/\/[^\n]*\n)*\s+event\.preventDefault\(\);\n\s+if \(backspace\.step === 'back'\) dispatch\(\{ type: 'back' \}\);/);
  assert.match(source, /onKeyUp=\{\(event\) => \{\n\s+held\.current = backspaceStep\(levels, \{ type: 'keyup', key: event\.key \}, held\.current\)\.held;/);
  assert.match(source, /useLayoutEffect\(\(\) => \{\n\s+if \(top\.selected\) field\.current\?\.select\(\);\n\s+\}, \[levels\.length, top\.selected\]\);/);
  assert.doesNotMatch(source, /goesBack\(/, 'the field reads Backspace through backspaceStep only');
});

test('the menu never shows more than its rows', () => {
  const many = Array.from({ length: 5000 }, (_, i) => command('c' + i, 'Task number ' + i, i % 2 ? 'Tasks' : 'Go to'));
  for (const query of ['', 'task', 'tn1']) {
    const shown = menuSections(many, query, []).flatMap((section) => section.items);
    assert.ok(shown.length <= MAX_ROWS, query);
  }
  assert.equal(MAX_ROWS, 50);
});

// A few milliseconds on a quiet machine; the bound is loose so that a busy one running the other tests passes too.
test('ranking 5,000 commands stays well under 100 ms', () => {
  const many = Array.from({ length: 5000 }, (_, i) => command('c' + i, `Zadanie ${i} w projekcie żółtym ${i % 97}`, 'Tasks', { keywords: ['ORD-' + i] }));
  rankCommands(many, 'zad', []);
  const runs = 20;
  const start = performance.now();
  for (let i = 0; i < runs; i++) rankCommands(many, ['zolty 4', 'ord-49', 'zw', 'projekt'][i % 4], []);
  const each = (performance.now() - start) / runs;
  assert.ok(each < 100, `one ranking took ${each.toFixed(2)} ms`);
});

test('a run command moves to the front of the recent ones', () => {
  assert.deepEqual(rememberCommand([], 'a'), ['a']);
  assert.deepEqual(rememberCommand(['b', 'a', 'c'], 'a'), ['a', 'b', 'c']);
  assert.deepEqual(rememberCommand(['1', '2', '3', '4', '5'], '6'), ['6', '1', '2', '3', '4', '5']);
  assert.deepEqual(rememberCommand(['a', 7, null], 'b'), ['b', 'a']);
});
