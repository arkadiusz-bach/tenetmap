import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  APP_KEYS,
  PAGES,
  SYSTEM_PLACES,
  addressQuery,
  currentAddress,
  elementRoute,
  entryPage,
  pageIdentity,
  pageOf,
  pageTarget,
  pageTitle,
  pageUrl,
  pagesOfGroup,
  readPageParams,
  systemAddress,
  systemStep,
  taskLink,
  taskProjectTarget,
} from '../src/shell/pages.mjs';

// The app has no router: ?page= opens a page whose key is in the registry (src/shell/pages.mjs), and src/app.jsx
// renders it. These checks read the app's source for the branches, as the catalog test of the translations does.
const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
const myTasks = readFileSync(new URL('../src/tasks/MyTasksPage.jsx', import.meta.url), 'utf8');
const keys = PAGES.map((page) => page.key);

test('the registry holds every page once, in the order of the menu', () => {
  assert.deepEqual(keys, [
    'inbox', 'my',
    'projects',
    'overview', 'board', 'triage', 'cycles', 'work', 'deps',
    'system',
    'kb', 'atlas-wiki', 'atlas-memory', 'atlas-artifacts', 'atlas-tree', 'atlas-graphs', 'atlas-commits',
    'people', 'agents', 'settings',
  ]);
  for (const page of PAGES) {
    assert.ok(['top', 'workspace', 'project', 'task-views', 'system', 'knowledge', 'repository', 'project-menu'].includes(page.group), page.key);
    assert.ok(['workspace', 'project'].includes(page.scope), page.key);
    assert.equal(typeof page.title, 'string', page.key);
    assert.ok(page.title, page.key);
  }
  assert.deepEqual(pagesOfGroup('top').map((page) => page.key), ['inbox', 'my']);
  assert.deepEqual(pagesOfGroup('workspace').map((page) => page.key), ['projects', 'people', 'agents']);
  assert.deepEqual(pagesOfGroup('project').map((page) => page.key), ['board']);
  assert.deepEqual(pagesOfGroup('task-views').map((page) => page.key), ['triage', 'cycles', 'work', 'deps']);
  // The System's own menu (SystemNav) stands for its page, right after the project's group.
  assert.deepEqual(pagesOfGroup('system').map((page) => page.key), ['system']);
  // The pages of the old map are places of the System: no page of the registry, a route of the System's address.
  for (const key of ['map', 'assumptions', 'proposals', 'history']) assert.equal(pageOf(key), null, key);
  assert.deepEqual(SYSTEM_PLACES.map((place) => place.route), ['scenarios', 'assumptions', 'proposals', 'history']);
  assert.deepEqual(pagesOfGroup('knowledge').map((page) => page.key), ['kb', 'atlas-memory', 'atlas-artifacts']);
  assert.deepEqual(pagesOfGroup('repository').map((page) => page.key), ['atlas-wiki', 'atlas-tree', 'atlas-graphs', 'atlas-commits']);
  assert.deepEqual(pagesOfGroup('project-menu').map((page) => page.key), ['overview', 'settings']);
  assert.deepEqual(PAGES.filter((page) => page.scope === 'workspace').map((page) => page.key),
    ['inbox', 'my', 'projects', 'people', 'agents']);
});

test('the pages keep or get their titles', () => {
  assert.equal(pageTitle('board'), 'Tasks');
  assert.equal(pageTitle('kb'), 'Wiki');
  assert.equal(pageTitle('atlas-wiki'), 'Repository documentation');
  assert.equal(pageTitle('my'), 'My tasks');
  assert.equal(pageTitle('triage'), 'Triage');
  assert.equal(pageTitle('system'), 'System');
  assert.equal(pageTitle('unknown'), '');
  assert.equal(pageOf('cycles').title, 'Iterations');
  assert.equal(pageOf('unknown'), null);
});

