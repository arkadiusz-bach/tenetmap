import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { CHIP_TONES, chipTone, nextTab } from '../src/shell/pageParts.mjs';
import { bundle } from './render.mjs';

const tabs = [{ id: 'all' }, { id: 'active' }, { id: 'backlog' }];

test('the arrows move to the next tab and wrap, Home and End go to the ends', () => {
  assert.equal(nextTab(tabs, 0, 'ArrowRight'), 1);
  assert.equal(nextTab(tabs, 2, 'ArrowRight'), 0);
  assert.equal(nextTab(tabs, 0, 'ArrowLeft'), 2);
  assert.equal(nextTab(tabs, 1, 'ArrowLeft'), 0);
  assert.equal(nextTab(tabs, 1, 'Home'), 0);
  assert.equal(nextTab(tabs, 0, 'End'), 2);
  assert.equal(nextTab(tabs, -1, 'ArrowRight'), 0, 'no tab chosen yet: the first');
  assert.equal(nextTab(tabs, -1, 'ArrowLeft'), 2, 'no tab chosen yet: the last');
  assert.equal(nextTab(tabs, 1, 'ArrowDown'), -1, 'other keys are not the tabs\' own');
  assert.equal(nextTab(tabs, 1, 'Enter'), -1);
  assert.equal(nextTab([], -1, 'ArrowRight'), -1);
});

test('a chip has one of five tones, neutral unless told', () => {
  assert.deepEqual(CHIP_TONES, ['neutral', 'accent', 'ok', 'warn', 'danger']);
  for (const tone of CHIP_TONES) assert.equal(chipTone(tone), tone);
  assert.equal(chipTone(undefined), 'neutral');
  assert.equal(chipTone('purple'), 'neutral');
});

