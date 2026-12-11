// Takes the screenshots of README.md (English, the project test-shop) and README.pl.md (Polish, sklep-testowy) from
// the demo of examples/demo. run.sh beside this file starts the demo and runs this in the image of the Dockerfile.
//
//   node shots.mjs [--url http://127.0.0.1:8811] [--data examples/demo/data.json] [--work .local/screenshots]
//                  [--lang en] [--only inbox,logic] [--scale 1] [--fonts any]
//
// Every screen of SCREENS is taken in both languages in the same state and frame. For each one it writes into the
// work folder <lang>/<name>.png as the browser gave it, <lang>/<name>.txt with the text the frame shows, which the
// check reads (check/main.go), and at scale 2 <lang>/<name>.webp, the file of the README: run.sh copies it to
// docs/images when every frame and check passed. It ends with an error when a screen does not show what its
// paragraph of the README describes (the `shows` of the screen), and lists the texts that the interface shortens.
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import { chromium } from 'playwright';
import sharp from 'sharp';
import { optionsOf, stop } from './options.mjs';

const VIEWPORT = { width: 1440, height: 900 };
// The files are 3/4 of the browser's pixels at scale 2: 2160 × 1350.
const IMAGE = { width: 2160, height: 1350 };
const TIMEZONE = 'Europe/Warsaw';
// The interface takes its language from the cookie. A date field is drawn by the browser itself in the language of
// the browser, which only the full Chromium (not the headless shell) takes from the environment.
const LANGUAGES = {
  en: { locale: 'en-US', system: 'en_US.UTF-8' },
  pl: { locale: 'pl-PL', system: 'pl_PL.UTF-8' },
};
// The fonts of the files in the repository: what the app's styles come to on Windows, where the two fonts the styles
// name first are not installed. With other fonts the texts have other widths, and more of them are shortened.
const FONTS = { drawn: ['Segoe UI', 'Consolas'], first: ['Inter', 'IBM Plex Mono'] };

const pick = (value, lang) => (value && typeof value === 'object' && 'pl' in value && 'en' in value ? value[lang] : value);

// What the screens need from the demo data: the project, and the ID the app gave the task with a ref (the tasks are
// created in the order of the file, so the third one is SHOP-3).
function shopOf(data, lang) {
  const key = pick(data.project.key, lang);
  const task = (ref) => {
    const index = data.tasks.findIndex((item) => item.ref === ref);
    if (index < 0) throw new Error(`no task "${ref}" in the demo data`);
    return { id: `${key}-${index + 1}`, ...data.tasks[index] };
  };
  // The scenario of the screens is the one the task with the plan is pinned to (w-place-order: place-order).
  const scenario = pick(task('discount').anchors[0], lang).replace(/^w-/, '');
  return { lang, project: pick(data.project.id, lang), plan: task('discount').id, draft: task('personal-data').id, scenario };
}

// The settings the interface keeps in the browser: the light theme, the board instead of the list on Tasks, the first
// group of the menu folded (so the whole menu fits the height of the frame).
const settings = (shop) => ({
  theme: 'light',
  'sidebar.groups': JSON.stringify({ workspace: true }),
  ['tasks.view.' + shop.project]: JSON.stringify({ layout: 'board' }),
});

// When the demo data of a project was loaded: the newest change of its tasks.
async function loadedAt(url, project) {
  const work = await fetch(`${url}/api/work`).then((answer) => answer.json(), () => null);
  const tasks = (work?.items ?? []).filter((item) => item.project.id === project);
  const times = tasks.map((item) => Date.parse(item.task.updated_at)).filter(Number.isFinite);
  if (!times.length) stop(`no tasks of the project ${project} at ${url}: start the demo first (examples/demo/start.sh)`);
  return Math.max(...times);
}

// Stops unless the browser will draw with the fonts of the files in the repository; with `any`, only says so.
function checkFonts(any) {
  const installed = execFileSync('fc-list', [':', 'family'], { encoding: 'utf8' }).split(/[\n,]/).map((name) => name.trim());
  const missing = FONTS.drawn.filter((font) => !installed.includes(font));
  const extra = FONTS.first.filter((font) => installed.includes(font));
  if (!missing.length && !extra.length) return;
  const found = [missing.length ? `no ${missing.join(' and ')}` : '', extra.length ? `${extra.join(' and ')} is here` : ''].filter(Boolean).join(', ');
  if (any) console.log(`other fonts than in the files of the repository (${found}): the texts have other widths`);
  else stop(`other fonts than in the files of the repository (${found}): name the folder with ${FONTS.drawn.join(' and ')} (FONTS of run.sh), or take the frames with the fonts that are here (--fonts any)`);
}

