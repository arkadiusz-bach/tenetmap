import { language } from '../i18n.mjs';
import { fold } from '../shell/commands.mjs';
import { saveStored } from '../stored.mjs';

// The pure rules of the wiki's stored pages (src/knowledge/WikiPage.jsx): the tree of pages from their slugs, slugs
// and their checks, the links between pages, and the outline of a page. The limits mirror the server's
// (internal/atlas/pages.go), so a form can say what is wrong before it sends anything. Tested in
// tests/knowledgePages.test.mjs.

export const SLUG_MAX = 120;
export const TITLE_MAX = 200;
export const SUMMARY_MAX = 400;
// The largest body of a page, in bytes of UTF-8.
export const BODY_MAX = 512 * 1024;
export const KINDS = ['wiki', 'doc'];

const SLUG = /^[a-z0-9][a-z0-9_-]*(\/[a-z0-9][a-z0-9_-]*)*$/;

export function isSlug(value) {
  return typeof value === 'string' && value.length <= SLUG_MAX && SLUG.test(value);
}

// What is wrong with a slug for a new page: '' when nothing, else 'empty', 'long', 'form' (not a lower-case path of
// letters, digits, - and _) or 'taken' (taken lists the slugs of the pages there are).
export function slugProblem(slug, taken = []) {
  const value = String(slug ?? '').trim();
  if (!value) return 'empty';
  if (value.length > SLUG_MAX) return 'long';
  if (!SLUG.test(value)) return 'form';
  const known = taken instanceof Set ? taken : new Set(taken);
  return known.has(value) ? 'taken' : '';
}

// The slug a title suggests: lower case without diacritics, every run of other characters a dash, no dash or
// underscore at either end; under parent (a slug) when one is given. At most SLUG_MAX characters, cut at a dash
// when there is one; '' when the title has no letter or digit.
export function slugFromTitle(title, parent = '') {
  const prefix = parent ? parent + '/' : '';
  let slug = fold(String(title ?? ''))
    .replace(/[^a-z0-9_-]+/g, '-')
    .replace(/-{2,}/g, '-')
    .replace(/^[-_]+|[-_]+$/g, '');
  const room = SLUG_MAX - prefix.length;
  if (slug.length > room) {
    const cut = slug.slice(0, room + 1);
    const dash = cut.lastIndexOf('-');
    slug = (dash > 0 ? cut.slice(0, dash) : cut.slice(0, room)).replace(/[-_]+$/, '');
  }
  return slug ? prefix + slug : '';
}

// A title for a page that has only a slug (a link to a page nobody wrote yet): its last segment in words.
export function titleFromSlug(slug) {
  const words = String(slug ?? '').split('/').pop().replace(/[-_]+/g, ' ').trim();
  return words ? words[0].toLocaleUpperCase(language) + words.slice(1) : '';
}

// Tags and related paths as one line of text: split at commas, trimmed, each once.
export function splitList(text) {
  return [...new Set(String(text ?? '').split(',').map((item) => item.trim()).filter(Boolean))];
}

// The size of a text in bytes of UTF-8, the unit of the server's limit on a body.
export function byteLength(text) {
  return new TextEncoder().encode(String(text ?? '')).length;
}

// The slugs above a slug: 'a/b/c' is under 'a' and 'a/b'.
export function ancestorsOf(slug) {
  const parts = String(slug ?? '').split('/').filter(Boolean);
  return parts.slice(0, -1).map((_, index) => parts.slice(0, index + 1).join('/'));
}

// The tree of pages: a node per slug path, {slug, name, page, children}. A node without a page (null) fills a gap
// of a path: payments/retries without a page payments still sits under a node payments. Among siblings the pinned
// pages come first, then the rest by title (a gap by its name).
export function pageTree(pages) {
  const root = { children: new Map() };
  const nodes = new Map();
  for (const page of pages || []) {
    if (!page?.slug) continue;
    let parent = root;
    let path = '';
    for (const name of page.slug.split('/')) {
      path = path ? path + '/' + name : name;
      let node = nodes.get(path);
      if (!node) {
        node = { slug: path, name, page: null, children: new Map() };
        nodes.set(path, node);
        parent.children.set(name, node);
      }
      parent = node;
    }
    parent.page = page;
  }
  const collator = new Intl.Collator(language, { sensitivity: 'base', numeric: true });
  const label = (node) => node.page?.title || node.name;
  const finish = (children) =>
    [...children.values()]
      .sort((a, b) => Number(Boolean(b.page?.pinned)) - Number(Boolean(a.page?.pinned)) || collator.compare(label(a), label(b)))
      .map((node) => ({ slug: node.slug, name: node.name, page: node.page, children: finish(node.children) }));
  return finish(root.children);
}

