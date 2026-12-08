import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { filterItems, initialIndex, menuHost, menuName, nextIndex, placeMenu } from '../src/shell/menu.mjs';
import { bundle } from './render.mjs';

const items = [
  { id: 'todo', label: 'To do', section: 'Status' },
  { id: 'progress', label: 'In progress', section: 'Status', disabled: true },
  { id: 'zolw', label: 'Żółw', hint: 'Animals' },
  { id: 'lodz', label: 'Łódź', hint: 'City' },
  { id: 'off', label: 'Switched off', disabled: true },
];

test('the filter ignores case and diacritics, and keeps the order', () => {
  const ids = (query) => filterItems(items, query).map((item) => item.id);
  assert.deepEqual(ids(''), items.map((item) => item.id));
  assert.deepEqual(ids('   '), items.map((item) => item.id));
  assert.deepEqual(ids('zolw'), ['zolw']);
  assert.deepEqual(ids('LODZ'), ['lodz']);
  assert.deepEqual(ids('ŁÓDŹ'), ['lodz']);
  assert.deepEqual(ids('do'), ['todo']);
  assert.deepEqual(ids('in pro'), ['progress'], 'every word of the query, anywhere in the label');
  assert.deepEqual(ids('city'), ['lodz'], 'the hint counts too');
  assert.deepEqual(ids('status'), [], 'the section is a heading, not a match');
  assert.deepEqual(ids('nothing'), []);
});

test('the arrows wrap and skip disabled items, Home and End go to the ends', () => {
  assert.equal(nextIndex(items, 0, 'ArrowDown'), 2);
  assert.equal(nextIndex(items, 2, 'ArrowDown'), 3);
  assert.equal(nextIndex(items, 3, 'ArrowDown'), 0, 'wraps past the disabled last item');
  assert.equal(nextIndex(items, 0, 'ArrowUp'), 3, 'wraps to the last enabled item');
  assert.equal(nextIndex(items, 2, 'ArrowUp'), 0);
  assert.equal(nextIndex(items, -1, 'ArrowDown'), 0, 'nothing active yet: the first');
  assert.equal(nextIndex(items, -1, 'ArrowUp'), 3, 'nothing active yet: the last');
  assert.equal(nextIndex(items, 3, 'Home'), 0);
  assert.equal(nextIndex(items, 0, 'End'), 3);
  assert.equal(nextIndex(items, 2, 'x'), 2, 'other keys keep the place');
  assert.equal(nextIndex([], -1, 'ArrowDown'), -1);
  assert.equal(nextIndex([{ id: 'a', disabled: true }], -1, 'End'), -1);
});

test('the menu starts on the checked item, else on the first enabled one', () => {
  assert.equal(initialIndex(items), 0);
  assert.equal(initialIndex(items.map((item) => ({ ...item, checked: item.id === 'lodz' }))), 3);
  assert.equal(initialIndex([{ id: 'a', disabled: true }, { id: 'b' }]), 1);
  assert.equal(initialIndex([{ id: 'a', disabled: true, checked: true }, { id: 'b' }]), 1, 'a disabled checked item is skipped');
  assert.equal(initialIndex([]), -1);
});

const viewport = { width: 1000, height: 700 };
const anchor = (left, top, width = 80, height = 28) => ({ left, top, right: left + width, bottom: top + height, width, height });

test('the menu sits under its anchor when it fits', () => {
  assert.deepEqual(placeMenu(anchor(100, 100), { width: 240, height: 200 }, viewport),
    { left: 100, top: 132, placement: 'bottom', width: 240, maxHeight: 360 });
});

test('near the bottom edge the menu flips above its anchor', () => {
  const place = placeMenu(anchor(100, 600), { width: 240, height: 200 }, viewport);
  assert.equal(place.placement, 'top');
  assert.equal(place.top, 600 - 4 - 200);
  assert.ok(place.top >= 8);
});

