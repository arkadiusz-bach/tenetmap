import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  c4Index, containersOf, edgePoint, focusLinks, frameDepths, groupScenarios, hasScenarioMap, levelLinks, linkKinds, lanesOf, layout, mapArrows, openState, readState,
  resolve, scenariosAt, staticLinks, tasksAt, anchorOf, variantFrames, variantSteps, variantsOf, writeState,
} from '../src/scenarioMap.mjs';

// The test shop (examples/sklep-testowy/build_units.py writes it): the model the scenario map was built on.
const shop = JSON.parse(readFileSync(new URL('../internal/store/testdata/units-sklep-testowy.json', import.meta.url), 'utf8'));
const ix = c4Index(shop);
const scenario = (id) => shop.scenarios.find((s) => s.id === id);

test('the shop is a whole C4 model: people, external systems, containers in a system and their parts', () => {
  const kinds = {};
  for (const e of ix.elements.values()) kinds[e.kind] = (kinds[e.kind] || 0) + 1;
  assert.deepEqual(kinds, { system: 1, person: 2, cont: 7, comp: 24, table: 6, ext: 3 });
  assert.equal(shop.scenarios.length, 9);
  assert.ok(hasScenarioMap(shop));
  assert.equal(hasScenarioMap({ scenarios: [{ id: 'a', m: [] }] }), false);
  assert.equal(ix.elements.get('api/zam-ctl').parent, 'api');
  assert.equal(ix.elements.get('api').parent, 'sklep');
  assert.equal(ix.elements.get('platnosci').parent, null);
  // Every end of every step is an element of the model.
  for (const sc of shop.scenarios) for (const s of sc.steps) for (const end of [s.a, s.b]) assert.ok(ix.elements.has(end), sc.id + ' ' + end);
});

test('a model without c4 still reads: zewn is an external system, any other service a container', () => {
  const plain = c4Index({ services: [{ id: 'web', n: 'Web', k: 'usluga' }, { id: 'pay', n: 'Pay', k: 'zewn' }] });
  assert.equal(plain.elements.get('web').kind, 'cont');
  assert.equal(plain.elements.get('pay').kind, 'ext');
  assert.deepEqual(plain.top, ['web', 'pay']);
});

test('variants: the main path, each error branch from where it leaves it, and everything', () => {
  const sc = scenario('rejestracja');
  assert.deepEqual(variantsOf(sc).map((v) => v.key), ['main', 'err:Adres zajęty', 'all']);
  const main = variantSteps(sc, 'main');
  assert.ok(main.every((s) => !s.err));
  assert.deepEqual(main.map((s) => s.n), main.map((_, i) => i + 1));
  const branch = variantSteps(sc, 'err:Adres zajęty');
  // seven steps of the main path, then the four of the branch
  assert.equal(branch.length, 7 + 4);
  assert.deepEqual(branch.slice(0, 7).map((s) => s.i), [1, 2, 3, 4, 5, 6, 7]);
  assert.ok(branch.slice(7).every((s) => s.err === 'Adres zajęty'));
  assert.equal(variantSteps(sc, 'all').length, sc.steps.length);
  // an unknown branch falls back to the main path
  assert.deepEqual(variantSteps(sc, 'err:none').map((s) => s.i), main.map((s) => s.i));
});

test('frames show only with everything, renumbered to the steps shown', () => {
  const sc = scenario('rejestracja');
  const all = variantSteps(sc, 'all');
  assert.deepEqual(variantFrames(sc, 'main', variantSteps(sc, 'main')), []);
  const frames = variantFrames(sc, 'all', all);
  assert.equal(frames.length, 3);
  assert.deepEqual(frames[0], { t: 'alt', c: 'adres wolny', a: 8, b: 17 });
  const depths = frameDepths(frames);
  // the background frame of step 14 sits inside "adres wolny"
  assert.equal(depths.find((f) => f.t === 'bg').depth, 1);
  assert.equal(depths[0].depth, 0);
});

test('levels: context closes the system, containers open it, components open what a scenario needs', () => {
  const context = layout(ix, openState(ix, 'context'));
  assert.ok(context.boxes.has('sklep'));
  assert.ok(!context.boxes.has('api'));
  assert.equal(resolve(ix, context, 'api/zam-ctl'), 'sklep');
  assert.equal(resolve(ix, context, 'platnosci'), 'platnosci');

  const containers = layout(ix, openState(ix, 'containers'));
  assert.ok(containers.boxes.get('sklep').open);
  assert.equal(resolve(ix, containers, 'api/zam-ctl'), 'api');
  assert.equal(resolve(ix, containers, 'sklep'), null, 'an open system is a frame, not an end');

  const steps = variantSteps(scenario('koszyk'), 'main');
  const needed = containersOf(ix, steps);
  assert.deepEqual([...needed].sort(), ['api', 'db', 'web']);
  const components = layout(ix, openState(ix, 'components', new Map(), needed));
  assert.equal(resolve(ix, components, 'api/zam-ctl'), 'api/zam-ctl');
  assert.equal(resolve(ix, components, 'worker/mailer'), 'worker', 'the worker stays closed for the cart');
  // by hand: the worker opened, the web closed
  const manual = new Map([['worker', true], ['web', false]]);
  const mixed = layout(ix, openState(ix, 'components', manual, needed));
  assert.equal(resolve(ix, mixed, 'worker/mailer'), 'worker/mailer');
  assert.equal(resolve(ix, mixed, 'web/koszyk'), 'web');
});

