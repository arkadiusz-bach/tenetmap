import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  BODY_MAX,
  SLUG_MAX,
  ancestorsOf,
  byteLength,
  changedFields,
  draftChanged,
  draftFrom,
  draftKeeper,
  headingSlug,
  isSlug,
  linkTarget,
  outline,
  pageTree,
  remarkHeadingIds,
  remarkWikiLinks,
  searchPages,
  slugFromTitle,
  slugProblem,
  splitList,
  titleFromSlug,
  visibleRows,
  wikiLinks,
  withoutLeadingTitle,
} from '../src/knowledge/pages.mjs';
import { PageRequestError, createPagesApi, restoreBody, saveBody, saveDraft } from '../src/knowledge/pagesApi.mjs';
import { bundle } from './render.mjs';

const page =(slug, extra = {}) => ({ slug, kind: 'wiki', title: slug, summary: '', tags: [], pinned: false, ...extra });
// The tree as nested [name, page?, children] lists, easy to compare.
const shape = (nodes) => nodes.map((node) => [node.slug, node.page ? node.page.title : null, shape(node.children)]);

test('the tree follows the slug paths and fills the gaps of a path with nodes that have no page', () => {
  const tree = pageTree([
    page('payments/retries', { title: 'Retries' }),
    page('architecture/storage/sqlite', { title: 'SQLite' }),
    page('architecture', { title: 'Architecture' }),
    page('getting-started', { title: 'Getting started' }),
  ]);
  assert.deepEqual(shape(tree), [
    ['architecture', 'Architecture', [['architecture/storage', null, [['architecture/storage/sqlite', 'SQLite', []]]]]],
    ['getting-started', 'Getting started', []],
    ['payments', null, [['payments/retries', 'Retries', []]]],
  ]);
  assert.equal(tree[2].name, 'payments', 'a gap is named after its segment');
  assert.equal(tree[0].children[0].name, 'storage');
  assert.deepEqual(pageTree([]), []);
});

test('pinned pages come first among their siblings, then the rest by title', () => {
  const tree = pageTree([
    page('beta', { title: 'Beta' }),
    page('alpha', { title: 'alpha' }),
    page('zeta', { title: 'Zeta', pinned: true }),
    page('docs/b', { title: 'B' }),
    page('docs/a', { title: 'A' }),
    page('docs/z', { title: 'Z', pinned: true }),
    page('ćma', { title: 'Ćma' }),
  ]);
  assert.deepEqual(tree.map((node) => node.slug), ['zeta', 'alpha', 'beta', 'ćma', 'docs']);
  assert.deepEqual(tree.at(-1).children.map((node) => node.slug), ['docs/z', 'docs/a', 'docs/b']);
});

test('the visible rows of a tree leave out what a folded node holds', () => {
  const tree = pageTree([page('a'), page('a/b'), page('a/b/c'), page('d')]);
  const rows = (collapsed) => visibleRows(tree, new Set(collapsed)).map((row) => [row.node.slug, row.depth, row.expanded]);
  assert.deepEqual(rows([]), [['a', 0, true], ['a/b', 1, true], ['a/b/c', 2, null], ['d', 0, null]]);
  assert.deepEqual(rows(['a/b']), [['a', 0, true], ['a/b', 1, false], ['d', 0, null]]);
  assert.deepEqual(rows(['a']), [['a', 0, false], ['d', 0, null]]);
  assert.deepEqual(ancestorsOf('a/b/c'), ['a', 'a/b']);
  assert.deepEqual(ancestorsOf('a'), []);
  assert.deepEqual(ancestorsOf(''), []);
});

test('a search keeps the matching pages of the kind and the pages above them', () => {
  const pages = [
    page('payments', { title: 'Payments' }),
    page('payments/retries', { title: 'Zażółć retries', tags: ['reliability'] }),
    page('payments/refunds', { title: 'Refunds' }),
    page('guide', { kind: 'doc', title: 'Guide', summary: 'How to start' }),
  ];
  const slugs = (found) => found.pages.map((item) => item.slug);
  assert.deepEqual(slugs(searchPages(pages, '', 'all')), ['payments', 'payments/retries', 'payments/refunds', 'guide']);
  assert.deepEqual(slugs(searchPages(pages, '', 'doc')), ['guide']);
  assert.deepEqual(slugs(searchPages(pages, '', 'wiki')), ['payments', 'payments/retries', 'payments/refunds']);
  const found = searchPages(pages, 'zazolc', 'all');
  assert.deepEqual(slugs(found), ['payments', 'payments/retries'], 'case and diacritics do not matter; the parent stays');
  assert.deepEqual([...found.matches], ['payments/retries']);
  assert.deepEqual([...searchPages(pages, 'RELIAB', 'all').matches], ['payments/retries'], 'tags match');
  assert.deepEqual([...searchPages(pages, 'to start', 'all').matches], ['guide'], 'the summary matches');
  assert.deepEqual(slugs(searchPages(pages, 'refunds', 'doc')), [], 'the kind applies first');
});

test('a slug is a lower-case path of letters, digits, - and _, at most 120 characters', () => {
  for (const good of ['a', 'payments/retries', 'a_b-c/d0', '0x', 'a'.repeat(SLUG_MAX)]) assert.ok(isSlug(good), good);
  for (const bad of ['', 'A', 'a b', '-a', '_a', 'a/', '/a', 'a//b', 'a/-b', 'ą', 'a.md', 'a'.repeat(SLUG_MAX + 1)]) {
    assert.ok(!isSlug(bad), JSON.stringify(bad));
  }
  assert.equal(slugProblem(''), 'empty');
  assert.equal(slugProblem('  '), 'empty');
  assert.equal(slugProblem('a'.repeat(SLUG_MAX + 1)), 'long');
  assert.equal(slugProblem('Payments'), 'form');
  assert.equal(slugProblem('payments/retries', ['payments/retries']), 'taken');
  assert.equal(slugProblem('payments/retries', new Set(['payments'])), '');
});

test('a slug comes from a title: lower case, no diacritics, dashes between words, under a parent if given', () => {
  assert.equal(slugFromTitle('Payment retries'), 'payment-retries');
  assert.equal(slugFromTitle('Zażółć gęślą jaźń — ŁÓDŹ'), 'zazolc-gesla-jazn-lodz');
  assert.equal(slugFromTitle('  --Hello, World!--  '), 'hello-world');
  assert.equal(slugFromTitle('snake_case stays'), 'snake_case-stays');
  assert.equal(slugFromTitle(''), '');
  assert.equal(slugFromTitle('!!!'), '');
  assert.equal(slugFromTitle('Retries', 'payments'), 'payments/retries');
  const long = slugFromTitle('word '.repeat(60));
  assert.ok(long.length <= SLUG_MAX && isSlug(long), long);
  assert.ok(!long.endsWith('-'));
  const nested = slugFromTitle('word '.repeat(60), 'a/b');
  assert.ok(nested.startsWith('a/b/') && nested.length <= SLUG_MAX && isSlug(nested), nested);
  assert.equal(titleFromSlug('payments/retry-policy'), 'Retry policy');
  assert.equal(titleFromSlug('getting_started'), 'Getting started');
  assert.equal(titleFromSlug(''), '');
});

test('lists of tags and paths are split at commas, trimmed and kept once', () => {
  assert.deepEqual(splitList('a, b,,a , c '), ['a', 'b', 'c']);
  assert.deepEqual(splitList(''), []);
  assert.deepEqual(splitList(undefined), []);
});

test('the size of a body counts bytes of UTF-8, as the server does', () => {
  assert.equal(BODY_MAX, 512 * 1024);
  assert.equal(byteLength('abc'), 3);
  assert.equal(byteLength('ż'), 2);
  assert.equal(byteLength('€'), 3);
  assert.equal(byteLength('😀'), 4);
});

test('the links of a body are the wiki links outside fenced code, lower case, once, without the page itself', () => {
  const body = [
    'See [[payments/retries]], [[Guide|the guide]] and [[setup#install]].',
    'Also [the overview](wiki:payments/overview) and [rules](wiki:payments/overview#rules).',
    'Not [[a page with spaces]], not [[self]], not [x](https://example.com).',
    '```',
    '[[in-code]] and [y](wiki:in-code-too)',
    '```',
    '~~~md',
    '[[tilde-code]]',
    '~~~',
  ].join('\n');
  assert.deepEqual(wikiLinks(body, 'self'), ['guide', 'payments/overview', 'payments/retries', 'setup']);
  assert.deepEqual(wikiLinks(''), []);
});

