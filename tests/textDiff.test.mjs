import test from 'node:test';
import assert from 'node:assert/strict';
import { blockStats, diffBlocks, fieldParts, isInline, isWideField, moveNames, splitRows, textOf, unifiedRows, wordParts } from '../src/textDiff.mjs';

const lines = (count, label = 'line') => Array.from({ length: count }, (_, i) => `${label} ${i + 1} of the description`);

// A long description whose only change is one sentence far past the first 160 characters, as in the draft of z-token.
const longBefore = [...lines(27), 'With a login the server does not yet enforce this rule for API keys.', ...lines(5, 'tail')].join('\n');
const longAfter = [...lines(27), 'With a login the server answers 403 when an agent sends a decision.', ...lines(5, 'tail')].join('\n');

test('a change at the end of a long text shows that line side by side, with its words marked and the rest folded', () => {
  const blocks = diffBlocks(longBefore, longAfter);
  assert.deepEqual(blockStats(blocks), { removed: 1, added: 1 });
  const rows = splitRows(blocks);
  const changes = rows.filter((r) => r.kind === 'change');
  assert.equal(changes.length, 1);
  assert.equal(changes[0].left.n, 28);
  assert.equal(changes[0].right.n, 28);
  assert.ok(changes[0].left.words.some((w) => w.changed && w.text.includes('does')));
  assert.ok(changes[0].right.words.some((w) => w.changed && w.text.includes('403')));
  assert.ok(changes[0].left.words.some((w) => !w.changed && w.text.includes('With a login the server')));
  // 27 lines above: 24 fold, 3 stay as context; 5 below: fewer than 2 would fold after 3 of context, so 2 fold.
  assert.deepEqual(rows.filter((r) => r.kind === 'fold').map((r) => r.count), [24, 2]);
  assert.equal(rows.filter((r) => r.kind === 'same').length, 6);
});

test('full text unfolds every unchanged line, so the whole old and new text is in view', () => {
  const rows = splitRows(diffBlocks(longBefore, longAfter), { all: true });
  assert.equal(rows.filter((r) => r.kind === 'fold').length, 0);
  const left = rows.map((r) => (r.kind === 'same' ? r.text : r.left?.text)).filter((x) => x != null);
  const right = rows.map((r) => (r.kind === 'same' ? r.text : r.right?.text)).filter((x) => x != null);
  assert.equal(left.join('\n'), longBefore);
  assert.equal(right.join('\n'), longAfter);
});

test('an opened fold shows its lines and leaves the others folded', () => {
  const blocks = diffBlocks(longBefore, longAfter);
  const first = splitRows(blocks).find((r) => r.kind === 'fold');
  const rows = splitRows(blocks, { open: new Set([first.block]) });
  assert.deepEqual(rows.filter((r) => r.kind === 'fold').map((r) => r.count), [2]);
});

test('one column lists the removed lines of a change before its added ones', () => {
  const before = 'a\nold one\nold two\nz';
  const after = 'a\nnew one\nz\n';
  const rows = unifiedRows(diffBlocks(before, after));
  assert.deepEqual(rows.map((r) => r.kind + ':' + (r.text ?? '')), ['same:a', 'removed:old one', 'removed:old two', 'added:new one', 'same:z']);
  // The first removed line pairs with the added one, so both mark the changed word.
  assert.ok(rows[1].words.some((w) => w.changed && w.text === 'old'));
  assert.equal(rows[2].words, null);
});

test('side by side pairs removed and added lines in order and leaves the shorter side empty', () => {
  const rows = splitRows(diffBlocks('a\nb\nc', 'a\nB\nc\nd'));
  const changes = rows.filter((r) => r.kind === 'change');
  assert.deepEqual(changes.map((r) => [r.left?.text ?? null, r.right?.text ?? null]), [['b', 'B'], [null, 'd']]);
});

test('lines with little in common are not marked word by word', () => {
  assert.equal(wordParts('The token names the author.', 'Completely different text here'), null);
  assert.ok(wordParts('The token names the author.', 'The token names the agent.'));
});

test('a dictionary shows only the keys that changed, down to the nested key', () => {
  const before = { owner: { n: 'Owner', s: 'a person' }, hdr: { n: 'Headers', s: 'short program' }, web: { n: 'App' } };
  const after = { owner: { n: 'Owner', s: 'a person' }, hdr: { n: 'Headers', s: 'program that prints a header' }, api: { n: 'API' } };
  assert.deepEqual(fieldParts(before, after), [
    { path: ['hdr', 's'], before: 'short program', after: 'program that prints a header' },
    { path: ['web'], before: { n: 'App' }, after: undefined },
    { path: ['api'], before: undefined, after: { n: 'API' } },
  ]);
  assert.deepEqual(fieldParts('old text', 'new text'), [{ path: [], before: 'old text', after: 'new text' }]);
});

test('a list shows one item per line, so only its changed items differ', () => {
  const before = [['agent', 'hdr', 'SessionStart'], ['hdr', 'api', 'GET rules']];
  const after = [['agent', 'hdr', 'SessionStart'], ['hdr', 'api', 'GET rules and revision'], ['api', 'db', 'save']];
  const rows = splitRows(diffBlocks(textOf(before), textOf(after)));
  const changes = rows.filter((r) => r.kind === 'change');
  assert.equal(changes.length, 2);
  assert.equal(changes[0].left.text, '["hdr","api","GET rules"]');
  assert.equal(changes[1].left, null);
  assert.equal(textOf({ a: 1, b: 'x' }), 'a: 1\nb: "x"');
  assert.equal(textOf(null), '');
  assert.equal(textOf(5), '5');
});

test('short values show inline, long or many-line ones as lines', () => {
  assert.ok(isInline('plan', 'kod'));
  assert.ok(isInline(null, 'internal/hooks/hooks.go:SessionStart'));
  assert.ok(!isInline('a\nb', 'a'));
  assert.ok(!isInline('x'.repeat(150), 'y'.repeat(150)));
});

test('a move names the old and the new parent', () => {
  const names = { 'p-a': 'Process A' };
  assert.deepEqual(moveNames('p-a', 'p-b', (id) => names[id]), { from: 'Process A', to: 'p-b' });
  assert.deepEqual(moveNames(null, 'p-a', (id) => names[id]), { from: '', to: 'Process A' });
});

test('an unchanged text gives no change', () => {
  assert.deepEqual(blockStats(diffBlocks(longBefore, longBefore)), { removed: 0, added: 0 });
  assert.deepEqual(blockStats(diffBlocks('', 'one\ntwo')), { removed: 0, added: 2 });
});

test('spaces between changed words join them into one marked phrase', () => {
  const w = wordParts('The server does not yet enforce the rule for keys.', 'The server answers 403 when an agent sends the rule for keys.');
  assert.deepEqual(w.left.filter((p) => p.changed).map((p) => p.text), ['does not yet enforce']);
  assert.deepEqual(w.right.filter((p) => p.changed).map((p) => p.text), ['answers 403 when an agent sends']);
});

test('a field is wide when some part of it shows as lines', () => {
  assert.ok(isWideField('one\ntwo', 'one\nthree'));
  assert.ok(!isWideField('plan', 'kod'));
  assert.ok(!isWideField({ a: { s: 'x' } }, { a: { s: 'y' } }));
  assert.ok(isWideField({ a: ['x', 'y'] }, { a: ['x'] }));
});