test('an open container grows in place and moves what lies right of it and below it, nothing overlaps', () => {
  const closed = layout(ix, openState(ix, 'containers'));
  const open = layout(ix, openState(ix, 'containers', new Map([['api', true]])));
  const api0 = closed.boxes.get('api');
  const api1 = open.boxes.get('api');
  assert.equal(api1.x, api0.x);
  assert.equal(api1.y, api0.y);
  assert.ok(api1.w > api0.w && api1.h > api0.h);
  assert.ok(open.boxes.get('platnosci').x > closed.boxes.get('platnosci').x, 'what lies right moves right');
  assert.ok(open.boxes.get('db').y > closed.boxes.get('db').y, 'what lies below moves down');
  const all = layout(ix, openState(ix, 'components'));
  const tops = ['klient', 'obsluga', 'web', 'panel', 'api', 'cache', 'db', 'kolejka', 'worker', 'platnosci', 'email', 'kurier'];
  for (const a of tops) for (const b of tops) {
    if (a >= b) continue;
    const p = all.boxes.get(a);
    const q = all.boxes.get(b);
    const apart = p.x + p.w <= q.x || q.x + q.w <= p.x || p.y + p.h <= q.y || q.y + q.h <= p.y;
    assert.ok(apart, a + ' and ' + b + ' overlap');
  }
  // a closed system pulls what lay beside it closer without stacking it
  const context = layout(ix, openState(ix, 'context'));
  const shown = ['klient', 'obsluga', 'sklep', 'platnosci', 'email', 'kurier'];
  for (const a of shown) for (const b of shown) {
    if (a >= b) continue;
    const p = context.boxes.get(a);
    const q = context.boxes.get(b);
    assert.ok(p.x + p.w <= q.x || q.x + q.w <= p.x || p.y + p.h <= q.y || q.y + q.h <= p.y, a + ' and ' + b + ' overlap in the context');
  }
  // the parts sit inside their container
  const api = all.boxes.get('api');
  for (const id of ix.elements.get('api').children) {
    const b = all.boxes.get(id);
    assert.ok(b.x >= api.x && b.y >= api.y && b.x + b.w <= api.x + api.w && b.y + b.h <= api.y + api.h, id);
  }
});

test('arrows: one per pair of shown elements, numbered in order; a step inside one element marks it', () => {
  const steps = variantSteps(scenario('rejestracja'), 'main');
  const lay = layout(ix, openState(ix, 'containers'));
  const at = (id) => resolve(ix, lay, id);
  const { pairs, self } = mapArrows(steps, at);
  const webApi = pairs.find((p) => p.a === 'api' && p.b === 'web');
  assert.ok(webApi);
  assert.deepEqual(webApi.steps.map((s) => s.n), [4, 15]);
  assert.equal(webApi.steps[0].from, 'web');
  // everything inside the web (steps 2, 3, 16) is a mark on it
  assert.deepEqual(self.get('web'), [2, 3, 16]);
  const links = staticLinks(shop.scenarios, at);
  assert.ok(links.find((l) => l.a === 'api' && l.b === 'web').scenarios.length >= 7);
});

test('lanes put people first, then the elements in the order the steps reach them', () => {
  const steps = variantSteps(scenario('wysylka'), 'main');
  const lay = layout(ix, openState(ix, 'containers'));
  const lanes = lanesOf(ix, steps, (id) => resolve(ix, lay, id));
  assert.deepEqual(lanes.slice(0, 2), ['obsluga', 'klient']);
  assert.deepEqual(lanes.slice(2, 5), ['panel', 'api', 'db']);
});

test('an edge point lies on the border of its box', () => {
  const box = { x: 0, y: 0, w: 100, h: 50 };
  assert.deepEqual(edgePoint(box, 300, 25), [100, 25]);
  assert.deepEqual(edgePoint(box, 50, -100), [50, 0]);
  assert.deepEqual(edgePoint(box, 50, 25), [50, 25]);
});

