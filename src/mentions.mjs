// Mentions typed as @Name in a comment: the open mention at the caret and the members it may be (the list under the
// caret of the comment box, src/MentionBox.jsx), the text the picked name puts in its place, and where the mentions
// of members stand in a text, for the highlight in the comment box and in a saved comment (src/Markdown.jsx).
// Tested in tests/mentions.test.mjs.
import { fold } from './shell/commands.mjs';

// The longest query the list follows: past it the @ is taken for plain text.
export const MENTION_QUERY_MAX = 40;

// A character that may not stand right before the @ of a mention, so an e-mail address is not one; and one that may
// not stand right after the name. The same as MentionsIn in internal/team/members.go.
const wordBefore = (ch) => /[\p{L}\p{N}._-]/u.test(ch);
const wordAfter = (ch) => /[\p{L}\p{N}_]/u.test(ch);

// The mention being typed at the caret: { start, end, query }, where start is the index of the @ and end the caret,
// or null. The @ stands at the start of the text or after a character that is not part of a word, and the query
// between it and the caret is on one line. A query with a space in it (part of "Codex MCP") is still a mention
// while some name starts with it; names are the names of the members.
export function mentionAt(text, caret, names = []) {
  const value = String(text ?? '');
  if (!Number.isInteger(caret) || caret < 1 || caret > value.length) return null;
  const from = Math.max(0, caret - MENTION_QUERY_MAX - 1);
  const start = value.lastIndexOf('@', caret - 1);
  if (start < from) return null;
  if (start > 0 && wordBefore(value[start - 1])) return null;
  const query = value.slice(start + 1, caret);
  if (/[\n\r@]/.test(query) || /^\s/.test(query)) return null;
  if (/\s/.test(query)) {
    const wanted = fold(query);
    // A name just put in and the space after it end the mention, though a longer name starts with it.
    if (/\s$/.test(query) && names.some((name) => fold(name) === wanted.trimEnd())) return null;
    if (!names.some((name) => fold(name).startsWith(wanted))) return null;
  }
  return { start, end: caret, query };
}

// The members a query may mean, best first: those whose name starts with it, then those with a later word of the
// name that starts with it; the order of the members stays within each group. Case and diacritics do not matter.
// An empty query keeps them all.
export function matchMembers(members, query) {
  const wanted = fold(String(query ?? ''));
  if (!wanted) return members.slice();
  const first = [];
  const later = [];
  for (const member of members) {
    const name = fold(member.name);
    if (name.startsWith(wanted)) first.push(member);
    else if (name.split(/[\s._-]+/).slice(1).some((word) => word.startsWith(wanted))) later.push(member);
  }
  return first.concat(later);
}

// The picked name in place of the typed mention (the @ at start up to the caret at end): @Name and a space after it,
// unless one is there already. Returns { text, caret }: the caret goes after the space, ready for the next word.
export function completeMention(text, start, end, name) {
  const value = String(text ?? '');
  const before = value.slice(0, start);
  const after = value.slice(end);
  const mention = '@' + name;
  const spaced = /^\s/.test(after);
  return { text: before + mention + (spaced ? '' : ' ') + after, caret: start + mention.length + 1 };
}

// The text cut into plain strings and mentions of the given names, in order: [string | { name, text }]. A mention
// is @ and the name in any case, not inside a word (MentionsIn on the server finds the same ones); the longest name
// wins where one name starts another ("@Codex MCP" over "@Codex"). text keeps the letters as they were typed.
export function mentionParts(text, names = []) {
  const value = String(text ?? '');
  const sorted = [...new Set(names.filter(Boolean))].sort((a, b) => b.length - a.length);
  if (!sorted.length || !value.includes('@')) return value ? [value] : [];
  const wanted = sorted.map((name) => ['@' + name.toLowerCase(), name]);
  const parts = [];
  let plain = 0;
  let at = value.indexOf('@');
  while (at >= 0) {
    let found = null;
    if (at === 0 || !wordBefore(value[at - 1])) {
      for (const [needle, name] of wanted) {
        const end = at + 1 + name.length;
        if (value.slice(at, end).toLowerCase() !== needle) continue;
        if (end < value.length && wordAfter(value[end])) continue;
        found = { name, end };
        break;
      }
    }
    if (found) {
      if (at > plain) parts.push(value.slice(plain, at));
      parts.push({ name: found.name, text: value.slice(at, found.end) });
      plain = found.end;
      at = value.indexOf('@', found.end);
    } else {
      at = value.indexOf('@', at + 1);
    }
  }
  if (plain < value.length) parts.push(value.slice(plain));
  return parts;
}

// The remark plugin that marks the mentions of the given names in a Markdown text, outside code and links: each is
// a <span class="md-mention"> around the @Name as written.
export function remarkMentions(options = {}) {
  const names = options.names || [];
  return (tree) => {
    if (!names.length) return;
    const walk = (node) => {
      if (!node.children || node.type === 'link' || node.type === 'linkReference') return;
      const children = [];
      for (const child of node.children) {
        if (child.type !== 'text') {
          walk(child);
          children.push(child);
          continue;
        }
        for (const part of mentionParts(child.value, names)) {
          children.push(typeof part === 'string'
            ? { type: 'text', value: part }
            : {
                type: 'mention',
                data: { hName: 'span', hProperties: { className: ['md-mention'] } },
                children: [{ type: 'text', value: part.text }],
              });
        }
      }
      node.children = children;
    };
    walk(tree);
  };
}
