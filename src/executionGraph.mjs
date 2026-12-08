import { meetingEnds, stepAddress, threadOf } from './system.mjs';

export const DEFAULT_EXECUTION_STYLE = 'lanes';
export const documentedAsPlanned = ({ life, v }) => life ? life === 'planned' : v === 'plan' || v === 'brak';

const compactGeometry = { width: 238, height: 42, column: 52, row: 20, radius: 8 };

const geometry = {
  compact: { ...compactGeometry, row: 40 },
  cards: { width: 202, height: 49, column: 50, row: 47, radius: 9 },
  lanes: { width: 184, height: 61, column: 68, row: 62, radius: 4 },
  focus: { width: 202, height: 50, column: 58, row: 55, radius: 8 },
};

const INSET = 16;
const TOP = 42;
const PHASE_HEADER = 41;
const PHASE_BORDER_GAP = 7;

function svgPath(points, cornerRadius) {
  const clean = points.filter(([x, y], i) => i === 0 || x !== points[i - 1][0] || y !== points[i - 1][1]);
  const [first, ...rest] = clean;
  return rest.reduce((path, point, i) => {
    const next = rest[i + 1];
    if (!cornerRadius || !next) return path + 'L' + point.join(',');
    const previous = i === 0 ? first : rest[i - 1];
    const enter = Math.hypot(previous[0] - point[0], previous[1] - point[1]);
    const leave = Math.hypot(next[0] - point[0], next[1] - point[1]);
    const radius = Math.min(cornerRadius, enter / 2, leave / 2);
    const near = point.map((value, j) => value + (previous[j] - value) * radius / enter);
    const far = point.map((value, j) => value + (next[j] - value) * radius / leave);
    return path + 'L' + near.join(',') + 'Q' + point.join(',') + ' ' + far.join(',');
  }, 'M' + first.join(','));
}

export function executionTrace(arrows, selected, following) {
  const nodes = new Set([selected]);
  const active = new Set();
  const incoming = new Map();
  for (const edge of arrows) {
    if (edge.from === selected && (following === undefined || edge.to === following)) active.add(edge);
    if (edge.backward) continue;
    const parents = incoming.get(edge.to) || [];
    parents.push(edge);
    incoming.set(edge.to, parents);
  }
  const pending = [selected];
  for (const address of pending) {
    for (const edge of incoming.get(address) || []) {
      active.add(edge);
      if (!nodes.has(edge.from)) {
        nodes.add(edge.from);
        pending.push(edge.from);
      }
    }
  }
  for (const edge of active) nodes.add(edge.to);
  return { nodes, active };
}

// A scenario can put steps of several functions on the same thread. Keep their original addresses.
export function scenarioExecution(ix, scenario) {
  if (!Array.isArray(scenario?.execution) || !scenario.execution.length) return null;
  if (new Set(scenario.execution).size !== scenario.execution.length) return null;
  const functions = scenario.execution.map((id) => ix.fn.get(id));
  const first = functions[0];
  if (!first || functions.some((fn) => !fn || fn.svc !== first.svc || fn.th !== first.th)) return null;
  const phases = functions.filter((fn) => fn.steps?.length);
  if (!phases.length) return null;
  return {
    ...first,
    n: scenario.n,
    phases,
    steps: phases.flatMap((fn) => fn.steps.map((step, i) => ({ ...step, id: stepAddress(fn, i), phase: fn.id }))),
  };
}

