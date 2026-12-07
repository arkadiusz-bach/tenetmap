import React, { useEffect, useRef, useState } from 'react';
import { t } from './i18n.mjs';

// A ```mermaid block of a description, drawn as a diagram. Mermaid is large, so it loads only when a page shows such a
// block, as a file of its own the browser then keeps. Until it loads, and when it cannot draw the text, the block
// stays the code it is. Mermaid runs with securityLevel strict (no scripts, no clicks, labels as text) and takes its
// colours from the app's light or dark theme. The ELK layout is left out of the build (its license), so a diagram that
// asks for it stays code.

let loading = null;
const loadMermaid = () => {
  loading ||= import('mermaid').then((m) => m.default).catch((e) => {
    loading = null;
    throw e;
  });
  return loading;
};

// The colours of the app at this moment (web/style.css tokens), so a diagram follows the theme.
function themeVariables() {
  const css = getComputedStyle(document.documentElement);
  const v = (name, fallback) => css.getPropertyValue(name).trim() || fallback;
  const dark = document.documentElement.dataset.theme === 'dark';
  return {
    darkMode: dark,
    background: v('--surface', dark ? '#202938' : '#ffffff'),
    primaryColor: v('--soft', dark ? '#293447' : '#f6f8fb'),
    primaryTextColor: v('--ink', dark ? '#eff4fc' : '#172539'),
    primaryBorderColor: v('--line', dark ? '#384559' : '#dce2ea'),
    secondaryColor: v('--accentbg', dark ? '#293857' : '#eef3ff'),
    tertiaryColor: v('--surface', dark ? '#202938' : '#ffffff'),
    lineColor: v('--dim', dark ? '#a4b1c4' : '#778598'),
    textColor: v('--ink', dark ? '#eff4fc' : '#172539'),
    noteBkgColor: v('--accentbg', dark ? '#293857' : '#eef3ff'),
    noteTextColor: v('--ink', dark ? '#eff4fc' : '#172539'),
    fontFamily: getComputedStyle(document.body).fontFamily,
    fontSize: '13px',
  };
}

// The theme of the page as a value that changes when the user switches it.
function useTheme() {
  const [theme, setTheme] = useState(() => (typeof document === 'undefined' ? 'light' : document.documentElement.dataset.theme || 'light'));
  useEffect(() => {
    const watch = new MutationObserver(() => setTheme(document.documentElement.dataset.theme || 'light'));
    watch.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    return () => watch.disconnect();
  }, []);
  return theme;
}

let counter = 0;

export default function MermaidBlock({ code }) {
  const theme = useTheme();
  const [state, setState] = useState({ svg: null, failed: false });
  const id = useRef('mmd-' + ++counter);
  useEffect(() => {
    let alive = true;
    loadMermaid()
      .then(async (mermaid) => {
        // layout dagre: the ELK layout (elkjs) is not in the build, see scripts/build.mjs.
        mermaid.initialize({ startOnLoad: false, securityLevel: 'strict', layout: 'dagre', theme: 'base', themeVariables: themeVariables(),
          sequence: { actorMargin: 24, boxMargin: 6, messageMargin: 28 }, flowchart: { padding: 8 } });
        const { svg } = await mermaid.render(id.current + '-' + theme, code);
        if (alive) setState({ svg, failed: false });
      })
      .catch(() => {
        // Mermaid leaves an element with its error message in the page; the code block says enough.
        document.getElementById('d' + id.current + '-' + theme)?.remove();
        if (alive) setState({ svg: null, failed: true });
      });
    return () => {
      alive = false;
    };
  }, [code, theme]);
  if (state.svg) {
    return <div className="md-mermaid" role="img" aria-label={t('Diagram')} dangerouslySetInnerHTML={{ __html: state.svg }} />;
  }
  return (
    <pre className={'md-mermaid-code' + (state.failed ? ' failed' : '')} title={state.failed ? t('The diagram could not be drawn') : undefined}>
      <code className="language-mermaid">{code}</code>
    </pre>
  );
}
