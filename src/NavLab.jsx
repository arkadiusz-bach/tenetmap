import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ArrowLeft, ChevronDown, ChevronRight, PanelRightOpen, X } from 'lucide-react';
import { t } from './i18n.mjs';
import Markdown from './Markdown.jsx';
import { describe, functionMessages, isProgram, leadText, stepAddress, threadsOf } from './system.mjs';
import { NAV_VARIANTS, navLevels, navParent, navTree } from './navLab.mjs';
import './navlab.css';

// Three prototypes of moving between the diagrams of the System (task T-32), shown instead of the usual pages
// while one is switched on (?nav=a|b|c, kept for this browser). The owner picks one; the others go away.
//   A: one canvas that zooms into the clicked block, with crumbs and a back button over it.
//   B: everything on one page, each service unfolding in place into threads, functions and steps.
//   C: the tree of the System on the left, the diagram of the chosen element on the right, a preview on hover.

const STATE = { kod: t('in the code'), plan: t('from the plan'), zal: t('assumed'), brak: t('not in the code') };
const stateName = (v) => STATE[v] || STATE.zal;

// Read once when the bundle loads, before the app rewrites the address and drops ?nav.
const KEPT = (() => {
  try {
    const asked = new URLSearchParams(location.search).get('nav');
    if (asked === 'off') localStorage.removeItem('tenetmap.system.nav');
    else if (NAV_VARIANTS.includes(asked)) localStorage.setItem('tenetmap.system.nav', asked);
    const kept = localStorage.getItem('tenetmap.system.nav');
    return NAV_VARIANTS.includes(kept) ? kept : null;
  } catch {
    return null;
  }
})();

export const readNavVariant = () => KEPT;

function setNavVariant(v) {
  try {
    if (v) localStorage.setItem('tenetmap.system.nav', v);
    else localStorage.removeItem('tenetmap.system.nav');
  } catch {
    // the choice lasts until the page is reloaded
  }
  const q = new URLSearchParams(location.search);
  q.delete('nav');
  history.replaceState(history.state, '', location.pathname + (q.toString() ? '?' + q : '') + location.hash);
  location.reload();
}

/** The strip that names the prototype and switches between A, B, C and the usual pages. */
function Switch({ variant }) {
  const names = { a: t('A · zoom in one canvas'), b: t('B · unfold in place'), c: t('C · tree and diagram'), d: t('D · tree and zoom') };
  return (
    <div className="nl-switch" role="group" aria-label={t('Prototypes of moving between diagrams')}>
      <span>{t('Prototype (T-32)')}</span>
      {NAV_VARIANTS.map((v) => (
        <button key={v} type="button" className={'btn small' + (v === variant ? ' active' : '')} onClick={() => setNavVariant(v)}>
          {names[v]}
        </button>
      ))}
      <button type="button" className="btn small" onClick={() => setNavVariant(null)}>{t('Usual pages')}</button>
    </div>
  );
}

/** A step, described where it is shown: state, the text in Markdown, its calls, the way to the next one. */
function StepCard({ ix, address, onGo, onDetails, onClose }) {
  const d = describe(ix, address);
  if (!d) return null;
  const f = d.fn;
  const calls = functionMessages(f, d.number);
  return (
    <aside className="nl-card" aria-label={d.title}>
      <header>
        <small>{t('Step {number} of {count}', { number: d.number, count: d.of })} · {stateName(d.v)}</small>
        <h3>{d.title}</h3>
        {onClose && (
          <button type="button" className="btn small nl-x" aria-label={t('Close')} onClick={onClose}><X size={14} /></button>
        )}
      </header>
      <div className="nl-card-body">
        <Markdown className="sys-md">{d.text}</Markdown>
        {calls.length > 0 && (
          <>
            <h4>{t('Calls of the step')}</h4>
            <ol className="nl-calls">
              {calls.map((q, i) => (
                <li key={i}>
                  <b>{ix.participants[q.from]?.n || q.from}</b> → <b>{ix.participants[q.to]?.n || q.to}</b>: {q.label}
                </li>
              ))}
            </ol>
          </>
        )}
      </div>
      <footer>
        {d.number > 1 && <button type="button" className="btn small" onClick={() => onGo(stepAddress(f, d.number - 2))}>← {t('Step {number}', { number: d.number - 1 })}</button>}
        {d.number < d.of && <button type="button" className="btn small" onClick={() => onGo(stepAddress(f, d.number))}>{t('Step {number}', { number: d.number + 1 })} →</button>}
        {onDetails && <button type="button" className="btn small" onClick={() => onDetails(address)}><PanelRightOpen size={14} /> {t('Details and tasks')}</button>}
      </footer>
    </aside>
  );
}

