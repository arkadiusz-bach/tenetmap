import {
  ArrowUpRight,
  Boxes,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  GitFork,
  Network,
  Search,
  X,
} from 'lucide-react';
import React, { useEffect, useMemo, useState } from 'react';
import { t, tn } from '../i18n.mjs';
import Trans from '../Trans.jsx';
import { atlasApi } from './api.js';
import { FileIcon, FolderIcon } from './FileIcon.jsx';
import { highlightCodeLines } from './syntax.js';

function buildTree(files) {
  const root = { name: '', path: '', isDir: true, children: [], fileCount: 0 };
  const dirs = new Map([['', root]]);
  for (const f of files || []) {
    const parts = f.path.split('/');
    let cur = '';
    let parent = root;
    for (let i = 0; i < parts.length - 1; i++) {
      cur = cur ? `${cur}/${parts[i]}` : parts[i];
      let d = dirs.get(cur);
      if (!d) {
        d = { name: parts[i], path: cur, isDir: true, children: [], fileCount: 0 };
        dirs.set(cur, d);
        parent.children.push(d);
      }
      d.fileCount += 1;
      parent = d;
    }
    parent.children.push({ name: parts[parts.length - 1], path: f.path, isDir: false, file: f, children: [], fileCount: 1 });
  }
  function sortTree(nodes) {
    nodes.sort((a, b) => (a.isDir !== b.isDir ? (a.isDir ? -1 : 1) : a.name.localeCompare(b.name)));
    for (const n of nodes) if (n.isDir) sortTree(n.children);
    return nodes;
  }
  return sortTree(root.children);
}

