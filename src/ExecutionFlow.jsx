import React, { useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ArrowDownRight, ArrowLeft, ArrowUpRight, Check, CircleDot, GitBranch, Layers, PanelRightOpen, Play, Split } from 'lucide-react';
import { t } from './i18n.mjs';
import Markdown from './Markdown.jsx';
import ComposedSequence from './ComposedSequence.jsx';
import StepDecisionFlow from './StepDecisionFlow.jsx';
import { describe, functionMessages, threadOf } from './system.mjs';
import { DEFAULT_EXECUTION_STYLE, documentedAsPlanned, executionGraph, executionTrace } from './executionGraph.mjs';
import './executionFlow.css';
import './executionStyleCards.css';
import './executionStyleLanes.css';
import './executionStyleFocus.css';

const styles = () => ({
  cards: t('Compact cards'),
  lanes: t('Execution lanes'),
  focus: t('Focused path'),
});
const symbols = { start: Play, decision: Split, terminal: Check, handoff: ArrowUpRight, step: CircleDot };
const typeLabel = (type) => ({
  decision: t('Condition'), terminal: t('Outcome'), handoff: t('Thread launch'),
})[type];
const draftLabel = (mark) => ({ added: t('new'), changed: t('changed'), removed: t('removed') })[mark];

function comparisonStyle() {
  const name = new URLSearchParams(location.search).get('flowStyle');
  return Object.hasOwn(styles(), name) ? name : null;
}

// SVG cards stay at the same coordinates when a step opens. Keep the full label in the panel and for keyboard users.
function cardLines(name, max = 22) {
  const title = String(name || '');
  if (title.length <= max) return [title];
  const split = title.lastIndexOf(' ', max);
  const position = split > 0 ? split : max;
  const rest = title.slice(position).trim();
  return [title.slice(0, position), rest.length > max ? rest.slice(0, max - 1) + '…' : rest];
}

function Card({ item, selected, title, mark, muted, type, style, composed, onPath, onPick }) {
  const compact = composed || style === 'compact';
  const lines = cardLines(title, compact ? 28 : style === 'cards' || style === 'focus' ? 23 : 22);
  const Icon = symbols[type];
  const leading = compact ? 34 : style === 'cards' ? 40 : style === 'focus' ? 33 : 11;
  const label = !composed && style === 'lanes' ? typeLabel(type) : null;
  const middle = item.y + item.height / 2;
  const firstLine = label ? middle + 2 - (lines.length - 1) * 3 : middle + (lines.length === 1 ? 4 : -4);
  return (
    <g className={['ex-node', 'is-' + type, selected && 'is-selected', onPath && 'is-on-path', muted && 'is-muted'].filter(Boolean).join(' ')}
      data-ex-step={item.address} data-draft={mark} role="button" tabIndex={0}
      aria-label={title} aria-description={draftLabel(mark)} aria-pressed={selected}
      onClick={onPick} onKeyDown={(event) => {
        if (event.key !== 'Enter' && event.key !== ' ') return;
        event.preventDefault();
        event.stopPropagation();
        onPick();
      }}>
      <title>{title}</title>
      <rect className="ex-node-box" x={item.x} y={item.y} width={item.width} height={item.height} rx="8" />
      <rect className="ex-node-icon-bg" x={item.x + 10} y={middle - 11} width="22" height="22" rx="6" />
      <Icon className="ex-node-icon" x={item.x + 14} y={middle - 7} width="14" height="14" aria-hidden="true" />
      <circle className="ex-port" cx={item.x + (type === 'handoff' ? 0 : item.width / 2)}
        cy={type === 'handoff' ? middle : item.y} r="2.5" />
      {type !== 'terminal' && type !== 'handoff' && <circle className="ex-port" cx={item.x + item.width / 2} cy={item.y + item.height} r="2.5" />}
      {label && <text className="ex-node-type" x={item.x + leading} y={item.y + 13}>{label}</text>}
      {draftLabel(mark) && <circle className="ex-draft-dot" cx={item.x + item.width - 9} cy={item.y + 9} r="3" />}
      {composed && item.step && <line className="ex-node-rule" x1={item.x + 10} x2={item.x + item.width - 10}
        y1={item.y + item.height} y2={item.y + item.height} />}
      {lines.map((line, i) => <text className="ex-node-title" key={i}
        x={item.x + leading} y={firstLine + i * 16}>{line}</text>)}
    </g>
  );
}

