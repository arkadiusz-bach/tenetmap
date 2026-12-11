// The logic of a scenario in the code: a UML activity diagram with swimlanes, drawn from top to bottom, beside the
// lines of the code it stands for. The scenario map shows it as the view Logic on the code level
// (src/ScenarioMapPage.jsx); this module is its pure part: the model, the layout, the lines and the marks.
//
// The model is optional, on a scenario: logic {lanes, nodes}.
//   lanes  [{id, el, n}]  the columns: el is an element of the map, usually a class or function of the code level
//                         ('api/zam-ctl#OrderHandler'), else a component, table or service; n names it when el does not.
//   nodes  the activity as a tree, in the order of the code; each node stands in a lane (in) and can give its line
//          (line, file when it is not the lane's file), the text of that line (code) and the steps of the scenario it
//          belongs to (s: their numbers in the whole scenario, 1-based).
//     {t: 'act', l}                 an action
//     {t: 'call', l, to}            a call of another method ('Repository.LoadCart')
//     {t: 'if', c, br: [{g, v, do}]}  a decision: c the question, each branch with its guard g and its nodes; the first
//                                   branch goes straight down. v names the error branch of the scenario (its err) a
//                                   branch belongs to.
//     {t: 'loop', c, do}            a loop over do (drawn as a frame: loop [c])
//     {t: 'tx', c, do}              a transaction or another region (a dashed frame)
//     {t: 'fork', c, br, join}      parallel work: the branches start at a bar; join: false leaves the others in the
//                                   background, the first one goes on
//     {t: 'end', l, k: 'ok'|'err', v}  the end of the activity: a result or an error

export const LOGIC_KINDS = ['act', 'call', 'if', 'loop', 'tx', 'fork', 'end'];

export const TRACK = 220; // the width of one column of a lane; a decision puts its other branches in more columns
export const NODE_W = 184;
const GAP = 28; // between the rows
const LANE_HEAD = 60;
export const CODE_W = 470; // the column with the code, left of the lanes
const CODE_GAP = 36;
const H = { start: 18, act: 36, call: 46, if: 48, merge: 20, fork: 6, join: 6, end: 34, frame: 20 };
const FRAME_PAD = 12;

export const hasLogic = (sc) => Boolean(sc?.logic && Array.isArray(sc.logic.nodes) && sc.logic.nodes.length);

// The level and view the page shows for what the address asks (assumption zs-kod-logika): the code level is the
// logic of a scenario that describes it, its only view is Logic; without such a scenario the code level is not there
// (codeOk false) and an address that asks for it opens the components (the containers without a scenario). The levels
// above the code show the view asked last, Map or Sequence; Logic asked there shows the map.
export function pageMode(scenario, level, view) {
  const codeOk = Boolean(scenario && hasLogic(scenario));
  const asked = level || (scenario ? 'components' : 'containers');
  const shown = asked === 'code' && !codeOk ? (scenario ? 'components' : 'containers') : asked;
  const mode = !scenario ? 'map' : shown === 'code' ? 'logic' : view === 'logic' || view === 'both' ? (view === 'both' ? 'sequence' : 'map') : view || 'map';
  return { level: shown, view: mode, codeOk };
}

const fileOf = (ix, el) => ix?.elements?.get(el)?.file || '';

