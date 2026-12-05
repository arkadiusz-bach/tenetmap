// Experimental ways of drawing the map, to compare with the current one on the same project. Each changes
// one thing and keeps the groups, the diagrams opened in place and every arrow inside them:
//   ports  A: a collapsed group lists the elements inside it that arrows reach, one row each, and every
//             arrow ends at the row of its element, with its own caption and direction.
//   gates  B: the frame of an area is a wall. The arrows between two areas are one cable that leaves each
//             area through a gate, runs in the corridors between the areas and lists the arrows it holds.
//   flow   C: the areas and the elements inside them are laid out by the direction of their arrows.
//   mix    A + C: the layout of C with the rows of A on collapsed groups, its arrows drawn in the ways of
//          EDGE_CHOICES, each of which can be turned off, and a switch for groups that open one at a time
//          (openFocused), off at first.
import { opensInPlace } from './containers.mjs';
import { isAssumptionHub } from './assumptions.mjs';
import { PORT_PADDING, PORT_ROW_HEIGHT, portSpace } from './cardLayout.mjs';
import { buildGroupFrames } from './groupRegions.mjs';
import { pathTo } from './submaps.mjs';

export const MAP_VARIANTS = ['classic', 'ports', 'gates', 'flow', 'mix'];
// The arrows were first tried on a copy of A + C, which old links still name.
export const mapVariant = (value) => (value === 'edges' ? 'mix' : MAP_VARIANTS.includes(value) ? value : 'classic');

// The ways A + C draws its arrows, all on at first; with all of them off, it draws them as the other variants:
//   reroute  crossing another line, meeting it in a joint or running on it costs more, a line may run beside
//            another one instead, and every line is routed again once all of them are there
//   walls    the frame of an open group is a wall for the lines that have no end inside it
//   merge    lines that leave a row or a card on the same side run as one line until they part
//   jumps    where two lines cross, one jumps over the other (the level one, unless it has no room)
//   tones    a line has the colour of the area it starts in
//   hover    pointing at a line, a card or a row lights up its lines and dims the rest
export const EDGE_CHOICES = ['reroute', 'walls', 'merge', 'jumps', 'tones', 'hover'];
export function edgeChoices(value) {
  if (typeof value !== 'string') return new Set(EDGE_CHOICES);
  return new Set(value.split(',').filter((choice) => EDGE_CHOICES.includes(choice)));
}

// Focus: opening a group collapses the other groups of the map, so one area is open at a time. The groups it
// lies in stay open and the groups inside it keep their state. `closed` lists the collapsed groups before, the
// result lists them after `id` opens; `foldable` are the groups of the map that can collapse.
export function openFocused(nodes, foldable, closed, id) {
  const index = nodes instanceof Map ? nodes : new Map(nodes.map((node) => [node.id, node]));
  const around = new Set(pathTo(index, id).map((node) => node.id));
  const kept = closed.filter((group) => group !== id);
  const others = foldable.filter(
    (group) => !around.has(group) && !kept.includes(group) && !pathTo(index, group).some((node) => node.id === id),
  );
  return others.length ? [...kept, ...others] : kept;
}

const byStoredPlace = (a, b) => (a.y ?? 0) - (b.y ?? 0) || (a.x ?? 0) - (b.x ?? 0) || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0);

// The card an element is drawn as: itself, or the outermost collapsed group around it, as groupLayout
// draws it.
export function shownAs(nodes, collapsed) {
  const cache = new Map();
  return function card(id) {
    if (cache.has(id)) return cache.get(id);
    let result = id;
    const seen = new Set([id]);
    for (let n = nodes.get(nodes.get(id)?.parent); n && !seen.has(n.id); n = nodes.get(n.parent)) {
      seen.add(n.id);
      if (collapsed.has(n.id)) result = n.id;
    }
    cache.set(id, result);
    return result;
  };
}

