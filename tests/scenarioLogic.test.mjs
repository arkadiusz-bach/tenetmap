// The view Logic of the scenario map: the activity of a scenario in the code (src/scenarioLogic.mjs).
import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { c4Index, readState, variantSteps } from '../src/scenarioMap.mjs';
import { hasLogic, logicLayout, logicMarks, logicProblems, stepAt, tagSpot } from '../src/scenarioLogic.mjs';
import { overlayTasks } from '../src/logicDiff.mjs';

const units = JSON.parse(fs.readFileSync(new URL('../internal/store/pattern/units-sklep-testowy.json', import.meta.url)));
const ix = c4Index(units);
const withLogic = units.scenarios.filter(hasLogic);
const scenario = (id) => units.scenarios.find((s) => s.id === id);

test('the shop describes the logic of three scenarios, every lane, step and branch known', () => {
  assert.deepEqual(withLogic.map((s) => s.id).sort(), ['edycja', 'platnosc', 'zamowienie']);
  for (const sc of withLogic) assert.deepEqual(logicProblems(ix, sc), [], sc.id);
  assert.equal(hasLogic(scenario('koszyk')), false);
});

test('a wrong lane, step or branch is named', () => {
  const sc = { steps: [{ a: 'x', b: 'y', l: 'a' }], logic: { lanes: [{ id: 'a', el: 'nowhere' }],
    nodes: [{ t: 'act', in: 'b', l: 'x', s: [4] }, { t: 'if', c: 'q', br: [{ g: 'no', v: 'Nope', do: [] }] }] } };
  assert.deepEqual(logicProblems(ix, sc), ['lane a: no element nowhere', 'node x: no lane b', 'node x: no step 4',
    'branch no: no error branch Nope']);
});

const box = (n) => (n.bar ? { x0: n.bar[0], x1: n.bar[1], y0: n.y, y1: n.y + n.h } : { x0: n.x - n.w / 2, x1: n.x + n.w / 2, y0: n.y, y1: n.y + n.h });
const hits = (b, [p, q]) => {
  const x0 = Math.min(p[0], q[0]);
  const x1 = Math.max(p[0], q[0]);
  const y0 = Math.min(p[1], q[1]);
  const y1 = Math.max(p[1], q[1]);
  return x0 < b.x1 - 1 && x1 > b.x0 + 1 && y0 < b.y1 - 1 && y1 > b.y0 + 1;
};

test('the layout goes from top to bottom, a row for each node, no line over a node, lanes side by side', () => {
  for (const sc of withLogic) {
    const lay = logicLayout(ix, sc.logic);
    const real = lay.nodes.filter((n) => n.kind !== 'frame');
    const ys = lay.nodes.filter((n) => n.kind !== 'start').map((n) => n.y);
    assert.deepEqual(ys, [...ys].sort((a, b) => a - b), sc.id + ': rows in the order of the code');
    for (let i = 1; i < lay.lanes.length; i++) assert.equal(lay.lanes[i].x, lay.lanes[i - 1].x + lay.lanes[i - 1].w);
    for (const n of real) {
      if (n.kind === 'start') continue;
      const lane = lay.lanes[n.lane];
      assert.ok(n.x - n.w / 2 >= lane.x && n.x + n.w / 2 <= lane.x + lane.w, sc.id + ': ' + n.id + ' in its lane');
    }
    for (const e of lay.edges) {
      for (let i = 1; i < e.pts.length; i++) {
        const seg = [e.pts[i - 1], e.pts[i]];
        assert.ok(seg[0][0] === seg[1][0] || seg[0][1] === seg[1][1], sc.id + ': square lines');
        for (const n of real) {
          if (n.id === e.from || n.id === e.to) continue;
          assert.ok(!hits(box(n), seg), sc.id + ': line ' + e.from + '→' + e.to + ' over ' + n.id + ' (' + (n.src.l || n.src.c || n.kind) + ')');
        }
      }
    }
  }
});

test('every node is reached from the start; the frames hold their nodes', () => {
  for (const sc of withLogic) {
    const lay = logicLayout(ix, sc.logic);
    const seen = new Set(['n0']);
    const todo = ['n0'];
    while (todo.length) {
      const id = todo.pop();
      for (const e of lay.edges) if (e.from === id && !seen.has(e.to)) { seen.add(e.to); todo.push(e.to); }
    }
    for (const n of lay.nodes) if (n.kind !== 'frame') assert.ok(seen.has(n.id), sc.id + ': ' + n.id + ' reached');
    for (const f of lay.frames) {
      for (const n of lay.nodes.filter((m) => m.row > f.from && m.row <= f.to && m.kind !== 'frame')) {
        const b = box(n);
        assert.ok(b.x0 >= f.x && b.x1 <= f.x + f.w && b.y0 >= f.y && b.y1 <= f.y + f.h, sc.id + ': ' + n.id + ' in frame ' + f.c);
      }
    }
  }
});

test('the order: a loop over the items with the out-of-stock branch inside, a transaction, a timeout of the gateway', () => {
  const lay = logicLayout(ix, scenario('zamowienie').logic);
  const loop = lay.frames.find((f) => f.kind === 'loop');
  const tx = lay.frames.find((f) => f.kind === 'tx');
  assert.ok(loop && tx);
  const stock = lay.nodes.find((n) => n.kind === 'if' && n.src.c === 'towar dostępny?');
  assert.ok(stock.row > loop.from && stock.row <= loop.to);
  const lanes = new Set(lay.nodes.filter((n) => n.row > tx.from && n.row <= tx.to).map((n) => lay.lanes[n.lane].n));
  assert.deepEqual([...lanes].sort(), ['OrderService', 'Repository']);
  // the code beside: a row for each node with a line, the file named where it changes
  assert.ok(lay.code.length >= 25);
  // the logic starts at the client and the page (TypeScript), then the API (Go)
  assert.equal(lay.code[0].file, 'web/src/pages/CheckoutPage.tsx');
  assert.ok(lay.code[0].fileHead);
  assert.ok(lay.code.some((c) => c.file === 'api/http/orders.go' && c.fileHead));
  assert.ok(lay.code.some((c) => c.file === 'api/store/repository.go' && c.fileHead));
});