const FIT = '.scm-zoom button:has(.lucide-maximize-2)';
const NEXT_CHANGE = '.scm-src-walk button:last-child';
// The bar of the System: the scenario and the switches of the level and the view.
const BAR = ['.scm-bar .scm-pick', '.scm-bar .scm-segmented button'];

// Runs in the page. Scrolls the box around the first element of `anchor` to the first of `places` at which the bottom
// edge of the box cuts through no line of text and no control and leaves a little air under the last one; without
// such a place, to the one with the most air. A place is the distance from the top edge of the box to the element
// (from: 'top'), or how far to scroll on from where the box is (from: 'here').
function scrollClean({ anchor, places, from }) {
  const element = document.querySelector(anchor);
  let box = element.parentElement;
  while (box && !(box.scrollHeight > box.clientHeight + 1 && /auto|scroll/.test(getComputedStyle(box).overflowY))) box = box.parentElement;
  const start = box.scrollTop;
  const top = start + element.getBoundingClientRect().top - box.getBoundingClientRect().top;
  // The air between the last thing drawn whole and the bottom edge, or -1 when the edge cuts through something.
  const air = () => {
    const edge = box.getBoundingClientRect().bottom;
    const rects = [...box.querySelectorAll('button, input, textarea, select, circle')].map((control) => control.getBoundingClientRect());
    const range = document.createRange();
    const walker = document.createTreeWalker(box, NodeFilter.SHOW_TEXT);
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      if (!node.nodeValue.trim()) continue;
      range.selectNodeContents(node);
      rects.push(...range.getClientRects());
    }
    const seen = rects.filter((rect) => rect.height >= 1 && rect.top < edge - 1);
    if (seen.some((rect) => rect.bottom > edge + 1)) return -1;
    return Math.min(...seen.map((rect) => edge - rect.bottom));
  };
  const scrollTo = (place) => { box.scrollTop = from === 'top' ? top - place : start + place; };
  let best = { place: places[0], air: -2 };
  for (const place of places) {
    scrollTo(place);
    const room = air();
    if (room > best.air) best = { place, air: room };
    if (room >= 4) break;
  }
  scrollTo(best.place);
}

const upTo = (count) => Array.from({ length: count + 1 }, (_, index) => index);
// The task window scrolled so that the element of `anchor` is the first thing in it: `gaps` are the distances from
// the top edge to try, the nearest that leaves the bottom edge clean wins.
const scrollTaskTo = (page, anchor, gaps) => page.evaluate(scrollClean, { anchor, places: gaps, from: 'top' });

// The box of the first element of `selector` once it stands still: the canvas brings a chosen node into view by
// itself, a moment after the click.
async function atRest(page, selector) {
  let before = null;
  for (let tries = 0; tries < 50; tries += 1) {
    await page.waitForTimeout(100);
    const box = await page.locator(selector).first().boundingBox();
    if (before && box && ['x', 'y', 'width', 'height'].every((side) => Math.abs(box[side] - before[side]) < 0.5)) return box;
    before = box;
  }
  throw new Error(`${selector} keeps moving`);
}

// One turn of the wheel over `selector`: the canvas zooms in by a quarter around that element, which stays in place.
async function zoomInOn(page, selector) {
  const box = await atRest(page, selector);
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2);
  // The page gets the turn of the wheel divided by the scale of the screen, so the turn grows with the scale.
  await page.mouse.wheel(0, -150 * await page.evaluate(() => devicePixelRatio));
}