function Lane({ x, width, height, title, alt }) {
  return (
    <>
      <rect className={'ex-lane' + (alt ? ' ex-lane-alt' : '')} x={x} y="12" width={width} height={height - 24} rx="8" />
      <rect className={'ex-lane-head' + (alt ? ' ex-lane-head-alt' : '')}
        x={x + 1} y="13" width={width - 2} height="24" rx="7" />
      <text className="ex-lane-title" x={x + 11} y="32">{title}</text>
    </>
  );
}

function Arrow({ edge, marker, style, active, related }) {
  const label = edge.spawn ? t('Starts') : edge.label;
  const pinned = !edge.bend && label && (style !== 'focus' || active);
  const pillWidth = label.length * 6.3 + 14;
  return (
    <g>
      <path className={['ex-edge', edge.spawn && 'is-spawn', edge.withinPhase && 'is-within-phase', related && 'is-related', active && 'is-active'].filter(Boolean).join(' ')}
        d={edge.d} markerEnd={edge.withinPhase ? undefined : `url(#${marker}${edge.spawn || active ? '-spawn' : ''})`}>
        {label && <title>{label}</title>}
      </path>
      {pinned && <>
        <rect className="ex-edge-label-bg" x={edge.x - pillWidth / 2}
          y={edge.y - 11} width={pillWidth} height="17" rx="8.5" />
        <text className="ex-edge-label" x={edge.x} y={edge.y}>{label}</text>
      </>}
    </g>
  );
}

export function StepLogic({ step }) {
  const [open, setOpen] = useState(false);
  const opener = useRef(null);
  const dialog = useRef(null);
  const titleId = useId();
  useLayoutEffect(() => {
    if (!open) return;
    const element = dialog.current;
    element.showModal();
    return () => { if (element.open) element.close(); };
  }, [open]);
  const close = () => {
    dialog.current.close();
    setOpen(false);
    opener.current?.focus({ preventScroll: true });
  };
  return (
    <>
      <button ref={opener} className="btn small ex-step-logic" type="button" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        <GitBranch size={15} aria-hidden="true" /> {t('Open step logic')}
      </button>
      {open && <dialog ref={dialog} className="ex-step-dialog" aria-labelledby={titleId}
        onCancel={(event) => { event.preventDefault(); event.stopPropagation(); close(); }}
        onKeyDown={(event) => event.stopPropagation()}>
        <header className="ex-step-dialog-head">
          <h2 id={titleId}>{step.n}</h2>
          <button className="btn small" type="button" onClick={close}>
            <ArrowLeft size={15} aria-hidden="true" /> {t('Back to the step')}
          </button>
        </header>
        <div className="ex-step-dialog-body">
          <StepDecisionFlow flow={step.flow} title={step.n} />
        </div>
      </dialog>}
    </>
  );
}

