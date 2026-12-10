import test from 'node:test';
import assert from 'node:assert/strict';
import { diffLines, diffStats, foldDiff, splitLines } from '../src/knowledge/diff.mjs';
import { assertWithinReference } from './timing.mjs';

// The lines of a diff as short strings: '  same', '- removed', '+ added', with their line numbers.
const shown = (ops) => ops.map((op) => `${op.before ?? '.'}:${op.after ?? '.'} ${{ same: ' ', removed: '-', added: '+' }[op.kind]} ${op.text}`);
const sideOf = (ops, side) => ops.filter((op) => op.kind === 'same' || op.kind === (side === 'before' ? 'removed' : 'added')).map((op) => op.text);
const lines = (count, label = 'line') => Array.from({ length: count }, (_, index) => `${label} ${index + 1} of the page`);

// A small seeded generator, so a failing case can be read again.
function random(seed) {
  let state = seed >>> 0;
  return () => {
    state = (state + 0x6d2b79f5) >>> 0;
    let value = state;
    value = Math.imul(value ^ (value >>> 15), value | 1);
    value ^= value + Math.imul(value ^ (value >>> 7), value | 61);
    return ((value ^ (value >>> 14)) >>> 0) / 4294967296;
  };
}

// The length of a longest common subsequence by the plain table, to hold the diff to.
function lcsLength(a, b) {
  const row = new Array(b.length + 1).fill(0);
  for (let i = 1; i <= a.length; i++) {
    let diagonal = 0;
    for (let j = 1; j <= b.length; j++) {
      const above = row[j];
      row[j] = a[i - 1] === b[j - 1] ? diagonal + 1 : Math.max(row[j], row[j - 1]);
      diagonal = above;
    }
  }
  return row[b.length];
}

function timed(run) {
  const start = performance.now();
  const result = run();
  return [result, performance.now() - start];
}

test('the lines of a text: split at line ends of either kind, without the empty one after a final line end', () => {
  assert.deepEqual(splitLines(''), []);
  assert.deepEqual(splitLines(undefined), []);
  assert.deepEqual(splitLines('one'), ['one']);
  assert.deepEqual(splitLines('one\ntwo\n'), ['one', 'two']);
  assert.deepEqual(splitLines('one\r\ntwo\r\n\r\n'), ['one', 'two', '']);
  assert.deepEqual(splitLines('\n'), ['']);
});

test('identical texts have no change: every line is the same, numbered on both sides', () => {
  const ops = diffLines('a\nb\nc', 'a\nb\nc\n');
  assert.deepEqual(shown(ops), ['1:1   a', '2:2   b', '3:3   c']);
  assert.deepEqual(diffStats(ops), { added: 0, removed: 0 });
  assert.deepEqual(shown(diffLines('a\r\nb', 'a\nb')), ['1:1   a', '2:2   b'], 'line ends of Windows are the same lines');
});

test('empty texts: nothing, all added or all removed', () => {
  assert.deepEqual(diffLines('', ''), []);
  assert.deepEqual(shown(diffLines('', 'a\nb')), ['.:1 + a', '.:2 + b']);
  assert.deepEqual(shown(diffLines('a\nb', '')), ['1:. - a', '2:. - b']);
  assert.deepEqual(diffStats(diffLines('a\nb', '')), { added: 0, removed: 2 });
});

test('added and removed lines keep the numbers of their side', () => {
  assert.deepEqual(shown(diffLines('a\nb\nc', 'a\nb\nx\nc')), ['1:1   a', '2:2   b', '.:3 + x', '3:4   c']);
  assert.deepEqual(shown(diffLines('a\nb\nc\nd', 'a\nd')), ['1:1   a', '2:. - b', '3:. - c', '4:2   d']);
  assert.deepEqual(shown(diffLines('a', 'x\na\ny')), ['.:1 + x', '1:2   a', '.:3 + y']);
});

test('a changed line is the old line removed, then the new one added in its place', () => {
  assert.deepEqual(shown(diffLines('a\nb\nc', 'a\nB\nc')), ['1:1   a', '2:. - b', '.:2 + B', '3:3   c']);
  // Several changed lines together: the removed ones first, then the added ones, as a reader expects.
  assert.deepEqual(shown(diffLines('a\nb\nc\nd', 'a\nB\nC\nd')), ['1:1   a', '2:. - b', '3:. - c', '.:2 + B', '.:3 + C', '4:4   d']);
  assert.deepEqual(diffStats(diffLines('a\nb\nc\nd', 'a\nB\nC\nd')), { added: 2, removed: 2 });
});