test('?page= opens every page of the registry, and an unknown or missing key opens the System', () => {
  for (const key of keys) {
    assert.equal(entryPage(pageUrl(key, { project: 'orders' }).slice(1)), key, key);
    assert.equal(entryPage('?project=orders&page=' + key), key, key);
  }
  assert.equal(entryPage('?project=orders&page=nothing'), 'system');
  assert.equal(entryPage('?project=orders'), 'system');
  assert.equal(entryPage(''), 'system');
  assert.equal(entryPage('?page=toString'), 'system', 'no key of an object prototype passes for a page');
  for (const old of ['map', 'assumptions', 'proposals', 'history']) assert.equal(entryPage('?project=orders&page=' + old), 'system', old);
  // A link to a task without a page opens the task over the Tasks page.
  assert.equal(entryPage('?project=orders&task=ORD-4'), 'board');
  // the scenario map is the System now: its old address opens the System with the same scenario
  assert.equal(entryPage('?project=orders&page=scenario-map'), 'system');
  assert.equal(currentAddress('?project=orders&page=scenario-map&scenario=koszyk&step=2'),
    '/?project=orders&page=system&scenario=koszyk&step=2');
  // A link copied out of HTML carries &amp; for &.
  assert.equal(entryPage('?project=orders&amp;page=cycles'), 'cycles');
  assert.deepEqual([...addressQuery('?project=orders&amp;amp;page=board&amp;task=ORD-4').keys()], ['project', 'page', 'task']);
});

test('an address of the old map goes to the place of the System its page was, and keeps the project and the task', () => {
  // The map itself, with its keys element, inside, view and detail: the System's home.
  assert.equal(currentAddress('?project=orders&element=pay&inside=shop&view=root&detail=1'), '/?project=orders');
  assert.equal(currentAddress('?project=orders&page=map&element=pay'), '/?project=orders');
  // Its pages: their pages of the System, in the hash of the address.
  assert.equal(currentAddress('?project=orders&page=assumptions'), '/?project=orders#assumptions');
  assert.equal(currentAddress('?project=orders&page=proposals'), '/?project=orders#proposals');
  assert.equal(currentAddress('?project=orders&page=history'), '/?project=orders#history');
  // A link to a draft: the System's Proposals, where the app opens the draft; without a project, of the draft's own.
  assert.equal(currentAddress('?project=orders&proposal=p1'), '/?project=orders#proposals');
  assert.equal(currentAddress('?page=proposals&proposal=p1'), '/#proposals');
  // A task window over the map opens over the Tasks page.
  assert.equal(currentAddress('?project=orders&page=map&task=ORD-4'), '/?project=orders&page=board&task=ORD-4');
  assert.equal(currentAddress('?project=orders&task=ORD-4'), '/?project=orders&page=board&task=ORD-4');
  // A hash the address has stays: it is a place of the System already.
  assert.equal(currentAddress('?project=orders&page=history', '#u-orders'), '/?project=orders#u-orders');
  // An address of a page of the registry stays as it is, with every parameter: ?view= of the Tasks page is a saved view.
  for (const search of ['?project=orders', '?project=orders&page=system', '?project=orders&page=board&view=v7&cycle=c2',
    '?project=orders&page=system&draft=p1', '?project=orders&page=atlas-memory&element=pay', '?page=my&tab=created', '']) {
    assert.equal(currentAddress(search), null, search);
    assert.equal(currentAddress(search, '#proposals'), null, search);
  }
  // A link copied out of HTML loses the "amp;" and nothing else.
  assert.equal(currentAddress('?project=orders&amp;page=board&amp;view=v7'), '/?project=orders&page=board&view=v7');
  // A draft over another page goes to the Proposals too; the page stays in the address for Back.
  assert.equal(currentAddress('?project=orders&page=board&proposal=p1'), '/?project=orders&page=board#proposals');
});

