import { Check, Code2, Copy, Download, ExternalLink, Eye, Maximize2, Minimize2, ShieldCheck } from 'lucide-react';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { t } from '../i18n.mjs';

export default function HtmlArtifactViewer({ projectId, artifact, onOpenCode }) {
  const [viewMode, setViewMode] = useState('preview'); // 'preview' | 'source'
  const [expanded, setExpanded] = useState(false);
  const [copied, setCopied] = useState(false);
  const iframeRef = useRef(null);

  const html = artifact?.content?.html || '';
  const rawUrl = useMemo(() => {
    if (!projectId || !artifact?.slug) return '';
    const p = new URLSearchParams({ project: projectId, slug: artifact.slug });
    if (artifact.version) p.set('version', String(artifact.version));
    return `/api/atlas/artifact/raw?${p}`;
  }, [projectId, artifact?.slug, artifact?.version]);

  // Controlled postMessage bridge: allows sandboxed HTML artifacts to trigger Tenetmap's
  // native CodeSliceDrawer on verified code citations without giving them same-origin access.
  useEffect(() => {
    function onMsg(event) {
      if (!iframeRef.current || event.source !== iframeRef.current.contentWindow) return;
      const msg = event.data;
      if (!msg || typeof msg !== 'object') return;
      if (msg.type === 'tenetmap:open-code' && typeof msg.path === 'string' && msg.path.trim()) {
        onOpenCode?.({
          path: msg.path.trim(),
          startLine: Number(msg.startLine) > 0 ? Number(msg.startLine) : 1,
          endLine: Number(msg.endLine) > 0 ? Number(msg.endLine) : undefined,
          symbol: typeof msg.symbol === 'string' && msg.symbol.trim() ? msg.symbol.trim() : undefined,
        });
      }
    }
    window.addEventListener('message', onMsg);
    return () => window.removeEventListener('message', onMsg);
  }, [onOpenCode]);

  function downloadHtml() {
    const blob = new Blob([html], { type: 'text/html;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${artifact?.slug || 'artifact'}-v${artifact?.version || 1}.html`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(url), 1000);
  }

  return (
    <div className={'at-html-viewer' + (expanded ? ' expanded' : '')}>
      <div className="at-subbar at-subbar-soft at-html-bar">
        <div className="at-row">
          <button
            type="button"
            className={`at-pill${viewMode === 'preview' ? ' active' : ''}`}
            onClick={() => setViewMode('preview')}
          >
            <Eye size={12} /> {t('Live preview')}
          </button>
          <button
            type="button"
            className={`at-pill${viewMode === 'source' ? ' active' : ''}`}
            onClick={() => setViewMode('source')}
          >
            <Code2 size={12} /> {t('HTML source ({size} KB)', { size: (html.length / 1024).toFixed(1) })}
          </button>
          <span
            className="at-badge at-html-sandbox"
            title={t('An isolated sandboxed frame, with no access to the cookies, the session or the API of Tenetmap')}
          >
            <ShieldCheck size={11} /> {t('Sandbox')}
          </span>
        </div>

        <div className="at-row">
          <button
            type="button"
            className="at-btn"
            onClick={() => {
              navigator.clipboard?.writeText(html);
              setCopied(true);
              setTimeout(() => setCopied(false), 1200);
            }}
          >
            {copied ? <Check size={12} /> : <Copy size={12} />} {copied ? t('Copied') : t('Copy')}
          </button>
          <button type="button" className="at-btn" onClick={downloadHtml}>
            <Download size={12} /> {t('Download .html')}
          </button>
          {rawUrl && (
            <a
              className="at-btn at-link-btn"
              href={rawUrl}
              target="_blank"
              rel="noopener noreferrer"
              title={t('Open as a page of its own in a new tab (sandboxed by CSP)')}
            >
              <ExternalLink size={12} /> {t('New tab')}
            </a>
          )}
          <button type="button" className="at-btn" onClick={() => setExpanded((v) => !v)}>
            {expanded ? <Minimize2 size={12} /> : <Maximize2 size={12} />}
            {expanded ? t('Exit full screen') : t('Full screen')}
          </button>
        </div>
      </div>

      {viewMode === 'preview' ? (
        <iframe
          ref={iframeRef}
          className="at-html-frame"
          title={artifact?.title || t('HTML artifact')}
          sandbox="allow-scripts allow-forms allow-modals"
          referrerPolicy="no-referrer"
          srcDoc={html}
        />
      ) : (
        <div className="at-scroll at-html-source">
          <pre>{html}</pre>
        </div>
      )}
    </div>
  );
}
