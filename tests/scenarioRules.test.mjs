// The assumptions of the scenario map (the group "Mapa scenariuszy" in the project tenetmap, ids zs-*), each guarded
// by a test named after it. A change that breaks one of these breaks a decision the owner made: change the assumption
// first, through a draft the owner approves, then the test.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import {
  LEVELS, VIEWS, c4Index, layout, openState, levelLinks, resolve, routeLinks, crossingsOf, bridgePlan, mapArrows,
  variantSteps, containersOf, pathElements, readState, writeState, mainStepOf, pickerGroups, fitBadges, badgeRow,
  clickPick, panelBack, zoomAt, panBy, isCode, codeSteps,
} from '../src/scenarioMap.mjs';
import { hasLogic, logicLayout, logicMarks, pageMode } from '../src/scenarioLogic.mjs';

const shop = JSON.parse(readFileSync(new URL('../internal/store/pattern/units-sklep-testowy.json', import.meta.url), 'utf8'));
const page = readFileSync(new URL('../src/ScenarioMapPage.jsx', import.meta.url), 'utf8');
const css = readFileSync(new URL('../src/scenarioMap.css', import.meta.url), 'utf8');
const ix = c4Index(shop);
const scenario = (id) => shop.scenarios.find((s) => s.id === id);
const kindOf = (id) => ix.elements.get(id)?.kind;

test('zs-c4-poziomy: one C4 canvas with Context, Containers, Components and Code; a container opens in place, a component never', () => {
  assert.deepEqual(LEVELS, ['context', 'containers', 'components', 'code']);
  const manual = new Map([['api/repo', true], ['db/orders', true]]);
  for (const level of LEVELS) {
    const state = openState(ix, level, manual);
    assert.equal(state.parts.size, 0, level + ': no component or table opens');
    const lay = layout(ix, state);
    assert.ok(![...lay.boxes.keys()].some((id) => isCode(kindOf(id))), level + ': no element of the code on the map');
  }
  assert.equal(openState(ix, 'context').containers.size, 0);
  assert.ok(openState(ix, 'components').containers.has('api'));
});

test('zs-krawedzie: without a scenario only the general relations, a scenario and its variant bring the detailed lines', () => {
  for (const level of ['context', 'containers', 'components']) {
    const lay = layout(ix, openState(ix, level));
    for (const l of levelLinks(ix, shop.scenarios, (id) => resolve(ix, lay, id))) {
      for (const end of [l.a, l.b]) assert.ok(!['comp', 'table', 'code', 'col'].includes(kindOf(end)), level + ': ' + end);
    }
  }
  const steps = variantSteps(scenario('zamowienie'), 'main');
  const lay = layout(ix, openState(ix, 'components', new Map(), containersOf(ix, steps)), pathElements(ix, steps));
  const pairs = mapArrows(steps, (id) => resolve(ix, lay, id)).pairs;
  assert.ok(pairs.some((p) => kindOf(p.a) === 'comp' || kindOf(p.b) === 'comp'), 'a scenario draws part to part');
});

test('zs-uklad: the map lays itself out; the places in the model count only with layout manual', () => {
  const moved = JSON.parse(JSON.stringify(shop));
  for (const s of moved.services) { s.x = 9999 - s.x; s.y = 7777 - s.y; }
  const a = layout(ix, openState(ix, 'components'));
  const b = layout(c4Index(moved), openState(c4Index(moved), 'components'));
  assert.deepEqual([...b.boxes.values()].map((x) => [x.id, x.x, x.y]), [...a.boxes.values()].map((x) => [x.id, x.x, x.y]));
  assert.equal(ix.manual, false);
  assert.equal(c4Index({ ...shop, layout: 'manual' }).manual, true);
});

test('zs-przeciecia: few crossings, and a bridge on every one that is left', () => {
  // the numbers of the test shop when the assumption was written; more is a regression of the routing
  const most = { context: 1, containers: 2, components: 3 };
  for (const level of Object.keys(most)) {
    const lay = layout(ix, openState(ix, level));
    const links = levelLinks(ix, shop.scenarios, (id) => resolve(ix, lay, id));
    const routes = routeLinks(ix, lay, links.map((l) => ({ key: l.a + '>' + l.b, a: l.a, b: l.b })));
    const crossings = crossingsOf(routes);
    assert.ok(crossings.length <= most[level], level + ': ' + crossings.length + ' crossings');
    const hops = new Map();
    for (const [key, i, x] of crossings) hops.set(key, [...(hops.get(key) || []), [i, x]]);
    for (const [key, list] of hops) assert.equal(bridgePlan(routes.get(key), list).arcs.length, list.length, level + ': bridges of ' + key);
  }
  let total = 0;
  for (const sc of shop.scenarios) {
    const steps = variantSteps(sc, 'main');
    const lay = layout(ix, openState(ix, 'components', new Map(), containersOf(ix, steps)), pathElements(ix, steps));
    const pairs = mapArrows(steps, (id) => resolve(ix, lay, id)).pairs;
    total += crossingsOf(routeLinks(ix, lay, pairs.map((p) => ({ key: p.a + '>' + p.b, a: p.a, b: p.b })))).length;
  }
  assert.ok(total <= 12, 'crossings over the scenarios: ' + total);
});

