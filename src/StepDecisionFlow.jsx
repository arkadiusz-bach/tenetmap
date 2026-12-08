import dagre from '@dagrejs/dagre';
import { ArrowDownRight, ArrowRight, Ban, CircleDot, GitBranch } from 'lucide-react';
import React, { useId, useMemo } from 'react';
import './stepDecisionFlow.css';

const icons = { action: CircleDot, decision: GitBranch, end: ArrowDownRight, blocked: Ban };
const CARD_WIDTH = 216;

function layoutFlow({ nodes }) {
  const graph = new dagre.graphlib.Graph({ multigraph: true });
  graph.setGraph({ rankdir: 'TB', nodesep: 30, ranksep: 33, marginx: 16, marginy: 16 });
  const key = (nodeId) => 'step-' + nodeId;
  const byId = new Map(nodes.map((node) => [node.id, node]));
  for (const node of nodes) {
    graph.setNode(key(node.id), { width: CARD_WIDTH, height: node.d ? 100 : 70 });
  }
  for (const node of nodes) {
    for (const [i, edge] of (node.next || []).entries()) {
      if (!byId.has(edge.to)) continue;
      graph.setEdge(key(node.id), key(edge.to), {
        from: node.id,
        to: edge.to,
        label: edge.label,
        width: edge.label ? Math.min(174, Math.max(34, edge.label.length * 7 + 16)) : 0,
        height: edge.label ? 22 : 0,
        labelpos: 'c',
        kind: byId.get(edge.to).kind,
      }, String(i));
    }
  }
  dagre.layout(graph);
  return {
    ...graph.graph(),
    cards: nodes.map((node) => ({ node, ...graph.node(key(node.id)) })),
    routes: graph.edges().map((edge) => graph.edge(edge)),
    byId,
  };
}

function NodeLabel({ node }) {
  const Icon = icons[node.kind] || CircleDot;
  return (
    <>
      <span className="step-decision-icon"><Icon size={15} aria-hidden="true" /></span>
      <div className="step-decision-node-label">
        <strong>{node.n}</strong>
        {node.d && <p>{node.d}</p>}
      </div>
    </>
  );
}

export default function StepDecisionFlow({ flow, title }) {
  const id = useId();
  const model = useMemo(() => layoutFlow(flow), [flow]);
  return (
    <div className="step-decision-flow">
      <div className="step-decision-diagram" role="region" tabIndex={0} aria-label={title}>
        <svg data-decision-graph width={model.width} height={model.height}
          viewBox={`0 0 ${model.width} ${model.height}`} aria-hidden="true">
          <defs>
            <marker id={id} viewBox="0 0 8 8" refX="8" refY="4" markerWidth="7" markerHeight="7" orient="auto">
              <path d="M0 0L8 4L0 8Z" fill="context-stroke" />
            </marker>
          </defs>
          {model.routes.map(({ from, to, points, label, x, y, width, height, kind }) => (
            <g key={`${from}:${to}`} className="step-decision-route" data-decision-from={from} data-decision-to={to} data-decision-kind={kind}>
              <title>{label}</title>
              <path d={'M' + points.map((point) => `${point.x},${point.y}`).join('L')} markerEnd={`url(#${id})`} />
              {label && <foreignObject x={x - width / 2} y={y - height / 2} width={width} height={height}>
                <div className="step-decision-route-label"><span>{label}</span></div>
              </foreignObject>}
            </g>
          ))}
          {model.cards.map(({ node, x, y, width, height }) => (
            <g key={node.id} data-decision-node={node.id} data-decision-kind={node.kind}>
              <title>{[node.n, node.d].filter(Boolean).join('\n')}</title>
              <foreignObject x={x - width / 2} y={y - height / 2} width={width} height={height}>
                <div className="step-decision-card"><NodeLabel node={node} /></div>
              </foreignObject>
            </g>
          ))}
        </svg>
      </div>
      <ol className="step-decision-list" aria-label={title}>
        {[...model.cards].sort((a, b) => a.y - b.y || a.x - b.x).map(({ node }) => (
          <li key={node.id} data-decision-node={node.id} data-decision-kind={node.kind}>
            <div className="step-decision-card"><NodeLabel node={node} /></div>
            {node.next?.length > 0 && <ul>
              {node.next.map(({ to, label }) => {
                const target = model.byId.get(to);
                return target && <li key={to} data-decision-from={node.id} data-decision-to={to} data-decision-kind={target.kind}>
                  {label && <span className="step-decision-list-label">{label}</span>}
                  <ArrowRight size={13} aria-hidden="true" />
                  <span>{target.n}</span>
                </li>;
              })}
            </ul>}
          </li>
        ))}
      </ol>
    </div>
  );
}