// A. The rows of each collapsed group: the elements hidden in it that arrows join to something drawn
// outside it. A card lists at most PORT_LIMIT rows; the elements beyond share the last one.
export const PORT_LIMIT = 8;
export function portRows(nodes, edges, collapsed) {
  const card = shownAs(nodes, collapsed);
  const found = new Map();
  function add(group, id) {
    if (!found.has(group)) found.set(group, new Map());
    const list = found.get(group);
    if (!list.has(id)) list.set(id, { id, label: nodes.get(id)?.label ?? id, type: nodes.get(id)?.type });
  }
  for (const e of edges) {
    if (!nodes.has(e.source) || !nodes.has(e.target)) continue;
    const s = card(e.source),
      t = card(e.target);
    if (s === t) continue;
    if (s !== e.source) add(s, e.source);
    if (t !== e.target) add(t, e.target);
  }
  const rows = new Map();
  for (const [group, list] of found) {
    let items = [...list.values()].sort((a, b) => byStoredPlace(nodes.get(a.id), nodes.get(b.id)));
    if (items.length > PORT_LIMIT) {
      const rest = items.slice(PORT_LIMIT - 1);
      items = [...items.slice(0, PORT_LIMIT - 1), { id: 'more/' + group, more: rest.map((r) => r.id), label: '' }];
    }
    rows.set(group, items);
  }
  return { rows, card };
}

// Once the cards have their places, the rows of a card follow the height of what they lead to, so the
// arrows leave it without crossing one another.
export function orderPortRows({ rows, card }, edges, rectangles) {
  const heights = new Map();
  function note(group, id, rect) {
    if (!rect) return;
    const key = group + '\0' + id;
    if (!heights.has(key)) heights.set(key, []);
    heights.get(key).push(rect.y + rect.height / 2);
  }
  for (const e of edges) {
    const s = card(e.source),
      t = card(e.target);
    if (s === t) continue;
    if (s !== e.source) note(s, e.source, rectangles.get(t));
    if (t !== e.target) note(t, e.target, rectangles.get(s));
  }
  const height = (group, row) => {
    const list = row.more ? row.more.flatMap((id) => heights.get(group + '\0' + id) || []) : heights.get(group + '\0' + row.id) || [];
    return list.length ? list.reduce((a, b) => a + b, 0) / list.length : Infinity;
  };
  for (const [group, list] of rows) {
    const keyed = list.map((row, i) => ({ row, i, h: row.more ? Infinity : height(group, row) }));
    keyed.sort((a, b) => a.h - b.h || a.i - b.i);
    list.splice(0, list.length, ...keyed.map((k) => k.row));
  }
}

export function portRowOf(list, id) {
  return list ? list.findIndex((row) => row.id === id || row.more?.includes(id)) : -1;
}

// The rectangle of one row on its card. Rows sit at the bottom of the card, above the row of its group name.
export function portRect(rect, index, count, below = 0) {
  const top = rect.y + rect.height - below - portSpace(count);
  return { x: rect.x, y: top + PORT_PADDING / 2 + index * PORT_ROW_HEIGHT, width: rect.width, height: PORT_ROW_HEIGHT };
}

// C. The elements of a group in rows by the direction of the arrows between them: each arrow leads down to
// a later row, and an element stands below the elements that lead to it. Elements joined only to other
// areas fill the free places of those rows. Elements without arrows wait below, after a wider gap.
export const FLOW_COLUMN = 300,
  FLOW_ROW = 112,
  FLOW_LEFT = 20,
  FLOW_TOP = 16,
  FLOW_REST_GAP = 30;