test('an element opens at its place of the System, and one the map does not hold opens nothing', () => {
  // The System on the map: its root group, a service and a function below it, an exchange between two services;
  // beside it a project assumption and a product function.
  const project = {
    nodes: [
      { id: 'system', type: 'group', label: 'System' },
      { id: 'u-srv', type: 'service', label: 'Server', parent: 'system' },
      { id: 'u-web', type: 'service', label: 'Browser', parent: 'system' },
      { id: 'p-srv', type: 'process', label: 'server', parent: 'u-srv' },
      { id: 'p-srv-http', type: 'process', label: 'HTTP server', parent: 'u-srv' },
      { id: 't-srv-main', type: 'thread', label: 'main', parent: 'p-srv-http' },
      { id: 'f-pay', type: 'function', label: 'Pay', parent: 't-srv-main' },
      { id: 'r-audit', type: 'assumption', label: 'Audit every payment' },
      { id: 'f-checkout', type: 'action', label: 'Checkout' },
    ],
    edges: [
      { id: 'x-call', source: 'u-web', target: 'u-srv', relation: 'exchange' },
      { id: 'e-old', source: 'r-audit', target: 'f-checkout' },
    ],
  };
  // An element of the System, by its address or its anchor unit:<address>: its own page.
  assert.equal(elementRoute(project, 'u-srv'), 'u-srv');
  assert.equal(elementRoute(project, 'unit:u-srv'), 'u-srv');
  assert.equal(elementRoute(project, 'f-pay'), 'f-pay');
  assert.equal(elementRoute(project, 't-srv-main'), 't-srv-main');
  assert.equal(elementRoute(project, 'p-srv-http'), 'p-srv-http');
  // An old process shape falls back to its service.
  assert.equal(elementRoute(project, 'p-srv'), 'u-srv');
  assert.equal(elementRoute(project, 'x-call'), 'x-call');
  assert.equal(elementRoute(project, 'system'), 'overview');
  // An assumption of the project on the Assumptions page, selected; any other element of the map with the product
  // functions, also one whose id looks like an address.
  assert.equal(elementRoute(project, 'r-audit'), 'assumptions?sel=as%3Ar-audit');
  assert.equal(elementRoute(project, 'f-checkout'), 'features');
  assert.equal(elementRoute(project, 'e-old'), 'features');
  // An element the map does not hold: nothing to open, in either form, and no link at all.
  assert.equal(elementRoute(project, 'gone'), null);
  assert.equal(elementRoute(project, 'unit:u-gone'), null);
  assert.equal(elementRoute(project, ''), null);
  // A project whose model is not on the map yet: an anchor unit:<address> opens the System, which reads the model.
  const apart = { nodes: [{ id: 'pay', type: 'action', label: 'Pay' }], edges: [] };
  assert.equal(elementRoute(apart, 'unit:u-srv'), 'u-srv');
  assert.equal(elementRoute(apart, 'u-srv'), null);
  assert.equal(elementRoute(apart, 'pay'), 'features');
});

test('the System opens at a place as one new entry of the browser\'s history', () => {
  // From another page: the System's address with the place in its hash, written at once, so the first Back returns
  // to the page left.
  assert.deepEqual(systemStep('board', '', 'orders', 'proposals'), { push: '/?project=orders&page=system#proposals' });
  assert.deepEqual(systemStep('atlas-memory', '', 'orders', 'u-srv'), { push: '/?project=orders&page=system#u-srv' });
  assert.deepEqual(systemStep('board', '', 'orders', 'assumptions?sel=as%3Ar-audit'),
    { push: '/?project=orders&page=system#assumptions?sel=as%3Ar-audit' });
  // On the System: only the hash moves, as the System's own menu moves it; at the place itself, nothing.
  assert.deepEqual(systemStep('system', '#overview', 'orders', 'history'), { hash: 'history' });
  assert.deepEqual(systemStep('system', '', 'orders', 'u-srv'), { hash: 'u-srv' });
  assert.equal(systemStep('system', '#history', 'orders', 'history'), null);
  // The address of a place, also in another project: a draft opens on the Proposals of its own project's System.
  assert.equal(systemAddress('billing', 'proposals'), '/?project=billing&page=system#proposals');
  assert.equal(systemAddress('billing', ''), '/?project=billing&page=system');
});

test('every page has a branch in the app, and the top bar shows its title from the registry', () => {
  for (const key of keys) {
    assert.match(app, new RegExp(`page === '${key}'`), `${key} has a branch in <main>`);
  }
  assert.match(app, /<h1 className="crumb-page">\{pageTitle\(page\)\}<\/h1>/);
  assert.match(app, /entryPage\(location\.search\)/);
});

test('the address of a page: the project first, the page, then its parameters in order', () => {
  assert.equal(pageUrl('board', { project: 'orders' }), '/?project=orders&page=board');
  assert.equal(pageUrl('board', { project: 'orders', cycle: 'c2', status: 'todo' }), '/?project=orders&page=board&cycle=c2&status=todo');
  assert.equal(pageUrl('kb', { slug: 'release notes', version: 3, project: 'orders' }), '/?project=orders&page=kb&slug=release+notes&version=3');
  assert.equal(pageUrl('system', { project: 'orders' }), '/?project=orders&page=system');
  assert.equal(pageUrl('my', {}), '/?page=my');
  // Empty values are left out; page in the parameters cannot change the page.
  assert.equal(pageUrl('board', { project: 'orders', cycle: '', milestone: null, view: undefined, page: 'inbox' }), '/?project=orders&page=board');
  // A link may name the task to open over the page.
  assert.equal(pageUrl('board', { project: 'orders', task: 'ORD-4' }), '/?project=orders&page=board&task=ORD-4');
});