test('near the right edge the menu shifts left to stay inside', () => {
  const place = placeMenu(anchor(950, 100, 40), { width: 240, height: 200 }, viewport);
  assert.equal(place.left, 1000 - 8 - 240);
  assert.equal(place.placement, 'bottom');
});

test('in a corner the menu flips and shifts at once, and stays inside the viewport', () => {
  const place = placeMenu(anchor(960, 660, 32, 32), { width: 240, height: 300 }, viewport);
  assert.equal(place.placement, 'top');
  assert.ok(place.left >= 8 && place.left + 240 <= 1000 - 8);
  assert.ok(place.top >= 8 && place.top + 300 <= 660 - 4);
});

test('a menu wider than the viewport is cut to the viewport less 16 px', () => {
  const place = placeMenu(anchor(10, 10), { width: 600, height: 100 }, { width: 320, height: 640 });
  assert.equal(place.left, 8);
  assert.equal(place.width, 320 - 16);
});

test('when neither side has room for the whole menu it takes the larger side and scrolls inside', () => {
  const place = placeMenu(anchor(100, 200), { width: 240, height: 360 }, { width: 1000, height: 500 });
  assert.equal(place.placement, 'bottom');
  assert.equal(place.top, 232);
  assert.equal(place.maxHeight, 500 - 232 - 8);
  const up = placeMenu(anchor(100, 280), { width: 240, height: 360 }, { width: 1000, height: 500 });
  assert.equal(up.placement, 'top');
  assert.equal(up.top, 8);
  assert.equal(up.maxHeight, 280 - 4 - 8);
});

test('a menu at a point opens at that point', () => {
  const place = placeMenu({ left: 300, right: 300, top: 200, bottom: 200 }, { width: 200, height: 100 }, viewport);
  assert.deepEqual([place.left, place.top, place.placement], [300, 204, 'bottom']);
});

test('inside an open dialog the menu renders into the dialog, else into the body', () => {
  const body = { name: 'body' };
  const dialog = { name: 'dialog' };
  const inside = { closest: (selector) => (selector === 'dialog[open]' ? dialog : null) };
  const outside = { closest: () => null };
  assert.equal(menuHost(inside, body), dialog);
  assert.equal(menuHost(outside, body), body);
  assert.equal(menuHost(null, body), body);
  assert.equal(menuHost({ x: 1, y: 2 }, body), body, 'a point has no dialog');
});

test('a menu is named by its title, else by its anchor: the aria-label, else the text', () => {
  const anchor = (label, text) => ({ getAttribute: (name) => (name === 'aria-label' ? label : null), textContent: text });
  assert.equal(menuName('Status', anchor('Change the status', 'To do')), 'Status');
  assert.equal(menuName('', anchor('Change the status', 'To do')), 'Change the status');
  assert.equal(menuName('', anchor(null, '  Assignee\n  Alex ')), 'Assignee Alex');
  assert.equal(menuName('', anchor('  ', 'Priority')), 'Priority');
  assert.equal(menuName('', { x: 10, y: 20 }), '', 'a menu at a point has no name of its own');
  assert.equal(menuName(undefined, null), '');
});