test('a link names a page by wiki:slug, or by a relative path that is a slug', () => {
  assert.deepEqual(linkTarget('wiki:payments/retries#rules'), { slug: 'payments/retries', heading: 'rules' });
  assert.deepEqual(linkTarget('wiki:Guide'), { slug: 'guide', heading: '' });
  assert.deepEqual(linkTarget('payments/retries'), { slug: 'payments/retries', heading: '' });
  assert.deepEqual(linkTarget('./payments/retries#x'), { slug: 'payments/retries', heading: 'x' });
  for (const other of ['https://example.com', 'mailto:a@b.c', '#rules', 'README.md', '../code/a.go', '', 'wiki:', 'wiki:bad slug', '//evil.example']) {
    assert.equal(linkTarget(other), null, other);
  }
});

// A syntax tree of a paragraph, as remark gives it.
const paragraph = (...children) => ({ type: 'root', children: [{ type: 'paragraph', children }] });
const text = (value) => ({ type: 'text', value });

test('[[slug]] in text becomes a link to wiki:slug, outside code and outside other links', () => {
  const tree = paragraph(
    text('See [[payments/retries]] and [[Guide#start|the guide]], not [[bad slug]].'),
    { type: 'inlineCode', value: '[[code]]' },
    { type: 'link', url: 'https://example.com', children: [text('[[inside]]')] },
  );
  remarkWikiLinks()(tree);
  assert.deepEqual(tree.children[0].children, [
    text('See '),
    { type: 'link', url: 'wiki:payments/retries', title: null, children: [text('payments/retries')] },
    text(' and '),
    { type: 'link', url: 'wiki:guide#start', title: null, children: [text('the guide')] },
    text(', not [[bad slug]].'),
    { type: 'inlineCode', value: '[[code]]' },
    { type: 'link', url: 'https://example.com', children: [text('[[inside]]')] },
  ]);
});

test('second and third level headings get the ids of the outline', () => {
  const tree = {
    type: 'root',
    children: [
      { type: 'heading', depth: 1, children: [text('Title')] },
      { type: 'heading', depth: 2, children: [text('Rules')] },
      { type: 'heading', depth: 3, children: [{ type: 'inlineCode', value: 'retry()' }, text(' loop')] },
      { type: 'heading', depth: 2, children: [text('Rules')] },
      { type: 'heading', depth: 4, children: [text('Deep')] },
      { type: 'heading', depth: 2, children: [text('!!!')] },
    ],
  };
  remarkHeadingIds()(tree);
  assert.deepEqual(tree.children.map((node) => node.data?.hProperties?.id ?? null), [null, 'rules', 'retry-loop', 'rules-1', null, 'section']);
});

test('the outline lists the second and third level headings outside code, with the ids the reader gives them', () => {
  const body = [
    '# Payment retries',
    '',
    '## Rules',
    'text',
    '### The `retry()` loop ###',
    '```',
    '## Not a heading',
    '```',
    '~~~',
    '## Neither',
    '~~~',
    '## Rules',
    '## See [the overview](wiki:payments/overview) and [[guide|the guide]]',
    '## **Bold** _move_',
    '##',
    '## C#',
    '#### Too deep',
    '  ## Indented',
    '## Fish &amp; chips \\& more',
  ].join('\n');
  assert.deepEqual(outline(body, { wikiLinks: true }), [
    { level: 2, text: 'Rules', id: 'rules' },
    { level: 3, text: 'The retry() loop', id: 'the-retry-loop' },
    { level: 2, text: 'Rules', id: 'rules-1' },
    { level: 2, text: 'See the overview and the guide', id: 'see-the-overview-and-the-guide' },
    { level: 2, text: 'Bold move', id: 'bold-move' },
    { level: 2, text: '', id: 'section' },
    { level: 2, text: 'C#', id: 'c' },
    { level: 2, text: 'Indented', id: 'indented' },
    { level: 2, text: 'Fish & chips & more', id: 'fish-chips-more' },
  ]);
  assert.deepEqual(outline('Title\n-----\n\ntext\n\nTwo\nlines\n---\n\n- item\n---'), [
    { level: 2, text: 'Title', id: 'title' },
    { level: 2, text: 'Two lines', id: 'two-lines' },
  ], 'a paragraph underlined with dashes is a heading; a list item is not');
  assert.deepEqual(outline('<details>\n## Raw\n</details>\n\n<!-- a\n\n## Comment\n-->\n## After\n\na | b\n--- | ---\n1 | 2\n---\n\n> ## Quoted'), [
    { level: 2, text: 'After', id: 'after' },
    { level: 2, text: 'Quoted', id: 'quoted' },
  ], 'raw HTML and a table hold no heading; a quote can');
  assert.deepEqual(outline(''), []);
  assert.equal(headingSlug('Hello   World'), 'hello-world');
  assert.equal(headingSlug('Zażółć gęślą'), 'zażółć-gęślą', 'letters of every language stay');
});

test('a body that starts with its own title as a heading loses that line in the reader', () => {
  assert.equal(withoutLeadingTitle('# Payment retries\n\nText', 'Payment retries'), 'Text');
  assert.equal(withoutLeadingTitle('\n#  payment   RETRIES  \nText', 'Payment retries'), 'Text');
  assert.equal(withoutLeadingTitle('# Other\n\nText', 'Payment retries'), '# Other\n\nText');
  assert.equal(withoutLeadingTitle('Text\n# Payment retries', 'Payment retries'), 'Text\n# Payment retries');
  assert.equal(withoutLeadingTitle('## Payment retries\nText', 'Payment retries'), '## Payment retries\nText');
  assert.equal(withoutLeadingTitle('', 'x'), '');
});

test('a draft holds the fields of the editor as text, and counts as changed only when a saved field differs', () => {
  const stored = {
    slug: 'payments/retries', kind: 'doc', title: 'Retries', summary: 'How we retry', tags: ['payments', 'retries'],
    relatedPaths: ['internal/pay/retry.go'], taskId: 'T-12', body: '# Retries\n', version: 3,
  };
  const draft = draftFrom(stored);
  assert.deepEqual(draft, {
    slug: 'payments/retries', kind: 'doc', title: 'Retries', summary: 'How we retry', tags: 'payments, retries',
    relatedPaths: 'internal/pay/retry.go', taskId: 'T-12', body: '# Retries\n', note: '', baseVersion: 3,
  });
  assert.deepEqual(draftFrom(), {
    slug: '', kind: 'wiki', title: '', summary: '', tags: '', relatedPaths: '', taskId: '', body: '', note: '', baseVersion: 0,
  });
  assert.equal(draftChanged(draft, draftFrom(stored)), false);
  assert.equal(draftChanged({ ...draft, tags: 'payments,retries ', title: ' Retries' }, draft), false, 'spaces do not count');
  for (const [field, value] of [['body', '# Retries\nMore'], ['title', 'Retry'], ['tags', 'payments'], ['kind', 'wiki'],
    ['summary', ''], ['relatedPaths', ''], ['taskId', 'T-13'], ['slug', 'payments/retry'], ['note', 'Why']]) {
    assert.equal(draftChanged({ ...draft, [field]: value }, draft), true, field);
  }
});

test('the fields a draft changed are named in the order of the editor, the text last', () => {
  const base = draftFrom({
    slug: 'payments/retries', kind: 'wiki', title: 'Retries', summary: 'How', tags: ['a'], relatedPaths: [], taskId: '', body: 'x', version: 3,
  });
  assert.deepEqual(changedFields(base, base), []);
  assert.deepEqual(changedFields({ ...base, note: 'Why', tags: 'a ', title: ' Retries' }, base), [], 'a note and spaces change no field');
  assert.deepEqual(
    changedFields({ ...base, body: 'y', taskId: 'T-1', kind: 'doc', title: 'R', summary: '', tags: 'a, b', relatedPaths: 'x.go' }, base),
    ['title', 'kind', 'summary', 'tags', 'relatedPaths', 'taskId', 'body'],
  );
});

