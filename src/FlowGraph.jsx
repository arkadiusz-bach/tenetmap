import React, { memo, useCallback, useEffect, useMemo, useState } from 'react';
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
import { layoutCards, compareCardPositions, MEMBERSHIP_ROW_HEIGHT } from './cardLayout.mjs';
import { buildGroupRegions, trailContours, trailMembers } from './groupRegions.mjs';
import { routeEdges } from './edgeRouting.mjs';
import { highlightedGroupNodes, positionOnlyChange } from './submaps.mjs';
import { RULE_STATUS_LABELS } from './RuleStatus.jsx';

import { nodeAppearances } from './nodeTypes.js';
import { t, tn } from './i18n.mjs';

const SYMBOL = { added: '+', edited: '±', removed: '−' };
const NO_CHANGE = [];
const SIDES = [Position.Top, Position.Right, Position.Bottom, Position.Left];
const geometryCache = new WeakMap();
const geometryKeys = ['nodes', 'groupIndex', 'groupTrails', 'nodeParents', 'showGroupOutlines', 'edges', 'changes', 'style', 'collapsed',
  'compactGroups', 'compactAssumptions', 'submapCounts', 'beforeLayout'];
const center = (r) => ({ x: r.x + r.width / 2, y: r.y + r.height / 2 });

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
  if (!model.groupIndex.has(id)) return model.rectangles.get(id);
  // An outline has no node rectangle of its own. Include visible descendants
  // from every nested folder, plus the header in layouts that display it.
  const cards = [];
  for (const [cardId, rect] of model.rectangles) {
    if (cardId === id || model.groupTrails.get(cardId)?.some((group) => group.id === id)) cards.push(rect);
  }
  return bounds(cards);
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
  const fold = item.type === 'group' && !item.externalReference && submapCount > 0;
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

