package logicgen

// pythonSample is the comparison script (scripts/podglad_porownanie.mjs) as it was written in Python, a sample of
// @logic annotations in Python.
const pythonSample = `"""The page that compares a change before and after: the same views on two running apps, side by side.

usage: uvx --with playwright==1.56.0 python scripts/podglad_porownanie.py CONFIG.json
CONFIG: {"slug": "...", "title": "...", "description": "...", "before": "http://127.0.0.1:8765",
         "after": "http://127.0.0.1:8790", "before_label": "...", "after_label": "...",
         "views": [{"title": "...", "note": "...", "path": "/?project=...", "width": 1440, "height": 900,
                    "theme": "light or dark", "path_before": "...", "path_after": "...",
                    "steps": [{"click": "css selector"}, {"wait": 500}, {"hover": "css"}, {"reload": true}]}]}
path_before and path_after take the place of path on one side, when the two apps hold the same thing under other ids.
Writes ~/tenetmap-views/podglad/<slug>/ (index.html and the shots) and the list of comparisons in
~/tenetmap-views/podglad/index.html. A step whose element is missing on one side is skipped there and noted.
"""
import html, json, os, sys, time
from playwright.sync_api import sync_playwright

SITE = os.environ.get('SITE', os.path.expanduser('~/tenetmap-views/podglad'))
STYLE = """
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
"""

# @logic fn shoot
def shoot(base, view, out, side='after'):
    missing = []
    with sync_playwright() as p:
        # @logic act "Start Chromium"
        b = p.chromium.launch()
        pg = b.new_page(viewport={'width': view.get('width', 1440), 'height': view.get('height', 900)},
                        device_scale_factor=2, locale='pl-PL')
        theme = view.get('theme', 'light')
        pg.add_init_script("try { localStorage.setItem('nav-collapsed', 'false'); localStorage.setItem('theme', '%s') } catch (e) {}" % theme)
        # @logic act "Open the view on this side"
        pg.goto(base + view.get('path_' + side, view['path'])); pg.wait_for_timeout(view.get('settle', 2000))
        # @logic loop "for each step of the view"
        for step in view.get('steps', []):
            # @logic if "a wait?" then=yes else=no
            if 'wait' in step:
                # @logic act "Wait"
                pg.wait_for_timeout(step['wait'])
                continue
            # @logic if "a reload?" then=yes else=no
            if step.get('reload'):
                # @logic act "Reload the page"
                pg.reload(); pg.wait_for_timeout(view.get('settle', 2000))
                continue
            kind, selector = next((k, v) for k, v in step.items() if k in ('click', 'hover'))
            el = pg.locator(selector).first
            # @logic if "is the element there?" then=no else=yes
            if not pg.locator(selector).count():
                # @logic act "Note the missing element"
                missing.append(selector)
                continue
            # @logic act "Click or hover"
            getattr(el, kind)(**({'position': step['position']} if 'position' in step else {}))
            pg.wait_for_timeout(step.get('then', 700))
        # @logic act "Take the screenshot"
        pg.screenshot(path=out)
        url = pg.url
        b.close()
    return url, missing

# @logic fn main start=comparison
def main():
    # @logic act "Read the configuration"
    cfg = json.load(open(sys.argv[1]))
    folder = os.path.join(SITE, cfg['slug'])
    os.makedirs(folder, exist_ok=True)
    blocks = []
    # @logic loop "for each view"
    for i, view in enumerate(cfg['views'], 1):
        sides = []
        # @logic loop "before and after"
        for side in ('before', 'after'):
            name = f'{i:02d}-{side}.png'
            # @logic call "Shoot one side" -> shoot
            url, missing = shoot(cfg[side], view, os.path.join(folder, name), side)
            label = cfg.get(side + '_label', side)
            miss = f'<div class="miss">Nie ma tu: {html.escape(", ".join(missing))}</div>' if missing else ''
            sides.append(f'<figure><figcaption><b>{html.escape(label)}</b> · <a href="{html.escape(url)}">{html.escape(url)}</a>{miss}</figcaption>'
                         f'<a href="{name}"><img src="{name}" alt="{html.escape(label + ": " + view["title"])}" loading="lazy"></a></figure>')
        blocks.append(f'<section><h2>{html.escape(view["title"])}</h2><p>{html.escape(view.get("note", ""))}</p>'
                      f'<div class="pair">{"".join(sides)}</div></section>')
    stamp = time.strftime('%Y-%m-%d %H:%M')
    page = (f'<!doctype html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">'
            f'<title>{html.escape(cfg["title"])}</title><style>{STYLE}</style></head><body><main>'
            f'<p><a href="../">Wszystkie porównania</a></p><h1>{html.escape(cfg["title"])}</h1><p>{html.escape(cfg.get("description", ""))}</p>'
            f'<p>Przed: <a href="{cfg["before"]}/">{html.escape(cfg.get("before_label", cfg["before"]))}</a> · '
            f'Po: <a href="{cfg["after"]}/">{html.escape(cfg.get("after_label", cfg["after"]))}</a> · zrzuty z {stamp}</p>'
            + ''.join(blocks) + '</main></body></html>')
    # @logic act "Write the comparison page"
    open(os.path.join(folder, 'index.html'), 'w').write(page)
    meta = {'slug': cfg['slug'], 'title': cfg['title'], 'description': cfg.get('description', ''), 'time': stamp}
    json.dump(meta, open(os.path.join(folder, 'meta.json'), 'w'), ensure_ascii=False)
    items = []
    # @logic loop "for each saved comparison"
    for d in sorted(os.listdir(SITE)):
        m = os.path.join(SITE, d, 'meta.json')
        # @logic act "Add it to the list"
        if os.path.exists(m):
            items.append(json.load(open(m)))
    items.sort(key=lambda x: x['time'], reverse=True)
    lis = ''.join(f'<li><a href="{html.escape(x["slug"])}/">{html.escape(x["title"])}</a> · {html.escape(x["time"])}<br>'
                  f'<span style="color:var(--muted)">{html.escape(x["description"])}</span></li>' for x in items)
    open(os.path.join(SITE, 'index.html'), 'w').write(
        f'<!doctype html><html lang="pl"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1">'
        f'<title>Podgląd zmian</title><style>{STYLE}</style></head><body><main><h1>Podgląd zmian przed wdrożeniem</h1>'
        f'<p>Każda zmiana interfejsu najpierw tu: przed (działająca aplikacja na 8765) i po (podgląd na 8790). Wdrożenie na 8765 dopiero po akceptacji.</p>'
        f'<p><a href="http://127.0.0.1:8790/">Podgląd na 8790</a> · <a href="http://127.0.0.1:8765/">Aplikacja na 8765</a></p>'
        f'<section><ul class="list">{lis}</ul></section></main></body></html>')
    # @logic end ok "Print the path of the page"
    print(os.path.join(folder, 'index.html'))

main()
`
