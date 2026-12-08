// Edits of the text in a plain text field, kept apart from the components so they can be tested. Each takes the text
// and the selection (start, end, as selectionStart and selectionEnd give them) and returns the new text with the
// selection or the caret to set. isLinkChord is the key press that asks for wrapLink; linkAddress checks the address
// typed in the editor's link form.

// The address a new link starts with, selected so typing replaces it.
export const LINK_START = 'https://';

// The schemes a link of the editor may have (the protocols of its Link extension, src/MarkdownEditor.jsx).
const LINK_SCHEMES = ['http', 'https', 'mailto'];

// The address a link gets from what the person typed in the link form, or null for one that cannot be a link:
// - a place in the app (/…) or on the page (#…) stays as it is;
// - an address with an allowed scheme (LINK_SCHEMES) stays as it is; any other scheme (javascript:, data:, file:…)
//   is refused;
// - an e-mail address becomes mailto:, and a bare host (example.org/doc, localhost:8080) gets https://, so it is no
//   link relative to the app's own address;
// - what does not read as an address then (spaces, the bare https:// the form starts with) is refused.
export function linkAddress(text) {
  const typed = String(text ?? '').trim();
  if (!typed) return null;
  if (typed.startsWith('/') && !typed.startsWith('//')) return typed;
  if (typed.startsWith('#')) return typed;
  const scheme = /^([a-z][a-z0-9+.-]*):/i.exec(typed);
  // host:port reads as a scheme too: a port is digits up to the end or to the path.
  const hostAndPort = scheme && /^[a-z][a-z0-9+.-]*:\d+(?:[/?#]|$)/i.test(typed);
  let address;
  if (scheme && !hostAndPort) {
    if (!LINK_SCHEMES.includes(scheme[1].toLowerCase())) return null;
    address = typed;
  } else if (/^[^\s@/:]+@[^\s@/:]+\.[^\s@/:]+$/.test(typed)) address = 'mailto:' + typed;
  else address = 'https://' + typed.replace(/^\/\//, '');
  if (/\s/.test(address)) return null;
  try {
    const url = new URL(address);
    if (url.protocol !== 'mailto:' && !url.hostname) return null;
  } catch {
    return null;
  }
  return address;
}

// Ctrl/Cmd+K, the link's chord in both modes of src/MarkdownEditor.jsx. Not with Shift (Ctrl/Cmd+Shift+K opens the
// code search, src/shell/buildCommands.mjs) or Alt, and not a press something else has handled already
// (defaultPrevented, as src/shell/shortcuts.mjs asks of the page's handlers). press is a KeyboardEvent.
export function isLinkChord(press) {
  if (press.defaultPrevented || press.shiftKey || press.altKey || !(press.ctrlKey || press.metaKey)) return false;
  return press.key?.toLowerCase() === 'k';
}

// An image, ![alt](source), or a link, [text](address), whose text may hold images (a linked image) but no other
// bracket. Group 1 is the ! of an image, group 2 the text, group 3 the address.
const IMAGE = String.raw`!\[[^\[\]\n]*\]\([^)\s]*\)`;
const LINK = new RegExp(String.raw`(!?)\[((?:[^\[\]\n]|${IMAGE})*)\]\(([^)\s]*)\)`, 'g');

// Ctrl/Cmd+K in the Markdown source (src/MarkdownEditor.jsx), as in its rich editing area: a link.
// - A selection becomes the text of a link, [selection](https://), with the address selected to type over.
// - With nothing selected an empty link goes in at the caret, [](https://), with the caret inside its brackets.
// - On a link already there the text stays and the link's address is selected, to change it, rather than a link
//   inside a link or a link cut in two. That is the caret inside the link, or a selection that reaches into it: its
//   text, the whole link, part of it with the text around it. A selection that reaches into several links selects
//   the address of the first.
// - An image is no link: a selection or the caret in an image takes in the whole image, which becomes (part of) the
//   text of the new link, [![alt](source)](https://), a linked image.
// The pattern knows less than Markdown does. It does not see a link with a title ([text](address "title")), an
// address in angle brackets ([text](<address>)), parentheses inside an address, brackets inside a link's text, a
// reference link ([text][name]) or an autolink (<https://…>), and it reads a code span or a code block as Markdown.
// Such a link is plain text to it, so Ctrl/Cmd+K there puts a new link inside it.
// Returns { text, start, end }: the new text and the selection to set.
export function wrapLink(text, start, end) {
  let from = Math.min(start, end);
  let to = Math.max(start, end);
  const parts = [...text.matchAll(LINK)].map((match) => ({
    start: match.index,
    end: match.index + match[0].length,
    image: match[1] === '!',
    address: match.index + match[1].length + 1 + match[2].length + 2,
    addressLength: match[3].length,
  }));
  // The caret strictly inside a part (at its edge it is next to it), or a selection that shares text with it.
  const touched = (part) => (from === to ? part.start < from && from < part.end : part.start < to && from < part.end);
  const link = parts.find((part) => !part.image && touched(part));
  if (link) return { text, start: link.address, end: link.address + link.addressLength };
  for (const image of parts.filter((part) => part.image && touched(part))) {
    from = Math.min(from, image.start);
    to = Math.max(to, image.end);
  }
  const selected = text.slice(from, to);
  const next = text.slice(0, from) + '[' + selected + '](' + LINK_START + ')' + text.slice(to);
  if (!selected) return { text: next, start: from + 1, end: from + 1 };
  const addressStart = from + 1 + selected.length + 2;
  return { text: next, start: addressStart, end: addressStart + LINK_START.length };
}

// A mention picked for the comment box of the task window: @name at the caret, in place of the selection, with a
// space between it and a word before or after it. Returns { text, caret }: the caret goes after the mention and the
// space behind it, ready for the next word.
export function insertMention(text, start, end, name) {
  const from = Math.min(start, end);
  const to = Math.max(start, end);
  const before = text.slice(0, from);
  const after = text.slice(to);
  const mention = (before && !/\s$/.test(before) ? ' ' : '') + '@' + name;
  const spaced = after.startsWith(' ');
  return {
    text: before + mention + (spaced ? '' : ' ') + after,
    caret: from + mention.length + 1,
  };
}