// The diagram: lanes {id, el, n, x, w}, nodes {id, kind, lane, track, x, y, w, h, row, src, v, s, file},
// edges {from, to, g, pts, guard: [x, y]} and frames {kind, c, x, y, w, h}, the rows of the code
// {node, y, line, file, code, fileHead}, and the size of the whole.
export function logicLayout(ix, logic) {
  const lanes = (logic?.lanes || []).filter((l) => l && l.id).map((l) => ({
    id: l.id, el: l.el || '', n: l.n || ix?.elements?.get(l.el)?.n || l.el || l.id, ...(l._d ? { d: l._d } : {}),
  }));
  const laneAt = new Map(lanes.map((l, i) => [l.id, i]));
  const nodes = [];
  const edges = [];
  const frames = [];
  const reserved = []; // [lane, track]: the column of a branch with no nodes, which its line runs down
  let seq = 0;
  const add = (node) => {
    node.id = 'n' + (++seq);
    node.row = nodes.length;
    nodes.push(node);
    return node;
  };
  const link = (exits, to) => {
    for (const x of exits) edges.push({ from: x.id, to: to.id, g: x.g || '', via: x.via || null, side: x.side || null });
  };
  // The entries of a block: its first node, and in a diff the first node after an end that only one version has
  // at its start, which the same line reaches.
  const entries = (r) => (r.entry ? [r.entry, ...(r.also || [])] : []);
  const laneOf = (item, lane) => (laneAt.has(item.in) ? laneAt.get(item.in) : lane);
  const plain = (item, kind, lane, track, v, depth) => add({
    kind, lane, track, v: v || null, depth, src: item, s: (Array.isArray(item.s) ? item.s : []).map(Number).filter(Number.isFinite),
  });
  const widthFrom = (start, off) => {
    let max = off;
    for (let i = start; i < nodes.length; i++) max = Math.max(max, nodes[i].track);
    return max - off + 1;
  };

  // A list of nodes one after another from the track; what comes after an end is not reached. In the logic of a diff
  // (src/logicDiff.mjs, _d on the nodes) an end that only one version has does not end the other: after a removed
  // end the list goes on from what came before it, and after an added end so do the removed nodes of the old version;
  // such an end at the start of the list leaves the next node a second entry of the list.
  function block(list, track, lane, v, depth) {
    let entry = null;
    const also = [];
    let exits = null;
    let before = null; // what came before an end that only one version has
    let endMark = null;
    for (const item of list || []) {
      if (!item || !LOGIC_KINDS.includes(item.t)) continue;
      if (exits && !exits.length) {
        if (before && (endMark === 'removed' || item._d === 'removed')) exits = before;
        else break;
      }
      const prev = exits;
      const r = one(item, track, lane, v, depth);
      if (!r.entry) continue;
      if (exits) for (const to of entries(r)) link(exits, to);
      else if (entry) also.push(...entries(r));
      else {
        entry = r.entry;
        also.push(...(r.also || []));
      }
      exits = r.exits;
      lane = r.lane;
      if (item.t === 'end' && (item._d === 'added' || item._d === 'removed')) {
        if (prev === null) exits = null; // the end opens the list: the next node is an entry beside it
        else {
          before = prev;
          endMark = item._d;
        }
      }
    }
    return { entry, also, exits: exits || [], lane };
  }

  // Branches side by side from the track: the first one in it, each next one right of what the one before took.
  function branches(head, item, track, lane, v, depth, fromBar) {
    const exits = [];
    let off = track;
    (item.br || []).forEach((br, i) => {
      const bv = (br && br.v) || v;
      const start = nodes.length;
      const r = block(br?.do, off, lane, bv, depth);
      if (r.entry) {
        for (const to of entries(r)) edges.push({ from: head.id, to: to.id, g: br.g || '', side: fromBar ? 'bar' : i === 0 ? null : 'side', via: null });
        exits.push(...r.exits);
        off += widthFrom(start, off);
      } else {
        // A branch with no nodes is a line down its own column to where the branches meet.
        if (i > 0) reserved.push([lane, off]);
        exits.push({ id: head.id, g: br?.g || '', via: i > 0 ? [lane, off] : null, side: i > 0 ? 'side' : null, v: bv });
        off += 1;
      }
    });
    return exits;
  }

  function one(item, track, lane, v, depth) {
    const L = laneOf(item, lane);
    const vv = item.v || v;
    if (item.t === 'act' || item.t === 'call' || item.t === 'end') {
      const node = plain(item, item.t, L, track, vv, depth);
      return { entry: node, exits: item.t === 'end' ? [] : [{ id: node.id }], lane: L };
    }
    if (item.t === 'if') {
      const d = plain(item, 'if', L, track, vv, depth);
      let exits = branches(d, item, track, L, vv, depth, false);
      if (exits.length > 1) {
        const m = add({ kind: 'merge', lane: L, track, v: vv, depth, src: {}, s: [] });
        link(exits, m);
        exits = [{ id: m.id }];
      }
      return { entry: d, exits, lane: L };
    }
    if (item.t === 'loop' || item.t === 'tx') {
      const head = plain(item, 'frame', L, track, vv, depth);
      const r = block(item.do, track, L, vv, depth + 1);
      frames.push({ kind: item.t, c: item.c || '', head: head.id, from: head.row, to: nodes.length - 1, depth, v: vv });
      if (!r.entry) return { entry: null, exits: [], lane: L };
      return { entry: r.entry, also: r.also, exits: r.exits, lane: r.lane, head };
    }
    // fork
    const f = plain(item, 'fork', L, track, vv, depth);
    const exits = branches(f, item, track, L, vv, depth, true);
    if (item.join === false) {
      const firstOnly = edges.filter((e) => e.from === f.id).slice(0, 1).map((e) => e.to);
      // the first branch goes on; the others run in the background
      const own = firstOnly.length ? exits.filter((x) => reach(firstOnly[0], x.id)) : [];
      return { entry: f, exits: own, lane: L };
    }
    if (exits.length) {
      const j = add({ kind: 'join', lane: L, track, v: vv, depth, src: {}, s: [] });
      for (const x of exits) edges.push({ from: x.id, to: j.id, g: x.g || '', toBar: true, via: x.via || null, side: x.side || null });
      return { entry: f, exits: [{ id: j.id }], lane: L };
    }
    return { entry: f, exits: [], lane: L };
  }
  function reach(from, to) {
    const seen = new Set([from]);
    const todo = [from];
    while (todo.length) {
      const n = todo.pop();
      if (n === to) return true;
      for (const e of edges) if (e.from === n && !seen.has(e.to)) { seen.add(e.to); todo.push(e.to); }
    }
    return false;
  }

  const start = { kind: 'start', id: 'n0', row: -1, lane: 0, track: 0, v: null, depth: 0, src: {}, s: [] };
  const top = block(logic?.nodes || [], 0, 0, null, 0);
  if (top.entry) {
    start.lane = top.entry.lane;
    edges.unshift(...entries(top).map((to) => ({ from: 'n0', to: to.id, g: '' })));
  }
  const all = [start, ...nodes];

  // The columns: each lane as wide as the branches in it need.
  const tracks = lanes.map(() => 1);
  for (const n of all) if (lanes.length) tracks[n.lane] = Math.max(tracks[n.lane], n.track + 1);
  for (const [l, tr] of reserved) tracks[l] = Math.max(tracks[l], tr + 1);
  if (!lanes.length) lanes.push({ id: '', el: '', n: '' });
  let x = CODE_W + CODE_GAP;
  lanes.forEach((l, i) => {
    l.x = x;
    l.w = (tracks[i] || 1) * TRACK;
    x += l.w;
  });
  const colX = (lane, track) => lanes[lane].x + track * TRACK + TRACK / 2;

  // The rows: each node its own, in the order of the code, so that the code beside reads line by line.
  const endsAt = new Map(); // row → frames that end there
  for (const f of frames) endsAt.set(f.to, (endsAt.get(f.to) || 0) + 1);
  let y = LANE_HEAD + 24;
  start.x = colX(start.lane, 0);
  start.y = y;
  start.w = H.start;
  start.h = H.start;
  y += H.start + GAP;
  for (const n of nodes) {
    n.h = H[n.kind];
    n.w = n.kind === 'merge' ? H.merge : n.kind === 'frame' ? 0 : NODE_W;
    n.x = colX(n.lane, n.track);
    n.y = y;
    y += n.h + GAP + (endsAt.get(n.row) || 0) * FRAME_PAD;
  }
  const byId = new Map(all.map((n) => [n.id, n]));

  // The bars of the forks and joins reach over the lines they start or end.
  for (const n of nodes) {
    if (n.kind !== 'fork' && n.kind !== 'join') continue;
    const xs = [n.x];
    for (const e of edges) {
      if (n.kind === 'fork' && e.from === n.id) xs.push(byId.get(e.to).x);
      if (n.kind === 'join' && e.to === n.id) xs.push(e.via ? colX(...e.via) : byId.get(e.from).x);
    }
    n.bar = [Math.min(...xs) - 30, Math.max(...xs) + 30];
  }

  // The frames round their nodes, a level further out for each frame inside.
  for (const f of frames) {
    const inner = frames.filter((g) => g !== f && g.from >= f.from && g.to <= f.to);
    const pad = FRAME_PAD + 10 * (inner.length ? Math.max(...inner.map((g) => g.depth)) - f.depth : 0);
    const rows = nodes.filter((n) => n.row > f.from && n.row <= f.to && n.kind !== 'frame');
    const head = byId.get(f.head);
    const xs = rows.flatMap((n) => (n.bar ? n.bar : [n.x - n.w / 2, n.x + n.w / 2]));
    if (!xs.length) xs.push(head.x - NODE_W / 2, head.x + NODE_W / 2);
    const last = rows.length ? rows[rows.length - 1] : head;
    f.x = Math.min(...xs) - pad;
    f.w = Math.max(...xs) + pad - f.x;
    f.y = head.y - 4 - (pad - FRAME_PAD);
    f.h = last.y + last.h + pad - f.y;
  }

  // The lines: down from the node (a decision's other branches from its corner), across just above the target.
  for (const e of edges) {
    const a = byId.get(e.from);
    const b = byId.get(e.to);
    const via = e.via ? colX(...e.via) : null;
    const tx = e.toBar ? (via ?? a.x) : b.x;
    const ty = b.y;
    const ym = ty - GAP / 2;
    let pts;
    if (e.side === 'side') {
      const goal = via ?? tx;
      const sx = goal >= a.x ? a.x + a.w / 2 : a.x - a.w / 2;
      const sy = a.y + a.h / 2;
      pts = [[sx, sy], [goal, sy], [goal, ym], [tx, ym], [tx, ty]];
      e.guard = [goal >= a.x ? sx + 8 : sx - 8, sy - 6, goal >= a.x ? 'start' : 'end'];
    } else if (e.side === 'bar') {
      pts = [[tx, a.y + a.h], [tx, ty]];
      e.guard = [tx + 6, a.y + a.h + 14, 'start'];
    } else {
      const sx = via ?? a.x;
      const sy = a.y + a.h;
      pts = [[sx, sy], [sx, ym], [tx, ym], [tx, ty]];
      e.guard = [sx + 6, sy + 14, 'start'];
    }
    e.pts = tidy(pts);
  }

  // The code beside: a row for each node that names its line, with the file over the first line of each file.
  const code = [];
  let lastFile = null;
  for (const n of nodes) {
    const src = n.src || {};
    if (src.line == null && !src.code) continue;
    const file = src.file || fileOf(ix, lanes[n.lane]?.el);
    n.file = file;
    code.push({ node: n.id, y: n.y + n.h / 2, line: src.line ?? null, code: src.code || '', file, fileHead: file !== lastFile });
    lastFile = file;
  }

  const w = x;
  const h = y + 10;
  return { lanes, nodes: all, edges, frames, code, w, h, head: LANE_HEAD };
}

