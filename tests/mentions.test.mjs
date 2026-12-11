import test from 'node:test';
import assert from 'node:assert/strict';
import { buildSync } from 'esbuild';
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';
import { completeMention, matchMembers, mentionAt, mentionParts, MENTION_QUERY_MAX } from '../src/mentions.mjs';
import { nextIndex } from '../src/shell/menu.mjs';

// "@" in the comment box of the task window opens the list of the people to mention (src/MentionBox.jsx): the open
// mention at the caret (mentionAt), the members it narrows to (matchMembers), the name put in its place
// (completeMention) and the mentions highlighted in the box and in a saved comment (mentionParts, remarkMentions).

const people = [
  { name: 'Claude Tablica', kind: 'agent' },
  { name: 'Codex MCP', kind: 'agent' },
  { name: 'Arkadiusz', kind: 'human' },
  { name: 'Łucja', kind: 'human' },
];
const names = people.map((p) => p.name);
const names_of = (list) => list.map((m) => m.name);

// The text up to the caret, written as "text|rest" with | for the caret.
function at(written) {
  const caret = written.indexOf('|');
  return { text: written.replace('|', ''), caret };
}

test('"@" opens the list with every member and each letter narrows it', () => {
  const { text, caret } = at('Look at this @|');
  assert.deepEqual(mentionAt(text, caret, names), { start: 13, end: 14, query: '' });
  assert.deepEqual(names_of(matchMembers(people, '')), names);
  assert.deepEqual(names_of(matchMembers(people, 'C')), ['Claude Tablica', 'Codex MCP']);
  assert.deepEqual(names_of(matchMembers(people, 'Co')), ['Codex MCP']);
  // "@Cod" leaves only Codex, in any case.
  const typed = at('Look at this @Cod|');
  const open = mentionAt(typed.text, typed.caret, names);
  assert.equal(open.query, 'Cod');
  assert.deepEqual(names_of(matchMembers(people, open.query)), ['Codex MCP']);
  assert.deepEqual(names_of(matchMembers(people, 'cOD')), ['Codex MCP']);
});

test('a later word of a name matches after the names that start with the query; diacritics do not matter', () => {
  assert.deepEqual(names_of(matchMembers(people, 'tab')), ['Claude Tablica']);
  assert.deepEqual(names_of(matchMembers(people, 'm')), ['Codex MCP']);
  assert.deepEqual(names_of(matchMembers(people, 'luc')), ['Łucja']);
  assert.deepEqual(names_of(matchMembers(people, 'xyz')), []);
  // Inside a word is not a match.
  assert.deepEqual(names_of(matchMembers(people, 'odex')), []);
});

test('a query with a space stays open while a name starts with it', () => {
  const going = at('@Codex M|');
  assert.equal(mentionAt(going.text, going.caret, names).query, 'Codex M');
  const off = at('@Codex says|');
  assert.equal(mentionAt(off.text, off.caret, names), null);
  // A name just put in with its space ends the mention, though a longer name starts with it.
  assert.equal(mentionAt('@Codex ', 7, ['Codex', 'Codex MCP']), null);
  assert.equal(mentionAt('@Codex M', 8, ['Codex', 'Codex MCP']).query, 'Codex M');
});

test('no list for an e-mail address, another line, a space after "@" or a long query', () => {
  const mail = at('write to ola@Cod|');
  assert.equal(mentionAt(mail.text, mail.caret, names), null);
  assert.equal(mentionAt('@Cod\nmore', 9, names), null);
  assert.equal(mentionAt('@ Codex', 7, names), null);
  assert.equal(mentionAt('@' + 'x'.repeat(MENTION_QUERY_MAX + 1), MENTION_QUERY_MAX + 2, names), null);
  assert.equal(mentionAt('', 0, names), null);
  // After punctuation or at the start of a line the @ opens it.
  assert.equal(mentionAt('(@Co', 4, names).query, 'Co');
  assert.equal(mentionAt('first\n@Co', 9, names).query, 'Co');
  // The caret before the @ is not in a mention.
  assert.equal(mentionAt('hi @Codex', 3, names), null);
});

