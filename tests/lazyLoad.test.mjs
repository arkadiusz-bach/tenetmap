import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { build } from 'esbuild';
import { chunkLoadFailed, lazyLoad } from '../src/shell/lazyLoad.mjs';
import { bundle } from './render.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));

// A load whose promise the test settles by hand.
function deferredLoad() {
  const calls = [];
  const load = () =>
    new Promise((resolve, reject) => {
      calls.push({ resolve, reject });
    });
  return { load, calls };
}

test('every caller waits for the same promise and the code loads once', async () => {
  const { load, calls } = deferredLoad();
  const part = lazyLoad(load);
  const first = part.load();
  const second = part.load();
  assert.equal(first, second, 'one promise for every caller');
  assert.equal(calls.length, 1, 'one load for every caller');
  assert.equal(part.current(), undefined, 'nothing before the code arrives');

  const module = { default: 'mermaid' };
  calls[0].resolve(module);
  assert.equal(await first, module);
  assert.equal(part.current(), module, 'the code at hand once it arrived');
  assert.equal(part.load(), first, 'a later caller gets the same settled promise');
  assert.equal(calls.length, 1, 'and nothing loads again');
});

test('a failed load is forgotten, so the next call tries again', async () => {
  const { load, calls } = deferredLoad();
  const part = lazyLoad(load);
  const first = part.load();
  const waiting = part.load();
  const gone = new TypeError('Failed to fetch dynamically imported module: http://127.0.0.1:8765/chunks/x-ABC.js');
  calls[0].reject(gone);
  await assert.rejects(first, gone);
  await assert.rejects(waiting, gone, 'everybody who waited hears of the failure');
  assert.equal(part.current(), undefined);

  const retry = part.load();
  assert.notEqual(retry, first, 'a new attempt');
  assert.equal(calls.length, 2);
  calls[1].resolve('loaded');
  assert.equal(await retry, 'loaded');
  assert.equal(part.current(), 'loaded');
});

test('a load that throws at once fails like one that rejects', async () => {
  let calls = 0;
  const part = lazyLoad(() => {
    calls += 1;
    if (calls === 1) throw new Error('no chunk');
    return 'second';
  });
  const failed = part.load();
  assert.ok(failed instanceof Promise, 'a promise even when load throws');
  await assert.rejects(failed, /no chunk/);
  assert.equal(await part.load(), 'second');
  assert.equal(calls, 2);
});

test('the listeners hear once, when the code arrives; one that left hears nothing', async () => {
  const { load, calls } = deferredLoad();
  const part = lazyLoad(load);
  const heard = [];
  part.subscribe(() => heard.push('a'));
  const leave = part.subscribe(() => heard.push('b'));
  leave();

  const failed = part.load();
  calls[0].reject(new Error('offline'));
  await assert.rejects(failed);
  assert.deepEqual(heard, [], 'a failure changes nothing to hear about');

  const loaded = part.load();
  calls[1].resolve('icons');
  await loaded;
  assert.deepEqual(heard, ['a']);
  await part.load();
  assert.deepEqual(heard, ['a'], 'not again for a later caller');
});

test('a listener that throws neither fails the load nor keeps the others from hearing', async () => {
  const part = lazyLoad(() => Promise.resolve('icons'));
  const heard = [];
  const broken = new Error('the listener broke');
  part.subscribe(() => {
    throw broken;
  });
  part.subscribe(() => heard.push('after'));
  const logged = [];
  const { error } = console;
  console.error = (...args) => logged.push(args);
  try {
    assert.equal(await part.load(), 'icons');
  } finally {
    console.error = error;
  }
  assert.deepEqual(heard, ['after']);
  assert.equal(part.current(), 'icons');
  assert.equal(await part.load(), 'icons', 'a later caller gets the value, not the listener error');
  assert.deepEqual(logged, [[broken]], 'the error still shows in the console');
});