export default function CodeTreeView({ projectId, branch = '', files, initialPath, onOpenGraphForDir, onOpenCallGraph }) {
  const [filter, setFilter] = useState('');
  const [expanded, setExpanded] = useState({});
  const [selectedPath, setSelectedPath] = useState(initialPath || null);
  const [highlightLine, setHighlightLine] = useState(null);
  const [pendingLine, setPendingLine] = useState(null);
  const [fileData, setFileData] = useState(null);
  const [outline, setOutline] = useState(null);
  const [copied, setCopied] = useState(false);

  // Symbol references inspection panel
  const [activeSym, setActiveSym] = useState('');
  const [refsData, setRefsData] = useState(null);
  const [refsLoading, setRefsLoading] = useState(false);

  const filtered = useMemo(() => {
    const q = filter.trim().toLowerCase();
    if (!q) return files || [];
    return (files || []).filter((f) => f.path.toLowerCase().includes(q));
  }, [files, filter]);

  const tree = useMemo(() => buildTree(filtered), [filtered]);

  function expandAncestors(p) {
    const parts = p.split('/');
    const next = {};
    let acc = '';
    for (let i = 0; i < parts.length - 1; i++) {
      acc = acc ? `${acc}/${parts[i]}` : parts[i];
      next[acc] = true;
    }
    setExpanded((prev) => ({ ...prev, ...next }));
  }

  function jumpToFileLine(targetPath, line) {
    expandAncestors(targetPath);
    if (targetPath === selectedPath) {
      setHighlightLine(line);
      document.getElementById(`at-ln-${line}`)?.scrollIntoView({ block: 'center' });
    } else {
      setPendingLine(line || null);
      setSelectedPath(targetPath);
    }
  }

  useEffect(() => {
    if (initialPath) {
      setSelectedPath(initialPath);
      expandAncestors(initialPath);
    } else if ((!selectedPath || (files?.length > 0 && !files.some((f) => f.path === selectedPath))) && files?.length > 0) {
      const pref = files.find((f) => f.path === 'CLAUDE.md') || files.find((f) => f.path === 'README.md') || files[0];
      setSelectedPath(pref.path);
    }
  }, [initialPath, files, selectedPath]);

  useEffect(() => {
    setRefsData(null);
    setActiveSym('');
  }, [projectId, branch]);

  useEffect(() => {
    if (!selectedPath || !projectId) return;
    let active = true;
    setHighlightLine(pendingLine || null);
    Promise.all([
      atlasApi.getFile(projectId, selectedPath, branch),
      atlasApi.getOutline(projectId, selectedPath, branch).catch(() => null),
    ])
      .then(([fc, out]) => {
        if (active) {
          setFileData(fc);
          setOutline(out);
        }
      })
      .catch(() => {
        if (active) {
          setFileData(null);
          setOutline(null);
        }
      });
    return () => {
      active = false;
    };
  }, [projectId, branch, selectedPath]);

  useEffect(() => {
    if (!pendingLine || !fileData) return;
    const target = pendingLine;
    const timer = setTimeout(() => {
      setHighlightLine(target);
      document.getElementById(`at-ln-${target}`)?.scrollIntoView({ block: 'center' });
      setPendingLine(null);
    }, 30);
    return () => clearTimeout(timer);
  }, [pendingLine, fileData]);

  async function inspectReferences(symbolLabel) {
    if (!projectId || !symbolLabel) return;
    setActiveSym(symbolLabel);
    setRefsLoading(true);
    try {
      const res = await atlasApi.findReferences(projectId, symbolLabel, { branch, limit: 80 });
      setRefsData(res);
    } catch {
      setRefsData({ symbol: symbolLabel, definitions: [], references: [], importers: [] });
    } finally {
      setRefsLoading(false);
    }
  }

  const dirPrefix = selectedPath && selectedPath.includes('/') ? `${selectedPath.slice(0, selectedPath.lastIndexOf('/'))}/` : '';
  const highlightedLines = useMemo(
    () => (fileData ? highlightCodeLines(fileData.content, fileData.language, fileData.path) : []),
    [fileData],
  );

  function renderNodes(nodes, depth = 0) {
    return nodes.map((node) => {
      if (node.isDir) {
        const open = filter.trim().length > 0 || !!expanded[node.path];
        return (
          <div key={node.path}>
            <button
              type="button"
              className="at-tree-item at-tree-dir"
              style={{ paddingLeft: 8 + depth * 13 }}
              aria-expanded={open}
              onClick={() => setExpanded((e) => ({ ...e, [node.path]: !e[node.path] }))}
            >
              <span className="at-tree-name dir">
                {open ? <ChevronDown size={13} className="at-tree-chevron" /> : <ChevronRight size={13} className="at-tree-chevron" />}
                <FolderIcon name={node.name} open={open} size={15} />
                <span className="at-tree-dir-name">{node.name}</span>
              </span>
              <span className="at-tree-count">{node.fileCount}</span>
            </button>
            {open && renderNodes(node.children, depth + 1)}
          </div>
        );
      }
      return (
        <button
          key={node.path}
          type="button"
          className={`at-tree-item${selectedPath === node.path ? ' active' : ''}`}
          style={{ paddingLeft: 24 + depth * 13 }}
          onClick={() => setSelectedPath(node.path)}
        >
          <span className="at-tree-name">
            <FileIcon filename={node.name} size={15} />
            <span className="at-ellipsis">{node.name}</span>
          </span>
        </button>
      );
    });
  }

  return (
    <div className="at-split">
      <aside className="at-rail-left">
        <div className="at-tree-filter">
          <div className="at-input-wrap">
            <Search size={13} />
            <input
              className="at-input"
              value={filter}
              onChange={(e) => setFilter(e.target.value)}
              placeholder={t('Filter the files ({count})…', { count: files?.length || 0 })}
              aria-label={t('Filter the files')}
            />
          </div>
        </div>
        <div className="at-tree-list">{renderNodes(tree)}</div>
      </aside>

      <div className="at-code-main">
        <div className="at-subbar">
          <div className="at-file-name">
            {selectedPath && <FileIcon filename={selectedPath} size={15} />}
            <span className="at-file-path">{selectedPath || t('Choose a file')}</span>
            {fileData && (
              <span className="at-code-meta">
                {tn('{count} line', '{count} lines', fileData.lineCount)} · {fileData.language}
              </span>
            )}
          </div>
          <div className="at-tools">
            {dirPrefix && (
              <>
                <button type="button" className="at-btn" onClick={() => onOpenGraphForDir(dirPrefix, 'deps')}>
                  <Network size={12} /> {t('Dependencies')}
                </button>
                <button type="button" className="at-btn" onClick={() => onOpenGraphForDir(dirPrefix, 'classes')}>
                  <Boxes size={12} /> {t('Classes')}
                </button>
              </>
            )}
            {selectedPath && (
              <button
                type="button"
                className="at-btn"
                onClick={() => {
                  const cit = `${selectedPath}${highlightLine ? `:${highlightLine}` : ''}${fileData?.sha ? `@${fileData.sha.slice(0, 7)}` : ''}`;
                  navigator.clipboard?.writeText(cit);
                  setCopied(true);
                  setTimeout(() => setCopied(false), 1200);
                }}
              >
                {copied ? <Check size={12} /> : <Copy size={12} />} {t('Citation')}
              </button>
            )}
          </div>
        </div>

        <div className="at-scroll at-canvas">
          {!fileData ? (
            <div className="at-code-empty">{t('Choose a file in the tree on the left.')}</div>
          ) : (
            <table className="at-code-table">
              <tbody>
                {highlightedLines.map((lineHtml, i) => {
                  const ln = i + 1;
                  return (
                    <tr key={ln} id={`at-ln-${ln}`} className={highlightLine === ln ? 'at-code-focus' : undefined}>
                      <td className="at-code-ln">{ln}</td>
                      <td
                        className="at-code-text"
                        dangerouslySetInnerHTML={{ __html: lineHtml || ' ' }}
                      />
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </div>
      </div>

      <aside className="at-rail-right">
        <div className="at-table-head soft caps">
          <span>{t('Symbols ({count})', { count: outline?.symbols?.length || 0 })}</span>
        </div>
        <div className={'at-rail-list symbols' + (activeSym ? ' short' : '')}>
          {!outline?.symbols?.length ? (
            <div className="at-rail-note">{t('No AST symbols.')}</div>
          ) : (
            outline.symbols.map((s, idx) => {
              const fullSym = s.parentName ? `${s.parentName}.${s.name}` : s.name;
              const isSel = activeSym === fullSym;
              return (
                <div key={idx} className={`at-tree-item at-symbol${isSel ? ' active' : ''}`}>
                  {/* The symbol itself is the button that jumps to its line, so the keyboard reaches it too. */}
                  <button
                    type="button"
                    className="at-symbol-jump"
                    onClick={() => {
                      setHighlightLine(s.startLine);
                      document.getElementById(`at-ln-${s.startLine}`)?.scrollIntoView({ block: 'center' });
                    }}
                  >
                    <span className="at-symbol-name">{fullSym}</span>
                    <span className="at-symbol-kind">{s.kind}</span>
                  </button>
                  <button
                    type="button"
                    className="at-mini-btn"
                    title={t('Find the uses of {symbol}', { symbol: fullSym })}
                    onClick={(e) => {
                      e.stopPropagation();
                      void inspectReferences(fullSym);
                    }}
                  >
                    <Search size={11} />
                  </button>
                  {onOpenCallGraph && (
                    <button
                      type="button"
                      className="at-mini-btn"
                      title={t('Call graph of {symbol}', { symbol: fullSym })}
                      onClick={(e) => {
                        e.stopPropagation();
                        onOpenCallGraph(fullSym);
                      }}
                    >
                      <GitFork size={11} />
                    </button>
                  )}
                </div>
              );
            })
          )}
        </div>

        {activeSym && (
          <>
            <div className="at-table-head soft caps next">
              <span className="at-ellipsis">
                <Trans text={t('Uses: {symbol} ({count})', { count: refsData?.references?.length || 0 })}
                  values={{ symbol: <span className="at-keep-case">{activeSym}</span> }} />
              </span>
              <div className="at-rail-head-tools">
                {onOpenCallGraph && (
                  <button
                    type="button"
                    className="at-mini-btn link"
                    title={t('Open the full call graph')}
                    onClick={() => onOpenCallGraph(activeSym)}
                  >
                    <GitFork size={12} />
                  </button>
                )}
                <button
                  type="button"
                  className="at-mini-btn"
                  title={t('Close')}
                  onClick={() => {
                    setActiveSym('');
                    setRefsData(null);
                  }}
                >
                  <X size={12} />
                </button>
              </div>
            </div>
            <div className="at-rail-list uses">
              {refsLoading ? (
                <div className="at-rail-note small">{t('Searching for references…')}</div>
              ) : !refsData?.references?.length ? (
                <div className="at-rail-note small">{t('No calls or references found.')}</div>
              ) : (
                refsData.references.map((r, i) => (
                  <button
                    key={`${r.filePath}-${r.line}-${i}`}
                    type="button"
                    className="at-tree-item at-use"
                    onClick={() => jumpToFileLine(r.filePath, r.line)}
                  >
                    <span className="at-use-place">
                      <span className="at-ellipsis">
                        {r.filePath}:{r.line}
                      </span>
                      <span className="at-use-kind">{r.kind}</span>
                    </span>
                    {r.enclosingSymbol && (
                      <span className="at-use-in">{t('in {symbol}', { symbol: r.enclosingSymbol })}</span>
                    )}
                    {r.text && <span className="at-use-text">{r.text}</span>}
                  </button>
                ))
              )}
            </div>
          </>
        )}

        <div className="at-table-head soft caps next">
          <span>{t('Imports ({count})', { count: outline?.imports?.length || 0 })}</span>
        </div>
        <div className="at-rail-list">
          {!outline?.imports?.length ? (
            <div className="at-rail-note">{t('No internal imports.')}</div>
          ) : (
            outline.imports.map((imp) => (
              <button key={imp} type="button" className="at-tree-item at-import" onClick={() => setSelectedPath(imp)}>
                <span className="at-ellipsis">{imp}</span>
                <ArrowUpRight size={12} />
              </button>
            ))
          )}
        </div>

        <div className="at-table-head soft caps next">
          <span>{t('Used by ({count})', { count: outline?.importedBy?.length || 0 })}</span>
        </div>
        <div className="at-rail-list">
          {!outline?.importedBy?.length ? (
            <div className="at-rail-note">{t('No calls.')}</div>
          ) : (
            outline.importedBy.map((imp) => (
              <button key={imp} type="button" className="at-tree-item at-import" onClick={() => setSelectedPath(imp)}>
                <span className="at-ellipsis">{imp}</span>
                <ArrowUpRight size={12} />
              </button>
            ))
          )}
        </div>
      </aside>
    </div>
  );
}
