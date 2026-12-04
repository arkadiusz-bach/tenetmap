// In a collection, project unused coordinate ranges onto shorter ranges. Card
// dimensions and a small gutter stay at full size. A nonzero slope keeps every
// possible drop position reachable, including positions outside the collection.
const EMPTY_SCALE = 0.025;
const DEFAULT_GUTTER = 12;

function axisMap(entries, originInset, gutter, excludeId) {
  const spans = [[0, originInset]];
  for (const { id, start, extent } of entries)
    if (id !== excludeId) spans.push([start, start + extent + gutter]);
  spans.sort((a, b) => a[0] - b[0]);
  const bands = [];
  for (const [start, end] of spans) {
    const last = bands[bands.length - 1];
    if (last && start <= last.end) last.end = Math.max(last.end, end);
    else bands.push({ start, end });
  }
  let occupied = 0;
  for (const band of bands) {
    band.projected = EMPTY_SCALE * band.start + (1 - EMPTY_SCALE) * occupied;
    occupied += band.end - band.start;
  }
  function project(value, inverse) {
    let low = 0,
      high = bands.length;
    while (low < high) {
      const mid = (low + high) >>> 1;
      if ((inverse ? bands[mid].projected : bands[mid].start) <= value) low = mid + 1;
      else high = mid;
    }
    if (!low) return inverse ? value / EMPTY_SCALE : value * EMPTY_SCALE;
    const band = bands[low - 1];
    const offset = value - (inverse ? band.projected : band.start);
    const inside = Math.min(offset, band.end - band.start);
    return (
      (inverse ? band.start : band.projected) +
      inside +
      (offset - inside) * (inverse ? 1 / EMPTY_SCALE : EMPTY_SCALE)
    );
  }
  return { forward: (x) => project(x, false), inverse: (x) => project(x, true) };
}

export function collectionAxis(entries, originInset, gutter = DEFAULT_GUTTER) {
  const full = axisMap(entries, originInset, gutter);
  return {
    forward: full.forward,
    // At its leading edge a card contributes no occupied distance of its own.
    // Excluding its old span gives the exact inverse for a move past its peers.
    unprojectMove(id, position) {
      return axisMap(entries, originInset, gutter, id).inverse(position);
    },
  };
}
