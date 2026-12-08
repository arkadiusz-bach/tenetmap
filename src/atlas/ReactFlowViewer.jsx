import dagre from '@dagrejs/dagre';
import {
  Background,
  BackgroundVariant,
  Controls,
  Handle,
  MarkerType,
  MiniMap,
  Position,
  ReactFlow,
} from '@xyflow/react';
import {
  ArrowDown,
  ArrowRight,
  BookOpen,
  Code2,
  Cpu,
  Database,
  FileCode,
  GitBranch,
  Layers,
  MessageSquare,
  User,
  X,
} from 'lucide-react';
import React, { useMemo, useState } from 'react';
import { t, tn } from '../i18n.mjs';

const ACCENT_BY_KIND = {
  service: '#0f4c81',
  module: '#33658a',
  file: '#52525b',
  step: '#33658a',
  actor: '#52525b',
  decision: '#b45309',
  class: '#047857',
  interface: '#0d9488',
  struct: '#047857',
  database: '#475569',
  queue: '#475569',
  note: '#b91c1c',
};

const EDGE_LIGHT = {
  flow: '#52525b',
  depends: '#71717a',
  extends: '#047857',
  implements: '#0d9488',
  calls: '#0f4c81',
  reads: '#52525b',
  writes: '#b45309',
  async: '#71717a',
};

const EDGE_DARK = {
  flow: '#a1a1aa',
  depends: '#71717a',
  extends: '#34d399',
  implements: '#2dd4bf',
  calls: '#7dd3fc',
  reads: '#a1a1aa',
  writes: '#fbbf24',
  async: '#a1a1aa',
};

function KindIcon({ kind }) {
  const props = { size: 13 };
  switch (kind) {
    case 'database':
      return <Database {...props} />;
    case 'service':
      return <Cpu {...props} />;
    case 'decision':
      return <GitBranch {...props} />;
    case 'actor':
      return <User {...props} />;
    case 'note':
      return <MessageSquare {...props} />;
    case 'file':
      return <FileCode {...props} />;
    case 'class':
    case 'interface':
    case 'struct':
      return <Code2 {...props} />;
    default:
      return <Layers {...props} />;
  }
}

function AtlasNode({ data, selected }) {
  const n = data.flowNode;
  const accent = ACCENT_BY_KIND[n.kind] || '#52525b';
  const isLR = data.direction === 'LR';
  const isClassLike = n.kind === 'class' || n.kind === 'interface' || n.kind === 'struct';
  const showMembers = data.detailed || isClassLike;

  return (
    <div
      className={`at-rf-node${selected ? ' selected' : ''}`}
      style={{ borderLeftColor: accent }}
    >
      <Handle
        type="target"
        position={isLR ? Position.Left : Position.Top}
        className="at-rf-handle"
      />
      <div className="at-rf-node-head">
        <div className="at-rf-node-name">
          <span className="at-rf-kind-icon" style={{ color: accent }}>
            <KindIcon kind={n.kind} />
          </span>
          <span className="at-rf-node-label" title={n.label}>
            {n.label}
          </span>
        </div>
        <span className="at-rf-node-badge">{n.badge || n.kind}</span>
      </div>

      {n.subtitle && (
        <div className="at-rf-node-subtitle" title={n.subtitle}>
          {n.subtitle}
        </div>
      )}

      {data.detailed && n.description && <p className="at-rf-node-text">{n.description.slice(0, 140)}</p>}

      {showMembers && n.fields?.length > 0 && (
        <div className="at-rf-members">
          {n.fields.slice(0, 5).map((f, i) => (
            <div key={i} className="at-rf-member">
              {f}
            </div>
          ))}
          {n.fields.length > 5 && (
            <div className="at-rf-more">{tn('+{count} field', '+{count} fields', n.fields.length - 5)}</div>
          )}
        </div>
      )}

      {showMembers && n.methods?.length > 0 && (
        <div className="at-rf-members">
          {n.methods.slice(0, 5).map((m, i) => (
            <div key={i} className="at-rf-member method">
              {m}
            </div>
          ))}
          {n.methods.length > 5 && (
            <div className="at-rf-more">{tn('+{count} method', '+{count} methods', n.methods.length - 5)}</div>
          )}
        </div>
      )}

      <Handle
        type="source"
        position={isLR ? Position.Right : Position.Bottom}
        className="at-rf-handle"
        style={{ background: accent }}
      />
    </div>
  );
}

