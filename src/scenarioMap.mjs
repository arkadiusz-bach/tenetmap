// The scenario map (src/ScenarioMapPage.jsx): one C4 canvas from the context to the components, with a scenario's
// steps numbered on it and the same steps as a sequence. It reads the model by services (GET /api/projects/{id}/units)
// with these fields beside the usual ones:
//
//   units.systems   [{id, n, d}]                      the system boundaries of C4
//   service.c4      person | ext | cont               a person, an external system or a container (default: k zewn is
//                                                     ext, anything else a container)
//   service.sys     the system a container belongs to
//   service.parts   [{id, n, k: comp|table, d, file, api, sql, test}]  its components and tables
//   scenario.steps  [{a, b, l, k: call|ret|async|self, d, http, sql, err, after, test}]  a and b are a service or
//                   service/part; err names the error branch a step belongs to, and the first step of a branch says
//                   after which step of the main path it leaves it (after, a number of a main step)
//   scenario.frames [{t: alt|opt|bg, c, a, b}]        frames over the numbers of the steps (1-based, inclusive)
//   scenario.g      the group the scenario picker lists it under
//   units.layout    auto (the default) | manual       auto places and sizes everything from the roles and the calls,
//                                                     so the services need no x, y, w or h; manual keeps them
//
// Everything here is pure, so tests/scenarioMap.test.mjs checks it without a browser.

export const LEVELS = ['context', 'containers', 'components', 'code'];
export const VIEWS = ['map', 'sequence', 'logic'];

// The sizes of the canvas, in its own units.
export const PART = { w: 176, h: 52, gap: 12 };
// The fourth level of C4, the code: a class, interface, function or entity inside a component, a column inside a table.
export const CODE = { w: 168, h: 46 };
export const COL = { w: 168, h: 22 };
const PART_HEAD = 40; // the name of an open component above its code
const PART_PAD = 10;
const isPart = (kind) => kind === 'comp' || kind === 'table';
export const isCode = (kind) => kind === 'code' || kind === 'col';
const HEAD = 58;
const PAD = 14;
const SYSTEM_PAD = 26;
const SYSTEM_HEAD = 30;
const SYSTEM_CLOSED = { w: 300, h: 124 };

// A part's address: service/part.
export const partId = (service, part) => service + '/' + part;

function kindOf(service) {
  if (service.c4 === 'person' || service.c4 === 'ext' || service.c4 === 'cont') return service.c4;
  return service.k === 'zewn' ? 'ext' : 'cont';
}

// Does the model hold anything the scenario map draws: a scenario with steps.
export function hasScenarioMap(units) {
  return (units?.scenarios || []).some((s) => Array.isArray(s.steps) && s.steps.length > 0);
}

// The elements of C4 by id: systems, persons, external systems, containers and their parts, with parent and kind.
export function c4Index(units = {}) {
  const elements = new Map();
  const systems = [];
  for (const s of units.systems || []) {
    if (!s?.id) continue;
    elements.set(s.id, { id: s.id, n: s.n || s.id, kind: 'system', d: s.d || '', parent: null, children: [] });
    systems.push(s.id);
  }
  const top = [];
  const codeLinks = []; // the relations between the code inside one component
  for (const s of units.services || []) {
    if (!s?.id) continue;
    const kind = kindOf(s);
    const sys = kind === 'cont' && s.sys && elements.get(s.sys)?.kind === 'system' ? s.sys : null;
    const item = {
      id: s.id, n: s.n || s.id, kind, tech: s.tech || '', d: s.d || '', store: s.k === 'baza', parent: sys,
      x: Number(s.x) || 0, y: Number(s.y) || 0, w: Number(s.w) || 260, h: Number(s.h) || 110, children: [],
      file: s.file, service: s.id,
    };
    elements.set(s.id, item);
    if (sys) elements.get(sys).children.push(s.id);
    else top.push(s.id);
    for (const p of s.parts || []) {
      if (!p?.id) continue;
      const id = partId(s.id, p.id);
      const part = {
        id, n: p.n || p.id, kind: p.k === 'table' ? 'table' : 'comp', d: p.d || '', parent: s.id, service: s.id,
        file: p.file, api: p.api, sql: p.sql, test: p.test, children: [],
      };
      elements.set(id, part);
      item.children.push(id);
      // The code inside a component (code: classes, interfaces, functions, entities, each with its methods m) and
      // the columns of a table (cols), the fourth level of C4; both are optional.
      for (const c of p.code || []) {
        if (!c?.id) continue;
        const cid = id + '#' + c.id;
        elements.set(cid, {
          id: cid, n: c.n || c.id, kind: 'code', ck: CODE_KINDS.includes(c.k) ? c.k : 'class', d: c.d || '', parent: id,
          service: s.id, file: c.file || p.file, line: c.line, sig: c.sig, m: (c.m || []).filter((x) => x?.n), children: [],
        });
        part.children.push(cid);
      }
      for (const c of p.cols || []) {
        if (!c?.n) continue;
        const cid = id + '#' + c.n;
        elements.set(cid, { id: cid, n: c.n, kind: 'col', t: c.t || '', pk: Boolean(c.pk), fk: c.fk || '', parent: id, service: s.id, children: [] });
        part.children.push(cid);
      }
      for (const l of p.links || []) {
        const a = id + '#' + l.a;
        const b = id + '#' + l.b;
        if (elements.has(a) && elements.has(b) && a !== b) codeLinks.push({ a, b, k: CODE_LINKS.includes(l.k) ? l.k : 'uses' });
      }
    }
  }
  // The calls of the scenarios between elements (not the answers), which the automatic layout follows.
  const calls = [];
  const ix = { elements };
  for (const sc of units.scenarios || []) {
    for (const st of sc?.steps || []) {
      if (!st || st.k === 'ret' || !st.a || !st.b) continue;
      const a = codeEnd(ix, st.a, st.af);
      const b = codeEnd(ix, st.b, st.bf);
      if (a !== b && elements.has(a) && elements.has(b)) calls.push([a, b]);
    }
  }
  for (const l of codeLinks) calls.push([l.a, l.b]);
  return { elements, systems, top, calls, codeLinks, manual: units.layout === 'manual' };
}

export const CODE_KINDS = ['class', 'iface', 'func', 'entity'];
export const CODE_LINKS = ['calls', 'implements', 'uses'];

// The element a step's end stands at on the code level: af / bf name the code in the component a / b
// ('OrderService.Create': the class OrderService, its method Create); without it, or when the component describes no
// such code, the component itself.
export function codeEnd(ix, id, f) {
  if (!f || !id) return id;
  const name = String(f).split('.')[0];
  const full = id + '#' + name;
  return ix.elements.has(full) ? full : id;
}

// The steps with their ends at the code they name (codeEnd); a step keeps its component in a0 / b0.
export function codeSteps(ix, steps) {
  return steps.map((s) => {
    const a = codeEnd(ix, s.a, s.af);
    const b = codeEnd(ix, s.b, s.bf);
    return a === s.a && b === s.b ? s : { ...s, a, b, a0: s.a, b0: s.b };
  });
}

// The C4 element above an element, ending with the element itself.
export function pathOf(ix, id) {
  const out = [];
  for (let e = ix.elements.get(id); e; e = e.parent ? ix.elements.get(e.parent) : null) out.unshift(e.id);
  return out;
}

// The variants of a scenario: the main path, one per error branch, and everything with the frames.
export function variantsOf(scenario) {
  const branches = [];
  for (const s of scenario?.steps || []) if (s.err && !branches.includes(s.err)) branches.push(s.err);
  return [
    { key: 'main', kind: 'main' },
    ...branches.map((name) => ({ key: 'err:' + name, kind: 'error', name })),
    { key: 'all', kind: 'all' },
  ];
}

// The step of the main path where a step of everything (its number n) stands: the same step when the main path has it,
// else the nearest one before it. Everything shows the frames, which only the sequence draws, so the map alone goes
// back to the main path at this step.
export function mainStepOf(scenario, n) {
  const main = variantSteps(scenario, 'main');
  let at = 1;
  for (const s of main) if (s.i <= n) at = s.n;
  return at;
}

// The variants of a scenario for the picker: each with the number of its steps and, for an error branch, the step
// of the main path it leaves after.
export function variantInfo(scenario) {
  return variantsOf(scenario).map((v) => {
    const first = v.kind === 'error' ? (scenario?.steps || []).find((st) => st.err === v.name && st.after != null) : null;
    const after = first ? Number(first.after) : NaN;
    return { ...v, count: variantSteps(scenario, v.key).length, after: Number.isFinite(after) ? after : null };
  });
}

// The rows of the scenario picker by group: each scenario that matches the query (its name, description, group or
// the name of one of its variants), with the variants it shows under it: all of them when it is open (open: a set
// of scenario ids), those a query found by their own name otherwise. label(variant) names a variant.
export function pickerGroups(scenarios, query = '', open = new Set(), label = (v) => v.name || v.key) {
  const words = String(query).toLowerCase().split(/\s+/).filter(Boolean);
  const groups = new Map();
  for (const sc of scenarios || []) {
    const text = ((sc.n || '') + ' ' + (sc.d || '') + ' ' + (sc.g || '')).toLowerCase();
    const variants = variantInfo(sc);
    const own = words.every((w) => text.includes(w));
    const found = words.length
      ? variants.filter((v) => words.every((w) => text.includes(w) || String(label(v)).toLowerCase().includes(w))
        && words.some((w) => String(label(v)).toLowerCase().includes(w)))
      : [];
    if (!own && !found.length) continue;
    const expanded = open.has(sc.id);
    const g = sc.g || '';
    if (!groups.has(g)) groups.set(g, []);
    groups.get(g).push({ sc, variants: expanded ? variants : found, open: expanded || found.length > 0, all: variants.length });
  }
  return [...groups].map(([group, items]) => ({ group, items }));
}