test('the parameters of a page are every key of the address but the app\'s own', () => {
  assert.deepEqual(readPageParams('?project=orders&page=board&cycle=c2&status=todo'), { cycle: 'c2', status: 'todo' });
  assert.deepEqual(readPageParams('?project=orders&page=atlas-memory&task=ORD-4'), {}, 'task is the open task window');
  assert.deepEqual(readPageParams('?project=orders&page=board&proposal=p1'), {});
  assert.deepEqual(readPageParams(''), {});
  // The first value of a key counts; an empty one does not.
  assert.deepEqual(readPageParams('?page=kb&slug=a&slug=b&version='), { slug: 'a' });
  assert.deepEqual(APP_KEYS, ['project', 'page', 'task', 'proposal']);
});

test('keys the registry has never heard of make the round trip unchanged', () => {
  const params = { zeta: '1', alpha: 'two words', 'with-dash': 'ą/ę?&=', cycle: 'c3' };
  const search = pageUrl('board', { project: 'orders', ...params }).slice(1);
  assert.deepEqual(readPageParams(search), params);
  assert.deepEqual(Object.keys(readPageParams(search)), Object.keys(params), 'in the same order');
  assert.equal(entryPage(search), 'board');
  for (const key of keys) {
    assert.deepEqual(readPageParams(pageUrl(key, { project: 'orders', ...params }).slice(1)), params, key);
  }
  // Names an object already has are parameters like any other.
  assert.deepEqual(readPageParams('?page=board&constructor=a&toString=b&__proto__=c'),
    JSON.parse('{"constructor":"a","toString":"b","__proto__":"c"}'));
});

test('view and element are parameters of the page like any other, now that the map is gone', () => {
  // The Tasks page reads the saved view, the memory page the element.
  assert.deepEqual(readPageParams('?project=orders&page=board&view=v7'), { view: 'v7' });
  assert.deepEqual(readPageParams('?project=orders&page=atlas-memory&element=pay'), { element: 'pay' });
  assert.deepEqual(readPageParams(pageUrl('board', { project: 'orders', view: 'v7' }).slice(1)), { view: 'v7' });
});

test('the memory page\'s filters for_task and for_element make the round trip; task stays the task window', () => {
  for (const params of [{ for_task: 'ORD-4' }, { for_element: 'pay' }, { for_task: 'ORD-4', for_element: 'pay' }]) {
    const address = pageUrl('atlas-memory', { project: 'orders', ...params });
    assert.equal(entryPage(address.slice(1)), 'atlas-memory');
    assert.deepEqual(readPageParams(address.slice(1)), params);
    assert.deepEqual(pageTarget('atlas-memory', 'orders', params).params, params);
  }
  assert.equal(pageTarget('atlas-memory', 'orders', { for_task: 'ORD-4' }).address, '/?project=orders&page=atlas-memory&for_task=ORD-4');
});

test('a page cannot write an app key: the project is the current one, and a task opens with openTask', () => {
  const asked = { project: 'other', page: 'inbox', task: 'ORD-4', proposal: 'p1', cycle: 'c2' };
  for (const key of PAGES.map((page) => page.key)) {
    const { address, params } = pageTarget(key, 'orders', asked);
    const query = new URLSearchParams(address.slice(1));
    assert.equal(query.get('project'), 'orders', key);
    assert.equal(query.get('page'), key, key);
    assert.equal(query.has('task'), false, key);
    assert.equal(query.has('proposal'), false, key);
    for (const name of APP_KEYS) assert.equal(name in params, false, key + ': ' + name);
  }
  assert.deepEqual(pageTarget('board', 'orders', asked), { address: '/?project=orders&page=board&cycle=c2', params: { cycle: 'c2' } });
});

