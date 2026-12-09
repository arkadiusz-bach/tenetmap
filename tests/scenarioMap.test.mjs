import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  c4Index, containersOf, edgePoint, focusLinks, frameDepths, groupScenarios, hasScenarioMap, levelLinks, linkKinds, lanesOf, layout, mapArrows, openState, readState,
  resolve, scenariosAt, staticLinks, tasksAt, anchorOf, pathOf, pathElements, fitView, zoomAt, panBy, revealView, wheelFactor, filterSteps, framesOf, SCALE, pickerGroups, variantInfo, mainStepOf, pressTracker, clickPick, linkPick, pickedLink, arrowStep, DRAG_SLOP, groupPick, pickedGroup, panelBack, DOUBLE_CLICK, groupSteps, stepRange, badgeRow, pillWidth, fitBadges, badgeMax, placeLabels, routeLinks, svgPath, crossingsOf, bridgePlan, variantFrames, variantSteps, variantsOf, writeState, codeSteps, codeEnd, isCode,
} from '../src/scenarioMap.mjs';

// The test shop (examples/sklep-testowy/build_units.py writes it): the model the scenario map was built on.
const shop = JSON.parse(readFileSync(new URL('../internal/store/testdata/units-sklep-testowy.json', import.meta.url), 'utf8'));
const ix = c4Index(shop);
const scenario = (id) => shop.scenarios.find((s) => s.id === id);