function Details({ ix, fn, item, mark, extra, onDetails, onEnter, back, onBack }) {
  if (!item) return null;
  const { address, target, meeting, step } = item;
  const detailAddress = meeting ? 's-' + meeting.id : address;
  const d = describe(ix, detailAddress);
  const context = target || d?.fn || fn;
  const thread = threadOf(ix, context.svc, context.th);
  const calls = step ? functionMessages(d?.fn || fn, d?.number) : [];
  const phase = step?.phase ? ix.fn.get(step.phase) : null;
  const transitions = Array.isArray(step?.next) ? step.next.filter((connection) => connection?.label) : [];
  return (
    <aside className="ex-detail" aria-label={t('Description')}>
      <header className="ex-detail-head" aria-live="polite">
        {thread && <span className="ex-context">{[thread.n, phase?.n].filter(Boolean).join(' · ')}</span>}
        <h3>{target ? target.n : step.n}</h3>
        {phase && (documentedAsPlanned(phase) || documentedAsPlanned(step)) && <span className="ex-context">{t('Planned')}</span>}
        {draftLabel(mark) && <span className="ex-context">{draftLabel(mark)}</span>}
      </header>
      <div className="ex-detail-body">
        {step?.flow && <StepLogic key={detailAddress} step={step} />}
        {extra}
        {step && <Markdown className="sys-md">{step.d}</Markdown>}
        {step?.dec && <p><strong>{step.dec}</strong></p>}
        {target && <Markdown className="sys-md">{meeting.t || target.goal}</Markdown>}
        {transitions.length > 0 && (
          <>
            <h4>{t('Transitions')}</h4>
            <ul>
              {transitions.map((connection) => (
                <li key={connection.to}>{connection.label} → {describe(ix, connection.to)?.title}</li>
              ))}
            </ul>
          </>
        )}
        {calls.length > 0 && !extra && (
          <details className="ex-call-details">
            <summary>{t('Calls of the step')}</summary>
            <ol>
              {calls.map((call, i) => (
                <li key={i}>
                  <b>{ix.participants[call.from]?.n || call.from}</b> → <b>{ix.participants[call.to]?.n || call.to}</b>{' · '}{call.label}
                </li>
              ))}
            </ol>
          </details>
        )}
      </div>
      <footer className="ex-detail-actions">
        {target && <button className="btn small primary" type="button" onClick={() => onEnter(target)}>
          <ArrowDownRight size={14} /> {t('Open the execution flow')}
        </button>}
        {back && <button className="btn small" type="button" onClick={onBack}>
          <ArrowLeft size={14} /> {t('Back to the previous step')}
        </button>}
        {onDetails && <button className="btn small" type="button" onClick={() => onDetails(detailAddress)}>
          <PanelRightOpen size={14} /> {t('Details and tasks')}
        </button>}
      </footer>
    </aside>
  );
}

const entryLabel = (fn) => [fn.n, fn.entry].filter(Boolean).join(' · ');

