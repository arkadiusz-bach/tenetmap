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
//
// Everything here is pure, so tests/scenarioMap.test.mjs checks it without a browser.

export const LEVELS = ['context', 'containers', 'components'];
export const VIEWS = ['map', 'sequence', 'both'];

// The sizes of the canvas, in its own units.
export const PART = { w: 176, h: 52, gap: 12 };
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
      elements.set(id, {
        id, n: p.n || p.id, kind: p.k === 'table' ? 'table' : 'comp', d: p.d || '', parent: s.id, service: s.id,
        file: p.file, api: p.api, sql: p.sql, test: p.test, children: [],
      });
      item.children.push(id);
    }
  }
  return { elements, systems, top };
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
export function containersOf(ix, steps) {
  const out = new Set();
  for (const s of steps) {
    for (const end of [s.a, s.b]) {
      const e = ix.elements.get(end);
      if (e && (e.kind === 'comp' || e.kind === 'table')) out.add(e.parent);
    }
  }
  return out;
}

// What is open on a level: whether each system shows its containers, and which containers show their parts.
// context: no system open; containers: systems open, containers closed; components: every container with parts, or
// only the ones a scenario needs (needed). manual (container -> true or false) opens or closes one by hand.
export function openState(ix, level, manual = new Map(), needed = null) {
  const systems = new Set(level === 'context' ? [] : ix.systems);
  const containers = new Set();
  if (level !== 'context') {
    for (const [id, e] of ix.elements) {
      if (e.kind !== 'cont' || !e.children.length) continue;
      const byLevel = level === 'components' && (!needed || needed.has(id));
      if (manual.has(id) ? manual.get(id) : byLevel) containers.add(id);
    }
  }
  return { systems, containers };
}

// The size of an open container: its parts in a grid of up to three columns.
export function openSize(item) {
  const n = item.children.length;
  const cols = n <= 2 ? Math.max(n, 1) : n <= 4 ? 2 : 3;
  const rows = Math.ceil(n / cols);
  return {
    cols,
    w: Math.max(item.w, PAD * 2 + cols * PART.w + (cols - 1) * PART.gap),
    h: HEAD + rows * (PART.h + PART.gap) - PART.gap + PAD,
  };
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

// The layout of a level: a box for every element shown (persons, external systems, systems, containers and the
// parts of open containers) with x, y, w, h, and the size of the whole. An open container grows in place and moves
// what lies to its right and below it; a closed system takes the place of its containers.
export function layout(ix, state) {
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
      const size = openSize(ix.elements.get(b.id));
      b.w = size.w;
      b.h = size.h;
      shift(inner, b, before);
    }
    const frame = bounds();
    if (state.systems.has(sys)) {
      // Open: what lies beside the system moves by as much as its open containers made it grow.
      shift(outside, frame, natural);
      frame.open = true;
      shown.push(frame);
      for (const b of inner) shown.push(b);
    } else {
      // Closed: one box at the top left of where its containers were; what lay beside them moves closer.
      const closed = { id: sys, x: natural.x, y: natural.y, w: SYSTEM_CLOSED.w, h: SYSTEM_CLOSED.h };
      shift(outside, closed, natural);
      shown.push(closed);
    }
  }
  for (const b of outside) shown.push(b);
  for (const b of shown) boxes.set(b.id, b);
  // The parts of open containers, in rows under the container's title.
  for (const id of state.containers) {
    const box = boxes.get(id);
    if (!box) continue;
    const e = ix.elements.get(id);
    const { cols } = openSize(e);
    e.children.forEach((child, at) => {
      const col = at % cols;
      const row = Math.floor(at / cols);
      boxes.set(child, {
        id: child, x: box.x + PAD + col * (PART.w + PART.gap), y: box.y + HEAD + row * (PART.h + PART.gap), w: PART.w, h: PART.h,
      });
    });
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

// The relations of a level as C4 draws them: between the elements of that level only. Two parts of one open container
// are joined part to part; a part and anything outside its container are joined at the container, so opening every
// container never draws a web of lines between parts.
export function levelLinks(ix, scenarios, at) {
  const lift = (id) => {
    const e = ix.elements.get(id);
    return e && (e.kind === 'comp' || e.kind === 'table') ? e.parent : id;
  };
  return collectLinks(scenarios, (s) => {
    const a = at(s.a);
    const b = at(s.b);
    if (!a || !b) return null;
    const ea = ix.elements.get(a);
    const eb = ix.elements.get(b);
    if (ea?.parent && ea.parent === eb?.parent && (ea.kind === 'comp' || ea.kind === 'table')) return [a, b];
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

// The state of the page in its address: scenario, variant, step, view and level.
export function readState(search) {
  const q = new URLSearchParams(search);
  const level = LEVELS.includes(q.get('level')) ? q.get('level') : null;
  const view = VIEWS.includes(q.get('view')) ? q.get('view') : 'map';
  const step = Number(q.get('step'));
  return {
    scenario: q.get('scenario') || '',
    variant: q.get('variant') || 'main',
    step: Number.isInteger(step) && step > 0 ? step : 1,
    view,
    level,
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
  return '?' + q.toString();
}