export function executionGraph(ix, fn, style = DEFAULT_EXECUTION_STYLE) {
  const composed = Boolean(fn?.phases?.length);
  const sizes = composed ? compactGeometry : geometry[style];
  const { width: CARD, height: CARD_HEIGHT, column: COLUMN_GAP, row: ROW_GAP, radius } = sizes;
  const path = (points) => svgPath(points, radius);
  const steps = fn?.steps || [];
  const addresses = steps.map((_, i) => stepAddress(fn, i));
  const indices = new Map(addresses.map((address, i) => [address, i]));
  const links = steps.flatMap((step, i) => {
    const next = Array.isArray(step.next) ? step.next : i + 1 < steps.length ? [{ to: addresses[i + 1] }] : [];
    return next.filter((edge) => indices.has(edge?.to)).map((edge) => ({
      from: addresses[i], to: edge.to, label: edge.label || '',
    }));
  });
  const forwardParents = new Map();
  for (const edge of links) {
    if (indices.get(edge.to) <= indices.get(edge.from)) continue;
    const parents = forwardParents.get(edge.to) || [];
    parents.push(edge.from);
    forwardParents.set(edge.to, parents);
  }
  const places = new Map();
  const rows = new Map();
  const phaseRows = new Map();
  let bottom = 0;
  let previousPhase;
  let phaseFloor = 0;
  addresses.forEach((address, i) => {
    const step = steps[i];
    const startsPhase = step.phase && step.phase !== previousPhase;
    if (startsPhase) {
      previousPhase = step.phase;
      phaseFloor = i === 0 ? 0 : bottom + 1;
    }
    const parents = forwardParents.get(address);
    const next = parents ? Math.max(...parents.map((parent) => places.get(parent))) + 1 : i === 0 ? 0 : bottom + 1;
    const row = Math.max(next, phaseFloor);
    if (startsPhase) phaseRows.set(step.phase, row);
    places.set(address, row);
    bottom = Math.max(row, bottom);
    const items = rows.get(row) || [];
    items.push({ address, step, row });
    rows.set(row, items);
  });

  const handoffs = steps.flatMap((step, i) => {
    const meeting = ix.meeting.get(step.sync);
    if (meeting?.mode !== 'spawn') return [];
    const [source, target] = meetingEnds(ix, meeting);
    if (source?.id !== (step.phase || fn.id) || !target || target === source) return [];
    const address = addresses[i] + ':spawn:' + meeting.id;
    return [{ address, target, meeting, from: addresses[i], to: address, row: places.get(addresses[i]) }];
  });
  const columns = Math.max(1, ...Array.from(rows.values(), (row) => row.length));
  const outerLinks = links.filter(({ from, to }) =>
    places.get(to) <= places.get(from) || places.get(to) - places.get(from) > 1);
  const tracks = new Map(outerLinks.map((edge, i) => [edge, i]));
  const side = outerLinks.length ? 72 + 9 * (outerLinks.length - 1) : 0;
  const localWidth = columns * CARD + (columns - 1) * COLUMN_GAP + INSET * 2 + side;
  const threadGap = style === 'lanes' ? 100 : 68;
  const spawnAt = localWidth + threadGap;
  const remoteWidth = CARD + INSET * 2;
  const width = localWidth + (handoffs.length ? remoteWidth + threadGap : 0) + INSET * 2;
  const phaseStarts = [...phaseRows.values()];
  const topAt = (row) => TOP + row * (CARD_HEIGHT + ROW_GAP) + phaseStarts.filter((start) => start <= row).length * 46;
  const height = topAt(bottom) + CARD_HEIGHT + INSET * 2;
  const local = [...rows.values()].flatMap((items) => {
    const span = items.length * CARD + (items.length - 1) * COLUMN_GAP;
    return items.map((item, i) => ({
      ...item, width: CARD, height: CARD_HEIGHT,
      x: INSET + (localWidth - side - span) / 2 + i * (CARD + COLUMN_GAP),
      y: topAt(item.row),
    }));
  });
  const occupied = new Set();
  const launched = handoffs.map((item) => {
    let row = item.row;
    while (occupied.has(row)) row++;
    occupied.add(row);
    return {
      ...item, row, width: CARD, height: CARD_HEIGHT,
      x: spawnAt + INSET * 2, y: topAt(row),
    };
  });

  const positions = new Map([...local, ...launched].map((node) => [node.address, node]));
  const arrows = [
    ...links.map((edge) => {
      const from = positions.get(edge.from);
      const to = positions.get(edge.to);
      const x = from.x + CARD / 2;
      const y = from.y + CARD_HEIGHT;
      const endX = to.x + CARD / 2;
      const endY = to.y;
      if (tracks.has(edge)) {
        const track = INSET + localWidth - side + 30 + tracks.get(edge) * 9;
        const startY = y + 9 + tracks.get(edge) % 3 * 5;
        const loop = to.row <= from.row;
        const arrival = loop ? to.y + CARD_HEIGHT / 2 - (edge.from === edge.to ? 10 : 0) : endY - 12;
        const end = loop ? [[to.x + CARD + 4, arrival]] : [[endX, arrival], [endX, endY - 4]];
        return { ...edge, d: path([[x, y], [x, startY], [track, startY], [track, arrival], ...end]), bend: true, backward: loop };
      }
      if (composed && from.step.phase !== to.step.phase && !edge.label && x === endX) {
        return { ...edge, d: path([[x, y + PHASE_BORDER_GAP], [x, endY - PHASE_HEADER - 3]]) };
      }
      const mid = y + (endY - y) / 2;
      const withinPhase = composed && from.step.phase === to.step.phase && !edge.label && x === endX;
      return { ...edge, d: path([[x, y], [x, mid], [endX, mid], [endX, endY - (withinPhase ? 0 : 4)]]),
        x: endX, y: mid - 8, withinPhase };
    }),
    ...launched.map((item) => {
      const from = positions.get(item.from);
      const y = from.y + CARD_HEIGHT / 2;
      const endY = item.y + CARD_HEIGHT / 2;
      const x = INSET + localWidth + threadGap / 2;
      const throughRowGap = local.some((node) => node.row === from.row && node.x > from.x);
      const startY = throughRowGap ? from.y + CARD_HEIGHT + 12 : y;
      const start = throughRowGap ? [[from.x + CARD / 2, from.y + CARD_HEIGHT]] : [];
      start.push([throughRowGap ? from.x + CARD / 2 : from.x + CARD, startY]);
      return {
        from: item.from, to: item.to, spawn: true,
        d: path([...start, [x, startY], [x, endY], [item.x - 4, endY]]), x, y: endY - 9,
      };
    }),
  ];
  return {
    local, launched, arrows, height: Math.max(height, ...launched.map((node) => node.y + CARD_HEIGHT + INSET * 2)),
    width, localWidth, remoteX: spawnAt + INSET, remoteWidth,
    phases: (fn?.phases || []).map((phase) => {
      const y = topAt(phaseRows.get(phase.id)) - PHASE_HEADER;
      const last = Math.max(...local.filter((node) => node.step.phase === phase.id).map((node) => node.y + node.height));
      return { fn: phase, x: INSET + 7, y, width: localWidth - 14, height: last - y + PHASE_BORDER_GAP };
    }),
    thread: fn && threadOf(ix, fn.svc, fn.th),
  };
}