export function flowRows(ids, items, edges) {
  const inside = new Set(ids);
  const order = [...ids].sort((a, b) => byStoredPlace(items.get(a), items.get(b)));
  const rank = new Map(order.map((id, i) => [id, i]));
  const next = new Map(order.map((id) => [id, []]));
  const joined = new Set(),
    outward = new Set(),
    entry = new Map();
  for (const e of edges) {
    const s = inside.has(e.source),
      t = inside.has(e.target);
    if (s && t && e.source !== e.target) {
      next.get(e.source).push(e.target);
      joined.add(e.source);
      joined.add(e.target);
    } else if (s !== t) {
      outward.add(s ? e.source : e.target);
      if (t) entry.set(e.target, (entry.get(e.target) || 0) + 1);
    }
  }
  // An arrow back up, such as a return for corrections, does not decide the rows. The order that keeps
  // most arrows pointing down is found greedily (Eades): elements nothing leads to come first and those that
  // lead nowhere last; otherwise the element with more arrows leaving than reaching it goes next, then
  // the one that arrows from other areas reach, then the one placed higher on the stored map.
  const left = new Set(order.filter((id) => joined.has(id)));
  const into = new Map(order.map((id) => [id, []]));
  for (const [id, list] of next) for (const to of list) into.get(to).push(id);
  const outs = (id) => next.get(id).filter((x) => left.has(x)).length;
  const ins = (id) => into.get(id).filter((x) => left.has(x)).length;
  const head = [],
    tail = [];
  while (left.size) {
    let changed = true;
    while (changed) {
      changed = false;
      for (const id of [...left])
        if (!outs(id)) {
          tail.unshift(id);
          left.delete(id);
          changed = true;
        }
      for (const id of [...left])
        if (!ins(id)) {
          head.push(id);
          left.delete(id);
          changed = true;
        }
    }
    if (!left.size) break;
    const [pick] = [...left].sort((a, b) =>
      outs(b) - ins(b) - (outs(a) - ins(a)) || (entry.get(b) || 0) - (entry.get(a) || 0) || rank.get(a) - rank.get(b));
    head.push(pick);
    left.delete(pick);
  }
  const position = new Map([...head, ...tail].map((id, i) => [id, i]));
  const forward = new Map(order.map((id) => [id, []]));
  for (const [id, list] of next)
    for (const to of list) if (position.get(id) < position.get(to)) forward.get(id).push(to);
  const layer = new Map();
  const before = new Map(order.map((id) => [id, []]));
  for (const [id, list] of forward) for (const to of list) before.get(to).push(id);
  function depth(id) {
    if (layer.has(id)) return layer.get(id);
    layer.set(id, 0);
    const value = before.get(id).reduce((most, from) => Math.max(most, depth(from) + 1), 0);
    layer.set(id, value);
    return value;
  }
  const rows = [];
  for (const id of order)
    if (joined.has(id)) {
      const row = depth(id);
      (rows[row] ||= []).push(id);
    }
  const columns = Math.max(2, ...rows.map((row) => row?.length || 0));
  const cell = new Map();
  rows.forEach((row = [], r) => {
    const wanted = row.map((id) => {
      const from = before.get(id).filter((x) => cell.has(x));
      return { id, want: from.length ? from.reduce((sum, x) => sum + cell.get(x).col, 0) / from.length : -1 };
    });
    const taken = new Set();
    wanted.sort((a, b) => (a.want < 0 || b.want < 0 ? rank.get(a.id) - rank.get(b.id) : a.want - b.want));
    for (const { id, want } of wanted) {
      let best = -1;
      for (let c = 0; c < columns; c++)
        if (!taken.has(c) && (best < 0 || Math.abs(c - Math.max(0, want)) < Math.abs(best - Math.max(0, want)))) best = c;
      taken.add(best);
      cell.set(id, { col: best, row: r });
    }
  });
  let rowCount = rows.length;
  const free = [];
  for (let r = 0; r < rowCount; r++)
    for (let c = 0; c < columns; c++)
      if (![...cell.values()].some((p) => p.row === r && p.col === c)) free.push({ col: c, row: r });
  for (const id of order) {
    if (joined.has(id) || !outward.has(id)) continue;
    const place = free.shift() || { col: 0, row: rowCount };
    if (place.row === rowCount) {
      for (let c = 1; c < columns; c++) free.push({ col: c, row: rowCount });
      rowCount++;
    }
    cell.set(id, place);
  }
  const result = new Map();
  for (const [id, { col, row }] of cell) result.set(id, { x: FLOW_LEFT + col * FLOW_COLUMN, y: FLOW_TOP + row * FLOW_ROW });
  let rest = 0;
  for (const id of order) {
    if (cell.has(id)) continue;
    const col = rest % columns,
      row = rowCount + Math.floor(rest / columns);
    result.set(id, { x: FLOW_LEFT + col * FLOW_COLUMN, y: FLOW_TOP + row * FLOW_ROW + (rowCount ? FLOW_REST_GAP : 0) });
    rest++;
  }
  return result;
}

