// Text written in Markdown (a task's description, criteria, result, comments…) is laid out by its paragraphs and
// lists, so the box that holds it keeps white-space: normal. A rule of another sheet that sets white-space: pre-wrap on
// the same box puts an empty line between every paragraph and point. Which of two rules of the same weight wins
// depends on the order esbuild puts the sheets in app.css, and that order follows the imports, so a test of the source
// alone does not see it: this one builds app.css as the app does and works out the cascade for every Markdown box.
import assert from 'node:assert/strict';
import { readdirSync, readFileSync } from 'node:fs';
import { join } from 'node:path';
import test from 'node:test';
import { fileURLToPath } from 'node:url';
import { build } from 'esbuild';

const root = fileURLToPath(new URL('..', import.meta.url));

async function appCss() {
  const out = await build({
    entryPoints: [join(root, 'src/app.jsx')],
    bundle: true,
    splitting: true,
    format: 'esm',
    outdir: join(root, 'web-test-out'),
    entryNames: '[name]',
    chunkNames: 'chunks/[name]-[hash]',
    write: false,
    logLevel: 'silent',
  });
  return out.outputFiles.filter((f) => f.path.endsWith('.css')).map((f) => f.text).join('\n');
}

// Every rule of the sheet with its selectors and declarations, in order; rules inside @media and @supports count,
// as they can apply.
function rulesOf(css) {
  const rules = [];
  const text = css.replace(/\/\*[\s\S]*?\*\//g, '');
  const re = /([^{}]+)\{([^{}]*)\}/g;
  for (let m = re.exec(text); m; m = re.exec(text)) {
    const head = m[1].trim().replace(/^@(media|supports|container)[^{]*\{?/, '').trim();
    if (!head || head.startsWith('@') || /^(from|to|\d+%)/.test(head)) continue;
    rules.push({ selectors: head.split(',').map((s) => s.trim()).filter(Boolean), body: m[2] });
  }
  return rules;
}

function whiteSpace(body) {
  const m = /(?:^|;)\s*white-space\s*:\s*([^;!]+)/.exec(body);
  return m ? m[1].trim() : null;
}

// The specificity of a selector made of classes, types and descendant or child combinators; null for anything else,
// which no rule here needs.
function specificity(selector) {
  const parts = selector.split(/\s*[\s>+~]\s*/).filter(Boolean);
  let classes = 0;
  let types = 0;
  for (const part of parts) {
    if (!/^([a-z][\w-]*)?(\.[\w-]+)*$/i.test(part)) return null;
    classes += (part.match(/\./g) || []).length;
    if (/^[a-z]/i.test(part)) types += 1;
  }
  return [classes, types];
}

// Whether the last part of the selector can be the box itself: a div with the classes given. The parts before it are
// taken to match, as somewhere in the app they can.
function targets(selector, classes) {
  const last = selector.split(/\s*[\s>+~]\s*/).filter(Boolean).at(-1);
  if (!/^(div)?(\.[\w-]+)+$/.test(last)) return false;
  return last.split('.').slice(1).every((c) => classes.has(c));
}

function wins(a, b) {
  if (a.spec[0] !== b.spec[0]) return a.spec[0] > b.spec[0];
  if (a.spec[1] !== b.spec[1]) return a.spec[1] > b.spec[1];
  return a.order > b.order;
}

// The classes each Markdown box of the app gets: md and what its className says.
function markdownBoxes() {
  const boxes = new Set();
  const walk = (dir) => {
    for (const entry of readdirSync(dir, { withFileTypes: true })) {
      const path = join(dir, entry.name);
      if (entry.isDirectory()) walk(path);
      else if (/\.jsx$/.test(entry.name)) {
        for (const m of readFileSync(path, 'utf8').matchAll(/<Markdown\s+className="([^"]+)"/g)) boxes.add(m[1]);
      }
    }
  };
  walk(join(root, 'src'));
  return [...boxes].map((names) => new Set(['md', ...names.split(/\s+/)]));
}

test('every box of Markdown text keeps white-space: normal whatever order the sheets are built in', async () => {
  const rules = rulesOf(await appCss());
  const boxes = markdownBoxes();
  assert.ok(boxes.some((b) => b.has('tasktext')), 'the task window shows its description as Markdown');
  for (const classes of boxes) {
    let winner = null;
    rules.forEach((rule, order) => {
      const value = whiteSpace(rule.body);
      if (!value) return;
      for (const selector of rule.selectors) {
        const spec = specificity(selector);
        if (!spec || !targets(selector, classes)) continue;
        const candidate = { selector, value, spec, order };
        if (!winner || wins(candidate, winner)) winner = candidate;
      }
    });
    assert.ok(winner, `no rule sets white-space on .${[...classes].join('.')}`);
    assert.equal(
      winner.value,
      'normal',
      `.${[...classes].join('.')} gets white-space: ${winner.value} from "${winner.selector}", so its paragraphs and points get empty lines between them`,
    );
  }
});