// The steps of a variant, numbered as it shows them (n), each with its place in the whole scenario (i, 1-based).
// The main path is the steps without err; a branch is the main path up to the step it leaves after, then its own
// steps; all is every step in the order of the scenario.
export function variantSteps(scenario, key = 'main') {
  const all = (scenario?.steps || []).map((s, at) => ({ ...s, i: at + 1 }));
  let chosen;
  if (key === 'all') chosen = all;
  else if (key.startsWith('err:')) {
    const name = key.slice(4);
    const own = all.filter((s) => s.err === name);
    if (!own.length) return variantSteps(scenario, 'main');
    const main = all.filter((s) => !s.err);
    const after = Number(own.find((s) => s.after != null)?.after);
    const kept = Number.isFinite(after) && after >= 0 ? main.slice(0, after) : main.filter((s) => s.i < own[0].i);
    chosen = [...kept, ...own];
  } else chosen = all.filter((s) => !s.err);
  return chosen.map((s, at) => ({ ...s, n: at + 1 }));
}

// The frames of a variant: only everything shows them, each over the numbers of the steps that variant gives.
export function variantFrames(scenario, key, steps) {
  if (key !== 'all') return [];
  const at = new Map(steps.map((s) => [s.i, s.n]));
  return (scenario?.frames || [])
    .filter((f) => at.has(Number(f.a)) && at.has(Number(f.b)))
    .map((f) => ({ t: f.t, c: f.c || '', a: at.get(Number(f.a)), b: at.get(Number(f.b)) }));
}

// The containers a scenario needs open to show its parts: those of the parts its steps name.
// On the code level also the components and tables whose code they name.
export function containersOf(ix, steps) {
  const out = new Set();
  for (const s of steps) {
    for (const end of [s.a, s.b]) {
      const e = ix.elements.get(end);
      if (e && isPart(e.kind)) out.add(e.parent);
      if (e && isCode(e.kind)) {
        out.add(e.parent);
        out.add(ix.elements.get(e.parent).parent);
      }
    }
  }
  return out;
}

// What is open on a level: whether each system shows its containers, and which containers show their parts.
// context: no system open; containers: systems open, containers closed; components: every container with parts, or
// only the ones a scenario needs (needed). manual (container -> true or false) opens or closes one by hand.
// code: also every component and table with code inside open, or the ones a scenario needs; manual opens or closes
// a component the same way.
export function openState(ix, level, manual = new Map(), needed = null) {
  const systems = new Set(level === 'context' ? [] : ix.systems);
  const containers = new Set();
  const parts = new Set();
  if (level !== 'context') {
    for (const [id, e] of ix.elements) {
      if (!e.children.length) continue;
      if (e.kind === 'cont') {
        const byLevel = (level === 'components' || level === 'code') && (!needed || needed.has(id));
        if (manual.has(id) ? manual.get(id) : byLevel) containers.add(id);
      }
      // A component or table does not open on the map: the code inside it is the view Logic's (parts stays empty).
    }
  }
  return { systems, containers, parts };
}

// How the map is laid out (units.layout): auto, the default, places and sizes every element from its role in C4 and
// the calls of the scenarios, so a model needs no x, y, w or h; manual keeps the x, y, w and h stored on the services.
export const LAYOUTS = ['auto', 'manual'];

const BOX = { w: 200, h: 110 }; // the size of every closed box in the automatic layout
const GAP_X = 88; // between the columns of the map: room for the turns and the labels of the relations
const GAP_Y = 48;
const PART_GAP_X = 44;
const PART_GAP_Y = 24;
const PART_ROWS = 4; // a column of parts longer than this splits in two

// The layers of a directed graph by the longest path: nodes in a stable order, edges [a, b]. A cycle is broken at
// the edge a depth-first walk finds going back. first: nodes held in layer 0, nothing enters them; last: nodes held
// after every other layer, nothing leaves them; min: the layer of a node nothing reaches.
function layers(nodes, edges, { first = new Set(), last = new Set(), min = 0 } = {}) {
  const known = new Set(nodes);
  const out = new Map(nodes.map((n) => [n, []]));
  for (const [a, b] of edges) {
    if (!known.has(a) || !known.has(b) || a === b || first.has(b) || last.has(a)) continue;
    if (!out.get(a).includes(b)) out.get(a).push(b);
  }
  const seen = new Map(); // 1 on the walk, 2 done
  const kept = new Map(nodes.map((n) => [n, []]));
  const visit = (n) => {
    seen.set(n, 1);
    for (const m of out.get(n)) {
      if (seen.get(m) === 1) continue; // back: breaks a cycle
      kept.get(n).push(m);
      if (!seen.has(m)) visit(m);
    }
    seen.set(n, 2);
  };
  for (const n of [...nodes.filter((x) => first.has(x)), ...nodes.filter((x) => !first.has(x))]) if (!seen.has(n)) visit(n);
  const into = new Map(nodes.map((n) => [n, 0]));
  for (const n of nodes) for (const m of kept.get(n)) into.set(m, into.get(m) + 1);
  const rank = new Map(nodes.map((n) => [n, first.has(n) ? 0 : min]));
  const queue = nodes.filter((n) => !into.get(n));
  while (queue.length) {
    const n = queue.shift();
    for (const m of kept.get(n)) {
      rank.set(m, Math.max(rank.get(m), rank.get(n) + 1));
      into.set(m, into.get(m) - 1);
      if (!into.get(m)) queue.push(m);
    }
  }
  const inner = nodes.filter((n) => !last.has(n)).map((n) => rank.get(n));
  const end = Math.max(min, ...inner) + 1;
  for (const n of nodes) if (last.has(n)) rank.set(n, end);
  return rank;
}

// The order inside columns that crosses the fewest edges: barycentre sweeps left to right and back, keeping the best
// order found. columns: arrays of nodes in their first order; group(node): nodes of a lower group stay above.
function orderColumns(columns, edges, group = () => 0) {
  const col = new Map();
  columns.forEach((c, i) => c.forEach((n) => col.set(n, i)));
  const across = edges.filter(([a, b]) => col.has(a) && col.has(b) && col.get(a) !== col.get(b))
    .map(([a, b]) => (col.get(a) < col.get(b) ? [a, b] : [b, a]));
  const adj = new Map([...col.keys()].map((n) => [n, []]));
  for (const [a, b] of across) {
    adj.get(a).push(b);
    adj.get(b).push(a);
  }
  const posOf = (cols) => {
    const p = new Map();
    cols.forEach((c) => c.forEach((n, i) => p.set(n, i - (c.length - 1) / 2)));
    return p;
  };
  // Crossings of two edges: where their spans of columns overlap, their order changes from one end to the other.
  const crossings = (cols) => {
    const p = posOf(cols);
    const at = ([a, b], c) => p.get(a) + ((p.get(b) - p.get(a)) * (c - col.get(a))) / (col.get(b) - col.get(a));
    let count = 0;
    for (let i = 0; i < across.length; i++) {
      for (let j = i + 1; j < across.length; j++) {
        const e = across[i];
        const f = across[j];
        const lo = Math.max(col.get(e[0]), col.get(f[0]));
        const hi = Math.min(col.get(e[1]), col.get(f[1]));
        if (lo >= hi) continue;
        if ((at(e, lo) - at(f, lo)) * (at(e, hi) - at(f, hi)) < 0) count++;
      }
    }
    return count;
  };
  let cur = columns.map((c) => [...c]);
  let best = cur.map((c) => [...c]);
  let fewest = crossings(cur);
  for (let sweep = 0; sweep < 8 && fewest > 0; sweep++) {
    const down = sweep % 2 === 0;
    const order = cur.map((_, i) => (down ? i : cur.length - 1 - i));
    for (const c of order) {
      const pos = posOf(cur);
      const bary = new Map();
      for (const n of cur[c]) {
        const side = adj.get(n).filter((m) => (down ? col.get(m) < c : col.get(m) > c));
        const by = side.length ? side : adj.get(n);
        bary.set(n, by.length ? by.reduce((s, m) => s + pos.get(m), 0) / by.length : pos.get(n));
      }
      cur[c] = [...cur[c]].sort((a, b) => group(a) - group(b) || bary.get(a) - bary.get(b));
    }
    const count = crossings(cur);
    if (count < fewest) {
      fewest = count;
      best = cur.map((c) => [...c]);
    }
  }
  return best;
}

// The calls between the top elements (persons, external systems, containers): a part's call is its container's.
function topCalls(ix) {
  const lift = (id) => {
    let e = ix.elements.get(id);
    while (e && (isPart(e.kind) || isCode(e.kind))) e = ix.elements.get(e.parent);
    return e ? e.id : id;
  };
  return ix.calls.map(([a, b]) => [lift(a), lift(b)]).filter(([a, b]) => a !== b);
}