// The groups whose own layout C replaces: groups of plain elements. Diagrams keep their canvas, and groups
// of groups and collections of assumptions keep theirs.
export function withFlowRows(nodes, edges) {
  const children = new Map();
  for (const n of nodes.values())
    if (nodes.has(n.parent)) {
      if (!children.has(n.parent)) children.set(n.parent, []);
      children.get(n.parent).push(n.id);
    }
  const result = new Map(nodes);
  const list = [...edges];
  for (const [id, kids] of children) {
    const group = nodes.get(id);
    if (group.type !== 'group' || isAssumptionHub(group)) continue;
    if (kids.some((k) => opensInPlace(nodes.get(k)) || isAssumptionHub(nodes.get(k)) || nodes.get(k).type === 'assumption')) continue;
    for (const [kid, place] of flowRows(kids, nodes, list)) result.set(kid, { ...nodes.get(kid), ...place });
  }
  return result;
}

// C. The areas joined by arrows in a grid, so that areas with arrows between them are neighbours and the
// arrows run right and down. Two arrows that run corner to corner across the same four cells, one each way,
// cross, so that costs extra. Up to eight areas try every arrangement; more take the order of a walk along
// the arrows. Areas without arrows to the others follow in a row of their own.
// `links` are the arrows between areas, { from, to }, once for every arrow.
export function arrangeAreas(ids, links) {
  const linked = ids.filter((id) => links.some((l) => l.from === id || l.to === id));
  const n = linked.length;
  const columns = n <= 3 ? Math.max(1, n) : Math.ceil(Math.sqrt(n * 1.5));
  const rows = Math.max(1, Math.ceil(n / columns));
  const index = new Map(linked.map((id, i) => [id, i]));
  const weights = new Map();
  for (const l of links) {
    if (!index.has(l.from) || !index.has(l.to) || l.from === l.to) continue;
    const key = index.get(l.from) + ',' + index.get(l.to);
    weights.set(key, (weights.get(key) || 0) + 1);
  }
  const pairs = [...weights].map(([key, w]) => {
    const [a, b] = key.split(',').map(Number);
    return { a, b, w };
  });
  const cells = [];
  for (let r = 0; r < rows; r++) for (let c = 0; c < columns; c++) cells.push({ col: c, row: r });
  function linkCost(p, q, w) {
    const dc = q.col - p.col,
      dr = q.row - p.row;
    const d = Math.abs(dc) + Math.abs(dr);
    return w * (d * d + (dc < 0 ? 2 : 0) + (dc === 0 && dr < 0 ? 1 : 0));
  }
  // A link corner to corner between two cells: the block of four cells it crosses and its direction there.
  const CROSSING = 3;
  function diagonal(p, q, w) {
    if (Math.abs(p.col - q.col) !== 1 || Math.abs(p.row - q.row) !== 1) return null;
    return { block: Math.min(p.row, q.row) * 1000 + Math.min(p.col, q.col), main: (q.row - p.row) * (q.col - p.col) > 0, w };
  }
  const place = new Array(n);
  if (n <= 8) {
    // Areas with the most arrows go first, so the bound cuts early.
    const degree = linked.map((_, i) => pairs.reduce((sum, p) => sum + (p.a === i || p.b === i ? p.w : 0), 0));
    const sequence = linked.map((_, i) => i).sort((a, b) => degree[b] - degree[a] || a - b);
    const assigned = new Array(n).fill(null),
      used = new Array(cells.length).fill(false);
    const diagonals = [];
    let best = Infinity;
    function search(k, cost) {
      if (cost >= best) return;
      if (k === n) {
        best = cost;
        for (let i = 0; i < n; i++) place[i] = assigned[i];
        return;
      }
      const i = sequence[k];
      for (let c = 0; c < cells.length; c++) {
        if (used[c]) continue;
        let added = Math.abs(c - i) * 0.001;
        const fresh = [];
        for (const p of pairs) {
          let from, to;
          if (p.a === i && assigned[p.b]) [from, to] = [cells[c], assigned[p.b]];
          else if (p.b === i && assigned[p.a]) [from, to] = [assigned[p.a], cells[c]];
          else continue;
          added += linkCost(from, to, p.w);
          const d = diagonal(from, to, p.w);
          if (!d) continue;
          for (const e of diagonals) if (e.block === d.block && e.main !== d.main) added += CROSSING * e.w * d.w;
          for (const e of fresh) if (e.block === d.block && e.main !== d.main) added += CROSSING * e.w * d.w;
          fresh.push(d);
        }
        used[c] = true;
        assigned[i] = cells[c];
        diagonals.push(...fresh);
        search(k + 1, cost + added);
        diagonals.length -= fresh.length;
        assigned[i] = null;
        used[c] = false;
      }
    }
    search(0, 0);
  } else {
    const seen = new Set(),
      walk = [];
    const start = linked.map((_, i) => i).sort((a, b) =>
      pairs.filter((p) => p.a === b).length - pairs.filter((p) => p.a === a).length || a - b);
    for (const s of start) {
      const queue = [s];
      while (queue.length) {
        const i = queue.shift();
        if (seen.has(i)) continue;
        seen.add(i);
        walk.push(i);
        for (const p of pairs) if (p.a === i && !seen.has(p.b)) queue.push(p.b);
        for (const p of pairs) if (p.b === i && !seen.has(p.a)) queue.push(p.a);
      }
    }
    walk.forEach((i, k) => (place[i] = cells[k]));
  }
  const result = new Map(linked.map((id, i) => [id, place[i]]));
  let rail = 0;
  for (const id of ids) if (!result.has(id)) result.set(id, { col: rail++, row: rows, rail: true });
  return result;
}