// The screens in the order of README.md. address: the query after ?project=…; panel: whether the System shows its
// panel on the right; icons: the menu collapsed to icons; steps: what a person does after the page opened; shows:
// what the paragraph of the README describes, as selectors whose elements must all lie whole inside the frame.
const SCREENS = [
  {
    // The System at the containers level, fitted to the window: the people, the containers and the external systems.
    name: 'system-map',
    address: () => 'page=system&level=containers',
    panel: false,
    ready: '.scm-map .scm-box',
    steps: async (page) => page.click(FIT),
    shows: [...BAR, '.scm-map .scm-person', '.scm-map .scm-cont', '.scm-map .scm-ext'],
  },
  {
    // Placing an order as a sequence between the containers, with the call from the website to the API as the
    // current step and its details in the panel.
    name: 'sequence',
    address: (shop) => `page=system&scenario=${shop.scenario}&level=containers&view=sequence&step=4`,
    panel: true,
    ready: '.scm-seq-row.on',
    // The diagram is longer than the frame: it moves on a little, so that the frame ends between two steps.
    steps: async (page) => page.evaluate(scrollClean, { anchor: '.scm-seq', places: upTo(30), from: 'here' }),
    shows: [...BAR, '.scm-seq-head .scm-lane', '.scm-msg.on', '.scm-panel-title'],
  },
  {
    // The Logic of the same scenario: the code of the task's branch against the task's plan. The second change is
    // the step the branch adds; choosing it opens its lines of code in the panel, and the wheel brings it closer.
    // The menu is collapsed to icons: beside the full menu the bar of the code level does not fit the frame, and the
    // Polish one loses the edge of its switches.
    name: 'logic',
    address: (shop) => `page=system&scenario=${shop.scenario}&level=code&view=logic&src=tasks:${shop.plan}&tv=diff`,
    panel: true,
    icons: true,
    ready: NEXT_CHANGE,
    steps: async (page) => {
      await page.click(NEXT_CHANGE);
      await page.click(NEXT_CHANGE);
      await page.waitForSelector('.scm-ln.d-added.picked');
      await zoomInOn(page, '.scm-ln.d-added.picked');
    },
    shows: [...BAR, '.scm-src-diff', '.scm-ln.d-changed', '.scm-ln.d-added.picked', '.scm-panel .scm-code'],
  },
  {
    // The task with a plan, from its labels down: the element it is pinned to, its repository and branch, the Logic
    // from the branch that waits for a decision, the head of the approved plan, the agent's work log beside them.
    name: 'task-plan',
    address: (shop) => `page=board&task=${shop.plan}`,
    ready: '.taskmain .tld',
    // The rows of the fields stand 4 pixels apart, so a larger gap would show the edge of the row above.
    steps: async (page) => scrollTaskTo(page, '.taskmain .cu-labels-wrap', [4, 3, 2, 1]),
    shows: ['.taskmain .cu-anchors-wrap', '.taskmain .cu-prop-val.taskcode', '.taskmain .tld .sys-draft-decide .btn.primary',
      '.taskmain .tld + .tld .tld-head', '.taskside-feed'],
  },
  {
    // The task with an agent's draft of the assumptions: the changes field by field, and the decision with the
    // separate confirmation that the binding assumptions change.
    name: 'draft-review',
    address: (shop) => `page=board&task=${shop.draft}`,
    ready: '.taskmain .tld',
    steps: async (page) => scrollTaskTo(page, '.taskmain .tld', [12, 11, 10, 9, 8, 7, 6, 5, 4, 13]),
    shows: ['.taskmain .tld .sys-changes', '.taskmain .tld .sys-draft-decide input[type=checkbox]', '.taskmain .tld .sys-draft-decide .btn.primary'],
  },
  {
    // The assumptions of the project, of two services and of a step.
    name: 'assumptions',
    address: () => 'page=assumptions',
    ready: '.sys-asrow',
    shows: ['.sys-asgroup-head', '.sys-asrow'],
  },
  {
    // The board of the active tasks (settings() chooses the board over the list).
    name: 'task-board',
    address: () => 'page=board',
    ready: '.tv-card',
    shows: ['.tv-card'],
  },
  {
    // The inbox of the project: a new task, a draft, a question from an agent and a result.
    name: 'inbox',
    address: () => 'page=inbox',
    ready: '.inbox-row',
    shows: ['.inbox-row.triage', '.inbox-row.draft', '.inbox-row.question', '.inbox-row.result'],
  },
];