test('the shop is a whole C4 model: people, external systems, containers in a system and their parts', () => {
  const kinds = {};
  for (const e of ix.elements.values()) kinds[e.kind] = (kinds[e.kind] || 0) + 1;
  assert.deepEqual(kinds, { system: 1, person: 2, cont: 7, comp: 24, table: 6, ext: 3, code: 13, col: 23 });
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

const overlap = (p, q) => !(p.x + p.w <= q.x || q.x + q.w <= p.x || p.y + p.h <= q.y || q.y + q.h <= p.y);
const tops = ['klient', 'obsluga', 'web', 'panel', 'api', 'cache', 'db', 'kolejka', 'worker', 'platnosci', 'email', 'kurier'];

// No two boxes of one level overlap, and every part sits inside its container.
function assertTidy(lay, ids, what) {
  for (const a of ids) for (const b of ids) {
    if (a >= b || !lay.boxes.has(a) || !lay.boxes.has(b) || pathOf(ix, a).includes(b) || pathOf(ix, b).includes(a)) continue;
    assert.ok(!overlap(lay.boxes.get(a), lay.boxes.get(b)), a + ' and ' + b + ' overlap ' + what);
  }
  for (const [id, box] of lay.boxes) {
    const e = ix.elements.get(id);
    if (e.kind !== 'comp' && e.kind !== 'table' && e.kind !== 'code' && e.kind !== 'col') continue;
    const c = lay.boxes.get(e.parent);
    assert.ok(box.x >= c.x && box.y >= c.y && box.x + box.w <= c.x + c.w && box.y + box.h <= c.y + c.h, id + ' ' + what);
    for (const other of ix.elements.get(e.parent).children) {
      if (other !== id && lay.boxes.has(other)) assert.ok(!overlap(box, lay.boxes.get(other)), id + ' and ' + other + ' ' + what);
    }
  }
}

test('the automatic layout needs no x or y: persons, the system, external systems from left to right', () => {
  // The same shop with every position taken away lays out the same.
  const bare = c4Index({ ...shop, services: shop.services.map(({ x, y, ...rest }) => rest) });
  const context = layout(bare, openState(bare, 'context'));
  const col = (id) => context.boxes.get(id).x;
  assert.ok(col('klient') < col('sklep') && col('sklep') < col('platnosci'));
  assert.equal(col('klient'), col('obsluga'));
  assert.equal(col('platnosci'), col('email'));
  assert.equal(col('email'), col('kurier'));
  assert.deepEqual([...context.boxes.keys()].sort(), ['email', 'klient', 'kurier', 'obsluga', 'platnosci', 'sklep']);
  assertTidy(context, [...context.boxes.keys()], 'in the context');
  // The containers in columns by their calls: the front ends, then the API, the stores, the worker that reads the queue.
  const lay = layout(bare, openState(bare, 'containers'));
  const x = (id) => lay.boxes.get(id).x;
  assert.ok(x('klient') < x('web'));
  assert.equal(x('web'), x('panel'));
  assert.ok(x('web') < x('api'));
  assert.ok(x('api') < x('db'));
  assert.equal(x('db'), x('cache'));
  assert.equal(x('db'), x('kolejka'), 'stores share a column');
  assert.ok(x('kolejka') < x('worker'));
  assert.ok(x('worker') < x('email'));
  // The frame of the system holds its containers and none of the rest.
  const frame = lay.boxes.get('sklep');
  for (const id of ix.elements.get('sklep').children) {
    const b = lay.boxes.get(id);
    assert.ok(b.x > frame.x && b.y > frame.y && b.x + b.w < frame.x + frame.w && b.y + b.h < frame.y + frame.h, id);
  }
  for (const id of ['klient', 'obsluga', 'platnosci', 'email', 'kurier']) assert.ok(!overlap(frame, lay.boxes.get(id)), id);
  assertTidy(lay, tops, 'at the containers');
});

test('the automatic layout is the same every time and keeps its order when a container opens', () => {
  const once = layout(ix, openState(ix, 'components'));
  const again = layout(c4Index(JSON.parse(JSON.stringify(shop))), openState(ix, 'components'));
  assert.deepEqual([...again.boxes], [...once.boxes]);
  const closed = layout(ix, openState(ix, 'containers'));
  for (const opened of ['api', 'db', 'web', 'worker']) {
    const open = layout(ix, openState(ix, 'containers', new Map([[opened, true]])));
    assertTidy(open, [...open.boxes.keys()].filter((id) => tops.includes(id) || id.includes('/')), 'with ' + opened + ' open');
    assert.ok(open.boxes.get(opened).w >= closed.boxes.get(opened).w && open.boxes.get(opened).h > closed.boxes.get(opened).h);
    // Every pair of top elements keeps its order across and down.
    for (const a of tops) for (const b of tops) {
      const p0 = closed.boxes.get(a), q0 = closed.boxes.get(b), p1 = open.boxes.get(a), q1 = open.boxes.get(b);
      // (one column centres its boxes, so a box that grows wider than the others starts left of them)
      if (p0.x !== q0.x) assert.equal(Math.sign(p0.x - q0.x), Math.sign(p1.x - q1.x), a + ' ' + b + ' across, ' + opened + ' open');
      else assert.equal(Math.sign(p0.y - q0.y), Math.sign(p1.y - q1.y), a + ' ' + b + ' down, ' + opened + ' open');
    }
  }
  assertTidy(once, tops, 'at the components');
});

test('the parts of a container stand in columns by their calls, the caller left of what it calls', () => {
  const lay = layout(ix, openState(ix, 'components'));
  const at = (id) => lay.boxes.get(id);
  const calls = ix.calls.filter(([a, b]) => ix.elements.get(a).parent === 'api' && ix.elements.get(b).parent === 'api' && a !== b);
  assert.ok(calls.length > 3);
  const forward = calls.filter(([a, b]) => at(a).x < at(b).x).length;
  assert.ok(forward >= calls.length * 0.8, forward + ' of ' + calls.length + ' calls go right');
  // the controllers come first, the repository after the services
  assert.ok(at('api/zam-ctl').x < at('api/zam-svc').x);
  assert.ok(at('api/zam-svc').x < at('api/repo').x);
});

test('a manual layout keeps the stored places; an open container grows in place', () => {
  const hand = c4Index({ ...shop, layout: 'manual' });
  const closed = layout(hand, openState(hand, 'containers'));
  const api = shop.services.find((s) => s.id === 'api');
  assert.equal(closed.boxes.get('api').x, api.x);
  assert.equal(closed.boxes.get('api').y, api.y);
  const open = layout(hand, openState(hand, 'containers', new Map([['api', true]])));
  assert.equal(open.boxes.get('api').x, api.x);
  assert.ok(open.boxes.get('platnosci').x > closed.boxes.get('platnosci').x, 'what lies right moves right');
  assertTidy(layout(hand, openState(hand, 'components')), tops, 'by hand');
});

test('lines leave by the side facing the other end, in level and upright runs, clear of other boxes', () => {
  for (const level of ['context', 'containers', 'components', 'code']) {
    const lay = layout(ix, openState(ix, level));
    const at = (id) => resolve(ix, lay, id);
    const links = levelLinks(ix, shop.scenarios, at);
    const routes = routeLinks(ix, lay, links.map((l) => ({ key: l.a + '>' + l.b, a: l.a, b: l.b })));
    assert.equal(routes.size, links.length, level);
    const crossed = [];
    for (const l of links) {
      const pts = routes.get(l.a + '>' + l.b);
      for (let i = 1; i < pts.length; i++) {
        const [a, b] = [pts[i - 1], pts[i]];
        assert.ok(Math.abs(a[0] - b[0]) < 0.01 || Math.abs(a[1] - b[1]) < 0.01, 'a slanted segment ' + l.a + '>' + l.b);
        // what the line may touch: its ends and what holds them
        const own = new Set([...pathOf(ix, l.a), ...pathOf(ix, l.b)]);
        for (const [id, box] of lay.boxes) {
          if (own.has(id) || box.open) continue;
          const x0 = Math.min(a[0], b[0]), x1 = Math.max(a[0], b[0]), y0 = Math.min(a[1], b[1]), y1 = Math.max(a[1], b[1]);
          if (x1 > box.x && x0 < box.x + box.w && y1 > box.y && y0 < box.y + box.h) crossed.push(l.a + '>' + l.b + ' over ' + id);
        }
      }
      // the ends lie on the sides of the boxes
      const A = lay.boxes.get(l.a);
      const [px, py] = pts[0];
      assert.ok(px === A.x || px === A.x + A.w || py === A.y || py === A.y + A.h, 'the start of ' + l.a + '>' + l.b);
    }
    assert.deepEqual(crossed, [], level);
    // two labels never cover each other or a box
    const sizes = new Map(links.map((l) => [l.a + '>' + l.b, { w: 60, h: 14 }]));
    const labels = [...placeLabels(ix, lay, routes, sizes).values()];
    for (let i = 0; i < labels.length; i++) for (let j = i + 1; j < labels.length; j++) assert.ok(!overlap(labels[i], labels[j]), level);
    for (const r of labels) for (const box of lay.boxes.values()) if (!box.open) assert.ok(!overlap(r, box), level);
  }
});

test('an SVG path rounds the corners of a line', () => {
  assert.equal(svgPath([[0, 0], [100, 0]]), 'M0 0L100 0');
  assert.equal(svgPath([[0, 0], [50, 0], [50, 40]]), 'M0 0L42 0Q50 0 50 8L50 40');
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
  assert.deepEqual(readState('?project=p&page=scenario-map'), { scenario: '', variant: 'main', step: 1, view: 'map', level: null, surroundings: false });
  const search = writeState('?project=p&page=scenario-map', { scenario: 'koszyk', variant: 'err:Brak towaru', step: 3, view: 'sequence', level: 'context' });
  const q = new URLSearchParams(search);
  assert.equal(q.get('project'), 'p');
  assert.equal(q.get('page'), 'scenario-map');
  assert.deepEqual(readState(search), { scenario: 'koszyk', variant: 'err:Brak towaru', step: 3, view: 'sequence', level: 'context', surroundings: false });
  // the view with both is gone: an old address with it opens the sequence
  assert.equal(readState('?view=both&scenario=koszyk').view, 'sequence');
  assert.equal(readState('?view=other').view, 'map');
  assert.equal(readState(writeState('', { scenario: 'koszyk', step: 1, view: 'map', level: null, surroundings: true })).surroundings, true);
  assert.ok(!writeState('', { scenario: '', step: 1, view: 'map', level: null, surroundings: true }).includes('surroundings'), 'no scenario, no surroundings');
  // defaults and a whole-system view leave no keys behind
  assert.equal(writeState('?project=p', { scenario: '', variant: 'main', step: 1, view: 'map', level: null }), '?project=p');
  assert.equal(readState('?view=nope&step=-2').view, 'map');
  assert.equal(readState('?view=nope&step=-2').step, 1);
});

test('without a scenario every level draws only the general relations: never part to part, even in an open container', () => {
  const all = layout(ix, openState(ix, 'components'));
  const at = (id) => resolve(ix, all, id);
  const detail = staticLinks(shop.scenarios, at);
  const level = levelLinks(ix, shop.scenarios, at);
  assert.ok(level.length < detail.length, level.length + ' of ' + detail.length);
  for (const l of level) {
    for (const end of [l.a, l.b]) assert.ok(['person', 'ext', 'cont', 'system'].includes(ix.elements.get(end).kind), l.a + ' – ' + l.b);
  }
  // the components level draws the same lines as the containers level
  const atClosed0 = (id) => resolve(ix, layout(ix, openState(ix, 'containers')), id);
  const key = (ls) => ls.map((l) => l.a + '>' + l.b).sort();
  assert.deepEqual(key(level), key(levelLinks(ix, shop.scenarios, atClosed0)));
  const apiDb = level.find((l) => l.a === 'api' && l.b === 'db');
  assert.ok(apiDb, 'the API and the database are joined at the containers');
  assert.deepEqual(linkKinds(apiDb), ['sql']);
  assert.equal(apiDb.forward, true, 'the API calls the database');
  assert.ok(!level.some((l) => l.a.includes('/') || l.b.includes('/')), 'no line part to part');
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

test('the path only: the map keeps what a scenario passes, in the same order, nothing overlapping', () => {
  const steps = variantSteps(scenario('koszyk'), 'main');
  const only = pathElements(ix, steps);
  assert.deepEqual([...only].sort(), ['api', 'db', 'klient', 'web']);
  const full = layout(ix, openState(ix, 'containers'));
  const path = layout(ix, openState(ix, 'containers'), only);
  assert.deepEqual([...path.boxes.keys()].filter((id) => !id.includes('/')).sort(), ['api', 'db', 'klient', 'sklep', 'web']);
  assert.ok(path.w < full.w);
  const x = (lay, id) => lay.boxes.get(id).x;
  assert.ok(x(path, 'klient') < x(path, 'web') && x(path, 'web') < x(path, 'api') && x(path, 'api') < x(path, 'db'));
  // the context keeps the system when one of its containers is on the path
  const context = layout(ix, openState(ix, 'context'), only);
  assert.deepEqual([...context.boxes.keys()].sort(), ['klient', 'sklep']);
});

test('zoom keeps the point under the pointer; a pan moves by the pointer; fit centres the map', () => {
  const v = { x: 100, y: 50, s: 1 };
  const z = zoomAt(v, 2, 300, 200);
  assert.equal(z.s, 2);
  // the map point under (300, 200) stays there
  assert.equal(v.x + 300 / v.s, z.x + 300 / z.s);
  assert.equal(v.y + 200 / v.s, z.y + 200 / z.s);
  assert.equal(zoomAt(v, 1000, 0, 0).s, SCALE.max);
  assert.equal(zoomAt(v, 0.0001, 0, 0).s, SCALE.min);
  assert.deepEqual(panBy({ x: 0, y: 0, s: 2 }, 40, -20), { x: -20, y: 10, s: 2 });
  const fit = fitView({ x: 0, y: 0, w: 2000, h: 500 }, { w: 1000, h: 1000 });
  assert.equal(fit.s, 0.5);
  assert.equal(fit.x + 1000 / 2 / fit.s, 1000, 'centred across');
  assert.equal(fit.y + 1000 / 2 / fit.s, 250, 'centred down');
  assert.equal(fitView({ x: 0, y: 0, w: 2000, h: 500 }, { w: 1000, h: 1000 }, 0.66).s, 0.66, 'not below the floor');
  assert.equal(fitView({ x: 0, y: 0, w: 100, h: 100 }, { w: 1000, h: 1000 }).s, 1, 'a small map is not blown up');
  // revealing: a rectangle in sight keeps the view, one off it centres it
  const view = { x: 0, y: 0, s: 1 };
  assert.equal(revealView(view, { x: 100, y: 100, w: 50, h: 50 }, { w: 800, h: 600 }), view);
  const moved = revealView(view, { x: 2000, y: 100, w: 50, h: 50 }, { w: 800, h: 600 });
  assert.equal(moved.x, 2025 - 400);
  // ... but not past the edge of a map larger than the canvas
  assert.equal(revealView(view, { x: 2000, y: 100, w: 50, h: 50 }, { w: 800, h: 600 }, 30, { x: 0, y: 0, w: 2100, h: 600 }).x, 2100 - 800);
  // the wheel: down zooms out, up in, a pinch (ctrl) is finer per unit, lines count as pixels
  assert.ok(wheelFactor({ deltaY: 100, deltaMode: 0 }) < 1);
  assert.ok(wheelFactor({ deltaY: -100, deltaMode: 0 }) > 1);
  assert.equal(wheelFactor({ deltaY: 3, deltaMode: 1 }), wheelFactor({ deltaY: 48, deltaMode: 0 }));
});

test('the window with the steps finds them by words of their label, ends, kind and frames', () => {
  const sc = scenario('rejestracja');
  const steps = variantSteps(sc, 'all');
  const frames = variantFrames(sc, 'all', steps);
  const name = (id) => ix.elements.get(id)?.n || id;
  assert.equal(filterSteps(steps, frames, '').length, steps.length);
  const alt = filterSteps(steps, frames, 'alt');
  assert.ok(alt.length > 0 && alt.every((s) => framesOf(frames, s.n).some((f) => f.t === 'alt')));
  const ret = filterSteps(steps, frames, 'ret');
  assert.ok(ret.length > 0 && ret.every((s) => s.k === 'ret' || JSON.stringify(s).toLowerCase().includes('ret')));
  assert.deepEqual(filterSteps(steps, frames, String(steps[4].n) + ' ' + steps[4].l.split(' ')[0]).map((s) => s.n).includes(steps[4].n), true);
  assert.equal(filterSteps(steps, frames, 'zzz-nothing').length, 0);
  assert.ok(filterSteps(steps, frames, name(steps[0].a).toLowerCase()).includes(steps[0]));
});

test('lines cross as little as the shop allows, and a crossing left gets a bridge', () => {
  // The crossings of the shop's lines; before the routing chose its way by them (commit 5e74cae) they were
  // 2, 11 and 29 without a scenario and 60 over all scenarios and variants.
  const count = (lay, pairs) => crossingsOf(routeLinks(ix, lay, pairs.map((p) => ({ key: p.a + '>' + p.b, a: p.a, b: p.b })))).length;
  const levels = {};
  for (const level of ['context', 'containers', 'components']) {
    const lay = layout(ix, openState(ix, level));
    levels[level] = count(lay, levelLinks(ix, shop.scenarios, (id) => resolve(ix, lay, id)));
  }
  assert.ok(levels.context <= 2 && levels.containers <= 3 && levels.components <= 4, JSON.stringify(levels));
  let total = 0;
  for (const sc of shop.scenarios) for (const v of variantsOf(sc)) {
    const steps = variantSteps(sc, v.key);
    const lay = layout(ix, openState(ix, 'components', new Map(), containersOf(ix, steps)), pathElements(ix, steps));
    total += count(lay, mapArrows(steps, (id) => resolve(ix, lay, id)).pairs);
  }
  assert.ok(total <= 37, 'crossings over all scenarios: ' + total);
  // a bridge: a small arc on the level line where an upright one crosses it
  const routes = new Map([['h', [[0, 50], [200, 50]]], ['v', [[100, 0], [100, 100]]]]);
  const crossings = crossingsOf(routes);
  assert.deepEqual(crossings, [['h', 1, 100, 50]]);
  assert.equal(svgPath(routes.get('h'), 8, [[1, 100]]), 'M0 50L95 50A5 5 0 0 1 105 50L200 50');
  assert.equal(svgPath([[200, 50], [0, 50]], 8, [[1, 100]]), 'M200 50L105 50A5 5 0 0 0 95 50L0 50');
  // a crossing near an end still gets its bridge, kept on the segment
  assert.equal(svgPath(routes.get('h'), 8, [[1, 3]]), 'M0 50L0 50A4 4 0 0 1 8 50L200 50');
  // next to a corner the corner rounds less, so the bridge has room
  const bend = [[0, 50], [100, 50], [100, 150]];
  assert.equal(bridgePlan(bend, [], 8).radius[1], 8);
  const near = bridgePlan(bend, [[1, 92]], 8);
  assert.equal(near.radius[1], 2);
  assert.deepEqual(near.arcs.map((a) => [a.x0, a.x1]), [[87, 97]]);
  // two crossings close together share one wider bridge
  assert.deepEqual(bridgePlan(routes.get('h'), [[1, 100], [1, 106]]).arcs.map((a) => [a.x0, a.x1]), [[95, 111]]);
});

test('every crossing left on the map has a bridge: each level without a scenario and every scenario on each level', () => {
  const covered = (routes) => {
    const missing = [];
    const hops = new Map();
    for (const [key, i, x] of crossingsOf(routes)) {
      if (!hops.has(key)) hops.set(key, []);
      hops.get(key).push([i, x]);
    }
    for (const [key, list] of hops) {
      const { arcs } = bridgePlan(routes.get(key), list, 8);
      for (const [i, x] of list) {
        if (!arcs.some((a) => a.i === i && x > Math.min(a.x0, a.x1) && x < Math.max(a.x0, a.x1))) missing.push(key + ' at ' + x);
      }
    }
    return missing;
  };
  let seen = 0;
  for (const level of ['context', 'containers', 'components', 'code']) {
    const lay = layout(ix, openState(ix, level));
    const links = levelLinks(ix, shop.scenarios, (id) => resolve(ix, lay, id));
    const routes = routeLinks(ix, lay, links.map((l) => ({ key: l.a + '>' + l.b, a: l.a, b: l.b })));
    seen += crossingsOf(routes).length;
    assert.deepEqual(covered(routes), [], level);
    for (const sc of shop.scenarios) for (const v of variantsOf(sc)) {
      const steps = variantSteps(sc, v.key);
      for (const only of [pathElements(ix, steps), null]) {
        const own = level === 'code' ? codeSteps(ix, steps) : steps;
        const lay2 = layout(ix, openState(ix, level, new Map(), level === 'components' || level === 'code' ? containersOf(ix, own) : null), only);
        const pairs = mapArrows(own, (id) => resolve(ix, lay2, id)).pairs;
        const r2 = routeLinks(ix, lay2, pairs.map((p) => ({ key: p.a + '>' + p.b, a: p.a, b: p.b })));
        seen += crossingsOf(r2).length;
        assert.deepEqual(covered(r2), [], level + ' ' + sc.id + ' ' + v.key);
      }
    }
  }
  assert.ok(seen > 0);
});

test('the scenario picker lists each scenario with its variants under it; a search finds a variant by its name', () => {
  const info = variantInfo(scenario('rejestracja'));
  assert.deepEqual(info.map((v) => v.key), ['main', 'err:Adres zajęty', 'all']);
  assert.equal(info[1].after, 7, 'the branch leaves after step 7 of the main path');
  assert.equal(info[1].count, 11);
  assert.equal(info[0].after, null);
  // closed: no variants shown; open: all of them
  const closed = pickerGroups(shop.scenarios, '');
  assert.equal(closed.flatMap((g) => g.items).length, shop.scenarios.length);
  assert.ok(closed.flatMap((g) => g.items).every((it) => it.variants.length === 0 && !it.open));
  const open = pickerGroups(shop.scenarios, '', new Set(['rejestracja']));
  const rej = open.flatMap((g) => g.items).find((it) => it.sc.id === 'rejestracja');
  assert.equal(rej.open, true);
  assert.deepEqual(rej.variants.map((v) => v.key), ['main', 'err:Adres zajęty', 'all']);
  // a search for a branch's name shows its scenario with that branch
  const found = pickerGroups(shop.scenarios, 'zajęty').flatMap((g) => g.items);
  assert.deepEqual(found.map((it) => it.sc.id), ['rejestracja']);
  assert.deepEqual(found[0].variants.map((v) => v.key), ['err:Adres zajęty']);
  // words of the scenario and of the branch together
  assert.deepEqual(pickerGroups(shop.scenarios, 'rejestr zajęty').flatMap((g) => g.items).map((it) => it.sc.id), ['rejestracja']);
  // a search for a scenario's own name shows it without opening it
  const byName = pickerGroups(shop.scenarios, scenario('koszyk').n.split(' ')[0]).flatMap((g) => g.items).find((it) => it.sc.id === 'koszyk');
  assert.ok(byName && byName.variants.length === 0);
  // the names of the main path and everything come from the label given (the reader's language)
  const pl = pickerGroups(shop.scenarios, 'ścieżka', new Set(), (v) => (v.kind === 'main' ? 'Ścieżka główna' : v.name));
  assert.ok(pl.flatMap((g) => g.items).every((it) => it.variants.every((v) => v.kind === 'main')));
});

test('everything with frames is the sequence: on the map alone a step of it goes to the same step of the main path', () => {
  const sc = scenario('rejestracja');
  const all = variantSteps(sc, 'all');
  const main = variantSteps(sc, 'main');
  // a step the main path has keeps its place
  for (const s of main) assert.equal(mainStepOf(sc, s.i), s.n);
  // a step of an error branch goes to the main step before it
  const branch = all.find((s) => s.err);
  const before = main.filter((s) => s.i < branch.i).pop();
  assert.equal(mainStepOf(sc, branch.n), before.n);
  assert.equal(mainStepOf(sc, 1), 1);
});

test('a press that does not move is a click that chooses; a drag moves the map and its click is swallowed', () => {
  // pointerdown, pointerup without a move: a click, nothing to move
  const p = pressTracker();
  assert.equal(p.down(100, 100), true);
  assert.equal(p.move(101, 102), null); // a tremble under DRAG_SLOP is still a click
  assert.deepEqual(p.up(), { dragged: false });
  // a press that moves: the map moves from where the press began, and the click after it does not choose
  assert.equal(p.down(100, 100), true);
  assert.deepEqual(p.move(100 + DRAG_SLOP, 100), { dx: DRAG_SLOP, dy: 0, first: true });
  assert.deepEqual(p.move(110, 95), { dx: 6, dy: -5, first: false });
  assert.equal(p.dragging, true);
  assert.deepEqual(p.up(), { dragged: true });
  assert.equal(p.pressed, false);
  // a move with no press, another button, a press on a control: no drag
  assert.equal(p.move(200, 200), null);
  assert.equal(p.down(0, 0, 2), false);
  assert.equal(p.down(0, 0, 0, true), false);
  assert.equal(p.move(50, 50), null);
  assert.deepEqual(p.up(), { dragged: false });
});

test('the first click shows a thing in the panel, a click in the same place hides the panel, a double-click does not blink', () => {
  // shown: the panel is open and shows what the click lies on
  assert.equal(clickPick(false), 'show');
  assert.equal(clickPick(true), 'hide');
  // the second click of a double-click (detail 2) does nothing: the first one did it, the double-click opens
  assert.equal(clickPick(false, 2), 'none');
  assert.equal(clickPick(true, 2), 'none');
  // three clicks in one place: show, hide, show (the state the page keeps between them)
  let panel = false;
  let picked = null;
  for (const want of ['show', 'hide', 'show']) {
    const what = clickPick(panel && picked === 'api');
    assert.equal(what, want);
    if (what === 'show') { panel = true; picked = 'api'; } else { panel = false; picked = null; }
  }
  // a click on something else while the panel shows 'api' changes what it shows, it does not hide it
  assert.equal(clickPick(panel && picked === 'web'), 'show');
  // a relation and a group of steps have their own keys, apart from the elements
  const key = linkPick('web', 'api');
  assert.equal(pickedLink(key), 'web>api');
  assert.equal(pickedLink('api'), null);
  assert.equal(pickedLink(null), null);
  assert.equal(pickedGroup(groupPick('shop')), 'shop');
  assert.equal(pickedGroup(key), null);
  // every relation of the map without a scenario can be chosen by its key
  const at = (id) => resolve(ix, layout(ix, openState(ix, 'containers', new Map(), null)), id);
  for (const l of levelLinks(ix, shop.scenarios, at)) assert.equal(pickedLink(linkPick(l.a, l.b)), l.a + '>' + l.b);
});

test('marks of steps: as many numbers as fit, one mark of the same shape for the rest, listed in the panel', () => {
  const st = (...ns) => ns.map((n) => ({ n }));
  assert.equal(stepRange([5, 6, 7, 8]), '5–8');
  assert.equal(stepRange([13, 2, 5]), '2…13');
  // few numbers: all of them, no '+n'
  assert.deepEqual(badgeRow(st(1, 19), 1), { shown: [1, 19], pill: null, width: 43 });
  // many on one arrow: four numbers and '+5' for the rest; the current one is always a number of its own
  const many = badgeRow(st(1, 2, 3, 4, 5, 6, 7, 8, 9), 2);
  assert.deepEqual(many.shown, [1, 2, 3, 4]);
  assert.deepEqual(many.pill, { label: '+5', ns: [5, 6, 7, 8, 9], on: false });
  const late = badgeRow(st(1, 2, 3, 4, 5, 6, 7, 8, 9), 8);
  assert.deepEqual(late.shown, [1, 2, 3, 8]);
  assert.deepEqual(late.pill.ns, [4, 5, 6, 7, 9]);
  assert.equal(late.width, 4 * 23 - 3 + 3 + pillWidth('+5'));
  // inside a box: as many as its width holds, the row never wider than the box
  for (const w of [200, 300, 450, 700]) {
    const max = fitBadges(w);
    const row = badgeRow(st(...Array.from({ length: 30 }, (_, i) => i + 1)), 12, { max });
    assert.equal(row.shown.length + 1, max);
    assert.ok(row.shown.includes(12));
    assert.ok(row.width <= w - 24, w + ': ' + row.width);
  }
  assert.ok(fitBadges(450) > fitBadges(200));
  // the order scenario on the context level: the steps inside the shop are one group of the same steps the map hides
  const sc = scenario('zamowienie');
  const steps = variantSteps(sc, 'main');
  const lay = layout(ix, openState(ix, 'context', new Map(), null));
  const at = (id) => resolve(ix, lay, id);
  const arrows = mapArrows(steps, at);
  for (const [id, ns] of arrows.self) {
    assert.deepEqual(groupSteps(ix, steps, at, id).map((s) => s.n), ns);
    // the shop on the context level: its fifteen steps inside do not all fit; numbers and '+n' cover all of them
    const row = badgeRow(ns.map((n) => ({ n })), 0, { max: badgeMax(ix, lay, id) });
    assert.deepEqual([...row.shown, ...(row.pill?.ns || [])].sort((x, y) => x - y), ns);
    if (ns.length > 10) assert.ok(row.shown.length >= 5 && row.pill, id);
  }
  assert.ok([...arrows.self.values()].some((ns) => ns.length > 10));
  // the steps between two boxes, either way
  for (const pr of arrows.pairs) {
    assert.deepEqual(groupSteps(ix, steps, at, pr.a + '>' + pr.b).map((s) => s.n), pr.steps.map((s) => s.n));
    assert.deepEqual(groupSteps(ix, steps, at, pr.b + '>' + pr.a).map((s) => s.n), pr.steps.map((s) => s.n));
  }
});

test('a click on a scenario\'s arrow goes to its step, the next clicks walk the other steps along it', () => {
  const pair = { a: 'x', b: 'y', steps: [{ n: 7 }, { n: 3 }, { n: 12 }] };
  assert.equal(arrowStep(pair, 1), 3);
  assert.equal(arrowStep(pair, undefined), 3);
  assert.equal(arrowStep(pair, 3), 7);
  assert.equal(arrowStep(pair, 7), 12);
  assert.equal(arrowStep(pair, 12), 3);
  assert.equal(arrowStep({ steps: [] }, 1), null);
  // on the shop: every arrow of the order scenario leads to a step that passes it
  const sc = scenario('zamowienie');
  const steps = variantSteps(sc, 'main');
  const lay = layout(ix, openState(ix, 'components', new Map(), containersOf(ix, steps)));
  const at = (id) => resolve(ix, lay, id);
  for (const pr of mapArrows(steps, at).pairs) {
    const n = arrowStep(pr, 0);
    assert.ok(pr.steps.some((s) => s.n === n));
  }
});

test('hiding the panel is at once; a double-click soon after brings back what it showed', () => {
  // the second click on what the panel shows hides it at once: no wait for a double-click
  assert.equal(clickPick(true, 1), 'hide');
  const was = { picked: 'api', step: null, at: 1000 };
  // a double-click on a container right after (its dblclick comes within the time of a double-click) shows it again
  assert.equal(panelBack(was, 1000 + 180), was);
  assert.equal(panelBack(was, 1000 + DOUBLE_CLICK), was);
  // later, or with nothing hidden, nothing comes back
  assert.equal(panelBack(was, 1000 + DOUBLE_CLICK + 1), null);
  assert.equal(panelBack(null, 1000), null);
});

test('the code level: classes and functions inside a component, columns inside a table, steps at their methods', () => {
  // the shop describes the code of five components of the API and the columns of five tables
  const code = [...ix.elements.values()].filter((e) => e.kind === 'code');
  const cols = [...ix.elements.values()].filter((e) => e.kind === 'col');
  assert.deepEqual([...new Set(code.map((e) => e.parent))].sort(), ['api/plat-svc', 'api/repo', 'api/webhook-ctl', 'api/zam-ctl', 'api/zam-svc']);
  assert.deepEqual([...new Set(cols.map((e) => e.parent))].sort(), ['db/carts', 'db/order_items', 'db/orders', 'db/outbox', 'db/payments']);
  const svc = ix.elements.get('api/zam-svc#OrderService');
  assert.equal(svc.ck, 'class');
  assert.ok(svc.m.some((m) => m.n === 'Create' && m.line === 40));
  assert.equal(ix.elements.get('db/orders#id').pk, true);
  assert.equal(ix.elements.get('db/order_items#order_id').fk, 'orders.id');
  assert.ok(ix.codeLinks.some((l) => l.a === 'api/zam-svc#OrderService' && l.b === 'api/zam-svc#Orders' && l.k === 'implements'));
  // a step's end at the class it names; an unknown name or none stays at the component
  assert.equal(codeEnd(ix, 'api/zam-svc', 'OrderService.Create'), 'api/zam-svc#OrderService');
  assert.equal(codeEnd(ix, 'api/zam-svc', 'Nothing.Here'), 'api/zam-svc');
  assert.equal(codeEnd(ix, 'api/auth-svc', undefined), 'api/auth-svc');
  // the order scenario on the code level: components with code open inside their open containers, the steps go
  // from class to class, and on the components level the same steps stand at the components
  const steps = codeSteps(ix, variantSteps(scenario('zamowienie'), 'main'));
  const create = steps.find((s) => s.l === 'create()');
  assert.equal(create.a, 'api/zam-ctl#OrderHandler');
  assert.equal(create.b, 'api/zam-svc#OrderService');
  assert.equal(create.a0, 'api/zam-ctl');
  const needed = containersOf(ix, steps);
  assert.ok(needed.has('api') && needed.has('api/zam-svc') && needed.has('db'));
  const state = openState(ix, 'code', new Map(), needed);
  assert.ok(state.parts.has('api/zam-svc') && !state.parts.has('api/auth-svc'));
  const lay = layout(ix, state, pathElements(ix, steps));
  const at = (id) => resolve(ix, lay, id);
  assert.equal(at(create.a), 'api/zam-ctl#OrderHandler');
  assert.equal(at(create.b), 'api/zam-svc#OrderService');
  const comps = layout(ix, openState(ix, 'components', new Map(), containersOf(ix, steps)), pathElements(ix, steps));
  assert.equal(resolve(ix, comps, create.b), 'api/zam-svc');
  // the code sits inside its component, the component inside its container, nothing overlaps
  assertTidy(lay, tops, 'on the code level');
  for (const e of [...code, ...cols]) {
    const b = lay.boxes.get(e.id);
    if (!b) continue;
    const p = lay.boxes.get(e.parent);
    assert.ok(b.x >= p.x && b.y >= p.y && b.x + b.w <= p.x + p.w && b.y + b.h <= p.y + p.h, e.id);
  }
  // without a scenario every component with code and every table with columns is open; a table shows its columns
  // in one column, in the order the model gives them
  const whole = layout(ix, openState(ix, 'code'));
  assertTidy(whole, tops, 'on the whole code level');
  const orders = [...whole.boxes.values()].filter((b) => b.id.startsWith('db/orders#'));
  assert.equal(orders.length, 6);
  assert.equal(new Set(orders.map((b) => b.x)).size, 1);
  assert.deepEqual(orders.map((b) => b.id.split('#')[1]), ['id', 'user_id', 'status', 'total', 'address', 'version']);
  // without a scenario the lines stay between containers on the code level too
  for (const l of levelLinks(ix, shop.scenarios, (id) => resolve(ix, whole, id))) {
    for (const end of [l.a, l.b]) assert.ok(!isCode(ix.elements.get(end).kind) && ix.elements.get(end).kind !== 'comp', end);
  }
  // a component without code stays closed on the code level; by hand a component closes there, above it nothing opens
  assert.ok(!openState(ix, 'code').parts.has('api/auth-svc'));
  assert.ok(openState(ix, 'code', new Map([['api/repo', false]])).parts.has('api/repo') === false);
  assert.ok(!openState(ix, 'components', new Map([['api/repo', true]])).parts.has('api/repo'));
});

test('above the code level nothing opens a component or table to its code, by hand neither', () => {
  const manual = new Map([['api/repo', true], ['db/orders', true], ['api', true]]);
  for (const level of ['containers', 'components']) {
    const state = openState(ix, level, manual);
    assert.equal(state.parts.size, 0, level);
    assert.ok(state.containers.has('api'));
    const lay = layout(ix, state);
    assert.ok(![...lay.boxes.keys()].some((id) => isCode(ix.elements.get(id)?.kind)), level + ': no code boxes');
  }
  assert.ok(openState(ix, 'code', manual).parts.has('api/repo'));
});