// The columns of the top elements whatever is open: persons first, external systems last, containers between them by
// the longest chain of calls that reaches them (data stores in one column), ordered to cross the fewest calls. Opening a container or a system
// changes sizes only, never this order, so the map keeps its shape.
const plans = new WeakMap();
function plan(ix) {
  if (plans.has(ix)) return plans.get(ix);
  const nodes = [];
  for (const [id, e] of ix.elements) if (e.kind === 'person' || e.kind === 'ext' || e.kind === 'cont') nodes.push(id);
  const kind = (id) => ix.elements.get(id).kind;
  const persons = new Set(nodes.filter((n) => kind(n) === 'person'));
  const ext = new Set(nodes.filter((n) => kind(n) === 'ext'));
  const calls = topCalls(ix);
  const rank = layers(nodes, calls, { first: persons, last: ext, min: persons.size ? 1 : 0 });
  // Data stores share one column: a store fed by another (a database and its outbox queue) stands beside it.
  const store = (id) => ix.elements.get(id).store;
  for (let again = true; again;) {
    again = false;
    for (const [a, b] of calls) {
      if (!store(a) || !store(b) || rank.get(a) === rank.get(b)) continue;
      const low = Math.min(rank.get(a), rank.get(b));
      rank.set(a, low);
      rank.set(b, low);
      again = true;
    }
  }
  const byRank = [];
  for (const n of nodes) (byRank[rank.get(n)] ||= []).push(n);
  const systemOf = (id) => {
    const at = ix.systems.indexOf(ix.elements.get(id).parent);
    return at < 0 ? ix.systems.length : at;
  };
  const columns = orderColumns(byRank.filter(Boolean), calls, systemOf);
  const key = new Map();
  columns.forEach((c) => c.forEach((n, i) => key.set(n, i)));
  const out = { rank, key };
  plans.set(ix, out);
  return out;
}

// The parts of an open container, in columns by the calls between them (the caller left of what it calls), a
// container whose parts do not call each other in a grid of up to three columns. Gives the container's open size and
// each part's place from its top left.
const insides = new WeakMap();
export function innerOf(ix, id, open = NONE) {
  if (!insides.has(ix)) insides.set(ix, new Map());
  const memo = insides.get(ix);
  const e = ix.elements.get(id);
  const kids = e.children;
  const key = id + '|' + kids.filter((k) => open.has(k)).join(',');
  if (memo.has(key)) return memo.get(key);
  const part = isPart(e.kind);
  const table = e.kind === 'table';
  const unit = table ? COL : part ? CODE : PART;
  const size = (k) => (open.has(k) && ix.elements.get(k).children.length ? innerOf(ix, k, open) : unit);
  const [head, pad, gx, gy] = part ? [PART_HEAD, PART_PAD, 24, table ? 4 : 14] : [HEAD, PAD, PART_GAP_X, PART_GAP_Y];
  const own = new Set(kids);
  const edges = ix.calls.filter(([a, b]) => own.has(a) && own.has(b) && a !== b);
  let columns;
  if (table) columns = [kids];
  else if (!edges.length) {
    const cols = kids.length <= 2 ? Math.max(kids.length, 1) : kids.length <= 4 ? 2 : 3;
    const rows = Math.ceil(kids.length / cols);
    columns = Array.from({ length: cols }, (_, c) => kids.slice(c * rows, c * rows + rows)).filter((c) => c.length);
  } else {
    const linked = new Set(edges.flat());
    const rank = layers(kids, edges);
    const end = Math.max(0, ...[...linked].map((k) => rank.get(k)));
    // A part no other part calls or is called by: a table with the data at the end, anything else at the start.
    for (const k of kids) if (!linked.has(k)) rank.set(k, ix.elements.get(k).kind === 'table' ? end : 0);
    const byRank = [];
    for (const k of kids) (byRank[rank.get(k)] ||= []).push(k);
    columns = [];
    for (const c of orderColumns(byRank.filter(Boolean), edges)) {
      const per = Math.ceil(c.length / Math.ceil(c.length / PART_ROWS));
      for (let i = 0; i < c.length; i += per) columns.push(c.slice(i, i + per));
    }
  }
  // Each column as wide as its widest box, centred on one line; an open component is as big as its code.
  const widths = columns.map((c) => Math.max(0, ...c.map((k) => size(k).w)));
  const heights = columns.map((c) => c.reduce((h, k) => h + size(k).h, 0) + Math.max(0, c.length - 1) * gy);
  const tall = Math.max(0, ...heights);
  const at = new Map();
  let x = pad;
  columns.forEach((c, ci) => {
    let y = head + Math.round((tall - heights[ci]) / 2);
    for (const k of c) {
      const z = size(k);
      at.set(k, { x: x + Math.round((widths[ci] - z.w) / 2), y, w: z.w, h: z.h });
      y += z.h + gy;
    }
    x += widths[ci] + gx;
  });
  const inner = pad * 2 + widths.reduce((w, c) => w + c, 0) + Math.max(0, columns.length - 1) * gx;
  const out = {
    w: Math.max(part ? PART.w + 24 : ix.manual ? e.w : BOX.w, inner),
    h: head + (kids.length ? tall : 0) + pad,
    at,
  };
  memo.set(key, out);
  return out;
}
const NONE = new Set();

// The layout of a level: a box for every element shown (persons, external systems, systems, containers and the
// parts of open containers) with x, y, w, h, and the size of the whole. only: the persons, external systems and
// containers to show (a scenario's path), the rest left out; a system shows when one of its containers does.
export function layout(ix, state, only = null) {
  const boxes = ix.manual ? manualLayout(ix, state) : autoLayout(ix, state, only);
  if (only) {
    for (const id of [...boxes.keys()]) {
      const e = ix.elements.get(id);
      const keep = e.kind === 'system' ? e.children.some((c) => only.has(c)) : only.has(id);
      if (!keep) boxes.delete(id);
    }
  }
  // The parts of open containers, where the container's inside puts them, and the code of open components.
  const parts = state.parts || NONE;
  for (const id of state.containers) {
    const box = boxes.get(id);
    if (!box) continue;
    box.open = true;
    for (const [child, p] of innerOf(ix, id, parts).at) boxes.set(child, { id: child, x: box.x + p.x, y: box.y + p.y, w: p.w, h: p.h });
  }
  for (const id of parts) {
    const box = boxes.get(id);
    if (!box || !ix.elements.get(id).children.length) continue;
    box.open = true;
    for (const [child, p] of innerOf(ix, id, parts).at) boxes.set(child, { id: child, x: box.x + p.x, y: box.y + p.y, w: p.w, h: p.h });
  }
  let minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
  for (const b of boxes.values()) {
    minX = Math.min(minX, b.x);
    minY = Math.min(minY, b.y);
    maxX = Math.max(maxX, b.x + b.w);
    maxY = Math.max(maxY, b.y + b.h);
  }
  if (!boxes.size) minX = minY = maxX = maxY = 0;
  return { boxes, x: minX, y: minY, w: maxX - minX, h: maxY - minY };
}

const sizeOf = (ix, state, id) => {
  const e = ix.elements.get(id);
  if (state.containers.has(id)) {
    const inner = innerOf(ix, id, state.parts || NONE);
    return { w: inner.w, h: inner.h };
  }
  return ix.manual ? { w: e.w, h: e.h } : { ...BOX };
};

// The automatic layout: columns from left to right (persons, then the containers by their calls, external systems at
// the right); a closed system is one box in the column of its first container. Each column is centred on one line.
function autoLayout(ix, state, only) {
  const { rank, key } = plan(ix);
  const items = [];
  for (const sys of ix.systems) {
    const inner = ix.elements.get(sys).children.filter((c) => !only || only.has(c));
    if (!inner.length || state.systems.has(sys)) continue;
    items.push({
      id: sys, sys: null, w: SYSTEM_CLOSED.w, h: SYSTEM_CLOSED.h,
      rank: Math.min(...inner.map((c) => rank.get(c))),
      key: inner.reduce((s, c) => s + key.get(c), 0) / inner.length,
    });
  }
  for (const [id, e] of ix.elements) {
    if (e.kind !== 'person' && e.kind !== 'ext' && e.kind !== 'cont') continue;
    if (e.parent && !state.systems.has(e.parent)) continue;
    if (only && !only.has(id)) continue;
    items.push({ id, sys: e.parent, rank: rank.get(id), key: key.get(id), ...sizeOf(ix, state, id) });
  }
  const ranks = [...new Set(items.map((i) => i.rank))].sort((a, b) => a - b);
  const columns = ranks.map((r) => items.filter((i) => i.rank === r).sort((a, b) => a.key - b.key || (a.id < b.id ? -1 : 1)));
  // Where each open system starts and ends, so its frame gets room on both sides.
  const span = new Map();
  columns.forEach((c, ci) => c.forEach((i) => {
    if (!i.sys) return;
    const s = span.get(i.sys) || [ci, ci];
    span.set(i.sys, [Math.min(s[0], ci), Math.max(s[1], ci)]);
  }));
  const starts = new Set([...span.values()].map((s) => s[0]));
  const ends = new Set([...span.values()].map((s) => s[1]));
  const boxes = new Map();
  let x = 0;
  columns.forEach((c, ci) => {
    if (starts.has(ci)) x += SYSTEM_PAD;
    const w = Math.max(...c.map((i) => i.w));
    const h = c.reduce((s, i) => s + i.h, 0) + (c.length - 1) * GAP_Y;
    let y = -h / 2;
    for (const i of c) {
      boxes.set(i.id, { id: i.id, x: Math.round(x + (w - i.w) / 2), y: Math.round(y), w: i.w, h: i.h });
      y += i.h + GAP_Y;
    }
    x += w;
    if (ends.has(ci)) x += SYSTEM_PAD;
    x += GAP_X;
  });
  // The frames of open systems around their containers, with room for the name above them.
  for (const sys of span.keys()) {
    const inner = ix.elements.get(sys).children.map((c) => boxes.get(c)).filter(Boolean);
    if (!inner.length) continue;
    const x0 = Math.min(...inner.map((b) => b.x)) - SYSTEM_PAD;
    const y0 = Math.min(...inner.map((b) => b.y)) - SYSTEM_PAD - SYSTEM_HEAD;
    const x1 = Math.max(...inner.map((b) => b.x + b.w)) + SYSTEM_PAD;
    const y1 = Math.max(...inner.map((b) => b.y + b.h)) + SYSTEM_PAD;
    boxes.set(sys, { id: sys, x: x0, y: y0, w: x1 - x0, h: y1 - y0, open: true });
  }
  return boxes;
}

