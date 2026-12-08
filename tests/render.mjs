// Components rendered to HTML in a test: the given entry is bundled with esbuild as the app is (styles left out,
// JSX through React), then imported. Not a test file itself; tests import it.
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';

const root = fileURLToPath(new URL('..', import.meta.url));

// tiptap's editor says on every render on the server that it will not render at once ("SSR detected…"), as it
// should there. quiet(render) runs render with that one notice left out; every other warning is still printed.
export function quiet(render) {
  const { warn } = console;
  console.warn = (...args) => {
    if (!String(args[0]).startsWith('SSR detected.')) warn(...args);
  };
  try {
    return render();
  } finally {
    console.warn = warn;
  }
}

// entry is the source of a module at the root of the repository (import './src/…'); the answer is its exports.
// stubs, when given, stand in for modules the entry reaches, for a test that looks at how a component uses another
// one: each key is the end of an imported path ('/ConfirmDialog.jsx') and its value the source put in its place.
export async function bundle(entry, stubs = {}) {
  const ends = Object.keys(stubs);
  const special = /[.*+?^${}()|[\]\\]/g;
  const stubbing = {
    name: 'stubs',
    setup(builder) {
      const filter = new RegExp('(' + ends.map((end) => end.replace(special, '\\$&')).join('|') + ')$');
      builder.onResolve({ filter }, (args) => ({
        path: ends.find((end) => args.path.endsWith(end)),
        namespace: 'stub',
      }));
      builder.onLoad({ filter: /.*/, namespace: 'stub' }, (args) => ({
        contents: stubs[args.path],
        loader: 'jsx',
        resolveDir: root,
      }));
    },
  };
  const out = await build({
    stdin: { contents: entry, resolveDir: root, loader: 'jsx' },
    bundle: true,
    format: 'esm',
    platform: 'node',
    write: false,
    logLevel: 'silent',
    loader: { '.css': 'empty' },
    plugins: ends.length ? [stubbing] : [],
    // React's server renderer requires Node's own modules.
    banner: { js: "import { createRequire } from 'node:module'; const require = createRequire(import.meta.url);" },
  });
  const dir = mkdtempSync(join(tmpdir(), 'tenetmap-render-'));
  const file = join(dir, 'parts.mjs');
  writeFileSync(file, out.outputFiles[0].text);
  try {
    return await import(pathToFileURL(file).href);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}