/** The diagram of one level: the overview, a service, or a function (with a step lit). */
function LevelDiagram({ ix, parts, route, ctx }) {
  const { Overview, ServiceDiagram, Activity } = parts;
  if (route.startsWith('u-')) {
    const s = ix.service.get(route.slice(2));
    return s ? <ServiceDiagram ix={ix} s={s} ctx={ctx} /> : null;
  }
  if (route.startsWith('f-') || route.startsWith('k-')) {
    const d = describe(ix, route);
    const f = route.startsWith('f-') ? ix.fn.get(route.slice(2)) : d?.fn;
    return f ? <Activity ix={ix} f={f} focus={route.startsWith('k-') ? d.number : 0} ctx={ctx} /> : null;
  }
  return <Overview ix={ix} ctx={ctx} />;
}

const drillable = (ix, address) =>
  (address.startsWith('u-') && isProgram(ix.service.get(address.slice(2))) && threadsOf(ix.service.get(address.slice(2))).length > 0) ||
  address.startsWith('f-') || address.startsWith('k-');

const name = (l) => (l.address === 'overview' ? t('Overview of services') : l.title);

function Crumbs({ ix, route, onGo }) {
  const levels = navLevels(ix, route);
  return (
    <nav className="nl-crumbs" aria-label={t('Where you are')}>
      <button type="button" className="btn small" disabled={levels.length < 2} onClick={() => onGo(navParent(ix, route))}
        title={t('One level up (Esc)')}>
        <ArrowLeft size={14} /> {t('Back')}
      </button>
      {levels.map((l, i) => (
        <React.Fragment key={l.address}>
          {i > 0 && <ChevronRight size={14} className="nl-sep" />}
          {i < levels.length - 1 ? <a href={'#' + l.address} onClick={(ev) => { ev.preventDefault(); onGo(l.address); }}>{name(l)}</a> : <b>{name(l)}</b>}
        </React.Fragment>
      ))}
    </nav>
  );
}

// The zoom of A and D: a click on a block zooms into it from where it is, a step up zooms out; a step of the same
// function only opens its card over the diagram.
function useZoom(ix, route, go) {
  const box = useRef(null);
  const [phase, setPhase] = useState(null); // {kind: 'out'|'in', dir: 'down'|'up', origin}
  const level = route.startsWith('k-') ? 'f-' + describe(ix, route)?.fn?.id : route;
  const depth = (address) => navLevels(ix, address).length;
  const move = (address, dir) => {
    if (!address || address === route) return;
    dir = dir || (depth(address) > depth(route) ? 'down' : 'up');
    const el = box.current?.querySelector(`[data-a="${CSS.escape(address)}"]`);
    const outer = box.current?.getBoundingClientRect();
    let origin = '50% 50%';
    if (el && outer && dir === 'down') {
      const r = el.getBoundingClientRect();
      origin = `${r.left + r.width / 2 - outer.left}px ${r.top + r.height / 2 - outer.top}px`;
    }
    const target = address.startsWith('k-') ? 'f-' + describe(ix, address)?.fn?.id : address;
    if (target === level) return go(address);
    setPhase({ kind: 'out', dir, origin });
    setTimeout(() => {
      go(address);
      setPhase({ kind: 'in', dir, origin });
      requestAnimationFrame(() => requestAnimationFrame(() => setPhase(null)));
    }, 220);
  };
  useEffect(() => {
    const key = (ev) => {
      if (ev.key !== 'Escape' || ev.defaultPrevented || document.querySelector('dialog[open]')) return;
      const up = navParent(ix, route);
      if (up) move(up, 'up');
    };
    addEventListener('keydown', key);
    return () => removeEventListener('keydown', key);
  });
  const wrap = (ctx) => ({
    ...ctx,
    select: (address) => (address && drillable(ix, address) ? move(address, 'down') : ctx.select(address)),
    open: (address) => (drillable(ix, address) ? move(address, 'down') : ctx.open(address)),
  });
  const stage = {
    ref: box,
    className: 'nl-stage' + (phase ? ' nl-' + phase.kind + '-' + phase.dir : ''),
    style: phase ? { transformOrigin: phase.origin } : undefined,
  };
  return { move, wrap, stage, level };
}