test('zs-wybor-scenariusza: a scenario is chosen in its window, the variants under it; no arrows to the next scenario', () => {
  const groups = pickerGroups(shop.scenarios, '', new Set(['zamowienie']));
  const order = groups.flatMap((g) => g.items).find((i) => i.sc.id === 'zamowienie');
  assert.ok(order.open && order.variants.some((v) => v.kind === 'error'), 'the variants as a subtree of the open scenario');
  assert.ok(page.includes("t('Variants of the scenario')"), 'the variant list in the bar');
  assert.ok(!/(Previous|Next) scenario/.test(page), 'no arrows between scenarios');
});

test('zs-kroki: the button Steps opens the window of the steps (K); the arrows and ← → walk the steps only', () => {
  assert.ok(page.includes("t('All the steps') + ' (K)'"));
  assert.ok(page.includes("t('Previous step')") && page.includes("t('Next step')"));
  assert.ok(page.includes("ev.key === 'ArrowRight') go(stepNo + 1)"));
});

test('zs-numery: as many step numbers as fit, the rest in +n with their list in the right panel', () => {
  const steps = Array.from({ length: 9 }, (_, i) => ({ n: i + 2 }));
  const fit = fitBadges(200);
  const row = badgeRow(steps, 2, { max: fit });
  assert.equal(row.shown.length + row.pill.ns.length, 9);
  assert.equal(row.shown.length, fit - 1);
  assert.equal(row.pill.label, '+' + row.pill.ns.length);
  assert.ok(row.width <= 200, 'the marks fit the box');
  assert.ok(page.includes('<StepsPanel'), 'the list of a group in the panel');
});

test('zs-panel: a click shows it in the panel, a second click on the same hides the panel at once', () => {
  assert.equal(clickPick(false, 1), 'show');
  assert.equal(clickPick(true, 1), 'hide');
  assert.equal(clickPick(true, 2), 'none', 'the second click of a double-click is not a third');
  assert.ok(panelBack({ at: 1000, picked: 'x' }, 1300));
  assert.equal(panelBack({ at: 1000, picked: 'x' }, 2000), null);
  const hide = page.slice(page.indexOf('const hide = () => {'), page.indexOf('const selectElement'));
  assert.ok(hide.length > 0 && !hide.includes('setTimeout'), 'hiding waits for nothing');
  // The owner's decision of 2026-12-09, an exception from z-kamera: in the System the panel is a column beside the
  // canvas, not an overlay over it.
  const body = css.slice(css.indexOf('.scm-body {'), css.indexOf('}', css.indexOf('.scm-body {')));
  assert.match(body, /grid-template-columns: minmax\(0, 1fr\) 330px/, 'the panel is a column of 330 px beside the canvas');
  const panel = css.slice(css.indexOf('.scm-panel {'), css.indexOf('}', css.indexOf('.scm-panel {')));
  assert.ok(!panel.includes('position: absolute'), 'the panel does not lie over the canvas');
});

test('zs-widoki: only Map and Sequence; everything with frames only in the Sequence', () => {
  assert.deepEqual(VIEWS, ['map', 'sequence', 'logic']);
  assert.ok(!page.includes("id: 'both'"), 'no view with both');
  assert.equal(readState('?scenario=zamowienie&view=both').view, 'sequence');
  assert.ok(page.includes("{view === 'sequence' && <option value=\"all\">"), 'everything with frames only in the sequence');
  // the map goes back to the main path at the same step or the nearest before it
  const sc = scenario('zamowienie');
  const all = variantSteps(sc, 'all');
  const err = all.find((s) => s.err);
  assert.ok(mainStepOf(sc, err.i) >= 1);
});

test('zs-kod-logika: the code level is the Logic of a scenario that describes it, and only that', () => {
  const order = scenario('zamowienie');
  const cart = scenario('koszyk');
  assert.ok(hasLogic(order) && !hasLogic(cart));
  assert.deepEqual(pageMode(order, 'code', 'map'), { level: 'code', view: 'logic', codeOk: true });
  assert.deepEqual(pageMode(order, 'code', 'sequence'), { level: 'code', view: 'logic', codeOk: true });
  assert.deepEqual(pageMode(order, 'components', 'sequence'), { level: 'components', view: 'sequence', codeOk: true }, 'the view chosen last comes back');
  assert.deepEqual(pageMode(order, 'components', 'logic'), { level: 'components', view: 'map', codeOk: true });
  assert.deepEqual(pageMode(cart, 'code', 'map'), { level: 'components', view: 'map', codeOk: false });
  assert.deepEqual(pageMode(null, 'code', 'sequence'), { level: 'containers', view: 'map', codeOk: false });
  assert.ok(page.includes("t('Choose a scenario with described logic')") && page.includes("t('On the Code level there is only Logic')"));
});

