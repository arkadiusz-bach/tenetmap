// The largest size of type, in map units, at which a name fits a box in a few lines. The map uses it for
// names that must stay inside their box at any distance: the name of an area seen from far away, and the
// name of a collapsed group. Words never break, so the longest word sets the limit of a narrow box.
const LEADING = 1.15;
// Type is cut a little smaller than the measure allows, for the rounding of the page.
const SAFETY = 0.96;

// Without a page to measure in, a letter of bold type is about six tenths of the size of type wide.
export const estimateWidth = (text) => (text === ' ' ? 0.3 : text.length * 0.6);

// The narrowest that `count` lines of these words can be: the widest line of their best split.
function narrowest(widths, space, count, from = 0) {
  if (count === 1) {
    let line = 0;
    for (let i = from; i < widths.length; i++) line += widths[i] + (i > from ? space : 0);
    return line;
  }
  let best = Infinity,
    line = 0;
  // Every later line needs a word of its own.
  for (let end = from; end < widths.length - (count - 1); end++) {
    line += widths[end] + (end > from ? space : 0);
    if (line >= best) break;
    best = Math.min(best, Math.max(line, narrowest(widths, space, count - 1, end + 1)));
  }
  return best;
}

// `measure` gives the width of a text as a part of the size of type.
export function fitType(label, width, height, maxLines = 3, measure = estimateWidth) {
  const words = String(label || '').trim().split(/\s+/).filter(Boolean);
  if (!words.length || width <= 0 || height <= 0) return 0;
  const widths = words.map(measure),
    space = measure(' ');
  let best = 0;
  for (let lines = 1; lines <= Math.min(maxLines, words.length); lines++) {
    best = Math.max(best, Math.min(width / narrowest(widths, space, lines), height / (lines * LEADING)));
  }
  return Math.floor(best * SAFETY * 10) / 10;
}
