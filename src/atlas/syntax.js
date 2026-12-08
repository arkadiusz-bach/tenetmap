import hljs from 'highlight.js/lib/core';
import bash from 'highlight.js/lib/languages/bash';
import css from 'highlight.js/lib/languages/css';
import dockerfile from 'highlight.js/lib/languages/dockerfile';
import go from 'highlight.js/lib/languages/go';
import ini from 'highlight.js/lib/languages/ini';
import javascript from 'highlight.js/lib/languages/javascript';
import json from 'highlight.js/lib/languages/json';
import makefile from 'highlight.js/lib/languages/makefile';
import markdown from 'highlight.js/lib/languages/markdown';
import python from 'highlight.js/lib/languages/python';
import sql from 'highlight.js/lib/languages/sql';
import typescript from 'highlight.js/lib/languages/typescript';
import xml from 'highlight.js/lib/languages/xml';
import yaml from 'highlight.js/lib/languages/yaml';

hljs.registerLanguage('go', go);
hljs.registerLanguage('typescript', typescript);
hljs.registerLanguage('javascript', javascript);
hljs.registerLanguage('python', python);
hljs.registerLanguage('json', json);
hljs.registerLanguage('yaml', yaml);
hljs.registerLanguage('bash', bash);
hljs.registerLanguage('shell', bash);
hljs.registerLanguage('sh', bash);
hljs.registerLanguage('sql', sql);
hljs.registerLanguage('css', css);
hljs.registerLanguage('html', xml);
hljs.registerLanguage('xml', xml);
hljs.registerLanguage('markdown', markdown);
hljs.registerLanguage('md', markdown);
hljs.registerLanguage('dockerfile', dockerfile);
hljs.registerLanguage('toml', ini);
hljs.registerLanguage('ini', ini);
hljs.registerLanguage('makefile', makefile);

const LANG_ALIASES = {
  ts: 'typescript',
  tsx: 'typescript',
  mts: 'typescript',
  cts: 'typescript',
  js: 'javascript',
  jsx: 'javascript',
  mjs: 'javascript',
  cjs: 'javascript',
  py: 'python',
  yml: 'yaml',
  zsh: 'bash',
};

function escapeHtml(text) {
  return String(text)
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;');
}

export function resolveHighlightLang(language, filename = '') {
  const norm = String(language || '').toLowerCase().trim();
  const mapped = LANG_ALIASES[norm] || norm;
  if (mapped && hljs.getLanguage(mapped)) return mapped;

  const base = String(filename || '').split('/').pop()?.toLowerCase() || '';
  if (base === 'makefile') return 'makefile';
  if (base === 'dockerfile' || base.endsWith('.dockerfile')) return 'dockerfile';
  const ext = base.includes('.') ? base.split('.').pop() : '';
  const extMapped = LANG_ALIASES[ext] || ext;
  if (extMapped && hljs.getLanguage(extMapped)) return extMapped;
  return null;
}

/**
 * Highlights a code string and splits it into per-line HTML strings while
 * properly closing/reopening multi-line <span class="hljs-..."> tags across lines.
 */
export function highlightCodeLines(code, language, filename = '') {
  const raw = String(code ?? '');
  const rawLines = raw.split(/\r?\n/);
  const lang = resolveHighlightLang(language, filename);

  // Skip highlighting very large files to keep UI instant
  if (!lang || raw.length > 160_000) {
    return rawLines.map((line) => escapeHtml(line));
  }

  let html;
  try {
    html = hljs.highlight(raw, { language: lang, ignoreIllegals: true }).value;
  } catch {
    return rawLines.map((line) => escapeHtml(line));
  }

  const lines = html.split(/\r?\n/);
  const openStack = [];
  const tagRe = /<(\/?)span([^>]*)>/g;

  return lines.map((line) => {
    const prefix = openStack.join('');
    let m;
    tagRe.lastIndex = 0;
    while ((m = tagRe.exec(line)) !== null) {
      if (m[1] === '/') {
        openStack.pop();
      } else {
        openStack.push(`<span${m[2]}>`);
      }
    }
    const suffix = '</span>'.repeat(openStack.length);
    return prefix + line + suffix;
  });
}

export function highlightBlockHtml(code, language) {
  const lang = resolveHighlightLang(language);
  if (!lang || String(code).length > 80_000) return escapeHtml(code);
  try {
    return hljs.highlight(String(code), { language: lang, ignoreIllegals: true }).value;
  } catch {
    return escapeHtml(code);
  }
}
