import React, { useEffect, useRef, useState } from 'react';
import { ArrowLeft, ChevronRight, PanelRightOpen, X } from 'lucide-react';
import { t } from './i18n.mjs';
import Markdown from './Markdown.jsx';
import ExecutionFlow from './ExecutionFlow.jsx';
import { describe, functionMessages, isProgram, lanesOf, leadText, stepAddress, threadsOf } from './system.mjs';
import { diagramLevel, navLevels, navParent, peekAddress } from './systemTree.mjs';
import { stateText } from './SystemStates.jsx';
import './systemTree.css';

// How the System moves between its diagrams (task T-32, variant D chosen by the owner on 2026-12-07): one canvas
// with the crumbs above it, and the Structure tree of the sidebar as its tree (one tree, not two). A click on a block
// zooms into it from where it is; the crumbs, Back or Esc zoom out; a row of the tree, a link or the browser's Back
// change the address (#u-…, #t-…, #f-…, #k-…) and the canvas zooms to that level. A step opens as a card over the
// diagram of its function. On a phone the tree is in the sliding menu of the app.

// A line of small text ends with the states of the element, when it has something to say.
const withState = (text, d) => [text, stateText(d)].filter(Boolean).join(' · ');
const ZOOM_MS = 220;
const reducedMotion = () => {
  try {
    return matchMedia('(prefers-reduced-motion: reduce)').matches;
  } catch {
    return false;
  }
};

/** A step, described where it is shown: state, the text in Markdown, its calls, the way to the next one. */
function StepCard({ ix, address, onGo, onDetails, onClose }) {
  const d = describe(ix, address);
  if (!d) return null;
  const f = d.fn;
  const calls = functionMessages(f, d.number);
  return (
    <aside className="nl-card" aria-label={d.title}>
      <header>
        <small>{withState(t('Step {number} of {count}', { number: d.number, count: d.of }), d)}</small>
        <h3>{d.title}</h3>
        <button type="button" className="btn small nl-x" aria-label={t('Close')} onClick={onClose}><X size={14} /></button>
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
        <button type="button" className="btn small" onClick={() => onDetails(address)}><PanelRightOpen size={14} /> {t('Details and tasks')}</button>
      </footer>
    </aside>
  );
}

/** The diagram of one level: the overview, a service, or a function as an activity or a sequence. */
function LevelDiagram({ ix, parts, level, route, step, view, ctx, executionNavigation }) {
  const { Overview, ServiceDiagram, Sequence } = parts;
  if (level.startsWith('u-') || level.startsWith('p-')) {
    const at = ix.process.get(level);
    const service = at?.s || ix.service.get(level.slice(2));
    if (!service) return null;
    const thread = route.startsWith('t-') ? route.slice(service.id.length + 3) : null;
    if (view === 'structure' || !threadsOf(service).length) {
      return <ServiceDiagram ix={ix} s={service} process={at?.p} ctx={ctx} />;
    }
    return <ExecutionFlow key={route} ix={ix} service={service} process={at?.p} thread={thread} ctx={ctx} navigation={executionNavigation} />;
  }
  if (level.startsWith('f-')) {
    const f = ix.fn.get(level.slice(2));
    if (!f) return null;
    if (view === 'sequence') {
      const messages = functionMessages(f);
      return <Sequence ix={ix} lanes={lanesOf(f.lanes, messages)} messages={messages} ctx={ctx} link resetKey={'s-' + f.id} />;
    }
    return <ExecutionFlow key={route} ix={ix} service={ix.service.get(f.svc)} initialFunction={f} initialStep={step} ctx={ctx} navigation={executionNavigation} />;
  }
  return <Overview ix={ix} ctx={ctx} />;
}

// A block with a diagram inside: a program with threads, or a function. A step has its card, not a diagram.
const drillable = (ix, address) =>
  (address.startsWith('u-') && isProgram(ix.service.get(address.slice(2))) && threadsOf(ix.service.get(address.slice(2))).length > 0) ||
  ix.process.has(address) ||
  address.startsWith('f-');

const depthOf = (address) => (address === 'overview' ? 0 : address.startsWith('u-') || address.startsWith('t-') ? 1 : address.startsWith('f-') ? 2 : 3);
const crumbName = (l) => (l.address === 'overview' ? t('Architecture') : l.title);

