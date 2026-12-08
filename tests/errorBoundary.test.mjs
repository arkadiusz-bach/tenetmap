import test from 'node:test';
import assert from 'node:assert/strict';
import { bundle } from './render.mjs';

// What a page or a window that stopped working shows (src/shell/ErrorBoundary.jsx). A page offers Reload; a window
// offers Close, as a reload would bring back the window that the address names (?task=) and the same failure.
const load = () => bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import ErrorBoundary, { CrashNotice } from './src/shell/ErrorBoundary.jsx';
export { React, renderToStaticMarkup, ErrorBoundary, CrashNotice };
`);
const text = (html) => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();

test('a page that stopped working offers Reload, a window offers Close', async () => {
  const { React, renderToStaticMarkup, CrashNotice } = await load();
  const page = renderToStaticMarkup(React.createElement(CrashNotice));
  assert.match(page, /role="alert"/);
  assert.match(text(page), /This page stopped working/);
  assert.match(text(page), /Reload/);
  const window = renderToStaticMarkup(React.createElement(CrashNotice, { onClose() {} }));
  assert.match(window, /role="alert"/);
  assert.match(text(window), /^This window stopped working The rest of the app still works\. Close the window/);
  const buttons = [...window.matchAll(/<button[^>]*>([\s\S]*?)<\/button>/g)].map(([, inside]) => text(inside));
  assert.deepEqual(buttons, ['Close']);
});

test('another window, task or page gets a fresh try', async () => {
  const { ErrorBoundary } = await load();
  const failed = { error: new Error('broken'), resetKey: 'orders task ORD-1' };
  assert.deepEqual(ErrorBoundary.getDerivedStateFromProps({ resetKey: 'orders task ORD-2' }, failed),
    { error: null, resetKey: 'orders task ORD-2' });
  assert.equal(ErrorBoundary.getDerivedStateFromProps({ resetKey: 'orders task ORD-1' }, failed), null);
});
