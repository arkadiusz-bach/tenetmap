// The difference between the old and the new value of a field, as editors of code show it (TEN-86): the lines of a
// text side by side or in one column, the words changed inside a changed line marked, and the unchanged lines folded
// to a few lines of context. A dictionary shows only its changed keys and a list its changed items. Pure, so it is
// tested without a browser; src/TextDiff.jsx draws it.
import { diffWordsWithSpace } from 'diff';
import { diffLines } from './knowledge/diff.mjs';

// How many unchanged lines stay in view next to a change.
export const CONTEXT = 3;
// A text this long or longer on one line still shows as lines: one line of a list per item, one line of JSON per key.
const INLINE_LIMIT = 200;
// Below this share of unchanged characters (spaces not counted) two paired lines are different lines, not one line
// changed: marking the few common words would only scatter the eye.
const WORDS_SIMILAR = 0.15;
// A pair of lines longer than this together is compared as whole lines, so a huge line cannot stall the page.
const WORDS_LIMIT = 20000;

const isObject = (v) => v !== null && typeof v === 'object' && !Array.isArray(v);
const isEmpty = (v) => v === undefined || v === null || v === '';
const same = (a, b) => JSON.stringify(a ?? null) === JSON.stringify(b ?? null);

/**
 * The text of a value as the diff shows it: a text as it is, a list one item per line, a dictionary one key per line,
 * anything else as JSON. undefined, null and '' give ''.
 */
export function textOf(value) {
  if (isEmpty(value)) return '';
  if (typeof value === 'string') return value;
  if (Array.isArray(value)) return value.map((item) => (typeof item === 'string' ? item : JSON.stringify(item))).join('\n');
  if (isObject(value)) return Object.entries(value).map(([k, v]) => k + ': ' + JSON.stringify(v)).join('\n');
  return JSON.stringify(value);
}

/**
 * The parts of a field to show, each {path, before, after}: one for a text, a number or a list, and for a dictionary
 * one for each key whose value changed, nested dictionaries opened down to the key that changed (path holds the keys
 * from the field, e.g. ['hdr', 's'] in participants). A key that is new has before undefined, a key that is gone after
 * undefined. A field that is a dictionary on one side only shows whole.
 */
export function fieldParts(before, after, path = []) {
  if (isObject(before) && isObject(after)) {
    const parts = [];
    for (const key of [...new Set([...Object.keys(before), ...Object.keys(after)])]) {
      if (!same(before[key], after[key])) parts.push(...fieldParts(before[key], after[key], [...path, key]));
    }
    return parts;
  }
  return [{ path, before, after }];
}

/** The words of two lines, each side as a list of {text, changed}: what only that side has is changed. */
export function wordParts(before, after) {
  if (before.length + after.length > WORDS_LIMIT) return null;
  const parts = diffWordsWithSpace(before, after);
  let common = 0;
  const letters = (text) => text.replace(/\s+/g, '').length;
  for (const p of parts) if (!p.added && !p.removed) common += letters(p.value);
  if (common < WORDS_SIMILAR * Math.max(letters(before), letters(after))) return null;
  const left = [];
  const right = [];
  for (const p of parts) {
    if (!p.added) left.push({ text: p.value, changed: Boolean(p.removed) });
    if (!p.removed) right.push({ text: p.value, changed: Boolean(p.added) });
  }
  return { left: joinParts(left), right: joinParts(right) };
}

// A run of spaces between two changed words belongs to the change, so it reads as one marked phrase, and neighbours
// of the same kind join into one part.
function joinParts(parts) {
  const out = [];
  parts.forEach((p, i) => {
    const changed = p.changed || (!p.text.trim() && parts[i - 1]?.changed && parts[i + 1]?.changed);
    const last = out.at(-1);
    if (last && last.changed === changed) last.text += p.text;
    else out.push({ text: p.text, changed });
  });
  // The spaces at the ends of a marked phrase stay unmarked.
  return out.flatMap((p) => {
    if (!p.changed) return [p];
    const [, head, body, tail] = /^(\s*)([\s\S]*?)(\s*)$/.exec(p.text);
    return [head && { text: head, changed: false }, body && { text: body, changed: true }, tail && { text: tail, changed: false }].filter(Boolean);
  });
}

/**
 * The blocks of the line diff of two texts, in order: {kind: 'same', lines: [{before, after, text}]} for a run of
 * unchanged lines and {kind: 'change', removed: [{n, text}], added: [{n, text}]} for a change, where n is the line's
 * number from 1 in its text.
 */
