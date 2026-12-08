import { meetingEnds, stepAddress, threadOf } from './system.mjs';

const CARD = 164;
const CARD_HEIGHT = 62;
const COLUMN_GAP = 34;
const ROW_GAP = 40;
const INSET = 16;
const TOP = 42;

export function executionGraph(ix, fn) {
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
  let bottom = 0;
  addresses.forEach((address, i) => {
    const parents = forwardParents.get(address);
    const row = parents ? Math.max(...parents.map((parent) => places.get(parent))) + 1 : i === 0 ? 0 : bottom + 1;
    places.set(address, row);
    bottom = Math.max(row, bottom);
    const items = rows.get(row) || [];
    items.push({ address, step: steps[i], row });
    rows.set(row, items);
  });

  const handoffs = steps.flatMap((step, i) => {
    const meeting = ix.meeting.get(step.sync);
    if (meeting?.mode !== 'spawn') return [];
    const [source, target] = meetingEnds(ix, meeting);
    if (source !== fn || !target || target === fn) return [];
    const address = addresses[i] + ':spawn:' + meeting.id;
    return [{ address, target, meeting, from: addresses[i], to: address, row: places.get(addresses[i]) }];
  });
  const columns = Math.max(1, ...Array.from(rows.values(), (row) => row.length));
  const outerLinks = links.filter(({ from, to }) =>
    places.get(to) <= places.get(from) || places.get(to) - places.get(from) > 1);
  const tracks = new Map(outerLinks.map((edge, i) => [edge, i]));
  const side = outerLinks.length ? 72 + 9 * (outerLinks.length - 1) : 0;
  const localWidth = columns * CARD + (columns - 1) * COLUMN_GAP + INSET * 2 + side;
  const spawnAt = localWidth + 58;
  const remoteWidth = CARD + INSET * 2;
  const width = localWidth + (handoffs.length ? remoteWidth + 58 : 0) + INSET * 2;
  const height = TOP + (bottom + 1) * (CARD_HEIGHT + ROW_GAP) - ROW_GAP + INSET * 2;
  const local = [...rows.values()].flatMap((items) => {
    const span = items.length * CARD + (items.length - 1) * COLUMN_GAP;
    return items.map((item, i) => ({
      ...item, width: CARD, height: CARD_HEIGHT,
      x: INSET + (localWidth - side - span) / 2 + i * (CARD + COLUMN_GAP),
      y: TOP + item.row * (CARD_HEIGHT + ROW_GAP),
    }));
  });
  const occupied = new Set();
  const launched = handoffs.map((item) => {
    let row = item.row;
    while (occupied.has(row)) row++;
    occupied.add(row);
    return {
      ...item, row, width: CARD, height: CARD_HEIGHT,
      x: spawnAt + INSET * 2, y: TOP + row * (CARD_HEIGHT + ROW_GAP),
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
        const end = loop ? `H${to.x + CARD + 4}` : `H${endX}V${endY - 4}`;
        return { ...edge, d: `M${x},${y}V${startY}H${track}V${arrival}${end}`, x, y: startY + 9 };
      }
      const mid = y + (endY - y) / 2;
      return { ...edge, d: `M${x},${y}V${mid}H${endX}V${endY - 4}`, x: endX, y: mid - 5 };
    }),
    ...launched.map((item) => {
      const from = positions.get(item.from);
      const y = from.y + CARD_HEIGHT / 2;
      const endY = item.y + CARD_HEIGHT / 2;
      const x = INSET + localWidth + 29;
      const throughRowGap = local.some((node) => node.row === from.row && node.x > from.x);
      const start = throughRowGap
        ? `M${from.x + CARD / 2},${from.y + CARD_HEIGHT}V${from.y + CARD_HEIGHT + 12}`
        : `M${from.x + CARD},${y}`;
      return {
        from: item.from, to: item.to, spawn: true,
        d: `${start}H${x}V${endY}H${item.x - 4}`, x, y: endY - 9,
      };
    }),
  ];
  return {
    local, launched, arrows, height: Math.max(height, ...launched.map((node) => node.y + CARD_HEIGHT + INSET * 2)),
    width, localWidth, remoteX: spawnAt + INSET, remoteWidth,
    thread: fn && threadOf(ix, fn.svc, fn.th),
  };
}
