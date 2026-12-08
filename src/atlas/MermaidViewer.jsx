import { RotateCcw } from 'lucide-react';
import React, { useEffect, useId, useState } from 'react';
import { t } from '../i18n.mjs';
import { chunkLoadFailed } from '../shell/lazyLoad.mjs';
import { mermaidCode } from './lazyParts.mjs';

// Mermaid loads from its own chunks with the first diagram a page shows (lazyParts.mjs); until then the frame shows a
// quiet line where the diagram goes.
export default function MermaidViewer({ code, caption, dark = false }) {
  const uid = useId().replace(/:/g, '');
  const [svg, setSvg] = useState('');
  const [error, setError] = useState('');
  const [notLoaded, setNotLoaded] = useState(false);
  const [showSource, setShowSource] = useState(false);

  useEffect(() => {
    let active = true;
    setError('');
    setNotLoaded(false);
    async function draw() {
      let mermaid;
      try {
        mermaid = await mermaidCode.load();
      } catch {
        if (active) setNotLoaded(true);
        return;
      }
      if (!active) return;
      try {
        mermaid.initialize({
          startOnLoad: false,
          theme: dark ? 'dark' : 'neutral',
          securityLevel: 'strict',
          layout: 'dagre',
          fontFamily: 'Inter, -apple-system, sans-serif',
        });
        const { svg: out } = await mermaid.render(`tm-mmd-${uid}-${dark ? 'd' : 'l'}`, code);
        if (active) setSvg(out);
      } catch (err) {
        if (!active) return;
        // Mermaid loads each kind of diagram from a chunk of its own; one that did not arrive is not an error of the
        // diagram.
        if (chunkLoadFailed(err)) setNotLoaded(true);
        else setError(err?.message || String(err));
      }
    }
    draw();
    return () => {
      active = false;
    };
  }, [code, uid, dark]);

  return (
    <div className="at-mmd">
      <div className="at-mmd-head">
        <span className="at-mmd-caption">{caption || 'Mermaid'}</span>
        <button type="button" className="at-btn" onClick={() => setShowSource((v) => !v)}>
          {showSource ? t('Diagram') : t('Source')}
        </button>
      </div>
      <MermaidBody code={code} showSource={showSource} notLoaded={notLoaded} error={error} svg={svg} />
    </div>
  );
}

// MermaidBody is what the frame shows below its head, chosen from the viewer's state in this order: the source when
// asked for, the failure of a chunk that did not arrive, an error of the diagram, a quiet line until the drawing is
// ready, then the drawing. Its own component so that a test can render each state, which effects reach only in a
// browser.
export function MermaidBody({ code, showSource, notLoaded, error, svg }) {
  if (showSource) {
    return <pre className="at-mmd-source">{code}</pre>;
  }
  if (notLoaded) {
    // The source still shows with the button above; a reload brings the chunks of the server's current build.
    return (
      <div className="at-mmd-failed" role="alert">
        <span>{t('This part of the app could not be loaded. Reload the page.')}</span>
        <button type="button" className="at-btn" onClick={() => location.reload()}>
          <RotateCcw size={13} aria-hidden="true" /> {t('Reload')}
        </button>
      </div>
    );
  }
  if (error) {
    return (
      <div className="at-mmd-error">
        <div>{t('Mermaid error: {message}', { message: error })}</div>
        <pre>{code}</pre>
      </div>
    );
  }
  if (!svg) {
    return (
      <div className="at-mmd-loading" role="status">
        {t('Loading the diagram…')}
      </div>
    );
  }
  return <div className="at-mmd-diagram" dangerouslySetInnerHTML={{ __html: svg }} />;
}
