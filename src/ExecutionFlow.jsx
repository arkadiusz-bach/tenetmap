import React, { useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ArrowDownRight, ArrowLeft, PanelRightOpen } from 'lucide-react';
import { t } from './i18n.mjs';
import Markdown from './Markdown.jsx';
import { describe, functionMessages, threadOf } from './system.mjs';
import { executionGraph } from './executionGraph.mjs';
import './executionFlow.css';

// SVG cards stay at the same coordinates when a step opens. Keep the full label in the panel and for keyboard users.
function cardLines(name, max = 22) {
  const title = String(name || '');
  if (title.length <= max) return [title];
  const split = title.lastIndexOf(' ', max);
  const position = split > 0 ? split : max;
  const rest = title.slice(position).trim();
  return [title.slice(0, position), rest.length > max ? rest.slice(0, max - 1) + '…' : rest];
}

function Card({ item, selected, title, mark, muted, onPick }) {
  const lines = cardLines(title);
  return (
    <g className={['ex-node', selected && 'is-selected', mark && 'd-' + mark, muted && 'is-muted'].filter(Boolean).join(' ')}
      data-ex-step={item.address} role="button" tabIndex={0} aria-label={title} aria-pressed={selected}
      onClick={onPick} onKeyDown={(event) => {
        if (event.key !== 'Enter' && event.key !== ' ') return;
        event.preventDefault();
        event.stopPropagation();
        onPick();
      }}>
      <title>{title}</title>
      <rect className="ex-node-box" x={item.x} y={item.y} width={item.width} height={item.height} rx="8" />
      {lines.map((line, i) => <text className="ex-node-title" key={i}
        x={item.x + 10} y={item.y + (lines.length === 1 ? 35 : 26 + i * 17)}>{line}</text>)}
    </g>
  );
}

function Details({ ix, fn, item, onDetails, onEnter, back, onBack }) {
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
          <>
            <h4>{t('Calls of the step')}</h4>
            <ol>
              {calls.map((call, i) => (
                <li key={i}>
                  <b>{ix.participants[call.from]?.n || call.from}</b> → <b>{ix.participants[call.to]?.n || call.to}</b>{' · '}{call.label}
                </li>
              ))}
            </ol>
          </>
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
  const canvas = useRef(null);
  const fn = defaultFunction;
  const model = useMemo(() => executionGraph(ix, fn), [ix, fn]);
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
  if (!fn) return <p className="sys-lead">{t('This part has no threads of its own.')}</p>;
  const pickStep = (address) => {
    if (ctx.sel && ctx.sel !== address) ctx.select(null);
    setPicked(address);
  };
  const enter = (target) => navigation.enter(target.id, {
    address: item.address, left: canvas.current.scrollLeft, top: canvas.current.scrollTop,
  });
  const knownOption = functions.some((entry) => entry.id === fn.id);
  const edgeTitle = (edge) => edge.spawn ? t('Starts') : edge.label;
  const graphId = marker + '-diagram';
  return (
    <div className="ex-flow">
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
      </div>
      {model.local.length ? (
        <div className="ex-body">
          <div className="ex-canvas" ref={canvas} id={graphId} role="region" aria-label={t('Execution diagram')}>
            <svg className="ex-graph" width={model.width} height={model.height} viewBox={`0 0 ${model.width} ${model.height}`}
              style={{ '--ex-graph-width': model.width + 'px' }} aria-label={fn.n}>
              <defs>
                <marker id={marker} viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto">
                  <path d="M0 0L8 4L0 8Z" fill="var(--sys-wire)" />
                </marker>
                <marker id={marker + '-spawn'} viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto">
                  <path d="M0 0L8 4L0 8Z" fill="var(--sys-focus)" />
                </marker>
              </defs>
              <rect className="ex-lane" x="16" y="12" width={model.localWidth} height={model.height - 24} rx="8" />
              <text className="ex-lane-title" x="27" y="32">{model.thread?.n || fn.n}</text>
              {model.launched.length > 0 && <>
                <rect className="ex-lane ex-lane-alt" x={model.remoteX} y="12" width={model.remoteWidth} height={model.height - 24} rx="8" />
                <text className="ex-lane-title" x={model.remoteX + 11} y="32">{t('Separate threads')}</text>
              </>}
              {model.arrows.map((edge) => (
                <g key={edge.from + ':' + edge.to}>
                  <path className={'ex-edge' + (edge.spawn ? ' is-spawn' : '') +
                    ([edge.from, edge.to].includes(item?.address) ? ' is-related' : '')} d={edge.d}
                    markerEnd={`url(#${marker}${edge.spawn ? '-spawn' : ''})`}>
                    {edgeTitle(edge) && <title>{edgeTitle(edge)}</title>}
                  </path>
                  {!edge.bend && edgeTitle(edge) && (
                    <text className="ex-edge-label" x={edge.x} y={edge.y}>
                      {edgeTitle(edge)}
                    </text>
                  )}
                </g>
              ))}
              {model.local.map((node) => (
                <Card key={node.address} item={node} selected={item?.address === node.address} title={node.step.n}
                  muted={ctx.lit && !ctx.lit.has(node.address)} mark={ctx.marks?.get(node.address)} onPick={() => pickStep(node.address)} />
              ))}
              {model.launched.map((node) => (
                <Card key={node.address} item={node} selected={item?.address === node.address} title={node.target.n}
                  mark={ctx.marks?.get('s-' + node.meeting.id)} onPick={() => pickStep(node.address)} />
              ))}
            </svg>
          </div>
          <Details ix={ix} fn={fn} item={item} onDetails={ctx.select} onEnter={enter} back={Boolean(navigation.back)} onBack={navigation.back} />
        </div>
      ) : <p className="sys-lead">{t('This function has no documented steps.')}</p>}
    </div>
  );
}