// Moves the boxes to the right of a box sideways and the boxes under it down, by as much as it grew; a box
// shrinking pulls them back. A box both right of it and lower only moves sideways, so a shrinking box never pulls
// two of them onto each other.
function shift(boxes, grown, before) {
  const dx = grown.w - before.w;
  const dy = grown.h - before.h;
  for (const b of boxes) {
    if (b === grown) continue;
    if (b.x >= before.x + before.w - 1) b.x += dx;
    else if (b.y >= before.y + before.h - 1 && b.x < before.x + before.w) b.y += dy;
  }
}

// The layout by hand (units.layout = manual): the stored x and y. An open container grows in place and moves what
// lies to its right and below it; a closed system takes the place of its containers.
function manualLayout(ix, state) {
  const groups = new Map(); // a system -> the boxes of its containers
  const outside = [];
  for (const [id, e] of ix.elements) {
    if (e.kind !== 'person' && e.kind !== 'ext' && e.kind !== 'cont') continue;
    const box = { id, x: e.x, y: e.y, w: e.w, h: e.h };
    if (e.parent) {
      if (!groups.has(e.parent)) groups.set(e.parent, []);
      groups.get(e.parent).push(box);
    } else outside.push(box);
  }
  const boxes = new Map();
  const shown = [];
  for (const sys of ix.systems) {
    const inner = groups.get(sys) || [];
    if (!inner.length) continue;
    const bounds = () => {
      const x0 = Math.min(...inner.map((b) => b.x)) - SYSTEM_PAD;
      const y0 = Math.min(...inner.map((b) => b.y)) - SYSTEM_PAD - SYSTEM_HEAD;
      const x1 = Math.max(...inner.map((b) => b.x + b.w)) + SYSTEM_PAD;
      const y1 = Math.max(...inner.map((b) => b.y + b.h)) + SYSTEM_PAD;
      return { id: sys, x: x0, y: y0, w: x1 - x0, h: y1 - y0 };
    };
    const natural = bounds();
    const open = inner.filter((b) => state.containers.has(b.id)).sort((p, q) => p.x - q.x || p.y - q.y);
    for (const b of open) {
      const before = { ...b };
      Object.assign(b, sizeOf(ix, state, b.id));
      shift(inner, b, before);
    }
    const frame = bounds();
    if (state.systems.has(sys)) {
      shift(outside, frame, natural);
      frame.open = true;
      shown.push(frame);
      for (const b of inner) shown.push(b);
    } else {
      const closed = { id: sys, x: natural.x, y: natural.y, w: SYSTEM_CLOSED.w, h: SYSTEM_CLOSED.h };
      shift(outside, closed, natural);
      shown.push(closed);
    }
  }
  for (const b of outside) {
    if (state.containers.has(b.id)) Object.assign(b, sizeOf(ix, state, b.id));
    shown.push(b);
  }
  for (const b of shown) boxes.set(b.id, b);
  return boxes;
}

// ---- the lines between the boxes ----

const clamp = (v, lo, hi) => Math.min(Math.max(v, lo), hi);

// The sides a line between two boxes leaves and enters by: right and left when one lies beside the other, bottom and
// top when one lies under the other.
function sidesOf(A, B) {
  if (B.x >= A.x + A.w + 6) return ['r', 'l'];
  if (A.x >= B.x + B.w + 6) return ['l', 'r'];
  if (B.y >= A.y + A.h + 6) return ['b', 't'];
  if (A.y >= B.y + B.h + 6) return ['t', 'b'];
  return null;
}

const pointOn = (box, side, c) => (side === 'r' ? [box.x + box.w, c] : side === 'l' ? [box.x, c] : side === 'b' ? [c, box.y + box.h] : [c, box.y]);
const flip = (p) => [p[1], p[0]];
const flipBox = (b) => ({ x: b.y, y: b.x, w: b.h, h: b.w, strip: b.strip });

// Does an upright or level segment pass clear of every obstacle?
function clear(a, b, obstacles, m = 3) {
  const x0 = Math.min(a[0], b[0]);
  const x1 = Math.max(a[0], b[0]);
  const y0 = Math.min(a[1], b[1]);
  const y1 = Math.max(a[1], b[1]);
  return !obstacles.some((o) => x1 > o.x - m && x0 < o.x + o.w + m && y1 > o.y - m && y0 < o.y + o.h + m);
}

// The x between lo and hi where an upright line from y0 to y1 can run: the middles of the gaps between the obstacles
// that stand at that height (not the strips of names over frames), sorted by how near they are to near.
function channels(lo, hi, obstacles, near, y0, y1) {
  const spans = obstacles.filter((o) => !o.strip && o.x + o.w > lo && o.x < hi && o.y + o.h > y0 && o.y < y1).map((o) => [o.x, o.x + o.w]).sort((p, q) => p[0] - q[0]);
  const out = [];
  let from = lo;
  for (const [a, b] of spans) {
    if (a > from + 8) out.push((from + a) / 2);
    from = Math.max(from, b);
  }
  if (hi > from + 8) out.push((from + hi) / 2);
  out.push((lo + hi) / 2, lo, hi);
  return [...new Set(out.map((x) => Math.round(x)))].sort((p, q) => Math.abs(p - near) - Math.abs(q - near));
}

// A line from p on the right side of a box to q on the left side of another, left to right, in level and upright
// segments clear of the obstacles: straight, turning once in a free gap, or going round what stands between them.
// Of the ways that are clear it takes the one cost (the crossings with the lines drawn before, then the length and
// the turns) finds cheapest.
function routeRight(p, q, obstacles, ys, cost) {
  const ok = (pts) => pts.every((pt, i) => i === 0 || clear(pts[i - 1], pt, obstacles));
  const ways = [];
  if (Math.abs(p[1] - q[1]) < 3 && ok([p, [q[0], p[1]]])) return [p, [q[0], p[1]]];
  const lo = p[0] + 14;
  const hi = q[0] - 14;
  if (hi > lo) {
    const y0 = Math.min(p[1], q[1]);
    const y1 = Math.max(p[1], q[1]);
    for (const x of channels(lo, hi, obstacles, (p[0] + q[0]) / 2, y0, y1)) {
      const pts = [p, [x, p[1]], [x, q[1]], q];
      if (ok(pts)) ways.push(pts);
    }
    const best = (list) => {
      let pick = null;
      let low = Infinity;
      for (const pts of list) {
        const c = cost(pts);
        if (c < low) {
          low = c;
          pick = pts;
        }
      }
      return [pick, low];
    };
    const [first, firstCost] = best(ways);
    if (first && firstCost < 1000) return first;
    // Round what stands between them: out of the gap beside the first box, along a free level, into the gap beside
    // the second; also when every turn in one gap would cross another line.
    const nearA = channels(lo, hi, obstacles, lo, p[1] - 60, p[1] + 60).slice(0, 3);
    const nearB = channels(lo, hi, obstacles, hi, q[1] - 60, q[1] + 60).slice(0, 3);
    const levels = [...new Set(ys)].sort((a, b) => Math.abs(a - p[1]) + Math.abs(a - q[1]) - Math.abs(b - p[1]) - Math.abs(b - q[1])).slice(0, 16);
    // ... and always the way above everything and below everything
    levels.push(Math.min(...ys), Math.max(...ys));
    const round = [];
    for (const y of levels) {
      for (const xa of nearA) {
        for (const xb of nearB) {
          if (xb < xa) continue;
          const pts = [p, [xa, p[1]], [xa, y], [xb, y], [xb, q[1]], q];
          if (ok(pts)) round.push(pts);
        }
      }
    }
    const [other, otherCost] = best(round);
    if (first || other) return otherCost < firstCost ? other : first;
  }
  const x = (p[0] + q[0]) / 2;
  return [p, [x, p[1]], [x, q[1]], q];
}

// Where a level segment of one line meets an upright segment of another, inside both: [level line, its segment,
// x, y]. The map draws a small bridge there.
export function crossingsOf(routes) {
  const level = [];
  const upright = [];
  for (const [key, pts] of routes) {
    for (let i = 1; i < pts.length; i++) {
      const a = pts[i - 1];
      const b = pts[i];
      if (Math.abs(a[1] - b[1]) < 0.5 && Math.abs(a[0] - b[0]) >= 0.5) level.push({ key, i, y: a[1], x0: Math.min(a[0], b[0]), x1: Math.max(a[0], b[0]) });
      else if (Math.abs(a[0] - b[0]) < 0.5 && Math.abs(a[1] - b[1]) >= 0.5) upright.push({ key, x: a[0], y0: Math.min(a[1], b[1]), y1: Math.max(a[1], b[1]) });
    }
  }
  const out = [];
  for (const h of level) {
    for (const v of upright) {
      if (v.key === h.key) continue;
      if (v.x > h.x0 + 1 && v.x < h.x1 - 1 && h.y > v.y0 + 1 && h.y < v.y1 - 1) out.push([h.key, h.i, v.x, h.y]);
    }
  }
  return out;
}

// The segments of a line as crossCount reads them: level or upright, where (at), from lo to hi.
function segmentsOf(pts) {
  const out = [];
  for (let i = 1; i < pts.length; i++) {
    const a = pts[i - 1];
    const b = pts[i];
    const lev = Math.abs(a[1] - b[1]) < 0.5;
    out.push(lev ? { lev, at: a[1], lo: Math.min(a[0], b[0]), hi: Math.max(a[0], b[0]) }
      : { lev, at: a[0], lo: Math.min(a[1], b[1]), hi: Math.max(a[1], b[1]) });
  }
  return out;
}

