// The hits of "Search code and knowledge" (GlobalSearchModal in AtlasViews.jsx): where a chosen hit leads, and the
// words that name it. The server emits five kinds (internal/atlas, SearchHit): artifact, memory, page, file and
// symbol, each with its meta. Tested in tests/searchHits.test.mjs, against the kinds the server writes.
import { t, tn } from '../i18n.mjs';
import { artifactKindName, categoryName, scopeFilterName } from '../knowledge/notes.mjs';

// Where a hit leads: {page, params?} a page of the app (with artifact: the slug to open on the Artifacts page, path:
// the file to open in the code tree), {code: {path, startLine, symbol}} the code drawer, or null for a hit that
// leads nowhere (a symbol without its file, a kind the app does not know).
export function hitTarget(hit) {
  const meta = hit?.meta || {};
  switch (hit?.entityType) {
    case 'artifact':
      return { page: 'atlas-artifacts', artifact: meta.slug || hit.entityId };
    case 'memory':
      return { page: 'atlas-memory' };
    case 'page':
      return { page: 'kb', params: { slug: meta.slug || hit.entityId } };
    case 'file':
      return { page: 'atlas-tree', path: meta.path || hit.entityId };
    case 'symbol':
      return meta.filePath ? { code: { path: meta.filePath, startLine: meta.startLine || 1, symbol: hit.title } } : null;
    default:
      return null;
  }
}

const KIND_NAMES = {
  artifact: () => t('Artifact'),
  memory: () => t('Memory note'),
  page: (meta) => (meta.kind === 'doc' ? t('Document') : t('Wiki page')),
  file: () => t('File'),
  symbol: () => t('Symbol'),
};

// The badge of a hit: its kind (a wiki page or a document for a page); a kind of a newer server as it is.
export function hitKindName(hit) {
  const name = KIND_NAMES[hit?.entityType];
  return name ? name(hit.meta || {}) : String(hit?.entityType ?? '');
}

// The line under a hit's title, built from its meta in the reader's words (the server's subtitle holds data keys);
// the server's line when the meta is missing.
export function hitSubtitle(hit) {
  const meta = hit?.meta;
  if (!meta) return hit?.subtitle || '';
  const line = (...parts) => parts.filter((part) => part !== '' && part !== undefined && part !== null).join(' · ');
  switch (hit.entityType) {
    case 'artifact':
      return line(artifactKindName(meta.kind), meta.version ? t('version {version}', { version: meta.version }) : '', meta.slug);
    case 'memory':
      return line(meta.scope ? scopeFilterName(meta.scope) : '', meta.category ? categoryName(meta.category) : '');
    case 'page':
      return meta.slug || hit.entityId || '';
    case 'file':
      return line(meta.language, Number.isFinite(meta.lineCount) ? tn('{count} line', '{count} lines', meta.lineCount) : '');
    case 'symbol':
      return line(meta.kind, meta.filePath ? `${meta.filePath}:${meta.startLine || 1}` : '');
    default:
      return hit.subtitle || '';
  }
}

// How a change touched a code anchor (the match of an impacted anchor): the anchored path itself, or a file the
// anchored path imports.
const MATCH_NAMES = { direct: () => t('Direct'), importer: () => t('Through an import') };
export function anchorMatchName(match) {
  return MATCH_NAMES[match]?.() ?? String(match ?? '');
}