const nodeTypes = { atlasNode: AtlasNode };

function layoutGraph(content, direction, detailed, dark) {
  const nodes = content?.nodes || [];
  const edges = content?.edges || [];
  const g = new dagre.graphlib.Graph();
  g.setDefaultEdgeLabel(() => ({}));
  g.setGraph({
    rankdir: direction,
    nodesep: detailed ? 48 : 36,
    ranksep: direction === 'LR' ? 88 : 68,
    marginx: 32,
    marginy: 32,
  });

  const hasAllManual = nodes.length > 0 && nodes.every((n) => n.position);
  for (const n of nodes) {
    const isClassLike = n.kind === 'class' || n.kind === 'interface' || n.kind === 'struct';
    const showMembers = detailed || isClassLike;
    const memberLines = showMembers
      ? Math.min(n.fields?.length || 0, 5) + Math.min(n.methods?.length || 0, 5)
      : 0;
    const extra = memberLines * 16 + (detailed && n.description ? 48 : 0) + (n.subtitle ? 16 : 0);
    g.setNode(n.id, { width: 244, height: Math.max(62, 52 + extra) });
  }
  for (const e of edges) {
    g.setEdge(e.source, e.target);
  }
  if (!hasAllManual && nodes.length > 0) {
    dagre.layout(g);
  }

  const rfNodes = nodes.map((n) => {
    const pos =
      n.position ||
      (() => {
        const l = g.node(n.id);
        return { x: l.x - l.width / 2, y: l.y - l.height / 2 };
      })();
    return {
      id: n.id,
      type: 'atlasNode',
      position: pos,
      data: { flowNode: n, direction, detailed },
    };
  });

  const pal = dark ? EDGE_DARK : EDGE_LIGHT;
  const rfEdges = edges.map((e, idx) => {
    const color = pal[e.kind] || pal.flow;
    return {
      id: e.id || `e-${idx}-${e.source}-${e.target}`,
      source: e.source,
      target: e.target,
      type: 'smoothstep',
      label: e.label,
      animated: e.animated ?? e.kind === 'async',
      style: {
        stroke: color,
        strokeWidth: 1.5,
        strokeDasharray: e.kind === 'implements' || e.kind === 'async' ? '4 4' : undefined,
      },
      labelStyle: {
        fill: dark ? '#d4d4d8' : '#3f3f46',
        fontSize: 10,
        fontWeight: 500,
        fontFamily: 'IBM Plex Mono, monospace',
      },
      labelBgStyle: { fill: dark ? '#151518' : '#fafafa', fillOpacity: 0.94 },
      labelBgPadding: [5, 2],
      labelBgBorderRadius: 3,
      markerEnd: { type: MarkerType.ArrowClosed, width: 15, height: 15, color },
    };
  });
  return { rfNodes, rfEdges };
}