// How many times a line crosses lines drawn before it.
function crossCount(pts, drawn) {
  let n = 0;
  for (let i = 1; i < pts.length; i++) {
    const a = pts[i - 1];
    const b = pts[i];
    const lev = Math.abs(a[1] - b[1]) < 0.5;
    for (const d of drawn) {
      if (lev === d.lev) continue;
      if (lev) {
        const x0 = Math.min(a[0], b[0]);
        const x1 = Math.max(a[0], b[0]);
        if (d.at > x0 + 1 && d.at < x1 - 1 && a[1] > d.lo + 1 && a[1] < d.hi - 1) n++;
      } else {
        const y0 = Math.min(a[1], b[1]);
        const y1 = Math.max(a[1], b[1]);
        if (d.at > y0 + 1 && d.at < y1 - 1 && a[0] > d.lo + 1 && a[0] < d.hi - 1) n++;
      }
    }
  }
  return n;
}

// Drops points that add nothing: repeated ones and the middle of three on one line.
function tidy(pts) {
  const out = [];
  for (const p of pts) {
    const last = out[out.length - 1];
    if (last && Math.abs(last[0] - p[0]) < 0.5 && Math.abs(last[1] - p[1]) < 0.5) continue;
    if (out.length >= 2) {
      const a = out[out.length - 2];
      if ((Math.abs(a[0] - last[0]) < 0.5 && Math.abs(last[0] - p[0]) < 0.5) || (Math.abs(a[1] - last[1]) < 0.5 && Math.abs(last[1] - p[1]) < 0.5)) {
        out[out.length - 1] = p;
        continue;
      }
    }
    out.push(p);
  }
  return out;
}

// The lines of the relations between shown boxes: pairs [{key, a, b}] give, by key, the points of a line from a to b
// in level and upright segments. Each line leaves and enters by the side that faces the other box, its ends spread
// along that side (as level as the boxes allow), it goes round the boxes between its ends, and lines that run along
// one gap are set apart.
export function routeLinks(ix, lay, pairs) {
  // Each line first takes the place on its box's side facing the other end; once the lines are routed, the places
  // are taken again in the order the lines go off (one that turns up leaves above one that turns down), and the
  // lines routed anew, when that crosses fewer of them.
  const first = routeOnce(ix, lay, pairs, null);
  const heads = new Map();
  for (const pr of pairs) {
    const pts = first.get(pr.key);
    if (!pts || pts.length < 3) continue;
    heads.set(pr.key + '|0', headOf(pts));
    heads.set(pr.key + '|1', headOf([...pts].reverse()));
  }
  if (!heads.size) return first;
  const second = routeOnce(ix, lay, pairs, heads);
  const bad = (routes) => overBoxes(ix, lay, pairs, routes) * 1000 + crossingsOf(routes).length;
  return bad(second) < bad(first) ? second : first;
}

// How many segments of the lines pass over a closed box that is not one of their ends or what holds them.
function overBoxes(ix, lay, pairs, routes) {
  let n = 0;
  for (const pr of pairs) {
    const pts = routes.get(pr.key);
    if (!pts) continue;
    const own = new Set([...pathOf(ix, pr.a), ...pathOf(ix, pr.b)]);
    for (let i = 1; i < pts.length; i++) {
      const [a, b] = [pts[i - 1], pts[i]];
      const x0 = Math.min(a[0], b[0]), x1 = Math.max(a[0], b[0]), y0 = Math.min(a[1], b[1]), y1 = Math.max(a[1], b[1]);
      for (const [id, box] of lay.boxes) {
        if (own.has(id) || box.open) continue;
        if (x1 > box.x && x0 < box.x + box.w && y1 > box.y && y0 < box.y + box.h) n++;
      }
    }
  }
  return n;
}

// Where a line goes from its end: across a side's length, the place of its first turn away from the side.
function headOf(pts) {
  const [x0, y0] = pts[0];
  const level = Math.abs(pts[1][1] - y0) < 0.5; // leaves a left or right side
  for (let i = 2; i < pts.length; i++) {
    const v = level ? pts[i][1] : pts[i][0];
    if (Math.abs(v - (level ? y0 : x0)) >= 0.5) return v;
  }
  return level ? y0 : x0;
}

function routeOnce(ix, lay, pairs, heads) {
  const ends = new Map(); // box and side -> the ends of lines there
  const meta = [];
  for (const pr of pairs) {
    const A = lay.boxes.get(pr.a);
    const B = lay.boxes.get(pr.b);
    if (!A || !B) continue;
    const sides = sidesOf(A, B);
    if (!sides) continue;
    const level = sides[0] === 'r' || sides[0] === 'l';
    const [a0, a1, b0, b1] = level ? [A.y, A.y + A.h, B.y, B.y + B.h] : [A.x, A.x + A.w, B.x, B.x + B.w];
    const lo = Math.max(a0, b0);
    const hi = Math.min(a1, b1);
    const both = lo + 12 < hi ? Math.round((lo + hi) / 2) : null;
    const m = { ...pr, A, B, sides, level, at: [] };
    meta.push(m);
    const add = (box, side, end, want, other) => {
      const k = box.id + ' ' + side;
      if (!ends.has(k)) ends.set(k, { box, side, list: [] });
      ends.get(k).list.push({ m, end, want, other });
    };
    add(A, sides[0], 0, heads?.get(pr.key + '|0') ?? both ?? (b0 + b1) / 2, (b0 + b1) / 2);
    add(B, sides[1], 1, heads?.get(pr.key + '|1') ?? both ?? (a0 + a1) / 2, (a0 + a1) / 2);
  }
  const SPACE = 14;
  for (const { box, side, list } of ends.values()) {
    const level = side === 'r' || side === 'l';
    const s0 = level ? box.y : box.x;
    const len = level ? box.h : box.w;
    const margin = Math.min(16, len / 4);
    const lo = s0 + margin;
    const hi = s0 + len - margin;
    list.sort((p, q) => p.want - q.want || p.other - q.other || (p.m.key < q.m.key ? -1 : 1));
    const pos = list.map((e) => clamp(e.want, lo, hi));
    for (let i = 1; i < pos.length; i++) pos[i] = Math.max(pos[i], pos[i - 1] + SPACE);
    if (pos.length && pos[pos.length - 1] > hi) {
      pos[pos.length - 1] = hi;
      for (let i = pos.length - 2; i >= 0; i--) pos[i] = Math.min(pos[i], pos[i + 1] - SPACE);
    }
    if (pos.length && pos[0] < lo) pos.forEach((_, i) => (pos[i] = lo + ((hi - lo) * (i + 0.5)) / pos.length));
    list.forEach((e, i) => (e.m.at[e.end] = pointOn(box, side, Math.round(pos[i]))));
  }
  // What a line goes round: every box but its ends, what holds them and the frames of open systems.
  const all = [...lay.boxes.values()];
  const routes = new Map();
  const drawn = []; // the segments drawn so far: level or upright, where (at) and from lo to hi
  // Short lines first, so the long ones find their way round them.
  const span = (m) => Math.abs(m.at[0][0] - m.at[1][0]) + Math.abs(m.at[0][1] - m.at[1][1]);
  meta.sort((u, w) => span(u) - span(w) || (u.key < w.key ? -1 : 1));
  for (const m of meta) {
    const skip = new Set([...pathOf(ix, m.a), ...pathOf(ix, m.b)]);
    let obstacles = all.filter((b) => !skip.has(b.id) && !(b.open && ix.elements.get(b.id)?.kind === 'system'));
    // The name of an open system and of an open container stays clear of lines.
    for (const b of all) {
      if (!b.open) continue;
      const sys = ix.elements.get(b.id)?.kind === 'system';
      if (sys) obstacles.push({ x: b.x, y: b.y, w: b.w, h: SYSTEM_HEAD + SYSTEM_PAD - 8, strip: true });
      // (inset from its sides, so a line may still leave the box by a side at the height of its name)
      else if (skip.has(b.id)) obstacles.push({ x: b.x + 4, y: b.y, w: b.w - 8, h: (isPart(ix.elements.get(b.id)?.kind) ? PART_HEAD : HEAD) - 10, strip: true });
    }
    let [p, q] = m.at;
    const back = m.sides[0] === 'l' || m.sides[0] === 't';
    if (back) [p, q] = [q, p];
    if (!m.level) {
      obstacles = obstacles.map(flipBox);
      p = flip(p);
      q = flip(q);
    }
    const ys = [];
    for (const o of obstacles) if (o.x + o.w > p[0] && o.x < q[0]) ys.push(o.y - 12, o.y + o.h + 12);
    const top = Math.min(p[1], q[1], ...obstacles.map((o) => o.y));
    const bottom = Math.max(p[1], q[1], ...obstacles.map((o) => o.y + o.h));
    ys.push(top - 24, bottom + 24);
    const real = (local) => (m.level ? local : local.map(flip));
    m.route = (others) => {
      const cost = (local) => {
        const pts = real(local);
        let len = 0;
        for (let i = 1; i < pts.length; i++) len += Math.abs(pts[i][0] - pts[i - 1][0]) + Math.abs(pts[i][1] - pts[i - 1][1]);
        return crossCount(pts, others) * 1000 + len + (pts.length - 2) * 30;
      };
      let pts = real(routeRight(p, q, obstacles, ys, cost));
      if (back) pts = pts.reverse();
      return tidy(pts);
    };
    const pts = m.route(drawn);
    routes.set(m.key, pts);
    m.segs = segmentsOf(pts);
    drawn.push(...m.segs);
  }
  // Once more, each line against all the others: a line drawn early did not see the ones after it.
  for (let pass = 0; pass < 2; pass++) {
    for (const m of meta) {
      if (!m.route) continue;
      const others = meta.filter((o) => o !== m && o.segs).flatMap((o) => o.segs);
      const before = crossCount(routes.get(m.key), others);
      if (!before) continue;
      const pts = m.route(others);
      if (crossCount(pts, others) < before) {
        routes.set(m.key, pts);
        m.segs = segmentsOf(pts);
      }
    }
  }
  spread(routes, all.filter((b) => !b.open));
  return routes;
}