export default function ExecutionFlow({ ix, service, process, thread, initialFunction, initialStep, ctx, navigation, scenario }) {
  const marker = useId();
  const groups = useMemo(() => (process ? [process] : service?.procs || []).flatMap((p) =>
    (p.threads || []).filter((item) => !thread || item.id === thread).map((item) => ({
      key: p.id + '-' + item.id,
      title: [p.n, item.n].filter(Boolean).join(' · '),
      functions: (item.f || []).map((id) => ix.fn.get(id)).filter(Boolean),
    })).filter((group) => group.functions.length)
  ), [ix, service, process, thread]);
  const functions = groups.flatMap((group) => group.functions);
  const defaultFunction = initialFunction
    || functions.find((fn) => fn.steps?.some((step) => Array.isArray(step.next) && step.next.length > 1))
    || functions.find((fn) => fn.steps?.length) || functions[0];
  const [picked, setPicked] = useState(null);
  const [comparison, setComparison] = useState(comparisonStyle);
  const style = comparison ?? (scenario ? DEFAULT_EXECUTION_STYLE : 'compact');
  const compact = Boolean(scenario) || style === 'compact';
  const canvas = useRef(null);
  const fn = defaultFunction;
  const model = useMemo(() => executionGraph(ix, fn, style), [ix, fn, style]);
  const selected = scenario ? scenario.step : model.local.some((node) => node.address === ctx.sel)
    ? ctx.sel : picked || navigation?.restored?.address || initialStep;
  useLayoutEffect(() => {
    const saved = navigation?.restored;
    if (saved && canvas.current) {
      canvas.current.scrollTo(saved.left, saved.top);
      for (const card of canvas.current.querySelectorAll('[data-ex-step]')) {
        if (card.dataset.exStep === saved.address) card.focus({ preventScroll: true });
      }
    }
  }, [navigation?.restored]);
  const externalStep = scenario?.sequence && selected ? describe(ix, selected) : null;
  const externalItem = externalStep?.kind === 'step' ? { address: selected, step: externalStep.step } : null;
  const item = [...model.local, ...model.launched].find((node) => node.address === selected) || externalItem || model.local[0];
  const scenarioKey = scenario?.key;
  const scrolls = scenario?.scrolls;
  function rememberScroll() {
    if (!scrolls || !canvas.current) return;
    const { scrollLeft: left, scrollTop: top } = canvas.current;
    scrolls.set(scenarioKey, { left, top, address: item?.address });
  }
  function showStep(address, focus = false) {
    const viewport = canvas.current;
    const card = viewport?.querySelector('[data-ex-step="' + CSS.escape(address) + '"]');
    if (!card) return;
    const y = card.getBoundingClientRect().top - viewport.getBoundingClientRect().top + viewport.scrollTop;
    viewport.scrollTo(viewport.scrollLeft, Math.max(0, y - 68));
    if (focus) card.focus({ preventScroll: true });
  }
  useLayoutEffect(() => {
    if (!scrolls || !canvas.current) return;
    const saved = scrolls.get(scenarioKey);
    if (saved?.address === item?.address) canvas.current.scrollTo(saved.left, saved.top);
    else if (item && scenario.step) showStep(item.address);
  }, [scrolls, scenarioKey]);
  const following = scenario?.outcome?.from === item?.address ? scenario?.outcome?.next : undefined;
  const trace = useMemo(() => executionTrace(model.arrows, item?.address, following), [model.arrows, item?.address, following]);
  if (!fn) return <p className="sys-lead">{t('This part has no threads of its own.')}</p>;
  const pickStep = (address) => {
    if (ctx.sel && ctx.sel !== address) ctx.select(null);
    if (scenario) scenario.onPick(address);
    else setPicked(address);
  };
  const revealStep = (address) => {
    if (address !== item?.address) pickStep(address);
    showStep(address, true);
  };
  const enter = (target) => {
    if (scenario) scenario.onOpen('f-' + target.id);
    else navigation.enter(target.id, {
      address: item.address, left: canvas.current.scrollLeft, top: canvas.current.scrollTop,
    });
  };
  const knownOption = functions.some((entry) => entry.id === fn.id);
  const markFor = (node) => ctx.marks?.get(node.meeting ? 's-' + node.meeting.id : node.address);
  function changeStyle(value) {
    const url = new URL(location.href);
    url.searchParams.set('flowStyle', value);
    history.replaceState(history.state, '', url);
    setComparison(value);
  }
  const graphId = marker + '-diagram';
  const related = scenario ? [] : ix.scenarios.filter((flow) => Array.isArray(flow.execution) && flow.execution.includes(fn.id));
  return (
    <div className={scenario ? "ex-flow ex-scenario" : "ex-flow"} data-style={style}>
      <div className="ex-toolbar">
        {scenario ? <label>
          <span>{t('Part of the flow')}</span>
          <select value={item?.step?.phase || ''} aria-controls={graphId} onChange={(event) => {
            const start = model.local.find((node) => node.step.phase === event.target.value);
            if (start) revealStep(start.address);
          }}>
            {model.phases.map(({ fn: part }) => <option key={part.id} value={part.id}>{part.n}</option>)}
          </select>
        </label> : <label>
          <span>{t('Entry point')}</span>
          <select value={fn.id} aria-controls={graphId} onChange={(event) => navigation.choose(event.target.value)}>
            {!knownOption && <option value={fn.id}>{entryLabel(fn)}</option>}
            {groups.map((group) => (
              <optgroup key={group.key} label={group.title}>
                {group.functions.map((entry) => <option key={entry.id} value={entry.id}>{entryLabel(entry)}</option>)}
              </optgroup>
            ))}
          </select>
        </label>}
        {related.map((flow) => <a className="btn small" key={flow.id} href={'#w-' + flow.id}>{flow.n}</a>)}
        {model.thread?.proc?.n && <span className="ex-context">{model.thread.proc.n}</span>}
        {comparison && <div className="ex-styles" role="group" aria-label={t('Diagram style')}>
          {Object.entries(styles()).map(([value, name]) => (
            <button type="button" className="btn small" key={value} data-flow-style={value}
              aria-pressed={style === value} onClick={() => changeStyle(value)}>{name}</button>
          ))}
        </div>}
      </div>
      {model.local.length ? (
        <div className="ex-body">
          <div className={'ex-canvas' + (scenario?.sequence ? ' is-sequence' : '')} ref={canvas} id={graphId}
            role="region" aria-label={scenario?.sequence ? t('Sequence') : t('Execution diagram')}
            onScroll={scrolls ? rememberScroll : undefined}>
            {scenario?.sequence ? <ComposedSequence ix={ix} selected={item?.address} onStep={pickStep} {...scenario.sequence} /> : <svg className="ex-graph" width={model.width} height={model.height} viewBox={`0 0 ${model.width} ${model.height}`}
              style={{ '--ex-graph-width': model.width + 'px' }} aria-label={fn.n}>
              <defs>
                <marker id={marker} viewBox="0 0 8 8" refX="7" refY="4" markerWidth={compact ? 5 : 7} markerHeight={compact ? 5 : 7} orient="auto">
                  <path d="M0 0L8 4L0 8Z" fill="var(--ex-wire, var(--sys-wire))" />
                </marker>
                <marker id={marker + '-spawn'} viewBox="0 0 8 8" refX="7" refY="4" markerWidth={compact ? 5 : 7} markerHeight={compact ? 5 : 7} orient="auto">
                  <path d="M0 0L8 4L0 8Z" fill="var(--ex-active, var(--sys-focus))" />
                </marker>
              </defs>
              <Lane x={16} width={model.localWidth} height={model.height} title={model.thread?.n || fn.n} />
              {model.launched.length > 0 && <Lane x={model.remoteX} width={model.remoteWidth}
                height={model.height} title={t('Separate threads')} alt />}
              {model.phases.map(({ fn: part, x, y, width, height }) => {
                const planned = documentedAsPlanned(part);
                const plan = planned ? t('Planned') : '';
                const hasEntry = part.entry || plan;
                return <g className="ex-phase" key={part.id} data-ex-phase={part.id}>
                  <title>{[part.n, part.entry, plan].filter(Boolean).join(' · ')}</title>
                  <rect className="ex-phase-box" x={x} y={y} width={width} height={height} rx="9" />
                  <rect className="ex-phase-accent" x={x + 9} y={y + 9} width="23" height="23" rx="6" />
                  <Layers className="ex-phase-icon" x={x + 13.5} y={y + 13.5} width="14" height="14" />
                  <text className="ex-phase-title" x={x + 40} y={y + (hasEntry ? 17 : 25)}>{cardLines(part.n, 27)[0]}</text>
                  {hasEntry && <foreignObject x={x + 40} y={y + 20} width={width - 51} height="15">
                    <div className="ex-phase-entry">
                      {part.entry && <span className="ex-phase-reference">{part.entry}</span>}
                      {plan && <span>{part.entry ? '· ' : ''}{plan}</span>}
                    </div>
                  </foreignObject>}
                  <line className="ex-phase-rule" x1={x + 9} y1={y + 37} x2={x + width - 9} y2={y + 37} />
                </g>;
              })}
              {model.arrows.map((edge) => <Arrow key={edge.from + ':' + edge.to} edge={edge} marker={marker} style={style}
                active={trace.active.has(edge)} related={edge.to === item?.address || (edge.from === item?.address && trace.active.has(edge))} />)}
              {model.local.map((node, i) => {
                const type = node.step.dec || node.step.next?.length > 1 ? 'decision'
                  : Array.isArray(node.step.next) && node.step.next.length === 0 ? 'terminal' : i === 0 ? 'start' : 'step';
                return <Card key={node.address} item={node} selected={item?.address === node.address} title={node.step.n}
                  type={type} style={style} composed={Boolean(scenario)} onPath={trace.nodes.has(node.address)} muted={ctx.lit && !ctx.lit.has(node.address)}
                  mark={markFor(node)} onPick={() => pickStep(node.address)} />;
              })}
              {model.launched.map((node) => <Card key={node.address} item={node} selected={item?.address === node.address}
                title={node.target.n} type="handoff" style={style} composed={Boolean(scenario)} onPath={trace.nodes.has(node.address)}
                mark={markFor(node)} onPick={() => pickStep(node.address)} />)}
            </svg>}
          </div>
          <Details key={item?.address} ix={ix} fn={fn} item={item} mark={item && markFor(item)} onDetails={ctx.select} onEnter={enter}
            extra={item && scenario?.renderStep(item.address, revealStep, rememberScroll)} back={Boolean(navigation?.back)} onBack={navigation?.back} />
        </div>
      ) : <p className="sys-lead">{t('This function has no documented steps.')}</p>}
    </div>
  );
}