export default function ReactFlowViewer({
  content,
  defaultDetailed = false,
  dark = false,
  onOpenCode,
  onOpenDoc,
  minHeight,
  showMiniMap = true,
}) {
  const [direction, setDirection] = useState(content?.direction || 'LR');
  const [detailed, setDetailed] = useState(defaultDetailed);
  const [selectedNode, setSelectedNode] = useState(null);

  const { rfNodes, rfEdges } = useMemo(
    () => layoutGraph(content, direction, detailed, dark),
    [content, direction, detailed, dark],
  );

  const isDocNode = (n) => Boolean(onOpenDoc && n?.id?.startsWith('doc:') && n?.codeRef?.path);

  return (
    <div className="at-rf-wrap" style={minHeight ? { minHeight } : undefined}>
      <div className="at-rf-toolbar">
        <button type="button" className={direction === 'LR' ? 'active' : ''} aria-pressed={direction === 'LR'}
          title={t('Left to right')} onClick={() => setDirection('LR')}>
          <ArrowRight size={12} /> LR
        </button>
        <button type="button" className={direction === 'TB' ? 'active' : ''} aria-pressed={direction === 'TB'}
          title={t('Top to bottom')} onClick={() => setDirection('TB')}>
          <ArrowDown size={12} /> TB
        </button>
        <button type="button" className={detailed ? 'active' : ''} onClick={() => setDetailed((v) => !v)}>
          {detailed ? t('Details: on') : t('Compact')}
        </button>
      </div>

      <ReactFlow
        nodes={rfNodes}
        edges={rfEdges}
        nodeTypes={nodeTypes}
        fitView
        fitViewOptions={{ padding: 0.16 }}
        minZoom={0.2}
        maxZoom={2}
        onPaneClick={() => setSelectedNode(null)}
        onNodeClick={(_ev, node) => setSelectedNode(node.data.flowNode)}
        onNodeDoubleClick={(_ev, node) => {
          const fn = node?.data?.flowNode;
          if (!fn) return;
          if (isDocNode(fn)) onOpenDoc(fn.codeRef.path);
          else if (fn.codeRef && onOpenCode) onOpenCode(fn.codeRef);
        }}
      >
        <Background
          variant={BackgroundVariant.Dots}
          color={dark ? '#26262c' : '#e2e2e6'}
          gap={20}
          size={1.2}
        />
        <Controls showInteractive={false} />
        {showMiniMap && (
          <MiniMap
            nodeColor={dark ? '#3f3f46' : '#dcdce1'}
            maskColor={dark ? 'rgba(16,16,18,0.72)' : 'rgba(250,250,250,0.75)'}
            pannable
            zoomable
          />
        )}
      </ReactFlow>

      {selectedNode && (
        <div className="at-rf-inspector">
          <div className="at-rf-inspector-head">
            <div>
              <span className="at-badge">{selectedNode.badge || selectedNode.kind}</span>
              <h3>{selectedNode.label}</h3>
            </div>
            <button type="button" className="at-icon-btn" onClick={() => setSelectedNode(null)} aria-label={t('Close')}
              title={t('Close')}>
              <X size={15} />
            </button>
          </div>
          <div className="at-rf-inspector-body">
            {selectedNode.description && <p>{selectedNode.description}</p>}
            {selectedNode.fields?.length > 0 && (
              <div>
                <div className="at-rf-inspector-label">{t('Fields ({count})', { count: selectedNode.fields.length })}</div>
                <pre>{selectedNode.fields.join('\n')}</pre>
              </div>
            )}
            {selectedNode.methods?.length > 0 && (
              <div>
                <div className="at-rf-inspector-label">
                  {t('Methods and functions ({count})', { count: selectedNode.methods.length })}
                </div>
                <pre>{selectedNode.methods.join('\n')}</pre>
              </div>
            )}
            {selectedNode.codeRef && (
              <div className="at-rf-code">
                <div className="at-rf-code-path">
                  {selectedNode.codeRef.path}
                  {selectedNode.codeRef.startLine ? `:${selectedNode.codeRef.startLine}` : ''}
                </div>
                {isDocNode(selectedNode) && (
                  <button type="button" className="at-btn primary at-btn-center" onClick={() => onOpenDoc(selectedNode.codeRef.path)}>
                    <BookOpen size={13} /> {t('Open the document in the repository docs')}
                  </button>
                )}
                {onOpenCode && (
                  <button
                    type="button"
                    className={(isDocNode(selectedNode) ? 'at-btn' : 'at-btn primary') + ' at-btn-center'}
                    onClick={() => onOpenCode(selectedNode.codeRef)}
                  >
                    <FileCode size={13} /> {isDocNode(selectedNode) ? t('Source preview (.md)') : t('Open the source code')}
                  </button>
                )}
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}