function tidy(pts) {
  const out = [];
  for (const p of pts) {
    const last = out[out.length - 1];
    if (last && last[0] === p[0] && last[1] === p[1]) continue;
    out.push(p);
  }
  // drop the middle of three points on one line
  for (let i = out.length - 2; i > 0; i--) {
    const [a, b, c] = [out[i - 1], out[i], out[i + 1]];
    if ((a[0] === b[0] && b[0] === c[0]) || (a[1] === b[1] && b[1] === c[1])) out.splice(i, 1);
  }
  return out;
}

// The marks of a variant and a step: the path (the nodes that lead to the variant's ends: the results for the main
// path, the ends of its own branch for an error branch; everything when it has none), the branch of the error variant
// (err) and the nodes of the current step (now: the step's number in the whole scenario).
/**
 * Where the tags of the tasks of a node go when several tasks are laid over main (TEN-103): {x, top, under}, beside
 * the node; for a loop or a transaction, whose head is drawn as its frame, beside the frame, and the nodes a task adds
 * after it under the frame's bottom, so that a task's addition after a frame is not left out. null for a node drawn
 * neither way.
 */
export function tagSpot(lay, n) {
  if (!n) return null;
  if (n.kind === 'frame') {
    const f = (lay?.frames || []).find((x) => x.head === n.id);
    return f ? { x: f.x + f.w + 6, top: f.y + 11, under: f.y + f.h + 2 } : null;
  }
  if (!(n.w > 0)) return null;
  return { x: n.x + n.w / 2 + 6, top: n.y + 11, under: n.y + n.h + 2 };
}

