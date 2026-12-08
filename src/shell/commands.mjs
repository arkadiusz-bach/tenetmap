import { t } from '../i18n.mjs';

// Finding commands in the command menu (Ctrl/Cmd+K). A command is {id, title, section, keywords?, hint?, shortcut?,
// icon?, run}, and may also carry:
// - items(): the commands of a level of their own, which the menu shows in its place (Change status… lists the
//   statuses), with crumbs (['ORD-7', 'Status']) before the field;
// - disabled: shown but never chosen or run (the current value of such a list);
// - lead: first in an empty menu, before the recent commands (the section of the task the menu acts on);
// - remember: false keeps it out of the recent commands;
// - mark: a picture of its own instead of the icon ({status}, {priority} or {avatar}, src/shell/CommandPalette.jsx).
// The query matches when its letters appear in the title or in a keyword in order; case and diacritics do not
// matter. A whole word or the start of a word ranks above letters scattered inside words, so "in" finds Inbox before
// Settings and "ts" finds Task settings before Artists.

// The menu renders at most this many rows; a longer list only grows the work of each key press.
export const MAX_ROWS = 50;
// How many recently run commands come first in an empty menu.
export const RECENT_COMMANDS = 5;
// How many recently run commands are remembered. More than the menu shows: some IDs are not in an empty menu (a
// task or a search needs a query, a project may be gone), and they must not leave it with fewer than five.
export const RECENT_KEPT = 20;

// Folded texts, by text: titles repeat from one key press to the next, so each is folded once.
const folded = new Map();

// Lower case without diacritics. Ł has no decomposition into L and a mark, so it is mapped on its own. The pickers
// (src/shell/menu.mjs) match with it too.
export function fold(text) {
  let value = folded.get(text);
  if (value === undefined) {
    value = String(text).normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/ł/g, 'l');
    if (folded.size > 50000) folded.clear();
    folded.set(text, value);
  }
  return value;
}

// Letters and digits make words; any other character (a space, a hyphen, a quote) ends one. Folded text is lower
// case, so A–Z need no check, and every character beyond ASCII counts as a letter.
function inWord(text, at) {
  const code = text.charCodeAt(at);
  return (code >= 97 && code <= 122) || (code >= 48 && code <= 57) || code > 127;
}
const startsWord = (text, at) => inWord(text, at) && (at === 0 || !inWord(text, at - 1));

// How well a folded query matches a folded text: 0 for no match, and the higher the better. The tiers, best first:
// the text starts with the query; the query is whole at the start of a word; every letter of the query starts a word
// (an acronym); the query is whole inside a word; its letters are scattered. Within a tier an earlier and a closer
// match wins.
function score(text, query) {
  const at = text.indexOf(query);
  if (at === 0) return 4000 - Math.min(text.length, 999);
  if (at > 0) return (inWord(text, at - 1) ? 2000 : 3000) - Math.min(at, 999);
  // The latest place each letter can take so that the letters after it still fit.
  const latest = new Array(query.length);
  for (let k = query.length - 1, i = text.length - 1; k >= 0; k--, i--) {
    while (i >= 0 && text[i] !== query[k]) i--;
    if (i < 0) return 0;
    latest[k] = i;
  }
  // Each letter takes the first start of a word that leaves room for the rest, or else its first place.
  let from = 0;
  let starts = 0;
  let letters = 0;
  let gaps = 0;
  for (let k = 0; k < query.length; k++) {
    let found = -1;
    for (let i = from; i <= latest[k]; i++) {
      if (text[i] === query[k] && startsWord(text, i)) {
        found = i;
        break;
      }
    }
    if (found < 0) found = text.indexOf(query[k], from);
    if (inWord(query, k)) {
      letters++;
      if (startsWord(text, found)) starts++;
    }
    if (k > 0) gaps += found - from;
    from = found + 1;
  }
  if (letters > 1 && starts === letters) return 2500 - Math.min(gaps, 499);
  return 1000 + Math.min(starts * 40, 400) - Math.min(gaps, 499);
}