// Timers a test runs by hand, and a storage of its own.
function fakeTimers() {
  let next = 1;
  const waiting = new Map();
  return {
    setTimeout: (run) => {
      waiting.set(next, run);
      return next++;
    },
    clearTimeout: (id) => waiting.delete(id),
    pending: () => waiting.size,
    run: () => {
      const runs = [...waiting.values()];
      waiting.clear();
      runs.forEach((run) => run());
    },
  };
}
function memoryStorage() {
  const items = new Map();
  return { getItem: (key) => (items.has(key) ? items.get(key) : null), setItem: (key, value) => items.set(key, String(value)) };
}

test('the tab keeps the newest draft: after a pause in typing, and at once when the editor goes away', () => {
  const storage = memoryStorage();
  const timers = fakeTimers();
  const original = draftFrom({ slug: 'payments/retries', title: 'Retries', body: 'One', version: 3 });
  const keeper = draftKeeper({ key: 'draft', original, storage, timers, now: () => new Date('2026-12-06T10:00:00Z') });
  const kept = () => JSON.parse(storage.getItem('draft'));
  keeper.update({ ...original, body: 'One t' });
  keeper.update({ ...original, body: 'One two' });
  assert.equal(storage.getItem('draft'), null, 'typing waits for a pause');
  assert.equal(timers.pending(), 1);
  // The editor goes away before the pause (the app's menu, Back): the last words are kept all the same.
  keeper.flush();
  assert.deepEqual(kept(), { draft: { ...original, body: 'One two' }, base: original, savedAt: '2026-12-06T10:00:00.000Z' });
  assert.equal(timers.pending(), 0);
  // After a pause, with the fields of the version the draft was read at.
  const older = { ...original, summary: 'Old', baseVersion: 2 };
  keeper.update({ ...original, body: 'One two three' }, older);
  timers.run();
  assert.deepEqual(kept(), { draft: { ...original, body: 'One two three' }, base: older, savedAt: '2026-12-06T10:00:00.000Z' });
  // A draft back at the page's text keeps nothing.
  keeper.update(original);
  keeper.flush();
  assert.equal(kept(), null);
  // Saved, or left without saving: nothing more is kept.
  keeper.update({ ...original, body: 'Four' });
  keeper.close();
  keeper.update({ ...original, body: 'Five' });
  keeper.flush();
  timers.run();
  assert.equal(kept(), null);
});

// Calls the page requests with a fetch that records each request and gives the next answer.
function recorder(answers = []) {
  const sent = [];
  const fetcher = async (url, init = {}) => {
    sent.push({ url, method: init.method ?? 'GET', type: init.headers?.['Content-Type'], body: init.body ? JSON.parse(init.body) : null });
    const answer = answers.shift() ?? { status: 200, data: {} };
    if (answer.offline) throw new TypeError('Failed to fetch');
    return {
      ok: answer.status >= 200 && answer.status < 300,
      status: answer.status,
      json: async () => {
        if (answer.text) throw new SyntaxError('Unexpected token');
        return answer.data;
      },
    };
  };
  return { sent, api: createPagesApi(fetcher) };
}

test('the page reads name the project and the page in the address', async () => {
  const { sent, api } = recorder();
  await api.list('orders');
  await api.list('orders', { kind: 'wiki', q: 'retry & back' });
  await api.get('orders', 'payments/retries');
  await api.get('orders', 'payments/retries', { all: true });
  await api.version('orders', 'payments/retries', 2);
  await api.log('orders', 100);
  assert.deepEqual(sent.map(({ url, method }) => `${method} ${url}`), [
    'GET /api/atlas/pages?project=orders',
    'GET /api/atlas/pages?project=orders&kind=wiki&q=retry+%26+back',
    'GET /api/atlas/page?project=orders&slug=payments%2Fretries',
    'GET /api/atlas/page?project=orders&slug=payments%2Fretries&revisions=all',
    'GET /api/atlas/page?project=orders&slug=payments%2Fretries&version=2',
    'GET /api/atlas/pages/log?project=orders&limit=100',
  ]);
});

test('a save sends the whole draft, trimmed, with the version it was read at', async () => {
  const draft = {
    slug: ' payments/retries ', kind: 'wiki', title: ' Retries ', summary: ' How we retry ', tags: 'payments, retries, payments',
    relatedPaths: 'internal/pay/retry.go, ', taskId: ' T-12 ', body: '# Retries\n', note: ' Fix the limit ', baseVersion: 3,
  };
  const body = {
    projectId: 'orders', slug: 'payments/retries', kind: 'wiki', title: 'Retries', summary: 'How we retry', body: '# Retries\n',
    tags: ['payments', 'retries'], relatedPaths: ['internal/pay/retry.go'], taskId: 'T-12', baseVersion: 3, note: 'Fix the limit',
  };
  assert.deepEqual(saveBody('orders', draft), body);
  // A new page is saved from version 0, and empty lists and texts clear what the page had.
  assert.deepEqual(saveBody('orders', draftFrom({ slug: 'a', title: 'A', body: 'x' })), {
    projectId: 'orders', slug: 'a', kind: 'wiki', title: 'A', summary: '', body: 'x', tags: [], relatedPaths: [], taskId: '',
    baseVersion: 0, note: '',
  });
  const { sent, api } = recorder([{ status: 200, data: { slug: 'payments/retries', version: 4 } }]);
  assert.deepEqual(await api.save('orders', draft), { slug: 'payments/retries', version: 4 });
  assert.deepEqual(sent, [{ url: '/api/atlas/pages', method: 'POST', type: 'application/json', body }]);
});

test('restoring a version saves its title, summary and body as the newest version, with a note', () => {
  const current = { slug: 'payments/retries', version: 5, kind: 'wiki', tags: ['x'] };
  const revision = { version: 2, title: 'Retries', summary: 'Old summary', body: 'Old body', author: 'agent' };
  assert.deepEqual(restoreBody('orders', current, revision, 'Restored version 2'), {
    projectId: 'orders', slug: 'payments/retries', title: 'Retries', summary: 'Old summary', body: 'Old body', baseVersion: 5,
    note: 'Restored version 2',
  });
});

test('the owner archives, pins, protects and verifies a page by its slug', async () => {
  const { sent, api } = recorder();
  await api.archive('orders', 'getting-started');
  await api.setFlags('orders', 'decisions/one-provider', { pinned: false });
  await api.setFlags('orders', 'decisions/one-provider', { protected: true });
  await api.verify('orders', 'payments/retries');
  assert.deepEqual(sent.map(({ url, method, type, body }) => [method, url, type, body]), [
    ['POST', '/api/atlas/pages/archive', 'application/json', { projectId: 'orders', slug: 'getting-started' }],
    ['POST', '/api/atlas/pages/protect', 'application/json', { projectId: 'orders', slug: 'decisions/one-provider', pinned: false }],
    ['POST', '/api/atlas/pages/protect', 'application/json', { projectId: 'orders', slug: 'decisions/one-provider', protected: true }],
    ['POST', '/api/atlas/pages/verify', 'application/json', { projectId: 'orders', slug: 'payments/retries' }],
  ]);
});

test('a refused request keeps its status and the server\'s message', async () => {
  const conflict = 'Page payments/retries is at version 4, not 3: someone saved it meanwhile.';
  const { api } = recorder([
    { status: 409, data: { error: conflict } },
    { status: 404, data: { error: 'Page gone not found.' } },
    { status: 502, text: true },
    { offline: true },
  ]);
  const refused = (status, message) => (error) => error instanceof PageRequestError && error.status === status && error.message === message;
  await assert.rejects(api.save('orders', draftFrom({ slug: 'payments/retries', title: 'R', body: 'x', version: 3 })), refused(409, conflict));
  await assert.rejects(api.get('orders', 'gone'), refused(404, 'Page gone not found.'));
  await assert.rejects(api.list('orders'), refused(502, 'Connection error.'));
  await assert.rejects(api.list('orders'), refused(0, 'Connection error.'));
});

