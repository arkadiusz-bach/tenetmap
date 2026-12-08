import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ChevronLeft, ChevronRight, Minus, Plus, Maximize2, Route } from 'lucide-react';
import { t, tn } from './i18n.mjs';
import { EmptyState, Tabs } from './shell/Page.jsx';
import { useUnits } from './SystemPage.jsx';
import {
  LEVELS, anchorOf, c4Index, containersOf, edgePoint, frameDepths, hasScenarioMap, lanesOf, layout, mapArrows,
  openState, pathOf, readState, resolve, scenariosAt, staticLinks, tasksAt, touched, variantFrames,
  variantSteps, variantsOf, writeState,
} from './scenarioMap.mjs';
import './system.css';
import './scenarioMap.css';

// The scenario map: the model by services as one C4 canvas (context → containers → components, a container opens
// in place), a scenario chosen on the left with its variants (the main path, each error branch, everything with the
// frames), its steps numbered on the map with the rest dimmed, the run of the steps under the map, the same steps as
// a sequence, and a panel with the details and the code of a step or an element. The pure part is
// src/scenarioMap.mjs; the page's state is in its address (scenario, variant, step, view, level).

const KIND = {
  person: () => t('Person'),
  ext: () => t('External system'),
  system: () => t('Software system'),
  cont: () => t('Container'),
  comp: () => t('Component'),
  table: () => t('Table'),
};
const STEP_KIND = {
  call: () => t('Call'),
  ret: () => t('Return'),
  async: () => t('Asynchronous message'),
  self: () => t('Inside one element'),
};
const FRAME = { alt: 'alt', opt: 'opt', bg: () => t('in the background') };
const frameName = (f) => (typeof FRAME[f.t] === 'function' ? FRAME[f.t]() : FRAME[f.t] || f.t);

// Lines of a text that fit a width, at most max lines, the last one cut with an ellipsis.
function wrap(text, width, size, max) {
  const per = Math.max(4, Math.floor(width / (size * 0.56)));
  const words = String(text || '').split(/\s+/).filter(Boolean);
  const lines = [];
  let line = '';
  for (const word of words) {
    const next = line ? line + ' ' + word : word;
    if (next.length <= per) line = next;
    else {
      if (line) lines.push(line);
      line = word.length > per ? word.slice(0, per - 1) + '…' : word;
    }
    if (lines.length === max) break;
  }
  if (line && lines.length < max) lines.push(line);
  if (lines.length === max && words.join(' ').length > lines.join(' ').length) {
    lines[max - 1] = lines[max - 1].replace(/.?$/, '…');
  }
  return lines;
}

function useAddressState() {
  const [state, setState] = useState(() => readState(window.location.search));
  const update = (change) => setState((old) => {
    const next = { ...old, ...change };
    const search = writeState(window.location.search, next);
    window.history.replaceState(window.history.state, '', search + window.location.hash);
    return next;
  });
  return [state, update];
}