// Sets apart the inner segments of lines that run along one line: each moves a few units across, in the order of
// where they start, so two lines in one gap stay two; never so far that one reaches a box.
function spread(routes, boxes) {
  const groups = new Map();
  for (const [key, pts] of routes) {
    for (let i = 1; i < pts.length - 2; i++) {
      const a = pts[i];
      const b = pts[i + 1];
      const upright = Math.abs(a[0] - b[0]) < 0.5;
      const k = (upright ? 'x' : 'y') + Math.round(upright ? a[0] : a[1]);
      if (!groups.has(k)) groups.set(k, []);
      const ax = upright ? 1 : 0;
      groups.get(k).push({ key, i, upright, at: upright ? a[0] : a[1], lo: Math.min(a[ax], b[ax]), hi: Math.max(a[ax], b[ax]), from: pts[i - 1][ax] });
    }
  }
  const STEP = 9;
  for (const list of groups.values()) {
    if (list.length < 2) continue;
    list.sort((p, q) => p.lo - q.lo || p.from - q.from || (p.key < q.key ? -1 : 1));
    // Runs of segments that overlap along the line.
    let run = [list[0]];
    let end = list[0].hi;
    const flush = () => {
      if (run.length > 1) {
        // The room on both sides of the run: to the nearest box beside it, less a margin.
        let room = STEP * run.length;
        for (const s of run) {
          for (const b of boxes) {
            const [b0, b1, c0, c1] = s.upright ? [b.y, b.y + b.h, b.x, b.x + b.w] : [b.x, b.x + b.w, b.y, b.y + b.h];
            if (b1 <= s.lo || b0 >= s.hi) continue;
            if (c1 <= s.at) room = Math.min(room, s.at - c1 - 5);
            else if (c0 >= s.at) room = Math.min(room, c0 - s.at - 5);
          }
        }
        const step = Math.max(0, Math.min(STEP, (2 * room) / (run.length - 1)));
        // The order across that crosses the fewest lines: every order of a short run, else the two by where the
        // lines come from.
        const apply = (order) => {
          const kept = new Map();
          order.forEach((s, j) => {
            const d = (j - (order.length - 1) / 2) * step;
            if (!kept.has(s.key)) kept.set(s.key, routes.get(s.key));
            const pts = [...routes.get(s.key)];
            const ax = s.upright ? 0 : 1;
            pts[s.i] = [...pts[s.i]];
            pts[s.i + 1] = [...pts[s.i + 1]];
            pts[s.i][ax] += d;
            pts[s.i + 1][ax] += d;
            routes.set(s.key, pts);
          });
          return () => { for (const [k, pts] of kept) routes.set(k, pts); };
        };
        const orders = run.length <= 4 ? permutations(run) : [run, [...run].reverse()];
        let best = orders[0];
        let fewest = Infinity;
        for (const order of orders) {
          const undo = apply(order);
          const n = crossingsOf(routes).length;
          undo();
          if (n < fewest) {
            fewest = n;
            best = order;
          }
        }
        apply(best);
      }
    };
    for (const s of list.slice(1)) {
      if (s.lo < end - 2) {
        run.push(s);
        end = Math.max(end, s.hi);
      } else {
        flush();
        run = [s];
        end = s.hi;
      }
    }
    flush();
  }
}

// Every order of a few things.
function permutations(list) {
  if (list.length <= 1) return [list];
  return list.flatMap((x, i) => permutations([...list.slice(0, i), ...list.slice(i + 1)]).map((rest) => [x, ...rest]));
}

// The bridges of a line: hops [segment, x] are where its level segments pass over other lines. Each hop gets a
// bridge; hops nearer each other than two bridges share one wider bridge, and a corner next to a bridge rounds less,
// down to a sharp corner, so the bridge always has room. arcs [{ i, x0, x1 }] run from x0 to x1 on segment i;
// radius[i] is the rounding of corner i.
export const BRIDGE = 5;
export function bridgePlan(pts, hops = [], r = 8) {
  const n = pts.length - 1;
  const radius = pts.map(() => 0);
  for (let i = 1; i < n; i++) {
    const l1 = Math.hypot(pts[i][0] - pts[i - 1][0], pts[i][1] - pts[i - 1][1]);
    const l2 = Math.hypot(pts[i + 1][0] - pts[i][0], pts[i + 1][1] - pts[i][1]);
    radius[i] = Math.min(r, l1 / 2, l2 / 2);
  }
  const arcs = [];
  for (let i = 1; i <= n; i++) {
    if (Math.abs(pts[i][1] - pts[i - 1][1]) >= 0.5) continue;
    const dir = pts[i][0] > pts[i - 1][0] ? 1 : -1;
    const xs = hops.filter((h) => h[0] === i).map((h) => h[1]).sort((u, w) => (u - w) * dir);
    if (!xs.length) continue;
    const groups = [[xs[0], xs[0]]];
    for (const x of xs.slice(1)) {
      const g = groups[groups.length - 1];
      if ((x - g[1]) * dir < BRIDGE * 2 + 2) g[1] = x;
      else groups.push([x, x]);
    }
    const start = pts[i - 1][0];
    const end = pts[i][0];
    if (i > 1) radius[i - 1] = Math.min(radius[i - 1], Math.max(0, (groups[0][0] - start) * dir - BRIDGE - 1));
    if (i < n) radius[i] = Math.min(radius[i], Math.max(0, (end - groups[groups.length - 1][1]) * dir - BRIDGE - 1));
    for (const [first, last] of groups) arcs.push({ i, dir, x0: first - dir * BRIDGE, x1: last + dir * BRIDGE });
  }
  // a bridge never reaches past the ends of its segment, nor into the rounding of its corners
  for (const arc of arcs) {
    const from = pts[arc.i - 1][0] + arc.dir * radius[arc.i - 1];
    const to = pts[arc.i][0] - arc.dir * radius[arc.i];
    arc.x0 = arc.dir > 0 ? Math.max(arc.x0, from) : Math.min(arc.x0, from);
    arc.x1 = arc.dir > 0 ? Math.min(arc.x1, to) : Math.max(arc.x1, to);
  }
  return { radius, arcs };
}

// An SVG path through the points, its corners rounded, with a bridge where a level segment passes over another
// line (bridgePlan).
export function svgPath(pts, r = 8, hops = []) {
  if (!pts.length) return '';
  const { radius, arcs } = bridgePlan(pts, hops, r);
  let d = 'M' + pts[0][0] + ' ' + pts[0][1];
  const bridges = (i) => {
    const y = pts[i][1];
    for (const arc of arcs.filter((a) => a.i === i)) {
      const rx = Math.abs(arc.x1 - arc.x0) / 2;
      d += 'L' + arc.x0 + ' ' + y + 'A' + rx + ' ' + Math.min(BRIDGE, Math.max(rx, 2)) + ' 0 0 ' + (arc.dir > 0 ? 1 : 0) + ' ' + arc.x1 + ' ' + y;
    }
  };
  for (let i = 1; i < pts.length - 1; i++) {
    const [px, py] = pts[i - 1];
    const [cx, cy] = pts[i];
    const [nx, ny] = pts[i + 1];
    const l1 = Math.hypot(cx - px, cy - py) || 1;
    const l2 = Math.hypot(nx - cx, ny - cy) || 1;
    const rr = radius[i];
    bridges(i);
    d += 'L' + (cx - ((cx - px) / l1) * rr) + ' ' + (cy - ((cy - py) / l1) * rr)
      + 'Q' + cx + ' ' + cy + ' ' + (cx + ((nx - cx) / l2) * rr) + ' ' + (cy + ((ny - cy) / l2) * rr);
  }
  const last = pts[pts.length - 1];
  if (pts.length > 1) bridges(pts.length - 1);
  return d + 'L' + last[0] + ' ' + last[1];
}

// Places a label for each line where it covers no box and no other label: beside the longest segments first, above
// or below a level one, beside an upright one; on: the label sits on the line (the numbers of the steps). sizes gives
// each key its {w, h}. A label with no free place is left out (its line keeps a title), one on the line is not.
export function placeLabels(ix, lay, routes, sizes, { on = false, taken = [] } = {}) {
  const blocks = [...taken];
  for (const b of lay.boxes.values()) {
    const e = ix.elements.get(b.id);
    if (!b.open) blocks.push(b);
    else if (e?.kind === 'system') blocks.push({ x: b.x, y: b.y, w: Math.min(b.w, 320), h: SYSTEM_HEAD });
    else blocks.push({ x: b.x, y: b.y, w: b.w, h: HEAD - 8 });
  }
  const free = (r) => !blocks.some((o) => r.x + r.w > o.x - 2 && r.x < o.x + o.w + 2 && r.y + r.h > o.y - 2 && r.y < o.y + o.h + 2);
  const out = new Map();
  for (const [key, pts] of [...routes].sort((p, q) => (p[0] < q[0] ? -1 : 1))) {
    const size = sizes.get(key);
    if (!size) continue;
    const segs = [];
    for (let i = 1; i < pts.length; i++) {
      const a = pts[i - 1];
      const b = pts[i];
      segs.push({ a, b, len: Math.hypot(b[0] - a[0], b[1] - a[1]), upright: Math.abs(a[0] - b[0]) < 0.5 });
    }
    segs.sort((p, q) => q.len - p.len);
    let found = null;
    const first = segs[0];
    for (const s of segs) {
      const room = s.upright ? size.h + 8 : on ? size.w + 8 : size.w + 12;
      if (s.len < room) continue;
      for (const t of [0.5, 0.3, 0.7]) {
        const x = s.a[0] + (s.b[0] - s.a[0]) * t;
        const y = s.a[1] + (s.b[1] - s.a[1]) * t;
        const tries = on
          ? [{ x: x - size.w / 2, y: y - size.h / 2 }]
          : s.upright
            ? [{ x: x + 5, y: y - size.h / 2 }, { x: x - 5 - size.w, y: y - size.h / 2 }]
            : [{ x: x - size.w / 2, y: y - size.h - 2 }, { x: x - size.w / 2, y: y + 2 }];
        found = tries.map((r) => ({ ...r, w: size.w, h: size.h })).find(free) || null;
        if (found) break;
      }
      if (found) break;
    }
    if (!found && on && first) {
      const x = (first.a[0] + first.b[0]) / 2;
      const y = (first.a[1] + first.b[1]) / 2;
      found = { x: x - size.w / 2, y: y - size.h / 2, w: size.w, h: size.h };
    }
    if (found) {
      blocks.push(found);
      out.set(key, found);
    }
  }
  return out;
}

