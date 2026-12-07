// Builds the interface into web/assets/: JavaScript as ES modules split into files named by the hash of their
// content, so a browser keeps every file it has until that file changes. The libraries come out as files of their
// own (React, Markdown, the editor), which stay the same across releases of the app; Mermaid loads only on a page
// with a diagram. web/assets/index.html is web/index.html pointing at the files of this build; the server sends it
// first and the hashed files with a cache of a year.
import { build } from 'esbuild';
import { readFileSync, rmSync, writeFileSync } from 'node:fs';
import { basename } from 'node:path';

const out = 'web/assets';

// Groups of libraries: each becomes an entry of its own, so the code it shares with the app lands in a chunk that only
// changes when the libraries do. The entries are never loaded; they only draw the borders of the chunks.
const vendors = {
  'lib-react': ['react', 'react-dom/client'],
  'lib-markdown': ['react-markdown', 'remark-gfm'],
  'lib-editor': ['@tiptap/core', '@tiptap/react', '@tiptap/starter-kit', '@tiptap/markdown', '@tiptap/extension-list',
    '@tiptap/extension-table', '@tiptap/extensions'],
};

const vendorEntries = {
  name: 'vendor-entries',
  setup(b) {
    b.onResolve({ filter: /^vendor:/ }, (args) => ({ path: args.path.slice(7), namespace: 'vendor' }));
    b.onLoad({ filter: /.*/, namespace: 'vendor' }, (args) => ({
      contents: vendors[args.path].map((pkg, i) => `export * as m${i} from ${JSON.stringify(pkg)};`).join('\n'),
      resolveDir: process.cwd(),
    }));
  },
};

// elkjs (EPL-2.0 or GPL-3.0-or-later), the ELK layout of Mermaid, stays out of the build by the owner's decision of
// 2026-12-07: its import gets a stub that refuses, so a diagram asking for layout: elk shows as code.
const withoutElk = {
  name: 'without-elk',
  setup(b) {
    b.onResolve({ filter: /^elkjs(\/|$)/ }, () => ({ path: 'elkjs', namespace: 'without-elk' }));
    b.onLoad({ filter: /.*/, namespace: 'without-elk' }, () => ({
      contents: "export default class ELK { constructor() { throw new Error('The ELK layout is not part of Tenetmap.'); } }",
    }));
  },
};

rmSync(out, { recursive: true, force: true });
const result = await build({
  entryPoints: [{ in: 'src/app.jsx', out: 'app' }, ...Object.keys(vendors).map((name) => ({ in: 'vendor:' + name, out: name }))],
  bundle: true,
  format: 'esm',
  splitting: true,
  minify: true,
  outdir: out,
  entryNames: '[name]-[hash]',
  chunkNames: 'chunks/[name]-[hash]',
  assetNames: 'assets/[name]-[hash]',
  legalComments: 'linked',
  metafile: true,
  plugins: [vendorEntries, withoutElk],
  logLevel: 'warning',
});

// The page points at the entry of the app and its stylesheet.
const outputs = result.metafile.outputs;
const app = Object.keys(outputs).find((file) => outputs[file].entryPoint === 'src/app.jsx');
const css = outputs[app].cssBundle;
const url = (file) => '/assets/' + file.slice(out.length + 1);
// The chunks the app imports at start are announced with the page, so the browser fetches them side by side.
const preload = outputs[app].imports.filter((i) => i.kind === 'import-statement')
  .map((i) => `<link rel="modulepreload" href="${url(i.path)}" />`).join('\n    ');
const page = readFileSync('web/index.html', 'utf8')
  .replace('href="/app.css"', `href="${url(css)}"`)
  .replace('<script type="module" src="/app.js"></script>', `<script type="module" src="${url(app)}"></script>`)
  .replace('</head>', (preload ? '  ' + preload + '\n  ' : '') + '</head>');
if (!page.includes(url(app)) || !page.includes(url(css))) throw new Error('web/index.html has no /app.js or /app.css to replace');
writeFileSync(out + '/index.html', page);
console.log(`built ${basename(app)} and ${Object.keys(outputs).length - 1} more files into ${out}`);
