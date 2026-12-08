import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { insertMention, isLinkChord, linkAddress, wrapLink } from '../src/textEdits.mjs';

// Text edits of the plain text fields: Ctrl/Cmd+K in the Markdown source of src/MarkdownEditor.jsx (wrapLink) and a
// mention picked in the comment box of the task window (insertMention). Each takes the text and the selection
// (start, end) and returns the new text and where the selection or the caret goes. isLinkChord is the press that
// asks for a link in both modes of the editor.

// The text between start and end, so a test reads what is selected.
const picked = ({ text, start, end }) => text.slice(start, end);

test('Ctrl/Cmd+K on a selection makes it the text of a link and selects the address to type', () => {
  const done = wrapLink('Read the guide first.', 9, 14);
  assert.equal(done.text, 'Read the [guide](https://) first.');
  assert.equal(picked(done), 'https://');
  // A selection made from its end works the same.
  assert.deepEqual(wrapLink('Read the guide first.', 14, 9), done);
});

test('Ctrl/Cmd+K with nothing selected puts an empty link at the caret, with the caret inside its brackets', () => {
  const done = wrapLink('See ', 4, 4);
  assert.equal(done.text, 'See [](https://)');
  assert.equal(done.start, 5);
  assert.equal(done.end, 5);
  assert.equal(done.text.slice(done.start - 1, done.start + 1), '[]');
  assert.deepEqual(wrapLink('', 0, 0), { text: '[](https://)', start: 1, end: 1 });
});

test('Ctrl/Cmd+K on the text of a link selects its address instead of a link in a link', () => {
  const text = 'Read [the guide](https://example.com/guide) first.';
  const onText = wrapLink(text, 6, 15);
  assert.equal(onText.text, text, 'the text stays');
  assert.equal(picked(onText), 'https://example.com/guide');
  // The caret inside the link's text, or the whole link selected, do the same.
  assert.deepEqual(wrapLink(text, 9, 9), onText);
  assert.deepEqual(wrapLink(text, 5, 43), onText);
  // A link with no address yet selects the empty place for it.
  const empty = wrapLink('A [link]() here', 3, 7);
  assert.equal(empty.text, 'A [link]() here');
  assert.equal(empty.start, 9);
  assert.equal(empty.end, 9);
  // Text next to a link is no link's text, and neither is the place right after it.
  assert.equal(wrapLink(text, 44, 49).text, 'Read [the guide](https://example.com/guide) [first](https://).');
  assert.equal(wrapLink(text, 43, 43).text, 'Read [the guide](https://example.com/guide)[](https://) first.');
});

test('Ctrl/Cmd+K on an image makes the whole image the text of a new link: an image is no link', () => {
  const text = 'See ![the chart](chart.png) below.';
  const onAlt = wrapLink(text, 6, 9);
  assert.equal(onAlt.text, 'See [![the chart](chart.png)](https://) below.', 'a linked image, not a link inside the image');
  assert.equal(picked(onAlt), 'https://');
  // The caret in the image's source, or a selection that takes in only part of the image, does the same: the
  // image's source is never taken for a link's address.
  assert.deepEqual(wrapLink(text, 20, 20), onAlt);
  assert.deepEqual(wrapLink(text, 4, 27), onAlt);
  const around = wrapLink(text, 0, 10);
  assert.equal(around.text, '[See ![the chart](chart.png)](https://) below.');
  assert.equal(picked(around), 'https://');
  // An image that is the text of a link already: that link's address is selected, as on any link.
  const linked = '[![the chart](chart.png)](https://example.com/chart)';
  const onLinked = wrapLink(linked, 5, 5);
  assert.equal(onLinked.text, linked);
  assert.equal(picked(onLinked), 'https://example.com/chart');
});

test('Ctrl/Cmd+K on a selection that reaches into a link, or across two, leaves the text and selects the first link’s address', () => {
  const text = 'Read [the guide](https://example.com/guide) and [the notes](https://example.com/notes) first.';
  const across = wrapLink(text, 10, 55);
  assert.equal(across.text, text, 'no link inside a link, no link cut in two');
  assert.equal(picked(across), 'https://example.com/guide');
  // Part of one link: from the text before it into its text, from its text out past it, and around it.
  assert.deepEqual(wrapLink(text, 0, 9), across);
  assert.deepEqual(wrapLink(text, 9, 46), across);
  assert.deepEqual(wrapLink(text, 2, 46), across);
  // Part of the second link only: its own address.
  const second = wrapLink(text, 46, 52);
  assert.equal(second.text, text);
  assert.equal(picked(second), 'https://example.com/notes');
});