export default function ScenarioMapPage({ pid, project, openTask }) {
  const { data, loading, error } = useUnits(pid);
  const units = data?.units;
  const ix = useMemo(() => c4Index(units || {}), [units]);
  const scenarios = useMemo(() => (units?.scenarios || []).filter((s) => (s.steps || []).length), [units]);
  const [state, update] = useAddressState();
  const [manual, setManual] = useState(() => new Map()); // containers opened or closed by hand
  const [picked, setPicked] = useState(null); // an element chosen on the map, else the current step
  const [tab, setTab] = useState('details');
  const [zoom, setZoom] = useState(null); // null: fit the width
  const sc = scenarios.find((s) => s.id === state.scenario) || null;
  const level = state.level || (sc ? 'components' : 'containers');
  const variants = useMemo(() => variantsOf(sc), [sc]);
  const variant = variants.some((v) => v.key === state.variant) ? state.variant : 'main';
  const steps = useMemo(() => (sc ? variantSteps(sc, variant) : []), [sc, variant]);
  const frames = useMemo(() => (sc ? frameDepths(variantFrames(sc, variant, steps)) : []), [sc, variant, steps]);
  const stepNo = Math.min(Math.max(state.step, 1), steps.length || 1);
  const current = steps[stepNo - 1] || null;
  const needed = useMemo(() => (sc ? containersOf(ix, steps) : null), [ix, sc, steps]);
  const opened = useMemo(() => openState(ix, level, manual, needed), [ix, level, manual, needed]);
  const lay = useMemo(() => layout(ix, opened), [ix, opened]);
  const at = (id) => resolve(ix, lay, id);

  const go = (n) => {
    if (!steps.length) return;
    update({ step: Math.min(Math.max(n, 1), steps.length) });
    setPicked(null);
  };
  // ← and → walk the steps, unless a field or a row of tabs has the keys.
  useEffect(() => {
    const onKey = (ev) => {
      if (!sc || ev.altKey || ev.ctrlKey || ev.metaKey) return;
      const target = ev.target;
      if (target?.closest?.('input, textarea, select, [role="tablist"], [contenteditable="true"]')) return;
      if (ev.key === 'ArrowRight') go(stepNo + 1);
      else if (ev.key === 'ArrowLeft') go(stepNo - 1);
      else return;
      ev.preventDefault();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  if (error) return <section className="scm-page"><p className="error">{String(error)}</p></section>;
  if (loading || !data) return <section className="scm-page"><p className="muted">{t('Loading the model…')}</p></section>;
  if (!hasScenarioMap(units)) {
    return (
      <section className="scm-page">
        <EmptyState icon={Route} title={t('No scenario map yet')}
          text={t('The scenario map draws scenarios whose steps name the containers and components they pass. An agent writes them into the model with put_units: services with c4, sys and parts, scenarios with steps and frames.')} />
      </section>
    );
  }

  const chooseScenario = (id) => {
    update({ scenario: id, variant: 'main', step: 1, level: null });
    setPicked(null);
    setManual(new Map());
  };
  const toggle = (id) => setManual((m) => new Map(m).set(id, !opened.containers.has(id)));
  const selectElement = (id) => {
    setPicked(id);
    setTab('details');
  };
  const view = sc ? state.view : 'map';
  const levelItems = LEVELS.map((key) => ({
    id: key,
    label: { context: t('Context'), containers: t('Containers'), components: t('Components') }[key],
  }));
  const viewItems = [
    { id: 'map', label: t('Map') },
    { id: 'sequence', label: t('Sequence') },
    { id: 'both', label: t('Both') },
  ];
  const variantLabel = (v) => (v.kind === 'main' ? t('Main path') : v.kind === 'all' ? t('Everything with frames') : v.name);
  const counts = { steps: steps.length };

  return (
    <section className="scm-page">
      <header className="scm-bar">
        <h2 className="pg-title">{t('Scenario map')}</h2>
        <span className="pg-subtitle">{sc ? sc.n : t('Whole system')}</span>
        <div className="scm-bar-tools">
          <Segmented label={t('Level of detail')} items={levelItems} value={level}
            onChange={(id) => { update({ level: id }); setManual(new Map()); }} />
          {sc && <Segmented label={t('View')} items={viewItems} value={view} onChange={(id) => update({ view: id })} />}
        </div>
      </header>
      <div className="scm-body">
        <nav className="scm-list" aria-label={t('Scenarios')}>
          <button type="button" className={'scm-list-item' + (!sc ? ' active' : '')} aria-current={!sc ? 'true' : undefined}
            onClick={() => chooseScenario('')}>
            <span>{t('Whole system')}</span>
            <small>{t('relations from every scenario')}</small>
          </button>
          <h3>{t('Scenarios')} <b>{scenarios.length}</b></h3>
          {scenarios.map((s, i) => (
            <button key={s.id} type="button" className={'scm-list-item' + (sc?.id === s.id ? ' active' : '')}
              aria-current={sc?.id === s.id ? 'true' : undefined} onClick={() => chooseScenario(s.id)}>
              <span><i>{i + 1}</i>{s.n}</span>
              <small>{tn('{count} step', '{count} steps', s.steps.filter((x) => !x.err).length)}
                {variantsOf(s).length > 2 ? ' · ' + tn('{count} error branch', '{count} error branches', variantsOf(s).length - 2) : ''}</small>
            </button>
          ))}
        </nav>
        <div className={'scm-main scm-view-' + view}>
          {sc && (
            <div className="scm-variants">
              <Tabs label={t('Variants of the scenario')} value={variant}
                items={variants.map((v) => ({ id: v.key, label: variantLabel(v) }))}
                onChange={(key) => { update({ variant: key, step: 1 }); setPicked(null); }} />
              <div className="scm-stepper">
                <button type="button" className="btn small" disabled={stepNo <= 1} onClick={() => go(stepNo - 1)}
                  aria-label={t('Previous step')} title={t('Previous step') + ' (←)'}><ChevronLeft size={15} /></button>
                <span aria-live="polite">{t('Step {n} of {count}', { n: stepNo, count: counts.steps })}</span>
                <button type="button" className="btn small" disabled={stepNo >= steps.length} onClick={() => go(stepNo + 1)}
                  aria-label={t('Next step')} title={t('Next step') + ' (→)'}><ChevronRight size={15} /></button>
              </div>
            </div>
          )}
          {view !== 'sequence' && (
            <MapCanvas ix={ix} lay={lay} at={at} sc={sc} steps={steps} current={current} scenarios={scenarios}
              opened={opened} picked={picked} zoom={zoom} setZoom={setZoom}
              onStep={go} onElement={selectElement} onToggle={toggle}
              onSystem={() => update({ level: 'containers' })} />
          )}
          {sc && view === 'map' && <StepRun ix={ix} steps={steps} current={stepNo} onStep={go} />}
          {sc && view !== 'map' && (
            <SequenceCanvas ix={ix} steps={steps} frames={frames} at={at} current={stepNo} onStep={go}
              onElement={selectElement} picked={picked} />
          )}
        </div>
        <aside className="scm-panel" aria-label={t('Details')}>
          <Tabs label={t('Details')} value={tab} onChange={setTab}
            items={[{ id: 'details', label: t('Details') }, { id: 'code', label: t('Code') }]} />
          <div className="scm-panel-body">
            {picked ? (
              <ElementPanel ix={ix} id={picked} tab={tab} scenarios={scenarios} tasks={project?.tasks}
                onScenario={chooseScenario} openTask={openTask} onClose={() => setPicked(null)} back={Boolean(current)} />
            ) : current ? (
              <StepPanel ix={ix} sc={sc} step={current} count={steps.length} frames={frames} tab={tab}
                tasks={project?.tasks} openTask={openTask} onElement={selectElement} />
            ) : (
              <SystemPanel ix={ix} scenarios={scenarios} units={units} />
            )}
          </div>
        </aside>
      </div>
    </section>
  );
}

function Segmented({ label, items, value, onChange }) {
  return (
    <div className="scm-segmented" role="group" aria-label={label}>
      {items.map((item) => (
        <button key={item.id} type="button" aria-pressed={item.id === value} className={item.id === value ? 'on' : ''}
          onClick={() => item.id !== value && onChange(item.id)}>{item.label}</button>
      ))}
    </div>
  );
}

// The C4 canvas. Without a scenario it draws the relations of all of them; with one, the steps of the variant as
// numbered arrows, the current one stressed, and dims what the variant does not touch.
function MapCanvas({ ix, lay, at, sc, steps, current, scenarios, opened, picked, zoom, setZoom, onStep, onElement, onToggle, onSystem }) {
  const margin = 40;
  const vb = { x: lay.x - margin, y: lay.y - margin, w: lay.w + margin * 2, h: lay.h + margin * 2 };
  const lit = useMemo(() => (sc ? touched(ix, steps, at) : null), [ix, sc, steps, lay]); // eslint-disable-line react-hooks/exhaustive-deps
  const arrows = useMemo(() => (sc ? mapArrows(steps, at) : null), [sc, steps, lay]); // eslint-disable-line react-hooks/exhaustive-deps
  const links = useMemo(() => (sc ? [] : staticLinks(scenarios, at)), [sc, scenarios, lay]); // eslint-disable-line react-hooks/exhaustive-deps
  const curA = current ? at(current.a) : null;
  const curB = current ? at(current.b) : null;
  const order = [...lay.boxes.values()].sort((a, b) => depth(ix, a.id) - depth(ix, b.id));
  // The scale: by default the map fits the canvas, but never so small that its texts cannot be read (then it
  // scrolls); the buttons set a scale of their own, and the middle one fits the whole map whatever its size.
  const box = useRef(null);
  const [room, setRoom] = useState({ w: 900, h: 600 });
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return undefined;
    const measure = () => setRoom({ w: el.clientWidth - 12, h: el.clientHeight - 12 });
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    return () => watch.disconnect();
  }, []);
  const fit = Math.max(0.1, Math.min(room.w / vb.w, room.h / vb.h));
  const scale = zoom ?? Math.min(1, Math.max(0.72, fit));
  // The current step's arrow comes into view when it is off the canvas; a map in view does not move.
  useEffect(() => {
    box.current?.querySelector('.scm-arrow.on line, .scm-badge.on')?.scrollIntoView?.({ block: 'nearest', inline: 'nearest' });
  }, [current?.n, sc?.id]);
  const line = (a, b) => {
    const A = lay.boxes.get(a);
    const B = lay.boxes.get(b);
    const p = edgePoint(A, B.x + B.w / 2, B.y + B.h / 2);
    const q = edgePoint(B, A.x + A.w / 2, A.y + A.h / 2);
    return [p, q];
  };
  return (
    <div className="scm-canvas-wrap">
      <div className="scm-zoom" role="group" aria-label={t('Zoom')}>
        <button type="button" className="btn small" aria-label={t('Zoom out')} onClick={() => setZoom(Math.max(0.2, scale - 0.15))}><Minus size={14} /></button>
        <button type="button" className="btn small" aria-label={t('Fit to the window')} aria-pressed={zoom === fit} onClick={() => setZoom(zoom === fit ? null : fit)}><Maximize2 size={14} /></button>
        <button type="button" className="btn small" aria-label={t('Zoom in')} onClick={() => setZoom(Math.min(2, scale + 0.15))}><Plus size={14} /></button>
      </div>
      <div className="scm-canvas" ref={box}>
        <svg className="scm-map" viewBox={`${vb.x} ${vb.y} ${vb.w} ${vb.h}`} width={Math.round(vb.w * scale)}
          height={Math.round(vb.h * scale)} role="img" aria-label={t('C4 map')}>
          <defs>
            <marker id="scm-head" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M0 0L10 5L0 10z" className="scm-head" />
            </marker>
            <marker id="scm-head-on" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M0 0L10 5L0 10z" className="scm-head-on" />
            </marker>
          </defs>
          {order.map((b) => (
            <Box key={b.id} ix={ix} box={b} lay={lay} dim={lit && !lit.has(b.id)} picked={picked === b.id}
              open={opened.containers.has(b.id)}
              end={b.id === curA || b.id === curB} onElement={onElement} onToggle={onToggle} onSystem={onSystem} />
          ))}
          {links.map((l) => {
            const [p, q] = line(l.a, l.b);
            return (
              <g key={l.a + '>' + l.b} className="scm-link">
                <line x1={p[0]} y1={p[1]} x2={q[0]} y2={q[1]} />
                <text x={(p[0] + q[0]) / 2} y={(p[1] + q[1]) / 2 - 5} textAnchor="middle">
                  {tn('{count} scenario', '{count} scenarios', l.scenarios.length)}
                </text>
              </g>
            );
          })}
          {arrows?.pairs.map((pair) => {
            const [p, q] = line(pair.a, pair.b);
            const on = pair.steps.some((s) => s.n === current?.n);
            const forward = pair.steps.some((s) => s.from === pair.a);
            const backward = pair.steps.some((s) => s.from === pair.b);
            const head = on ? 'url(#scm-head-on)' : 'url(#scm-head)';
            const curForward = on && current && at(current.a) === pair.a;
            return (
              <g key={pair.a + '>' + pair.b} className={'scm-arrow' + (on ? ' on' : '')}>
                <line x1={p[0]} y1={p[1]} x2={q[0]} y2={q[1]}
                  markerEnd={(on ? curForward : forward) ? head : undefined}
                  markerStart={(on ? !curForward : backward) ? head : undefined}
                  strokeDasharray={on && current.k === 'ret' ? '6 4' : undefined} />
                <Badges steps={pair.steps} x={(p[0] + q[0]) / 2} y={(p[1] + q[1]) / 2} current={current?.n}
                  errors={new Set(steps.filter((s) => s.err).map((s) => s.n))} onStep={onStep} />
              </g>
            );
          })}
          {arrows && [...arrows.self].map(([id, numbers]) => {
            const b = lay.boxes.get(id);
            return (
              <Badges key={'self-' + id} steps={numbers.map((n) => ({ n }))} x={b.x + b.w - 12} y={b.y - 2} current={current?.n}
                errors={new Set(steps.filter((s) => s.err).map((s) => s.n))} onStep={onStep} align="end" />
            );
          })}
        </svg>
      </div>
    </div>
  );
}

const depth = (ix, id) => {
  const e = ix.elements.get(id);
  return e?.kind === 'system' ? 0 : e?.kind === 'comp' || e?.kind === 'table' ? 2 : 1;
};

// Up to six numbered marks of the steps on one arrow, the current one always among them.
function Badges({ steps, x, y, current, errors, onStep, align = 'middle' }) {
  let shown = steps.slice(0, 6);
  if (current && steps.some((s) => s.n === current) && !shown.some((s) => s.n === current)) shown = [...steps.slice(0, 5), { n: current }];
  const more = steps.length - shown.length;
  const r = 10;
  const step = r * 2 + 3;
  const total = shown.length * step + (more > 0 ? 26 : 0) - 3;
  const x0 = align === 'end' ? x - total + r : x - total / 2 + r;
  return (
    <g className="scm-badges">
      {shown.map((s, i) => (
        <g key={s.n} className={'scm-badge' + (s.n === current ? ' on' : '') + (errors.has(s.n) ? ' err' : '')}
          transform={`translate(${x0 + i * step} ${y})`} onClick={(ev) => { ev.stopPropagation(); onStep(s.n); }}
          role="button" tabIndex={-1} aria-label={t('Step {n}', { n: s.n })}>
          <circle r={r} />
          <text dy="4" textAnchor="middle">{s.n}</text>
        </g>
      ))}
      {more > 0 && <text className="scm-more" x={x0 + shown.length * step - 4} y={y + 4}>+{more}</text>}
    </g>
  );
}

function Box({ ix, box, dim, picked, open, end, onElement, onToggle, onSystem }) {
  const e = ix.elements.get(box.id);
  if (!e) return null;
  const cls = ['scm-box', 'scm-' + e.kind, e.store ? 'scm-store' : '', dim ? 'dim' : '', picked ? 'picked' : '', end ? 'end' : '',
    open && e.kind === 'cont' ? 'open' : ''].filter(Boolean).join(' ');
  if (e.kind === 'system' && box.open) {
    return (
      <g className={'scm-boundary' + (dim ? ' dim' : '')}>
        <rect x={box.x} y={box.y} width={box.w} height={box.h} rx="14" />
        <text x={box.x + 14} y={box.y + 21} className="scm-boundary-name">{e.n} <tspan>[{KIND.system()}]</tspan></text>
      </g>
    );
  }
  const small = e.kind === 'comp' || e.kind === 'table';
  const pad = small ? 9 : 14;
  const kindText = e.kind === 'cont' || small ? (e.tech ? KIND[e.kind]() + ': ' + e.tech : KIND[e.kind]()) : KIND[e.kind]();
  const canOpen = e.kind === 'cont' && e.children.length > 0;
  const lines = open || small ? [] : wrap(e.d, box.w - pad * 2, 11.5, e.kind === 'system' ? 3 : 2);
  return (
    <g className={cls} onClick={(ev) => { ev.stopPropagation(); onElement(box.id); }}
      onDoubleClick={(ev) => { ev.stopPropagation(); if (canOpen) onToggle(box.id); else if (e.kind === 'system') onSystem(); }}>
      <title>{e.n + ' · ' + KIND[e.kind]() + (canOpen ? ' · ' + t('double-click opens or closes it') : '')}</title>
      <rect x={box.x} y={box.y} width={box.w} height={box.h} rx={e.kind === 'person' ? 22 : small ? 7 : 10} />
      {e.store && !small && <path className="scm-cap" d={`M${box.x} ${box.y + 12} q${box.w / 2} 16 ${box.w} 0`} />}
      {e.kind === 'table' && <line className="scm-cap" x1={box.x} x2={box.x + box.w} y1={box.y + 18} y2={box.y + 18} />}
      <text x={box.x + pad} y={box.y + (small ? (e.kind === 'table' ? 13 : 20) : e.store ? 32 : 24)} className="scm-name">
        {wrap(e.n, box.w - pad * 2 - (canOpen ? 22 : 0), small ? 12 : 14, 1)[0]}
      </text>
      <text x={box.x + pad} y={box.y + (small ? (e.kind === 'table' ? 33 : 38) : e.store ? 48 : 40)} className="scm-kind">
        {wrap(e.kind === 'table' ? e.sql || kindText : kindText, box.w - pad * 2, 10.5, 1)[0]}
      </text>
      {lines.map((l, i) => (
        <text key={i} x={box.x + pad} y={box.y + (e.store ? 68 : 62) + i * 15} className="scm-desc">{l}</text>
      ))}
      {canOpen && (
        <g className="scm-open" role="button" aria-label={(open ? t('Close') : t('Open')) + ' · ' + e.n}
          transform={`translate(${box.x + box.w - 26} ${box.y + 8})`}
          onClick={(ev) => { ev.stopPropagation(); onToggle(box.id); }}>
          <rect width="18" height="18" rx="4" />
          <path d={open ? 'M5 9h8' : 'M5 9h8M9 5v8'} />
        </g>
      )}
      {!open && canOpen && (
        <text x={box.x + box.w - pad} y={box.y + box.h - 9} textAnchor="end" className="scm-count">
          {tn('{count} part', '{count} parts', e.children.length)}
        </text>
      )}
    </g>
  );
}

// The run of the steps under the map: every step of the variant in order, the current one stressed.
function StepRun({ ix, steps, current, onStep }) {
  const list = useRef(null);
  useEffect(() => {
    list.current?.querySelector('[aria-current="step"]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }, [current, steps]);
  return (
    <ol className="scm-run" ref={list} aria-label={t('Steps')}>
      {steps.map((s) => (
        <li key={s.n}>
          <button type="button" aria-current={s.n === current ? 'step' : undefined} className={s.err ? 'err' : ''}
            onClick={() => onStep(s.n)}>
            <i>{s.n}</i>
            <span className="scm-run-ends">{shortName(ix, s.a)} → {shortName(ix, s.b)}</span>
            <span className="scm-run-label">{s.l}</span>
          </button>
        </li>
      ))}
    </ol>
  );
}

const shortName = (ix, id) => ix.elements.get(id)?.n || id;
const longName = (ix, id) => pathOf(ix, id).filter((p) => ix.elements.get(p)?.kind !== 'system').map((p) => ix.elements.get(p).n).join(' › ') || id;

// The steps of a variant as a sequence: a lane for every element they touch on the current level.
function SequenceCanvas({ ix, steps, frames, at, current, onStep, onElement, picked }) {
  const lanes = lanesOf(ix, steps, at);
  const LW = 150;
  const ROW = 40;
  const TOP = 18;
  const HEAD = 60;
  const x = new Map(lanes.map((id, i) => [id, LW / 2 + i * LW]));
  const width = Math.max(lanes.length * LW, 320);
  const height = TOP + steps.length * ROW + 24;
  const row = (n) => TOP + (n - 1) * ROW + ROW / 2 + 6;
  const ref = useRef(null);
  // The current step comes into view when it is off the visible part, across and down; one in view stays put.
  useEffect(() => {
    const el = ref.current;
    const s = steps[current - 1];
    if (!el || !s) return;
    const y = HEAD + row(s.n);
    if (y < el.scrollTop + HEAD + ROW || y > el.scrollTop + el.clientHeight - ROW) el.scrollTop = y - el.clientHeight / 3;
    const xs = [x.get(at(s.a)), x.get(at(s.b))].filter((v) => v !== undefined);
    const left = Math.min(...xs) - 70;
    const right = Math.max(...xs) + 70;
    if (left < el.scrollLeft || right > el.scrollLeft + el.clientWidth) {
      el.scrollLeft = right - left > el.clientWidth ? left : left - (el.clientWidth - (right - left)) / 2;
    }
  }, [current, steps]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div className="scm-seq-wrap" ref={ref}>
      {/* the heads of the lanes stay at the top while the steps scroll under them */}
      <div className="scm-seq-head" style={{ width }}>
        <svg width={width} height={HEAD} aria-hidden="true">
          {lanes.map((id) => {
            const e = ix.elements.get(id);
            return (
              <g key={id} className={'scm-lane scm-' + e.kind + (picked === id ? ' picked' : '')} onClick={() => onElement(id)}>
                <title>{longName(ix, id)}</title>
                <rect x={x.get(id) - LW / 2 + 6} y={6} width={LW - 12} height={48} rx={e.kind === 'person' ? 16 : 8} />
                <text x={x.get(id)} y={27} textAnchor="middle" className="scm-name">{wrap(e.n, LW - 24, 12.5, 1)[0]}</text>
                <text x={x.get(id)} y={43} textAnchor="middle" className="scm-kind">{KIND[e.kind]()}</text>
              </g>
            );
          })}
        </svg>
      </div>
      <svg className="scm-seq" width={width} height={height} role="img" aria-label={t('Sequence diagram')}>
        <defs>
          <marker id="scm-seq-fill" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto-start-reverse">
            <path d="M0 0L10 5L0 10z" className="scm-seq-headfill" />
          </marker>
          <marker id="scm-seq-open" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto-start-reverse">
            <path d="M0 0L10 5L0 10" className="scm-seq-headopen" />
          </marker>
        </defs>
        {steps.map((s) => (
          <rect key={'bg' + s.n} className={'scm-seq-row' + (s.n === current ? ' on' : '')} x="0" y={row(s.n) - ROW / 2 - 4}
            width={width} height={ROW} onClick={() => onStep(s.n)} />
        ))}
        {lanes.map((id) => (
          <line key={id} className="scm-lifeline" x1={x.get(id)} x2={x.get(id)} y1={0} y2={height - 8} />
        ))}
        {frames.map((f, i) => {
          const inside = steps.filter((s) => s.n >= f.a && s.n <= f.b);
          const xs = inside.flatMap((s) => [x.get(at(s.a)), x.get(at(s.b))]).filter((v) => v !== undefined);
          const left = Math.min(...xs) - 64 + f.depth * 7;
          const right = Math.max(...xs) + 64 - f.depth * 7;
          const top = row(f.a) - ROW / 2 - 2 + f.depth * 4;
          const bottom = row(f.b) + ROW / 2 - 8 - f.depth * 4;
          const name = frameName(f);
          return (
            <g key={'f' + i} className={'scm-frame scm-frame-' + f.t}>
              <rect x={left} y={top} width={right - left} height={bottom - top} rx="4" />
              <path d={`M${left} ${top}h${name.length * 7 + 14}v10l-6 6h${-(name.length * 7 + 8)}z`} />
              <text x={left + 5} y={top + 12}>{name}</text>
              {f.c && <text className="scm-frame-c" x={left + name.length * 7 + 20} y={top + 12}>[{f.c}]</text>}
            </g>
          );
        })}
        {steps.map((s) => {
          const a = at(s.a);
          const b = at(s.b);
          const xa = x.get(a);
          const xb = x.get(b);
          const y = row(s.n);
          const on = s.n === current;
          const cls = 'scm-msg scm-msg-' + (s.k || 'call') + (on ? ' on' : '') + (s.err ? ' err' : '');
          const marker = s.k === 'call' || !s.k ? 'url(#scm-seq-fill)' : 'url(#scm-seq-open)';
          if (a === b || s.k === 'self') {
            return (
              <g key={s.n} className={cls} onClick={() => onStep(s.n)}>
                <path d={`M${xa} ${y - 8}h34v16h-32`} markerEnd={marker} />
                <circle className="scm-msg-n" cx={xa - 14} cy={y} r="9" />
                <text className="scm-msg-nt" x={xa - 14} y={y + 4} textAnchor="middle">{s.n}</text>
                <text className="scm-msg-l" x={xa + 40} y={y + 4}>{s.l}</text>
              </g>
            );
          }
          const dir = xb > xa ? 1 : -1;
          return (
            <g key={s.n} className={cls} onClick={() => onStep(s.n)}>
              <line x1={xa} x2={xb - dir * 2} y1={y} y2={y} markerEnd={marker} />
              <circle className="scm-msg-n" cx={xa + dir * 12} cy={y} r="9" />
              <text className="scm-msg-nt" x={xa + dir * 12} y={y + 4} textAnchor="middle">{s.n}</text>
              <text className="scm-msg-l" x={(xa + xb) / 2 + dir * 10} y={y - 6} textAnchor="middle">
                {wrap(s.l, Math.max(Math.abs(xb - xa) - 16, 170), 11.5, 1)[0]}
              </text>
            </g>
          );
        })}
      </svg>
    </div>
  );
}

function Pinned({ tasks, anchors, openTask }) {
  const list = tasksAt(tasks, anchors);
  return (
    <section className="scm-sec">
      <h4>{t('Tasks')} <b>{list.length}</b></h4>
      {list.length ? (
        <ul className="scm-tasks">
          {list.map((task) => (
            <li key={task.id}>
              <button type="button" className="linklike" onClick={() => openTask?.(task.id)}>
                <span className="scm-task-id">{task.id}</span> {task.label}
              </button>
              <span className="muted"> · {task.status}</span>
            </li>
          ))}
        </ul>
      ) : <p className="muted">{t('No task is pinned here.')}</p>}
    </section>
  );
}

function Code({ title, text }) {
  if (!text) return null;
  return (
    <section className="scm-sec">
      <h4>{title}</h4>
      <pre className="scm-code">{text}</pre>
    </section>
  );
}

function CodeOf({ ix, id }) {
  const e = ix.elements.get(id);
  if (!e) return null;
  const rows = [[t('File'), e.file], [t('Interface'), e.api], [t('Columns'), e.sql], [t('Test'), e.test]].filter(([, v]) => v);
  return (
    <section className="scm-sec">
      <h4>{longName(ix, id)} <small className="muted">{KIND[e.kind]()}</small></h4>
      {rows.length ? (
        <dl className="scm-dl">
          {rows.map(([k, v]) => <React.Fragment key={k}><dt>{k}</dt><dd><code>{v}</code></dd></React.Fragment>)}
        </dl>
      ) : <p className="muted">{t('The model names no code for this element.')}</p>}
    </section>
  );
}

function StepPanel({ ix, sc, step, count, frames, tab, tasks, openTask, onElement }) {
  const inFrames = frames.filter((f) => step.n >= f.a && step.n <= f.b);
  const end = (id) => (
    <button type="button" className="linklike" onClick={() => onElement(id)}>{longName(ix, id)}</button>
  );
  if (tab === 'code') {
    return (
      <>
        <Code title="HTTP" text={step.http} />
        <Code title="SQL" text={step.sql} />
        <CodeOf ix={ix} id={step.a} />
        {step.b !== step.a && <CodeOf ix={ix} id={step.b} />}
        {step.test && <Code title={t('Test')} text={step.test} />}
      </>
    );
  }
  return (
    <>
      <p className="scm-eyebrow">{t('Step {n} of {count}', { n: step.n, count })} · {STEP_KIND[step.k || 'call']()}</p>
      <h3 className="scm-panel-title">{step.l}</h3>
      <p className="scm-ends">{end(step.a)} <span aria-hidden="true">→</span> {end(step.b)}</p>
      {step.err && <p className="scm-err-chip">{t('Error branch: {name}', { name: step.err })}</p>}
      {step.d && <p>{step.d}</p>}
      {inFrames.length > 0 && (
        <p className="muted">{inFrames.map((f) => frameName(f) + (f.c ? ' [' + f.c + ']' : '')).join(' · ')}</p>
      )}
      <Code title="HTTP" text={step.http} />
      <Code title="SQL" text={step.sql} />
      <section className="scm-sec">
        <h4>{t('Scenario')}</h4>
        <p><b>{sc.n}</b>{sc.d ? ' · ' + sc.d : ''}</p>
      </section>
      <Pinned tasks={tasks} anchors={['unit:w-' + sc.id, anchorOf(ix, step.a), anchorOf(ix, step.b)]} openTask={openTask} />
    </>
  );
}

function ElementPanel({ ix, id, tab, scenarios, tasks, onScenario, openTask, onClose, back }) {
  const e = ix.elements.get(id);
  if (!e) return null;
  if (tab === 'code') {
    return (
      <>
        <CodeOf ix={ix} id={id} />
        {e.children.filter((c) => ix.elements.get(c).file || ix.elements.get(c).sql).map((c) => <CodeOf key={c} ix={ix} id={c} />)}
      </>
    );
  }
  const using = scenariosAt(ix, scenarios, id);
  return (
    <>
      {back && <button type="button" className="btn small scm-back" onClick={onClose}><ChevronLeft size={14} /> {t('Back to the step')}</button>}
      <p className="scm-eyebrow">{KIND[e.kind]()}{e.tech ? ' · ' + e.tech : ''}</p>
      <h3 className="scm-panel-title">{e.n}</h3>
      {pathOf(ix, id).length > 1 && <p className="muted">{pathOf(ix, id).slice(0, -1).map((p) => ix.elements.get(p).n).join(' › ')}</p>}
      {e.d && <p>{e.d}</p>}
      {e.children.length > 0 && (
        <section className="scm-sec">
          <h4>{e.kind === 'system' ? t('Containers') : t('Components and tables')} <b>{e.children.length}</b></h4>
          <p className="muted">{e.children.map((c) => ix.elements.get(c).n).join(', ')}</p>
        </section>
      )}
      <section className="scm-sec">
        <h4>{t('Scenarios through it')} <b>{using.length}</b></h4>
        {using.length ? (
          <ul className="scm-tasks">
            {using.map((s) => <li key={s.id}><button type="button" className="linklike" onClick={() => onScenario(s.id)}>{s.n}</button></li>)}
          </ul>
        ) : <p className="muted">{t('No scenario passes it.')}</p>}
      </section>
      <Pinned tasks={tasks} anchors={[anchorOf(ix, id)]} openTask={openTask} />
    </>
  );
}

function SystemPanel({ ix, scenarios, units }) {
  const n = (kind) => [...ix.elements.values()].filter((e) => e.kind === kind).length;
  return (
    <>
      <h3 className="scm-panel-title">{units?.project?.n || t('Whole system')}</h3>
      {units?.project?.d && <p>{units.project.d}</p>}
      <dl className="scm-dl">
        <dt>{t('People')}</dt><dd>{n('person')}</dd>
        <dt>{t('External systems')}</dt><dd>{n('ext')}</dd>
        <dt>{t('Containers')}</dt><dd>{n('cont')}</dd>
        <dt>{t('Components and tables')}</dt><dd>{n('comp') + n('table')}</dd>
        <dt>{t('Scenarios')}</dt><dd>{scenarios.length}</dd>
      </dl>
      <p className="muted">{t('Choose a scenario on the left to see its steps on the map. Double-click a container to open it in place.')}</p>
    </>
  );
}