test('a save that comes second never writes over the first: it gets the newer page, and only "Save over it" writes', async () => {
  const draft = draftFrom({ slug: 'payments/retries', title: 'Retries', body: 'My text', version: 3 });
  const newer = { slug: 'payments/retries', version: 5, updatedBy: 'claude', body: 'Their text' };
  const { sent, api } = recorder([
    { status: 409, data: { error: 'Page payments/retries is at version 5, not 3: someone saved it meanwhile.' } },
    { status: 200, data: newer },
    { status: 409, data: { error: 'Page payments/retries is at version 6, not 5: someone saved it meanwhile.' } },
    { status: 200, data: { ...newer, version: 6 } },
    { status: 200, data: { slug: 'payments/retries', version: 7 } },
  ]);
  const first = await saveDraft(api, 'orders', draft);
  assert.deepEqual(first, { conflict: { message: 'Page payments/retries is at version 5, not 3: someone saved it meanwhile.', newer } });
  // Saving over it sends the newer version as the base: if the page moved on again, that is a conflict once more.
  const again = await saveDraft(api, 'orders', draft, { over: first.conflict.newer });
  assert.equal(again.conflict.newer.version, 6);
  assert.deepEqual(await saveDraft(api, 'orders', draft, { over: again.conflict.newer }), { saved: { slug: 'payments/retries', version: 7 } });
  assert.deepEqual(sent.map(({ method, url, body }) => `${method} ${url}${body ? ' base ' + body.baseVersion + ': ' + body.body : ''}`), [
    'POST /api/atlas/pages base 3: My text',
    'GET /api/atlas/page?project=orders&slug=payments%2Fretries',
    'POST /api/atlas/pages base 5: My text',
    'GET /api/atlas/page?project=orders&slug=payments%2Fretries',
    'POST /api/atlas/pages base 6: My text',
  ]);
  // When the newer page cannot be read, the refusal says what happened; other refusals stay errors.
  const lost = recorder([{ status: 409, data: { error: 'Page x does not exist.' } }, { status: 404, data: { error: 'Page x not found.' } }]);
  assert.deepEqual(await saveDraft(lost.api, 'orders', { ...draft, slug: 'x' }), { conflict: { message: 'Page x does not exist.', newer: null } });
  const refused = recorder([{ status: 400, data: { error: 'A page needs a title and a body.' } }]);
  await assert.rejects(saveDraft(refused.api, 'orders', draft), (error) => error.status === 400);
});

test('a save sends what the draft changed against the version it was read at, so saving over a newer one keeps the rest of it', async () => {
  const stored = {
    slug: 'payments/retries', kind: 'wiki', title: 'Retries', summary: 'How we retry', tags: ['payments'],
    relatedPaths: ['internal/pay/retry.go'], taskId: '', body: 'One\n', version: 3,
  };
  const base = draftFrom(stored);
  const draft = { ...base, body: 'One\nMine\n', tags: 'payments, mine', note: 'Add mine' };
  // The server keeps a field left out; it always takes the title and the body.
  assert.deepEqual(saveBody('orders', draft, { base }), {
    projectId: 'orders', slug: 'payments/retries', title: 'Retries', body: 'One\nMine\n', tags: ['payments', 'mine'], baseVersion: 3,
    note: 'Add mine',
  });
  // Meanwhile someone saved version 5 with another kind, title, summary, tags, task and text.
  const newer = {
    ...stored, kind: 'doc', title: 'Payment retries', summary: 'Theirs', tags: ['payments', 'theirs'], taskId: 'T-9', body: 'One\nTheirs\n', version: 5,
  };
  assert.deepEqual(changedFields(draftFrom(newer), base), ['title', 'kind', 'summary', 'tags', 'taskId', 'body']);
  const { sent, api } = recorder([{ status: 200, data: { slug: 'payments/retries', version: 6 } }]);
  assert.deepEqual(await saveDraft(api, 'orders', draft, { base, over: newer }), { saved: { slug: 'payments/retries', version: 6 } });
  // Their kind, title, summary and task stay; what the person changed (the text, the tags) replaces theirs.
  assert.deepEqual(sent[0].body, {
    projectId: 'orders', slug: 'payments/retries', title: 'Payment retries', body: 'One\nMine\n', tags: ['payments', 'mine'], baseVersion: 5,
    note: 'Add mine',
  });
  // A title the person changed is the person's; a text the person left is theirs.
  assert.deepEqual(saveBody('orders', { ...base, title: 'Retry rules' }, { base, newer }), {
    projectId: 'orders', slug: 'payments/retries', title: 'Retry rules', body: 'One\nTheirs\n', baseVersion: 3, note: '',
  });
});

const parts = bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import RichMarkdown from './src/knowledge/RichMarkdown.jsx';
import PageReader from './src/knowledge/PageReader.jsx';
import PageEditor, { ConflictPanel, SaveOverPreview, taskItems } from './src/knowledge/PageEditor.jsx';
import PageTree from './src/knowledge/PageTree.jsx';
import PageHistory, { PageDiff } from './src/knowledge/PageHistory.jsx';
import RecentChanges from './src/knowledge/RecentChanges.jsx';
import WikiPage, { firstPageCall } from './src/knowledge/WikiPage.jsx';
import { pageTarget } from './src/shell/pages.mjs';
export const h = React.createElement;
export const html = (node) => renderToStaticMarkup(node);
export const address = (params) => pageTarget('kb', 'orders', params).address;
export { RichMarkdown, PageReader, PageEditor, ConflictPanel, SaveOverPreview, PageTree, PageHistory, PageDiff, RecentChanges, WikiPage, firstPageCall,
  taskItems };
`);
// The text of markup, without its tags and with its entities read.
const textOf = (markup) =>
  markup
    .replace(/<[^>]+>/g, ' ')
    .replace(/&quot;/g, '"')
    .replace(/&#x27;/g, "'")
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&amp;/g, '&')
    .replace(/\s+/g, ' ')
    .trim();
const nothing = () => {};
const members = [
  { name: 'Ada', kind: 'human' },
  { name: 'claude', kind: 'agent' },
];
const summaries = [
  page('payments/retries', { title: 'Payment retries' }),
  page('payments/overview', { title: 'Payments overview' }),
  page('getting-started', { title: 'Getting started' }),
  page('decisions/one-provider', { title: 'One provider', pinned: true, protected: true }),
];
const retries = {
  slug: 'payments/retries',
  kind: 'wiki',
  title: 'Payment retries',
  summary: 'How we retry failed payments.',
  body: '# Payment retries\n\n## Rules\n\nSee [[payments/overview|the overview]], [[payments/refunds]] and [the code](internal/pay/retry.go).\n\n## Limits\n\nThree tries.\n',
  tags: ['payments'],
  relatedPaths: ['internal/pay/retry.go'],
  taskId: 'T-7',
  elementId: 'n-pay',
  protected: true,
  pinned: true,
  version: 3,
  createdBy: 'Ada',
  updatedBy: 'claude',
  updatedAt: '2026-12-01T10:00:00Z',
  linksTo: ['payments/overview'],
  linkedBy: ['getting-started'],
  revisions: [
    { version: 3, author: 'claude', note: 'Add the limits', createdAt: '2026-12-01T10:00:00Z' },
    { version: 2, author: 'Ada', note: '', createdAt: '2026-11-30T10:00:00Z' },
    { version: 1, author: 'Ada', note: 'First version', createdAt: '2026-11-29T10:00:00Z' },
  ],
  revisionCount: 3,
  drift: { status: 'drifted', commitsBehind: 2 },
};
// Tasks carry their name as label, as the project document has them (internal/team/tasks.go).
const project = { tasks: [{ id: 'T-7', label: 'Retry failed payments' }], nodes: [{ id: 'n-pay', label: 'Payments' }] };
// The text of a source file of the wiki, for what a render without effects cannot show.
const source = (name) => readFileSync(new URL('../src/knowledge/' + name, import.meta.url), 'utf8');

test('Markdown from agents cannot run code: raw HTML shows as text, unsafe addresses are dropped, code is escaped', async () => {
  const { h, html, RichMarkdown } = await parts;
  const body = [
    '<script>alert(1)</script>',
    '',
    'Text <img src=x onerror=alert(2)> and <a href="javascript:alert(3)">here</a>.',
    '',
    '[click](javascript:alert(4)) [data](data:text/html;base64,PHNjcmlwdD4=) ![image](javascript:alert(5)) [wiki](wiki:payments)',
    '',
    ...['', 'nosuchlanguage', 'html', 'js'].flatMap((language) => ['```' + language, '<script>alert(6)</script>', '```', '']),
    '`<b>inline</b>`',
  ].join('\n');
  const markup = html(h(RichMarkdown, { body }));
  // No element but the renderer's own: every < of the body is escaped, and no address runs code.
  assert.doesNotMatch(markup, /<(script|img[^>]*onerror|a href="javascript)/i);
  assert.doesNotMatch(markup, /(href|src)="\s*(javascript|data):/i);
  assert.doesNotMatch(markup, /<b>inline/);
  assert.match(markup, /&lt;script&gt;alert\(1\)&lt;\/script&gt;/, 'raw HTML is shown as text');
  assert.match(markup, /Text &lt;img src=x onerror=alert\(2\)&gt; and &lt;a href=&quot;javascript:alert\(3\)&quot;&gt;here/);
  assert.equal(markup.match(/<div class="at-codeblock">/g)?.length, 4, 'every code block is there, escaped');
  assert.match(markup, /<a>click<\/a> <a>data<\/a> <img alt="image"\/>/, 'an unsafe address is dropped, the text stays');
  assert.match(markup, /<a>wiki<\/a>/, 'outside the wiki, wiki: is not an address either');
});

test('the reader\'s headings carry the ids of the outline, so the outline\'s links find them', async () => {
  const { h, html, RichMarkdown } = await parts;
  const body = [
    '# Title', '## Rules', 'Text', '### The `retry` loop', '## Rules', '## See [the overview](wiki:payments/overview) and [[guide|the guide]]',
    '## **Bold** move', '```', '## Not a heading', '```', 'Setext heading', '---', '#### Too deep', '## Fish &amp; chips \\& more',
  ].join('\n');
  const ids = [...html(h(RichMarkdown, { body, wikiLinks: true })).matchAll(/<h[23] id="([^"]*)"/g)].map(([, id]) => id);
  assert.deepEqual(ids, outline(body, { wikiLinks: true }).map((heading) => heading.id));
  assert.deepEqual(ids, ['rules', 'the-retry-loop', 'rules-1', 'see-the-overview-and-the-guide', 'bold-move', 'setext-heading', 'fish-chips-more']);
});

