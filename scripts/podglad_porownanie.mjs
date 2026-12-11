// The page that compares a change before and after: the same views on two running apps, side by side.
//
// usage: sh scripts/podglad_porownanie.sh CONFIG.json   (runs this file with Playwright in a container)
// CONFIG: {"slug": "...", "title": "...", "description": "...", "before": "http://127.0.0.1:8765",
//          "after": "http://127.0.0.1:8790", "before_label": "...", "after_label": "...",
//          "views": [{"title": "...", "note": "...", "path": "/?project=...", "width": 1440, "height": 900,
//                     "theme": "light or dark", "path_before": "...", "path_after": "...",
//                     "steps": [{"click": "css selector"}, {"wait": 500}, {"hover": "css"}, {"reload": true}]}]}
// path_before and path_after take the place of path on one side, when the two apps hold the same thing under other
// ids. Writes SITE/<slug>/ (index.html and the shots) and the list of comparisons in SITE/index.html, where SITE is
// ~/tenetmap-views/podglad unless the environment says otherwise. A step whose element is missing on one side is
// skipped there and noted.
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { chromium } from 'playwright';

const SITE = process.env.SITE || path.join(os.homedir(), 'tenetmap-views', 'podglad');
const STYLE = `
:root { --bg: #f6f7f9; --card: #fff; --ink: #18212f; --muted: #5b6676; --line: #dde2e8; --accent: #2f5bd3; }
@media (prefers-color-scheme: dark) { :root { --bg: #11151b; --card: #1a2029; --ink: #e8edf3; --muted: #9aa6b5; --line: #2c3440; --accent: #8fb0ff; } }
* { box-sizing: border-box; }
body { margin: 0; background: var(--bg); color: var(--ink); font: 15px/1.5 system-ui, sans-serif; }
main { max-width: 1500px; margin: 0 auto; padding: 24px 16px 60px; }
h1 { font-size: 24px; margin: 0 0 6px; } h2 { font-size: 18px; margin: 0 0 4px; }
p { margin: 0 0 10px; color: var(--muted); max-width: 90ch; }
a { color: var(--accent); }
section { background: var(--card); border: 1px solid var(--line); border-radius: 10px; padding: 16px; margin: 18px 0; }
.pair { display: grid; grid-template-columns: repeat(auto-fit, minmax(320px, 1fr)); gap: 14px; margin-top: 10px; }
figure { margin: 0; } figcaption { font-size: 13px; color: var(--muted); margin-bottom: 6px; }
figure img { width: 100%; height: auto; border: 1px solid var(--line); border-radius: 6px; display: block; }
.miss { font-size: 12px; color: #b45309; }
ul.list li { margin: 6px 0; }
`;