// Runs in the page. What a person sees in the frame: `text`, one piece per line from the top (the text nodes drawn
// inside the window and inside every scrolled box around them, then what the fields show); `shortened`, the texts
// that the styles end with an ellipsis; `halved`, the texts that an edge of the frame or of a scrolled box cuts
// through. What lies under an open window (a dialog) is left out.
function readFrame() {
  const dialog = document.querySelector('dialog[open]');
  const cover = dialog?.getBoundingClientRect();
  // The part of a rectangle that is drawn, or null.
  const clipped = (rect, element) => {
    let box = { left: Math.max(rect.left, 0), top: Math.max(rect.top, 0), right: Math.min(rect.right, innerWidth), bottom: Math.min(rect.bottom, innerHeight) };
    for (let parent = element; parent && parent !== document.documentElement; parent = parent.parentElement) {
      const style = getComputedStyle(parent);
      if (style.overflowX === 'visible' && style.overflowY === 'visible') continue;
      const clip = parent.getBoundingClientRect();
      box = { left: Math.max(box.left, clip.left), top: Math.max(box.top, clip.top), right: Math.min(box.right, clip.right), bottom: Math.min(box.bottom, clip.bottom) };
    }
    if (box.right - box.left < 1 || box.bottom - box.top < 1) return null;
    const x = (box.left + box.right) / 2;
    const y = (box.top + box.bottom) / 2;
    const covered = cover && !dialog.contains(element) && x > cover.left && x < cover.right && y > cover.top && y < cover.bottom;
    return covered ? null : box;
  };
  const drawn = (element) => element.checkVisibility({ opacityProperty: true, visibilityProperty: true, contentVisibilityAuto: true });
  const words = (text) => String(text ?? '').replace(/\s+/g, ' ').trim();

  const pieces = [];
  const halved = new Set();
  const add = (text, rects, element) => {
    if (!words(text) || !drawn(element)) return;
    const boxes = rects.filter((rect) => rect.width >= 1 && rect.height >= 1).map((rect) => [rect, clipped(rect, element)]).filter(([, box]) => box);
    if (!boxes.length) return;
    pieces.push({ top: boxes[0][1].top, left: boxes[0][1].left, text: words(text) });
    // An edge that takes less than a quarter of a line's height takes only the space around the letters.
    if (boxes.some(([rect, box]) => box.bottom - box.top < rect.height * 0.75 || box.right - box.left < rect.width - 2)) halved.add(words(text));
  };
  const range = document.createRange();
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    const parent = node.parentElement;
    if (!parent || parent.closest('script, style, noscript, title, desc, option')) continue;
    range.selectNodeContents(node);
    add(node.nodeValue, [...range.getClientRects()], parent);
  }
  for (const field of document.querySelectorAll('input, textarea, select')) {
    if (['hidden', 'checkbox', 'radio'].includes(field.type)) continue;
    const text = field.tagName === 'SELECT' ? field.selectedOptions[0]?.textContent : field.value || field.placeholder;
    add(text, [field.getBoundingClientRect()], field);
  }
  pieces.sort((a, b) => Math.round(a.top / 6) - Math.round(b.top / 6) || a.left - b.left);

  const shortened = new Set();
  for (const element of document.querySelectorAll('body *')) {
    const style = getComputedStyle(element);
    const ellipsis = style.textOverflow === 'ellipsis' && element.scrollWidth > element.clientWidth + 1;
    const clamp = style.webkitLineClamp !== 'none' && element.scrollHeight > element.clientHeight + 1;
    if ((ellipsis || clamp) && words(element.textContent) && drawn(element) && clipped(element.getBoundingClientRect(), element)) {
      shortened.add(words(element.textContent));
    }
  }
  return { text: pieces.map((piece) => piece.text).join('\n'), shortened: [...shortened], halved: [...halved].filter((text) => !shortened.has(text)) };
}

// Runs in the page. Why the elements of a selector are not all whole inside the window and inside every scrolled box
// around them, or '' when they are.
function cutByFrame(selector) {
  const elements = [...document.querySelectorAll(selector)];
  if (!elements.length) return 'is not on the page';
  for (const element of elements) {
    const rect = element.getBoundingClientRect();
    if (rect.width < 1 || rect.height < 1) return 'has no size';
    let box = { left: 0, top: 0, right: innerWidth, bottom: innerHeight };
    for (let parent = element.parentElement; parent && parent !== document.documentElement; parent = parent.parentElement) {
      const style = getComputedStyle(parent);
      if (style.overflowX === 'visible' && style.overflowY === 'visible') continue;
      const clip = parent.getBoundingClientRect();
      box = { left: Math.max(box.left, clip.left), top: Math.max(box.top, clip.top), right: Math.min(box.right, clip.right), bottom: Math.min(box.bottom, clip.bottom) };
    }
    if (rect.left < box.left - 0.5 || rect.top < box.top - 0.5 || rect.right > box.right + 0.5 || rect.bottom > box.bottom + 0.5) {
      return `is cut by the frame (${Math.round(rect.left)}, ${Math.round(rect.top)} to ${Math.round(rect.right)}, ${Math.round(rect.bottom)})`;
    }
  }
  return '';
}