// B keeps the arrangement of the stored map: the n-th distinct column and row of the outermost elements.
export function storedCells(items) {
  const xs = [...new Set(items.map((n) => n.x ?? 0))].sort((a, b) => a - b);
  const ys = [...new Set(items.map((n) => n.y ?? 0))].sort((a, b) => a - b);
  return new Map(items.map((n) => [n.id, { col: xs.indexOf(n.x ?? 0), row: ys.indexOf(n.y ?? 0) }]));
}

// The box of each outermost element around its own origin: its card, and the frame of what it holds.
export function rootExtents(ids, geometry) {
  const frames = new Map(buildGroupFrames(geometry).map((f) => [f.id, f.box]));
  const result = new Map();
  for (const id of ids) {
    const r = geometry.rectangles.get(id);
    if (!r) continue;
    const f = frames.get(id) || r;
    result.set(id, {
      left: Math.min(r.x, f.x) - r.x,
      top: Math.min(r.y, f.y) - r.y,
      right: Math.max(r.x + r.width, f.x + f.width) - r.x,
      bottom: Math.max(r.y + r.height, f.y + f.height) - r.y,
    });
  }
  return result;
}

// Places the boxes in a table: a column is as wide as its widest box, a row as tall as its tallest, with
// a corridor between them. A row marked `rail` lines its boxes up one after another instead.
export function placeTable(cells, extents, gutter) {
  const widths = [],
    heights = [];
  const size = (id) => {
    const e = extents.get(id);
    return { width: e.right - e.left, height: e.bottom - e.top };
  };
  for (const [id, cell] of cells) {
    if (!extents.has(id)) continue;
    const { width, height } = size(id);
    if (!cell.rail) widths[cell.col] = Math.max(widths[cell.col] || 0, width);
    heights[cell.row] = Math.max(heights[cell.row] || 0, height);
  }
  const offset = (list, gap, i) => {
    let sum = 0;
    for (let k = 0; k < i; k++) sum += (list[k] || 0) + (list[k] === undefined ? 0 : gap);
    return sum;
  };
  const railOrder = [...cells].filter(([id, c]) => c.rail && extents.has(id)).sort((a, b) => a[1].col - b[1].col);
  const railX = new Map();
  let x = 0;
  for (const [id] of railOrder) {
    railX.set(id, x);
    x += size(id).width + gutter.x;
  }
  const result = new Map();
  for (const [id, cell] of cells) {
    const e = extents.get(id);
    if (!e) continue;
    const left = cell.rail ? railX.get(id) : offset(widths, gutter.x, cell.col);
    const top = offset(heights, gutter.y, cell.row);
    result.set(id, { x: Math.round(left - e.left), y: Math.round(top - e.top) });
  }
  return result;
}

// The outermost box an element belongs to: the frame of the outermost open group around it, or its card.
export function outermost(nodes, frames) {
  return function areaOf(id) {
    let key = id;
    const seen = new Set();
    for (;;) {
      const node = nodes.get(key);
      if (!node || node.externalReference || !frames.has(node.parent) || seen.has(key)) return key;
      seen.add(key);
      key = node.parent;
    }
  };
}
