import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { deferredRun } from '../src/shell/commands.mjs';
import { focusAfterChange, focusOn, focusPlace, giveFocusBack, keepFocus } from '../src/shell/focus.mjs';

// A small page for src/shell/focus.mjs: elements with a tag, attributes and children, and as much of the DOM as the
// helpers read. The focus is the document's while its element is on the page; once that leaves, it falls to the body.
// Buttons and fields take the focus unless disabled; other elements only with a tabindex.
function matchesOne(node, selector) {
  const [, tag, rest] = selector.match(/^([a-z][\w-]*)?(.*)$/i);
  if (tag && node.tagName !== tag.toUpperCase()) return false;
  for (const [, attribute, value, name] of rest.matchAll(/\[([\w-]+)(?:="([^"]*)")?\]|\.([\w-]+)/g)) {
    if (name) {
      if (!node.classList.includes(name)) return false;
    } else if (value === undefined ? !node.hasAttribute(attribute) : node.getAttribute(attribute) !== value) {
      return false;
    }
  }
  return true;
}

class Element {
  constructor(doc, tag, attributes, children) {
    this.ownerDocument = doc;
    this.tagName = tag.toUpperCase();
    this.attributes = new Map(Object.entries(attributes));
    this.children = [];
    this.parentElement = null;
    this.listeners = [];
    if (['BUTTON', 'INPUT'].includes(this.tagName)) this.disabled = this.attributes.has('disabled');
    this.append(...children);
  }
  append(...nodes) {
    for (const node of nodes) {
      node.remove();
      node.parentElement = this;
      this.children.push(node);
    }
  }
  remove() {
    if (this.parentElement) this.parentElement.children = this.parentElement.children.filter((node) => node !== this);
    this.parentElement = null;
  }
  get isConnected() {
    let node = this;
    while (node.parentElement) node = node.parentElement;
    return node === this.ownerDocument.root;
  }
  get dataset() {
    const data = {};
    for (const [name, value] of this.attributes) {
      if (name.startsWith('data-')) data[name.slice(5).replace(/-(\w)/g, (_, letter) => letter.toUpperCase())] = value;
    }
    return data;
  }
  get classList() {
    return (this.attributes.get('class') || '').split(/\s+/).filter(Boolean);
  }
  hasAttribute(name) {
    return this.attributes.has(name);
  }
  getAttribute(name) {
    return this.attributes.get(name) ?? null;
  }
  setAttribute(name, value) {
    this.attributes.set(name, String(value));
  }
  removeAttribute(name) {
    this.attributes.delete(name);
  }
  contains(node) {
    for (; node; node = node.parentElement) if (node === this) return true;
    return false;
  }
  matches(selector) {
    return selector.split(',').some((part) => matchesOne(this, part.trim()));
  }
  closest(selector) {
    for (let node = this; node; node = node.parentElement) if (node.matches(selector)) return node;
    return null;
  }
  * descendants() {
    for (const child of this.children) {
      yield child;
      yield* child.descendants();
    }
  }
  querySelectorAll(selector) {
    return [...this.descendants()].filter((node) => node.matches(selector));
  }
  querySelector(selector) {
    return this.querySelectorAll(selector)[0] ?? null;
  }
  getElementsByClassName(name) {
    return [...this.descendants()].filter((node) => node.classList.includes(name));
  }
  // Every listener here is a { once: true } one.
  addEventListener(type, listener) {
    this.listeners.push({ type, listener });
  }
  focus() {
    const takes = ['BUTTON', 'INPUT'].includes(this.tagName) ? !this.disabled : this.hasAttribute('tabindex');
    const doc = this.ownerDocument;
    if (!takes || !this.isConnected || doc.focused === this) return;
    const before = doc.activeElement;
    doc.focused = this;
    const blur = before.listeners.filter((item) => item.type === 'blur');
    before.listeners = before.listeners.filter((item) => item.type !== 'blur');
    for (const item of blur) item.listener();
  }
}

function page() {
  const doc = {
    focused: null,
    get activeElement() {
      return this.focused?.isConnected ? this.focused : this.body;
    },
    querySelector(selector) {
      return this.root.querySelector(selector);
    },
    querySelectorAll(selector) {
      return this.root.querySelectorAll(selector);
    },
  };
  const h = (tag, attributes = {}, ...children) => new Element(doc, tag, attributes, children);
  doc.body = h('body');
  doc.root = h('html', {}, doc.body);
  return { doc, h };
}

// The Tasks page as a list: a grid with a group of rows for each status, each row with the button that opens its task
// and a menu button.
function tasksPage() {
  const { doc, h } = page();
  const row = (id) => h('div', { role: 'row', class: 'tk-row', 'data-task-id': id },
    h('div', { role: 'gridcell' }, h('button', { class: 'tk-open' }), h('button', { class: 'tk-menu' })));
  const rows = Object.fromEntries(['ORD-1', 'ORD-2', 'ORD-3', 'ORD-4'].map((id) => [id, row(id)]));
  const todo = h('div', { role: 'rowgroup', class: 'tv-group' }, rows['ORD-1'], rows['ORD-2'], rows['ORD-3']);
  const done = h('div', { role: 'rowgroup', class: 'tv-group' }, rows['ORD-4']);
  const grid = h('div', { role: 'grid', 'aria-label': 'Tasks' }, todo, done);
  const root = h('div', { class: 'tv-page' }, grid);
  const section = h('section', { class: 'listboard' }, root);
  doc.body.append(h('nav', {}, h('button', { class: 'nav' })), h('main', {}, h('div', { class: 'toast' }), section));
  const open = (id) => rows[id].getElementsByClassName('tk-open')[0];
  return { doc, h, row, rows, todo, done, grid, root, section, open };
}

test('focusPlace reads where the focus is: the element, its row and project, its lists, its window and the page around it', () => {
  const { doc, rows, todo, done, grid, root, section, open } = tasksPage();
  open('ORD-2').focus();
  const place = focusPlace(doc);
  assert.equal(place.opener, open('ORD-2'));
  assert.equal(place.task, 'ORD-2');
  assert.equal(place.project, null);
  assert.deepEqual(place.places, [{ list: todo, index: 1 }, { list: grid, index: 1 }], 'its group, then the grid');
  assert.equal(place.dialog, null);
  assert.deepEqual(place.region, [open('ORD-2').parentElement, rows['ORD-2'], todo, grid, root, section],
    'up to the page itself, without the main region of the app around every page');
  open('ORD-4').focus();
  assert.deepEqual(focusPlace(doc).places, [{ list: done, index: 0 }, { list: grid, index: 3 }]);
  // The focus on the body: nothing to go back to.
  doc.focused = null;
  assert.deepEqual(focusPlace(doc), { opener: null, task: null, project: null, places: [], dialog: null, region: [] });
});

test('a focus that is on an element stays, and one that fell while its element was disabled goes back to it', () => {
  const { doc, h, open } = tasksPage();
  open('ORD-2').focus();
  const place = focusPlace(doc);
  assert.equal(focusAfterChange(doc, place), null, 'the focus never left');
  open('ORD-1').focus();
  assert.equal(focusAfterChange(doc, place), null, 'something took it on purpose');
  doc.focused = null;
  assert.equal(focusAfterChange(doc, place), open('ORD-2'), 'it fell to the page; the element is still there');
  assert.equal(focusAfterChange(doc, { opener: null, task: null, places: [], dialog: null, region: [] }), null);
  // Anything else on the page with the focus counts, a field of a form say.
  const field = h('input');
  doc.body.append(field);
  field.focus();
  assert.equal(focusAfterChange(doc, place), null);
});

test('a row drawn anew in another group gets the focus back on the element of the same kind', () => {
  const { doc, row, rows, done, open } = tasksPage();
  open('ORD-2').focus();
  const place = focusPlace(doc);
  rows['ORD-2'].remove();
  const moved = row('ORD-2');
  done.append(moved);
  assert.equal(doc.activeElement, doc.body);
  assert.equal(focusAfterChange(doc, place), moved.getElementsByClassName('tk-open')[0]);
  // From the row's menu button, its menu button; from an element whose kind the new row lacks, its first button.
  rows['ORD-1'].getElementsByClassName('tk-menu')[0].focus();
  const fromMenu = focusPlace(doc);
  rows['ORD-1'].remove();
  const again = row('ORD-1');
  done.append(again);
  assert.equal(focusAfterChange(doc, fromMenu), again.getElementsByClassName('tk-menu')[0]);
  assert.equal(focusAfterChange(doc, { ...fromMenu, opener: { classList: ['tk-gone'], isConnected: false } }),
    again.getElementsByClassName('tk-open')[0]);
});

test('a task that left its list gives the focus to the row now at its place, else to the last row of that list', () => {
  const { doc, rows, todo, open } = tasksPage();
  open('ORD-2').focus();
  const place = focusPlace(doc);
  rows['ORD-2'].remove();
  assert.equal(focusAfterChange(doc, place), open('ORD-3'), 'the next row moved up into its place');
  rows['ORD-3'].remove();
  assert.equal(focusAfterChange(doc, place), open('ORD-1'), 'it was the last: the new last row of its group');
  // The group went with its last row: the row at its place in the grid around it.
  rows['ORD-1'].remove();
  todo.remove();
  assert.equal(focusAfterChange(doc, place), open('ORD-4'));
});

test('with no row left in its lists the focus goes to the nearest part of the page that is still there', () => {
  const { doc, h, rows, todo, done, grid, root, section, open } = tasksPage();
  open('ORD-2').focus();
  const place = focusPlace(doc);
  for (const id of Object.keys(rows)) rows[id].remove();
  assert.equal(focusAfterChange(doc, place), todo, 'the empty group');
  todo.remove();
  done.remove();
  assert.equal(focusAfterChange(doc, place), grid);
  // The page shows an empty state instead of its grid: the page around it, up to the page itself.
  grid.remove();
  root.append(h('div', { class: 'empty' }));
  assert.equal(focusAfterChange(doc, place), root);
  root.remove();
  assert.equal(focusAfterChange(doc, place), section);
  // Never the main region of the app around every page: the keys of the Tasks page work from inside the page or from
  // nowhere (the body), and another page that opened meanwhile places its own focus.
  section.remove();
  assert.equal(focusAfterChange(doc, place), null);
});

test('My tasks: a row of another project with the same ID is not the row of the task', () => {
  const { doc, h } = page();
  const row = (id) => h('div', { role: 'row', 'data-task-id': id }, h('div', { role: 'gridcell' }, h('button', { class: 'tk-open' })));
  const group = (project, ...items) => h('section', { class: 'my-group', 'data-project-id': project }, h('div', { role: 'grid' }, ...items));
  const ours = row('ORD-3');
  const theirs = row('ORD-3');
  const orders = group('orders', ours);
  const ordering = group('ordering', theirs);
  const pageRoot = h('section', { class: 'my-page' }, orders, ordering);
  doc.body.append(h('main', {}, pageRoot));
  ours.querySelector('button').focus();
  const place = focusPlace(doc);
  assert.equal(place.project, 'orders');
  // Assigned to someone else, the task left the tab, and its group with it.
  orders.remove();
  assert.equal(focusAfterChange(doc, place), pageRoot, 'not the other project\'s ORD-3');
  // Drawn anew in its own group, it is found again.
  const back = row('ORD-3');
  pageRoot.append(group('orders', back));
  assert.equal(focusAfterChange(doc, place), back.querySelector('button'));
});

test('a control of the task window that was rebuilt gives the focus to the window', () => {
  const { doc, h } = page();
  const status = h('button', { class: 'tp-status' });
  const fields = h('div', { class: 'tp-fields' }, status);
  const taskWindow = h('dialog', { tabindex: '-1', 'data-shell-dialog': 'task', 'aria-label': 'ORD-7' }, fields);
  doc.body.append(h('main', {}, h('section', { class: 'listboard' })), taskWindow);
  status.focus();
  const place = focusPlace(doc);
  assert.equal(place.dialog, taskWindow);
  assert.deepEqual(place.region, [], 'outside the page');
  status.remove();
  fields.append(h('button', { class: 'tp-status' }));
  assert.equal(focusAfterChange(doc, place), taskWindow);
  taskWindow.remove();
  assert.equal(focusAfterChange(doc, place), null);
});

test('focusOn gives the focus to a control as it is, and to a part of the page only until it loses it', () => {
  const { doc, h } = page();
  const button = h('button');
  const list = h('div', { role: 'grid' });
  const taskWindow = h('dialog', { tabindex: '-1' });
  const off = h('button', { disabled: '' });
  doc.body.append(button, list, taskWindow, off);
  focusOn(button);
  assert.equal(doc.activeElement, button);
  assert.equal(button.hasAttribute('tabindex'), false);
  focusOn(list);
  assert.equal(doc.activeElement, list);
  assert.equal(list.getAttribute('tabindex'), '-1');
  focusOn(taskWindow);
  assert.equal(doc.activeElement, taskWindow);
  assert.equal(list.hasAttribute('tabindex'), false, 'the list is out of the Tab order again');
  focusOn(button);
  assert.equal(taskWindow.getAttribute('tabindex'), '-1', 'a tabindex of its own stays');
  // A disabled control takes nothing, and keeps no tabindex for later.
  focusOn(off);
  assert.equal(doc.activeElement, button);
  assert.equal(off.hasAttribute('tabindex'), false);
  focusOn(null);
  const gone = h('div');
  focusOn(gone);
  assert.equal(doc.activeElement, button);
  assert.equal(gone.hasAttribute('tabindex'), false);
});

test('keepFocus puts the focus back now, and again when the page drops the row a moment later', () => {
  const { doc, rows, done, open } = tasksPage();
  const observers = [];
  class Observer {
    constructor(callback) {
      this.callback = callback;
      this.watching = false;
      observers.push(this);
    }
    observe(target, options) {
      this.watching = true;
      this.target = target;
      this.options = options;
    }
    disconnect() {
      this.watching = false;
    }
  }
  const timers = {
    pending: new Map(),
    next: 1,
    setTimeout(callback, ms) {
      this.pending.set(this.next, { callback, ms });
      return this.next++;
    },
    clearTimeout(id) {
      this.pending.delete(id);
    },
  };
  // The page shows the change at once: the row left, the focus fell.
  open('ORD-2').focus();
  let place = focusPlace(doc);
  rows['ORD-2'].remove();
  keepFocus(doc, place, { Observer, timers })();
  assert.equal(doc.activeElement, open('ORD-3'));
  // My tasks reads its list again after the change: the row leaves later, and the focus follows it then.
  place = focusPlace(doc);
  const stop = keepFocus(doc, place, { Observer, timers });
  const observer = observers.at(-1);
  assert.equal(doc.activeElement, open('ORD-3'), 'the focus never left');
  assert.equal(observer.target, doc.body);
  assert.deepEqual(observer.options, { childList: true, subtree: true, attributes: true, attributeFilter: ['disabled'] });
  rows['ORD-3'].remove();
  observer.callback();
  assert.equal(doc.activeElement, open('ORD-1'), 'the last row of the group now');
  // A focus put elsewhere stays there, even when the element the helper gave it to leaves.
  open('ORD-4').focus();
  rows['ORD-1'].remove();
  observer.callback();
  assert.equal(doc.activeElement, open('ORD-4'));
  // The watch ends after a while, or when stopped.
  const [[id, timer]] = [...timers.pending];
  assert.equal(timer.ms, 3000);
  timer.callback();
  assert.equal(observer.watching, false);
  stop();
  assert.equal(timers.pending.has(id), false);
  // Without MutationObserver, the focus still goes back once.
  open('ORD-4').focus();
  place = focusPlace(doc);
  rows['ORD-4'].remove();
  keepFocus(doc, place, { Observer: null, timers })();
  assert.equal(doc.activeElement, done, 'the empty group');
});

// §2 of the shell: a command chosen in the menu runs once the menu has closed and its focus is back where it came from.
// React runs the cleanup of the menu that left the page (CommandPalette gives the focus back) before the effects of
// the render that closed it (CommandShell releases the command), and this replays that order.
test('a command chosen in the menu runs after the menu closed and gave the focus back to where it came from', () => {
  const { doc, h, open } = tasksPage();
  const before = globalThis.document;
  globalThis.document = doc;
  try {
    const seen = [];
    const command = { id: 'task-action:assign-me', run: () => seen.push(doc.activeElement) };
    const later = deferredRun();
    // The menu opens over a row: it notes the element with the focus and takes it into its field.
    open('ORD-2').focus();
    const opener = doc.activeElement;
    const menu = h('dialog', {}, h('input'));
    doc.body.append(menu);
    menu.querySelector('input').focus();
    // Enter on a command: the shell holds it and closes the menu. An effect of a render with the menu still open runs
    // nothing.
    later.hold(command);
    later.release(true);
    assert.deepEqual(seen, []);
    // The menu leaves the page and gives the focus back, then the shell's effect releases the command, once.
    menu.remove();
    giveFocusBack(opener);
    later.release(false);
    later.release(false);
    assert.deepEqual(seen, [opener]);
    // Nothing held, nothing runs.
    later.release(false);
    assert.equal(seen.length, 1);
  } finally {
    globalThis.document = before;
  }
});

test('the shell holds the chosen command and runs it from its effect on the menu, never right away', async () => {
  const shell = await readFile(new URL('../src/shell/CommandShell.jsx', import.meta.url), 'utf8');
  const palette = await readFile(new URL('../src/shell/CommandPalette.jsx', import.meta.url), 'utf8');
  assert.match(shell, /const \[later\] = useState\(deferredRun\);\n\s+useEffect\(\(\) => \{\n\s+later\.release\(dialog === 'commands'\);\n\s+\}, \[dialog\]\);/);
  const run = shell.slice(shell.indexOf('  function run(command) {'), shell.indexOf('\n  }\n', shell.indexOf('  function run(command) {')));
  assert.match(run, /later\.hold\(command\);\n\s+close\(\);$/);
  assert.doesNotMatch(run, /\.run\(/);
  assert.doesNotMatch(shell, /command\.run\(/, 'only deferredRun runs a command of the menu');
  // The menu is the shell's while it is open, and leaves the page as it closes, giving the focus back on its way out.
  assert.match(shell, /\{dialog === 'commands' && \(\n\s+<CommandMenu /);
  assert.match(palette, /const opener = document\.activeElement;\n\s+element\.showModal\(\);\n\s+field\.current\?\.focus\(\);\n\s+return \(\) => \{\n\s+element\.close\(\);\n\s+giveFocusBack\(opener\);\n\s+\};\n\s+\}, \[\]\);/);
});

test('the shell reads the place before the change is sent and keeps the focus after it until another page opens', async () => {
  const shell = await readFile(new URL('../src/shell/CommandShell.jsx', import.meta.url), 'utf8');
  assert.match(shell, /import \{ focusPlace, keepFocus \} from '\.\/focus\.mjs';/);
  assert.match(shell, /async function changeTask\(body\) \{\n\s+const place = focusPlace\(document\);\n\s+await request\(body\);\n\s+setChanged\(place\);\n\s+\}/);
  assert.match(shell, /useEffect\(\(\) => \{\n\s+if \(!changed\) return undefined;\n\s+watch\.current = keepFocus\(document, changed\);\n\s+return watch\.current;\n\s+\}, \[changed\]\);/);
  assert.match(shell, /useEffect\(\(\) => \(\) => watch\.current\?\.\(\), \[page\]\);/);
});