test('the diff of random texts gives back both texts and keeps as many lines as a longest common subsequence', () => {
  const next = random(7);
  const words = ['a', 'b', 'c', '', '- item', 'a'];
  for (let round = 0; round < 400; round++) {
    const make = () => Array.from({ length: Math.floor(next() * 14) }, () => words[Math.floor(next() * words.length)]);
    const before = make();
    const after = make();
    const ops = diffLines(before.join('\n'), after.join('\n'));
    assert.deepEqual(sideOf(ops, 'before'), splitLines(before.join('\n')), `before of round ${round}`);
    assert.deepEqual(sideOf(ops, 'after'), splitLines(after.join('\n')), `after of round ${round}`);
    const same = ops.filter((op) => op.kind === 'same').length;
    assert.equal(same, lcsLength(splitLines(before.join('\n')), splitLines(after.join('\n'))), `round ${round}`);
    // Within one change the removed lines come before the added ones.
    for (let index = 1; index < ops.length; index++) {
      assert.ok(!(ops[index - 1].kind === 'added' && ops[index].kind === 'removed'), `order in round ${round}`);
    }
  }
});

// Each case takes 1–20 ms, measured against the reference work at the same moment (tests/timing.mjs), so a busy
// machine does not fail it. The budgets are about 1.6 times the ratios measured on a quiet machine (in brackets), below
// twice them, so a diff made twice as slow, or one that grows with the square of the lines, fails. The reverse order
// varies the most from run to run and has the widest margin; the two cases before it catch a diff twice as slow.
const DIFF_BUDGET = {
  'a line changed every 40 lines': 6, // 3.6–3.8
  'lines added and removed throughout': 6, // 3.8
  'everything rewritten': 1, // 0.35
  'the same lines in reverse order': 8.5, // 3.9–5.4
  'repeated lines': 12, // 6.8–7.8
};

test('2,000-line texts are compared about as fast as the reference work, whatever changed', () => {
  const base = lines(2000);
  const cases = {
    'a line changed every 40 lines': base.map((line, index) => (index % 40 === 7 ? line + ' changed' : line)),
    'lines added and removed throughout': base.flatMap((line, index) => (index % 50 === 3 ? [] : index % 50 === 9 ? [line, 'new ' + line] : [line])),
    'everything rewritten': lines(2000, 'other'),
    'the same lines in reverse order': [...base].reverse(),
  };
  const baseText = base.join('\n');
  for (const [name, after] of Object.entries(cases)) {
    const afterText = after.join('\n');
    const { result: ops } = assertWithinReference(assert, () => diffLines(baseText, afterText), DIFF_BUDGET[name], name);
    assert.deepEqual(sideOf(ops, 'before'), base, name);
    assert.deepEqual(sideOf(ops, 'after'), after, name);
  }
  // Lines that repeat a lot, as blank lines and list markers do, are the hard case of the table.
  const next = random(11);
  const pick = () => ['', '- item', '## Heading', 'text', '```'][Math.floor(next() * 5)];
  const before = Array.from({ length: 2000 }, pick);
  const after = Array.from({ length: 2000 }, pick);
  const [beforeText, afterText] = [before.join('\n'), after.join('\n')];
  const { result: ops } = assertWithinReference(assert, () => diffLines(beforeText, afterText), DIFF_BUDGET['repeated lines'], 'repeated lines');
  assert.equal(ops.filter((op) => op.kind === 'same').length, lcsLength(before, after), 'still a longest common subsequence');
});

test('a 500 KiB page with changes throughout is compared quickly, and the change stays small', () => {
  const base = lines(12000, 'the line of a longer page');
  const size = base.join('\n').length;
  assert.ok(size > 450 * 1024 && size <= 512 * 1024, `${size} bytes`);
  const after = base.flatMap((line, index) => (index % 500 === 11 ? [line + ' changed'] : index % 700 === 5 ? [] : [line]));
  const [ops, elapsed] = timed(() => diffLines(base.join('\n'), after.join('\n')));
  assert.ok(elapsed < 1000, `${elapsed.toFixed(1)} ms`);
  assert.deepEqual(sideOf(ops, 'before'), base);
  assert.deepEqual(sideOf(ops, 'after'), after);
  // Every 500th line changed (24), every 700th removed (18): no more than that shows as changed.
  assert.deepEqual(diffStats(ops), { added: 24, removed: 42 });
});

test('a huge page of lines that all repeat still gives back both texts in time', () => {
  const next = random(3);
  const before = Array.from({ length: 15000 }, () => (next() < 0.5 ? 'x' : 'y'));
  const after = Array.from({ length: 15000 }, () => (next() < 0.5 ? 'x' : 'y'));
  const [ops, elapsed] = timed(() => diffLines(before.join('\n'), after.join('\n')));
  assert.ok(elapsed < 1000, `${elapsed.toFixed(1)} ms`);
  assert.deepEqual(sideOf(ops, 'before'), before);
  assert.deepEqual(sideOf(ops, 'after'), after);
});

