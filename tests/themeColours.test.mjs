import test from 'node:test';
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';

// The colours of the stylesheets against the two themes (data-theme on <html>): a literal colour has one value for
// both, so a light background or a dark text without a rule for the dark theme shows as a light patch or as text
// that cannot be read there. The theme's tokens (src/atlas/theme.css, src/shell/shell.css) have a value in each.
const read = (path) => readFileSync(new URL('../' + path, import.meta.url), 'utf8');
const sheets = ['src', ...readdirSync(new URL('../src', import.meta.url), { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => 'src/' + entry.name)]
  .flatMap((dir) => readdirSync(new URL('../' + dir, import.meta.url)).filter((name) => name.endsWith('.css')).map((name) => dir + '/' + name));
const LITERAL = /#[0-9a-f]{3,8}\b|rgba?\(|hsla?\(/i;
const DARK = /^(?::root|html)?\[data-theme=(?:'dark'|"dark")\]\s+/;

// The rules of a stylesheet, [{selectors, declarations: [[property, value]]}], without comments; the rules inside an
// @media block count as rules of the sheet.
function rules(css) {
  const text = css.replace(/\/\*[\s\S]*?\*\//g, '');
  return [...text.matchAll(/([^{}]+)\{([^{}]*)\}/g)].map(([, head, body]) => ({
    selectors: head.trim().split(',').map((selector) => selector.trim().replace(/\s+/g, ' ')),
    declarations: body.split(';').map((line) => line.split(':')).filter((pair) => pair.length > 1)
      .map(([property, ...value]) => [property.trim(), value.join(':').trim()]),
  }));
}

// The relative luminance of the literal colour in a value (#rgb, #rrggbb, rgb()), or null: for a value without one,
// and for a translucent or mixed colour, which tints what lies under it in either theme.
function luminance(value) {
  if (/color-mix\(|transparent/.test(value)) return null;
  let rgb = null;
  let match = value.match(/#([0-9a-f]{8}|[0-9a-f]{6}|[0-9a-f]{3})\b/i);
  if (match) {
    let hex = match[1];
    if (hex.length === 3) hex = [...hex].map((digit) => digit + digit).join('');
    if (hex.length === 8 && hex.slice(6).toLowerCase() !== 'ff') return null;
    rgb = [0, 2, 4].map((at) => parseInt(hex.slice(at, at + 2), 16));
  } else if ((match = value.match(/rgba?\(\s*(\d+)[\s,]+(\d+)[\s,]+(\d+)\s*(?:[,/]\s*([\d.]+)(%?))?\s*\)/i))) {
    if (match[4] !== undefined && parseFloat(match[4]) < (match[5] ? 100 : 1)) return null;
    rgb = match.slice(1, 4).map(Number);
  }
  if (!rgb) return null;
  const [r, g, b] = rgb.map((channel) => {
    const c = channel / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

test('the chips, the list icons and the danger buttons that showed light in the dark theme take tokens', () => {
  const sheet = rules(read('web/style.css'));
  const named = ['.status.approved', '.status.done', '.status.pending', '.status.review', '.status.changes_requested',
    '.status.in_progress', '.status.rejected', '.status.blocked', '.listicon', '.btn.danger'];
  for (const selector of named) {
    const found = sheet.filter((rule) => rule.selectors.includes(selector));
    assert.ok(found.length, selector);
    for (const rule of found) {
      for (const [property, value] of rule.declarations) assert.doesNotMatch(value, LITERAL, selector + ' ' + property);
    }
  }
});

test('no light background and no dark text without a rule for the dark theme', () => {
  // The canvas of an HTML artifact is the white of a page of its own, in both themes, as the artifact was made.
  const canvas = new Set(['.at-html-frame']);
  const found = [];
  for (const path of sheets) {
    const sheet = rules(read(path));
    const dark = new Set(sheet.flatMap((rule) => rule.selectors).filter((selector) => DARK.test(selector))
      .map((selector) => selector.replace(DARK, '')));
    for (const rule of sheet) {
      if (rule.selectors.every((selector) => DARK.test(selector))) continue;
      for (const [property, value] of rule.declarations) {
        const light = luminance(value);
        if (light === null) continue;
        const patch = /^(background(-color)?|border(-(top|right|bottom|left))?(-color)?)$/.test(property) && light > 0.5;
        // Under 4.5:1 against the dark surface (#151518).
        const unreadable = property === 'color' && light < 0.209;
        if (!patch && !unreadable) continue;
        for (const selector of rule.selectors) {
          if (!dark.has(selector) && !canvas.has(selector)) found.push(`${path}: ${selector} { ${property}: ${value} }`);
        }
      }
    }
  }
  assert.deepEqual(found, []);
});

test('text on the accent colour is the surface colour, as the accent turns light in the dark theme', () => {
  const found = [];
  for (const path of sheets) {
    for (const rule of rules(read(path))) {
      const values = Object.fromEntries(rule.declarations);
      if (!/^var\(--accent\)/.test(values.background || values['background-color'] || '')) continue;
      if (values.color && !/^var\(--surface\)/.test(values.color)) found.push(`${path}: ${rule.selectors.join(', ')}`);
    }
  }
  assert.deepEqual(found, []);
});

test('the dots of a status take the status tokens of both themes', () => {
  for (const path of ['src/team.css', 'src/taskTimeline.css']) {
    for (const rule of rules(read(path))) {
      if (!rule.selectors.some((selector) => /^\.(cu-dot|tl-dot|cu-event-dot)(\.[a-z_]+)?$/.test(selector))) continue;
      const background = Object.fromEntries(rule.declarations).background;
      if (background) assert.match(background, /^var\(--st-[a-z]+\)$/, path + ' ' + rule.selectors.join(', '));
    }
  }
});

test('the colours read tokens that the themes define', () => {
  assert.doesNotMatch(read('src/taskTimeline.css'), /var\(--danger[,)]/, 'no theme defines --danger');
  assert.doesNotMatch(read('src/inboxPage.css'), /var\(--border\)/, '--border belongs to the panels of the map');
});
