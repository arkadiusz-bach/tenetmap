import React, { createContext, memo, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import { createRoot } from 'react-dom/client';
import {
  ReactFlow,
  ReactFlowProvider,
  ViewportPortal,
  Background,
  BackgroundVariant,
  BaseEdge,
  EdgeLabelRenderer,
  Handle,
  Position,
  MarkerType,
  getSmoothStepPath,
} from '@xyflow/react';
import { Bot, ChevronDown, ChevronRight, ArrowUpRight, Folder, UserRound, Waypoints } from 'lucide-react';
import '@xyflow/react/dist/style.css';
import '../web/flow.css';
import ReviewMoves from './ReviewMoves.jsx';
import NodeTags from './NodeTags.jsx';
import { WorkMarks } from './WorkMarks.jsx';
import { inProgress, mergeWork, midpoint, workText } from './workMarks.mjs';
import { isAssumptionHub, nodeAppearanceKey } from './assumptions.mjs';
import { opensInPlace } from './containers.mjs';
import { layoutCards, compareCardPositions, MEMBERSHIP_ROW_HEIGHT, portSpace } from './cardLayout.mjs';
import { buildGroupFrames, FRAME_PAD } from './groupRegions.mjs';
import { areaWires, bundleWires } from './edgeBundles.mjs';
import { estimateWidth, fitType } from './typeFit.mjs';
import { progressText, taskProgress } from './taskProgress.mjs';
import { routeAreas, routeEdges, routeStats, wallOf, withJumps } from './edgeRouting.mjs';
import {
  arrangeAreas,
  edgeChoices,
  mapVariant,
  orderPortRows,
  outermost,
  placeTable,
  portRect,
  portRowOf,
  portRows,
  rootExtents,
  storedCells,
  withFlowRows,
} from './mapVariants.mjs';
import { highlightedGroupNodes, positionOnlyChange } from './submaps.mjs';
import { RULE_STATUS_LABELS } from './RuleStatus.jsx';

import { nodeAppearances } from './nodeTypes.js';
import { t } from './i18n.mjs';

const SYMBOL = { added: '+', edited: '±', removed: '−' };
const NO_CHANGE = [];
const SIDES = [Position.Top, Position.Right, Position.Bottom, Position.Left];
const geometryCache = new WeakMap();
const geometryKeys = ['nodes', 'groupIndex', 'nodeParents', 'edges', 'changes', 'style', 'collapsed',
  'compactGroups', 'compactAssumptions', 'submapCounts', 'beforeLayout', 'variant', 'edgeOptions'];
const center = (r) => ({ x: r.x + r.width / 2, y: r.y + r.height / 2 });
// Which line of several arrows shows its list. One list is open at a time.
const BundleLists = createContext({ open: null, toggle() {} });
// Names are fitted to their boxes by the real widths of the bold face of this page, measured once a text.
const nameWidths = new Map();
let ruler;
function nameWidth(text) {
  if (typeof document === 'undefined') return estimateWidth(text);
  let width = nameWidths.get(text);
  if (width === undefined) {
    if (!ruler) {
      ruler = document.createElement('canvas').getContext('2d');
      ruler.font = '700 100px ' + getComputedStyle(document.body).fontFamily;
    }
    width = ruler.measureText(text).width / 100;
    nameWidths.set(text, width);
  }
  return width;
}

function bounds(rects) {
  let left = Infinity,
    top = Infinity,
    right = -Infinity,
    bottom = -Infinity;
  for (const r of rects) {
    left = Math.min(left, r.x);
    top = Math.min(top, r.y);
    right = Math.max(right, r.x + r.width);
    bottom = Math.max(bottom, r.y + r.height);
  }
  return right === -Infinity ? null : { x: left, y: top, width: right - left, height: bottom - top };
}

function treeTargetBounds(model, id) {
  const title = model.rectangles.get(id);
  // An open group is its title together with the frame around everything inside it.
  const frame = model.regions.find((region) => region.id === id);
  return frame && title ? bounds([title, frame.box]) : title;
}

function visibleCanvasSize(host) {
  const width = host.clientWidth, height = host.clientHeight;
  const panel = host.closest('.boardbody')?.querySelector(':scope > .inspector') ??
    host.closest('.app')?.querySelector('.agentrail');
  if (!panel) return { width, height };
  const canvas = host.getBoundingClientRect();
  const overlay = panel.getBoundingClientRect();
  if (overlay.left >= canvas.right || overlay.right <= canvas.left ||
      overlay.top >= canvas.bottom || overlay.bottom <= canvas.top) return { width, height };
  // The bottom sheet spans the canvas with a small inset on both sides.
  if (overlay.left <= canvas.left + 16 && overlay.right >= canvas.right - 16) {
    return { width, height: Math.max(1, overlay.top - canvas.top) };
  }
  return { width: Math.max(1, overlay.left - canvas.left), height };
}

function indexChanges(items, changes, kind) {
  const values = new Map(items.map((item) => [item.id, item]));
  for (const c of changes) if (c.kind === kind) values.set(c.id, c.after || c.before);
  return values;
}

function changeType(change) {
  return !change ? '' : !change.before ? 'added' : !change.after ? 'removed' : 'edited';
}

const Handles = memo(function Handles() {
  return SIDES.flatMap((side) =>
    ['source', 'target'].map((type) => (
      <Handle
        type={type}
        id={type + '-' + side}
        position={side}
        isConnectable={false}
        key={type + side}
        className={'tenetmap-port port-' + type}
      />
    )),
  );
});

function cardDetails(item, submapCount) {
  const appearanceKey = nodeAppearanceKey(item);
  const appearance = nodeAppearances[appearanceKey] || nodeAppearances.action;
  const tags = Boolean(item.actors?.length || item.tags?.length);
  const sequence = Boolean(item.sequence?.messages?.length);
  const submap =
    item.type === 'diagram' || isAssumptionHub(item) || (item.type !== 'group' && submapCount > 0);
  const fold = opensInPlace(item) && !item.externalReference && submapCount > 0;
  const typeName = appearance.label;
  const title = item.label.trim().toLocaleLowerCase('pl');
  const showType =
    appearanceKey === 'assumption' ||
    appearanceKey === 'assumption_hub' ||
    (item.type !== 'action' &&
      item.type !== 'decision' &&
      item.type !== 'blocked_end' &&
      title !== typeName.toLocaleLowerCase('pl') &&
      !(item.type === 'diagram' && title === 'diagram'));
  const visible = tags || sequence || submap;
  return {
    appearanceKey,
    appearance,
    tags,
    sequence,
    submap,
    fold,
    showType,
    visible,
    caption: visible || fold || showType,
  };
}

// Done, under way, blocked and waiting tasks as one thin bar.
function ProgressBar({ value }) {
  return (
    <span className="sf-progress-bar" aria-hidden="true">
      {['done', 'active', 'blocked', 'todo'].map(
        (part) => value[part] > 0 && <i key={part} className={'is-' + part} style={{ flexGrow: value[part] }} />,
      )}
    </span>
  );
}

const Card = memo(function Card({ id, data }) {
  const {
    item,
    groupMark,
    membershipTrail = [],
    selectedGroup,
    onInspectGroup,
    expandedGroup,
    frame,
    landmark,
    inArea,
    collapsed,
    owner,
    state,
    style,
    progress,
    work,
    onCollapse,
    onInspect,
    submapCount,
    onOpenSubmap,
    ports,
    onSelectElement,
    onHoverElement,
  } = data;
  const Owner = /agent|codex|claude|bot/i.test(owner || '') ? Bot : UserRound;
  const footer = cardDetails(item, submapCount);
  const Icon = footer.appearance.icon;
  const tasks = progress?.total > 0 && progress;
  const tasksLabel = progressText(progress);
  const groupPress = React.useRef(null);
  const stopGraphEvent = (event) => event.stopPropagation();
  const hub = footer.appearanceKey === 'assumption_hub';
  // The badge of a proposed or superseded assumption, in the language of the interface (see ruleStatus.css).
  const ruleBadge =
    item.type === 'assumption' && item.status !== 'accepted' ? RULE_STATUS_LABELS[item.status] : undefined;
  const workflow = style !== 'scheme' && !expandedGroup;
  const Fold = collapsed ? ChevronRight : ChevronDown;
  const foldLabel = collapsed ? t('Expand the group') : t('Collapse the group');
  const toggle = footer.fold && (
    <button
      type="button"
      className="sf-toggle nodrag nopan"
      title={foldLabel + ' · ' + item.label}
      aria-label={foldLabel + ' · ' + item.label}
      aria-expanded={!collapsed}
      onClick={(e) => {
        e.stopPropagation();
        onCollapse(id);
      }}
    >
      <Fold size={13} aria-hidden="true" /> {!workflow && !expandedGroup && foldLabel}
    </button>
  );
  // From a distance the small buttons of a card are gone. A card that stands for a part of the map keeps
  // one control for going inside: it opens the group, or the diagram of the card.
  const Enter = footer.fold ? Fold : ArrowUpRight;
  const enterLabel = footer.fold
    ? foldLabel + ' · ' + item.label
    : item.type === 'diagram'
      ? t('Open the diagram · {label}', { label: item.label })
      : t('Open the subdiagram · {label}', { label: item.label });
  const enter = landmark && (
    <button
      type="button"
      className="sf-enter nodrag nopan"
      title={enterLabel}
      aria-label={enterLabel}
      onClick={(e) => {
        e.stopPropagation();
        if (footer.fold) onCollapse(id);
        else onOpenSubmap(id);
      }}
      onDoubleClick={(e) => e.stopPropagation()}
    >
      <Enter size={15} aria-hidden="true" />
    </button>
  );
  const compactActions = workflow || expandedGroup || (footer.tags && footer.sequence && footer.submap);
  const sequence = footer.sequence && (
    <button
      type="button"
      className="sf-disclosure nodrag nopan"
      title={t('Sequence · {label}', { label: item.label })}
      aria-label={t('Sequence · {label}', { label: item.label })}
      onClick={(e) => {
        e.stopPropagation();
        onInspect?.(id);
      }}
    >
      {compactActions ? <Waypoints size={14} aria-hidden="true" /> : t('Sequence')}
    </button>
  );
  const named = item.type === 'diagram';
  const submap = footer.submap && (
    <button
      type="button"
      className="sf-submap nodrag nopan"
      aria-label={named ? t('Open the diagram · {label}', { label: item.label }) : t('Open the subdiagram · {label}', { label: item.label })}
      title={t('Open in a tab · {label}', { label: item.label })}
      onClick={(e) => {
        e.stopPropagation();
        onOpenSubmap(id);
      }}
    >
      {!compactActions && (named ? (footer.tags ? t('Diagram') : t('Open the diagram')) : t('Subdiagram'))}
      <ArrowUpRight size={13} aria-hidden="true" />
    </button>
  );
  // Who answers for the element, and how many of its tasks are done. A group counts everything inside it.
  const metadata = style !== 'scheme' && (owner || tasks) && (
    <div className="sf-meta" title={[owner, tasksLabel].filter(Boolean).join(' · ')}>
      {owner && (
        <>
          <Owner size={12} aria-hidden="true" />
          <span className="sf-owner">{owner}</span>
        </>
      )}
      {tasks && (
        <b className="sf-progress-count">
          {tasks.done}/{tasks.total}
        </b>
      )}
    </div>
  );
  const typeIcon = (
    <span
      className={[workflow && 'sf-workflow-icon', hub && 'sf-assumption-icon'].filter(Boolean).join(' ')}
      role="img"
      aria-label={footer.appearance.label}
      title={footer.appearance.label}
    >
      <Icon size={workflow ? 16 : 13} aria-hidden="true" />
    </span>
  );
  return (
    <div
      data-id={id}
      data-rule-status={item.type === 'assumption' ? item.status : undefined}
      data-group-mark={groupMark?.id}
      data-frame-depth={frame?.depth}
      style={{
        '--sf-group-ink': groupMark ? `var(--sf-group-${groupMark.tone})` : undefined,
        '--sf-selection-ink': selectedGroup ? `var(--sf-group-${selectedGroup.tone})` : undefined,
        '--sf-member-space': membershipTrail.length * MEMBERSHIP_ROW_HEIGHT + portSpace(ports?.length || 0) + 'px',
        '--sf-trail-space': membershipTrail.length * MEMBERSHIP_ROW_HEIGHT + 'px',
        '--sf-frame-room': frame ? frame.room + 'px' : undefined,
        '--sf-title-most': frame?.most,
        '--sf-fit': landmark?.far,
        '--sf-fit-mid': landmark?.mid,
        '--sf-spread-w': landmark?.spread ? landmark.spread.width + 'px' : undefined,
        '--sf-spread-h': landmark?.spread ? landmark.spread.height + 'px' : undefined,
      }}
      className={[
        'sf-card',
        'kind-' + item.type,
        hub ? 'kind-assumption_hub' : '',
        style,
        expandedGroup ? 'expanded-group' : '',
        toggle ? 'has-fold' : '',
        workflow && !footer.caption ? 'title-only' : '',
        footer.visible ? 'with-actions' : '',
        membershipTrail.length ? 'has-membership' : '',
        landmark ? 'sf-landmark' : '',
        landmark?.spread ? 'sf-spread' : '',
        landmark?.spread?.nested ? 'sf-spread-nested' : '',
        inArea ? 'sf-in-area' : '',
        ports ? 'has-ports' : '',
        state,
      ].join(' ')}
      title={item.label}
    >
      <Handles />
      {!expandedGroup && <WorkMarks entry={work} />}
      {!expandedGroup && inProgress(work) && <span className="sf-pulse" aria-hidden="true" />}
      {groupMark && !expandedGroup && <span className="sf-group-stripe" aria-hidden="true" />}
      {expandedGroup ? (
        // The title of an open group sits on the outline of its frame and sums up everything inside.
        <div className="sf-frame-title" data-nested={frame?.depth > 0 || undefined} data-leaf={frame?.leaf || undefined}>
          {toggle}
          {typeIcon}
          <strong className="sf-name">{item.label}</strong>
          {tasks && (
            <span className="sf-frame-progress" title={tasksLabel}>
              <b className="sf-progress-count">
                {tasks.done}/{tasks.total}
              </b>
              <ProgressBar value={tasks} />
            </span>
          )}
          <WorkMarks entry={work} className="sf-frame-work" />
          <NodeTags item={item} limit={1} />
          {sequence}
          {submap}
          {state && state !== 'moved' && <span className="sf-change">{SYMBOL[state]}</span>}
        </div>
      ) : workflow ? (
        <>
          {typeIcon}
          {enter}
          <div className="sf-workflow-title">
            <strong className="sf-name">{item.label}</strong>
            {metadata}
          </div>
          {footer.caption && (
            <div className="sf-actions sf-workflow-caption">
              {footer.showType && (
                <span className="sf-type" data-rule-label={ruleBadge}>
                  {named && !hub ? 'Diagram' : footer.appearance.label}
                </span>
              )}
              <NodeTags item={item} limit={footer.submap || footer.sequence || toggle ? 1 : 2} />
              {toggle}
              {sequence}
              {submap}
            </div>
          )}
        </>
      ) : (
        <>
          <div className="sf-card-header">
            {toggle && hub && typeIcon}
            {toggle || (
              <div className="sf-type" data-rule-label={ruleBadge}>
                {typeIcon}
                {footer.showType && footer.appearance.label}
              </div>
            )}
            {metadata}
          </div>
          <strong className="sf-name">{item.label}</strong>
        </>
      )}
      {!workflow && !expandedGroup && footer.visible && (
        <div className="sf-actions">
          <NodeTags item={item} limit={footer.submap || footer.sequence ? 1 : 2} />
          {sequence}
          {submap}
        </div>
      )}
      {membershipTrail.length > 0 && (
        <div
          className="sf-membership-trail nodrag nopan"
          role="group"
          aria-label={t('Parent groups')}
          onPointerMove={(event) => {
            const press = groupPress.current;
            if (press?.id === event.pointerId && Math.hypot(event.clientX - press.x, event.clientY - press.y) > 5) {
              press.dragged = true;
            }
          }}
          onPointerCancel={() => {
            groupPress.current = null;
          }}
          onMouseDown={stopGraphEvent}
          onClick={stopGraphEvent}
          onDoubleClick={stopGraphEvent}
          onKeyDown={stopGraphEvent}
          onKeyUp={stopGraphEvent}
        >
          {membershipTrail.map((group) => (
            <button
              type="button"
              className="sf-membership nodrag nopan"
              key={group.id}
              data-group-id={group.id}
              aria-current={group.id === selectedGroup?.id ? 'true' : undefined}
              style={{ '--sf-owner-ink': `var(--sf-group-${group.tone})` }}
              title={group.pathLabel}
              aria-label={t('Show the details of the group · {label}', { label: group.pathLabel })}
              onPointerDown={(event) => {
                event.stopPropagation();
                if (!event.isPrimary || event.button !== 0) return;
                // A release over the card must still belong to the folder button.
                event.currentTarget.setPointerCapture(event.pointerId);
                groupPress.current = { id: event.pointerId, x: event.clientX, y: event.clientY, dragged: false };
              }}
              onClick={(event) => {
                event.stopPropagation();
                if (event.detail === 0 || (event.detail === 1 && !groupPress.current?.dragged)) {
                  onInspectGroup?.(group.id);
                }
                groupPress.current = null;
              }}
            >
              <Folder size={11} aria-hidden="true" />
              <span>{group.displayLabel}</span>
            </button>
          ))}
        </div>
      )}
      {ports && (
        // A: the elements inside the collapsed group that arrows reach. Each arrow ends at the row of its own.
        <div
          className="sf-ports nodrag nopan"
          role="list"
          aria-label={t('Elements with arrows outside the group')}
          style={{ height: portSpace(ports.length), bottom: membershipTrail.length * MEMBERSHIP_ROW_HEIGHT }}
        >
          {ports.map((row) => (
            <button
              type="button"
              role="listitem"
              key={row.id}
              className={'sf-port' + (row.selected ? ' is-selected' : '')}
              data-el={row.more ? row.more.join(' ') : row.id}
              onMouseEnter={onHoverElement && (() => onHoverElement({ ends: (row.more || [row.id]).map((id) => 'n:' + id), rows: row.more || [row.id] }))}
              onMouseLeave={onHoverElement && (() => onHoverElement(null))}
              title={row.more ? row.names.join(' · ') : t('Show the element · {label}', { label: row.label })}
              onClick={(e) => {
                e.stopPropagation();
                onSelectElement?.(row.more ? row.more[0] : row.id);
              }}
              onDoubleClick={(e) => e.stopPropagation()}
            >
              {row.sides?.includes('left') && <i className="sf-port-dot is-left" aria-hidden="true" />}
              <span>{row.more ? t('{count} more', { count: row.more.length }) : row.label}</span>
              {row.sides?.includes('right') && <i className="sf-port-dot is-right" aria-hidden="true" />}
            </button>
          ))}
        </div>
      )}
      {tasks && !expandedGroup && <ProgressBar value={tasks} />}
      {landmark?.spread && (
        // On a map of areas a collapsed group is an area too: its name with its tasks and work, as the
        // name of an open area has them.
        <div className="sf-far-name">
          <AreaName label={item.label} progress={progress} work={work} control={enter} />
        </div>
      )}
      {state === 'moved'
        ? <span className="sf-move-dot" role="img" aria-label={t('Position changed')} title={t('Position changed')} />
        : state && !expandedGroup && <span className="sf-change">{SYMBOL[state]}</span>}
    </div>
  );
});

// The name of an area as it is read from far away, above a row with the control that goes inside, the
// count of done tasks and the marks of work.
function AreaName({ label, progress, work, control }) {
  return (
    <>
      <strong>{label}</strong>
      <span className="sf-area-meta">
        {control}
        {progress?.total > 0 && (
          <b>
            {progress.done}/{progress.total}
          </b>
        )}
        <WorkMarks entry={work} />
      </span>
    </>
  );
}

// One line stands for several arrows whose ends a collapsed group hides. Its count opens the list of them,
// and choosing an arrow there opens the groups around it and shows it.
function BundleLabel({ id, data, x, y }) {
  const lists = useContext(BundleLists);
  const open = lists.open === id;
  const { edges, title } = data.bundle;
  return (
    <div
      className={'sf-bundle nodrag nopan' + (open ? ' is-open' : '') + (data.dim ? ' sf-dim' : '')}
      style={{ left: x, top: y }}
      onKeyDown={(e) => {
        if (e.key !== 'Escape' || !open) return;
        e.stopPropagation();
        lists.toggle(id);
      }}
    >
      <button
        type="button"
        data-id={id}
        className={'sf-bundle-count ' + data.state + (data.active ? ' sf-active-label' : '')}
        style={{ color: data.state || data.active ? data.color : undefined }}
        title={title}
        aria-label={title}
        aria-expanded={open}
        onClick={(e) => {
          e.stopPropagation();
          lists.toggle(id);
        }}
      >
        {edges.length}
        <WorkMarks entry={data.work} />
      </button>
      {open && (
        <ul className="sf-bundle-list" aria-label={title}>
          {edges.map((edge) => (
            <li key={edge.id}>
              <button
                type="button"
                title={t('Show this arrow on the map')}
                onClick={(e) => {
                  e.stopPropagation();
                  lists.toggle(id);
                  data.reveal(edge.id);
                }}
              >
                {edge.label && <b>{edge.label}</b>}
                <span>
                  {edge.source} → {edge.target}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

const Wire = memo(function Wire(props) {
  const {
    data,
    sourceX: sx,
    sourceY: sy,
    targetX: tx,
    targetY: ty,
    sourcePosition,
    targetPosition,
    markerStart,
    markerEnd,
  } = props;
  const r = data.route;
  const sourceDx = sx - r.sourceCenter.x,
    sourceDy = sy - r.sourceCenter.y;
  const targetDx = tx - r.targetCenter.x,
    targetDy = ty - r.targetCenter.y;
  let path = r.path,
    x = r.label?.x,
    y = r.label?.y;
  // React Flow moves its handles live while dragging. The shared routing plan
  // is recalculated once the new node position is committed to the local draft.
  const moving = [sourceDx, sourceDy, targetDx, targetDy].some((d) => Math.abs(d) > 7);
  if (moving) {
    [path, x, y] = getSmoothStepPath({
      sourceX: r.start.x + sourceDx,
      sourceY: r.start.y + sourceDy,
      targetX: r.finish.x + targetDx,
      targetY: r.finish.y + targetDy,
      sourcePosition,
      targetPosition,
      borderRadius: 7,
    });
  }
  const { bundle, reference } = data;
  const label = bundle ? '' : data.item.label || (reference ? t('Assumption') : data.item.condition) || '';
  // Marks of an arrow without a label sit halfway along its route.
  const spot = data.work && !(bundle || label || data.state) && (moving ? { x, y } : midpoint(r.points));
  const Lines = data.ends ? 'g' : React.Fragment;
  return (
    <>
      <Lines {...(data.ends ? { className: 'sf-wire-group', 'data-ends': data.ends } : {})}>
      <path d={path} className="sf-wire-underlay" fill="none" pointerEvents="none" aria-hidden="true" />
      {!data.dim && inProgress(data.work) && (
        <path d={path} className="sf-wire-pulse" fill="none" pointerEvents="none" aria-hidden="true" />
      )}
      <BaseEdge
        id={props.id}
        path={path}
        markerStart={markerStart}
        markerEnd={markerEnd}
        interactionWidth={20}
        style={{
          stroke: data.color,
          strokeWidth: data.active ? 2.6 : bundle ? 2.3 : 1.75,
          // C: an arrow whose end a collapsed group hides is dashed; its caption names both of its ends.
          strokeDasharray: data.state === 'removed' ? '5 4' : data.lifted ? '7 5' : undefined,
        }}
      />
      {data.motion && (
        <path
          d={path}
          aria-hidden="true"
          className={'sf-flow-signal' + (data.active ? ' is-active' : '')}
          fill="none"
          stroke={data.active ? data.color : 'var(--sf-focus)'}
          pointerEvents="none"
        />
      )}
      {r.label?.leader && !moving && (
        <line
          className={'sf-wire-leader' + (data.active || data.state || data.work ? ' is-kept' : '')}
          x1={r.label.anchor.x}
          y1={r.label.anchor.y}
          x2={x}
          y2={y}
          stroke={data.color}
          strokeWidth={1}
          strokeDasharray="2 2"
          pointerEvents="none"
        />
      )}
      </Lines>
      {bundle && (
        <EdgeLabelRenderer>
          <BundleLabel id={props.id} data={data} x={x} y={y} />
        </EdgeLabelRenderer>
      )}
      {!bundle && (label || data.state || data.lifted) && (
        <EdgeLabelRenderer>
          <button
            type="button"
            data-id={data.item.id}
            data-ends={data.ends}
            className={
              'sf-wire-label nodrag nopan ' +
              (data.lifted ? 'sf-lifted-label ' : '') +
              data.state +
              (reference ? ' sf-reference-label' : '') +
              (data.active ? ' sf-active-label' : '') +
              (data.dim ? ' sf-dim' : '')
            }
            title={[
              data.former && t('Previous route'),
              label,
              data.item.condition !== label && data.item.condition,
            ]
              .filter(Boolean)
              .join(' · ')}
            aria-label={reference
              ? t('Link to an assumption · {label}', { label: label || data.item.id })
              : t('Transition · {label}', { label: label || data.item.id })}
            style={{
              left: x,
              top: y,
              minWidth: r.label?.width,
              color: data.state || data.active || data.toned ? data.color : 'var(--sf-muted)',
            }}
            onClick={(e) => {
              e.stopPropagation();
              data.select(data.item.id);
            }}
          >
            {data.lifted && (
              <small>
                {data.lifted.source} → {data.lifted.target}
              </small>
            )}
            {(!data.lifted || label) && <span>{data.lifted ? label : r.text}</span>}
            <WorkMarks entry={data.work} />
          </button>
        </EdgeLabelRenderer>
      )}
      {spot && (
        <EdgeLabelRenderer>
          <WorkMarks entry={data.work} className="sf-wire-work" style={{ left: spot.x, top: spot.y }} />
        </EdgeLabelRenderer>
      )}
    </>
  );
});
// B: all the arrows between two areas as one cable. It leaves an area through a gate in the outline, runs
// between the areas, and inside an open area it branches to each card it joins. Its list names every arrow
// it holds with both of its ends, so a collapsed group says what inside it the arrows reach.
const Cable = memo(function Cable({ id, data, markerEnd }) {
  const r = data.route;
  const width = data.active ? 3 : 1.9 + Math.min(data.entries.length, 4) * 0.45;
  return (
    <>
      <path d={r.path} className="sf-wire-underlay" fill="none" pointerEvents="none" aria-hidden="true" />
      <BaseEdge
        id={id}
        path={r.path}
        markerStart={data.arrowAtStart ? markerEnd : undefined}
        markerEnd={data.arrowAtEnd ? markerEnd : undefined}
        interactionWidth={18}
        style={{ stroke: data.color, strokeWidth: width }}
      />
      {r.branches.map((b) => (
        <g key={b.key}>
          <path d={b.path} className="sf-wire-underlay" fill="none" pointerEvents="none" aria-hidden="true" />
          <path
            d={b.path}
            fill="none"
            className="sf-cable-branch"
            stroke={data.color}
            strokeWidth={data.active ? 2.2 : 1.6}
            markerEnd={b.toCard ? markerEnd : undefined}
            pointerEvents="none"
          />
        </g>
      ))}
      {r.gates.map((g, i) => (
        <circle key={i} cx={g.x} cy={g.y} r={g.open ? 4.2 : 3.2} className="sf-cable-gate" style={{ stroke: data.color }} />
      ))}
      {r.label?.leader && (
        <line
          x1={r.label.anchor.x}
          y1={r.label.anchor.y}
          x2={r.label.x}
          y2={r.label.y}
          stroke={data.color}
          strokeWidth={1}
          strokeDasharray="2 2"
          pointerEvents="none"
        />
      )}
      {r.label && (
        <EdgeLabelRenderer>
          <div
            className={'sf-cable-list nodrag nopan' + (data.active ? ' is-active' : '') + (data.dim ? ' sf-dim' : '')}
            style={{ left: r.label.x, top: r.label.y, width: r.label.width }}
            role="list"
            aria-label={data.title}
          >
            {data.entries.map((entry) => (
              <button
                type="button"
                role="listitem"
                key={entry.id}
                data-id={entry.id}
                className={entry.selected ? 'is-selected' : undefined}
                title={t('Show this arrow on the map')}
                onClick={(e) => {
                  e.stopPropagation();
                  data.select(entry.id);
                }}
              >
                {entry.label && <b>{entry.label}</b>}
                <span>
                  {entry.source} → {entry.target}
                </span>
              </button>
            ))}
          </div>
        </EdgeLabelRenderer>
      )}
    </>
  );
});
const nodeTypes = { card: Card },
  edgeTypes = { wire: Wire, cable: Cable };

// From far away the outermost boxes of a level stand for everything inside them: the frame of an open
// group with its title, or a card that is in no frame. Arrows are then drawn between those boxes.
const FAR_SPACING = 3;
const NO_FAR = { lines: NO_CHANGE, spreads: new Map() };
// A collapsed group or a diagram is an area too, so from far away it is a block larger than its card.
// The block takes free room only: below the card first, then beside it when its name asks for more.
const SPREAD_HEIGHT = 190,
  SPREAD_GAP = 30,
  // The size of type, in map units, that a block tries to give its name.
  SPREAD_TYPE = 44;

// The largest type for the name of an area, above the row with its tasks and work.
function areaFit(label, box) {
  return fitType(label, box.width - 28, (box.height - 24) * 0.7, 3, nameWidth);
}

function spreadBox(rect, others, width, height) {
  let bottom = rect.y + Math.max(rect.height, height);
  for (const other of others) {
    if (other.y < rect.y + rect.height || other.x >= rect.x + rect.width + SPREAD_GAP ||
      other.x + other.width <= rect.x - SPREAD_GAP) continue;
    bottom = Math.min(bottom, other.y - SPREAD_GAP);
  }
  bottom = Math.max(bottom, rect.y + rect.height);
  let right = rect.x + Math.max(rect.width, width);
  for (const other of others) {
    if (other.x < rect.x + rect.width || other.y >= bottom + SPREAD_GAP ||
      other.y + other.height <= rect.y - SPREAD_GAP) continue;
    right = Math.min(right, other.x - SPREAD_GAP);
  }
  right = Math.max(right, rect.x + rect.width);
  return { x: rect.x, y: rect.y, width: right - rect.x, height: bottom - rect.y };
}

// With `jumps`, the lines between areas jump where they cross, as the arrows do.
function farLevel({ nodes, edges, rectangles, visible, frames, isLandmark, jumps }) {
  if (!frames.size) return NO_FAR;
  function areaOf(id) {
    let key = visible.get(id);
    if (!rectangles.has(key)) return null;
    const seen = new Set();
    for (;;) {
      const node = nodes.get(key);
      if (!node || node.externalReference || !frames.has(node.parent) || seen.has(key)) return key;
      seen.add(key);
      key = node.parent;
    }
  }
  const boxes = new Map();
  for (const [id, rect] of rectangles) {
    if (areaOf(id) !== id) continue;
    const frame = frames.get(id);
    boxes.set(id, frame ? bounds([rect, frame.box]) : rect);
  }
  const spreads = new Map();
  const blocks = [...boxes.keys()]
    .filter((id) => !frames.has(id) && !nodes.get(id).externalReference && isLandmark(id))
    .sort((a, b) => boxes.get(a).y - boxes.get(b).y || boxes.get(a).x - boxes.get(b).x || (a < b ? -1 : 1));
  for (const id of blocks) {
    const rect = boxes.get(id);
    const others = [];
    for (const [key, box] of boxes) if (key !== id) others.push(box);
    let box = spreadBox(rect, others, rect.width, SPREAD_HEIGHT);
    if (areaFit(nodes.get(id).label, box) < SPREAD_TYPE) box = spreadBox(rect, others, rect.width * 2, SPREAD_HEIGHT);
    boxes.set(id, box);
    spreads.set(id, box);
  }
  // A frame that holds other frames is a map of areas inside the map: a collapsed group in it is an area
  // too, so it grows into the room its open siblings have, within the frame, and keeps its control.
  const members = new Map();
  for (const id of rectangles.keys()) {
    const parent = nodes.get(id)?.parent;
    if (!frames.has(parent) || nodes.get(id).externalReference) continue;
    if (!members.has(parent)) members.set(parent, []);
    members.get(parent).push(id);
  }
  for (const [parent, ids] of members) {
    const open = ids.filter((id) => frames.has(id));
    if (!open.length) continue;
    const boxOf = (id) => (frames.has(id) ? bounds([rectangles.get(id), frames.get(id).box]) : rectangles.get(id));
    const width = Math.max(...open.map((id) => boxOf(id).width)),
      height = Math.max(...open.map((id) => boxOf(id).height));
    const outer = frames.get(parent).box;
    for (const id of ids) {
      if (frames.has(id) || !isLandmark(id)) continue;
      const rect = rectangles.get(id);
      const others = ids.filter((key) => key !== id).map(boxOf);
      const grown = spreadBox(rect, others, width, height);
      const box = {
        x: grown.x,
        y: grown.y,
        width: Math.max(rect.width, Math.min(grown.width, outer.x + outer.width - FRAME_PAD - grown.x)),
        height: Math.max(rect.height, Math.min(grown.height, outer.y + outer.height - FRAME_PAD - grown.y)),
        nested: true,
      };
      spreads.set(id, box);
    }
  }
  const wires = areaWires(edges.values(), areaOf);
  // These lines are read at a third of the size or less, so they keep three times the distances.
  const routes = routeEdges(wires, boxes, FAR_SPACING);
  if (jumps) withJumps(routes, 7 * FAR_SPACING, 4.5 * FAR_SPACING);
  return {
    lines: wires.map((wire) => ({ ...wire, points: routes.get(wire.key).points, path: routes.get(wire.key).path })),
    spreads,
  };
}

// The corridors between the areas: in A for the captions of single arrows, in B wide enough for the lists
// of the cables, and in C.
const PORT_GUTTER = { x: 170, y: 120 },
  CABLE_GUTTER = { x: 190, y: 150 },
  FLOW_GUTTER = { x: 170, y: 140 };

function rootOf(nodes) {
  return (id) => {
    let key = id;
    const seen = new Set();
    while (nodes.has(nodes.get(key)?.parent) && !seen.has(key)) {
      seen.add(key);
      key = nodes.get(key).parent;
    }
    return nodes.has(key) ? key : null;
  };
}

// The places of the cards in each variant. The current map and A keep the stored layout; B sets the
// areas in a table with corridors between them; C lays out the areas and the elements in them by their arrows.
// A + C is the layout of C with the rows of A; the experiment with arrows draws on the same layout.
function variantLayout(variant, stored, edges, data) {
  if (variant === 'classic') return { geometry: layoutCards(stored, data, cardDetails) };
  const byFlow = variant === 'flow' || variant === 'mix';
  const ports = ['ports', 'mix'].includes(variant) ? portRows(stored, edges.values(), new Set(data.collapsed)) : undefined;
  if (ports) data = { ...data, portRows: ports.rows };
  const laid = byFlow ? withFlowRows(stored, edges.values()) : stored;
  const roots = [...laid.values()]
    .filter((n) => !laid.has(n.parent))
    .sort((a, b) => (a.y ?? 0) - (b.y ?? 0) || (a.x ?? 0) - (b.x ?? 0));
  if (!roots.some(opensInPlace)) return { ports, geometry: layoutCards(laid, data, cardDetails) };
  const first = layoutCards(laid, data, cardDetails);
  const ids = roots.map((n) => n.id);
  let cells;
  if (byFlow) {
    const areaOf = rootOf(laid);
    const links = [];
    for (const e of edges.values()) {
      const from = areaOf(e.source),
        to = areaOf(e.target);
      if (from && to && from !== to) links.push({ from, to });
    }
    cells = arrangeAreas(ids, links);
  } else cells = storedCells(roots);
  const gutter = byFlow ? FLOW_GUTTER : variant === 'gates' ? CABLE_GUTTER : PORT_GUTTER;
  const places = placeTable(cells, rootExtents(ids, first), gutter);
  const placed = new Map(laid);
  for (const [id, p] of places) placed.set(id, { ...laid.get(id), ...p });
  return { ports, areas: true, geometry: layoutCards(placed, { ...data, fixedRoot: true }, cardDetails) };
}

// The size of the list of a cable: a caption and the names of both ends for each arrow.
function cableListSize(entries) {
  const widest = Math.max(...entries.map((e) => Math.max(e.label.length * 6.1, (e.source.length + e.target.length + 3) * 5.4)));
  const width = Math.min(236, Math.max(120, widest + 18));
  let height = 8;
  for (const e of entries) {
    const label = e.label ? Math.ceil((e.label.length * 6.1) / (width - 14)) : 0;
    const names = Math.ceil(((e.source.length + e.target.length + 3) * 5.4) / (width - 14));
    height += label * 12.5 + names * 12 + 5;
  }
  return { width, height: Math.min(260, height) };
}

function makeModel(data, callbacks) {
  const variant = mapVariant(data.variant);
  // The experiment with arrows: which of its ways of drawing them are on.
  const choices = variant === 'mix' ? edgeChoices(data.edgeOptions) : null;
  const changes = data.changes || NO_CHANGE;
  const changed = new Map(changes.map((c) => [c.id, c]));
  const stored = indexChanges(data.nodes, changes, 'node'),
    edges = indexChanges(data.edges, changes, 'edge');
  const tasks = indexChanges(data.tasks || [], changes, 'task'),
    links = new Map();
  for (const task of tasks.values())
    for (const key of task.anchors || []) {
      if (!links.has(key)) links.set(key, []);
      links.get(key).push(task);
    }
  const { geometry, ports, areas: areaMap } = variantLayout(variant, stored, edges, data);
  const nodes = geometry.nodes;
  const { children, collapsed, groupIndex, ownerGroup, expandedGroups, rectangles, visible, collectionAxes } = geometry;
  if (ports) orderPortRows(ports, edges.values(), rectangles);
  // A: what each row of a collapsed group shows. The sides its arrows take are known once they are routed.
  const portViews = new Map();
  const portList = (id) => {
    const rows = ports?.rows.get(id);
    if (!rows) return undefined;
    return rows.map((row) => {
      const view = {
        ...row,
        names: row.more ? row.more.map((x) => nodes.get(x)?.label ?? x) : undefined,
        selected: row.id === data.selected || Boolean(row.more?.includes(data.selected)),
        sides: [],
      };
      portViews.set('port/' + id + '/' + row.id, view);
      return view;
    });
  };

  const query = (data.query || '').trim().toLocaleLowerCase('pl'),
    matches = new Set();
  function match(id) {
    let n = nodes.get(id);
    while (n && !matches.has(n.id)) {
      matches.add(n.id);
      n = nodes.get(n.parent);
    }
    matches.add(id);
  }
  if (query)
    for (const item of [...nodes.values(), ...edges.values()]) {
      const text = [
        item.id,
        item.label,
        item.condition,
        item.owner,
        ...(links.get(item.id) || []).flatMap((task) => [task.label, task.owner]),
      ].join(' ');
      if (data.matchingIds?.has(item.id) || text.toLocaleLowerCase('pl').includes(query)) {
        match(item.id);
        if (item.source) {
          match(item.source);
          match(item.target);
        }
      }
    }
  // Work filters highlight elements with matching work, the groups around them and the ends of arrows.
  const highlight = data.highlight?.size ? data.highlight : null;
  if (highlight)
    for (const id of highlight) {
      match(id);
      const edge = edges.get(id);
      if (edge) {
        match(edge.source);
        match(edge.target);
      }
    }
  const filtering = Boolean(query || highlight);
  // Every group sums up the tasks and the work of everything inside it, however deep, open or collapsed.
  // Items count once by their stable ID, so a task pinned to two cards of a group is one task there.
  const rollups = new Map();
  function addToGroups(start, key) {
    const seen = new Set();
    for (let node = nodes.get(start); node && !seen.has(node.id); node = nodes.get(node.parent)) {
      seen.add(node.id);
      if (!opensInPlace(node)) continue;
      if (!rollups.has(node.id)) rollups.set(node.id, { tasks: new Map() });
      const tally = rollups.get(node.id);
      for (const task of links.get(key) || []) tally.tasks.set(task.id, task);
      tally.work = mergeWork(tally.work, data.work?.get(key));
    }
  }
  for (const id of nodes.keys()) addToGroups(id, id);
  for (const e of edges.values()) {
    addToGroups(e.source, e.id);
    addToGroups(e.target, e.id);
  }
  const selectedGroup = groupIndex.get(data.selected);
  // A flow diagram open in place has a frame too, though it is no group its cards belong to.
  const toneOf = (id) => groupIndex.get(id)?.tone ?? [...id].reduce((sum, c) => sum + c.codePointAt(0), 0) % 10;
  const relatedToGroup = highlightedGroupNodes(nodes, children, collapsed, data.selected);
  const cached = geometryCache.get(callbacks);
  const sameGeometry = cached && geometryKeys.every((key) => cached.data[key] === data[key]);
  const regionInput = { nodes, rectangles, expandedGroups };
  const regions = sameGeometry ? cached.regions : buildGroupFrames(regionInput);
  const frames = new Map(regions.map((region) => [region.id, region]));
  // A frame that holds other frames keeps its title on its top edge at any distance. A frame of cards
  // carries its name in its middle when it is seen from far away.
  const outerFrames = new Set();
  for (const region of regions) {
    const parent = nodes.get(region.id)?.parent;
    if (frames.has(parent)) outerFrames.add(parent);
  }
  const submapCountOf = (item) =>
    opensInPlace(item) ? children.get(item.id)?.length || 0 : data.submapCounts?.[item.id] || 0;
  // A card that stands for a whole part of the map: a collapsed group, a diagram, a card with a subdiagram.
  function isLandmark(id) {
    if (expandedGroups.has(id)) return false;
    const details = cardDetails(nodes.get(id), submapCountOf(nodes.get(id)));
    return Boolean(details.fold || details.submap);
  }
  const far = sameGeometry
    ? cached.far
    : farLevel({ nodes, edges, rectangles, visible, frames, isLandmark, jumps: choices?.has('jumps') });
  const multipleMoves = Boolean(data.beforeLayout && !data.beforeLayout.singleMoveId);
  const graphNodes = [...rectangles].map(([id, r]) => {
    const item = nodes.get(id),
      linked = links.get(id) || [],
      change = changed.get(id),
      state = multipleMoves && positionOnlyChange(change) ? 'moved' : changeType(change);
    // The card or the title of a group stands for the whole group.
    const sum = rollups.get(id);
    const work = sum ? sum.work : data.work?.get(id);
    const workLabel = workText(work);
    const progress = taskProgress(sum ? sum.tasks.values() : linked);
    const progressLabel = progressText(progress);
    const expandedGroup = expandedGroups.has(id),
      isSelected = data.selected === id;
    const dim = filtering && !matches.has(id);
    const groupOwner = ownerGroup(item);
    // A frame names the group of the cards inside it. A card shown outside its group names it itself.
    const showOwner = groupOwner && item.externalReference;
    const frame = frames.get(id);
    const submapCount = submapCountOf(item);
    const spread = far.spreads.get(id);
    const rowsOfPorts = portList(id);
    // The name of a card with rows of ports keeps to the part above them.
    const base = r.height - portSpace(rowsOfPorts?.length || 0);
    // From far away the rows are gone and the bar of a card lies on its bottom edge, above the row of its
    // group; the name keeps clear of the bar at its thickest.
    const barRoom = progress?.total > 0 && !expandedGroup ? (showOwner ? MEMBERSHIP_ROW_HEIGHT : 0) + 8 : 0;
    return {
      id,
      type: 'card',
      position: { x: r.x, y: r.y },
      width: r.width,
      height: r.height,
      selected: isSelected,
      zIndex: 2,
      // B and C place the cards themselves, so a card there keeps its place.
      draggable: data.editable && !item.externalReference && (variant === 'classic' || variant === 'ports'),
      selectable: true,
      connectable: false,
      ariaLabel:
        (nodeAppearances[nodeAppearanceKey(item)] || nodeAppearances.action).label + ' · ' + item.label +
        (groupOwner ? ' · ' + t('Group: {label}', { label: groupOwner.pathLabel }) : '') +
        (progressLabel ? ' · ' + progressLabel : '') +
        (workLabel ? ' · ' + t('Work: {label}', { label: workLabel }) : ''),
      className: (dim ? 'sf-dim ' : '') + (relatedToGroup.has(id) ? 'sf-group-related ' : '') +
        (expandedGroup ? 'sf-frame-node' : ''),
      data: {
        item,
        // The color of a group marks its own card or title, and a card shown outside the frame of its group.
        groupMark: groupIndex.get(id) ?? (showOwner ? groupOwner : undefined),
        membershipTrail: showOwner ? [groupOwner] : NO_CHANGE,
        selectedGroup,
        onInspectGroup: callbacks.onInspect,
        expandedGroup,
        // How far the title may reach along the top edge of the frame.
        frame: frame && {
          depth: frame.depth,
          room: frame.box.x + frame.box.width - r.x,
          leaf: !outerFrames.has(id),
          // The largest scale at which the whole title, with its buttons, still fits along the frame.
          most: Math.max(1, Math.min(16, (frame.box.x + frame.box.width - r.x - 22) / (13 * nameWidth(item.label) + 76))),
        },
        // A card that stands for a whole part of the map keeps its whole name from a distance. The name takes
        // the largest type its room has: beside the control that goes inside halfway; from far away the
        // whole card, or the block the card grows into on a map of areas.
        landmark: isLandmark(id) ? {
          mid: fitType(item.label, r.width - 72, base - 12, 2, nameWidth),
          far: spread
            ? areaFit(item.label, spread)
            : fitType(item.label, r.width - (data.style === 'scheme' ? 30 : 24), r.height - 12 - barRoom, 2, nameWidth),
          spread,
        } : undefined,
        // From far away the name of an area sums up the cards in its frame.
        inArea: !item.externalReference && frames.has(item.parent) && !outerFrames.has(item.parent),
        onInspect: callbacks.onInspect,
        onOpenSubmap: callbacks.onOpenSubmap,
        submapCount,
        style: data.style,
        state,
        owner: item.owner || linked.find((task) => task.owner)?.owner,
        progress,
        collapsed: collapsed.has(id),
        work,
        onCollapse: callbacks.onCollapse,
        ports: rowsOfPorts,
        onSelectElement: callbacks.onSelect,
        onHoverElement: choices?.has('hover') ? callbacks.onHover : undefined,
      },
    };
  });

  const visibleWires = [];
  function addWire(item, former) {
    const source = visible.get(item.source),
      target = visible.get(item.target);
    if (!rectangles.has(source) || !rectangles.has(target) ||
      (source === target && (source !== item.source || target !== item.target)))
      return;
    const state = former ? 'removed' : changeType(changed.get(item.id));
    const label = item.label || (item.relation === 'assumption' ? t('Assumption') : item.condition) || '';
    const prefix = former ? t('Before') + ' · ' : state ? SYMBOL[state] + ' ' : '';
    visibleWires.push({
      key: former ? 'before/' + item.id : item.id,
      source,
      target,
      item,
      former,
      state,
      text: (prefix + label).trim(),
    });
  }
  for (const e of edges.values()) {
    const c = changed.get(e.id);
    if (c?.before && c.after && (c.before.source !== c.after.source || c.before.target !== c.after.target))
      addWire(c.before, true);
    addWire(e, false);
  }
  // A: an arrow to what a collapsed group hides ends at the row of its element on the card of the group.
  if (ports)
    for (const wire of visibleWires) {
      if (wire.former) continue;
      for (const end of ['source', 'target']) {
        const card = wire[end],
          real = wire.item[end];
        if (card === real) continue;
        const rows = ports.rows.get(card),
          index = portRowOf(rows, real);
        if (index < 0) continue;
        const holder = nodes.get(card);
        const below = holder.externalReference && ownerGroup(holder) ? MEMBERSHIP_ROW_HEIGHT : 0;
        wire[end + 'Rect'] = portRect(rectangles.get(card), index, rows.length, below);
        wire[end + 'Key'] = 'port/' + card + '/' + rows[index].id;
      }
    }
  // C: an arrow to what a collapsed group hides names its two real ends.
  if (variant === 'flow')
    for (const wire of visibleWires) {
      if (wire.source === wire.item.source && wire.target === wire.item.target) continue;
      const source = nodes.get(wire.item.source)?.label ?? wire.item.source,
        target = nodes.get(wire.item.target)?.label ?? wire.item.target;
      wire.lifted = { source, target };
      const names = (source.length + target.length + 3) * 5.4;
      const width = Math.min(210, Math.max(names, wire.text.length * 6.1) + 14);
      const lines = Math.ceil(names / (width - 10)) + (wire.text ? Math.ceil((wire.text.length * 6.1) / (width - 10)) : 0);
      wire.labelSize = { width, height: Math.min(5, lines) * 12 + 8 };
      if (!wire.text) wire.text = source + ' → ' + target;
    }
  // B: the arrows between two areas are one cable. The arrows inside an area are drawn as they are now.
  let wires,
    cables = NO_CHANGE,
    areas = null;
  if (variant === 'gates' && areaMap) {
    const areaOf = outermost(nodes, frames);
    areas = new Map();
    for (const id of rectangles.keys()) {
      if (areaOf(id) !== id) continue;
      const frame = frames.get(id);
      areas.set(id, frame ? { box: frame.box, open: true, title: rectangles.get(id) } : { box: rectangles.get(id), open: false });
    }
    const inner = [],
      pairs = new Map();
    for (const wire of visibleWires) {
      const a = areaOf(wire.source),
        b = areaOf(wire.target);
      if (a === b || !areas.has(a) || !areas.has(b)) {
        inner.push(wire);
        continue;
      }
      const [first, second] = a < b ? [a, b] : [b, a];
      const key = first + '\0' + second;
      if (!pairs.has(key)) pairs.set(key, { first, second, members: [] });
      pairs.get(key).members.push(wire);
    }
    wires = bundleWires(inner);
    cables = [...pairs.values()].map(({ first, second, members }) => {
      const forward = members.filter((w) => areaOf(w.source) === first).length;
      const [a, b] = forward >= members.length - forward ? [first, second] : [second, first];
      const branches = new Map();
      for (const w of members)
        for (const end of ['source', 'target']) {
          const card = w[end],
            area = areaOf(card);
          if (!areas.get(area).open) continue;
          const key = area + '/' + card;
          const branch = branches.get(key) || { key, card, area, toCard: false };
          if (end === 'target' && w.item.relation !== 'assumption') branch.toCard = true;
          branches.set(key, branch);
        }
      const entries = members.map((w) => ({
        id: w.item.id,
        label: w.text,
        source: nodes.get(w.item.source)?.label ?? w.item.source,
        target: nodes.get(w.item.target)?.label ?? w.item.target,
      }));
      const enters = (area) =>
        !areas.get(area).open && members.some((w) => areaOf(w.target) === area && w.item.relation !== 'assumption');
      return {
        key: 'cable/' + a + '/' + b,
        a,
        b,
        members,
        entries,
        branches: [...branches.values()],
        text: entries.map((e) => e.label).join(' ') || '·',
        labelSize: cableListSize(entries),
        arrowAtStart: enters(a),
        arrowAtEnd: enters(b),
      };
    });
  } else {
    // Arrows to what a collapsed group hides end at the card of that group. On the current map those
    // between the same two cards are one line.
    wires = variant === 'classic' ? bundleWires(visibleWires) : visibleWires;
  }
  // Selection and search change presentation without moving any tracks.
  // The experiment: crossings cost more and every line is routed again once all are there, the frames of
  // open groups are walls for the lines that do not end inside them, and lines jump where they cross.
  const walls = regions.map((region) => wallOf(region.box));
  const routeOptions = choices
    ? {
        crossing: choices.has('reroute') ? 90 : 18,
        touch: choices.has('reroute') ? 120 : 0,
        passes: choices.has('reroute') ? 2 : 0,
        walls: choices.has('walls') ? walls : undefined,
        merge: choices.has('merge'),
      }
    : undefined;
  let routes = sameGeometry ? cached.routes : null;
  if (!routes) {
    routes = areas ? routeAreas(wires, cables, rectangles, areas) : routeEdges(wires, rectangles, 1, routeOptions);
    if (choices?.has('jumps')) withJumps(routes);
  }
  const areaOfEnd = rootOf(nodes);
  for (const r of ports ? routes.values() : NO_CHANGE) {
    if (portViews.has(r.sourceKey)) portViews.get(r.sourceKey).sides.push(r.side);
    if (portViews.has(r.targetKey)) portViews.get(r.targetKey).sides.push(r.end);
  }
  const positionChanges = sameGeometry ? cached.positionChanges
    : data.beforeLayout ? compareCardPositions(data.beforeLayout, data, geometry, cardDetails) : NO_CHANGE;
  const activeMoveId = data.selected ?? data.beforeLayout?.singleMoveId;
  const activeMove = positionChanges.find((move) => move.id === activeMoveId);
  geometryCache.set(callbacks, { data, routes, regions, far, positionChanges });
  const graphEdges = wires.map(({ key, source, target, item, bundle, both, former, state, lifted }) => {
    const r = routes.get(key);
    const items = bundle ? bundle.map((wire) => wire.item) : [item];
    const work = former ? null : items.reduce((sum, e) => mergeWork(sum, data.work?.get(e.id)), undefined);
    const workLabel = workText(work);
    const selected = items.some((e) => e.id === data.selected),
      dim = filtering && !items.some((e) => matches.has(e.id));
    // In the variants an arrow also lights up for the element at its real end, hidden or not.
    const active = selected || source === data.selected || target === data.selected ||
      (variant !== 'classic' && !bundle && (item.source === data.selected || item.target === data.selected));
    // The experiment: an arrow takes the colour of the area it starts in.
    const tone = choices?.has('tones') && !state && !active
      ? 'var(--sf-wire-tone-' + toneOf(areaOfEnd(item.source) ?? item.source) + ')'
      : null;
    const color = tone || 'var(--sf-' + (state || (active ? 'focus' : 'wire')) + ')';
    const reference = items.every((e) => e.relation === 'assumption');
    const arrow = reference ? undefined : { type: MarkerType.ArrowClosed, color, width: 14, height: 14 };
    const title = bundle
      ? t('Arrows between “{source}” and “{target}”: {count}. The list shows each of them.', {
          source: nodes.get(source).label,
          target: nodes.get(target).label,
          count: items.length,
        })
      : reference
        ? t('Link to an assumption · {label}', { label: item.label || item.id })
        : t('Transition · {label}', { label: item.label || item.id });
    return {
      id: key,
      type: 'wire',
      source,
      target,
      sourceHandle: 'source-' + r.side,
      targetHandle: 'target-' + r.end,
      zIndex: active ? 2 : 1,
      selected,
      ariaLabel: title + (workLabel ? ' · ' + t('Work: {label}', { label: workLabel }) : ''),
      className: (dim ? 'sf-dim ' : '') + (reference ? 'sf-reference ' : '') + (former ? 'sf-former' : ''),
      markerStart: both ? arrow : undefined,
      markerEnd: arrow,
      data: {
        item,
        // What the line stands for: every arrow with its label and the names of its real ends.
        bundle: bundle && {
          title,
          edges: items.map((e) => ({
            id: e.id,
            label: e.label || e.condition || '',
            source: nodes.get(e.source)?.label ?? e.source,
            target: nodes.get(e.target)?.label ?? e.target,
          })),
        },
        reference,
        former,
        lifted,
        state,
        color,
        // The experiment: a caption in the colour of its line.
        toned: Boolean(tone),
        active,
        dim,
        // The experiment: what pointing at a card, a row or an arrow lights up.
        ends: choices?.has('hover')
          ? ['n:' + source, 'n:' + target, 'n:' + item.source, 'n:' + item.target, 'e:' + item.id].join(' ')
          : undefined,
        route: r,
        work,
        motion: !reference && !former && !both && state !== 'removed' && (active || (routes.size <= 35 && !dim)),
        select: callbacks.onSelect,
        reveal: callbacks.onReveal,
      },
    };
  });
  // B: a cable for each pair of areas with arrows between them, with the list of those arrows.
  for (const cable of cables) {
    const ids = cable.members.map((w) => w.item.id);
    const selected = ids.includes(data.selected);
    const active = selected || cable.a === data.selected || cable.b === data.selected ||
      cable.members.some((w) => [w.source, w.target, w.item.source, w.item.target].includes(data.selected));
    const dim = filtering && !ids.some((id) => matches.has(id));
    const states = new Set(cable.members.map((w) => w.state || ''));
    const state = states.size === 1 ? cable.members[0].state : 'edited';
    const color = 'var(--sf-' + (state || (active ? 'focus' : 'wire')) + ')';
    const title = t('Arrows between “{source}” and “{target}”: {count}. The list shows each of them.', {
      source: nodes.get(cable.a).label,
      target: nodes.get(cable.b).label,
      count: ids.length,
    });
    graphEdges.push({
      id: cable.key,
      type: 'cable',
      source: cable.a,
      target: cable.b,
      sourceHandle: 'source-right',
      targetHandle: 'target-left',
      zIndex: active ? 2 : 1,
      selected,
      ariaLabel: title,
      className: dim ? 'sf-dim' : '',
      markerEnd: { type: MarkerType.ArrowClosed, color, width: 14, height: 14 },
      data: {
        route: routes.get(cable.key),
        entries: cable.entries.map((entry) => ({ ...entry, selected: entry.id === data.selected })),
        title,
        color,
        active,
        dim,
        arrowAtStart: cable.arrowAtStart,
        arrowAtEnd: cable.arrowAtEnd,
        select: callbacks.onSelect,
      },
    });
  }
  // The name of an area in the middle of its frame, with the tasks and the work of everything inside.
  const areaLabels = regions
    .filter((region) => !outerFrames.has(region.id))
    .map(({ id, depth, box }) => {
      const item = nodes.get(id),
        sum = rollups.get(id);
      const progress = taskProgress(sum ? sum.tasks.values() : NO_CHANGE);
      return {
        id,
        depth,
        box,
        label: item.label,
        tone: toneOf(id),
        progress,
        work: sum?.work,
        fit: areaFit(item.label, box),
      };
    });
  return {
    nodes,
    edges,
    editable: data.editable,
    selected: data.selected,
    positionChanges,
    activeMove,
    graphNodes,
    graphEdges,
    visible,
    rectangles,
    children,
    expandedGroups,
    groupIndex,
    toneOf,
    regionInput,
    regions,
    areaLines: far.lines,
    hover: Boolean(choices?.has('hover')),
    // How tangled the arrows are: for comparing the variants, read from the browser console.
    routeStats: areas ? null : (detail) => routeStats(routes, rectangles, walls, detail),
    areaLabels,
    selectedGroup: selectedGroup?.id,
    collectionAxes,
    collapsed,
    box: bounds([...rectangles.values(), ...regions.map((region) => region.box),
      ...Array.from(routes.values(), (r) => r.box),
      ...(activeMove ? [activeMove.before, activeMove.after] : [])]),
  };
}

// The head of a line between two areas. It keeps its size on the screen, as the line keeps its width.
function AreaHead({ from, to }) {
  const angle = (Math.atan2(to.y - from.y, to.x - from.x) * 180) / Math.PI;
  return (
    <path
      className="sf-area-head"
      d="M 0 0 L -9 -4.6 L -9 4.6 Z"
      style={{ transform: `translate(${to.x}px, ${to.y}px) rotate(${angle}deg) scale(var(--sf-head))` }}
    />
  );
}

function Canvas({ model, controller, moveReplay }) {
  const [positions, setPositions] = useState(null);
  const [openList, setOpenList] = useState(null);
  const lists = useMemo(
    () => ({ open: openList, toggle: (id) => setOpenList((current) => (current === id ? null : id)) }),
    [openList],
  );
  const callbacks = controller.callbacks;
  useEffect(() => {
    if (!model.editable) {
      controller.dragging = false;
      setPositions(null);
    }
  }, [controller, model.editable]);
  const moveNode = useCallback(
    (node, position) => {
      if (!controller.model.editable) return;
      const original = controller.model.rectangles.get(node.id),
        item = controller.model.nodes.get(node.id);
      if (
        !original ||
        !item ||
        item.externalReference ||
        (original.x === position.x && original.y === position.y)
      )
        return;
      const axes = controller.model.collectionAxes.get(node.id);
      if (axes?.unprojectPosition) {
        const saved = axes.unprojectPosition(node.id, {
          x: position.x - original.x,
          y: position.y - original.y,
        });
        callbacks.onMove?.(node.id, Math.round(saved.x), Math.round(saved.y));
        return;
      }
      function savedCoordinate(axis) {
        const delta = position[axis] - original[axis];
        if (!delta || !axes) return Math.round(item[axis] + delta);
        return Math.round(axes[axis].unprojectMove(node.id, axes[axis].forward(item[axis]) + delta));
      }
      callbacks.onMove?.(node.id, savedCoordinate('x'), savedCoordinate('y'));
    },
    [controller, callbacks],
  );
  const handleChanges = useCallback(
    (changes) => {
      if (!controller.model.editable) return;
      // React Flow emits position changes for pointer dragging and keyboard arrow keys.
      // Keyboard changes have no drag gesture, so submit them directly for review.
      const moves = changes.filter((c) => c.type === 'position' && c.position);
      if (!moves.length) return;
      const c = moves[moves.length - 1];
      if (!c.dragging && !controller.dragging) {
        moveNode(c, c.position);
        return;
      }
      if (c.dragging || controller.dragging) setPositions(new Map(moves.map((m) => [m.id, m.position])));
    },
    [controller, moveNode],
  );
  let nodes = model.graphNodes;
  let regions = model.regions;
  if (model.editable && positions) {
    const preview = new Map(positions);
    // Groups and members are independent React Flow nodes. Move their visible
    // members alongside a dragged header until its local position is committed.
    function moveChildren(id, dx, dy) {
      if (!model.expandedGroups.has(id)) return;
      for (const child of model.children.get(id) || []) {
        const rect = model.rectangles.get(child);
        if (!rect || preview.has(child)) continue;
        preview.set(child, { x: rect.x + dx, y: rect.y + dy });
        moveChildren(child, dx, dy);
      }
    }
    for (const [id, position] of positions) {
      const rect = model.rectangles.get(id);
      if (rect) moveChildren(id, position.x - rect.x, position.y - rect.y);
    }
    nodes = nodes.map((node) => (preview.has(node.id) ? { ...node, position: preview.get(node.id) } : node));
    if (regions.length) {
      // Frames follow the cards while they are dragged.
      const rectangles = new Map(model.rectangles);
      for (const [id, position] of preview) rectangles.set(id, { ...rectangles.get(id), ...position });
      regions = buildGroupFrames({ ...model.regionInput, rectangles });
    }
  }
  // While cards are dragged, the lines between areas would point at where the areas were.
  const far = regions === model.regions;
  return (
    <BundleLists.Provider value={lists}>
    <ReactFlow
      className={model.regions.length ? 'sf-has-areas' : undefined}
      nodes={nodes}
      edges={model.graphEdges}
      nodeTypes={nodeTypes}
      edgeTypes={edgeTypes}
      minZoom={0.04}
      maxZoom={3}
      nodesDraggable={model.editable}
      nodesConnectable={false}
      edgesReconnectable={false}
      deleteKeyCode={null}
      multiSelectionKeyCode={null}
      selectNodesOnDrag={false}
      onlyRenderVisibleElements={nodes.length > 100}
      elevateNodesOnSelect={false}
      elevateEdgesOnSelect={false}
      zIndexMode="manual"
      onInit={(instance) => {
        controller.instance = instance;
        controller.trackZoom(instance.getZoom());
        controller.scheduleView();
      }}
      onMoveStart={(e) => {
        if (e) controller.fitPending = false;
      }}
      onMove={(e, v) => controller.trackZoom(v.zoom)}
      onNodeClick={(e, n) => {
        setOpenList(null);
        callbacks.onSelect?.(n.id);
      }}
      onNodeDoubleClick={(e, n) => {
        // A double click goes inside: it opens or closes a group, or opens the subdiagram of a card.
        // It works from any distance, where the small buttons of a card are gone.
        if (e.target.closest('button')) return;
        const item = controller.model.nodes.get(n.id);
        const details = item && cardDetails(item, n.data.submapCount);
        if (details?.fold) callbacks.onCollapse?.(n.id);
        else if (details?.submap) callbacks.onOpenSubmap?.(n.id);
      }}
      onEdgeMouseEnter={model.hover ? (e, edge) => edge.data?.ends && callbacks.onHover?.({
        ends: ['e:' + edge.data.item.id],
        rows: [edge.data.item.source, edge.data.item.target],
        cards: [edge.source, edge.target],
      }) : undefined}
      onEdgeMouseLeave={model.hover ? () => callbacks.onHover?.(null) : undefined}
      onNodeMouseEnter={model.hover ? (e, n) => callbacks.onHover?.({ ends: ['n:' + n.id] }) : undefined}
      onNodeMouseLeave={model.hover ? () => callbacks.onHover?.(null) : undefined}
      onEdgeClick={(e, edge) => {
        // A line of several arrows lists them. A single arrow is selected.
        if (edge.type === 'cable') callbacks.onSelect?.(edge.data.entries[0]?.id);
        else if (edge.data.bundle) lists.toggle(edge.id);
        else callbacks.onSelect?.(edge.data.item.id);
      }}
      onPaneClick={() => {
        setOpenList(null);
        callbacks.onSelect?.(null);
      }}
      onNodesChange={handleChanges}
      onNodeDragStart={() => {
        controller.dragging = true;
      }}
      onNodeDragStop={(e, n) => {
        controller.dragging = false;
        setPositions(null);
        moveNode(n, n.position);
      }}
      autoPanOnNodeFocus={false}
      zoomOnDoubleClick={false}
      aria-label={t('Interactive map of the project')}
    >
      <Background variant={BackgroundVariant.Dots} gap={18} size={1} color="var(--sf-dot)" />
      {model.hover && <style ref={(el) => (controller.hoverStyle = el)} />}
      {regions.length > 0 && (
        <ViewportPortal>
          <svg className="sf-group-regions" aria-hidden="true">
            {regions.map(({ id, depth, box }) => (
              <rect key={id} data-region-id={id} data-depth={depth} data-selected={id === model.selectedGroup || undefined}
                style={{ color: 'var(--sf-group-' + model.toneOf(id) + ')' }}
                x={box.x} y={box.y} width={box.width} height={box.height} rx={14} />
            ))}
            {far && (
              <g className="sf-area-wires">
                {model.areaLines.map(({ key, path, points, both, count, reference }) => (
                  <g key={key} data-count={Math.min(count, 4)} data-reference={reference || undefined}>
                    <path d={path} />
                    {!reference && <AreaHead from={points.at(-2)} to={points.at(-1)} />}
                    {!reference && both && <AreaHead from={points[1]} to={points[0]} />}
                  </g>
                ))}
              </g>
            )}
          </svg>
        </ViewportPortal>
      )}
      {far && model.areaLabels.length > 0 && (
        <EdgeLabelRenderer>
          {model.areaLabels.map(({ id, depth, box, label, tone, progress, work, fit }) => (
            <div
              key={id}
              className="sf-area-label"
              data-depth={depth}
              style={{
                left: box.x,
                top: box.y,
                width: box.width,
                height: box.height,
                color: 'var(--sf-group-' + tone + ')',
                '--sf-area-fit': fit,
              }}
            >
              <div
                className="sf-area-name nodrag nopan"
                title={[label, progressText(progress)].filter(Boolean).join(' · ')}
                onClick={(e) => {
                  e.stopPropagation();
                  callbacks.onSelect?.(id);
                }}
                onDoubleClick={(e) => {
                  e.stopPropagation();
                  callbacks.onCollapse?.(id);
                }}
              >
                <AreaName
                  label={label}
                  progress={progress}
                  work={work}
                  control={
                    <button
                      type="button"
                      className="sf-enter nodrag nopan"
                      tabIndex={-1}
                      title={t('Collapse the group') + ' · ' + label}
                      aria-label={t('Collapse the group') + ' · ' + label}
                      onClick={(e) => {
                        e.stopPropagation();
                        callbacks.onCollapse?.(id);
                      }}
                      onDoubleClick={(e) => e.stopPropagation()}
                    >
                      <ChevronDown size={15} aria-hidden="true" />
                    </button>
                  }
                />
              </div>
            </div>
          ))}
        </EdgeLabelRenderer>
      )}
      {model.activeMove && (
        <ViewportPortal>
          <ReviewMoves key={model.activeMove.id} change={model.activeMove} replay={moveReplay} />
        </ViewportPortal>
      )}
    </ReactFlow>
    </BundleLists.Provider>
  );
}

// The experiment with arrows: pointing at an arrow, a card or a row of a collapsed group dims every other
// arrow and caption, and an arrow lights up the rows and cards at its two ends.
const quoted = (value) => '"' + String(value).replace(/["\\]/g, '\\$&') + '"';
function hoverRules({ ends = [], rows = [], cards = [] }) {
  const others = ends.map((end) => ':not([data-ends~=' + quoted(end) + '])').join('');
  let css = '.tenetmap-flow .sf-wire-group' + others + ', .tenetmap-flow .sf-wire-label[data-ends]' + others +
    ' { opacity: .14; }';
  for (const end of ends)
    css += '.tenetmap-flow .sf-wire-group[data-ends~=' + quoted(end) + '] .react-flow__edge-path { stroke-width: 2.8px; }';
  for (const id of rows) css += '.tenetmap-flow .sf-port[data-el~=' + quoted(id) + '] { background: var(--sf-hover-row); }';
  for (const id of cards)
    css += '.tenetmap-flow .react-flow__node[data-id=' + quoted(id) + '] { outline: 2px solid var(--sf-focus); outline-offset: 3px; border-radius: 10px; }';
  return css;
}

export class Graph {
  constructor(container, callbacks = {}) {
    this.callbacks = {
      ...callbacks,
      onHover: (spec) => {
        if (this.hoverStyle) this.hoverStyle.textContent = spec ? hoverRules(spec) : '';
      },
      onCollapse: (id) => {
        this.fitPending = false;
        const r = this.model?.rectangles.get(id);
        if (r) this.foldAnchor = { id, x: r.x, y: r.y };
        callbacks.onCollapse?.(id);
      },
    };
    this.container = container;
    this.host = document.createElement('div');
    this.host.className = 'tenetmap-flow';
    this.host.tabIndex = 0;
    container.appendChild(this.host);
    this.root = createRoot(this.host);
    this.fitPending = 'initial';
    this.focusPending = null;
    this.onKey = (e) => {
      if (e.altKey || e.ctrlKey || e.metaKey || e.target.closest('input,textarea,select')) return;
      if (e.key === 'Escape') {
        callbacks.onSelect?.(null);
        this.host.focus({ preventScroll: true });
        return;
      }
      const item = e.target.closest('.react-flow__node,.react-flow__edge');
      if (['Enter', ' '].includes(e.key) && item && !e.target.closest('button')) {
        e.preventDefault();
        e.stopPropagation();
        const key = item.getAttribute('data-id');
        const bundle = this.model?.graphEdges.find((edge) => edge.id === key && edge.data.bundle);
        if (bundle && item.classList.contains('react-flow__edge')) {
          // A line of several arrows opens its list, as a click on it does.
          this.host.querySelector('.sf-bundle-count[data-id="' + CSS.escape(key) + '"]')?.click();
          return;
        }
        callbacks.onSelect?.(
          item.classList.contains('react-flow__node') ? key : key?.replace(/^before\//, ''),
        );
        return;
      }
      if (e.key === '+' || e.key === '=') {
        e.preventDefault();
        this.zoom(1.2);
      } else if (e.key === '-') {
        e.preventDefault();
        this.zoom(1 / 1.2);
      } else if (e.key === '0') {
        e.preventDefault();
        this.fit();
      }
    };
    this.host.addEventListener('keydown', this.onKey, true);
    this.observer = new ResizeObserver(() => {
      if (this.fitPending || this.focusPending) this.scheduleView();
    });
    this.observer.observe(container);
  }

  render(data) {
    // The surrounding panel polls the backend, but selection and graph geometry can stay unchanged.
    const same = (field) => data[field] === this.data?.[field];
    const sameModel = this.data &&
      [
        'nodes',
        'groupIndex',
        'nodeParents',
        'edges',
        'tasks',
        'work',
        'highlight',
        'editable',
        'style',
        'query',
        'matchingIds',
        'selected',
        'collapsed',
        'compactGroups',
        'compactAssumptions',
        'submapCounts',
        'beforeLayout',
        'variant',
        'edgeOptions',
      ].every(same) &&
      (same('changes') || (!data.changes?.length && !this.data.changes?.length));
    if (sameModel && same('moveReplay')) return;
    this.data = data;
    const previous = this.model;
    if (!sameModel) this.model = makeModel(data, this.callbacks);
    // For comparing the variants: how tangled the arrows of the map on screen are.
    window.__tenetmapRouteStats = (detail) => this.model?.routeStats?.(detail);
    if (
      this.foldAnchor &&
      previous?.collapsed.has(this.foldAnchor.id) !== this.model.collapsed.has(this.foldAnchor.id)
    ) {
      const { id, x, y } = this.foldAnchor;
      this.foldAnchor = null;
      const next = this.model.rectangles.get(id);
      // Compaction can move a group's displayed lane. Keep the clicked header
      // at its current screen position, including after a manual pan or zoom.
      if (next && this.instance && !this.focusPending && (x !== next.x || y !== next.y)) {
        const camera = this.instance.getViewport();
        this.instance.setViewport({
          x: camera.x + (x - next.x) * camera.zoom,
          y: camera.y + (y - next.y) * camera.zoom,
          zoom: camera.zoom,
        });
      }
    }
    this.root.render(
      <ReactFlowProvider>
        <Canvas model={this.model} controller={this} moveReplay={data.moveReplay} />
      </ReactFlowProvider>,
    );
    if (this.focusPending || this.fitPending || this.savedViewport) this.scheduleView();
  }

  scheduleView() {
    if (this.frame || this.closed) return;
    this.frame = requestAnimationFrame(() => {
      this.frame = null;
      if (!this.instance || !this.model?.box || !this.host.clientWidth || !this.host.clientHeight) return;
      if (this.fitPending === 'tree') {
        this.fitPending = false;
        this.centerTreeTarget(this.model.box, 1.45);
        return;
      }
      if (this.fitPending) {
        // A map opens on its overview: the titles of groups stay readable however far the camera is.
        // A draft opens on what it changes, with some of the map around it.
        const changes = this.fitPending === 'changes' && this.changedBox();
        this.fitPending = false;
        if (changes) this.showBox(changes, 1);
        else this.showBox(this.model.box, 1.45);
      }
      if (this.savedViewport) {
        this.instance.setViewport(this.savedViewport);
        this.savedViewport = null;
      }
      if (this.focusPending) {
        const { id, fromTree, expand, zoom: savedZoom } = this.focusPending;
        if (fromTree) {
          // A child can be visible only after React commits its expanded parents.
          if ([...expand].some((parent) => this.model.collapsed.has(parent))) return;
          this.focusPending = null;
          const box = treeTargetBounds(this.model, id);
          if (box) this.centerTreeTarget(box, Math.max(savedZoom ?? this.instance.getZoom(), 0.72));
          return;
        }
        const { rectangles, edges } = this.model;
        const rectFor = (key) => rectangles.get(key);
        const edge = edges.get(id);
        const move = this.model.positionChanges.find((change) => change.id === id);
        let box = move ? bounds([move.before, move.after]) : rectFor(id);
        if (!box && edge) {
          const ends = [rectFor(edge.source), rectFor(edge.target)];
          if (ends.every(Boolean)) box = bounds(ends);
        }
        if (!box) {
          if (!this.model.collapsed.size) this.focusPending = null;
          return;
        }
        this.focusPending = null;
        const c = center(box);
        let zoom = Math.max(this.instance.getZoom(), 0.72);
        if (move) {
          zoom = Math.max(0.04, Math.min(zoom, this.host.clientWidth * 0.86 / box.width,
            this.host.clientHeight * 0.84 / box.height));
        }
        this.instance.setCenter(c.x, c.y, { zoom });
      }
    });
  }

  centerTreeTarget(box, maxZoom) {
    const { width, height } = visibleCanvasSize(this.host);
    const zoom = Math.max(0.04, Math.min(maxZoom,
      (width - Math.min(40, width * 0.12)) / Math.max(1, box.width),
      (height - Math.min(40, height * 0.12)) / Math.max(1, box.height)));
    const c = center(box);
    this.instance.setViewport({ x: width / 2 - c.x * zoom, y: height / 2 - c.y * zoom, zoom });
  }

  // The part of this level that the reviewed draft adds, edits, removes or moves.
  changedBox() {
    const { graphNodes, graphEdges, rectangles, positionChanges, nodes, regions } = this.model;
    const frames = new Map(regions.map((region) => [region.id, region.box]));
    const boxes = positionChanges.flatMap((move) => [move.before, move.after]);
    for (const node of graphNodes) {
      if (!node.data.state) continue;
      boxes.push(rectangles.get(node.id));
      // A changed card is shown with the whole group around it.
      const around = frames.get(nodes.get(node.id)?.parent);
      if (around) boxes.push(around);
    }
    for (const edge of graphEdges) if (edge.data.state) boxes.push(edge.data.route.box);
    const box = bounds(boxes);
    const margin = 180;
    return box && { x: box.x - margin, y: box.y - margin, width: box.width + 2 * margin, height: box.height + 2 * margin };
  }

  // Fits a box into the part of the canvas that no panel covers, clear of the controls in its corners.
  showBox(box, maxZoom) {
    const { width, height } = visibleCanvasSize(this.host);
    const top = Math.min(52, height * 0.1),
      bottom = Math.min(64, height * 0.12),
      side = Math.min(28, width * 0.05);
    const zoom = Math.max(0.04, Math.min(maxZoom,
      (width - 2 * side) / Math.max(1, box.width),
      (height - top - bottom) / Math.max(1, box.height)));
    const c = center(box);
    this.instance.setViewport({
      x: width / 2 - c.x * zoom,
      y: top + (height - top - bottom) / 2 - c.y * zoom,
      zoom,
    });
  }

  // Titles of groups keep a readable size on the screen, and cards drop their details when they get small.
  trackZoom(zoom) {
    this.host.style.setProperty('--sf-zoom', zoom.toFixed(3));
    const detail = zoom < 0.42 ? 'far' : zoom < 0.72 ? 'mid' : 'near';
    if (this.host.dataset.detail !== detail) this.host.dataset.detail = detail;
    // The captions of arrows go before the titles of cards do: they are set in smaller type.
    const captions = zoom < 0.56 ? 'off' : 'on';
    if (this.host.dataset.captions !== captions) this.host.dataset.captions = captions;
    const percent = Math.round(zoom * 100);
    if (this.percent !== percent) {
      this.percent = percent;
      this.callbacks.onZoom?.(percent);
    }
  }

  viewport() {
    // A quick tab switch can unmount this canvas before the pending camera is applied.
    if (this.savedViewport || this.fitPending) return this.savedViewport ?? null;
    return this.model?.box && this.instance?.getViewport();
  }
  restore(viewport) {
    this.fitPending = false;
    this.savedViewport = viewport;
    this.scheduleView();
  }
  fit(mode = 'all') {
    this.fitPending = mode;
    this.focusPending = null;
    this.savedViewport = null;
    this.scheduleView();
  }
  zoom(factor) {
    this.instance?.zoomTo(Math.max(0.04, Math.min(3, this.instance.getZoom() * factor)));
  }
  focus(id, { onlyIfOutside = false, fromTree = false } = {}) {
    if (!id || !this.model) return;
    const move = onlyIfOutside && this.model.positionChanges.find((change) => change.id === id);
    const box = onlyIfOutside && (move ? bounds([move.before, move.after]) : this.model.rectangles.get(id));
    if (box && this.instance) {
      const { x, y, zoom } = this.instance.getViewport();
      if (x + box.x * zoom >= 0 && y + box.y * zoom >= 0 &&
          x + (box.x + box.width) * zoom <= this.host.clientWidth &&
          y + (box.y + box.height) * zoom <= this.host.clientHeight) {
        this.focusPending = null;
        return;
      }
    }
    const edge = this.model.edges.get(id),
      keys = edge ? [edge.source, edge.target] : [id],
      expand = new Set();
    this.focusPending = { id, fromTree, expand, zoom: this.savedViewport?.zoom };
    if (fromTree) {
      this.fitPending = false;
      this.savedViewport = null;
    }
    const revealParents = (nodes, key) => {
      let parent = nodes.get(key)?.parent;
      const visited = new Set();
      while (parent && !visited.has(parent)) {
        visited.add(parent);
        if (this.model.collapsed.has(parent)) expand.add(parent);
        parent = nodes.get(parent)?.parent;
      }
    };
    for (const key of keys) revealParents(this.model.nodes, key);
    const base = this.data.beforeLayout;
    if (base?.moves.some((change) => change.id === id)) revealParents(base.nodes, id);
    for (const key of expand) this.callbacks.onCollapse?.(key);
    this.scheduleView();
  }
  destroy() {
    this.closed = true;
    if (this.frame) cancelAnimationFrame(this.frame);
    this.observer.disconnect();
    this.host.removeEventListener('keydown', this.onKey, true);
    this.host.remove();
    const root = this.root;
    // The containing React tree can be in its own commit when it releases this nested root.
    queueMicrotask(() => root.unmount());
  }
}
