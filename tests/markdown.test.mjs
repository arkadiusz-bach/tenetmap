import test from 'node:test';
import assert from 'node:assert/strict';
import { buildSync } from 'esbuild';
import { mkdtempSync, writeFileSync, rmSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { pathToFileURL } from 'node:url';

// The Markdown of descriptions and comments comes from agents and people, so it renders without raw HTML:
// a script, an event handler or a javascript: link in the text never reaches the page.
// The bundle sits inside node_modules so that react and the markdown packages load from there as they are.
const dir = mkdtempSync(join(resolve('node_modules'), '.tenetmap-md-'));
const entry = join(dir, 'entry.jsx');
writeFileSync(entry, `
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import Markdown from ${JSON.stringify(resolve('src/Markdown.jsx'))};
export const render = (text) => renderToStaticMarkup(<Markdown>{text}</Markdown>);
`);
const out = join(dir, 'entry.mjs');
buildSync({
  entryPoints: [entry], bundle: true, format: 'esm', platform: 'node', outfile: out, logLevel: 'silent',
  loader: { '.css': 'empty' }, packages: 'external', jsx: 'automatic',
});
const { render } = await import(pathToFileURL(out).href);
rmSync(dir, { recursive: true, force: true });

test('markdown drops scripts, event handlers and javascript links', () => {
  const html = render([
    '### Co obowiązuje',
    '',
    '<script>alert(1)</script>',
    '',
    '<img src="x" onerror="alert(1)">',
    '',
    '[link](javascript:alert(1)) and [site](https://example.com)',
  ].join('\n'));
  assert.match(html, /<h3>Co obowiązuje<\/h3>/);
  assert.doesNotMatch(html, /<script/i);
  assert.doesNotMatch(html, /onerror/i);
  assert.doesNotMatch(html, /<img/i);
  assert.doesNotMatch(html, /javascript:/i);
  assert.match(html, /href="https:\/\/example.com"[^>]*rel="noopener noreferrer"/);
});

test('markdown keeps lists, code and a mermaid block as code', () => {
  const html = render('- `internal/store/tasks.go:421` claim\n- two\n\n```mermaid\ngraph LR; a-->b\n```');
  assert.match(html, /<ul>[\s\S]*<code>internal\/store\/tasks.go:421<\/code>/);
  assert.match(html, /<pre><code class="language-mermaid">graph LR; a--&gt;b/);
});

test('a picture of the text is a thumbnail that opens in full size (TEN-132)', () => {
  const html = render('Bug:\n\n![Zrzut ekranu.png](/api/attachments/0193a4b5-0000-7000-8000-000000000001)');
  assert.match(html, /<button type="button" class="md-img"[^>]*aria-label="Open the picture Zrzut ekranu.png"/);
  assert.match(html, /<img src="\/api\/attachments\/0193a4b5-0000-7000-8000-000000000001" alt="Zrzut ekranu.png" loading="lazy"\/>/);
  assert.doesNotMatch(render('![x](javascript:alert(1))'), /javascript:/i);
});