export function diffBlocks(before, after) {
  const blocks = [];
  for (const op of diffLines(before, after)) {
    let last = blocks.at(-1);
    if (op.kind === 'same') {
      if (last?.kind !== 'same') blocks.push((last = { kind: 'same', lines: [] }));
      last.lines.push({ before: op.before, after: op.after, text: op.text });
      continue;
    }
    if (last?.kind !== 'change') blocks.push((last = { kind: 'change', removed: [], added: [] }));
    if (op.kind === 'removed') last.removed.push({ n: op.before, text: op.text });
    else last.added.push({ n: op.after, text: op.text });
  }
  return blocks;
}

/** How many lines a diff removes and adds. */
export function blockStats(blocks) {
  let removed = 0;
  let added = 0;
  for (const b of blocks) {
    if (b.kind !== 'change') continue;
    removed += b.removed.length;
    added += b.added.length;
  }
  return { removed, added };
}

// The lines of a run of unchanged lines to show, and the folds between them: all of it when it is open or when it
// hides fewer than two lines; else CONTEXT lines next to each change around it.
function sameRows(block, index, count, open, rows) {
  const lines = block.lines;
  const head = index > 0 ? CONTEXT : 0;
  const tail = index < count - 1 ? CONTEXT : 0;
  if (open || lines.length - head - tail < 2) {
    for (const l of lines) rows.push({ kind: 'same', ...l });
    return;
  }
  for (const l of lines.slice(0, head)) rows.push({ kind: 'same', ...l });
  rows.push({ kind: 'fold', block: index, count: lines.length - head - tail });
  for (const l of lines.slice(lines.length - tail)) rows.push({ kind: 'same', ...l });
}

/**
 * The rows of the side-by-side view: {kind: 'same', before, after, text}, {kind: 'change', left, right} where left
 * and right are {n, text, words} or null (the side has no line there; words are the marked parts of a paired line, or
 * null), and {kind: 'fold', block, count} for unchanged lines folded away. Removed and added lines of one change pair
 * up in order, as an editor shows them. open is the set of blocks unfolded; all opens every block.
 */
export function splitRows(blocks, { open = new Set(), all = false } = {}) {
  const rows = [];
  blocks.forEach((block, index) => {
    if (block.kind === 'same') {
      sameRows(block, index, blocks.length, all || open.has(index), rows);
      return;
    }
    const n = Math.max(block.removed.length, block.added.length);
    for (let k = 0; k < n; k++) {
      const a = block.removed[k];
      const b = block.added[k];
      const words = a && b ? wordParts(a.text, b.text) : null;
      rows.push({
        kind: 'change',
        left: a ? { n: a.n, text: a.text, words: words?.left || null } : null,
        right: b ? { n: b.n, text: b.text, words: words?.right || null } : null,
      });
    }
  });
  return rows;
}

/**
 * The rows of the view in one column: {kind: 'same', before, after, text}, {kind: 'removed' | 'added', n, text,
 * words} and the folds, with the removed lines of a change before its added ones, each marked against its pair.
 */
export function unifiedRows(blocks, options = {}) {
  const rows = [];
  for (const row of splitRows(blocks, options)) {
    if (row.kind !== 'change') {
      rows.push(row);
      continue;
    }
    // The removed lines of one change come first, then its added ones: gather the rows of the change.
    const last = rows.at(-1);
    const group = last?.change ? last.change : { removed: [], added: [] };
    if (!last?.change) rows.push({ kind: 'group', change: group });
    if (row.left) group.removed.push({ kind: 'removed', ...row.left });
    if (row.right) group.added.push({ kind: 'added', ...row.right });
  }
  return rows.flatMap((row) => (row.kind === 'group' ? [...row.change.removed, ...row.change.added] : [row]));
}

/** Whether two values are short enough to show on one line each, without line numbers and folds. */
export function isInline(before, after) {
  const a = textOf(before);
  const b = textOf(after);
  return !a.includes('\n') && !b.includes('\n') && a.length + b.length < INLINE_LIMIT;
}

/**
 * What a move shows: the names of the old and the new parent. nameOf gives the name of an element by its ID, or
 * undefined for one it does not know, which then shows by its ID.
 */
export function moveNames(before, after, nameOf = () => undefined) {
  const name = (id) => (isEmpty(id) ? '' : nameOf(id) || String(id));
  return { from: name(before), to: name(after) };
}

/** Whether a field shows as lines (a text of many lines, or a long one) in some part, not inline. */
export function isWideField(before, after) {
  return fieldParts(before, after).some((p) => !isInline(p.before, p.after));
}
