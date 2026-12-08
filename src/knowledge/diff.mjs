// The line diff of two versions of a page, for its history: which lines stayed, which were removed and which were
// added, with a longest common subsequence of lines kept. Pure, so it is tested without a browser.

// The most cells of the table of common lengths one region may use (two bytes each). A larger region is cut first at
// the lines that appear once on each side, as patience diff does.
const TABLE_CELLS = 4_000_000;
// How deep a region may be cut at such lines before what is left of it shows as replaced.
const MAX_DEPTH = 24;

// The lines of a text, split at \n or \r\n; a final line end adds no empty line.
export function splitLines(text) {
  const value = String(text ?? '');
  if (!value) return [];
  const lines = value.split(/\r?\n/);
  if (lines.at(-1) === '') lines.pop();
  return lines;
}

// The diff of two texts as a list of lines, in order: {kind: 'same' | 'removed' | 'added', text, before, after}, where
// before and after are the line's numbers from 1 in each text (null on the side that does not have it). Within one
// change the removed lines come before the added ones.
export function diffLines(before, after) {
  const oldLines = splitLines(before);
  const newLines = splitLines(after);
  const ids = new Map();
  const intern = (line) => {
    let id = ids.get(line);
    if (id === undefined) {
      id = ids.size;
      ids.set(line, id);
    }
    return id;
  };
  const a = Int32Array.from(oldLines, intern);
  const b = Int32Array.from(newLines, intern);
  const pairs = [];
  match(a, 0, a.length, b, 0, b.length, pairs, new Int32Array(ids.size), new Int32Array(ids.size), 0);
  const ops = [];
  let i = 0;
  let j = 0;
  const removeTo = (end) => {
    for (; i < end; i++) ops.push({ kind: 'removed', text: oldLines[i], before: i + 1, after: null });
  };
  const addTo = (end) => {
    for (; j < end; j++) ops.push({ kind: 'added', text: newLines[j], before: null, after: j + 1 });
  };
  for (let index = 0; index < pairs.length; index += 2) {
    removeTo(pairs[index]);
    addTo(pairs[index + 1]);
    ops.push({ kind: 'same', text: oldLines[i], before: i + 1, after: j + 1 });
    i++;
    j++;
  }
  removeTo(oldLines.length);
  addTo(newLines.length);
  return ops;
}

// match adds to pairs (flat: i, j, i, j…) the lines of a[aLo..aHi) and b[bLo..bHi) that stay, in order.
function match(a, aLo, aHi, b, bLo, bHi, pairs, countA, countB, depth) {
  while (aLo < aHi && bLo < bHi && a[aLo] === b[bLo]) pairs.push(aLo++, bLo++);
  let suffix = 0;
  while (aHi - suffix > aLo && bHi - suffix > bLo && a[aHi - suffix - 1] === b[bHi - suffix - 1]) suffix++;
  aHi -= suffix;
  bHi -= suffix;
  if (aLo < aHi && bLo < bHi) middle(a, aLo, aHi, b, bLo, bHi, pairs, countA, countB, depth);
  for (let k = 0; k < suffix; k++) pairs.push(aHi + k, bHi + k);
}

// middle matches a region whose first and last lines differ.
function middle(a, aLo, aHi, b, bLo, bHi, pairs, countA, countB, depth) {
  // A line that the other side does not have cannot stay: the table only needs the lines both sides have.
  for (let i = aLo; i < aHi; i++) countA[a[i]]++;
  for (let j = bLo; j < bHi; j++) countB[b[j]]++;
  const xs = [];
  const ys = [];
  for (let i = aLo; i < aHi; i++) if (countB[a[i]]) xs.push(i);
  for (let j = bLo; j < bHi; j++) if (countA[b[j]]) ys.push(j);
  let anchors = null;
  if (xs.length && ys.length && xs.length * ys.length > TABLE_CELLS && depth < MAX_DEPTH) {
    anchors = uniqueAnchors(a, xs, b, ys, countA, countB);
  }
  for (let i = aLo; i < aHi; i++) countA[a[i]] = 0;
  for (let j = bLo; j < bHi; j++) countB[b[j]] = 0;
  if (!xs.length || !ys.length) return;
  if (xs.length * ys.length <= TABLE_CELLS) {
    table(a, xs, b, ys, pairs);
    return;
  }
  // Too large for the table: the lines that appear once on each side, kept in order, cut the region into smaller ones.
  // Without such lines what is left shows as replaced.
  if (!anchors || !anchors.length) return;
  let i = aLo;
  let j = bLo;
  for (let k = 0; k < anchors.length; k += 2) {
    match(a, i, anchors[k], b, j, anchors[k + 1], pairs, countA, countB, depth + 1);
    pairs.push(anchors[k], anchors[k + 1]);
    i = anchors[k] + 1;
    j = anchors[k + 1] + 1;
  }
  match(a, i, aHi, b, j, bHi, pairs, countA, countB, depth + 1);
}