test('a chunk that did not arrive is told apart from an error of the code that did', () => {
  for (const message of [
    'Failed to fetch dynamically imported module: http://127.0.0.1:8765/chunks/flowDiagram-JAYNFW54-QXXBLFPE.js',
    'error loading dynamically imported module: http://127.0.0.1:8765/chunks/mermaid.core-KMM35SOG.js',
    'Importing a module script failed.',
  ]) {
    assert.equal(chunkLoadFailed(new TypeError(message)), true, message);
  }
  for (const error of [
    new Error('Parse error on line 2'),
    new TypeError("Cannot read properties of undefined (reading 'x')"),
    new Error('Failed to fetch dynamically imported module'), // not a TypeError: thrown by code, not by the loader
    'Failed to fetch dynamically imported module',
    undefined,
    null,
  ]) {
    assert.equal(chunkLoadFailed(error), false, String(error));
  }
});

// The loaders built as `npm run build` builds the app, into chunks, then loaded from them. A bundle without chunks
// (tests/render.mjs) cannot show this: there a CommonJS package's functions come as named exports, while a chunk of
// its own hands them over as its default export.
test('from the chunks of a split build the loaders give the views what they call', async () => {
  const dir = mkdtempSync(join(tmpdir(), 'tenetmap-chunks-'));
  try {
    await build({
      stdin: { contents: "export * from './src/atlas/lazyParts.mjs';", resolveDir: root, loader: 'js' },
      bundle: true,
      splitting: true,
      format: 'esm',
      outdir: dir,
      entryNames: '[name]',
      chunkNames: 'chunks/[name]-[hash]',
      logLevel: 'silent',
    });
    writeFileSync(join(dir, 'package.json'), '{"type": "module"}');
    const { fileIcons, mermaidCode } = await import(pathToFileURL(join(dir, 'stdin.js')).href);

    const icons = await fileIcons.load();
    assert.equal(typeof icons.getIcon, 'function', 'FileIcon calls getIcon');
    assert.match(icons.getIcon('main.go').svg, /^<svg /);
    assert.equal(fileIcons.current(), icons);

    const mermaid = await mermaidCode.load();
    assert.equal(typeof mermaid.initialize, 'function', 'MermaidViewer calls initialize');
    assert.equal(typeof mermaid.render, 'function', 'and render');
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

// The views rendered on the server side of React, where effects do not run: what they show before a chunk arrives,
// and, through MermaidBody and a loaded fileIcons, what they show once it arrived or failed. One bundle serves the
// tests below; only the last one loads the icons.
const views = bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import MermaidViewer, { MermaidBody } from './src/atlas/MermaidViewer.jsx';
import { FileIcon, FolderIcon } from './src/atlas/FileIcon.jsx';
import { fileIcons } from './src/atlas/lazyParts.mjs';
export { React, renderToStaticMarkup, MermaidViewer, MermaidBody, FileIcon, FolderIcon, fileIcons };
`);

// renderer gives render(node): the node as HTML, with what React or a component prints meanwhile kept in printed.
// Every warning is a finding, so each test expects printed to stay empty.
function renderer(renderToStaticMarkup, printed) {
  return (node) => {
    const { warn, error } = console;
    console.warn = (...args) => printed.push(args.join(' '));
    console.error = (...args) => printed.push(args.join(' '));
    try {
      return renderToStaticMarkup(node);
    } finally {
      console.warn = warn;
      console.error = error;
    }
  };
}

test('before its chunk arrives a diagram shows its frame with a quiet line where the diagram goes', async () => {
  const { React, renderToStaticMarkup, MermaidViewer } = await views;
  const printed = [];
  const render = renderer(renderToStaticMarkup, printed);
  const h = React.createElement;

  const diagram = render(h(MermaidViewer, { code: 'graph TD; A-->B', caption: 'Order flow' }));
  assert.match(diagram, /^<div class="at-mmd">/);
  assert.match(diagram, /<span class="at-mmd-caption">Order flow<\/span>/);
  assert.match(diagram, /<button type="button" class="at-btn"[^>]*>Source<\/button>/);
  assert.match(diagram, /<div class="at-mmd-loading" role="status">Loading the diagram…<\/div>/);
  assert.doesNotMatch(diagram, /style=/);
  assert.match(render(h(MermaidViewer, { code: 'graph TD; A-->B' })), /<span class="at-mmd-caption">Mermaid<\/span>/);
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});

test('the frame of a diagram says what to do when its code did not arrive, and still shows the source', async () => {
  const { React, renderToStaticMarkup, MermaidBody } = await views;
  const printed = [];
  const render = renderer(renderToStaticMarkup, printed);
  const h = React.createElement;
  const code = 'graph TD; A-->B';
  const source = '<pre class="at-mmd-source">graph TD; A--&gt;B</pre>';

  // A failed load wins over an error or a drawing of earlier code.
  const failed = render(h(MermaidBody, { code, notLoaded: true, error: 'Parse error', svg: '<svg id="old"></svg>' }));
  assert.match(
    failed,
    /^<div class="at-mmd-failed" role="alert"><span>This part of the app could not be loaded\. Reload the page\.<\/span><button type="button" class="at-btn"><svg [^>]*lucide-rotate-ccw[^>]*>.*<\/svg> Reload<\/button><\/div>$/,
    failed,
  );
  assert.equal(render(h(MermaidBody, { code, notLoaded: true, showSource: true })), source);

  assert.equal(
    render(h(MermaidBody, { code, error: 'Parse error on line 2', svg: '<svg id="old"></svg>' })),
    '<div class="at-mmd-error"><div>Mermaid error: Parse error on line 2</div><pre>graph TD; A--&gt;B</pre></div>',
  );
  assert.equal(
    render(h(MermaidBody, { code, svg: '<svg id="drawn"></svg>' })),
    '<div class="at-mmd-diagram"><svg id="drawn"></svg></div>',
  );
  assert.equal(render(h(MermaidBody, { code, svg: '<svg id="drawn"></svg>', showSource: true })), source);
  assert.equal(
    render(h(MermaidBody, { code, svg: '' })),
    '<div class="at-mmd-loading" role="status">Loading the diagram…</div>',
  );
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});

test('a file shows a neutral glyph of its size until the icons arrive, then its own icon in the same box', async () => {
  const { React, renderToStaticMarkup, FileIcon, FolderIcon, fileIcons } = await views;
  const printed = [];
  const render = renderer(renderToStaticMarkup, printed);
  const h = React.createElement;

  assert.equal(fileIcons.current(), undefined, 'no test before this one loads the icons');
  for (const size of [14, 15]) {
    const file = render(h(FileIcon, { filename: 'src/atlas/WikiView.jsx', size }));
    assert.match(
      file,
      new RegExp(`^<span class="at-file-icon" style="width:${size}px;height:${size}px" aria-hidden="true"><svg [^>]*width="${size}" height="${size}"`),
      file,
    );
    assert.match(file, /lucide-file/, 'the neutral glyph is lucide\'s file');
  }
  assert.match(render(h(FileIcon, { filename: '' })), /width:15px;height:15px/, 'the default size stays 15');

  // Once loaded, the icon is the one of the file's base name: a whole path would miss an icon chosen by the name, as
  // Dockerfile's.
  const icons = await fileIcons.load();
  for (const [filename, base] of [
    ['cmd/tenetmap/main.go', 'main.go'],
    ['deploy/Dockerfile', 'Dockerfile'],
  ]) {
    for (const size of [14, 15]) {
      assert.equal(
        render(h(FileIcon, { filename, size })),
        `<span class="at-file-icon" style="width:${size}px;height:${size}px" aria-hidden="true">${icons.getIcon(base).svg}</span>`,
        filename,
      );
    }
  }

  const folder = render(h(FolderIcon, { name: 'src', open: true }));
  assert.match(folder, /^<svg aria-hidden="true" width="15" height="15" viewBox="0 0 24 24" class="at-folder-icon">/);
  assert.doesNotMatch(folder, /style=/);
  assert.deepEqual(printed, [], 'nothing printed while rendering');
});
