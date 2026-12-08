import React, { useId } from 'react';
import { t } from './i18n.mjs';
import { documentedAsPlanned } from './executionGraph.mjs';
import { scenarioExecutionLanes } from './scenarioExecutionSequence.mjs';
import SequenceArrow from './SequenceArrow.jsx';

const GUTTER = 214;
const LANE = 104;
const TOP = 60;
const heights = { phase: 32, step: 24, message: 32 };

function fitted(text, limit) {
  return text.length > limit ? text.slice(0, limit - 1) + '…' : text;
}

export default function ComposedSequence({ ix, lanes: order, rows, activeMessage, selected, onStep, onMessage }) {
  const marker = useId();
  const lanes = scenarioExecutionLanes(ix, order, rows);
  const x = Object.fromEntries(lanes.map((lane, i) => [lane, GUTTER + i * LANE + LANE / 2]));
  const width = GUTTER + lanes.length * LANE + 14;
  let height = TOP;
  const positions = rows.map((row) => {
    const y = height;
    height += heights[row.kind];
    return { ...row, y };
  });
  const stepsWithMessages = new Set(rows.filter((row) => row.kind === 'message').map((row) => row.step?.id));
  const selectStep = (event, address) => {
    if (event.key !== 'Enter' && event.key !== ' ') return;
    event.preventDefault();
    onStep(address);
  };
  return (
    <svg className="ex-graph ex-sequence" width={width} height={height + 12} viewBox={`0 0 ${width} ${height + 12}`}
      aria-label={t('Sequence')} style={{ '--ex-sequence-width': width + 'px' }}>
      <defs>
        <marker id={marker} viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
          <path d="M0 0L8 4L0 8Z" fill="var(--sys-wire)" />
        </marker>
        <marker id={marker + '-active'} viewBox="0 0 8 8" refX="7" refY="4" markerWidth="6" markerHeight="6" orient="auto">
          <path d="M0 0L8 4L0 8Z" fill="var(--sys-focus)" />
        </marker>
      </defs>
      {lanes.map((lane) => {
        const name = ix.participants[lane]?.n || lane;
        const connected = activeMessage && (activeMessage.from === lane || activeMessage.to === lane);
        return (
          <g key={lane} data-seq-lane={lane} className={connected ? 'is-connected' : undefined}>
            <title>{name}</title>
            <line className="ex-sequence-lifeline" x1={x[lane]} y1="48" x2={x[lane]} y2={height} />
            <rect className="ex-sequence-header" x={x[lane] - LANE / 2 + 4} y="12" width={LANE - 8} height="34" rx="6" />
            <foreignObject x={x[lane] - LANE / 2 + 11} y="12" width={LANE - 22} height="34">
              <div className="ex-sequence-participant"><span>{name}</span></div>
            </foreignObject>
          </g>
        );
      })}
      {positions.map((row) => {
        const { y, phase, step, message } = row;
        if (row.kind === 'phase') {
          const title = documentedAsPlanned(phase) ? phase.n + ' · ' + t('Planned') : phase.n;
          return <g key={'phase-' + phase.id} data-seq-phase={phase.id}>
            <title>{title}</title>
            <rect className="ex-sequence-phase" x="9" y={y + 3} width={width - 18} height="25" rx="6" />
            <text className="ex-sequence-phase-name" x="22" y={y + 20}>{title}</text>
          </g>;
        }
        if (row.kind === 'step') {
          const on = selected === step.id;
          const local = !stepsWithMessages.has(step.id);
          const lane = local && Object.hasOwn(x, step.lane) ? step.lane : null;
          const participant = lane && (ix.participants[lane]?.n || lane);
          const label = participant ? `${step.n} · ${participant}` : step.n;
          return <g key={'step-' + step.id} className={'ex-sequence-step' + (on ? ' is-selected' : '')}
            role="button" tabIndex={0} aria-label={label} aria-pressed={on}
            data-seq-step={step.id} data-ex-step={step.id} data-local={local}
            onClick={() => onStep(step.id)} onKeyDown={(event) => selectStep(event, step.id)}>
            <title>{label}</title>
            <rect x="11" y={y + 1} width={width - 22} height="22" rx="4" />
            <circle className="ex-sequence-step-marker" cx="25" cy={y + 12} r="2.5" />
            <text className="ex-sequence-step-title" x="35" y={y + 16}>{fitted(step.n, 28)}</text>
            {lane && <g className="ex-sequence-local" data-seq-local-lane={lane} aria-hidden="true">
              <line x1={x[lane]} y1={y + 1} x2={x[lane]} y2={y + 23} />
              <circle cx={x[lane]} cy={y + 12} r="4" />
            </g>}
          </g>;
        }
        const on = message === activeMessage;
        return (
          <g key={'message-' + message.number} className={'ex-sequence-arrow' + (on ? ' is-active' : '')} data-seq-owner={step?.id}>
            <SequenceArrow message={message} x1={x[message.from]} x2={x[message.to]} y={y + 18}
              hitX={GUTTER} hitWidth={width - GUTTER - 10} rowHeight={heights.message} selected={on}
              markerEnd={`url(#${marker}${on ? '-active' : ''})`} onSelect={() => onMessage(message, step?.id)} />
          </g>
        );
      })}
    </svg>
  );
}