export default function SystemTree({ ix, parts, route, ctx, go, info, tools }) {
  const level = diagramLevel(ix, route);
  const step = route.startsWith('k-') ? route : null;
  const [chosenView, setView] = useState('activity');
  const [executionReturn, setExecutionReturn] = useState(null);
  const [executionLocation, setExecutionLocation] = useState(null);
  const functionLevel = level.startsWith('f-');
  const serviceLevel = level.startsWith('u-') || level.startsWith('p-');
  const service = ix.process.get(level)?.s || (level.startsWith('u-') ? ix.service.get(level.slice(2)) : null);
  const alsoStructure = serviceLevel && threadsOf(service).length > 0;
  const alternative = functionLevel ? 'sequence' : 'structure';
  const view = chosenView === alternative ? alternative : 'activity';
  const [peek, setPeek] = useState(null); // {address, x, y}
  const [phase, setPhase] = useState(null); // {kind: 'out'|'in', dir: 'down'|'up', origin}
  const box = useRef(null);
  const right = useRef(null);

  // A new level: zoom out of the old one from the clicked block, change the address, zoom into the new one.
  // A step of the same function only changes the card; with reduced motion the level changes at once.
  const moving = useRef(false);
  const move = (address, dir) => {
    setPeek(null);
    if (!address || address === route) return;
    if (diagramLevel(ix, address) === level || reducedMotion()) return go(address);
    dir = dir || (navLevels(ix, address).length > navLevels(ix, route).length ? 'down' : 'up');
    let origin = '50% 50%';
    const el = box.current?.querySelector(`[data-a="${CSS.escape(address)}"]`);
    const outer = box.current?.getBoundingClientRect();
    if (el && outer && dir === 'down') {
      const r = el.getBoundingClientRect();
      origin = `${r.left + r.width / 2 - outer.left}px ${r.top + r.height / 2 - outer.top}px`;
    }
    moving.current = true;
    setPhase({ kind: 'out', dir, origin });
    setTimeout(() => {
      go(address);
      setPhase({ kind: 'in', dir, origin });
      requestAnimationFrame(() => requestAnimationFrame(() => setPhase(null)));
    }, ZOOM_MS);
  };
  const reachedByLaunch = executionReturn?.destination === route ? executionReturn : null;
  const previousStep = executionReturn?.source.route === route ? executionReturn.source : null;
  const executionNavigation = {
    restored: previousStep || (executionLocation?.route === route ? executionLocation : null),
    choose(id) {
      setExecutionReturn(null);
      setExecutionLocation(null);
      move('f-' + id);
    },
    enter(id, location) {
      const destination = 'f-' + id;
      setExecutionReturn({ source: { route, ...location }, destination, parent: reachedByLaunch });
      setExecutionLocation(null);
      move(destination, 'down');
    },
    back: reachedByLaunch ? () => {
      setExecutionLocation(reachedByLaunch.source);
      setExecutionReturn(reachedByLaunch.parent);
      move(reachedByLaunch.source.route, 'up');
    } : null,
  };
  // A level reached another way (the tree of the sidebar, a link, the browser's Back) zooms in from the middle.
  const shown = useRef(level);
  useEffect(() => {
    const before = shown.current;
    shown.current = level;
    if (moving.current) {
      moving.current = false;
      return;
    }
    if (before === level || reducedMotion()) return;
    setPhase({ kind: 'in', dir: depthOf(level) >= depthOf(before) ? 'down' : 'up', origin: '50% 50%' });
    requestAnimationFrame(() => requestAnimationFrame(() => setPhase(null)));
  }, [level]);
  // Esc goes one level up, unless a dialog or the open panel takes it first.
  useEffect(() => {
    const key = (ev) => {
      if (ev.key !== 'Escape' || ev.defaultPrevented) return;
      setPeek(null);
      if (document.querySelector('dialog[open], .sys-panel, .sys-flink-pop')) return;
      if (ev.target.closest?.('input, textarea, select, [contenteditable="true"]')) return;
      const up = navParent(ix, route);
      if (up) move(up, 'up');
    };
    addEventListener('keydown', key);
    return () => removeEventListener('keydown', key);
  });
  // The preview is one state: it goes on any change of the view, not only when the pointer leaves a block, because
  // a redrawn SVG can lose its mouseleave.
  useEffect(() => setPeek(null), [route, level, view]);

  // One click selects a block and shows it in the panel; a double click or the mark in its corner goes inside.
  const ctxD = {
    ...ctx,
    sel: ctx.sel || (view === 'structure' && route.startsWith('t-') ? route : null),
    focusLane: view === 'structure' && route.startsWith('t-') ? route : null,
    select: (address) => {
      setPeek(null);
      ctx.select(address);
    },
    open: (address) => (drillable(ix, address) ? move(address, 'down') : undefined),
    enter: (address) => move(address, 'down'),
  };
  const show = (address, ev) => {
    const r = right.current?.getBoundingClientRect();
    if (!r || matchMedia?.('(hover: none)').matches) return;
    setPeek({ address, x: Math.max(8, Math.min(ev.clientX - r.left + 16, r.width - 340)), y: Math.max(8, ev.clientY - r.top - 20) });
  };
  const levels = navLevels(ix, route);
  const preview = peek && describe(ix, peek.address);
  return (
    <div className={'nl' + (functionLevel || alsoStructure ? ' nl-execution' : '')}>
      <div className="nl-right" ref={right}
        onMouseOver={(ev) => {
          const address = peekAddress(ev.target);
          if (!address) setPeek(null);
          else if (address !== peek?.address) show(address, ev);
        }}
        onMouseLeave={() => setPeek(null)} onWheel={() => setPeek(null)} onPointerDown={() => setPeek(null)}>
        <div className="nl-bar">
          <nav className="nl-crumbs" aria-label={t('Where you are')}>
            <button type="button" className="btn small" disabled={levels.length < 2} onClick={() => move(navParent(ix, route), 'up')}
              title={t('One level up (Esc)')}>
              <ArrowLeft size={14} /> {t('Back')}
            </button>
            {levels.map((l, i) => (
              <React.Fragment key={l.address}>
                {i > 0 && <ChevronRight size={14} className="nl-sep" />}
                {i < levels.length - 1
                  ? <a href={'#' + l.address} onClick={(ev) => { ev.preventDefault(); move(l.address, 'up'); }}>{crumbName(l)}</a>
                  : <b>{crumbName(l)}</b>}
              </React.Fragment>
            ))}
            {info}
          </nav>
          <div className="nl-tools">
            {(functionLevel || alsoStructure) && (
              <span className="nl-views" role="group" aria-label={t('Diagram')}>
                <button type="button" className={'btn small' + (view === 'activity' ? ' active' : '')} aria-pressed={view === 'activity'} onClick={() => setView('activity')}>{t('Execution')}</button>
                <button type="button" className={'btn small' + (view === alternative ? ' active' : '')} aria-pressed={view === alternative} onClick={() => setView(alternative)}>
                  {functionLevel ? t('Sequence') : t('Structure')}
                </button>
              </span>
            )}
            {tools}
          </div>
        </div>
        <div className="nl-diagram">
          <div ref={box} className={'nl-stage' + (phase ? ' nl-' + phase.kind + '-' + phase.dir : '')}
            style={phase ? { transformOrigin: phase.origin } : undefined}>
            <LevelDiagram ix={ix} parts={parts} level={level} route={route} step={step} view={view} ctx={ctxD} executionNavigation={executionNavigation} />
          </div>
        </div>
        {step && view === 'sequence' && <StepCard ix={ix} address={step} onGo={move} onDetails={(a) => ctx.select(a)} onClose={() => move(level, 'up')} />}
        {preview && peek.address !== route && (
          <div className="nl-peek" style={{ left: peek.x, top: peek.y }} role="tooltip">
            <small>{withState(preview.kind === 'step' ? t('Step {number} of {count}', { number: preview.number, count: preview.of }) : preview.kind.startsWith('service') ? t('Service') : t('Function'), preview)}</small>
            <b>{preview.title}</b>
            <p>{leadText(preview.text || preview.goal || '') || preview.tech || ''}</p>
            {preview.ref && <code>{String(preview.ref).split(';')[0]}</code>}
            <em>{drillable(ix, peek.address) ? t('Click: details · double click or ↗: go inside') : t('Click: details')}</em>
          </div>
        )}
      </div>
    </div>
  );
}