// The element that stands for an address on a layout: the address itself when shown, else the nearest element above
// it that is (a part of a closed container is drawn as its container, a container of a closed system as the system).
export function resolve(ix, lay, id) {
  for (let e = ix.elements.get(id); e; e = e.parent ? ix.elements.get(e.parent) : null) {
    if (lay.boxes.has(e.id) && !(e.kind === 'system' && lay.boxes.get(e.id).open)) return e.id;
  }
  return null;
}

// The arrows of steps on the map: one per pair of shown elements, with the numbers of its steps in order; a step
// whose ends meet in one element is a mark on that element (self).
export function mapArrows(steps, at) {
  const pairs = new Map();
  const self = new Map();
  for (const s of steps) {
    const a = at(s.a);
    const b = at(s.b);
    if (!a || !b) continue;
    if (a === b) {
      if (!self.has(a)) self.set(a, []);
      self.get(a).push(s.n);
      continue;
    }
    const key = a < b ? a + '\u0000' + b : b + '\u0000' + a;
    if (!pairs.has(key)) pairs.set(key, { a: a < b ? a : b, b: a < b ? b : a, steps: [] });
    pairs.get(key).steps.push({ n: s.n, from: a, to: b, k: s.k || 'call' });
  }
  return { pairs: [...pairs.values()], self };
}

// The relations of the steps of every scenario as one line per pair of ends: pairOf(step) gives the two ends of a
// step on the map (or null to leave it out). A line knows its scenarios, what passes it (http, sql, async: a step
// with HTTP, with SQL, an asynchronous message) and its directions: forward when a call or message goes from a to b,
// backward from b to a (answers do not count).
function collectLinks(scenarios, pairOf) {
  const pairs = new Map();
  for (const sc of scenarios || []) {
    for (const s of sc.steps || []) {
      const ends = pairOf(s);
      if (!ends) continue;
      const [a, b] = ends;
      if (!a || !b || a === b) continue;
      const key = a < b ? a + '\u0000' + b : b + '\u0000' + a;
      if (!pairs.has(key)) {
        pairs.set(key, { a: a < b ? a : b, b: a < b ? b : a, scenarios: new Set(), http: false, sql: false, async: false, forward: false, backward: false });
      }
      const p = pairs.get(key);
      p.scenarios.add(sc.id);
      if (s.http) p.http = true;
      if (s.sql) p.sql = true;
      if (s.k === 'async') p.async = true;
      if (s.k !== 'ret') {
        if (a === p.a) p.forward = true;
        else p.backward = true;
      }
    }
  }
  return [...pairs.values()].map((p) => ({ ...p, scenarios: [...p.scenarios] }));
}

// Every relation between the shown elements, part to part where parts are shown.
export function staticLinks(scenarios, at) {
  return collectLinks(scenarios, (s) => [at(s.a), at(s.b)]);
}

// The relations of a level as C4 draws them: between persons, external systems, systems and containers only. A part
// of an open container is joined at its container, also to another part of it, so the map without a scenario never
// draws a web of lines between parts, however large it is; the lines part to part are a chosen scenario's.
export function levelLinks(ix, scenarios, at) {
  const lift = (id) => {
    let e = ix.elements.get(id);
    while (e && (isPart(e.kind) || isCode(e.kind))) e = ix.elements.get(e.parent);
    return e ? e.id : id;
  };
  return collectLinks(scenarios, (s) => {
    const a = at(s.a);
    const b = at(s.b);
    if (!a || !b) return null;
    return [lift(a), lift(b)];
  });
}

// The relations that touch an element or anything inside it.
export function focusLinks(ix, links, id) {
  if (!id) return [];
  return links.filter((l) => pathOf(ix, l.a).includes(id) || pathOf(ix, l.b).includes(id));
}

// What passes a relation, for its label: HTTP, SQL, async, or a plain call.
export function linkKinds(link) {
  const out = [];
  if (link.http) out.push('http');
  if (link.sql) out.push('sql');
  if (link.async) out.push('async');
  if (!out.length) out.push('call');
  return out;
}

// The scenarios for the picker: those whose name or description holds every word of the query, by their group (g)
// in the order the groups first come, a scenario without one under ''.
export function groupScenarios(scenarios, query = '') {
  const words = String(query).toLowerCase().split(/\s+/).filter(Boolean);
  const groups = new Map();
  for (const sc of scenarios || []) {
    const text = ((sc.n || '') + ' ' + (sc.d || '') + ' ' + (sc.g || '')).toLowerCase();
    if (!words.every((w) => text.includes(w))) continue;
    const g = sc.g || '';
    if (!groups.has(g)) groups.set(g, []);
    groups.get(g).push(sc);
  }
  return [...groups].map(([group, items]) => ({ group, items }));
}

// The lanes of a sequence: the shown elements its steps touch, persons first, then in the order of the first step
// that touches them.
export function lanesOf(ix, steps, at) {
  const seen = [];
  for (const s of steps) for (const end of [s.a, s.b]) {
    const id = at(end);
    if (id && !seen.includes(id)) seen.push(id);
  }
  const person = (id) => ix.elements.get(id)?.kind === 'person';
  return [...seen.filter(person), ...seen.filter((id) => !person(id))];
}

// The point where the line from the centre of a box towards (tx, ty) leaves the box.
export function edgePoint(box, tx, ty) {
  const cx = box.x + box.w / 2;
  const cy = box.y + box.h / 2;
  const dx = tx - cx;
  const dy = ty - cy;
  if (!dx && !dy) return [cx, cy];
  const sx = dx ? box.w / 2 / Math.abs(dx) : Infinity;
  const sy = dy ? box.h / 2 / Math.abs(dy) : Infinity;
  const s = Math.min(sx, sy);
  return [cx + dx * s, cy + dy * s];
}

// The frames as the sequence draws them: each over the rows of its steps, nested ones a step inward.
export function frameDepths(frames) {
  return frames.map((f, at) => ({
    ...f,
    depth: frames.filter((o, j) => j !== at && o.a <= f.a && o.b >= f.b && (o.a < f.a || o.b > f.b || j < at)).length,
  }));
}

// The elements a selection touches on the map: the ends of the steps of a variant, with everything above them.
export function touched(ix, steps, at) {
  const out = new Set();
  for (const s of steps) for (const end of [s.a, s.b]) {
    for (const id of pathOf(ix, end)) out.add(id);
    const shown = at(end);
    if (shown) out.add(shown);
  }
  return out;
}

// The scenarios whose steps touch an element or anything inside it.
export function scenariosAt(ix, scenarios, id) {
  return (scenarios || []).filter((sc) => (sc.steps || []).some((s) => pathOf(ix, s.a).includes(id) || pathOf(ix, s.b).includes(id)));
}

// The address of the model a task pins to for a C4 element (its service) or a scenario.
export function anchorOf(ix, id) {
  const e = ix.elements.get(id);
  if (!e || e.kind === 'system') return null;
  return 'unit:u-' + e.service;
}

// The tasks pinned to one of the addresses.
export function tasksAt(tasks, anchors) {
  const want = new Set(anchors.filter(Boolean));
  return (tasks || []).filter((task) => (task.anchors || []).some((a) => want.has(a)));
}

// The state of the page in its address: scenario, variant, step, view, level and surroundings (with a scenario,
// the elements off its path too), and el, an element the page opens with in its panel (an old address of the System
// view names one, src/systemSection.mjs); the page drops el from the address at its first change.
export function readState(search) {
  const q = new URLSearchParams(search);
  const level = LEVELS.includes(q.get('level')) ? q.get('level') : null;
  // An address from the time of the view with both (view=both) opens the sequence, which it showed with the frames.
  const asked = q.get('view') === 'both' ? 'sequence' : q.get('view');
  const view = VIEWS.includes(asked) ? asked : 'map';
  const step = Number(q.get('step'));
  return {
    scenario: q.get('scenario') || '',
    variant: q.get('variant') || 'main',
    step: Number.isInteger(step) && step > 0 ? step : 1,
    view,
    level,
    surroundings: q.get('surroundings') === '1',
    el: q.get('el') || '',
    // the source of the view Logic (src/logicDiff.mjs readSource): plan, tasks:<ids>, draft:<id>[@<version>]; '' main
    src: q.get('src') || '',
    // the task whose draft the map and the sequence lay over the System (TEN-72)
    tk: q.get('tk') || '',
    // of a single task with a plan and code in the view Code: plan, diff (the plan against its code); '' its code
    tv: ['plan', 'diff'].includes(q.get('tv')) ? q.get('tv') : '',
  };
}