export function logicMarks(lay, variant = 'main', now = null) {
  const name = typeof variant === 'string' && variant.startsWith('err:') ? variant.slice(4) : null;
  const ends = lay.nodes.filter((n) => n.kind === 'end' && (name ? n.v === name : !n.v && n.src.k !== 'err'));
  const path = new Set();
  if (!ends.length) for (const n of lay.nodes) path.add(n.id);
  const into = new Map();
  for (const e of lay.edges) {
    if (!into.has(e.to)) into.set(e.to, []);
    into.get(e.to).push(e.from);
  }
  const todo = ends.map((n) => n.id);
  for (const id of todo) path.add(id);
  while (todo.length) {
    const id = todo.pop();
    for (const from of into.get(id) || []) if (!path.has(from)) { path.add(from); todo.push(from); }
  }
  // the frames on the path are the frames with a node on it
  for (const n of lay.nodes) if (n.kind === 'frame' && lay.nodes.some((m) => m.row > n.row && path.has(m.id) && inFrame(lay, n.id, m))) path.add(n.id);
  const err = new Set(name ? lay.nodes.filter((n) => n.v === name).map((n) => n.id) : []);
  const on = new Set(now == null ? [] : lay.nodes.filter((n) => n.s.includes(Number(now))).map((n) => n.id));
  return { path, err, on };
}