test('the marks: the main path leads to the results, an error variant to its own end in red, the step lights its nodes', () => {
  const sc = scenario('zamowienie');
  const lay = logicLayout(ix, sc.logic);
  const name = (id) => { const n = lay.nodes.find((x) => x.id === id); return n.src.l || n.src.c || n.kind; };
  const main = logicMarks(lay, 'main', 5);
  const ends = lay.nodes.filter((n) => n.kind === 'end');
  assert.deepEqual(ends.filter((n) => main.path.has(n.id)).map((n) => n.src.l), ['Przekierowanie do bramki']);
  assert.equal(main.err.size, 0);
  assert.deepEqual([...main.on].map(name), ['Utwórz zamówienie']);
  const stock = logicMarks(lay, 'err:Brak towaru', 28);
  assert.deepEqual([...stock.err].map(name), ['return ErrOutOfStock', 'writeError → 409 out_of_stock', '„Produktu zabrakło, popraw koszyk”']);
  assert.ok([...stock.path].map(name).includes('towar dostępny?'));
  assert.ok(![...stock.path].map(name).includes('Przekierowanie do bramki'));
  assert.ok(stock.path.has(lay.frames.find((f) => f.kind === 'loop').head), 'the loop is on the path');
  // the repeated webhook ends well (200) but is its own branch, not the main path
  const pay = logicLayout(ix, scenario('platnosc').logic);
  const payMain = logicMarks(pay, 'main');
  assert.ok(!pay.nodes.filter((n) => n.src.l === '200 OK bez zmian').some((n) => payMain.path.has(n.id)));
  assert.ok(pay.nodes.filter((n) => n.src.l === 'e-mail wysłany').every((n) => payMain.path.has(n.id)));
});

test('a fork without a join leaves the e-mail in the background; the bar reaches over its lines', () => {
  const lay = logicLayout(ix, scenario('platnosc').logic);
  const fork = lay.nodes.find((n) => n.kind === 'fork');
  const outs = lay.edges.filter((e) => e.from === fork.id);
  assert.equal(outs.length, 2);
  for (const e of outs) assert.ok(e.pts[0][0] >= fork.bar[0] && e.pts[0][0] <= fork.bar[1]);
  assert.equal(lay.nodes.filter((n) => n.kind === 'join').length, 0);
});

test('a step a node names opens in its own variant; the address keeps the view Logic', () => {
  const sc = scenario('platnosc');
  assert.deepEqual(stepAt(sc, variantSteps, 'main', 4), { variant: 'main', n: 4 });
  const repeated = stepAt(sc, variantSteps, 'main', 16);
  assert.equal(repeated.variant, 'err:Powtórzony webhook');
  assert.equal(variantSteps(sc, repeated.variant)[repeated.n - 1].i, 16);
  assert.equal(readState('?scenario=platnosc&view=logic&level=code').view, 'logic');
});

// Two tasks laid over main (TEN-103: "Zapisz w logu" of SKL-2 vanished): a node one task adds right after the
// transaction is drawn there; when two tasks add there, the count goes beside the frame, as the transaction's head is
// drawn as its frame.
test('an addition after a transaction is drawn, and additions of two tasks there are tagged beside its frame', () => {
  const main = scenario('zamowienie').logic;
  const at = main.nodes.findIndex((n) => n.t === 'tx');
  assert.ok(at >= 0);
  const adding = (label) => {
    const out = structuredClone(main);
    out.nodes.splice(at + 1, 0, { t: 'act', in: main.nodes[at].in, l: label });
    return out;
  };
  const discount = structuredClone(main);
  discount.nodes.splice(1, 0, { t: 'act', in: main.nodes[1].in, l: 'Policz rabat' });
  const o = overlayTasks(main, [{ id: 'SKL-1', logic: discount }, { id: 'SKL-2', logic: adding('Zapisz w logu') }]);
  const lay = logicLayout(ix, o.logic);
  const log = lay.nodes.find((n) => n.src?.l === 'Zapisz w logu');
  assert.ok(log && log.w > 0, 'the log line of SKL-2 is drawn');
  assert.deepEqual(log.src._tasks.map((x) => x.task), ['SKL-2']);
  assert.ok(lay.nodes.find((n) => n.src?.l === 'Policz rabat'), 'the discount of SKL-1 is drawn');

  const two = overlayTasks(main, [{ id: 'SKL-1', logic: adding('Policz rabat') }, { id: 'SKL-2', logic: adding('Zapisz w logu') }]);
  const lay2 = logicLayout(ix, two.logic);
  const head = lay2.nodes.find((n) => n.src?._adds?.some((a) => a.task === 'SKL-2'));
  assert.equal(head?.kind, 'frame', 'both are counted on the transaction');
  assert.ok(head.src._addsConflict);
  const spot = tagSpot(lay2, head);
  const frame = lay2.frames.find((f) => f.head === head.id);
  assert.ok(spot, 'the tag of a frame has a place');
  assert.equal(spot.x, frame.x + frame.w + 6);
  assert.ok(spot.under >= frame.y + frame.h);
  assert.equal(tagSpot(lay2, null), null);
});