test('a menu without its anchor yet renders nothing', async () => {
  const { React, renderToStaticMarkup, Menu } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import Menu from './src/shell/Menu.jsx';
export { React, renderToStaticMarkup, Menu };
`);
  const choices = [{ id: 'a', label: 'A' }];
  for (const anchor of [null, undefined]) {
    assert.equal(renderToStaticMarkup(React.createElement(Menu, { anchor, items: choices, onSelect() {}, onClose() {} })), '');
  }
});

// A menu drawn on the server side of React. The server renderer draws no portal, so here the menu draws where it
// stands (createPortal returns what it is given), and its host is the body of a document that is a plain object.
async function drawMenu() {
  const { React, ReactDOM, renderToStaticMarkup, Menu } = await bundle(`
import React from 'react';
import ReactDOM from 'react-dom';
import { renderToStaticMarkup } from 'react-dom/server';
import Menu from './src/shell/Menu.jsx';
export { React, ReactDOM, renderToStaticMarkup, Menu };
`);
  ReactDOM.createPortal = (node) => node;
  const anchor = { getBoundingClientRect: () => ({ left: 0, top: 0, right: 80, bottom: 20 }) };
  return (props) => {
    globalThis.document = { body: {} };
    try {
      return renderToStaticMarkup(React.createElement(Menu, { anchor, onSelect() {}, onClose() {}, ...props }));
    } finally {
      delete globalThis.document;
    }
  };
}

test('a menu with a limit draws the first matches and a quiet last line with how many more match', async () => {
  const draw = await drawMenu();
  const many = (count) => Array.from({ length: count }, (_, i) => ({ id: 'i' + (i + 1), label: 'Item ' + (i + 1) }));
  const drawn = (html) => [...html.matchAll(/role="menuitem[^"]*"[^>]*>.*?<span class="sh-menu-label">([^<]*)</g)]
    .map(([, label]) => label);
  const textOf = (html) => html.replace(/<[^>]+>/g, ' ').replace(/\s+/g, ' ');

  const capped = draw({ items: many(250), search: true, limit: 100, title: 'Tasks' });
  const labels = drawn(capped);
  assert.equal(labels.length, 100, 'the first 100 matches');
  assert.deepEqual([labels[0], labels.at(-1)], ['Item 1', 'Item 100']);
  assert.ok(textOf(capped).includes('150 more — type to narrow'), 'how many more match, and how to reach them');
  const line = capped.match(/<div id="([^"]+)" class="sh-menu-empty sh-menu-more">/);
  assert.ok(line, 'the line under the list, quiet as the empty line');
  assert.match(capped, new RegExp('<input[^>]*aria-describedby="' + line[1] + '"'), 'the search field names it');
  assert.ok(textOf(draw({ items: many(101), search: true, limit: 100 })).includes('1 more — type to narrow'));

  // A checked item past the limit is not drawn: the menu starts on the first drawn one.
  const checked = many(250).map((item, i) => ({ ...item, checked: i === 199 }));
  const start = draw({ items: checked, search: true, limit: 100 });
  const active = start.match(/<input[^>]*aria-activedescendant="([^"]+)"/)?.[1];
  assert.ok(active && start.includes('id="' + active + '"'), 'the active item is one that is drawn');

  // Without a limit, or with fewer matches than it, every item is drawn and no line says more.
  for (const props of [{ items: many(250), search: true }, { items: many(40), search: true, limit: 100 }]) {
    const all = draw(props);
    assert.equal(drawn(all).length, props.items.length);
    assert.ok(!all.includes('sh-menu-more') && !all.includes('aria-describedby'), 'no line');
  }
});

test('the search field of a menu is a combobox over its list, and the list has the menu\'s name', () => {
  const source = readFileSync(new URL('../src/shell/Menu.jsx', import.meta.url), 'utf8');
  const field = source.match(/<input ref=\{field\}[\s\S]*?\/>/)?.[0] ?? '';
  for (const part of ['role="combobox"', 'aria-expanded="true"', "aria-controls={id + 'list'}", 'aria-autocomplete="list"',
    'aria-activedescendant=']) {
    assert.ok(field.includes(part), part);
  }
  assert.match(source, /role="menu" tabIndex=\{-1\} aria-label=\{name \|\| undefined\}/);
});

test('the search field shows its focus by the caret alone: no ring the menu would cut', () => {
  const css = readFileSync(new URL('../src/shell/shell.css', import.meta.url), 'utf8');
  // web/style.css rings every focused input (input:focus-visible); the menu's own rule must outweigh it.
  const at = css.indexOf('.sh-menu .sh-menu-search:focus-visible {');
  assert.ok(at >= 0, 'a rule for the focused field');
  assert.match(css.slice(at, css.indexOf('}', at)), /outline: none;/);
});