test('wiki links go to onLink with wiki: addresses; other sites open in a new tab', async () => {
  const { h, html, RichMarkdown } = await parts;
  const seen = [];
  const onLink = ({ href, children }) => {
    seen.push(href);
    return h('a', { 'data-page': href.replace(/^wiki:/, '') }, children);
  };
  const body = 'See [[payments/retries|retries]], [[Guide]], [the overview](wiki:payments/overview#rules), [notes](notes/today) and `[[code]]`.\n\n[site](https://example.com) [mail](mailto:a@b.c) [top](#rules)';
  const markup = html(h(RichMarkdown, { body, wikiLinks: true, onLink }));
  assert.deepEqual(seen, ['wiki:payments/retries', 'wiki:guide', 'wiki:payments/overview#rules', 'notes/today']);
  assert.match(markup, /<a data-page="payments\/retries">retries<\/a>/);
  assert.match(markup, /<a data-page="guide">Guide<\/a>/);
  assert.match(markup, /<code>\[\[code\]\]<\/code>/, 'code keeps its brackets');
  assert.match(markup, /<a href="https:\/\/example.com" target="_blank" rel="noreferrer">site<\/a>/);
  assert.match(markup, /<a href="mailto:a@b.c" target="_blank" rel="noreferrer">mail<\/a>/);
  assert.match(markup, /<a href="#rules">top<\/a>/);
  // The repository's documents have no wiki links: the brackets stay text and onLink gets relative paths only.
  seen.length = 0;
  const plain = html(h(RichMarkdown, { body, onLink }));
  assert.deepEqual(seen, ['notes/today']);
  assert.match(plain, /\[\[payments\/retries\|retries\]\]/);
});

test('callouts, code blocks and Mermaid diagrams render as the repository\'s documents always did', async () => {
  const { h, html, RichMarkdown } = await parts;
  const markup = html(h(RichMarkdown, { body: '> [!WARNING]\n> Mind the limit.\n\n> Plain quote\n\n```go\nfunc main() {}\n```\n\n```mermaid\ngraph TD; A-->B\n```' }));
  assert.match(markup, /<div class="at-callout at-callout-warning"><div class="at-callout-title"><svg[^>]*>.*?<\/svg><span>Warning<\/span><\/div><div class="at-callout-body">\s*<p>Mind the limit.<\/p>\s*<\/div><\/div>/);
  assert.match(markup, /<blockquote>\s*<p>Plain quote<\/p>\s*<\/blockquote>/);
  assert.match(markup, /<div class="at-codeblock"><div class="at-codeblock-head"><span>go<\/span><button type="button" class="at-codeblock-copy">/);
  assert.match(markup, /<pre><code class="language-go"><span class="hljs-function"><span class="hljs-keyword">func<\/span>/);
  assert.match(markup, /<div class="at-mmd-inline">/);
  assert.doesNotMatch(markup, /node=|\[object Object\]/, 'no prop of the parser reaches the page');
});

function readerOf(parts, page, extra = {}) {
  const { h, html, PageReader, address } = parts;
  return html(h(PageReader, {
    page, pages: summaries, project, members, dark: false, address, open: nothing, onEdit: nothing, onHistory: nothing,
    act: nothing, working: false, heading: '', openTask: nothing, openElement: nothing, ...extra,
  }));
}

test('the reader shows what is known of a page: who changed it, its marks, drift, task, element and tags', async () => {
  const markup = readerOf(await parts, retries);
  const words = textOf(markup);
  assert.match(markup, /<h2 id="kb-page-title" class="kb-page-title" tabindex="-1">Payment retries<\/h2>/);
  assert.doesNotMatch(markup, /<h1>Payment retries<\/h1>/, 'the body does not repeat the title');
  assert.match(words, /Wiki page Version 3 Changed by claude agent/);
  // The page's own marks: "Pinned page" is a key of its own, apart from the memory page's group "Pinned".
  assert.match(words, /Pinned page Protected/);
  assert.match(words, /2 commits since it was checked against the code Verify/);
  assert.match(words, /T-7 Retry failed payments Payments payments/);
  assert.match(words, /How we retry failed payments\./);
  // The owner edits a protected page here; the page says agents cannot.
  assert.match(markup, /<button type="button" class="btn small primary"><svg[^>]*>.*?<\/svg> Edit<\/button>/);
  assert.match(words, /Agents cannot change this page; you can\./);
  // Without drift, marks or links there is less to say.
  const plain = textOf(readerOf(await parts, { ...retries, protected: false, pinned: false, drift: { status: 'fresh', commitsBehind: 0 }, taskId: '', elementId: '', tags: [] }));
  assert.doesNotMatch(plain, /Pinned|Protected|commits since|Agents cannot|T-7/);
});

test('in the reader wiki links open pages in place, a link to a missing page offers to create it', async () => {
  const markup = readerOf(await parts, retries);
  assert.match(markup, /<a href="\/\?project=orders&amp;page=kb&amp;slug=payments%2Foverview">the overview<\/a>/);
  assert.match(markup, /<a href="\/\?project=orders&amp;page=kb&amp;view=new&amp;slug=payments%2Frefunds" class="kb-missing" title="No page payments\/refunds yet. Create this page.">payments\/refunds<\/a>/);
  assert.match(markup, /<span class="kb-link-off" title="internal\/pay\/retry.go">the code<\/span>/, 'a file of the repository is not a page');
  const withScenario = readerOf(await parts, {
    ...retries, body: '[Scenario](/?project=orders&page=system#w-pay?message=request)',
  });
  assert.match(withScenario,
    /<a href="\/\?project=orders&amp;page=system#w-pay\?message=request">Scenario<\/a>/);
  // The rail: the outline, the pages that link here, the pages it links to (the missing one to create), the code.
  const rail = textOf(markup.slice(markup.indexOf('<aside class="kb-rail"')));
  assert.equal(rail, 'On this page Rules Limits Linked from Getting started Links to Payments overview payments/refunds Create this page Related code internal/pay/retry.go');
  // While the catalog loads no link is marked missing.
  assert.doesNotMatch(readerOf(await parts, retries, { pages: null }), /kb-missing/);
});