async function take(context, shop, screen, options) {
  const page = await context.newPage();
  const errors = [];
  page.on('pageerror', (error) => errors.push(String(error)));
  await page.addInitScript(({ panel, icons }) => {
    localStorage.setItem('tenetmap.scenarioMap.layout', JSON.stringify({ panel }));
    localStorage.setItem('sidebar-compact', String(icons));
  }, { panel: screen.panel ?? true, icons: screen.icons ?? false });
  await page.goto(`${options.url}/?project=${shop.project}&${screen.address(shop)}`, { waitUntil: 'networkidle' });
  await page.waitForSelector(screen.ready, { state: 'visible' });
  await page.evaluate(() => document.fonts.ready);
  await page.waitForTimeout(800);
  if (screen.steps) {
    await screen.steps(page, shop);
    await page.waitForTimeout(800);
  }
  // The pointer goes to the corner and nothing keeps the focus, so nothing is drawn as hovered or focused.
  await page.mouse.move(0, 0);
  await page.evaluate(() => document.activeElement?.blur?.());
  await page.waitForTimeout(300);

  const problems = errors.map((error) => `error on the page: ${error}`);
  for (const selector of screen.shows) {
    const problem = await page.evaluate(cutByFrame, selector);
    if (problem) problems.push(`${selector} ${problem}`);
  }
  const work = path.join(options.work, shop.lang);
  fs.mkdirSync(work, { recursive: true });
  const png = path.join(work, screen.name + '.png');
  await page.screenshot({ path: png, animations: 'disabled', caret: 'hide' });
  const frame = await page.evaluate(readFrame);
  fs.writeFileSync(path.join(work, screen.name + '.txt'), frame.text + '\n');
  // Only a screenshot at the full scale becomes a file of the README.
  if (options.scale === 2) {
    await sharp(png).resize(IMAGE.width, IMAGE.height, { kernel: 'lanczos3' }).webp({ quality: 82, effort: 6 })
      .toFile(path.join(work, screen.name + '.webp'));
  }
  await page.close();
  return { problems, shortened: frame.shortened, halved: frame.halved };
}

async function main() {
  const options = optionsOf(process.argv.slice(2), {
    url: 'http://127.0.0.1:8811', data: 'examples/demo/data.json', work: '.local/screenshots', lang: 'en,pl', only: '', scale: '2', fonts: 'windows',
  });
  options.url = options.url.replace(/\/$/, '');
  options.scale = Number(options.scale);
  if (![1, 2].includes(options.scale)) stop('--scale is 1 (a trial, only the PNG files) or 2 (the files of the README)');
  if (!['windows', 'any'].includes(options.fonts)) stop('--fonts is windows (Segoe UI and Consolas, as in the files of the repository) or any');
  const languages = options.lang.split(',');
  const names = options.only ? options.only.split(',') : SCREENS.map((screen) => screen.name);
  const unknown = [...languages.filter((lang) => !LANGUAGES[lang]), ...names.filter((name) => !SCREENS.some((screen) => screen.name === name))];
  if (unknown.length) {
    stop(`unknown ${unknown.join(', ')}: --lang takes ${Object.keys(LANGUAGES).join(', ')} and --only takes ${SCREENS.map((screen) => screen.name).join(', ')}`);
  }
  const screens = SCREENS.filter((screen) => names.includes(screen.name));
  checkFonts(options.fonts === 'any');
  const data = JSON.parse(fs.readFileSync(options.data, 'utf8'));
  const shops = [];
  for (const lang of languages) {
    const shop = shopOf(data, lang);
    // The browser's clock is frozen five seconds after the demo data of the project was loaded, so the times that a
    // frame counts from now ("a moment ago") are the same in both languages and on every run.
    shops.push({ ...shop, now: new Date((await loadedAt(options.url, shop.project)) + 5_000) });
  }

  let failed = 0;
  for (const shop of shops) {
    const { lang } = shop;
    const { locale, system } = LANGUAGES[lang];
    const browser = await chromium.launch({
      channel: 'chromium',
      args: ['--lang=' + locale],
      env: { ...process.env, LANG: system, LC_ALL: system, LANGUAGE: lang },
    });
    const context = await browser.newContext({
      viewport: VIEWPORT, deviceScaleFactor: options.scale, locale, timezoneId: TIMEZONE, colorScheme: 'light',
    });
    await context.clock.setFixedTime(shop.now);
    await context.addCookies([{ name: 'tenetmap_lang', value: lang, url: options.url }]);
    await context.addInitScript((kept) => {
      for (const [key, value] of Object.entries(kept)) localStorage.setItem(key, value);
    }, settings(shop));
    for (const screen of screens) {
      const { problems, shortened, halved } = await take(context, shop, screen, options);
      console.log(`${lang}/${screen.name}${problems.length ? '' : ' ok'}`);
      for (const problem of problems) console.log('  ' + problem);
      for (const text of shortened) console.log('  shortened with an ellipsis: ' + text);
      for (const text of halved) console.log('  cut by an edge: ' + text);
      failed += problems.length;
    }
    await browser.close();
  }
  if (failed) {
    console.error(`${failed} problem(s): a screen does not show what the README describes`);
    process.exit(1);
  }
}

await main();