// The rows a tree shows, in order: {node, depth, expanded}; expanded is null for a node without children. The
// children of a node whose slug is in collapsed are left out.
export function visibleRows(tree, collapsed = new Set()) {
  const rows = [];
  const walk = (nodes, depth) => {
    for (const node of nodes) {
      const open = !collapsed.has(node.slug);
      rows.push({ node, depth, expanded: node.children.length ? open : null });
      if (node.children.length && open) walk(node.children, depth + 1);
    }
  };
  walk(tree || [], 0);
  return rows;
}

// The pages of a kind ('all', 'wiki' or 'doc') whose slug, title, summary or tags hold the query (case and
// diacritics do not matter), with the pages above them, so the tree keeps its shape: {pages, matches}, matches the
// slugs that match themselves.
export function searchPages(pages, query = '', kind = 'all') {
  const ofKind = (pages || []).filter((page) => kind === 'all' || page.kind === kind);
  const needle = fold(String(query ?? '').trim());
  if (!needle) return { pages: ofKind, matches: new Set(ofKind.map((page) => page.slug)) };
  const matches = new Set(
    ofKind
      .filter((page) => fold([page.slug, page.title, page.summary, ...(page.tags || [])].join(' ')).includes(needle))
      .map((page) => page.slug),
  );
  const keep = new Set(matches);
  for (const slug of matches) for (const above of ancestorsOf(slug)) keep.add(above);
  return { pages: ofKind.filter((page) => keep.has(page.slug)), matches };
}