const esc = (s) => String(s).replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
  .replace(/"/g, '&quot;').replace(/'/g, '&#x27;');
const pad = (n) => String(n).padStart(2, '0');

// @logic fn shoot
async function shoot(base, view, out, side = 'after') {
  const missing = [];
  // @logic act "Start Chromium"
  const b = await chromium.launch();
  const pg = await b.newPage({ viewport: { width: view.width ?? 1440, height: view.height ?? 900 },
    deviceScaleFactor: 2, locale: 'pl-PL' });
  const theme = view.theme ?? 'light';
  await pg.addInitScript(`try { localStorage.setItem('nav-collapsed', 'false'); localStorage.setItem('theme', '${theme}') } catch (e) {}`);
  // @logic act "Open the view on this side"
  await pg.goto(base + (view['path_' + side] ?? view.path)); await pg.waitForTimeout(view.settle ?? 2000);
  // @logic loop "for each step of the view"
  for (const step of view.steps ?? []) {
    // @logic if "a wait?" then=yes else=no
    if ('wait' in step) {
      // @logic act "Wait"
      await pg.waitForTimeout(step.wait);
      continue;
    }
    // @logic if "a reload?" then=yes else=no
    if (step.reload) {
      // @logic act "Reload the page"
      await pg.reload(); await pg.waitForTimeout(view.settle ?? 2000);
      continue;
    }
    const kind = Object.keys(step).find((k) => k === 'click' || k === 'hover');
    const selector = step[kind];
    const el = pg.locator(selector).first();
    // @logic if "is the element there?" then=no else=yes
    if (!(await pg.locator(selector).count())) {
      // @logic act "Note the missing element"
      missing.push(selector);
      continue;
    }
    // @logic act "Click or hover"
    await el[kind]('position' in step ? { position: step.position } : {});
    await pg.waitForTimeout(step.then ?? 700);
  }
  // @logic act "Take the screenshot"
  await pg.screenshot({ path: out });
  const url = pg.url();
  await b.close();
  return { url, missing };
}

// @logic fn main start=comparison
async function main() {
  // @logic act "Read the configuration"
  const cfg = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
  const folder = path.join(SITE, cfg.slug);
  fs.mkdirSync(folder, { recursive: true });
  const blocks = [];
  // @logic loop "for each view"
  for (const [index, view] of cfg.views.entries()) {
    const sides = [];
    // @logic loop "before and after"
    for (const side of ['before', 'after']) {
      const name = `${pad(index + 1)}-${side}.png`;
      // @logic call "Shoot one side" -> shoot
      const { url, missing } = await shoot(cfg[side], view, path.join(folder, name), side);
      const label = cfg[side + '_label'] ?? side;
      const miss = missing.length ? `<div class="miss">Nie ma tu: ${esc(missing.join(', '))}</div>` : '';
      sides.push(`<figure><figcaption><b>${esc(label)}</b> · <a href="${esc(url)}">${esc(url)}</a>${miss}</figcaption>`
        + `<a href="${name}"><img src="${name}" alt="${esc(label + ': ' + view.title)}" loading="lazy"></a></figure>`);
    }
    blocks.push(`<section><h2>${esc(view.title)}</h2><p>${esc(view.note ?? '')}</p>`
      + `<div class="pair">${sides.join('')}</div></section>`);
  }
  const now = new Date();
  const stamp = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ${pad(now.getHours())}:${pad(now.getMinutes())}`;
  const page = '<!doctype html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">'
    + `<title>${esc(cfg.title)}</title><style>${STYLE}</style></head><body><main>`
    + `<p><a href="../">Wszystkie porównania</a></p><h1>${esc(cfg.title)}</h1><p>${esc(cfg.description ?? '')}</p>`
    + `<p>Przed: <a href="${cfg.before}/">${esc(cfg.before_label ?? cfg.before)}</a> · `
    + `Po: <a href="${cfg.after}/">${esc(cfg.after_label ?? cfg.after)}</a> · zrzuty z ${stamp}</p>`
    + blocks.join('') + '</main></body></html>';
  // @logic act "Write the comparison page"
  fs.writeFileSync(path.join(folder, 'index.html'), page);
  const meta = { slug: cfg.slug, title: cfg.title, description: cfg.description ?? '', time: stamp };
  fs.writeFileSync(path.join(folder, 'meta.json'), JSON.stringify(meta));
  const items = [];
  // @logic loop "for each saved comparison"
  for (const d of fs.readdirSync(SITE).sort()) {
    const m = path.join(SITE, d, 'meta.json');
    // @logic act "Add it to the list"
    if (fs.existsSync(m)) items.push(JSON.parse(fs.readFileSync(m, 'utf8')));
  }
  items.sort((x, y) => (x.time < y.time ? 1 : x.time > y.time ? -1 : 0));
  const lis = items.map((x) => `<li><a href="${esc(x.slug)}/">${esc(x.title)}</a> · ${esc(x.time)}<br>`
    + `<span style="color:var(--muted)">${esc(x.description)}</span></li>`).join('');
  fs.writeFileSync(path.join(SITE, 'index.html'),
    '<!doctype html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">'
    + `<title>Podgląd zmian</title><style>${STYLE}</style></head><body><main><h1>Podgląd zmian przed wdrożeniem</h1>`
    + '<p>Każda zmiana interfejsu najpierw tu: przed (działająca aplikacja na 8765) i po (podgląd na 8790). Wdrożenie na 8765 dopiero po akceptacji.</p>'
    + '<p><a href="http://127.0.0.1:8790/">Podgląd na 8790</a> · <a href="http://127.0.0.1:8765/">Aplikacja na 8765</a></p>'
    + `<section><ul class="list">${lis}</ul></section></main></body></html>`);
  // @logic end ok "Print the path of the page"
  console.log(path.join(folder, 'index.html'));
}

await main();