test('the editor of a protected page says agents cannot change it, and keeps the slug', async () => {
  const { h, html, PageEditor } = await parts;
  const props = { pid: 'orders', pages: summaries, project, members, dark: false, onLink: () => undefined, onSaved: nothing,
    onCancel: nothing, onDirty: nothing, leaving: null, onLeave: nothing, onStay: nothing };
  const markup = html(h(PageEditor, { ...props, page: retries }));
  const words = textOf(markup);
  assert.match(words, /^Edit “Payment retries” This page is protected: agents cannot change it\. You can, as its owner\./);
  assert.match(markup, /<code class="kb-slug">payments\/retries<\/code>/, 'a stored page keeps its slug');
  assert.match(markup, /<textarea[^>]*class="kb-body-input"[^>]*>\n?# Payment retries/);
  assert.match(markup, /<button type="submit" class="btn small primary">/);
  assert.match(words, /Ctrl\+Enter or ⌘\+Enter saves/);
  assert.match(words, /Preview .*Rules/, 'the preview shows the text as the page will');
  // A new page from a link to a missing one: its slug and a title from it, nothing wrong yet.
  const fresh = html(h(PageEditor, { ...props, page: null, initial: { slug: 'payments/refunds', title: 'Refunds' } }));
  assert.match(fresh, /<input[^>]*value="Refunds"/);
  assert.match(fresh, /<input[^>]*value="payments\/refunds"/);
  assert.doesNotMatch(fresh, /kb-field-problem/);
  // A slug that is taken says so at once; an empty title waits for the first save.
  const taken = html(h(PageEditor, { ...props, page: null, initial: { slug: 'payments/overview', title: '' } }));
  assert.match(textOf(taken), /A page with this slug exists already\./);
  assert.doesNotMatch(textOf(taken), /Give the page a title/);
  // A text over 512 KiB cannot be saved, and the editor says how to split it.
  const huge = html(h(PageEditor, { ...props, page: { ...retries, body: 'x'.repeat(600 * 1024) } }));
  assert.match(huge, /class="kb-size over"/);
  assert.match(textOf(huge), /The text has 600 KiB; a page holds at most 512 KiB\. Split it into pages linked with \[\[slug\]\]\./);
});

const editorOf = (parts, extra) =>
  parts.html(parts.h(parts.PageEditor, {
    pid: 'orders', pages: summaries, project, members, dark: false, onLink: () => undefined, onSaved: nothing, onCancel: nothing,
    onDirty: nothing, leaving: null, onLeave: nothing, onStay: nothing, page: retries, ...extra,
  }));

test('the editor picks the kind with a switch and the linked task from a menu, never a native select', async () => {
  const markup = editorOf(await parts);
  assert.doesNotMatch(markup, /<select|<datalist/);
  assert.match(markup, /<div class="kb-kinds kb-field-kinds" role="group" aria-labelledby="[^"]+"><button type="button" class="kb-kind" aria-pressed="true">Wiki page<\/button><button type="button" class="kb-kind" aria-pressed="false">Document<\/button><\/div>/);
  assert.match(markup, /<button type="button" class="kb-picker" aria-haspopup="menu" aria-expanded="false"/);
  assert.match(textOf(markup), /Linked task T-7 Retry failed payments/);
  assert.match(textOf(editorOf(await parts, { page: { ...retries, taskId: '' } })), /Linked task No linked task/);
  // A kind from a newer server shows as it is, and stays a choice.
  assert.match(editorOf(await parts, { page: { ...retries, kind: 'runbook' } }), /aria-pressed="false">Document<\/button><button type="button" class="kb-kind" aria-pressed="true">runbook<\/button>/);
});

test('a conflict says who saved which version, what that version changed, and what saving over it writes', async () => {
  const { h, html, ConflictPanel } = await parts;
  const base = draftFrom(retries);
  const newer = {
    ...retries, version: 4, updatedBy: 'Ada', updatedAt: '2026-12-02T10:00:00Z', summary: 'Theirs', tags: ['payments', 'theirs'],
    revisions: [{ version: 4, author: 'Ada', note: 'Tidy the summary', createdAt: '2026-12-02T10:00:00Z' }],
  };
  const props = { base, draft: { ...base, body: retries.body + 'Mine\n' }, members, creating: false, showNewer: false, onToggle: nothing,
    onSaveOver: nothing, disabled: false };
  const words = textOf(html(h(ConflictPanel, { ...props, conflict: { message: 'Page payments/retries is at version 4, not 3.', newer } })));
  assert.match(words, /^Someone saved this page meanwhile\. Version 4 · \S+ Ada .*· Tidy the summary/);
  assert.match(words, /The newer version changed: Summary and Tags\./);
  assert.match(words, /Saving over it writes only your changes: Text\./);
  assert.match(words, /Show the newer version Save over it$/);
  // When the newer page cannot be read, the server's message says what happened, and there is nothing to save over.
  const lost = textOf(html(h(ConflictPanel, { ...props, conflict: { message: 'Page payments/retries not found.', newer: null } })));
  assert.equal(lost, 'Someone saved this page meanwhile. Page payments/retries not found.');
});

test('the newer version beside the draft shows what saving over it writes: nothing of the text the draft left alone', async () => {
  const { h, html, SaveOverPreview } = await parts;
  const base = draftFrom({ ...retries, body: 'One\n' });
  const newer = { ...retries, version: 4, title: 'Retry rules', body: 'One\nTheirs\n' };
  const tagsOnly = { ...base, title: 'Payment retries ', tags: 'payments, mine' };
  const kept = textOf(html(h(SaveOverPreview, { newer, draft: tagsOnly, base, body: tagsOnly.body })));
  assert.match(kept, /^What saving over version 4 changes Lines marked/, 'the title stays the newer one: no line about it');
  assert.match(kept, /0 lines added 0 lines removed The text did not change\./);
  const mine = { ...base, title: 'Retries', body: 'One\nMine\n' };
  const written = textOf(html(h(SaveOverPreview, { newer, draft: mine, base, body: mine.body })));
  assert.match(written, /^What saving over version 4 changes Its title is “Retry rules”\./);
  assert.match(written, /1 line added 1 line removed .*Removed: Theirs .*Added: Mine/);
});

test('a [[slug]] link shows the title of its page, and the slug while there is no such page', async () => {
  const body = 'See [[payments/overview]], [[payments/overview#Limits]], [[getting-started|start here]] and [[payments/refunds]].';
  const markup = readerOf(await parts, { ...retries, body });
  assert.match(markup, /<a href="\/\?project=orders&amp;page=kb&amp;slug=payments%2Foverview">Payments overview<\/a>/);
  assert.match(markup, /<a href="\/\?project=orders&amp;page=kb&amp;slug=payments%2Foverview&amp;heading=Limits">Payments overview › Limits<\/a>/);
  assert.match(markup, /slug=getting-started">start here<\/a>/, 'a label of its own stays');
  assert.match(markup, /title="No page payments\/refunds yet. Create this page.">payments\/refunds<\/a>/);
});

test('the reader shows a kind it does not know as it is, and the path above a page with a hidden separator', async () => {
  const markup = readerOf(await parts, { ...retries, kind: 'runbook' });
  assert.match(markup, /<span class="pg-chip-text">runbook<\/span>/);
  assert.match(markup, /<nav class="kb-crumbs" aria-label="Pages above this one"><span class="kb-crumb">payments<\/span><span class="kb-crumb-sep" aria-hidden="true">\/<\/span><\/nav>/);
});

test('in a wiki page raw HTML is left out; the repository documents still show it as text', async () => {
  const { h, html, RichMarkdown } = await parts;
  const body = '<script>alert(1)</script>\n\nText <b>bold</b> <img src=x onerror=alert(2)> end.';
  const wiki = html(h(RichMarkdown, { body, wikiLinks: true }));
  assert.doesNotMatch(wiki, /script|onerror|&lt;b&gt;/);
  assert.match(wiki, /<p>Text bold\s+end\.<\/p>/);
  assert.match(html(h(RichMarkdown, { body })), /&lt;script&gt;alert\(1\)&lt;\/script&gt;/);
  // The NOTE callout keeps its own word ("Uwaga" in Polish), apart from a note of the history.
  assert.match(html(h(RichMarkdown, { body: '> [!NOTE]\n> Read this.' })), /<span>Please note<\/span>/);
});

test('the diff keeps narrow columns for the numbers and caps a long run of new lines', async () => {
  const { h, html, PageDiff } = await parts;
  const after = Array.from({ length: 1000 }, (_, index) => 'line ' + (index + 1)).join('\n');
  const markup = html(h(PageDiff, { before: '', after, label: 'What version 1 changed' }));
  assert.match(markup, /<table class="kb-diff-table"><colgroup><col class="kb-diff-col-number"\/><col class="kb-diff-col-number"\/><col class="kb-diff-col-sign"\/><col\/><\/colgroup>/);
  assert.equal(markup.match(/<tr class="kb-diff-added">/g).length, 300);
  assert.match(textOf(markup), /line 300 Show 700 more lines$/);
});

test('the editor asks before leaving text that is not saved, inline', async () => {
  const { h, html, PageEditor } = await parts;
  const markup = html(h(PageEditor, { pid: 'orders', page: retries, pages: summaries, project, members, onLink: () => undefined,
    onSaved: nothing, onCancel: nothing, onDirty: nothing, leaving: nothing, onLeave: nothing, onStay: nothing }));
  assert.match(markup, /<div class="kb-alert warn kb-confirm" role="alert"><span>The changes to this page are not saved\. Leave without saving them\?<\/span>/);
  assert.match(textOf(markup), /Leave without saving Continue editing/);
});

test('the tree: pinned pages first, folders for paths without a page, the page shown selected and in the tab order', async () => {
  const { h, html, PageTree, address } = await parts;
  // By name "Payment retries" comes before "Payments overview"; pinned, the overview comes first.
  const pages = summaries.map((item) => (item.slug === 'payments/overview' ? { ...item, pinned: true } : item));
  const markup = html(h(PageTree, { pages, error: '', current: 'payments/retries', kind: 'all', onKind: nothing,
    query: '', onQuery: nothing, address, open: nothing, onNew: nothing }));
  const rows = [...markup.matchAll(/<div role="treeitem" data-slug="([^"]+)" aria-level="(\d)"(?: aria-expanded="(true|false)")? aria-selected="(true|false)" tabindex="(-?\d)"/g)]
    .map(([, slug, level, expanded, selected, tab]) => [slug, level, expanded ?? '-', selected, tab].join(' '));
  assert.deepEqual(rows, [
    'decisions 1 true false -1',
    'decisions/one-provider 2 - false -1',
    'getting-started 1 - false -1',
    'payments 1 true false -1',
    'payments/overview 2 - false -1',
    'payments/retries 2 - true 0',
  ]);
  assert.match(markup, /<div class="kb-tree-list" role="tree" aria-label="Pages">/);
  assert.match(textOf(markup), /All Wiki Docs New page/);
  assert.match(markup, /<a class="kb-tree-label" href="\/\?project=orders&amp;page=kb&amp;slug=payments%2Fretries" tabindex="-1" title="payments\/retries">Payment retries<\/a>/);
  // A folder is not a page: no address.
  assert.match(markup, /<a class="kb-tree-label" tabindex="-1" title="payments">payments<\/a>/);
  // Each item is named by its title, with its marks.
  const names = [...markup.matchAll(/<div role="treeitem" data-slug="([^"]+)"[^>]* aria-label="([^"]*)"/g)].map(([, slug, name]) => `${slug}: ${name}`);
  assert.deepEqual(names, [
    'decisions: decisions',
    'decisions/one-provider: One provider, pinned, protected',
    'getting-started: Getting started',
    'payments: payments',
    'payments/overview: Payments overview, pinned',
    'payments/retries: Payment retries',
  ]);
  const searched = textOf(html(h(PageTree, { pages: summaries, error: '', current: '', kind: 'all', onKind: nothing,
    query: 'zzz', onQuery: nothing, address, open: nothing, onNew: nothing })));
  assert.match(searched, /No page matches “zzz”\./);
});

test('the change log names who saved what and when, agents marked, newest first as the server gives it', async () => {
  const { h, html, RecentChanges, address } = await parts;
  const changes = [
    { slug: 'payments/retries', kind: 'wiki', title: 'Payment retries', version: 3, author: 'claude', note: 'Add the limits', createdAt: '2026-12-01T10:00:00Z' },
    { slug: 'getting-started', kind: 'wiki', title: 'Getting started', version: 1, author: 'Ada', createdAt: '2026-11-29T10:00:00Z' },
  ];
  const markup = html(h(RecentChanges, { pid: 'orders', members, address, open: nothing, initial: changes }));
  // The time is relative to now: it is left out of the comparison, its exact moment checked apart.
  const items = [...markup.matchAll(/<li class="kb-change">(.*?)<\/li>/g)].map(([, item]) => textOf(item.replace(/<time[^>]*>.*?<\/time>/g, '')));
  assert.equal(items.length, 2);
  assert.match(items[0], /^claude agent Payment retries payments\/retries Add the limits Version 3$/);
  assert.match(items[1], /^\S+ Ada Getting started getting-started Created$/, 'a person has the initials of the name');
  assert.match(markup, /<time class="kb-when" dateTime="2026-12-01T10:00:00Z"/i);
  assert.match(markup, /href="\/\?project=orders&amp;page=kb&amp;slug=payments%2Fretries&amp;version=3"/);
});

test('a diff shows removed and added lines with their numbers and folds what did not change', async () => {
  const { h, html, PageDiff } = await parts;
  const before = Array.from({ length: 20 }, (_, index) => `line ${index + 1}`).join('\n');
  const markup = html(h(PageDiff, { before, after: before.replace('line 10', 'line ten'), label: 'What changed' }));
  assert.match(textOf(markup), /^1 line added 1 line removed Show 6 unchanged lines 7 7 line 7/);
  assert.match(markup, /<tr class="kb-diff-removed"><td class="kb-diff-number">10<\/td><td class="kb-diff-number"><\/td><td class="kb-diff-sign" aria-hidden="true">−<\/td><td class="kb-diff-text"><span class="kb-sr">Removed: <\/span>line 10<\/td><\/tr>/);
  assert.match(markup, /<tr class="kb-diff-added"><td class="kb-diff-number"><\/td><td class="kb-diff-number">10<\/td><td class="kb-diff-sign" aria-hidden="true">\+<\/td><td class="kb-diff-text"><span class="kb-sr">Added: <\/span>line ten<\/td><\/tr>/);
  assert.match(textOf(html(h(PageDiff, { before: 'a\nb', after: 'a\nb', label: 'x' }))), /The text did not change\./);
});

test('the history lists the versions with their authors and notes, the chosen one marked', async () => {
  const { h, html, PageHistory, address } = await parts;
  const markup = html(h(PageHistory, { pid: 'orders', page: retries, version: 2, members, address, open: nothing, onLink: () => undefined,
    onRestored: nothing, onStale: nothing, working: false, setWorking: nothing }));
  const words = textOf(markup);
  assert.match(words, /^Back to the page History of Payment retries 3 versions/);
  assert.match(markup, /<a href="\/\?project=orders&amp;page=kb&amp;slug=payments%2Fretries&amp;version=2" class="kb-revision selected" aria-current="true">/);
  assert.match(words, /Version 3 .*claude agent Add the limits/);
  assert.match(words, /Restore this version/, 'an older version can be restored');
  assert.doesNotMatch(textOf(html(h(PageHistory, { pid: 'orders', page: retries, version: 0, members, address, open: nothing,
    onLink: () => undefined, onRestored: nothing, onStale: nothing, working: false, setWorking: nothing }))), /Restore this version/, 'the newest is the page');
});

test('the menu of the linked task offers every task by its ID and name, the chosen one first, and draws the first matches', async () => {
  const { taskItems } = await parts;
  const tasks = Array.from({ length: 300 }, (_, index) => ({ id: 'T-' + index, label: 'Task ' + index, status: index % 3 ? 'todo' : 'done' }));
  const items = taskItems(tasks, 'T-0');
  assert.equal(items.length, 301, 'none, then every task: the menu draws the first matches and searches the rest');
  const row = (item) => [item.id, item.label, item.checked, item.section || ''];
  assert.deepEqual(items.slice(0, 3).map(row), [
    ['', 'No linked task', false, ''],
    ['T-0', 'T-0 Task 0', true, ''],
    ['T-1', 'T-1 Task 1', false, 'Open tasks'],
  ], 'the chosen task right under None, wherever it is in the project');
  assert.equal(items.filter((item) => item.id === 'T-0').length, 1);
  const sections = [...new Set(items.slice(2).map((item) => item.section))];
  assert.deepEqual(sections, ['Open tasks', 'Closed tasks'], 'the open tasks, then the closed ones');
  // A chosen task that is gone stays chosen, by its ID.
  assert.deepEqual(row(taskItems(tasks, 'T-999')[1]), ['T-999', 'T-999', true, '']);
  assert.equal(taskItems(tasks, '')[0].checked, true);
  // The shared Menu draws the first matches of the search, as the task pickers do.
  assert.match(source('PageEditor.jsx'), /<Menu[\s\S]*?limit=\{TASK_CHOICES\}[\s\S]*?\/>/);
  assert.match(readFileSync(new URL('../src/knowledge/NoteForm.jsx', import.meta.url), 'utf8'), /limit=\{menu === 'task' \? TASK_CHOICES : 0\}/);
});

test('the reader opens a linked task or map element that exists, names an arrow by its ends, and shows a gone one as text', async () => {
  const loaded = await parts;
  const map = { ...project, nodes: [...project.nodes, { id: 'n-ok', label: 'Paid' }], edges: [{ id: 'e-paid', source: 'n-pay', target: 'n-ok' }] };
  const edge = readerOf(loaded, { ...retries, elementId: 'e-paid' }, { project: map });
  assert.match(edge, /<button type="button" class="kb-linked" title="Show in the System"><svg[^>]*>.*?<\/svg><span class="kb-linked-name">Payments → Paid<\/span><\/button>/);
  const gone = readerOf(loaded, { ...retries, taskId: 'T-99', elementId: 'n-gone' });
  assert.doesNotMatch(gone, /<button type="button" class="kb-linked"/, 'nothing gone opens');
  assert.match(gone, /<span class="kb-linked gone" title="This task no longer exists\."><svg[^>]*>.*?<\/svg><span class="kb-linked-id">T-99<\/span><\/span>/);
  assert.match(gone, /<span class="kb-linked gone" title="This element is not on the current map\."><svg[^>]*>.*?<\/svg><span class="kb-linked-name">n-gone<\/span><\/span>/);
});

test('pinning a page is a key of the wiki of its own, apart from the Pin of the pull requests', () => {
  const reader = source('PageReader.jsx');
  assert.match(reader, /t\('Pin the page'\)/);
  assert.doesNotMatch(reader, /t\('Pin'\)/);
  const polish = JSON.parse(readFileSync(new URL('../locales/pl.json', import.meta.url), 'utf8'));
  assert.equal(polish['Pin the page'], 'Przypnij stronę');
});

test('a new callback of the app neither parses a page again nor mounts its links, code and diagrams anew', () => {
  // The components of the Markdown depend on the theme only; a link reads the newest onLink through a ref.
  const markdown = source('RichMarkdown.jsx');
  assert.match(markdown, /const link = useRef\(onLink\);\s*link\.current = onLink;/);
  assert.match(markdown, /const own = link\.current\?\.\(\{ href, title, children \}\);/);
  assert.match(markdown, /\}\),\s*\[dark\],\s*\);/);
  // The wiki's go keeps its identity from render to render: it calls the app's newest openPage through a ref, so
  // the links of a page (and the memo of its Markdown) hold while the app renders again.
  const wiki = source('WikiPage.jsx');
  const go = wiki.slice(wiki.indexOf('const go = useCallback('), wiki.indexOf('const onDirty'));
  assert.match(go, /latest\.current\.openPage\('kb', target\);/);
  assert.match(go, /\},\s*\[\],\s*\);\s*$/);
});