const Card = memo(function Card({ id, data }) {
  const {
    item,
    groupOwner,
    groupSelf,
    membershipTrail = [],
    folderView,
    selectedGroup,
    onInspectGroup,
    onPointGroup,
    expandedGroup,
    collapsed,
    owner,
    state,
    style,
    counts,
    work,
    onCollapse,
    onInspect,
    submapCount,
    onOpenSubmap,
  } = data;
  const Owner = /agent|codex|claude|bot/i.test(owner || '') ? Bot : UserRound;
  const footer = cardDetails(item, submapCount);
  const Icon = footer.appearance.icon;
  const groupMark = groupSelf || groupOwner;
  const tree = folderView === 'tree' || folderView === 'pencil';
  const treeStep = Math.min(7, 36 / Math.max(1, membershipTrail.length - 1));
  const pointGroup = folderView === 'focus' ? onPointGroup : null;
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
  const meta =
    style !== 'scheme' &&
    (collapsed && counts ? (
      counts
    ) : owner ? (
      <>
        <Owner size={12} aria-hidden="true" />
        {owner}
      </>
    ) : data.taskCount ? (
      tn('{count} task', '{count} tasks', data.taskCount)
    ) : null);
  const metadata = meta && (
    <div className="sf-meta" title={collapsed && counts ? counts : owner}>
      {meta}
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
      data-folder-view={folderView || undefined}
      style={{
        '--sf-group-ink': groupMark && !folderView ? `var(--sf-group-${groupMark.tone})` : undefined,
        '--sf-selection-ink': selectedGroup ? `var(--sf-group-${selectedGroup.tone})` : undefined,
        '--sf-member-space': membershipTrail.length * MEMBERSHIP_ROW_HEIGHT + 'px',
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
        state,
      ].join(' ')}
      title={item.label}
    >
      <Handles />
      <WorkMarks entry={work} />
      {!expandedGroup && inProgress(work) && <span className="sf-pulse" aria-hidden="true" />}
      {groupMark && !folderView && <span className="sf-group-stripe" aria-hidden="true" />}
      {expandedGroup ? (
        <div className="sf-group-title">
          {typeIcon}
          <strong className="sf-name" title={item.label}>
            {item.label}
          </strong>
          {toggle}
        </div>
      ) : workflow ? (
        <>
          {typeIcon}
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
      {!workflow && footer.visible && (
        <div className="sf-actions">
          <NodeTags item={item} limit={footer.submap || footer.sequence ? 1 : 2} />
          {sequence}
          {submap}
        </div>
      )}
      {membershipTrail.length > 0 && (
        <div
          className="sf-membership-trail nodrag nopan"
          data-tree-trail={tree || undefined}
          style={tree ? { '--sf-tree-step': treeStep + 'px' } : undefined}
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
          {membershipTrail.map((group, depth) => (
            <button
              type="button"
              className="sf-membership nodrag nopan"
              key={group.id}
              data-group-id={group.id}
              aria-current={group.id === selectedGroup?.id ? 'true' : undefined}
              style={{
                '--sf-owner-ink': `var(--sf-group-${group.tone})`,
                '--sf-tree-indent': tree ? depth * treeStep + 'px' : undefined,
              }}
              title={group.pathLabel}
              aria-label={t('Show the details of the group · {label}', { label: group.pathLabel })}
              onPointerEnter={pointGroup ? () => pointGroup(group.id) : undefined}
              onPointerLeave={pointGroup ? (event) => {
                if (!event.currentTarget.matches(':focus-visible')) pointGroup(null);
              } : undefined}
              onFocus={pointGroup ? () => pointGroup(group.id) : undefined}
              onBlur={pointGroup ? () => pointGroup(null) : undefined}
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
              <Folder size={folderView ? 10 : 11} aria-hidden="true" />
              {tree && treeStep < 3 && <small className="sf-tree-depth" aria-hidden="true">{depth + 1}</small>}
              <span>{group.displayLabel}</span>
            </button>
          ))}
        </div>
      )}
      {state === 'moved'
        ? <span className="sf-move-dot" role="img" aria-label={t('Position changed')} title={t('Position changed')} />
        : state && <span className="sf-change">{SYMBOL[state]}</span>}
    </div>
  );
});

const Wire = memo(function Wire(props) {
  const {
    data,
    sourceX: sx,
    sourceY: sy,
    targetX: tx,
    targetY: ty,
    sourcePosition,
    targetPosition,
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
  const reference = data.item.relation === 'assumption';
  const label = data.item.label || (reference ? t('Assumption') : data.item.condition) || '';
  // Marks of an arrow without a label sit halfway along its route.
  const spot = data.work && !(label || data.state) && (moving ? { x, y } : midpoint(r.points));
  return (
    <>
      <path d={path} className="sf-wire-underlay" fill="none" pointerEvents="none" aria-hidden="true" />
      {!data.dim && inProgress(data.work) && (
        <path d={path} className="sf-wire-pulse" fill="none" pointerEvents="none" aria-hidden="true" />
      )}
      <BaseEdge
        id={props.id}
        path={path}
        markerEnd={markerEnd}
        interactionWidth={20}
        style={{
          stroke: data.color,
          strokeWidth: data.active ? 2.6 : 1.75,
          strokeDasharray: data.state === 'removed' ? '5 4' : undefined,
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
      {(label || data.state) && (
        <EdgeLabelRenderer>
          <button
            type="button"
            data-id={data.item.id}
            className={
              'sf-wire-label nodrag nopan ' +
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
              color: data.state || data.active ? data.color : 'var(--sf-muted)',
            }}
            onClick={(e) => {
              e.stopPropagation();
              data.select(data.item.id);
            }}
          >
            <span>{r.text}</span>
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
const nodeTypes = { card: Card },
  edgeTypes = { wire: Wire };

function makeModel(data, callbacks) {
  const changes = data.changes || NO_CHANGE;
  const changed = new Map(changes.map((c) => [c.id, c]));
  const nodes = indexChanges(data.nodes, changes, 'node'),
    edges = indexChanges(data.edges, changes, 'edge');
  const tasks = indexChanges(data.tasks || [], changes, 'task'),
    links = new Map();
  for (const task of tasks.values())
    for (const key of task.anchors || []) {
      if (!links.has(key)) links.set(key, []);
      links.get(key).push(task);
    }
  const geometry = layoutCards(nodes, data, cardDetails);
  const { children, hideFolders, collapsed, groupIndex, groupTrails, trailFor, ownerGroup,
    expandedGroups, rectangles, visible, collectionAxes } = geometry;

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
  // Aggregate work by stable ID across hidden children and internal transitions.
  const rollups = new Map();
  function addToGroup(group, key) {
    if (!collapsed.has(group)) return;
    if (!rollups.has(group)) rollups.set(group, { tasks: new Set(), owners: new Set() });
    const tally = rollups.get(group);
    for (const task of links.get(key) || [])
      if (task.status !== 'done') {
        tally.tasks.add(task.id);
        if (task.owner) tally.owners.add(task.owner);
      }
    tally.work = mergeWork(tally.work, data.work?.get(key));
  }
  for (const [key, group] of visible) addToGroup(group, key);
  for (const e of edges.values()) {
    addToGroup(visible.get(e.source), e.id);
    addToGroup(visible.get(e.target), e.id);
  }
  const selectedGroup = groupIndex.get(data.selected);
  const relatedToGroup = hideFolders ? null : highlightedGroupNodes(nodes, children, collapsed, data.selected);
  const cached = geometryCache.get(callbacks);
  const sameGeometry = cached && geometryKeys.every((key) => cached.data[key] === data[key]);
  const regionInput = { nodes, rectangles, expandedGroups, nodeParents: data.nodeParents, scopeGroupId: data.scopeGroupId };
  let regions = [];
  if (data.showGroupOutlines !== false) {
    const reuse = sameGeometry && cached.data.showGroupOutlines !== false && cached.data.scopeGroupId === data.scopeGroupId;
    regions = reuse ? cached.regions : buildGroupRegions(regionInput);
  }
  const outlined = new Set(regions.map((group) => group.id));
  const multipleMoves = Boolean(data.beforeLayout && !data.beforeLayout.singleMoveId);
  const graphNodes = [...rectangles].map(([id, r]) => {
    const item = nodes.get(id),
      linked = links.get(id) || [],
      change = changed.get(id),
      state = multipleMoves && positionOnlyChange(change) ? 'moved' : changeType(change);
    const work = collapsed.has(id) ? rollups.get(id)?.work : data.work?.get(id);
    const workLabel = workText(work);
    const sum = rollups.get(id),
      expandedGroup = expandedGroups.has(id),
      isSelected = data.selected === id;
    const dim = filtering && !matches.has(id);
    const trail = trailFor(item);
    const related = hideFolders ? selectedGroup && trail.some((group) => group.id === selectedGroup.id) : relatedToGroup.has(id);
    const groupOwner = hideFolders ? trail.at(-1) : ownerGroup(item);
    const showOwner = groupOwner && (item.externalReference || !outlined.has(groupOwner.id));
    return {
      id,
      type: 'card',
      position: { x: r.x, y: r.y },
      width: r.width,
      height: r.height,
      selected: isSelected,
      zIndex: 2,
      draggable: data.editable && !item.externalReference,
      selectable: true,
      connectable: false,
      ariaLabel:
        (nodeAppearances[nodeAppearanceKey(item)] || nodeAppearances.action).label + ' · ' + item.label +
        (groupOwner ? ' · ' + t('Group: {label}', { label: groupOwner.pathLabel }) : '') +
        (workLabel ? ' · ' + t('Work: {label}', { label: workLabel }) : ''),
      className: (dim ? 'sf-dim ' : '') + (related ? 'sf-group-related' : ''),
      data: {
        item,
        groupSelf: groupIndex.get(id),
        groupOwner,
        membershipTrail: hideFolders ? trail : showOwner ? [groupOwner] : NO_CHANGE,
        folderView: data.folderView,
        selectedGroup,
        onInspectGroup: callbacks.onInspect,
        expandedGroup,
        onInspect: callbacks.onInspect,
        onOpenSubmap: callbacks.onOpenSubmap,
        submapCount: item.type === 'group' ? children.get(id)?.length || 0 : data.submapCounts?.[id] || 0,
        style: data.style,
        state,
        owner: item.owner || linked.find((task) => task.owner)?.owner,
        taskCount: linked.length,
        collapsed: collapsed.has(id),
        counts: sum?.tasks.size
          ? tn('{count} task', '{count} tasks', sum.tasks.size) + ' · ' +
            tn('{count} assignee', '{count} assignees', sum.owners.size)
          : '',
        work,
        onCollapse: callbacks.onCollapse,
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
  // Selection and search change presentation without moving any tracks.
  const routes = sameGeometry ? cached.routes : routeEdges(visibleWires, rectangles);
  const positionChanges = sameGeometry ? cached.positionChanges
    : data.beforeLayout ? compareCardPositions(data.beforeLayout, data, geometry, cardDetails) : NO_CHANGE;
  const activeMoveId = data.selected ?? data.beforeLayout?.singleMoveId;
  const activeMove = positionChanges.find((move) => move.id === activeMoveId);
  geometryCache.set(callbacks, { data, routes, regions, positionChanges });
  const graphEdges = visibleWires.map(({ key, source, target, item, former, state }) => {
    const r = routes.get(key);
    const work = former ? null : data.work?.get(item.id);
    const workLabel = workText(work);
    const selected = data.selected === item.id,
      dim = filtering && !matches.has(item.id);
    const active = selected || source === data.selected || target === data.selected;
    const color = 'var(--sf-' + (state || (active ? 'focus' : 'wire')) + ')';
    const reference = item.relation === 'assumption';
    return {
      id: key,
      type: 'wire',
      source,
      target,
      sourceHandle: 'source-' + r.side,
      targetHandle: 'target-' + r.end,
      zIndex: active ? 2 : 1,
      selected,
      ariaLabel:
        (reference
          ? t('Link to an assumption · {label}', { label: item.label || item.id })
          : t('Transition · {label}', { label: item.label || item.id })) +
        (workLabel ? ' · ' + t('Work: {label}', { label: workLabel }) : ''),
      className: (dim ? 'sf-dim ' : '') + (reference ? 'sf-reference ' : '') + (former ? 'sf-former' : ''),
      markerEnd: reference ? undefined : { type: MarkerType.ArrowClosed, color, width: 14, height: 14 },
      data: {
        item,
        former,
        state,
        color,
        active,
        dim,
        route: r,
        work,
        motion: !reference && !former && state !== 'removed' && (active || (routes.size <= 35 && !dim)),
        select: callbacks.onSelect,
      },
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
    groupTrails,
    regionInput,
    regions,
    folderView: data.folderView,
    selectedGroup: selectedGroup?.id,
    trailMembers: data.folderView === 'pencil' || data.folderView === 'focus'
      ? trailMembers(graphNodes, data.folderView === 'focus') : null,
    collectionAxes,
    collapsed,
    box: bounds([...rectangles.values(), ...Array.from(routes.values(), (r) => r.box),
      ...(activeMove ? [activeMove.before, activeMove.after] : [])]),
  };
}

function PencilRegions({ model, rectangles, controller }) {
  const [active, setActive] = useState(null);
  const lastPointer = React.useRef(null);
  const geometry = useMemo(() => {
    const direct = model.trailMembers;
    const all = trailMembers(model.graphNodes, true);
    const outlines = trailContours(direct, rectangles, direct.keys());
    // At rest we draw the direct groups. Hit-testing also needs each ancestor's
    // full footprint, including the space between its nested groups.
    const ancestors = [...all.keys()].filter((id) => all.get(id).length !== direct.get(id)?.length);
    const expanded = trailContours(all, rectangles, ancestors);
    const shapes = new Map([...outlines, ...expanded].map((shape) => [shape.id, shape]));
    const hits = [...shapes.values()].map(({ id, d, box }) => ({
      id, path: new Path2D(d), box, depth: model.groupTrails.get(id)?.length ?? 0, area: box.width * box.height,
    })).sort((a, b) => b.depth - a.depth || a.area - b.area || a.id.localeCompare(b.id));
    return { outlines, shapes, hits };
  }, [model.trailMembers, model.graphNodes, model.groupTrails, rectangles]);

  useEffect(() => {
    const host = controller.host;
    const context = document.createElement('canvas').getContext('2d');
    let current = null, frame = 0, pointer;
    const highlight = (id) => {
      if (current !== id) {
        current = id;
        setActive(id);
      }
    };
    const groupAt = (target) => {
      const label = target?.closest?.('[data-group-id]');
      const node = target?.closest?.('.react-flow__node');
      return label?.dataset.groupId ?? node?.querySelector('.sf-card')?.dataset.groupMark ?? null;
    };
    const cancelHit = () => {
      cancelAnimationFrame(frame);
      frame = 0;
    };
    const pointAt = (target, position) => {
      if (!host.contains(target)) {
        cancelHit();
        highlight(null);
        return;
      }
      if (target.closest('.react-flow__node')) {
        cancelHit();
        highlight(groupAt(target));
        return;
      }
      // The region SVG stays pointer-transparent, including inside its fill.
      // Hit-test its cached paths without intercepting background clicks or pans.
      pointer = position;
      if (frame) return;
      frame = requestAnimationFrame(() => {
        frame = 0;
        const point = controller.instance?.screenToFlowPosition(pointer, { snapToGrid: false });
        if (!point || !context) {
          highlight(null);
          return;
        }
        const tolerance = 2 / controller.instance.getZoom();
        context.lineWidth = 2 * tolerance;
        const hit = geometry.hits.find((shape) => {
          const box = shape.box;
          if (point.x < box.x - tolerance || point.x > box.x + box.width + tolerance ||
            point.y < box.y - tolerance || point.y > box.y + box.height + tolerance) return false;
          return context.isPointInPath(shape.path, point.x, point.y) || context.isPointInStroke(shape.path, point.x, point.y);
        });
        highlight(hit?.id ?? null);
      });
    };
    const onPointerMove = (event) => {
      if (event.pointerType === 'touch' || event.buttons) {
        lastPointer.current = null;
        cancelHit();
        highlight(null);
        return;
      }
      lastPointer.current = { x: event.clientX, y: event.clientY };
      pointAt(event.target, lastPointer.current);
    };
    const focus = (target) => {
      cancelHit();
      if (host.contains(target) && target?.matches(':focus-visible')) {
        highlight(groupAt(target));
      } else if (lastPointer.current) {
        const { x, y } = lastPointer.current;
        pointAt(document.elementFromPoint(x, y), lastPointer.current);
      } else {
        highlight(null);
      }
    };
    const focusIn = (event) => focus(event.target);
    const focusOut = (event) => focus(event.relatedTarget);
    const leave = () => {
      lastPointer.current = null;
      focus(document.activeElement);
    };
    setActive(null);
    focus(document.activeElement);
    host.addEventListener('pointermove', onPointerMove, true);
    host.addEventListener('pointerleave', leave);
    host.addEventListener('focusin', focusIn);
    host.addEventListener('focusout', focusOut);
    return () => {
      cancelHit();
      host.removeEventListener('pointermove', onPointerMove, true);
      host.removeEventListener('pointerleave', leave);
      host.removeEventListener('focusin', focusIn);
      host.removeEventListener('focusout', focusOut);
    };
  }, [controller, geometry]);

  const selected = geometry.shapes.get(model.selectedGroup);
  const hovered = geometry.shapes.get(active);
  const visible = geometry.outlines.filter((shape) => shape.id !== selected?.id && shape.id !== hovered?.id);
  if (selected && selected !== hovered) visible.push(selected);
  if (hovered) visible.push(hovered);
  return visible.map(({ id, d }) => (
    <g key={id} data-region-id={id} data-highlighted={id === (hovered ?? selected)?.id || undefined}
      data-selected={id === model.selectedGroup || undefined}
      style={{ color: `var(--sf-group-${model.groupIndex.get(id).tone})` }}>
      <path d={d} />
    </g>
  ));
}

function Canvas({ model, controller, moveReplay }) {
  const [positions, setPositions] = useState(null);
  const [pointedGroup, setPointedGroup] = useState(null);
  useEffect(() => setPointedGroup(null), [model.folderView]);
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
  let nodes = useMemo(() => model.folderView === 'focus'
    ? model.graphNodes.map((node) => ({ ...node, data: { ...node.data, onPointGroup: setPointedGroup } }))
    : model.graphNodes, [model.folderView, model.graphNodes]);
  let regions = model.regions;
  let displayedRects = model.rectangles;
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
    if (regions.length || model.trailMembers) {
      displayedRects = new Map(model.rectangles);
      for (const [id, position] of preview) displayedRects.set(id, { ...displayedRects.get(id), ...position });
      if (regions.length) regions = buildGroupRegions({ ...model.regionInput, rectangles: displayedRects });
    }
  }
  const focusGroup = model.trailMembers?.has(model.selectedGroup) ? model.selectedGroup : pointedGroup;
  const previewRegions = useMemo(() => {
    if (model.folderView !== 'focus' || !model.trailMembers) return NO_CHANGE;
    return trailContours(model.trailMembers, displayedRects, [focusGroup]);
  }, [model.trailMembers, model.folderView, displayedRects, focusGroup]);
  const drawnRegions = model.folderView ? previewRegions : regions;
  const pencil = model.folderView === 'pencil' && model.trailMembers?.size > 0;
  return (
    <ReactFlow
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
        controller.scheduleView();
      }}
      onMoveStart={(e) => {
        if (e) controller.fitPending = false;
      }}
      onMove={(e, v) => {
        const z = Math.round(v.zoom * 100);
        if (controller.percent !== z) {
          controller.percent = z;
          callbacks.onZoom?.(z);
        }
      }}
      onNodeClick={(e, n) => callbacks.onSelect?.(n.id)}
      onEdgeClick={(e, edge) => callbacks.onSelect?.(edge.data.item.id)}
      onPaneClick={() => callbacks.onSelect?.(null)}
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
      {(pencil || drawnRegions.length > 0) && (
        <ViewportPortal>
          <svg className={model.folderView ? 'sf-group-regions sf-folder-preview-regions' : 'sf-group-regions'}
            data-mode={model.folderView ?? 'contour'} aria-hidden="true">
            {pencil ? <PencilRegions model={model} rectangles={displayedRects} controller={controller} /> : drawnRegions.map(({ id, d }) => (
              <g key={id} data-region-id={id} data-selected={id === model.selectedGroup || undefined}
                style={{ color: 'var(--sf-group-' + model.groupIndex.get(id).tone + ')' }}>
                <path d={d} />
              </g>
            ))}
          </svg>
        </ViewportPortal>
      )}
      {model.activeMove && (
        <ViewportPortal>
          <ReviewMoves key={model.activeMove.id} change={model.activeMove} replay={moveReplay} />
        </ViewportPortal>
      )}
    </ReactFlow>
  );
}

export class Graph {
  constructor(container, callbacks = {}) {
    this.callbacks = {
      ...callbacks,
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
        'groupTrails',
        'nodeParents',
        'showGroupOutlines',
        'folderView',
        'scopeGroupId',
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
      ].every(same) &&
      (same('changes') || (!data.changes?.length && !this.data.changes?.length));
    if (sameModel && same('moveReplay')) return;
    this.data = data;
    const previous = this.model;
    if (!sameModel) this.model = makeModel(data, this.callbacks);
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
        const initial = this.fitPending === 'initial';
        this.fitPending = false;
        const b = this.model.box,
          w = this.host.clientWidth,
          h = this.host.clientHeight;
        const zoom = Math.max(
          0.04,
          Math.min(
            1.45,
            (w - Math.min(70, w * 0.1)) / Math.max(1, b.width),
            (h - Math.min(72, h * 0.14)) / Math.max(1, b.height),
          ),
        );
        if (initial && zoom < 0.85) {
          // A full overview can shrink the labels beyond readability. Open on
          // the start at normal scale, leaving Fit available for that overview.
          const model = this.model;
          const start = [...model.nodes.values()].find((n) => n.type === 'start');
          const targets = new Set(model.graphEdges.map((edge) => edge.target));
          const first = start?.id ?? model.graphEdges.find((edge) => !targets.has(edge.source))?.source;
          let entry = model.rectangles.get(model.visible.get(first));
          if (!entry) {
            for (const rect of model.rectangles.values()) {
              if (!entry || rect.x + rect.y < entry.x + entry.y) entry = rect;
            }
          }
          const offset = (size, origin, length, focus) =>
            length + 64 <= size
              ? (size - length) / 2 - origin
              : Math.min(32 - origin, Math.max(size - 32 - origin - length, size / 2 - focus));
          this.instance.setViewport({
            x: offset(w, b.x, b.width, entry.x + Math.min(entry.width / 2, w / 4)),
            y: offset(h, b.y, b.height, entry.y + Math.min(entry.height / 2, h / 4)),
            zoom: 1,
          });
        } else {
          const c = center(b);
          this.instance.setViewport({ x: w / 2 - c.x * zoom, y: h / 2 - c.y * zoom, zoom });
        }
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
        const { rectangles, graphNodes, edges } = this.model;
        // A folder can be represented solely by a path on its member cards.
        const rectFor = (key) => rectangles.get(key) ?? rectangles.get(
          graphNodes.find((node) => node.data.membershipTrail.some((group) => group.id === key))?.id,
        );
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