test('elements tell the scenarios through them and the tasks pinned to their service', () => {
  assert.deepEqual(scenariosAt(ix, shop.scenarios, 'kurier').map((s) => s.id), ['wysylka']);
  assert.equal(scenariosAt(ix, shop.scenarios, 'db').length, 9);
  assert.equal(anchorOf(ix, 'api/repo'), 'unit:u-api');
  assert.equal(anchorOf(ix, 'sklep'), null);
  const tasks = [{ id: 'A', anchors: ['unit:u-api'] }, { id: 'B', anchors: ['unit:w-koszyk'] }, { id: 'C', anchors: ['x'] }];
  assert.deepEqual(tasksAt(tasks, ['unit:u-api', 'unit:w-koszyk', null]).map((task) => task.id), ['A', 'B']);
});

test('the state of the page lives in its address next to the app\'s own keys', () => {
  assert.deepEqual(readState('?project=p&page=scenario-map'), { scenario: '', variant: 'main', step: 1, view: 'map', level: null });
  const search = writeState('?project=p&page=scenario-map', { scenario: 'koszyk', variant: 'err:Brak towaru', step: 3, view: 'both', level: 'context' });
  const q = new URLSearchParams(search);
  assert.equal(q.get('project'), 'p');
  assert.equal(q.get('page'), 'scenario-map');
  assert.deepEqual(readState(search), { scenario: 'koszyk', variant: 'err:Brak towaru', step: 3, view: 'both', level: 'context' });
  // defaults and a whole-system view leave no keys behind
  assert.equal(writeState('?project=p', { scenario: '', variant: 'main', step: 1, view: 'map', level: null }), '?project=p');
  assert.equal(readState('?view=nope&step=-2').view, 'map');
  assert.equal(readState('?view=nope&step=-2').step, 1);
});

test('each level draws only its own relations: parts are joined inside their container, anything else at the container', () => {
  const all = layout(ix, openState(ix, 'components'));
  const at = (id) => resolve(ix, all, id);
  const detail = staticLinks(shop.scenarios, at);
  const level = levelLinks(ix, shop.scenarios, at);
  assert.ok(level.length < detail.length, level.length + ' of ' + detail.length);
  for (const l of level) {
    const a = ix.elements.get(l.a);
    const b = ix.elements.get(l.b);
    const part = (e) => e.kind === 'comp' || e.kind === 'table';
    if (part(a) || part(b)) assert.equal(a.parent, b.parent, l.a + ' – ' + l.b + ' crosses a container part to part');
  }
  const apiDb = level.find((l) => l.a === 'api' && l.b === 'db');
  assert.ok(apiDb, 'the API and the database are joined at the containers');
  assert.deepEqual(linkKinds(apiDb), ['sql']);
  assert.equal(apiDb.forward, true, 'the API calls the database');
  assert.ok(level.some((l) => l.a === 'api/zam-ctl' && l.b === 'api/zam-svc'), 'parts of the API stay joined inside it');
  // on the containers level there is nothing finer to lift: both lists are the same
  const closed = layout(ix, openState(ix, 'containers'));
  const atClosed = (id) => resolve(ix, closed, id);
  assert.equal(levelLinks(ix, shop.scenarios, atClosed).length, staticLinks(shop.scenarios, atClosed).length);
  // the detailed relations of one element: its own and those of everything inside it
  const repo = focusLinks(ix, detail, 'api/repo');
  assert.ok(repo.length > 0 && repo.every((l) => l.a === 'api/repo' || l.b === 'api/repo'));
  assert.ok(repo.some((l) => l.a === 'db/orders' || l.b === 'db/orders'));
  assert.ok(focusLinks(ix, detail, 'db').every((l) => l.a.startsWith('db') || l.b.startsWith('db')));
  assert.deepEqual(focusLinks(ix, detail, null), []);
  assert.deepEqual(linkKinds({}), ['call']);
});

test('the picker groups the scenarios and finds them by any words of their name or description', () => {
  const groups = groupScenarios(shop.scenarios);
  assert.deepEqual(groups.map((g) => g.group), ['Użytkownicy', 'Koszyk', 'Zamówienia', 'Obsługa']);
  assert.deepEqual(groups[0].items.map((s) => s.id), ['rejestracja', 'logowanie', 'usuniecie-konta']);
  assert.deepEqual(groupScenarios(shop.scenarios, 'webhook').flatMap((g) => g.items.map((s) => s.id)), ['platnosc']);
  assert.deepEqual(groupScenarios(shop.scenarios, 'ZAMÓWIENIE anul').flatMap((g) => g.items.map((s) => s.id)), ['anulowanie']);
  assert.deepEqual(groupScenarios(shop.scenarios, 'nic takiego'), []);
  assert.deepEqual(groupScenarios([{ id: 'x', n: 'X' }]), [{ group: '', items: [{ id: 'x', n: 'X' }] }]);
});
