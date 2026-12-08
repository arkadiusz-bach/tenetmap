import { Check, Copy, GitFork, Search, X } from 'lucide-react';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { t, tn } from '../i18n.mjs';
import { giveFocusBack } from '../shell/focus.mjs';
import { useEscape } from '../shell/useEscape.js';
import { atlasApi } from './api.js';
import { FileIcon } from './FileIcon.jsx';
import { highlightCodeLines } from './syntax.js';

// The code a reference names (codeRef: {path, startLine, endLine?, symbol?}), in a drawer over the page, shared by the
// whole app. It is a modal dialog (data-shell-dialog="code"): Escape closes it and not what lies under it, the app's
// shortcuts keep quiet while it is open, the focus goes to its Close button when it opens and back to where it was
// when it closes.
export default function CodeSliceDrawer({ projectId, branch = '', codeRef, onClose, onSelectCodeRef, onOpenCallGraph }) {
  const [slice, setSlice] = useState(null);
  const [error, setError] = useState('');
  const [copied, setCopied] = useState(false);
  const [refsData, setRefsData] = useState(null);
  const [refsLoading, setRefsLoading] = useState(false);
  const closeButton = useRef(null);
  const open = Boolean(codeRef);

  useEscape(Boolean(codeRef), onClose, 'code');
  useEffect(() => {
    if (!open) return undefined;
    const opener = document.activeElement;
    closeButton.current?.focus();
    return () => giveFocusBack(opener);
  }, [open]);

  useEffect(() => {
    if (!codeRef || !projectId) {
      setSlice(null);
      setRefsData(null);
      return;
    }
    let active = true;
    setError('');
    setRefsData(null);
    const start = Math.max(1, (codeRef.startLine || 1) - 3);
    const end = codeRef.endLine ? Math.max(codeRef.endLine + 5, start + 45) : start + 75;
    atlasApi
      .getSlice(projectId, codeRef.path, start, end, branch)
      .then((res) => active && setSlice(res))
      .catch((err) => active && setError(err.message));
    return () => {
      active = false;
    };
  }, [projectId, branch, codeRef]);

  const highlighted = useMemo(() => {
    if (!slice?.code) return [];
    // Strip the "  42 | " prefix produced by GetCodeSlice so hljs sees clean source
    const rawLines = slice.code.split(/\r?\n/).map((line) => {
      const idx = line.indexOf(' | ');
      return idx !== -1 ? line.slice(idx + 3) : line;
    });
    return highlightCodeLines(rawLines.join('\n'), slice.language, slice.path);
  }, [slice]);

  async function loadReferences() {
    if (!codeRef?.symbol || !projectId) return;
    setRefsLoading(true);
    try {
      const res = await atlasApi.findReferences(projectId, codeRef.symbol, { branch, limit: 40 });
      setRefsData(res);
    } catch {
      setRefsData({ definitions: [], references: [], importers: [] });
    } finally {
      setRefsLoading(false);
    }
  }

  if (!codeRef) return null;
  const citation = slice?.citation || codeRef.path;
  const startLine = slice?.startLine || 1;

  return (
    <div className="at-backdrop" onClick={onClose}>
      <div className="at-drawer" role="dialog" aria-modal="true" aria-label={citation} data-shell-dialog="code" onClick={(e) => e.stopPropagation()}>
        <div className="at-subbar at-subbar-soft">
          <div className="at-file-name">
            <FileIcon filename={codeRef.path} size={15} />
            <span className="at-file-path">{citation}</span>
            {(slice?.branch || branch) && <span className="at-badge at-no-shrink">{slice?.branch || branch}</span>}
          </div>
          <div className="at-tools">
            {codeRef.symbol && (
              <>
                <button type="button" className="at-btn" onClick={loadReferences} disabled={refsLoading}
                  title={t('Find the uses of {symbol}', { symbol: codeRef.symbol })}>
                  <Search size={12} /> {refsLoading ? t('Searching…') : t('Uses')}
                </button>
                {onOpenCallGraph && (
                  <button
                    type="button"
                    className="at-btn"
                    onClick={() => {
                      onClose?.();
                      onOpenCallGraph(codeRef.symbol);
                    }}
                    title={t('Call graph of {symbol}', { symbol: codeRef.symbol })}
                  >
                    <GitFork size={12} /> {t('Call graph')}
                  </button>
                )}
              </>
            )}
            <button
              type="button"
              className="at-btn"
              onClick={() => {
                navigator.clipboard?.writeText(citation);
                setCopied(true);
                setTimeout(() => setCopied(false), 1200);
              }}
            >
              {copied ? <Check size={12} /> : <Copy size={12} />}
              {copied ? t('Copied') : t('Citation')}
            </button>
            <button ref={closeButton} type="button" className="at-icon-btn" onClick={onClose} aria-label={t('Close')} title={t('Close')}>
              <X size={16} />
            </button>
          </div>
        </div>

        {refsData && (
          <div className="at-slice-refs">
            <div className="at-slice-refs-head">
              <span className="at-slice-refs-title">
                {t('Uses of “{symbol}” ({references} · {definitions})', {
                  symbol: codeRef.symbol,
                  references: tn('{count} reference', '{count} references', refsData.references?.length || 0),
                  definitions: tn('{count} definition', '{count} definitions', refsData.definitions?.length || 0),
                })}
              </span>
              <button type="button" className="at-slice-hide" onClick={() => setRefsData(null)}>
                {t('Hide')}
              </button>
            </div>
            {!refsData.references?.length ? (
              <div className="at-slice-refs-empty">{t('No calls or references found on this branch.')}</div>
            ) : (
              <div className="at-slice-refs-list">
                {refsData.references.map((r, i) => (
                  <button
                    key={`${r.filePath}-${r.line}-${i}`}
                    type="button"
                    className="at-tree-item at-slice-ref"
                    onClick={() => onSelectCodeRef?.({ path: r.filePath, startLine: r.line, symbol: r.enclosingSymbol || codeRef.symbol })}
                  >
                    <div className="at-slice-ref-head">
                      <span className="at-slice-ref-place">
                        {r.filePath}:{r.line}
                      </span>
                      <span className="at-badge at-slice-ref-kind">{r.enclosingSymbol || r.kind}</span>
                    </div>
                    {r.text && <div className="at-slice-ref-text">{r.text}</div>}
                  </button>
                ))}
              </div>
            )}
          </div>
        )}

        <div className="at-slice-body">
          {error ? (
            <div className="at-slice-note error">{error}</div>
          ) : !slice ? (
            <div className="at-slice-note">{t('Loading…')}</div>
          ) : (
            <table className="at-code-table">
              <tbody>
                {highlighted.map((lineHtml, idx) => {
                  const ln = startLine + idx;
                  const focus = codeRef.startLine && ln === codeRef.startLine;
                  return (
                    <tr key={ln} className={focus ? 'at-code-focus' : undefined}>
                      <td className="at-code-ln">{ln}</td>
                      <td className="at-code-text" dangerouslySetInnerHTML={{ __html: lineHtml || ' ' }} />
                    </tr>
                  );
                })}
              </tbody>
            </table>
          )}
        </div>
      </div>
    </div>
  );
}
