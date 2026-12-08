// The plain data behind the System's tree and crumbs: levels, the parent of a level, the tree.
import { describe, isProgram, stepAddress, threadsOf } from './system.mjs';

/** A thread is shown on its service diagram, a step on its function diagram. */
export function diagramLevel(ix, address) {
  if (address.startsWith('t-')) return describe(ix, address)?.open ?? null;
  if (address.startsWith('k-')) {
    const fn = describe(ix, address)?.fn;
    return fn ? 'f-' + fn.id : null;
  }
  return address;
}

/** The links from the overview to the open diagram or its selected thread or step. */
export function navLevels(ix, route) {
  const levels = [{ address: 'overview', title: 'Overview' }];
  const d = describe(ix, route);
  if (!d) return levels;
  const svc = d.service ? ix.service.get(d.service) : route.startsWith('u-') ? ix.service.get(route.slice(2)) : null;
  if (svc) levels.push({ address: 'u-' + svc.id, title: svc.n });
  if (d.kind === 'process') levels.push({ address: route, title: d.title });
  if (svc?.procs?.length > 1 && d.process) levels.push({ address: 'p-' + svc.id + '-' + d.process.id, title: d.process.n });
  if (d.kind === 'function' || d.kind === 'thread') levels.push({ address: route, title: d.title });
  if (d.kind === 'step') {
    levels.push({ address: 'f-' + d.fn.id, title: d.fn.n });
    levels.push({ address: route, title: d.title });
  }
  return levels;
}

/** One level up from an address; null on the overview. */
export function navParent(ix, route) {
  const levels = navLevels(ix, route);
  return levels.length > 1 ? levels[levels.length - 2].address : null;
}

/** Services with their threads, functions and steps, programs first. */
export function navTree(ix) {
  const fns = (ids) => (ids || []).map((id) => ix.fn.get(id)).filter(Boolean).map((f) => ({
    address: 'f-' + f.id, title: f.n, goal: f.goal || '', v: f.v || 'zal',
    steps: (f.steps || []).map((s, i) => ({ address: stepAddress(f, i), number: i + 1, title: s.n, v: s.v || 'zal' })),
  }));
  return [...ix.services]
    .sort((a, b) => Number(isProgram(b)) - Number(isProgram(a)))
    .map((s) => {
      const threads = threadsOf(s).map((t) => ({ address: 't-' + s.id + '-' + t.id, title: t.n, functions: fns(t.f) }));
      return {
        address: 'u-' + s.id, title: s.n, sub: s.sh || s.tech || '', v: s.v || 'zal', external: !isProgram(s),
        threads, functions: threads.reduce((n, t) => n + t.functions.length, 0),
      };
    });
}

/** The address a preview shows for the element under the pointer: a service, function or step block, else none
 * (empty canvas, the mark that goes inside, anything else), so the preview goes as soon as the pointer leaves a block. */
export function peekAddress(target) {
  if (!target?.closest || target.closest('.sys-enter')) return null;
  const a = target.closest('[data-a]')?.dataset?.a;
  return a && /^[ufk]-/.test(a) ? a : null;
}

/** Where the mark that goes inside a block sits: in its top right corner, under the badges of work that stand on the
 * top edge (they reach `top` below it), with a margin from the right edge. The mark is `size` square. */
export const ENTER_MARK = 22;
export function enterMarkAt(block, { top = 13, right = 6 } = {}) {
  return { x: block.x + block.w - ENTER_MARK - right, y: block.y + top, size: ENTER_MARK };
}

const LABEL_HEIGHT = 22;
const LABEL_GAP = 7;

/** Place the short label beside a segment, clear of the service cards and other labels. */
export function architectureLabels(services, exchanges) {
  const occupied = services.filter(({ x, y, w, h }) => [x, y, w, h].every(Number.isFinite));
  const labels = new Map();
  for (const exchange of exchanges) {
    if (!exchange.pr || !exchange.pts || exchange.pts.length < 2) continue;
    const text = exchange.pr.length > 30 ? exchange.pr.slice(0, 29) + '…' : exchange.pr;
    const width = text.length * 6.7 + 16;
    const segments = exchange.pts.slice(1).map(([x, y], i) => {
      const [ax, ay] = exchange.pts[i];
      const dx = x - ax, dy = y - ay, length = Math.hypot(dx, dy);
      if (!length) return null;
      const [px, py] = exchange.lp || [(x + ax) / 2, (y + ay) / 2];
      const t = Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / (length * length)));
      const cx = ax + dx * t, cy = ay + dy * t;
      const side = dx < 0 || (dx === 0 && dy < 0) ? -1 : 1;
      return { cx, cy, nx: dy * side / length, ny: -dx * side / length,
        rank: exchange.lp ? Math.hypot(px - cx, py - cy) : -length };
    }).filter(Boolean).sort((a, b) => a.rank - b.rank);
    for (const { cx, cy, nx, ny } of segments) {
      const offset = Math.abs(nx) * width / 2 + Math.abs(ny) * LABEL_HEIGHT / 2 + LABEL_GAP;
      const label = [1, -1].map((side) => ({
        text, x: cx + side * nx * offset - width / 2, y: cy + side * ny * offset - LABEL_HEIGHT / 2,
        w: width, h: LABEL_HEIGHT,
      })).find((r) => r.x >= 0 && r.y >= 0 && !occupied.some((b) =>
        r.x < b.x + b.w + 3 && r.x + r.w + 3 > b.x && r.y < b.y + b.h + 3 && r.y + r.h + 3 > b.y));
      if (!label) continue;
      labels.set(exchange.id, label);
      occupied.push(label);
      break;
    }
  }
  return labels;
}

/** A selected service lights its direct exchanges; a selected exchange lights only its two endpoints. */
export function architectureTrace(ix, selected) {
  const exchange = ix.exchange.get(selected);
  const service = selected?.startsWith('u-') ? selected.slice(2) : null;
  const exchanges = exchange ? [exchange] : service && ix.service.has(service)
    ? ix.exchanges.filter((link) => link.a === service || link.b === service)
    : [];
  return {
    links: new Set(exchanges.map((link) => link.id)),
    services: new Set(exchanges.flatMap((link) => [link.a, link.b])),
  };
}
