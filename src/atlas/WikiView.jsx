import {
  ArrowLeft,
  BookOpen,
  ChevronDown,
  ChevronRight,
  FileText,
  GitFork,
  Link2,
  ListTree,
  Network,
  Search,
  Sparkles,
  X,
} from 'lucide-react';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { t, tn } from '../i18n.mjs';
import { outline } from '../knowledge/pages.mjs';
import RichMarkdown, { scrollToHeading } from '../knowledge/RichMarkdown.jsx';
import Trans from '../Trans.jsx';
import { atlasApi } from './api.js';
import { FileIcon, FolderIcon } from './FileIcon.jsx';
import ReactFlowViewer from './ReactFlowViewer.jsx';

function parseFrontmatter(raw) {
  const m = raw.match(/^---\r?\n([\s\S]*?)\r?\n---\r?\n?/);
  if (!m) return { meta: {}, body: raw };
  const meta = {};
  let currentKey = null;
  for (const line of m[1].split(/\r?\n/)) {
    const kv = line.match(/^([A-Za-z0-9_]+):\s*(.*)$/);
    if (kv) {
      currentKey = kv[1];
      const val = kv[2].trim();
      if (!val) meta[currentKey] = [];
      else if (val.startsWith('[') && val.endsWith(']')) {
        meta[currentKey] = val
          .slice(1, -1)
          .split(',')
          .map((s) => s.trim().replace(/^['"]|['"]$/g, ''))
          .filter(Boolean);
      } else {
        meta[currentKey] = val.replace(/^['"]|['"]$/g, '');
      }
    } else if (currentKey && /^\s*-\s+(.+)$/.test(line)) {
      const item = line.replace(/^\s*-\s+/, '').trim().replace(/^['"]|['"]$/g, '');
      if (!Array.isArray(meta[currentKey])) meta[currentKey] = [];
      meta[currentKey].push(item);
    }
  }
  return { meta, body: raw.slice(m[0].length) };
}

function groupForDoc(p) {
  if (p.endsWith('CLAUDE.md')) return t('Agent instructions (CLAUDE.md)');
  if (!p.includes('/')) return t('Main documents');
  const parts = p.split('/');
  if (parts[0] === 'docs' && parts.length === 2) return 'docs/';
  if (parts[0] === 'docs' && parts.length >= 3) return `docs/${parts[1]}/`;
  return parts[0];
}

function resolveRelativePath(fromFile, targetHref) {
  const cleanHref = String(targetHref || '').split('?')[0];
  const hashIdx = cleanHref.indexOf('#');
  const rawPath = hashIdx >= 0 ? cleanHref.slice(0, hashIdx) : cleanHref;
  const anchor = hashIdx >= 0 ? cleanHref.slice(hashIdx + 1) : '';
  if (!rawPath) return { path: fromFile, anchor };

  const baseParts = rawPath.startsWith('/')
    ? []
    : fromFile.split('/').slice(0, -1);
  for (const seg of rawPath.split('/')) {
    if (!seg || seg === '.') continue;
    if (seg === '..') baseParts.pop();
    else baseParts.push(seg);
  }
  return { path: baseParts.join('/'), anchor };
}

function HighlightedSnippet({ text }) {
  if (!text) return null;
  const parts = String(text).split(/(\[\[HL\]\][\s\S]*?\[\[\/HL\]\])/g);
  return (
    <>
      {parts.map((part, idx) => {
        if (part.startsWith('[[HL]]') && part.endsWith('[[/HL]]')) {
          return (
            <mark key={idx} className="at-hl">
              {part.slice(6, -7)}
            </mark>
          );
        }
        return <React.Fragment key={idx}>{part}</React.Fragment>;
      })}
    </>
  );
}

function buildFocusedDocGraph(doc, docsByPath) {
  if (!doc) return null;
  const nodes = [];
  const edges = [];
  const seen = new Set();

  const centerId = `doc:${doc.path}`;
  seen.add(centerId);
  nodes.push({
    id: centerId,
    label: doc.title || doc.path,
    subtitle: doc.path,
    kind: 'service',
    badge: doc.driftCommits > 0 ? tn('+{count} commit', '+{count} commits', doc.driftCommits) : t('current'),
    description:
      tn('{count} line', '{count} lines', doc.lineCount) +
      (doc.verifiedAt ? ' · ' + t('verified {date}', { date: doc.verifiedAt }) : ''),
    codeRef: { path: doc.path, startLine: 1, sha: doc.sha },
  });

  for (const src of doc.linkedBy || []) {
    const id = `doc:${src}`;
    if (!seen.has(id)) {
      seen.add(id);
      const d = docsByPath.get(src);
      nodes.push({
        id,
        label: d?.title || src.split('/').pop(),
        subtitle: src,
        kind: d?.driftCommits > 0 ? 'decision' : 'file',
        badge: t('backlink'),
        codeRef: { path: src, startLine: 1, sha: d?.sha },
      });
    }
    edges.push({
      id: `${id}->${centerId}`,
      source: id,
      target: centerId,
      label: t('links to'),
      kind: 'flow',
    });
  }

  for (const tgt of doc.linksTo || []) {
    const id = `doc:${tgt}`;
    if (!seen.has(id)) {
      seen.add(id);
      const d = docsByPath.get(tgt);
      nodes.push({
        id,
        label: d?.title || tgt.split('/').pop(),
        subtitle: tgt,
        kind: d?.driftCommits > 0 ? 'decision' : 'class',
        badge: d?.module || t('document'),
        codeRef: { path: tgt, startLine: 1, sha: d?.sha },
      });
    }
    edges.push({
      id: `${centerId}->${id}`,
      source: centerId,
      target: id,
      label: t('refers to'),
      kind: 'calls',
    });
  }

  for (const rp of doc.relatedPaths || []) {
    const id = `code:${rp}`;
    if (!seen.has(id)) {
      seen.add(id);
      nodes.push({
        id,
        label: rp.split('/').slice(-2).join('/'),
        subtitle: rp,
        kind: 'module',
        badge: t('code'),
        codeRef: { path: rp, startLine: 1, sha: doc.sha },
      });
    }
    edges.push({
      id: `${centerId}->${id}`,
      source: centerId,
      target: id,
      label: t('describes'),
      kind: 'depends',
    });
  }

  return { direction: 'LR', nodes, edges };
}

export default function WikiView({ projectId, branch = '', files, dark = false, onOpenCode }) {
  const [mode, setMode] = useState('docs'); // 'docs' | 'graph'
  const [scope, setScope] = useState('all'); // 'all' | 'docs' | 'claude' | 'drift'
  const [query, setQuery] = useState('');
  const [railFilter, setRailFilter] = useState('');
  const [selectedPath, setSelectedPath] = useState(null);
  const [pendingAnchor, setPendingAnchor] = useState('');
  const [docData, setDocData] = useState(null);
  const [docLoading, setDocLoading] = useState(false);
  const [showDocGraph, setShowDocGraph] = useState(false);
  const [collapsed, setCollapsed] = useState({});

  const [wikiData, setWikiData] = useState(null);
  const [wikiLoading, setWikiLoading] = useState(false);
  const [graphShowCode, setGraphShowCode] = useState(true);
  const [searchHits, setSearchHits] = useState([]);
  const [searching, setSearching] = useState(false);

  const readerScrollRef = useRef(null);

  // Load wiki metadata, backlinks, drift, and ReactFlow dependency graph
  useEffect(() => {
    let active = true;
    setWikiLoading(true);
    atlasApi
      .getWikiGraph(projectId, scope, branch)
      .then((res) => {
        if (active) setWikiData(res);
      })
      .catch(() => {
        if (active) setWikiData(null);
      })
      .finally(() => {
        if (active) setWikiLoading(false);
      });
    return () => {
      active = false;
    };
  }, [projectId, scope, branch]);

  // Debounced full-text FTS5 Wiki search
  useEffect(() => {
    const q = query.trim();
    if (q.length < 2) {
      setSearchHits([]);
      setSearching(false);
      return;
    }
    let active = true;
    setSearching(true);
    const timer = setTimeout(() => {
      atlasApi
        .searchWiki(projectId, q, branch)
        .then((res) => {
          if (active) setSearchHits(Array.isArray(res) ? res : res?.hits || []);
        })
        .catch(() => {
          if (active) setSearchHits([]);
        })
        .finally(() => {
          if (active) setSearching(false);
        });
    }, 160);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [projectId, query, branch]);

  // Load selected document content
  useEffect(() => {
    if (!selectedPath) {
      setDocData(null);
      setShowDocGraph(false);
      return;
    }
    let active = true;
    setDocLoading(true);
    atlasApi
      .getFile(projectId, selectedPath, branch)
      .then((res) => active && setDocData(res))
      .catch(() => active && setDocData(null))
      .finally(() => active && setDocLoading(false));
    return () => {
      active = false;
    };
  }, [projectId, selectedPath, branch]);

  // Scroll to the anchor after the document loads; a malformed fragment (#50%off) names its heading as written.
  useEffect(() => {
    if (!pendingAnchor || docLoading || !docData) return;
    const timer = setTimeout(() => {
      scrollToHeading(pendingAnchor);
      setPendingAnchor('');
    }, 40);
    return () => clearTimeout(timer);
  }, [pendingAnchor, docLoading, docData]);

  // Unified doc summaries (prefer backend wikiData.docs, fallback to files list)
  const allDocs = useMemo(() => {
    if (wikiData?.docs?.length) return wikiData.docs;
    return (files || [])
      .filter((f) => f.language === 'markdown')
      .map((f) => ({
        path: f.path,
        title: f.path.split('/').pop(),
        lineCount: f.lineCount,
        sha: f.sha,
        relatedPaths: [],
        linksTo: [],
        linkedBy: [],
        driftCommits: 0,
        hasMermaid: false,
        mermaidCount: 0,
      }));
  }, [wikiData, files]);

  const docsByPath = useMemo(() => {
    const m = new Map();
    for (const d of allDocs) m.set(d.path, d);
    return m;
  }, [allDocs]);

  const driftTotal = useMemo(
    () => allDocs.filter((d) => d.driftCommits > 0).length,
    [allDocs],
  );

  const scopedDocs = useMemo(() => {
    return allDocs.filter((d) => {
      if (scope === 'docs') return d.path.startsWith('docs/');
      if (scope === 'claude') return d.path.endsWith('CLAUDE.md');
      if (scope === 'drift') return d.driftCommits > 0;
      return true;
    });
  }, [allDocs, scope]);

  const filteredDocs = useMemo(() => {
    const q = query.trim().toLowerCase();
    if (!q) return scopedDocs;
    return scopedDocs.filter(
      (d) =>
        d.path.toLowerCase().includes(q) ||
        (d.title || '').toLowerCase().includes(q) ||
        (d.module || '').toLowerCase().includes(q),
    );
  }, [scopedDocs, query]);

  const railDocs = useMemo(() => {
    const q = railFilter.trim().toLowerCase();
    if (!q) return scopedDocs;
    return scopedDocs.filter(
      (d) => d.path.toLowerCase().includes(q) || (d.title || '').toLowerCase().includes(q),
    );
  }, [scopedDocs, railFilter]);

  const groups = useMemo(() => {
    const map = new Map();
    for (const d of filteredDocs) {
      const g = groupForDoc(d.path);
      if (!map.has(g)) map.set(g, []);
      map.get(g).push(d);
    }
    return [...map.entries()].sort((a, b) => a[0].localeCompare(b[0]));
  }, [filteredDocs]);

  const openDoc = useCallback((docPath, anchor = '') => {
    setMode('docs');
    setSelectedPath(docPath);
    if (anchor) setPendingAnchor(anchor);
    if (readerScrollRef.current) readerScrollRef.current.scrollTop = 0;
  }, []);

  const parsed = useMemo(() => (docData ? parseFrontmatter(docData.content) : null), [docData]);
  const headings = useMemo(() => (parsed ? outline(parsed.body) : []), [parsed]);
  const currentDocMeta = selectedPath ? docsByPath.get(selectedPath) : null;
  const relatedPaths = useMemo(() => {
    if (currentDocMeta?.relatedPaths?.length) return currentDocMeta.relatedPaths;
    return Array.isArray(parsed?.meta?.related_paths) ? parsed.meta.related_paths : [];
  }, [currentDocMeta, parsed]);

  const activeGraph = useMemo(() => {
    const g = wikiData?.graph;
    if (!g) return null;
    if (graphShowCode) return g;
    const nodes = (g.nodes || []).filter((n) => !String(n.id || '').startsWith('code:'));
    const keep = new Set(nodes.map((n) => n.id));
    const edges = (g.edges || []).filter((e) => keep.has(e.source) && keep.has(e.target));
    return { ...g, nodes, edges };
  }, [wikiData, graphShowCode]);

  const focusedGraph = useMemo(
    () => (showDocGraph && currentDocMeta ? buildFocusedDocGraph(currentDocMeta, docsByPath) : null),
    [showDocGraph, currentDocMeta, docsByPath],
  );

  const hasDocRelations = Boolean(
    currentDocMeta &&
      (currentDocMeta.linksTo?.length ||
        currentDocMeta.linkedBy?.length ||
        relatedPaths.length),
  );

  // A link of the document to another file of the repository: a document opens here, other files in the code view.
  // The shared renderer (RichMarkdown) handles links to other sites and to the document's own headings.
  const renderDocLink = useCallback(
    ({ href, title, children }) => (
      <a
        href={href}
        title={title}
        onClick={(e) => {
          e.preventDefault();
          if (!selectedPath) return;
          const resolved = resolveRelativePath(selectedPath, href);
          if (docsByPath.has(resolved.path)) {
            openDoc(resolved.path, resolved.anchor);
          } else if (resolved.path.endsWith('.md')) {
            openDoc(resolved.path, resolved.anchor);
          } else if (onOpenCode) {
            onOpenCode({ path: resolved.path, startLine: 1 });
          }
        }}
      >
        {children}
      </a>
    ),
    [selectedPath, docsByPath, openDoc, onOpenCode],
  );

  // The outline's ids are the headings' own.
  const scrollToId = (id) => {
    const el = document.getElementById(id);
    if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' });
  };

  // =========================================================================
  // VIEW 1: 3-COLUMN DOCUMENT READER
  // =========================================================================
  if (mode === 'docs' && selectedPath) {
    const driftCount = currentDocMeta?.driftCommits || 0;
    return (
      <div className="at-root">
        <div className="at-subbar">
          <div className="at-wiki-head">
            <button type="button" className="at-btn" onClick={() => setSelectedPath(null)}>
              <ArrowLeft size={13} /> {t('Repository docs')}
            </button>
            <FileIcon filename={selectedPath} size={15} />
            <span className="at-file-path">{selectedPath}</span>
            {currentDocMeta?.hasMermaid && (
              <span className="at-badge" title={t('Contains Mermaid diagrams')}>
                <Sparkles size={11} /> {currentDocMeta.mermaidCount > 1 ? `${currentDocMeta.mermaidCount}× Mermaid` : 'Mermaid'}
              </span>
            )}
          </div>
          <div className="at-tools wide">
            {hasDocRelations && (
              <button
                type="button"
                className={`at-btn${showDocGraph ? ' primary' : ''}`}
                onClick={() => setShowDocGraph((v) => !v)}
              >
                <Network size={13} /> {showDocGraph ? t('Hide the graph') : t('Graph of relations')}
              </button>
            )}
            <button
              type="button"
              className="at-btn"
              onClick={() => onOpenCode && onOpenCode({ path: selectedPath, startLine: 1 })}
              title={t('Open the raw Markdown source')}
            >
              {t('Source')}
            </button>
          </div>
        </div>

        <div className="at-split">
          {/* Left rail: quick document switcher */}
          <aside className="at-rail-left at-wiki-rail">
            <div className="at-tree-filter">
              <div className="at-input-wrap">
                <Search size={12} />
                <input
                  className="at-input small"
                  value={railFilter}
                  onChange={(e) => setRailFilter(e.target.value)}
                  placeholder={t('Jump to a document…')}
                  aria-label={t('Jump to a document')}
                />
              </div>
            </div>
            <div className="at-tree-list">
              {railDocs.map((d) => (
                <button
                  key={d.path}
                  type="button"
                  className={`at-tree-item at-wiki-rail-doc${d.path === selectedPath ? ' active' : ''}`}
                  onClick={() => openDoc(d.path)}
                  title={d.path}
                >
                  <span className="at-wiki-rail-name">
                    <FileIcon filename={d.path} size={14} />
                    <span className="at-ellipsis">{d.title || d.path.split('/').pop()}</span>
                  </span>
                  {d.driftCommits > 0 && (
                    <span
                      className="at-wiki-drift-dot"
                      title={tn('Drift: +{count} commit', 'Drift: +{count} commits', d.driftCommits)}
                    />
                  )}
                </button>
              ))}
            </div>
          </aside>

          {/* Center: Document content + optional focused subgraph */}
          <div className="at-scroll at-wiki-reader" ref={readerScrollRef}>
            {docLoading || !parsed ? (
              <div className="at-wiki-note">{t('Loading the document…')}</div>
            ) : (
              <div className="at-wiki-page">
                {showDocGraph && focusedGraph && (
                  <div className="at-wiki-inline-graph">
                    <div className="at-wiki-inline-graph-head">
                      <span className="at-wiki-inline-graph-title">
                        <Network size={13} />{' '}
                        {t('Relations of the document ({nodes} · {edges})', {
                          nodes: tn('{count} node', '{count} nodes', focusedGraph.nodes.length),
                          edges: tn('{count} edge', '{count} edges', focusedGraph.edges.length),
                        })}
                      </span>
                      <span className="at-wiki-hint">{t('A double click opens the document or the code')}</span>
                    </div>
                    <div className="at-wiki-inline-graph-body">
                      <ReactFlowViewer
                        content={focusedGraph}
                        dark={dark}
                        minHeight={340}
                        showMiniMap={false}
                        onOpenCode={onOpenCode}
                        onOpenDoc={(p) => openDoc(p)}
                      />
                    </div>
                  </div>
                )}

                {(Object.keys(parsed.meta).length > 0 || driftCount > 0) && (
                  <div className="at-wiki-meta-card">
                    <div className="at-wiki-meta-row">
                      <div className="at-wiki-meta-fields">
                        {['module', 'status', 'owner', 'verified_at'].map(
                          (k) =>
                            parsed.meta[k] && (
                              <span key={k}>
                                <span className="at-wiki-meta-key">{k}: </span>
                                <code className="at-mono">{String(parsed.meta[k])}</code>
                              </span>
                            ),
                        )}
                      </div>
                      {driftCount > 0 ? (
                        <span
                          className="at-badge warn"
                          title={t('The code changed after verified_at ({sha})', { sha: currentDocMeta?.latestDriftSha || '' })}
                        >
                          {tn('Drift: +{count} commit', 'Drift: +{count} commits', driftCount)}
                        </span>
                      ) : parsed.meta.verified_at ? (
                        <span className="at-badge ok">{t('Up to date with the code')}</span>
                      ) : null}
                    </div>
                  </div>
                )}

                <RichMarkdown body={parsed.body} dark={dark} onLink={renderDocLink} />
              </div>
            )}
          </div>

          {/* Right rail: TOC + Related Code + Outgoing Links + Backlinks */}
          <aside className="at-rail-right at-wiki-outline">
            <div className="at-wiki-outline-body">
              {headings.length > 0 && (
                <div>
                  <div className="at-wiki-rail-title">
                    <ListTree size={12} /> {t('Table of contents')}
                  </div>
                  <div className="at-wiki-toc">
                    {headings.map((h) => (
                      <button
                        key={h.id}
                        type="button"
                        className={`at-wiki-toc-item${h.level === 3 ? ' sub' : ''}`}
                        onClick={() => scrollToId(h.id)}
                        title={h.text}
                      >
                        {h.text}
                      </button>
                    ))}
                  </div>
                </div>
              )}

              {relatedPaths.length > 0 && (
                <div>
                  <div className="at-wiki-rail-title">
                    <GitFork size={12} /> {t('Related code ({count})', { count: relatedPaths.length })}
                  </div>
                  <div className="at-wiki-rel-list">
                    {relatedPaths.map((rp) => {
                      const isDir = rp.endsWith('/') || !rp.split('/').pop().includes('.');
                      return (
                        <button
                          key={rp}
                          type="button"
                          className="at-wiki-rel-item"
                          onClick={() => onOpenCode && onOpenCode({ path: rp, startLine: 1 })}
                          title={rp}
                        >
                          {isDir ? (
                            <FolderIcon name={rp.replace(/\/$/, '').split('/').pop()} open={false} size={14} />
                          ) : (
                            <FileIcon filename={rp} size={14} />
                          )}
                          <span>{rp}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {currentDocMeta?.linksTo?.length > 0 && (
                <div>
                  <div className="at-wiki-rail-title">
                    <Link2 size={12} /> {t('Links to ({count})', { count: currentDocMeta.linksTo.length })}
                  </div>
                  <div className="at-wiki-rel-list">
                    {currentDocMeta.linksTo.map((tgt) => {
                      const d = docsByPath.get(tgt);
                      return (
                        <button
                          key={tgt}
                          type="button"
                          className="at-wiki-rel-item"
                          onClick={() => openDoc(tgt)}
                          title={tgt}
                        >
                          <FileIcon filename={tgt} size={14} />
                          <span>{d?.title || tgt}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {currentDocMeta?.linkedBy?.length > 0 && (
                <div>
                  <div className="at-wiki-rail-title">
                    <BookOpen size={12} /> {t('Linked by ({count})', { count: currentDocMeta.linkedBy.length })}
                  </div>
                  <div className="at-wiki-rel-list">
                    {currentDocMeta.linkedBy.map((src) => {
                      const d = docsByPath.get(src);
                      return (
                        <button
                          key={src}
                          type="button"
                          className="at-wiki-rel-item"
                          onClick={() => openDoc(src)}
                          title={src}
                        >
                          <FileIcon filename={src} size={14} />
                          <span>{d?.title || src}</span>
                        </button>
                      );
                    })}
                  </div>
                </div>
              )}

              {headings.length === 0 &&
                relatedPaths.length === 0 &&
                !currentDocMeta?.linksTo?.length &&
                !currentDocMeta?.linkedBy?.length && (
                  <div className="at-wiki-outline-hint">
                    <Trans
                      text={t('Add {headings} headings or the {related} frontmatter to tie this document to the code and to the map of the repository docs.')}
                      values={{
                        headings: <code className="at-mono">##</code>,
                        related: <code className="at-mono">related_paths</code>,
                      }}
                    />
                  </div>
                )}
            </div>
          </aside>
        </div>
      </div>
    );
  }

  // =========================================================================
  // VIEW 2: TOP BAR SHARED BY LIST / SEARCH / DEPENDENCY GRAPH
  // =========================================================================
  const isFullTextSearch = mode === 'docs' && query.trim().length >= 2;
  const graphNodesCount = activeGraph?.nodes?.length || 0;
  const graphEdgesCount = activeGraph?.edges?.length || 0;

  return (
    <div className="at-root">
      <div className="at-subbar at-wiki-bar">
        <div className="at-wiki-bar-group">
          {/* Primary mode switcher: Documents vs Wiki Dependency Graph */}
          <div className="at-pills">
            <button
              type="button"
              className={`at-pill${mode === 'docs' ? ' active' : ''}`}
              onClick={() => setMode('docs')}
            >
              <FileText size={12} /> {t('Documents ({count})', { count: scopedDocs.length })}
            </button>
            <button
              type="button"
              className={`at-pill${mode === 'graph' ? ' active' : ''}`}
              onClick={() => setMode('graph')}
            >
              <Network size={12} /> {t('Map of relations')}
            </button>
          </div>

          <span className="at-divider" aria-hidden="true" />

          {/* Scope filters */}
          <div className="at-pills">
            {[
              { id: 'all', label: t('All') },
              { id: 'docs', label: 'docs/' },
              { id: 'claude', label: 'CLAUDE.md' },
              { id: 'drift', label: driftTotal > 0 ? t('With a drift ({count})', { count: driftTotal }) : t('With a drift') },
            ].map((p) => (
              <button
                key={p.id}
                type="button"
                className={`at-pill${scope === p.id ? ' active' : ''}`}
                onClick={() => setScope(p.id)}
              >
                {p.label}
              </button>
            ))}
          </div>
        </div>

        {/* Full-text FTS5 Wiki search */}
        <div className="at-input-wrap at-wiki-search">
          <Search size={13} />
          <input
            className={'at-input' + (query ? ' clearable' : '')}
            value={query}
            onChange={(e) => {
              setQuery(e.target.value);
              if (mode === 'graph' && e.target.value.trim().length >= 2) setMode('docs');
            }}
            onKeyDown={(e) => {
              if (e.key === 'Escape') setQuery('');
            }}
            placeholder={t('Search the repository docs…')}
            aria-label={t('Search the repository docs')}
          />
          {query && (
            <button type="button" className="at-input-clear" onClick={() => setQuery('')} aria-label={t('Clear the search')}>
              <X size={13} />
            </button>
          )}
        </div>
      </div>

      {/* MODE: WIKI DEPENDENCY GRAPH */}
      {mode === 'graph' ? (
        <div className="at-fill-column">
          <div className="at-wiki-legend">
            <span className="at-wiki-legend-item">
              <i className="at-swatch service" /> CLAUDE.md
            </span>
            <span className="at-wiki-legend-item">
              <i className="at-swatch class" /> {t('Up-to-date document')}
            </span>
            <span className="at-wiki-legend-item">
              <i className="at-swatch decision" /> {t('Drift (the code changed)')}
            </span>
            <span className="at-wiki-legend-item">
              <i className="at-swatch module" /> {t('Code module')}
            </span>
            <button
              type="button"
              className={`at-pill at-pill-small${!graphShowCode ? ' active' : ''}`}
              onClick={() => setGraphShowCode((v) => !v)}
            >
              {graphShowCode ? t('Hide the code modules') : t('Show the code modules')}
            </button>
            <span className="at-wiki-legend-count">
              {wikiLoading
                ? t('Loading the graph…')
                : t('{nodes} · {relations} · a double click opens', {
                  nodes: tn('{count} node', '{count} nodes', graphNodesCount),
                  relations: tn('{count} relation', '{count} relations', graphEdgesCount),
                })}
            </span>
          </div>
          <div className="at-fill">
            {activeGraph ? (
              <ReactFlowViewer
                content={activeGraph}
                dark={dark}
                onOpenCode={onOpenCode}
                onOpenDoc={(p) => openDoc(p)}
              />
            ) : (
              <div className="at-wiki-empty">
                {wikiLoading ? t('Building the map of relations of the repository docs…') : t('No data to show.')}
              </div>
            )}
          </div>
        </div>
      ) : isFullTextSearch ? (
        /* MODE: FTS5 FULL-TEXT SEARCH RESULTS */
        <div className="at-scroll">
          <div className="at-center at-wiki-results">
            <div className="at-wiki-results-head">
              <span>
                {searching
                  ? t('Searching the repository docs for “{query}”…', { query: query.trim() })
                  : tn(
                    'Found {count} match in the text of the documentation for “{query}”',
                    'Found {count} matches in the text of the documentation for “{query}”',
                    searchHits.length,
                    { query: query.trim() },
                  )}
              </span>
              {filteredDocs.length > 0 && (
                <span>{t('Matches by the file name: {count}', { count: filteredDocs.length })}</span>
              )}
            </div>

            {!searching && searchHits.length === 0 && filteredDocs.length === 0 && (
              <div className="at-wiki-no-hits">
                {t('No matches in the repository docs for “{query}”. Try a shorter keyword.', { query: query.trim() })}
              </div>
            )}

            <div className="at-wiki-hits">
              {searchHits.map((hit) => {
                const docInfo = docsByPath.get(hit.path);
                return (
                  <button
                    key={hit.path}
                    type="button"
                    className="at-wiki-hit"
                    onClick={() => openDoc(hit.path)}
                  >
                    <div className="at-wiki-hit-head">
                      <div className="at-file-name">
                        <FileIcon filename={hit.path} size={15} />
                        <span className="at-wiki-hit-title">{hit.title || hit.path.split('/').pop()}</span>
                        <span className="at-wiki-path">{hit.path}</span>
                      </div>
                      <div className="at-tools">
                        {hit.module && <span className="at-badge">{hit.module}</span>}
                        {docInfo?.driftCommits > 0 && (
                          <span className="at-badge warn">{tn('+{count} commit', '+{count} commits', docInfo.driftCommits)}</span>
                        )}
                        <span className="at-mono-note">{tn('{count} line', '{count} lines', hit.lineCount)}</span>
                      </div>
                    </div>
                    {hit.snippet && (
                      <div className="at-wiki-hit-snippet">
                        <HighlightedSnippet text={hit.snippet} />
                      </div>
                    )}
                  </button>
                );
              })}

              {/* Also show filename matches that weren't in FTS body hits */}
              {filteredDocs
                .filter((d) => !searchHits.some((h) => h.path === d.path))
                .map((d) => (
                  <button
                    key={`name-${d.path}`}
                    type="button"
                    className="at-wiki-hit"
                    onClick={() => openDoc(d.path)}
                  >
                    <div className="at-wiki-hit-head">
                      <div className="at-file-name">
                        <FileIcon filename={d.path} size={15} />
                        <span className="at-wiki-hit-title">{d.title}</span>
                        <span className="at-mono-note">{d.path}</span>
                      </div>
                      <span className="at-badge">{t('file name')}</span>
                    </div>
                  </button>
                ))}
            </div>
          </div>
        </div>
      ) : (
        /* MODE: GROUPED DOCUMENT LIST */
        <>
          <div className="at-table-head">
            <span>{t('Document')}</span>
            <span>{t('Status · Relations · Lines')}</span>
          </div>

          <div className="at-scroll">
            {groups.length === 0 ? (
              <div className="at-wiki-empty">
                {scope === 'drift'
                  ? t('No documents with a drift from their related code.')
                  : t('No Markdown documents in the chosen scope.')}
              </div>
            ) : (
              groups.map(([group, items]) => {
                const isCol = !!collapsed[group];
                return (
                  <div key={group}>
                    <button
                      type="button"
                      className="at-group-row"
                      onClick={() => setCollapsed((c) => ({ ...c, [group]: !c[group] }))}
                    >
                      {isCol ? (
                        <ChevronRight size={13} className="at-dim" />
                      ) : (
                        <ChevronDown size={13} className="at-dim" />
                      )}
                      <FolderIcon name={group.replace(/\/$/, '').split('/').pop()} open={!isCol} size={15} />
                      <span>{group}</span>
                      <span className="at-mono-note">{items.length}</span>
                    </button>
                    {!isCol &&
                      items.map((item) => {
                        const outCount = item.linksTo?.length || 0;
                        const inCount = item.linkedBy?.length || 0;
                        return (
                          <button
                            key={item.path}
                            type="button"
                            className="at-doc-row"
                            onClick={() => openDoc(item.path)}
                          >
                            <span className="at-wiki-doc-name">
                              <FileIcon filename={item.path} size={15} />
                              <span className="at-wiki-doc-title">{item.title || item.path.split('/').pop()}</span>
                              <span className="at-wiki-path">{item.path}</span>
                            </span>
                            <span className="at-tools wide">
                              {item.hasMermaid && (
                                <span className="at-badge" title={t('Contains a Mermaid diagram')}>
                                  <Sparkles size={10} /> Mermaid
                                </span>
                              )}
                              {item.driftCommits > 0 ? (
                                <span className="at-badge warn" title={t('The code in related_paths changed after verified_at')}>
                                  {tn('+{count} commit', '+{count} commits', item.driftCommits)}
                                </span>
                              ) : item.verifiedAt ? (
                                <span className="at-badge ok">{t('up to date')}</span>
                              ) : null}
                              {(outCount > 0 || inCount > 0) && (
                                <span
                                  className="at-mono-note"
                                  title={t('Links to: {outgoing}, linked by: {incoming}', { outgoing: outCount, incoming: inCount })}
                                >
                                  {outCount > 0 ? `→${outCount}` : ''}
                                  {outCount > 0 && inCount > 0 ? ' ' : ''}
                                  {inCount > 0 ? `←${inCount}` : ''}
                                </span>
                              )}
                              <span className="at-wiki-lines">{tn('{count} line', '{count} lines', item.lineCount)}</span>
                            </span>
                          </button>
                        );
                      })}
                  </div>
                );
              })
            )}
          </div>
        </>
      )}
    </div>
  );
}