// The best match of a command: its title, or one of its keywords, where a tie goes to the title.
function commandScore(command, query) {
  let best = score(fold(command.title), query);
  for (const keyword of command.keywords || []) best = Math.max(best, score(fold(keyword), query) - 1);
  return best;
}

// The commands that match the query, best first; equal matches keep their order. Without a query every command
// stays, with the recently run ones first (in the order of recentIds).
export function rankCommands(commands, query, recentIds = []) {
  const wanted = fold(String(query || '').trim());
  if (!wanted) {
    const recent = new Map(recentIds.map((id, index) => [id, index]));
    const first = commands.filter((item) => recent.has(item.id)).sort((a, b) => recent.get(a.id) - recent.get(b.id));
    return first.length ? [...first, ...commands.filter((item) => !recent.has(item.id))] : commands;
  }
  const scored = [];
  for (let index = 0; index < commands.length; index++) {
    const value = commandScore(commands[index], wanted);
    if (value > 0) scored.push({ value, index });
  }
  scored.sort((a, b) => b.value - a.value || a.index - b.index);
  return scored.map(({ index }) => commands[index]);
}

// Commands under their sections: a section comes where its first command is, and keeps its commands in order.
export function groupCommands(commands) {
  const sections = new Map();
  for (const item of commands) {
    if (!sections.has(item.section)) sections.set(item.section, []);
    sections.get(item.section).push(item);
  }
  return [...sections].map(([section, items]) => ({ section, items }));
}

// The section of the recently run commands in an empty menu.
export const RECENT_SECTION = t('Recent');

// What the menu shows for a query: the best MAX_ROWS commands under their sections. An empty menu starts with the
// lead commands (the task the menu acts on), then the recently run commands, newest first, under RECENT_SECTION;
// each shows there only, and the other sections keep their order. A recent ID without a command here (or of a lead
// command) is skipped and does not count toward RECENT_COMMANDS. With a query the lead commands rank with the rest.
export function menuSections(commands, query, recentIds = []) {
  if (String(query || '').trim()) return groupCommands(rankCommands(commands, query).slice(0, MAX_ROWS));
  const lead = commands.filter((item) => item.lead).slice(0, MAX_ROWS);
  const others = commands.filter((item) => !item.lead);
  const known = new Set(others.map((item) => item.id));
  const recent = new Set(recentIds.filter((id) => known.has(id)).slice(0, RECENT_COMMANDS));
  const rows = rankCommands(others, '', [...recent]).slice(0, MAX_ROWS - lead.length);
  const first = rows.findIndex((item) => !recent.has(item.id));
  const count = first < 0 ? rows.length : first;
  return [
    ...groupCommands(lead),
    ...(count ? [{ section: RECENT_SECTION, items: rows.slice(0, count) }] : []),
    ...groupCommands(rows.slice(count)),
  ];
}

// The place of the chosen row: the row of the command chosen before, or the first row that can be run when that
// command is no longer there (the list changed under it) or cannot be run, or -1 when no row can. The menu keeps the
// command, not the place, so Enter runs what is highlighted even when the rows above it change.
export function activeIndex(rows, activeId) {
  const at = rows.findIndex((item) => item.id === activeId && !item.disabled);
  return at >= 0 ? at : rows.findIndex((item) => !item.disabled);
}

// The levels of the menu, the first one at the bottom: a command with items that is chosen opens a level of its own
// on top. A level is {id, crumbs, title, query, activeId, selected}: the ID of the command whose items it lists (null
// on the first level), the breadcrumb before the field, that command's title, what is typed in the field, the chosen
// command, and whether the field shows its query selected (on a level the menu came back to, until something is
// typed). The menu starts at MENU_START.
export const MENU_START = Object.freeze([
  Object.freeze({ id: null, crumbs: [], title: '', query: '', activeId: null, selected: false }),
]);