test('a refused restore says why above the history, which comes back with the focus on its title', () => {
  const history = source('PageHistory.jsx');
  assert.match(history, /if \(failure\.status === 409\) onStale\(t\('Someone saved this page meanwhile\. Here is its newest history: restore again if you still want to\.'\)\);/);
  const wiki = source('WikiPage.jsx');
  const start = wiki.indexOf('onStale={');
  const stale = wiki.slice(start, wiki.indexOf('working={working}', start));
  assert.match(stale, /setActionError\(message\);/);
  assert.match(stale, /focusNext\.current = 'always';/);
  assert.match(stale, /setWrites\(\(count\) => count \+ 1\);/);
});

test('the wiki reads its catalog again on each move and when the tab comes back, keeping it when nothing changed', () => {
  const wiki = source('WikiPage.jsx');
  assert.match(wiki, /useEffect\(\(\) => listenForWake\(\(\) => setWakes\(\(count\) => count \+ 1\)\), \[\]\);/);
  const effect = wiki.slice(wiki.indexOf('pagesApi.list(pid)'), wiki.indexOf('const pages = '));
  assert.match(effect, /setCatalog\(\(current\) => nextCatalog\(current, pid, \{ pages \}\)\)/);
  assert.match(effect, /setCatalog\(\(current\) => nextCatalog\(current, pid, \{ error: error\.message \}\)\)/);
  assert.match(effect, /\[pid, writes, where, wakes\]/);
});

