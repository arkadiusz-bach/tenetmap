import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { bundle } from './render.mjs';

// The status and priority icons as icons.md of the plan draws them: a 14 px box by default, role img with the
// translated name, colours only from the tokens, which src/shell/shell.css defines for both themes.
const parts = bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import StatusIcon from './src/shell/icons/StatusIcon.jsx';
import PriorityIcon from './src/shell/icons/PriorityIcon.jsx';
export const html = (Icon, props) => renderToStaticMarkup(React.createElement(Icon, props));
export { StatusIcon, PriorityIcon };
`);

const STATUSES = {
  triage: ['Triage', '--st-triage'],
  backlog: ['Backlog', '--st-backlog'],
  todo: ['To do', '--st-todo'],
  in_progress: ['In progress', '--st-progress'],
  blocked: ['Blocked', '--st-blocked'],
  review: ['To review', '--st-review'],
  done: ['Done', '--st-done'],
  canceled: ['Canceled', '--st-canceled'],
};

test('a status icon names its status and draws in its token', async () => {
  const { html, StatusIcon } = await parts;
  const drawn = new Set();
  for (const [status, [name, token]] of Object.entries(STATUSES)) {
    const svg = html(StatusIcon, { status });
    assert.match(svg, /^<svg [^>]*width="14" height="14" viewBox="0 0 14 14"/, status);
    assert.match(svg, new RegExp(`role="img" aria-label="${name}"`), status);
    assert.ok(svg.includes(`var(${token})`), status + ' uses ' + token);
    assert.ok(!/#[0-9a-f]{3,6}\b/i.test(svg), status + ' has no colour of its own');
    drawn.add(svg.replace(/var\(--st-[a-z]+\)/g, 'C').replace(/aria-label="[^"]*"/, ''));
  }
  assert.equal(drawn.size, 8, 'each status has its own drawing, colour aside');
  assert.match(html(StatusIcon, { status: 'done', size: 28 }), /width="28" height="28"/);
  // The check and the cross are cut out of the disc with the surface's colour, in both themes.
  assert.ok(html(StatusIcon, { status: 'done' }).includes('stroke="var(--surface)"'));
  assert.ok(html(StatusIcon, { status: 'canceled' }).includes('stroke="var(--surface)"'));
  assert.match(html(StatusIcon, { status: 'later' }), /aria-label="later"/, 'an unknown status keeps its word');
});

test('a priority icon names its priority', async () => {
  const { html, PriorityIcon } = await parts;
  const names = { urgent: 'Urgent', high: 'High', medium: 'Medium', low: 'Low', '': 'No priority' };
  for (const [priority, name] of Object.entries(names)) {
    const svg = html(PriorityIcon, { priority });
    assert.match(svg, /^<svg [^>]*width="14" height="14" viewBox="0 0 14 14"/, priority);
    assert.match(svg, new RegExp(`role="img" aria-label="${name}"`), priority);
  }
  assert.match(html(PriorityIcon, {}), /aria-label="No priority"/);
  const bars = (priority) => html(PriorityIcon, { priority }).match(/<rect [^>]*>/g) || [];
  assert.deepEqual(bars('low').map((bar) => bar.includes('opacity')), [false, true, true]);
  assert.deepEqual(bars('medium').map((bar) => bar.includes('opacity')), [false, false, true]);
  assert.deepEqual(bars('high').map((bar) => bar.includes('opacity')), [false, false, false]);
  assert.equal((html(PriorityIcon, {}).match(/<circle /g) || []).length, 3, 'no priority is three dots');
  assert.ok(html(PriorityIcon, { priority: 'urgent' }).includes('fill="var(--st-blocked)"'));
});

test('no rule colours the status of cu-status, a class no component draws any more', () => {
  const css = readFileSync(new URL('../src/shell/shell.css', import.meta.url), 'utf8');
  assert.doesNotMatch(css, /\.cu-status\b/);
});

test('the status tokens are defined for the light and the dark theme', () => {
  const css = readFileSync(new URL('../src/shell/shell.css', import.meta.url), 'utf8');
  const block = (selector) => {
    const at = css.indexOf(selector + ' {');
    assert.ok(at >= 0, selector);
    return css.slice(at, css.indexOf('}', at));
  };
  const light = block(':root');
  const dark = block(":root[data-theme='dark']");
  for (const [, token] of Object.values(STATUSES)) {
    assert.match(light, new RegExp(token + ':\\s*#[0-9a-f]{6};'), token + ' light');
    assert.match(dark, new RegExp(token + ':\\s*#[0-9a-f]{6};'), token + ' dark');
  }
});