test('Ctrl/Cmd+K asks for a link in both modes of the editor; with Shift or Alt, or once handled, it is no link’s', () => {
  assert.equal(isLinkChord({ key: 'k', ctrlKey: true }), true);
  assert.equal(isLinkChord({ key: 'k', metaKey: true }), true);
  assert.equal(isLinkChord({ key: 'K', ctrlKey: true }), true, 'with Caps Lock on');
  // Ctrl/Cmd+Shift+K opens the code search (src/shell/buildCommands.mjs); Alt makes another chord.
  assert.equal(isLinkChord({ key: 'K', ctrlKey: true, shiftKey: true }), false);
  assert.equal(isLinkChord({ key: 'k', metaKey: true, altKey: true }), false);
  // A press something else has handled already is left alone (src/shell/shortcuts.mjs).
  assert.equal(isLinkChord({ key: 'k', ctrlKey: true, defaultPrevented: true }), false);
  assert.equal(isLinkChord({ key: 'k' }), false);
  assert.equal(isLinkChord({ key: 'j', ctrlKey: true }), false);
});

test('a mention goes in at the caret, apart from the words around it, with the caret after it', () => {
  assert.deepEqual(insertMention('', 0, 0, 'codex'), { text: '@codex ', caret: 7 });
  assert.deepEqual(insertMention('Please check', 12, 12, 'codex'), { text: 'Please check @codex ', caret: 20 });
  // In the middle of the text: after a space, and right after a word.
  assert.deepEqual(insertMention('Ask about it', 4, 4, 'codex'), { text: 'Ask @codex about it', caret: 11 });
  assert.deepEqual(insertMention('Ask about it', 3, 3, 'codex'), { text: 'Ask @codex about it', caret: 11 });
  // A selection gives way to the mention.
  assert.deepEqual(insertMention('Ask someone about it', 4, 11, 'anna'), { text: 'Ask @anna about it', caret: 10 });
  // A line break before the caret counts as a space; one after it stays where it is, on its line.
  assert.deepEqual(insertMention('Done.\n', 6, 6, 'anna'), { text: 'Done.\n@anna ', caret: 12 });
  assert.deepEqual(insertMention('Done.\nNext', 5, 5, 'anna'), { text: 'Done. @anna \nNext', caret: 12 });
});

test('the address of a link: a bare host gets https://, a refused one is no link', () => {
  // A bare host, the natural way to type over the https:// the field starts with, is no relative link in the app.
  assert.equal(linkAddress('example.org/doc'), 'https://example.org/doc');
  assert.equal(linkAddress('  www.example.org  '), 'https://www.example.org');
  assert.equal(linkAddress('localhost:8080/tasks'), 'https://localhost:8080/tasks');
  assert.equal(linkAddress('example.org:8443'), 'https://example.org:8443');
  // The allowed schemes, a place in the app and an anchor stay as they are; an e-mail address becomes mailto:.
  for (const kept of ['https://example.org/a?b=c#d', 'http://example.org', 'HTTPS://EXAMPLE.ORG', 'mailto:anna@example.org',
    '/?project=orders&page=board', '#acceptance']) {
    assert.equal(linkAddress(kept), kept, kept);
  }
  assert.equal(linkAddress('anna@example.org'), 'mailto:anna@example.org');
  // Other schemes, an address that is no address, and the bare start of one are refused.
  for (const refused of ['javascript:alert(1)', ' JavaScript:alert(1)', 'data:text/html,<b>x</b>', 'vbscript:x', 'file:///etc/passwd',
    'ftp://example.org', 'two words', 'https://', 'https://exa mple.org', '', '   ']) {
    assert.equal(linkAddress(refused), null, refused);
  }
});

test('the link form checks the address with nothing selected too, and stays open with a message on a refused one', () => {
  const editor = readFileSync(new URL('../src/MarkdownEditor.jsx', import.meta.url), 'utf8');
  assert.match(editor, /const href = typed \? linkAddress\(typed\) : '';\n\s+if \(href === null\) return false;\n\s+leaveLinkForm\(\);/);
  assert.match(editor, /insertContent\(\{ type: 'text', text: typed, marks: \[\{ type: 'link', attrs: \{ href \} \}\] \}\)/);
  assert.match(editor, /else chain\.setLink\(\{ href \}\)\.run\(\);/);
  assert.match(editor, /if \(onApply\(value\) === false\) \{\n\s+setRefused\(true\);/);
});