function inFrame(lay, head, node) {
  const f = lay.frames.find((x) => x.head === head);
  return Boolean(f && node.row > f.from && node.row <= f.to);
}

// Where a step of the whole scenario (its number i) stands for the page: in the variant shown when it has it, else in
// the error branch the step belongs to (its err), else on the main path. {variant, n} or null.
export function stepAt(scenario, variantSteps, variant, i) {
  const own = variantSteps(scenario, variant).find((s) => s.i === i);
  if (own) return { variant, n: own.n };
  const st = (scenario?.steps || [])[i - 1];
  if (!st) return null;
  const key = st.err ? 'err:' + st.err : 'main';
  const there = variantSteps(scenario, key).find((s) => s.i === i);
  return there ? { variant: key, n: there.n } : null;
}

// What the model's logic says wrongly: a lane with no element on the map, a node in no lane, a step that the
// scenario does not have, a branch of an error the scenario does not have. Texts for the tests and for agents.
export function logicProblems(ix, scenario) {
  const out = [];
  const logic = scenario?.logic;
  if (!logic) return out;
  const lanes = new Set();
  for (const l of logic.lanes || []) {
    lanes.add(l.id);
    if (l.el && !ix.elements.has(l.el)) out.push('lane ' + l.id + ': no element ' + l.el);
  }
  const errs = new Set((scenario.steps || []).map((s) => s.err).filter(Boolean));
  const count = (scenario.steps || []).length;
  const walk = (list) => {
    for (const n of list || []) {
      if (!n) continue;
      if (!LOGIC_KINDS.includes(n.t)) out.push('node of unknown kind ' + n.t);
      if (n.in && !lanes.has(n.in)) out.push('node ' + (n.l || n.c || n.t) + ': no lane ' + n.in);
      for (const s of n.s || []) if (!(s >= 1 && s <= count)) out.push('node ' + (n.l || n.c || n.t) + ': no step ' + s);
      if (n.v && !errs.has(n.v)) out.push('node ' + (n.l || n.c) + ': no error branch ' + n.v);
      walk(n.do);
      for (const br of n.br || []) {
        if (br?.v && !errs.has(br.v)) out.push('branch ' + (br.g || '') + ': no error branch ' + br.v);
        walk(br?.do);
      }
    }
  };
  walk(logic.nodes);
  return out;
}