test('a new page saves every field; one saved under the slug of an archived page says it brought that page back', async () => {
  const draft = draftFrom({ slug: 'old/notes', title: 'Notes', body: 'New text' });
  const { sent, api } = recorder([
    { status: 200, data: { slug: 'old/notes', version: 5 } },
    { status: 200, data: { slug: 'fresh', version: 1 } },
    { status: 200, data: { slug: 'old/notes', version: 6 } },
  ]);
  assert.deepEqual(await saveDraft(api, 'orders', draft), { saved: { slug: 'old/notes', version: 5 }, revived: true });
  assert.deepEqual(await saveDraft(api, 'orders', { ...draft, slug: 'fresh' }), { saved: { slug: 'fresh', version: 1 } });
  // A save of a page read at a version continues it: nothing to say.
  assert.deepEqual(await saveDraft(api, 'orders', { ...draft, baseVersion: 5 }), { saved: { slug: 'old/notes', version: 6 } });
  // Every field of the new page goes, so nothing of the archived page stays unseen.
  assert.deepEqual(Object.keys(sent[0].body).sort(), ['baseVersion', 'body', 'kind', 'note', 'projectId', 'relatedPaths', 'slug', 'summary', 'tags', 'taskId', 'title']);
  const editor = source('PageEditor.jsx');
  assert.match(editor, /saveDraft\(pagesApi, pid, draft, \{ base: creating \? null : base, over \}\)/);
  assert.match(editor, /onSaved\(result\.saved\.slug, Boolean\(result\.revived\)\);/);
  assert.match(source('WikiPage.jsx'), /t\('The slug \{slug\} belonged to an archived page: saving brought it back, and its earlier versions are in its history\.', \{ slug: target \}\)/);
});

test('a catalog that cannot be read offers "Try again", in the tree and in place of the page', async () => {
  const { h, html, PageTree, address } = await parts;
  const markup = html(h(PageTree, { pages: null, error: 'Connection error.', current: '', kind: 'all', onKind: nothing, query: '',
    onQuery: nothing, address, open: nothing, onNew: nothing, onRetry: nothing }));
  assert.match(markup, /<div class="kb-alert danger" role="alert"><span>Connection error\.<\/span><button type="button" class="btn small">Try again<\/button><\/div>/);
  assert.doesNotMatch(markup, /Loading the pages/);
  const wiki = source('WikiPage.jsx');
  const loading = wiki.slice(wiki.indexOf("} else if (mode === 'loading') {"), wiki.indexOf("} else if (mode === 'new' ||"));
  assert.match(loading, /<ReadError error=\{catalog\.error\} onRetry=\{retry\} \/>/);
  assert.match(wiki, /onRetry=\{retry\}\s*\/>\s*<\/div>\s*<\/aside>/, 'the tree gets the same');
});

test('an empty wiki says what the wiki is and gives the exact call an agent makes to write a page', async () => {
  const { firstPageCall } = await parts;
  const call = JSON.parse(firstPageCall('orders'));
  assert.deepEqual(call, {
    name: 'wiki',
    arguments: {
      project_id: 'orders', action: 'save', slug: 'architecture/overview', kind: 'wiki', title: 'Architecture overview',
      content: '# Architecture overview\n\nHow the parts of the system fit together, and why.', base_version: 0, note: 'First version',
    },
  });
  // The tool takes exactly these arguments (internal/mcp/atlas_tools.go).
  const tools = readFileSync(new URL('../internal/mcp/atlas_tools.go', import.meta.url), 'utf8');
  const wiki = tools.slice(tools.indexOf('"name": "wiki"'), tools.indexOf('"required"', tools.indexOf('"name": "wiki"')));
  for (const name of Object.keys(call.arguments)) assert.match(wiki, new RegExp(`"${name}": \\{`), name);
});
