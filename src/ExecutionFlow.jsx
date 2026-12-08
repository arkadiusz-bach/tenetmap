import React, { useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ArrowDownRight, ArrowLeft, ArrowUpRight, Check, CircleDot, PanelRightOpen, Play, Split } from 'lucide-react';
import { t } from './i18n.mjs';
import Markdown from './Markdown.jsx';
import { describe, functionMessages, threadOf } from './system.mjs';
import { executionGraph, executionTrace } from './executionGraph.mjs';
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
  return Object.hasOwn(styles(), name) ? name : 'standard';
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

function Card({ item, selected, title, mark, muted, type, style, onPath, onPick }) {
  const styled = style !== 'standard';
  const lines = cardLines(title, style === 'cards' || style === 'focus' ? 23 : 22);
  const Icon = symbols[type];
  const leading = style === 'cards' ? 40 : style === 'focus' ? 33 : 11;
  const label = style === 'lanes' ? typeLabel(type) : null;
  const middle = item.y + item.height / 2;
  const firstLine = label ? middle + 2 - (lines.length - 1) * 3 : middle + (lines.length === 1 ? 4 : -4);
  return (
    <g className={['ex-node', 'is-' + type, selected && 'is-selected', onPath && 'is-on-path',
      mark && !styled && 'd-' + mark, muted && 'is-muted'].filter(Boolean).join(' ')}
      data-ex-step={item.address} data-draft={styled ? mark : undefined} role="button" tabIndex={0}
      aria-label={title} aria-description={styled ? draftLabel(mark) : undefined} aria-pressed={selected}
      onClick={onPick} onKeyDown={(event) => {
        if (event.key !== 'Enter' && event.key !== ' ') return;
        event.preventDefault();
        event.stopPropagation();
        onPick();
      }}>
      <title>{title}</title>
      <rect className="ex-node-box" x={item.x} y={item.y} width={item.width} height={item.height} rx="8" />
      {styled && <>
        <rect className="ex-node-icon-bg" x={item.x + 10} y={middle - 11} width="22" height="22" rx="6" />
        <Icon className="ex-node-icon" x={item.x + 14} y={middle - 7} width="14" height="14" aria-hidden="true" />
        <circle className="ex-port" cx={item.x + (type === 'handoff' ? 0 : item.width / 2)}
          cy={type === 'handoff' ? middle : item.y} r="2.5" />
        {type !== 'terminal' && type !== 'handoff' && <circle className="ex-port" cx={item.x + item.width / 2} cy={item.y + item.height} r="2.5" />}
        {label && <text className="ex-node-type" x={item.x + leading} y={item.y + 13}>{label}</text>}
        {draftLabel(mark) && <circle className="ex-draft-dot" cx={item.x + item.width - 9} cy={item.y + 9} r="3" />}
      </>}
      {lines.map((line, i) => <text className="ex-node-title" key={i}
        x={item.x + leading} y={firstLine + i * 16}>{line}</text>)}
    </g>
  );
}

function Lane({ x, width, height, title, alt, styled }) {
  return (
    <>
      <rect className={'ex-lane' + (alt ? ' ex-lane-alt' : '')} x={x} y="12" width={width} height={height - 24} rx="8" />
      {styled && <rect className={'ex-lane-head' + (alt ? ' ex-lane-head-alt' : '')}
        x={x + 1} y="13" width={width - 2} height="24" rx="7" />}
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
      <path className={['ex-edge', edge.spawn && 'is-spawn', related && 'is-related', active && 'is-active'].filter(Boolean).join(' ')}
        d={edge.d} markerEnd={`url(#${marker}${edge.spawn || (style !== 'standard' && active) ? '-spawn' : ''})`}>
        {label && <title>{label}</title>}
      </path>
      {pinned && <>
        {style !== 'standard' && <rect className="ex-edge-label-bg" x={edge.x - pillWidth / 2}
          y={edge.y - 11} width={pillWidth} height="17" rx="8.5" />}
        <text className="ex-edge-label" x={edge.x} y={edge.y}>{label}</text>
      </>}
    </g>
  );
}

