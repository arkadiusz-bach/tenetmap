import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { translator } from '../src/i18n.mjs';
import { anchorMatchName, hitKindName, hitSubtitle, hitTarget } from '../src/atlas/searchHits.mjs';

// The hits of "Search code and knowledge" (GlobalSearchModal): where each leads and how it is named. The server
// emits five kinds of hits (internal/atlas: the search rows it writes, and the files and symbols it adds).
const HITS = {
  artifact: { entityType: 'artifact', entityId: 'deps-internal', title: 'Dependency graph', subtitle: 'reactflow v3 · deps-internal',
    meta: { id: 'art-1', slug: 'deps-internal', kind: 'reactflow', version: 3 } },
  memory: { entityType: 'memory', entityId: 'mem-7', title: 'Ledger first', subtitle: 'long_term · architecture',
    meta: { id: 'mem-7', scope: 'long_term', category: 'architecture', status: 'active' } },
  page: { entityType: 'page', entityId: 'payments/retries', title: 'Payment retries', subtitle: 'wiki · payments/retries',
    meta: { slug: 'payments/retries', kind: 'wiki', version: 4 } },
  file: { entityType: 'file', entityId: 'internal/pay/retry.go', title: 'internal/pay/retry.go', subtitle: 'go · 120 lines',
    meta: { path: 'internal/pay/retry.go', branch: 'main', language: 'go', lineCount: 120, sha: 'abc' } },
  symbol: { entityType: 'symbol', entityId: 'internal/pay/retry.go::Retry:12', title: 'Retry', subtitle: 'func · internal/pay/retry.go:12',
    meta: { filePath: 'internal/pay/retry.go', branch: 'main', kind: 'func', startLine: 12, endLine: 30 } },
};

test('each kind of hit leads to its page, a wiki page to the Wiki with its slug, a symbol to the code', () => {
  assert.deepEqual(hitTarget(HITS.artifact), { page: 'atlas-artifacts', artifact: 'deps-internal' });
  assert.deepEqual(hitTarget(HITS.memory), { page: 'atlas-memory' });
  assert.deepEqual(hitTarget(HITS.page), { page: 'kb', params: { slug: 'payments/retries' } });
  assert.deepEqual(hitTarget(HITS.file), { page: 'atlas-tree', path: 'internal/pay/retry.go' });
  assert.deepEqual(hitTarget(HITS.symbol), { code: { path: 'internal/pay/retry.go', startLine: 12, symbol: 'Retry' } });
  assert.deepEqual(hitTarget({ ...HITS.page, meta: undefined }), { page: 'kb', params: { slug: 'payments/retries' } }, 'the slug is the id too');
  assert.equal(hitTarget({ ...HITS.symbol, meta: {} }), null, 'a symbol without its file leads nowhere');
  assert.equal(hitTarget({ entityType: 'runbook', entityId: 'x' }), null);
  assert.equal(hitTarget(null), null);
});

test('every kind of hit the server writes leads somewhere: a new kind cannot fall through unseen', () => {
  const sources = ['store.go', 'pages.go'].map((name) => readFileSync(new URL('../internal/atlas/' + name, import.meta.url), 'utf8')).join('\n');
  const kinds = new Set([
    ...[...sources.matchAll(/upsertFTSExec\(ctx, [^,]+, "(\w+)"/g)].map(([, kind]) => kind),
    ...[...sources.matchAll(/entityType: "(\w+)"/g)].map(([, kind]) => kind),
    ...[...sources.matchAll(/EntityType: +"(\w+)"/g)].map(([, kind]) => kind),
  ]);
  assert.deepEqual([...kinds].sort(), Object.keys(HITS).sort());
  for (const kind of kinds) assert.ok(hitTarget(HITS[kind]), kind);
  // The type's comment names them all.
  assert.match(sources, /EntityType string +`json:"entityType"` \/\/ artifact \| memory \| page \| symbol \| file/);
});

test('a hit is named by its kind and a line of what it is, in the words of the catalog, not the data keys', () => {
  assert.deepEqual(Object.values(HITS).map(hitKindName), ['Artifact', 'Memory note', 'Wiki page', 'File', 'Symbol']);
  assert.equal(hitKindName({ ...HITS.page, meta: { ...HITS.page.meta, kind: 'doc' } }), 'Document');
  assert.equal(hitKindName({ entityType: 'runbook' }), 'runbook', 'a kind of a newer server as it is');
  assert.deepEqual(Object.values(HITS).map(hitSubtitle), [
    'React Flow · version 3 · deps-internal',
    'Long-term · Architecture',
    'payments/retries',
    'go · 120 lines',
    'func · internal/pay/retry.go:12',
  ]);
  assert.equal(hitSubtitle({ entityType: 'memory', subtitle: 'long_term · architecture' }), 'long_term · architecture', 'without meta the server\'s line');
  // An anchor a change touched: the change was in the anchored path, or in a file it imports.
  assert.equal(anchorMatchName('direct'), 'Direct');
  assert.equal(anchorMatchName('importer'), 'Through an import');
  assert.equal(anchorMatchName('other'), 'other');
  const pl = translator('pl');
  assert.equal(pl.t('Artifact'), 'Artefakt');
  assert.equal(pl.t('Through an import'), 'Przez import');
});

test('the search names its hits through the labels and the app routes them through hitTarget', () => {
  const views = readFileSync(new URL('../src/atlas/AtlasViews.jsx', import.meta.url), 'utf8');
  assert.match(views, /<span className="at-badge">\{hitKindName\(h\)\}<\/span>/);
  assert.match(views, /<div className="at-mono-note">\{hitSubtitle\(h\)\}<\/div>/);
  assert.match(views, /<span className="at-badge warn">\{anchorMatchName\(a\.match\)\}<\/span>/);
  const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
  const route = app.slice(app.indexOf('onSelectHit={(hit) => {'), app.indexOf('<CodeSliceDrawer'));
  assert.match(route, /const target = hitTarget\(hit\);/);
  assert.match(route, /navigate\(target\.page, target\.params\)/);
  assert.doesNotMatch(route, /entityType ===/, 'no branch of its own that a new kind could miss');
});