// The levels after an action of the menu: type (the field's new query: the choice goes back to the first row),
// choose (the command id), open (the command whose items become the new level; it stays chosen on its own level, and
// what was typed there stays) and back (the level below as it was, with its query selected, so that the next letter
// replaces it instead of joining it; the first level stays).
export function menuLevels(levels, action) {
  const top = levels.at(-1);
  const below = levels.slice(0, -1);
  switch (action.type) {
    case 'type':
      return [...below, { ...top, query: action.query, activeId: null, selected: false }];
    case 'choose':
      return [...below, { ...top, activeId: action.id }];
    case 'open': {
      const { command } = action;
      const crumbs = command.crumbs?.length ? [...command.crumbs] : [command.title];
      const level = { id: command.id, crumbs, title: command.title, query: '', activeId: null, selected: false };
      return [...below, { ...top, activeId: command.id }, level];
    }
    case 'back':
      return levels.length > 1 ? [...below.slice(0, -1), { ...below.at(-1), selected: true }] : levels;
    default:
      return levels;
  }
}

// The commands of the level on top: build(query) on the first level, and on a level above it the items of its
// command, found again in a fresh build of the level below, so a change that arrives while the menu is open (the
// task moved meanwhile) shows at once and a choice acts on the newest version. [] when that command is gone or has
// no items.
export function levelCommands(levels, build) {
  let commands = build(levels[0].query);
  for (const level of levels.slice(1)) {
    const command = commands.find((item) => item.id === level.id);
    commands = typeof command?.items === 'function' ? command.items() : [];
  }
  return commands;
}

// Whether a key press goes back a level instead of editing the field: Backspace alone, in the empty field of a level
// above the first. A repeat never does, so a held Backspace that deletes the text of a level stops at its empty field
// and never goes back with the same press.
export function goesBack(levels, press) {
  if (press.key !== 'Backspace' || press.repeat || press.isComposing) return false;
  if (press.ctrlKey || press.metaKey || press.altKey) return false;
  return levels.length > 1 && levels.at(-1).query === '';
}

// What a Backspace event in the field of the menu does, given whether a Backspace that went back is still held down
// (held): 'back' goes back a level (goesBack), 'hold' does nothing at all, and null leaves the press to the field,
// which deletes as usual. press is {type ('keydown' or 'keyup'), key, repeat, isComposing, ctrlKey, metaKey, altKey}.
// A Backspace that went back holds until it is released: its repeats would land on the level below and eat the query
// that came back with it, so a held key goes back one level and no further. A press that is not a repeat starts
// afresh, so a release that went elsewhere holds nothing. The answer is {step, held}, held for the next event.
export function backspaceStep(levels, press, held = false) {
  if (press.key !== 'Backspace') return { step: null, held };
  if (press.type === 'keyup') return { step: null, held: false };
  if (press.repeat) return { step: held ? 'hold' : null, held };
  const back = goesBack(levels, press);
  return { step: back ? 'back' : null, held: back };
}

// A command chosen in the menu runs only once the menu has closed. As the menu leaves the page it gives the focus back
// to where it came from (CommandPalette), and React runs that before the effects of the render that closed it, so the
// command finds the focus there: a window it opens gives the focus back to that element in turn, and a change to a
// task reads where the focus is (src/shell/focus.mjs). hold(command) keeps the chosen command; release(open), from the
// shell's effect on its dialogs, runs it once the menu is no longer open, and only once.
export function deferredRun() {
  let held = null;
  return {
    hold(command) {
      held = command;
    },
    release(open) {
      if (open || !held) return;
      const command = held;
      held = null;
      command.run();
    },
  };
}

// The recent commands after one more ran: it comes first, once. Anything that is not an ID (a value from an older
// or broken storage) drops out.
export function rememberCommand(recentIds, id) {
  return [id, ...recentIds.filter((item) => typeof item === 'string' && item !== id)].slice(0, RECENT_KEPT);
}