test('after openPage the params are what a reload of the new address gives', () => {
  const asked = { version: 3, cycle: '', milestone: null, view: undefined, task: 'ORD-4', zeta: 'z', flag: true, slug: 'a b' };
  for (const key of PAGES.map((page) => page.key)) {
    const { address, params } = pageTarget(key, 'orders', asked);
    assert.deepEqual(params, readPageParams(address.slice(1)), key);
    assert.equal(entryPage(address.slice(1)), key, key);
    for (const value of Object.values(params)) assert.equal(typeof value, 'string', key);
  }
  assert.deepEqual(pageTarget('kb', 'orders', asked).params, { version: '3', zeta: 'z', flag: 'true', slug: 'a b' });
  // The System keeps its places in the hash, which the app writes itself (openSystem).
  assert.equal(pageTarget('system', 'orders').address, '/?project=orders&page=system');
  assert.deepEqual(pageTarget('board', 'orders'), { address: '/?project=orders&page=board', params: {} });
  assert.deepEqual(pageTarget('board', 'orders', null), { address: '/?project=orders&page=board', params: {} });
});

test('openProject writes the address of that page of the other project', () => {
  assert.equal(pageTarget('overview', 'billing').address, '/?project=billing&page=overview');
  assert.equal(pageTarget('board', 'billing', { cycle: 'c2', project: 'orders' }).address, '/?project=billing&page=board&cycle=c2');
  assert.equal(pageTarget('system', 'billing').address, '/?project=billing&page=system');
});