function Details({ ix, fn, item, style, mark, onDetails, onEnter, back, onBack }) {
  if (!item) return null;
  const { address, target, meeting, step } = item;
  const detailAddress = meeting ? 's-' + meeting.id : address;
  const d = describe(ix, detailAddress);
  const thread = target ? threadOf(ix, target.svc, target.th) : threadOf(ix, fn.svc, fn.th);
  const calls = step ? functionMessages(fn, d?.number) : [];
  const transitions = Array.isArray(step?.next) ? step.next.filter((connection) => connection?.label) : [];
  return (
    <aside className="ex-detail" aria-label={t('Description')}>
      <header className="ex-detail-head" aria-live="polite">
        {thread && <span className="ex-context">{thread.n}</span>}
        <h3>{target ? target.n : step.n}</h3>
        {style !== 'standard' && draftLabel(mark) && <span className="ex-context">{draftLabel(mark)}</span>}
      </header>
      <div className="ex-detail-body">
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
        {calls.length > 0 && (
          <details className="ex-call-details" open={style === 'standard' ? true : undefined}>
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

export default function ExecutionFlow({ ix, service, process, thread, initialFunction, initialStep, ctx, navigation }) {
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
  const [style, setStyle] = useState(comparisonStyle);
  const canvas = useRef(null);
  const fn = defaultFunction;
  const model = useMemo(() => executionGraph(ix, fn, style), [ix, fn, style]);
  const selected = model.local.some((node) => node.address === ctx.sel)
    ? ctx.sel : picked || navigation.restored?.address || initialStep;
  useLayoutEffect(() => {
    const saved = navigation.restored;
    if (saved && canvas.current) {
      canvas.current.scrollTo(saved.left, saved.top);
      for (const card of canvas.current.querySelectorAll('[data-ex-step]')) {
        if (card.dataset.exStep === saved.address) card.focus({ preventScroll: true });
      }
    }
  }, [navigation.restored]);
  const item = [...model.local, ...model.launched].find((node) => node.address === selected) || model.local[0];
  const trace = useMemo(() => executionTrace(model.arrows, item?.address), [model.arrows, item?.address]);
  if (!fn) return <p className="sys-lead">{t('This part has no threads of its own.')}</p>;
  const pickStep = (address) => {
    if (ctx.sel && ctx.sel !== address) ctx.select(null);
    setPicked(address);
  };
  const enter = (target) => navigation.enter(target.id, {
    address: item.address, left: canvas.current.scrollLeft, top: canvas.current.scrollTop,
  });
  const knownOption = functions.some((entry) => entry.id === fn.id);
  const styled = style !== 'standard';
  const markFor = (node) => ctx.marks?.get(node.meeting ? 's-' + node.meeting.id : node.address);
  function changeStyle(value) {
    const url = new URL(location.href);
    url.searchParams.set('flowStyle', value);
    history.replaceState(history.state, '', url);
    setStyle(value);
  }
  const graphId = marker + '-diagram';
  return (
    <div className="ex-flow" data-style={style}>
      <div className="ex-toolbar">
        <label>
          <span>{t('Entry point')}</span>
          <select value={fn.id} aria-controls={graphId} onChange={(event) => navigation.choose(event.target.value)}>
            {!knownOption && <option value={fn.id}>{entryLabel(fn)}</option>}
            {groups.map((group) => (
              <optgroup key={group.key} label={group.title}>
                {group.functions.map((entry) => <option key={entry.id} value={entry.id}>{entryLabel(entry)}</option>)}
              </optgroup>
            ))}
          </select>
        </label>
        {model.thread?.proc?.n && <span className="ex-context">{model.thread.proc.n}</span>}
        {styled && <div className="ex-styles" role="group" aria-label={t('Diagram style')}>
          {Object.entries(styles()).map(([value, name]) => (
            <button type="button" className="btn small" key={value} data-flow-style={value}
              aria-pressed={style === value} onClick={() => changeStyle(value)}>{name}</button>
          ))}
        </div>}
      </div>
      {model.local.length ? (
        <div className="ex-body">
          <div className="ex-canvas" ref={canvas} id={graphId} role="region" aria-label={t('Execution diagram')}>
            <svg className="ex-graph" width={model.width} height={model.height} viewBox={`0 0 ${model.width} ${model.height}`}
              style={{ '--ex-graph-width': model.width + 'px' }} aria-label={fn.n}>
              <defs>
                <marker id={marker} viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto">
                  <path d="M0 0L8 4L0 8Z" fill="var(--ex-wire, var(--sys-wire))" />
                </marker>
                <marker id={marker + '-spawn'} viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto">
                  <path d="M0 0L8 4L0 8Z" fill="var(--ex-active, var(--sys-focus))" />
                </marker>
              </defs>
              <Lane x={16} width={model.localWidth} height={model.height} title={model.thread?.n || fn.n} styled={styled} />
              {model.launched.length > 0 && <Lane x={model.remoteX} width={model.remoteWidth}
                height={model.height} title={t('Separate threads')} alt styled={styled} />}
              {model.arrows.map((edge) => <Arrow key={edge.from + ':' + edge.to} edge={edge} marker={marker} style={style}
                active={trace.active.has(edge)} related={edge.from === item?.address || edge.to === item?.address} />)}
              {model.local.map((node, i) => {
                const type = node.step.dec || node.step.next?.length > 1 ? 'decision'
                  : Array.isArray(node.step.next) && node.step.next.length === 0 ? 'terminal' : i === 0 ? 'start' : 'step';
                return <Card key={node.address} item={node} selected={item?.address === node.address} title={node.step.n}
                  type={type} style={style} onPath={trace.nodes.has(node.address)} muted={ctx.lit && !ctx.lit.has(node.address)}
                  mark={markFor(node)} onPick={() => pickStep(node.address)} />;
              })}
              {model.launched.map((node) => <Card key={node.address} item={node} selected={item?.address === node.address}
                title={node.target.n} type="handoff" style={style} onPath={trace.nodes.has(node.address)}
                mark={markFor(node)} onPick={() => pickStep(node.address)} />)}
            </svg>
          </div>
          <Details ix={ix} fn={fn} item={item} style={style} mark={item && markFor(item)} onDetails={ctx.select} onEnter={enter} back={Boolean(navigation.back)} onBack={navigation.back} />
        </div>
      ) : <p className="sys-lead">{t('This function has no documented steps.')}</p>}
    </div>
  );
}