test('long runs of unchanged lines fold to three lines of context around each change', () => {
  const before = lines(20).join('\n');
  const after = before.replace('line 10 of the page', 'line ten of the page');
  const ops = diffLines(before, after);
  const rows = foldDiff(ops);
  const brief = (row) => (row.kind === 'fold' ? `fold ${row.start}-${row.end} (${row.count})` : `${row.kind} ${row.before ?? row.after}`);
  assert.deepEqual(rows.map(brief), [
    'fold 0-6 (6)', 'same 7', 'same 8', 'same 9', 'removed 10', 'added 10', 'same 11', 'same 12', 'same 13', 'fold 14-21 (7)',
  ]);
  // An opened fold shows its lines.
  assert.deepEqual(foldDiff(ops, { open: new Set([0]) }).map(brief).slice(0, 7), ['same 1', 'same 2', 'same 3', 'same 4', 'same 5', 'same 6', 'same 7']);
  assert.equal(foldDiff(ops, { open: new Set([0, 14]) }).length, ops.length);
  // Less context on request.
  assert.deepEqual(foldDiff(ops, { context: 1 }).map(brief), ['fold 0-8 (8)', 'same 9', 'removed 10', 'added 10', 'same 11', 'fold 12-21 (9)']);
});

test('a fold hides two lines at least, between changes as well', () => {
  const base = lines(30);
  const changed = (indexes) => base.map((line, index) => (indexes.includes(index) ? 'new ' + line : line)).join('\n');
  // Five lines before the first change: two folded, three shown. Eight between two changes: three, two folded, three.
  const eight = foldDiff(diffLines(base.join('\n'), changed([5, 14])));
  assert.deepEqual(eight.filter((row) => row.kind === 'fold').map((row) => row.count), [2, 2, 12]);
  // Seven: folding one line saves nothing, so all seven show. Four at the start: the same.
  const seven = foldDiff(diffLines(base.join('\n'), changed([5, 13])));
  assert.deepEqual(seven.filter((row) => row.kind === 'fold').map((row) => row.count), [2, 13]);
  assert.equal(seven.filter((row) => row.kind === 'same').length, 3 + 7 + 3);
  const four = foldDiff(diffLines(base.join('\n'), changed([4])));
  assert.deepEqual(four.filter((row) => row.kind === 'fold').map((row) => row.count), [22]);
  assert.equal(four.filter((row) => row.kind === 'same').length, 4 + 3);
});

test('a long run of added or removed lines shows its first lines and one row for the rest, which opens it', () => {
  const brief = (row) => (row.kind === 'more' ? `more ${row.start}-${row.end} (${row.count})` : row.kind);
  const count = (rows) => Object.entries(Object.groupBy(rows, brief)).map(([kind, items]) => `${kind} ×${items.length}`);
  // Version 1 of a long page: every line is new.
  const first = diffLines('', lines(1000).join('\n'));
  assert.deepEqual(count(foldDiff(first, { cap: 300 })), ['added ×300', 'more 300-1000 (700) ×1']);
  assert.equal(foldDiff(first, { cap: 300, open: new Set([300]) }).length, 1000, 'opened, the rest shows');
  // A rewritten part: the removed and the added lines are capped each, the unchanged around them fold as before.
  const before = [...lines(10, 'kept'), ...lines(400, 'old'), ...lines(10, 'end')].join('\n');
  const after = [...lines(10, 'kept'), ...lines(400, 'new'), ...lines(10, 'end')].join('\n');
  const rows = foldDiff(diffLines(before, after), { cap: 300 });
  assert.deepEqual(rows.filter((row) => row.kind === 'more').map(brief), ['more 310-410 (100)', 'more 710-810 (100)']);
  assert.equal(rows.filter((row) => row.kind === 'removed').length, 300);
  assert.equal(rows.filter((row) => row.kind === 'added').length, 300);
  assert.equal(rows[0].kind, 'fold');
  // A run no longer than the cap shows whole, and without a cap nothing is capped.
  assert.equal(foldDiff(diffLines('', lines(300).join('\n')), { cap: 300 }).length, 300);
  assert.equal(foldDiff(first).length, 1000);
});

test('a diff without changes folds whole; an empty diff has no rows', () => {
  const ops = diffLines('a\nb\nc', 'a\nb\nc');
  assert.deepEqual(foldDiff(ops), [{ kind: 'fold', start: 0, end: 3, count: 3 }]);
  assert.deepEqual(foldDiff(diffLines('a', 'a')).map((row) => row.kind), ['same']);
  assert.deepEqual(foldDiff([]), []);
});