test('the app derives the address and the params of a page from pageTarget, and gives the pages their props', () => {
  // navigate (openPage), the switch to a task of another project and openProject all go through pageTarget.
  assert.match(app, /function navigate\(p, params = \{\}\) \{\n\s+const target = pageTarget\(p, pid, params\);/);
  assert.match(app, /setPageParams\(target\.params\);/);
  assert.doesNotMatch(app, /setPageParams\(p === 'map' \? \{\} : params\)/);
  assert.doesNotMatch(app, /pageUrl\(/, 'every address of a page comes from pageTarget');
  const props = app.match(/const pageProps = \{\n([\s\S]*?)\n {2}\};/);
  assert.ok(props, 'pageProps');
  const names = props[1].split('\n').map((line) => line.trim().match(/^([a-zA-Z]+)[,:]/)?.[1]).filter(Boolean);
  assert.deepEqual(names, ['snapshot', 'project', 'projects', 'members', 'me', 'pid', 'request', 'teamRequest', 'navigate',
    'openPage', 'openSystem', 'openTask', 'openElement', 'openProject', 'newProject', 'busy', 'params']);
  // Everything App renders sits in one provider of the same object (usePage, src/shell/PageContext.jsx).
  assert.match(app, /return \(\n {4}<PageProvider value=\{pageProps\}>\n {4}<div className=\{'app '/);
  assert.match(app, /<\/div>\n {4}<\/PageProvider>\n {2}\);\n\}\ndocument\.documentElement\.lang = language;/);
});

test('the link to a task opens its window over the Tasks page of its project', () => {
  assert.equal(taskLink('orders', 'ORD-4'), '/?project=orders&page=board&task=ORD-4');
  const search = taskLink('orders', 'ORD 4&x').slice(1);
  assert.equal(entryPage(search), 'board');
  assert.equal(new URLSearchParams(search).get('task'), 'ORD 4&x');
  assert.deepEqual(readPageParams(search), {}, 'task is the window over the page, no parameter of the page');
});

test('a task of another project opens on the same page there: a page of the workspace keeps its parameters', () => {
  assert.deepEqual(taskProjectTarget('my', 'billing', { tab: 'created', closed: '1' }),
    { address: '/?project=billing&page=my&tab=created&closed=1', params: { tab: 'created', closed: '1' } });
  // A page of a project drops them: a cycle or a saved view was the other project's.
  assert.deepEqual(taskProjectTarget('board', 'billing', { cycle: 'c2', view: 'v7' }), { address: '/?project=billing&page=board', params: {} });
  assert.deepEqual(taskProjectTarget('system', 'billing', { element: 'pay' }), { address: '/?project=billing&page=system', params: {} });
  // The app's own keys stay the app's: the window opens once the tasks of that project arrive.
  assert.equal(taskProjectTarget('my', 'billing', { task: 'ORD-4', project: 'orders', page: 'inbox' }).address, '/?project=billing&page=my');
});

test('an element opened from another page or from the task window opens in the System, a new entry for Back', () => {
  // The place of the element comes from elementRoute; one the map does not hold leaves the message and nothing else,
  // the task window stays open.
  assert.match(app, /function openElement\(elementId\) \{\n\s+if \(!elementId\) return;\n\s+const route = elementRoute\(publishedProject, elementId\);\n\s+if \(route === null\) \{\n\s+msg\(t\('This element is not on the current map\.'\)\);\n\s+return;\n\s+\}\n\s+setModal\(''\);\n\s+setMenu\(false\);\n\s+goToSystem\(route\);\n\s+\}/);
  // The System's address and the place in its hash are one new entry (systemStep): the first Back returns to the page
  // left. pushState moves no listener of the hash, so the System's menu at the side is told as the browser tells it.
  assert.match(app, /function goToSystem\(route\) \{\n\s+const step = systemStep\(page, location\.hash, pid, route\);/);
  assert.match(app, /setAddress\('pushState', step\.push\);\n\s+window\.dispatchEvent\(new HashChangeEvent\('hashchange'\)\);\n\s+setPage\('system'\);/);
  assert.match(app, /function openSystem\(route\) \{\n\s+if \(modal === 'task'\) setModal\(''\);\n\s+setMenu\(false\);\n\s+goToSystem\(route\);\n\s+\}/);
  // A draft opens on the Proposals of its project's System the same way, in another project too.
  assert.match(app, /switchProject\(projectId, remember, systemAddress\(projectId, 'proposals'\)\);\n\s+window\.dispatchEvent\(new HashChangeEvent\('hashchange'\)\);/);
  assert.match(app, /showSystemDraft\(projectId, id\);[\s\S]{0,400}goToSystem\('proposals'\);\n\s+\}/);
  // No second step: the System's page first and the hash after it were two entries, and the first Back stayed in the
  // System. A question's element opens as a pin does.
  assert.doesNotMatch(app, /navigate\('system'\);\n\s+location\.hash/);
  assert.doesNotMatch(app, /setTimeout\(\(\) => \(location\.hash/);
  assert.doesNotMatch(app, /function (showUnit|showElement|showInSystem)\(/);
  assert.match(app, /onFocusElement: openElement,/);
});

test('a page of a project starts fresh in another project; a page of the workspace stays as it is', () => {
  for (const { key, scope } of PAGES) {
    assert.equal(pageIdentity(key, 'orders'), pageIdentity(key, 'orders'), key);
    if (scope === 'project') assert.notEqual(pageIdentity(key, 'orders'), pageIdentity(key, 'billing'), key);
    else assert.equal(pageIdentity(key, 'orders'), pageIdentity(key, 'billing'), key);
  }
  assert.notEqual(pageIdentity('my', 'orders'), pageIdentity('board', 'workspace'));
});

test('the app keeps the browser\'s history as the shell decides', () => {
  // An element opens in the System (openElement, goToSystem), which keeps the page or the task window left as an entry
  // of its own, so Back returns to it. The task window's pins go the same way.
  assert.match(app, /function openElement\(elementId\) \{\n\s+if \(!elementId\) return;\n\s+const route = elementRoute\(publishedProject, elementId\);/);
  assert.match(app, /onFocusElement=\{openElement\}/);
  assert.doesNotMatch(app, /showTaskAnchor/);
  // A task of another project, and a page of another project: a new entry, so Back returns to the project left. The
  // address that named no project gives its place to the project opened (remember false), with or without a page.
  assert.match(app, /const target = taskProjectTarget\(keep, projectId, pageParams\);\n\s+switchProject\(projectId, true, target\.address\);/);
  assert.match(app, /setAddress\(remember \? 'pushState' : 'replaceState', address \|\| \(id \? '\/\?' \+ new URLSearchParams\(\{ project: id, page: 'system' \}\) : '\/'\)\);/);
  assert.match(app, /const target = pageTarget\(key, projectId, params\);\n\s+if \(key === 'atlas-artifacts'\) setAtlasOpenSlug\(null\);\n\s+switchProject\(projectId, true, target\.address\);/);
  assert.doesNotMatch(app, /history\.replaceState\(null, '', back\)/);
  // Every change of the address in App goes through setAddress, so a step back knows the query the app showed and a
  // move of the System's hash alone stays in the page (popstateAction, src/address.mjs).
  assert.doesNotMatch(app.slice(app.indexOf('function App()')), /history\.(pushState|replaceState)\(/);
  assert.match(app, /const step = popstateAction\(shownSearch, location\.search, PAGE_KEYS\);/);
  // My tasks no longer pushes a copy of its own address: Back is not doubled.
  assert.doesNotMatch(myTasks, /pushState|replaceState/);
});

test('the app renders the open page anew for another project', () => {
  // Every page, the System too, sits in one fragment keyed by pageIdentity, so a page's open forms and pending saves
  // do not carry over to another project.
  assert.match(app, /<React\.Fragment key=\{pageIdentity\(page, pid\)\}>\n\s+\{page === 'system' && !emptyWorkspace && \(/);
  const start = app.indexOf('<React.Fragment key={pageIdentity(page, pid)}>');
  const end = app.indexOf('</React.Fragment>', start);
  for (const { key } of PAGES) {
    const at = app.indexOf(`page === '${key}'`, start);
    assert.ok(at > start && at < end, key + ' is inside the fragment');
  }
  // An empty workspace shows the way to its first project where the System would be.
  assert.ok(app.indexOf("page === 'system' && emptyWorkspace") < start);
});

test('the menu at the side stops being an overlay when the window grows past the narrow layout', () => {
  // The overlay's breakpoint is the one of web/style.css, where .sidebar.mobile-open slides in.
  const css = readFileSync(new URL('../web/style.css', import.meta.url), 'utf8');
  const narrow = css.lastIndexOf('@media (max-width: 900px)', css.indexOf('.sidebar.mobile-open'));
  assert.ok(narrow > 0 && css.indexOf('}\n@media', narrow + 1) > css.indexOf('.sidebar.mobile-open'), 'the overlay is the narrow layout\'s');
  assert.match(app, /const narrow = matchMedia\('\(max-width: 900px\)'\);\n\s+const leave = \(\) => !narrow\.matches && setMenu\(false\);/);
});

test('below the narrow layout Ctrl+\\ opens and closes the overlay menu, not the folded rail that layout never shows', () => {
  assert.match(app, /toggleSidebar: \(\) => \{\n\s+if \(!matchMedia\('\(max-width: 900px\)'\)\.matches\) setCompact\(\(value\) => !value\);\n\s+else if \(menu\) \{\n\s+setMenu\(false\);\n\s+menuOpener\.current\?\.focus\(\);\n\s+\} else \{\n\s+menuOpener\.current = document\.activeElement;\n\s+setMenu\(true\);\n\s+\}\n\s+\},/);
});

test('a task the address names that no longer exists says so instead of opening nothing', () => {
  assert.match(app, /entryTask\.current = null;\n\s+if \(task\) openTask\(task\);\n\s+else setError\(t\('The task \{id\} is not in the project \{name\}\. It may have been deleted, or the link names another project\.', \{ id, name: snapshot\.project\.name \}\)\);/);
});

test('a window that stops working keeps the app, and its Close drops the task from the address', () => {
  // The boundary's reset key is the window and its task: another window, or another task, gets a fresh try. Its
  // Close is the window's, which ends ?task= (the effect that writes the open task into the address).
  assert.match(app, /<ErrorBoundary\n\s+resetKey=\{\[pid, modal, modal === 'task' \? taskDetail\?\.id : ''\]\.join\(' '\)\}\n\s+onClose=\{\(\) => setModal\(''\)\}\n\s+>/);
  const start = app.indexOf("resetKey={[pid, modal, modal === 'task'");
  const end = app.indexOf('</ErrorBoundary>', start);
  for (const window of ["modal === 'delete-project'", "modal === 'user-settings'", "modal === 'task' && taskDetail", "modal === 'mcp'",
    "modal === 'new'"]) {
    const at = app.indexOf(window, start);
    assert.ok(at > start && at < end, window + ' is inside the boundary');
  }
  assert.match(app, /const open = modal === 'task' && taskDetail \? taskDetail\.id : null;/);
});

test('the app writes an address of the old map over before it reads it', () => {
  assert.match(app, /const current = currentAddress\(location\.search, location\.hash\);\nif \(current\) history\.replaceState\(null, '', current\);\nconst query = new URLSearchParams\(location\.search\);/);
  // The map's keys are nobody's now.
  for (const key of ['element', 'inside', 'detail']) assert.doesNotMatch(app, new RegExp(`\\bquery\\.get\\('${key}'\\)`), key);
});