test('zs-logika-diagram: an activity diagram with a lane for each class, top to bottom, beside the code line by line', () => {
  for (const sc of shop.scenarios.filter(hasLogic)) {
    const lay = logicLayout(ix, sc.logic);
    assert.ok(lay.lanes.every((l) => kindOf(l.el) === 'code' || ix.elements.has(l.el)), sc.id + ': lanes are elements');
    const rows = lay.nodes.filter((n) => n.kind !== 'start');
    for (let i = 1; i < rows.length; i++) assert.ok(rows[i].y > rows[i - 1].y, sc.id + ': each node a row of its own, downwards');
    for (const c of lay.code) {
      const n = lay.nodes.find((x) => x.id === c.node);
      assert.equal(c.y, n.y + n.h / 2, sc.id + ': the line of code stands beside its node');
    }
    const kinds = new Set(lay.nodes.map((n) => n.kind));
    assert.ok(kinds.has('if') && kinds.has('end') && kinds.has('call'), sc.id);
  }
  const lay = logicLayout(ix, scenario('zamowienie').logic);
  const marks = logicMarks(lay, 'err:Brak towaru');
  assert.ok(marks.err.size > 0 && [...marks.err].every((id) => marks.path.has(id)), 'an error variant draws its own branch');
  assert.deepEqual(lay.frames.map((f) => f.kind).sort(), ['loop', 'tx']);
});

test('zs-zoom: the wheel zooms round the pointer, a drag moves the map', () => {
  const v = { x: 100, y: 50, s: 1 };
  const z = zoomAt(v, 2, 300, 200);
  assert.equal(z.s, 2);
  assert.equal(z.x + 300 / z.s, v.x + 300 / v.s, 'the point under the pointer stays');
  assert.equal(z.y + 200 / z.s, v.y + 200 / v.s);
  assert.deepEqual(panBy(v, 40, -20), { x: 60, y: 70, s: 1 });
  assert.ok(page.includes("addEventListener('wheel'") && page.includes('useDrag(box'));
});

test('zs-stan-w-adresie: the scenario, variant, step, view, level and surroundings are in the address', () => {
  const state = { scenario: 'platnosc', variant: 'err:Zły podpis', step: 3, view: 'sequence', level: 'components', surroundings: true, el: '', src: '', tk: '', tv: '' };
  assert.deepEqual(readState(writeState('?project=sklep-testowy', state)), state);
  // the source of the view Logic too (TEN-72): a task's branch or a draft, never the app's own key task
  const branch = { ...state, view: 'logic', level: 'code', src: 'task:TEN-7' };
  assert.deepEqual(readState(writeState('?project=sklep-testowy', branch)), branch);
  assert.equal(new URLSearchParams(writeState('?project=sklep-testowy', branch)).get('task'), null);
  // the task whose draft the map and the sequence lay over the System (TEN-72), never the app's own key task either
  const chosen = { ...state, tk: 'SKL-3' };
  assert.deepEqual(readState(writeState('?project=sklep-testowy', chosen)), chosen);
  assert.equal(new URLSearchParams(writeState('?project=sklep-testowy', chosen)).get('task'), null);
  assert.equal(new URLSearchParams(writeState('?project=sklep-testowy', state)).get('project'), 'sklep-testowy');
  // the steps keep their place in the whole scenario, which the logic names
  const steps = codeSteps(ix, variantSteps(scenario('zamowienie'), 'err:Brak towaru'));
  assert.ok(steps.every((s) => Number.isInteger(s.i)));
});

test('zs-wzorzec: the test shop, the pattern agents get, keeps no places and describes every element', () => {
  assert.notEqual(shop.layout, 'manual');
  for (const s of shop.services) {
    for (const k of ['x', 'y', 'w', 'h']) assert.ok(!(k in s), s.id + ' keeps ' + k);
    assert.ok(s.d && ['person', 'ext', 'cont'].includes(s.c4), s.id);
    for (const p of s.parts || []) assert.ok(p.d, s.id + '/' + p.id);
  }
  for (const sc of shop.scenarios) assert.ok(sc.d && sc.steps.length > 0, sc.id);
  const go = readFileSync(new URL('../internal/store/unitstyle.go', import.meta.url), 'utf8');
  assert.ok(go.includes('func CheckUnitStyle'), 'the server checks the rules');
});