// Links between pages, as the server reads them (pageLinks in internal/atlas/pages.go): [[slug]], [[slug|label]],
// [[slug#heading]], and [label](wiki:slug); links inside fenced code are examples, not links.
const FENCED = /```[\s\S]*?```|~~~[\s\S]*?~~~/g;
const WIKI_LINK = /\[\[([^[\]|#]+)(?:#([^[\]|]*))?(?:\|([^[\]]*))?\]\]/g;
const WIKI_URL = /\]\(\s*wiki:([^)\s#]+)(?:#[^)\s]*)?\s*\)/g;

// The slugs a body links to, outside fenced code, lower case, sorted, each once, without self.
export function wikiLinks(body, self = '') {
  const text = String(body ?? '').replace(FENCED, '');
  const found = new Set();
  for (const pattern of [WIKI_LINK, WIKI_URL]) {
    for (const match of text.matchAll(pattern)) {
      const slug = match[1].trim().toLowerCase();
      if (slug !== self && isSlug(slug)) found.add(slug);
    }
  }
  return [...found].sort();
}

// The page a link names, {slug, heading}, or null: wiki:slug#heading, or a relative path that is a slug
// (payments/retries, ./payments/retries). The address of a web page, a heading of this page, a file or a path that
// leaves the wiki (../, /) names no page.
export function linkTarget(href) {
  let value = String(href ?? '').trim();
  const wiki = /^wiki:/i.test(value);
  if (wiki) value = value.slice(5);
  else if (/^[a-z][a-z0-9+.-]*:/i.test(value) || value.startsWith('/') || value.startsWith('#')) return null;
  else value = value.replace(/^\.\//, '');
  const hash = value.indexOf('#');
  const path = (hash < 0 ? value : value.slice(0, hash)).trim();
  const slug = wiki ? path.toLowerCase() : path;
  if (!isSlug(slug)) return null;
  return { slug, heading: hash < 0 ? '' : value.slice(hash + 1) };
}

// The remark plugin that turns [[slug]], [[slug|label]] and [[slug#heading]] in the text of a page into links to
// wiki:slug#heading, which the wiki's link resolver opens in place. Code and the text of other links are left alone,
// and so is [[…]] that names no valid slug.
export function remarkWikiLinks() {
  return (tree) => {
    const walk = (node) => {
      if (!Array.isArray(node.children) || node.type === 'link' || node.type === 'linkReference') return;
      const next = [];
      for (const child of node.children) {
        if (child.type === 'text') next.push(...splitWikiLinks(child.value));
        else {
          walk(child);
          next.push(child);
        }
      }
      node.children = next;
    };
    walk(tree);
  };
}

function splitWikiLinks(value) {
  const out = [];
  let at = 0;
  for (const match of value.matchAll(WIKI_LINK)) {
    const slug = match[1].trim().toLowerCase();
    if (!isSlug(slug)) continue;
    if (match.index > at) out.push({ type: 'text', value: value.slice(at, match.index) });
    const heading = (match[2] || '').trim();
    const label = (match[3] || '').trim() || (match[1].trim() + (match[2] !== undefined ? '#' + match[2] : ''));
    out.push({ type: 'link', url: 'wiki:' + slug + (heading ? '#' + heading : ''), title: null, children: [{ type: 'text', value: label }] });
    at = match.index + match[0].length;
  }
  if (at < value.length || !out.length) out.push({ type: 'text', value: value.slice(at) });
  return out;
}

// The id of a heading from its text (as the repository docs' view always made it): lower case, letters and digits of
// every language, a dash between words; 'section' when nothing is left.
export function headingSlug(text) {
  return (
    String(text ?? '')
      .toLowerCase()
      .trim()
      .replace(/[`*_~[\]()]/g, '')
      .replace(/[^\p{L}\p{N}\s_-]/gu, '')
      .replace(/\s+/g, '-')
      .replace(/-+/g, '-')
      .replace(/^-|-$/g, '') || 'section'
  );
}

// The id of the heading a #fragment of a link names: the fragment decoded when it is encoded, as written when it is
// not (Markdown keeps a % followed by two letters as it is, as in #50%off, which decodeURIComponent refuses).
export function fragmentHeading(fragment) {
  let text = String(fragment ?? '');
  try {
    text = decodeURIComponent(text);
  } catch {
    // A fragment that is not encoded right names the heading as written.
  }
  return headingSlug(text);
}

// The levels of headings that get an id and stand in the outline.
const OUTLINE_LEVELS = [2, 3];

// Ids for second and third level headings, numbered on repeats (rules, rules-1); the renderer gives a heading the
// id this counter gives, so the outline's links land.
function idCounter() {
  const seen = new Map();
  return (text) => {
    const base = headingSlug(text);
    const count = seen.get(base) || 0;
    seen.set(base, count + 1);
    return count ? `${base}-${count}` : base;
  };
}

// The text of a heading in the syntax tree, as a reader sees it: the text and code in it, without images.
function nodeText(node) {
  if (node.type === 'text' || node.type === 'inlineCode' || node.type === 'html') return node.value || '';
  if (node.type === 'image' || node.type === 'imageReference') return '';
  return (node.children || []).map(nodeText).join('');
}

// The remark plugin that gives the second and third level headings their ids (rules, rules-1, …), the ones the
// outline links to.
export function remarkHeadingIds() {
  return (tree) => {
    const next = idCounter();
    const walk = (node) => {
      if (node.type === 'heading' && OUTLINE_LEVELS.includes(node.depth)) {
        node.data = { ...node.data, hProperties: { ...node.data?.hProperties, id: next(nodeText(node)) } };
      }
      for (const child of node.children || []) walk(child);
    };
    walk(tree);
  };
}

const ENTITIES = { amp: '&', lt: '<', gt: '>', quot: '"', apos: "'", nbsp: ' ' };

// The text of a heading's Markdown, as a reader sees it: links by their text, without code marks and emphasis,
// entities and escapes decoded.
function headingText(markdown, wiki) {
  let text = markdown;
  if (wiki) text = text.replace(WIKI_LINK, (whole, target, heading, label) => (label || '').trim() || target.trim() + (heading !== undefined ? '#' + heading : ''));
  return text
    .replace(/!\[([^\]]*)\]\([^)]*\)/g, '')
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/`+/g, '')
    .replace(/(\*\*|\*)(?=\S)(.*?\S)\1/g, '$2')
    .replace(/(^|[^\p{L}\p{N}_])(__|_)(?=\S)(.*?\S)\2(?![\p{L}\p{N}_])/gu, '$1$3')
    .replace(/&(#x[0-9a-f]+|#\d+|[a-z]+);/gi, (whole, name) => {
      if (name[0] !== '#') return ENTITIES[name.toLowerCase()] ?? whole;
      const code = name[1] === 'x' || name[1] === 'X' ? parseInt(name.slice(2), 16) : parseInt(name.slice(1), 10);
      return Number.isFinite(code) && code > 0 && code < 0x110000 ? String.fromCodePoint(code) : whole;
    })
    .replace(/\\([!-/:-@[-`{-~])/g, '$1')
    .replace(/\s+/g, ' ')
    .trim();
}

const FENCE = /^ {0,3}(`{3,}|~{3,})/;
const ATX = /^ {0,3}(#{1,6})(?=[ \t]|$)(.*)$/;
const SETEXT = /^ {0,3}(=+|-+)[ \t]*$/;
// A line that starts something other than a paragraph: a list item, a quote, a table row, a thematic break, code
// indented by four spaces.
const NOT_PARAGRAPH = /^ {0,3}([-+*][ \t]|\d+[.)][ \t]|>|\||([-*_])[ \t]*\2[ \t]*\2[-*_ \t]*$)|^( {4}|\t)/;
// The start of a block of raw HTML, which runs to the next blank line: a block-level tag, or a line that is one tag
// alone. A comment runs to its end instead.
const HTML_BLOCK_TAGS =
  'address|article|aside|blockquote|body|center|details|dialog|dir|div|dl|dt|dd|fieldset|figcaption|figure|footer|form|' +
  'h[1-6]|header|hr|html|iframe|legend|li|main|menu|nav|ol|p|pre|script|section|style|summary|table|tbody|td|textarea|' +
  'tfoot|th|thead|tr|ul';
const HTML_BLOCK = new RegExp(`^ {0,3}(<\\/?(${HTML_BLOCK_TAGS})(?=[\\s/>]|$)|<\\/?[a-zA-Z][\\w-]*(\\s[^<>]*)?\\/?>[ \\t]*$)`, 'i');
const HTML_COMMENT = /^ {0,3}<!--/;
// The row under the head of a table: |---|:---:|.
const TABLE_DELIMITER = /^ {0,3}\|?[ \t]*:?-+:?[ \t]*(\|[ \t]*:?-+:?[ \t]*)*\|?[ \t]*$/;

// The outline of a page: its second and third level headings outside fenced code and raw HTML, [{level, text, id}],
// with the ids the reader gives them (remarkHeadingIds). Headings underlined with = or - count as well. With
// wikiLinks, [[slug|label]] in a heading reads as its label, as in a page of the wiki. It reads the lines the way
// Markdown does for the blocks a page usually has; a heading tucked into a list item's continuation line can be
// missed.
export function outline(body, { wikiLinks: wiki = false } = {}) {
  const found = [];
  const next = idCounter();
  let fence = '';
  // A block that runs to the next blank line (html, table), or to the end of a comment (comment).
  let block = '';
  let paragraph = [];
  const add = (level, markdown) => {
    if (!OUTLINE_LEVELS.includes(level)) return;
    const text = headingText(markdown, wiki);
    found.push({ level, text, id: next(text) });
  };
  for (const line of String(body ?? '').split(/\r?\n/)) {
    if (fence) {
      const closing = FENCE.exec(line);
      if (closing && closing[1][0] === fence[0] && closing[1].length >= fence.length && !line.slice(closing[0].length).trim()) fence = '';
      continue;
    }
    if (block === 'comment') {
      if (line.includes('-->')) block = '';
      continue;
    }
    if (!line.trim()) {
      paragraph = [];
      block = '';
      continue;
    }
    if (block) continue;
    const opening = FENCE.exec(line);
    if (opening) {
      fence = opening[1];
      paragraph = [];
      continue;
    }
    if (!paragraph.length && HTML_COMMENT.test(line)) {
      if (!line.includes('-->')) block = 'comment';
      continue;
    }
    if (!paragraph.length && HTML_BLOCK.test(line)) {
      block = 'html';
      continue;
    }
    if (paragraph.length && paragraph.at(-1).includes('|') && line.includes('-') && TABLE_DELIMITER.test(line)) {
      paragraph = [];
      block = 'table';
      continue;
    }
    const underline = SETEXT.exec(line);
    if (underline && paragraph.length) {
      add(underline[1][0] === '=' ? 1 : 2, paragraph.join(' '));
      paragraph = [];
      continue;
    }
    // A quote or a list item can hold a heading of its own: > ## Note.
    const atx = ATX.exec(line.replace(/^ {0,3}((>[ \t]?)+|[-+*][ \t]+|\d+[.)][ \t]+)/, ''));
    if (atx) {
      add(atx[1].length, atx[2].replace(/(^|[ \t]+)#+[ \t]*$/, '').trim());
      paragraph = [];
      continue;
    }
    if (NOT_PARAGRAPH.test(line)) {
      paragraph = [];
      continue;
    }
    paragraph.push(line.trim());
  }
  return found;
}

// The body as the reader shows it: without a first line that repeats the page's title as a heading (# Title),
// since the reader shows the title above it.
export function withoutLeadingTitle(body, title) {
  const text = String(body ?? '');
  const match = /^\s*#[ \t]+([^\n]*?)[ \t]*#*[ \t]*(?:\n|$)/.exec(text);
  const same = (value) => fold(String(value ?? '')).replace(/\s+/g, ' ').trim();
  if (!match || !same(title) || same(match[1]) !== same(title)) return text;
  return text.slice(match[0].length).replace(/^\s*\n/, '');
}

// The fields of the editor for a stored page, or for a new one (version 0): texts, with the tags and the related
// paths as lists separated by commas, and the version the draft was read at.
export function draftFrom(page = {}) {
  return {
    slug: page.slug ?? '',
    kind: page.kind || 'wiki',
    title: page.title ?? '',
    summary: page.summary ?? '',
    tags: (page.tags ?? []).join(', '),
    relatedPaths: (page.relatedPaths ?? []).join(', '),
    taskId: page.taskId ?? '',
    body: page.body ?? '',
    note: '',
    baseVersion: page.version ?? 0,
  };
}

const fieldText = (value) => String(value ?? '').trim();
const fieldList = (value) => splitList(value).join(',');

// The fields of a page a draft holds otherwise than original (another draft, or draftFrom(page)), in the order of
// the editor with the body last: spaces around a field and between list items do not count, the body counts exactly.
export function changedFields(draft, original) {
  const fields = ['title', 'kind', 'summary'].filter((field) => fieldText(draft[field]) !== fieldText(original[field]));
  fields.push(...['tags', 'relatedPaths'].filter((field) => fieldList(draft[field]) !== fieldList(original[field])));
  if (fieldText(draft.taskId) !== fieldText(original.taskId)) fields.push('taskId');
  if (draft.body !== original.body) fields.push('body');
  return fields;
}

// Whether a draft would save something other than original: a field of the page, the slug or the note.
export function draftChanged(draft, original) {
  return (
    changedFields(draft, original).length > 0 ||
    ['slug', 'note'].some((field) => fieldText(draft[field]) !== fieldText(original[field]))
  );
}

// Keeps the editor's draft in the tab's storage under key, so a way out of the editor that does not ask (the app's
// menu, Back) loses nothing: update(draft, base) writes it once typing pauses for delay ms, flush() at once (when the
// editor goes away), close() drops it for good (after a save, or when the user leaves without it). The record is
// {draft, base, savedAt}: base holds the fields of the version the draft was read at, which a later save compares
// with (original unless given). A draft equal to original, the page as it is, keeps nothing. timers and now: a test's.
export function draftKeeper({ key, original, storage, delay = 400, timers = globalThis, now = () => new Date() }) {
  let waiting = null;
  let timer = null;
  let closed = false;
  const stop = () => {
    if (timer !== null) timers.clearTimeout(timer);
    timer = null;
  };
  const write = () => {
    stop();
    if (!waiting) return;
    const { draft, base } = waiting;
    waiting = null;
    saveStored(key, draftChanged(draft, original) ? { draft, base, savedAt: now().toISOString() } : null, storage);
  };
  return {
    update(draft, base = original) {
      if (closed) return;
      waiting = { draft, base };
      stop();
      timer = timers.setTimeout(write, delay);
    },
    flush() {
      if (!closed) write();
    },
    close() {
      closed = true;
      waiting = null;
      stop();
      saveStored(key, null, storage);
    },
  };
}
