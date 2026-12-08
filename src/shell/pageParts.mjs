// The pure parts of the shared page parts (src/shell/Page.jsx). Tested in tests/pageParts.test.mjs.

// The tab a key moves to in a row of tabs, or -1 when the key is not one of the row's: ArrowRight and ArrowLeft go to
// the next and the previous tab and wrap round, Home and End go to the first and the last. index is the selected
// tab, -1 when none is (then ArrowRight goes to the first tab and ArrowLeft to the last).
export function nextTab(items, index, key) {
  const count = Array.isArray(items) ? items.length : 0;
  if (!count) return -1;
  if (key === 'Home') return 0;
  if (key === 'End') return count - 1;
  if (key === 'ArrowRight') return index < 0 ? 0 : (index + 1) % count;
  if (key === 'ArrowLeft') return index < 0 ? count - 1 : (index - 1 + count) % count;
  return -1;
}

// The tones of a chip; neutral is the default.
export const CHIP_TONES = ['neutral', 'accent', 'ok', 'warn', 'danger'];

// The tone a chip is drawn in: tone when it is one of CHIP_TONES, else neutral.
export function chipTone(tone) {
  return CHIP_TONES.includes(tone) ? tone : 'neutral';
}