// The address with the page's state written into it; the other keys stay.
export function writeState(search, state) {
  const q = new URLSearchParams(search);
  const put = (key, value, empty) => (value === empty || value === '' || value == null ? q.delete(key) : q.set(key, String(value)));
  put('scenario', state.scenario, '');
  put('variant', state.scenario ? state.variant : '', 'main');
  put('step', state.scenario ? state.step : '', 1);
  put('view', state.view, 'map');
  put('level', state.level, null);
  put('surroundings', state.scenario && state.surroundings ? 1 : '', '');
  put('src', state.scenario ? state.src : '', '');
  put('tk', state.tk, '');
  put('tv', state.scenario && state.src ? state.tv : '', '');
  q.delete('el');
  return '?' + q.toString();
}

// The persons, external systems and containers a scenario's steps pass: what the map keeps when it shows the path only.
export function pathElements(ix, steps) {
  const out = new Set();
  for (const s of steps) {
    for (const end of [s.a, s.b]) {
      for (const id of pathOf(ix, end)) {
        const k = ix.elements.get(id)?.kind;
        if (k === 'person' || k === 'ext' || k === 'cont') out.add(id);
      }
    }
  }
  return out;
}

// ---- moving round the map ----
// A view is the point of the map at the top left of the canvas (x, y) and the scale (s: screen pixels per unit).

export const SCALE = { min: 0.15, max: 3 };
const clampScale = (s) => Math.min(SCALE.max, Math.max(SCALE.min, s));

// The view that shows a rectangle of the map whole in a room of w × h pixels, centred, at a scale between floor and 1
// (a map too big for the room at floor is shown from its middle).
export function fitView(rect, room, floor = 0) {
  const fit = Math.min(room.w / rect.w, room.h / rect.h);
  const s = clampScale(Math.min(1, Math.max(floor, fit)));
  return { s, x: rect.x + rect.w / 2 - room.w / 2 / s, y: rect.y + rect.h / 2 - room.h / 2 / s };
}

// The view zoomed by factor round the point (px, py) of the canvas, which stays under the pointer.
export function zoomAt(view, factor, px, py) {
  const s = clampScale(view.s * factor);
  const wx = view.x + px / view.s;
  const wy = view.y + py / view.s;
  return { s, x: wx - px / s, y: wy - py / s };
}

// The view moved with the pointer by dx, dy screen pixels.
export const panBy = (view, dx, dy) => ({ ...view, x: view.x - dx / view.s, y: view.y - dy / view.s });

// The view with a rectangle of the map in sight: as it is when the rectangle is in it, else centred on it, but
// not past the edges of the whole map (bounds) where the map is larger than the canvas.
export function revealView(view, rect, room, margin = 30, bounds = null) {
  const w = room.w / view.s;
  const h = room.h / view.s;
  const m = margin / view.s;
  const inside = rect.x >= view.x + m && rect.y >= view.y + m && rect.x + rect.w <= view.x + w - m && rect.y + rect.h <= view.y + h - m;
  if (inside) return view;
  let x = rect.x + rect.w / 2 - w / 2;
  let y = rect.y + rect.h / 2 - h / 2;
  if (bounds && bounds.w > w) x = Math.min(Math.max(x, bounds.x), bounds.x + bounds.w - w);
  if (bounds && bounds.h > h) y = Math.min(Math.max(y, bounds.y), bounds.y + bounds.h - h);
  return { ...view, x, y };
}

// The factor of one turn of the wheel: a mouse's lines and pages count as pixels, a pinch on a touchpad (ctrl) is
// finer than the wheel.
export function wheelFactor(ev) {
  const unit = ev.deltaMode === 1 ? 16 : ev.deltaMode === 2 ? 400 : 1;
  const d = Math.max(-200, Math.min(200, ev.deltaY * unit));
  return Math.exp(-d * (ev.ctrlKey ? 0.01 : 0.0015));
}

// ---- choosing on the map ----

// A press that moves less than this many pixels is a click, not a drag.
export const DRAG_SLOP = 4;

// What a press on a canvas does, by the pointer's events alone: down starts a press (the main button, not on a
// control), move reports how far to move the map once the press has moved DRAG_SLOP pixels (null before that), up
// ends it and says whether the click that follows ends a drag and so must not choose what it lies on.
export function pressTracker(slop = DRAG_SLOP) {
  let start = null;
  let last = null;
  let moved = false;
  return {
    down(x, y, button = 0, onControl = false) {
      if (button !== 0 || onControl) return false;
      start = [x, y];
      last = start;
      moved = false;
      return true;
    },
    move(x, y) {
      if (!start) return null;
      if (!moved && Math.hypot(x - start[0], y - start[1]) < slop) return null;
      const first = !moved;
      moved = true;
      const d = { dx: x - last[0], dy: y - last[1], first };
      last = [x, y];
      return d;
    },
    up() {
      const dragged = moved;
      start = null;
      moved = false;
      return { dragged };
    },
    get pressed() { return start !== null; },
    get dragging() { return moved; },
  };
}

// A click on the map shows what it lies on in the panel; a click on what the panel shows already hides the panel,
// and the next one shows it again. shown says whether the panel shows that thing now (and is open). A double-click
// (its second click, detail 2) does what the first click did and no more. Showing and hiding are at once; a
// double-click that opens a container brings back a panel its first click hid: 'show', 'hide' or 'none'.
export function clickPick(shown, detail = 1) {
  if (detail > 1) return 'none';
  return shown ? 'hide' : 'show';
}

// What a double-click brings back: what the panel showed before its first click hid the panel, when that click was
// no longer ago than a double-click takes (else null).
export const DOUBLE_CLICK = 500;
export const panelBack = (was, now, wait = DOUBLE_CLICK) => (was && now - was.at <= wait ? was : null);

// The key of a relation on the map, kept apart from the elements' ids where both may be chosen.
export const linkPick = (a, b) => 'link:' + a + '>' + b;
export const pickedLink = (picked) => (typeof picked === 'string' && picked.startsWith('link:') ? picked.slice(5) : null);

// The steps that sit inside one box of the map, or between the same two boxes, as a group: the key is an element's
// id for the steps inside it, or 'a>b' for those between a and b (either way).
export const groupPick = (key) => 'steps:' + key;
export const pickedGroup = (picked) => (typeof picked === 'string' && picked.startsWith('steps:') ? picked.slice(6) : null);
export function groupSteps(ix, steps, at, key) {
  if (!key) return [];
  if (ix.elements.has(key)) return steps.filter((s) => at(s.a) === key && at(s.b) === key);
  const cut = key.indexOf('>');
  const a = key.slice(0, cut);
  const b = key.slice(cut + 1);
  return steps.filter((s) => {
    const x = at(s.a);
    const y = at(s.b);
    return (x === a && y === b) || (x === b && y === a);
  });
}

// The numbers of the steps as a group's mark: '5–13' when they follow each other, '5…13' when some are missing.
export function stepRange(ns) {
  const sorted = [...ns].sort((x, y) => x - y);
  if (!sorted.length) return '';
  if (sorted.length === 1) return String(sorted[0]);
  const first = sorted[0];
  const last = sorted[sorted.length - 1];
  return first + (last - first + 1 === sorted.length ? '–' : '…') + last;
}

// The marks of the steps on one arrow or inside one box: as many numbers as fit (max), the current one always among
// them, and one more mark of the same shape for the rest ('+9'), lit when it holds the current step (it never does
// while the current step is shown). width is the whole row in pixels.
export const BADGE_MAX = 5;
const BADGE_R = 10;
const BADGE_STEP = BADGE_R * 2 + 3;
export const pillWidth = (label) => Math.max(BADGE_R * 2, Math.round(String(label).length * 6.4 + 12));
// How many marks fit along the top of a box so wide: the numbers and the '+n' mark, from its corner to the box's
// right end, with room left for the button that opens it.
export const fitBadges = (width) => Math.max(2, Math.floor((width - 40 + 3) / BADGE_STEP));
export function badgeRow(steps, current, { max = BADGE_MAX } = {}) {
  const ns = steps.map((s) => s.n);
  let shown = ns;
  if (ns.length > max) {
    shown = ns.slice(0, max - 1);
    if (ns.includes(current) && !shown.includes(current)) shown = [...ns.slice(0, max - 2), current];
  }
  const rest = ns.filter((n) => !shown.includes(n));
  const pill = rest.length ? { label: '+' + rest.length, ns: rest, on: rest.includes(current) } : null;
  const width = shown.length * BADGE_STEP - (shown.length ? 3 : 0) + (pill ? (shown.length ? 3 : 0) + pillWidth(pill.label) : 0);
  return { shown, pill, width };
}

// How many marks a group of steps has room for: inside a box as many as fit along it, on an arrow BADGE_MAX.
export const badgeMax = (ix, lay, key) => (ix.elements.has(key) && lay.boxes.get(key) ? fitBadges(lay.boxes.get(key).w) : BADGE_MAX);

// The step a click on a scenario's arrow goes to: the first of its steps, or, when the current step is one of them,
// the next of them (round to the first again), so clicks walk every step that passes the arrow.
export function arrowStep(pair, current) {
  const ns = pair.steps.map((s) => s.n).sort((x, y) => x - y);
  if (!ns.length) return null;
  const i = ns.indexOf(current);
  return i < 0 ? ns[0] : ns[(i + 1) % ns.length];
}

// ---- the window with the steps ----

// The frames a step lies in (numbers of the variant).
export const framesOf = (frames, n) => frames.filter((f) => n >= f.a && n <= f.b);

// The steps whose number, label, ends, kind or frames hold every word of the query; name gives an element's name,
// words more words of a step (its kind in the reader's language).
export function filterSteps(steps, frames, query, name = (id) => id, words2 = () => '') {
  const words = String(query).toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return steps;
  return steps.filter((s) => {
    const text = [s.n, s.l, s.d, name(s.a), name(s.b), s.k || 'call', s.err || '', s.http || '', s.sql || '',
      words2(s), ...framesOf(frames, s.n).map((f) => f.t + ' ' + f.c)].join(' ').toLowerCase();
    return words.every((w) => text.includes(w));
  });
}