test('arrows move through the list and Enter puts the full name in place of the typed mention', () => {
  const typed = at('Please check @c| tomorrow');
  const open = mentionAt(typed.text, typed.caret, names);
  const shown = matchMembers(people, open.query);
  assert.deepEqual(names_of(shown), ['Claude Tablica', 'Codex MCP']);
  // The list starts on the first match; ArrowDown goes to the next and wraps, ArrowUp goes back.
  let active = 0;
  active = nextIndex(shown, active, 'ArrowDown');
  assert.equal(shown[active].name, 'Codex MCP');
  assert.equal(nextIndex(shown, active, 'ArrowDown'), 0);
  assert.equal(nextIndex(shown, 0, 'ArrowUp'), 1);
  const done = completeMention(typed.text, open.start, open.end, shown[active].name);
  assert.equal(done.text, 'Please check @Codex MCP tomorrow');
  assert.equal(done.text.slice(0, done.caret), 'Please check @Codex MCP ');
  // The caret after the name is out of the mention, so the list closes.
  assert.equal(mentionAt(done.text, done.caret, names), null);
});

test('the picked name gets a space after it unless one is there', () => {
  assert.deepEqual(completeMention('@Ar', 0, 3, 'Arkadiusz'), { text: '@Arkadiusz ', caret: 11 });
  assert.deepEqual(completeMention('@Ar\nnext', 0, 3, 'Arkadiusz'), { text: '@Arkadiusz\nnext', caret: 11 });
});

test('mentions of members are cut out of the text as the server finds them', () => {
  assert.deepEqual(mentionParts('Hi @codex mcp, see @Arkadiusz.', names), [
    'Hi ',
    { name: 'Codex MCP', text: '@codex mcp' },
    ', see ',
    { name: 'Arkadiusz', text: '@Arkadiusz' },
    '.',
  ]);
  // Not in an address, not a longer word, and the longest name wins.
  assert.deepEqual(mentionParts('ola@Arkadiusz and @Arkadiuszek', names), ['ola@Arkadiusz and @Arkadiuszek']);
  assert.deepEqual(mentionParts('@Codex MCP', ['Codex', 'Codex MCP']), [{ name: 'Codex MCP', text: '@Codex MCP' }]);
  assert.deepEqual(mentionParts('@Codex', ['Codex', 'Codex MCP']), [{ name: 'Codex', text: '@Codex' }]);
  assert.deepEqual(mentionParts('no mention', names), ['no mention']);
  assert.deepEqual(mentionParts('', names), []);
});

// The saved comment: Markdown with the comment's mentions highlighted, never inside code or a link.
const dir = mkdtempSync(join(resolve('node_modules'), '.tenetmap-mention-'));
const entry = join(dir, 'entry.jsx');
writeFileSync(entry, `
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import Markdown from ${JSON.stringify(resolve('src/Markdown.jsx'))};
export const render = (text, mentions) => renderToStaticMarkup(<Markdown mentions={mentions}>{text}</Markdown>);
`);
const out = join(dir, 'entry.mjs');
buildSync({
  entryPoints: [entry], bundle: true, format: 'esm', platform: 'node', outfile: out, logLevel: 'silent',
  loader: { '.css': 'empty' }, packages: 'external', jsx: 'automatic',
});
const { render } = await import(pathToFileURL(out).href);
rmSync(dir, { recursive: true, force: true });

test('a saved comment highlights its mentions', () => {
  const html = render('**Done**, @Codex MCP please review.', ['Codex MCP']);
  assert.match(html, /<strong>Done<\/strong>, <span class="md-mention">@Codex MCP<\/span> please review\./);
  // Code and links stay as they are; a comment without mentions renders as before.
  const kept = render('`@Codex MCP` and [@Codex MCP](https://example.com)', ['Codex MCP']);
  assert.doesNotMatch(kept, /md-mention/);
  assert.equal(render('Hi @Codex MCP', []), render('Hi @Codex MCP'));
  assert.doesNotMatch(render('Hi @Codex MCP'), /md-mention/);
});