const parts = bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { Chip, EmptyState, Field, PageHeader, Section, Tabs } from './src/shell/Page.jsx';
import PageStub from './src/shell/PageStub.jsx';
export const h = React.createElement;
export const html = (node) => renderToStaticMarkup(node);
export { Chip, EmptyState, Field, PageHeader, Section, Tabs, PageStub };
`);
const text = (markup) => markup.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ').trim();

test('the page header: the title, the subtitle beside it, the actions on the right', async () => {
  const { h, html, PageHeader } = await parts;
  const header = html(h(PageHeader, { title: 'Iterations', subtitle: '3 planned', actions: h('button', null, 'New iteration') }));
  assert.match(header, /^<header class="pg-header"><h2 class="pg-title">Iterations<\/h2><span class="pg-subtitle">3 planned<\/span><div class="pg-actions"><button>New iteration<\/button><\/div><\/header>$/);
  assert.equal(html(h(PageHeader, { title: 'Iterations' })), '<header class="pg-header"><h2 class="pg-title">Iterations</h2></header>');
});

test('tabs: a tab list, the chosen tab selected and the only one in the tab order', async () => {
  const { h, html, Tabs } = await parts;
  const items = [{ id: 'all', label: 'All', count: 12 }, { id: 'active', label: 'Active', count: 0 }, { id: 'backlog', label: 'Backlog' }];
  const markup = html(h(Tabs, { items, value: 'active', onChange() {}, label: 'Views' }));
  assert.match(markup, /^<div class="pg-tabs" role="tablist" aria-label="Views">/);
  const found = [...markup.matchAll(/<button type="button" role="tab" class="([^"]*)" aria-selected="(true|false)" tabindex="(-?\d)"[^>]*>(.*?)<\/button>/g)];
  assert.deepEqual(found.map(([, , selected, index]) => [selected, index]), [['false', '-1'], ['true', '0'], ['false', '-1']]);
  assert.deepEqual(found.map(([, className]) => className), ['pg-tab', 'pg-tab selected', 'pg-tab']);
  assert.deepEqual(found.map(([, , , , inner]) => text(inner)), ['All 12', 'Active 0', 'Backlog']);
  assert.match(found[0][4], /<span class="pg-tab-count">12<\/span>/);
  // With no tab chosen the first one takes the focus from Tab.
  const none = html(h(Tabs, { items, value: 'gone', onChange() {}, label: 'Views' }));
  assert.deepEqual([...none.matchAll(/tabindex="(-?\d)"/g)].map(([, index]) => index), ['0', '-1', '-1']);
});

test('an empty state says what the page is for and offers one action', async () => {
  const { h, html, EmptyState } = await parts;
  const Icon = (props) => h('svg', { 'data-size': props.size });
  const markup = html(h(EmptyState, { title: 'No iterations yet', text: 'Plan the work in iterations of one or two weeks.',
    action: { label: 'New iteration', onClick() {} }, icon: Icon }));
  assert.match(markup, /^<section class="pg-empty">/);
  assert.match(markup, /<div class="pg-empty-icon" aria-hidden="true"><svg data-size="20"><\/svg><\/div>/);
  // An h3: a page with a PageHeader keeps one h2.
  assert.match(markup, /<h3 class="pg-empty-title">No iterations yet<\/h3><p class="pg-empty-text">Plan the work in iterations of one or two weeks.<\/p>/);
  assert.match(markup, /<button type="button" class="btn primary small">New iteration<\/button>/);
  // An action can be a node of the page's own, and an icon an element.
  const own = html(h(EmptyState, { title: 'T', text: 'S', action: h('a', { href: '/x' }, 'Go'), icon: h('i', null) }));
  assert.match(own, /<div class="pg-empty-icon" aria-hidden="true"><i><\/i><\/div>/);
  assert.match(own, /<div class="pg-empty-action"><a href="\/x">Go<\/a><\/div>/);
  assert.equal(text(html(h(EmptyState, { title: 'T', text: 'S' }))), 'T S');
});

test('a stub page is an empty state', async () => {
  const { h, html, PageStub } = await parts;
  assert.equal(html(h(PageStub, { title: 'Iterations', text: 'The iterations will be here.' })),
    '<section class="pg-empty"><h3 class="pg-empty-title">Iterations</h3><p class="pg-empty-text">The iterations will be here.</p></section>');
});

test('a chip: a pill in its tone, with a remove button that says what it removes', async () => {
  const { h, html, Chip } = await parts;
  assert.equal(html(h(Chip, null, 'Iteration 3')), '<span class="pg-chip neutral"><span class="pg-chip-text">Iteration 3</span></span>');
  assert.match(html(h(Chip, { tone: 'warn', title: 'Due soon' }, 'Fri')), /^<span class="pg-chip warn" title="Due soon">/);
  const removable = html(h(Chip, { tone: 'accent', onRemove() {}, icon: h('i', null) }, 'Status: To do'));
  assert.match(removable, /<span class="pg-chip-icon" aria-hidden="true"><i><\/i><\/span>/);
  assert.match(removable, /<button type="button" class="pg-chip-remove" aria-label="Remove Status: To do">/);
  assert.match(html(h(Chip, { onRemove() {}, title: 'the iteration' }, h('b', null, '3'))), /aria-label="Remove the iteration"/);
  assert.match(html(h(Chip, { onRemove() {} }, h('b', null, '3'))), /aria-label="Remove"/);
});

test('a section: a header with its title, count and actions, then its content', async () => {
  const { h, html, Section } = await parts;
  const markup = html(h(Section, { title: 'Milestones', count: 3, actions: h('button', null, 'Add') }, h('p', null, 'Body')));
  assert.match(markup, /^<section class="pg-section" aria-labelledby="([^"]+)"><header class="pg-section-head"><h3 id="\1" class="pg-section-title">Milestones<\/h3>/);
  assert.match(markup, /<span class="pg-section-count">3<\/span><div class="pg-section-actions"><button>Add<\/button><\/div><\/header><div class="pg-section-body"><p>Body<\/p><\/div><\/section>$/);
  assert.match(html(h(Section, { title: 'Empty', count: 0 })), /<span class="pg-section-count">0<\/span>/);
  assert.doesNotMatch(html(h(Section, { title: 'None' })), /pg-section-count|pg-section-actions/);
});

test('a field: the label in its column, the value beside it', async () => {
  const { h, html, Field } = await parts;
  assert.equal(html(h(Field, { label: 'Lead' }, 'Alex')),
    '<div class="pg-field"><div class="pg-field-label">Lead</div><div class="pg-field-value">Alex</div></div>');
});

test('the parts are styled under pg- with the theme\'s tokens only', () => {
  const css = readFileSync(new URL('../src/shell/shell.css', import.meta.url), 'utf8');
  const start = css.indexOf('/* The shared parts of a page');
  assert.ok(start >= 0, 'the block of the page parts');
  const block = css.slice(start, css.indexOf('/* end of the page parts */', start));
  for (const name of ['pg-header', 'pg-title', 'pg-subtitle', 'pg-actions', 'pg-tabs', 'pg-tab', 'pg-tab-count', 'pg-empty',
    'pg-chip', 'pg-chip-remove', 'pg-section', 'pg-section-head', 'pg-field', 'pg-field-label']) {
    assert.match(block, new RegExp('\\.' + name + '[\\s,.:{]'), name);
  }
  for (const [, selector] of block.matchAll(/^([^\s/@}][^{]*)\{/gm)) {
    for (const part of selector.split(',')) assert.match(part.trim(), /^\.pg-/, part.trim());
  }
  assert.doesNotMatch(block, /#[0-9a-f]{3,8}\b|rgba?\(/i, 'no colour outside the tokens');
  assert.doesNotMatch(block, /box-shadow/, 'no shadow on a page part');
});