// ---------- A: one canvas; a click on a block zooms into it, Back or Esc zooms out
function VariantA({ ix, parts, route, ctx, go }) {
  const z = useZoom(ix, route, go);
  return (
    <div className="nl-a">
      <Crumbs ix={ix} route={route} onGo={(a) => z.move(a, 'up')} />
      <p className="nl-hint">{t('A click on a service, a function or a step goes into it in the same place; Back or Esc goes one level up.')}</p>
      <div {...z.stage}>
        <LevelDiagram ix={ix} parts={parts} route={z.level} ctx={z.wrap(ctx)} />
      </div>
      {route.startsWith('k-') && (
        <StepCard ix={ix} address={route} onGo={(a) => go(a)} onDetails={(a) => ctx.select(a)} onClose={() => go(z.level)} />
      )}
    </div>
  );
}

// ---------- B: one page, every level unfolds in place
function VariantB({ ix, route, ctx, go }) {
  const tree = useMemo(() => navTree(ix), [ix]);
  const along = useMemo(() => new Set(navLevels(ix, route).map((l) => l.address)), [ix, route]);
  const [open, setOpen] = useState(() => along);
  useEffect(() => setOpen((o) => new Set([...o, ...along])), [along]);
  const toggle = (address) => {
    const next = new Set(open);
    const closing = next.has(address);
    if (closing) {
      for (const a of [...next]) {
        if (a === address || navLevels(ix, a).some((l) => l.address === address)) next.delete(a);
      }
    } else {
      next.add(address);
    }
    setOpen(next);
    // Folding a level goes one level up, so the address does not unfold it again.
    go(closing ? navParent(ix, address) || 'overview' : address);
  };
  const Step = ({ s }) => {
    const on = open.has(s.address);
    return (
      <li className={'nl-bstep st-' + s.v + (on ? ' on' : '')}>
        <button type="button" onClick={() => toggle(s.address)} aria-expanded={on}>
          <small>{s.number}</small> {s.title}
        </button>
        {on && (
          <div className="nl-bstep-body">
            <StepCard ix={ix} address={s.address} onGo={(a) => toggle(a)} onDetails={(a) => ctx.select(a)} />
          </div>
        )}
      </li>
    );
  };
  return (
    <div className="nl-b">
      <p className="nl-hint">{t('Everything is on this page: a service unfolds into its threads and functions, a function into its steps, a step into its description.')}</p>
      <div className="nl-bgrid">
        {tree.map((s) => {
          const on = open.has(s.address) && s.threads.length > 0;
          return (
            <section key={s.address} className={'nl-bsvc' + (on ? ' on' : '') + (s.external ? ' ext' : '')}>
              <button type="button" className="nl-bhead" disabled={!s.threads.length} onClick={() => toggle(s.address)} aria-expanded={on}>
                {s.threads.length > 0 && (on ? <ChevronDown size={16} /> : <ChevronRight size={16} />)}
                <span><b>{s.title}</b><small>{s.sub}</small></span>
                <em>{s.threads.length ? t('{threads} threads · {functions} functions', { threads: s.threads.length, functions: s.functions }) : t('outside the code')}</em>
              </button>
              {on && (
                <div className="nl-bthreads">
                  {s.threads.map((th) => (
                    <div key={th.address} className="nl-bthread">
                      <h4>{th.title}</h4>
                      {th.functions.map((f) => {
                        const fo = open.has(f.address);
                        return (
                          <div key={f.address} className={'nl-bfn' + (fo ? ' on' : '')}>
                            <button type="button" className="nl-bfhead" onClick={() => toggle(f.address)} aria-expanded={fo}>
                              {fo ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                              <span><b>{f.title}</b><small>{f.goal}</small></span>
                              <em>{t('{count} steps', { count: f.steps.length })}</em>
                            </button>
                            {fo && <ol className="nl-bsteps">{f.steps.map((s2) => <Step key={s2.address} s={s2} />)}</ol>}
                          </div>
                        );
                      })}
                    </div>
                  ))}
                </div>
              )}
            </section>
          );
        })}
      </div>
    </div>
  );
}

// ---------- C: the tree on the left, the diagram on the right, a preview of whatever the pointer rests on
function VariantC({ ix, parts, route, ctx, go: plainGo, zoom = false }) {
  const z = useZoom(ix, route, plainGo);
  const go = zoom ? (a) => z.move(a) : plainGo;
  const tree = useMemo(() => navTree(ix), [ix]);
  const along = useMemo(() => new Set(navLevels(ix, route).map((l) => l.address)), [ix, route]);
  const [peek, setPeek] = useState(null); // {address, x, y}
  const right = useRef(null);
  const level = route.startsWith('k-') ? 'f-' + describe(ix, route)?.fn?.id : route;
  const show = (address, ev) => {
    const r = right.current?.getBoundingClientRect();
    if (!r) return;
    setPeek({ address, x: Math.min(ev.clientX - r.left + 16, r.width - 340), y: Math.max(8, ev.clientY - r.top - 20) });
  };
  const Item = ({ address, title, depth, children, v }) => {
    const here = route === address;
    return (
      <li className={(along.has(address) ? 'along ' : '') + (here ? 'here' : '')}>
        <button type="button" style={{ paddingLeft: 8 + depth * 14 }} onClick={() => go(address)}
          onMouseEnter={(ev) => show(address, ev)} onMouseLeave={() => setPeek(null)}>
          {v && <i className={'nl-dot st-' + v} />}{title}
        </button>
        {children && along.has(address) && <ul>{children}</ul>}
      </li>
    );
  };
  const ctxC = zoom ? z.wrap(ctx) : {
    ...ctx,
    select: (address) => {
      if (address && drillable(ix, address)) go(address);
      else ctx.select(address);
    },
  };
  const preview = peek && describe(ix, peek.address);
  return (
    <div className="nl-c">
      <nav className="nl-ctree" aria-label={t('Structure')}>
        <ul>
          <Item address="overview" title={t('Overview of services')} depth={0} />
          {tree.map((s) => (
            <Item key={s.address} address={s.address} title={s.title} depth={0} v={s.v}>
              {s.threads.map((th) => (
                <React.Fragment key={th.address}>
                  <li className="nl-cthread" style={{ paddingLeft: 22 }}>{th.title}</li>
                  {th.functions.map((f) => (
                    <Item key={f.address} address={f.address} title={f.title} depth={1} v={f.v}>
                      {f.steps.map((s2) => <Item key={s2.address} address={s2.address} title={s2.title} depth={2} v={s2.v} />)}
                    </Item>
                  ))}
                </React.Fragment>
              ))}
            </Item>
          ))}
        </ul>
      </nav>
      <div className="nl-cright" ref={right}
        onMouseOver={(ev) => {
          const el = ev.target.closest?.('[data-a]');
          if (el && el.dataset.a !== peek?.address && /^[ufk]-/.test(el.dataset.a)) show(el.dataset.a, ev);
        }}
        onMouseLeave={() => setPeek(null)}>
        <Crumbs ix={ix} route={route} onGo={go} />
        {zoom && <p className="nl-hint">{t('A click on a block zooms into it; the crumbs, Back or Esc zoom out. The tree goes straight to any level.')}</p>}
        <div className="nl-cdiagram">
          {zoom ? (
            <div {...z.stage}><LevelDiagram ix={ix} parts={parts} route={level} ctx={ctxC} /></div>
          ) : (
            <LevelDiagram ix={ix} parts={parts} route={level} ctx={ctxC} />
          )}
        </div>
        {route.startsWith('k-') && (
          <StepCard ix={ix} address={route} onGo={go} onDetails={(a) => ctx.select(a)} onClose={() => go(level)} />
        )}
        {preview && peek.address !== route && (
          <div className="nl-peek" style={{ left: peek.x, top: peek.y }} role="tooltip">
            <small>{preview.kind === 'step' ? t('Step {number} of {count}', { number: preview.number, count: preview.of }) : preview.kind.startsWith('service') ? t('Service') : t('Function')} · {stateName(preview.v)}</small>
            <b>{preview.title}</b>
            <p>{leadText(preview.text || preview.goal || '') || preview.tech || ''}</p>
            {preview.ref && <code>{String(preview.ref).split(';')[0]}</code>}
          </div>
        )}
      </div>
    </div>
  );
}

export default function NavLab({ ix, variant, parts, route, ctx, go }) {
  return (
    <div className={'nl nl-v' + variant}>
      <Switch variant={variant} />
      {variant === 'a' && <VariantA ix={ix} parts={parts} route={route} ctx={ctx} go={go} />}
      {variant === 'b' && <VariantB ix={ix} route={route} ctx={ctx} go={go} />}
      {variant === 'c' && <VariantC ix={ix} parts={parts} route={route} ctx={ctx} go={go} />}
      {variant === 'd' && <VariantC ix={ix} parts={parts} route={route} ctx={ctx} go={go} zoom />}
    </div>
  );
}