// uniqueAnchors are the lines that appear once in each region, the longest run of them in the same order on both
// sides, flat: i, j, i, j…. The counts are those of the region.
function uniqueAnchors(a, xs, b, ys, countA, countB) {
  const whereB = new Map();
  for (const j of ys) if (countA[b[j]] === 1 && countB[b[j]] === 1) whereB.set(b[j], j);
  const candidates = [];
  for (const i of xs) {
    const j = whereB.get(a[i]);
    if (j !== undefined && countA[a[i]] === 1) candidates.push(i, j);
  }
  // The longest increasing run of j over the candidates in the order of i: patience sorting with links back.
  const count = candidates.length / 2;
  const tails = [];
  const previous = new Int32Array(count);
  for (let k = 0; k < count; k++) {
    const j = candidates[2 * k + 1];
    let low = 0;
    let high = tails.length;
    while (low < high) {
      const mid = (low + high) >> 1;
      if (candidates[2 * tails[mid] + 1] < j) low = mid + 1;
      else high = mid;
    }
    previous[k] = low ? tails[low - 1] : -1;
    tails[low] = k;
  }
  const chosen = [];
  for (let k = tails.length ? tails[tails.length - 1] : -1; k >= 0; k = previous[k]) chosen.push(k);
  chosen.reverse();
  return chosen.flatMap((k) => [candidates[2 * k], candidates[2 * k + 1]]);
}

// table matches the lines a[xs] and b[ys] by the table of the lengths of their longest common subsequences.
function table(a, xs, b, ys, pairs) {
  const n = xs.length;
  const m = ys.length;
  const left = Int32Array.from(xs, (i) => a[i]);
  const right = Int32Array.from(ys, (j) => b[j]);
  const width = m + 1;
  // A length is at most the shorter side, which the cell limit keeps under 2,001.
  const lengths = new Uint16Array((n + 1) * width);
  for (let i = n - 1; i >= 0; i--) {
    const row = i * width;
    const below = row + width;
    const line = left[i];
    for (let j = m - 1; j >= 0; j--) {
      if (line === right[j]) lengths[row + j] = lengths[below + j + 1] + 1;
      else {
        const down = lengths[below + j];
        const across = lengths[row + j + 1];
        lengths[row + j] = down >= across ? down : across;
      }
    }
  }
  let i = 0;
  let j = 0;
  while (i < n && j < m) {
    if (left[i] === right[j]) {
      pairs.push(xs[i++], ys[j++]);
    } else if (lengths[(i + 1) * width + j] >= lengths[i * width + j + 1]) i++;
    else j++;
  }
}

// How many lines a diff adds and removes.
export function diffStats(ops) {
  let added = 0;
  let removed = 0;
  for (const op of ops) {
    if (op.kind === 'added') added++;
    else if (op.kind === 'removed') removed++;
  }
  return { added, removed };
}

// The rows to show of a diff: its lines, with each long run of unchanged lines folded to context lines next to the
// changes around it. A folded part is a row {kind: 'fold', start, end, count} standing for ops[start..end); a fold
// whose start is in open shows its lines instead. A fold hides two lines at least. A run of more than cap removed (or
// added) lines shows its first cap lines and a row {kind: 'more', start, end, count} for the rest, which shows once
// its start is in open: version 1 of a long page is thousands of new lines.
export function foldDiff(ops, { context = 3, open = new Set(), cap = Infinity } = {}) {
  const rows = [];
  let index = 0;
  while (index < ops.length) {
    const kind = ops[index].kind;
    if (kind !== 'same') {
      let end = index;
      while (end < ops.length && ops[end].kind === kind) end++;
      const stop = end - index > cap && !open.has(index + cap) ? index + cap : end;
      for (let k = index; k < stop; k++) rows.push(ops[k]);
      if (stop < end) rows.push({ kind: 'more', start: stop, end, count: end - stop });
      index = end;
      continue;
    }
    let end = index;
    while (end < ops.length && ops[end].kind === 'same') end++;
    const start = index > 0 ? Math.min(index + context, end) : index;
    const stop = end < ops.length ? Math.max(end - context, start) : end;
    if (stop - start >= 2 && !open.has(start)) {
      for (let k = index; k < start; k++) rows.push(ops[k]);
      rows.push({ kind: 'fold', start, end: stop, count: stop - start });
      for (let k = stop; k < end; k++) rows.push(ops[k]);
    } else {
      for (let k = index; k < end; k++) rows.push(ops[k]);
    }
    index = end;
  }
  return rows;
}
