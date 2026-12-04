import React, { useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ArrowUpRight, ChevronDown, ChevronRight, ListChecks } from 'lucide-react';
import { nodeAppearanceKey } from './assumptions.mjs';
import { hierarchyOf, opensDiagram, tasksByNode, visibleBranches } from './mapHierarchy.mjs';
import { nodeAppearances } from './nodeTypes.js';
import { pathTo } from './submaps.mjs';
import SidebarTasks from './SidebarTasks.jsx';
import { t } from './i18n.mjs';

function openChildGroups(branches, parentId, children) {
  for (const child of children.get(parentId) ?? []) {
    if (child.type === 'group' && children.has(child.id) && !branches.has(child.id)) {
      branches.set(child.id, true);
    }
  }
}

export default function SidebarMapTree({ nodes, tasks, inside, selected, active, visible, onOpen, onGroup, onNode, onOpenTask }) {
  const { index, children } = useMemo(() => hierarchyOf(nodes), [nodes]);
  const nodeTasks = useMemo(() => tasksByNode(index, tasks), [index, tasks]);
  const [openTaskLists, setOpenTaskLists] = useState(() => new Set());
  const taskListPrefix = useId();
  const [expanded, setExpanded] = useState(() => new Map());
  const rows = useMemo(() => visibleBranches(children, expanded), [children, expanded]);
  const currentId = active ? (index.has(selected) ? selected : inside) : null;
  const selectedGroup = active && index.get(selected)?.type === 'group' ? index.get(selected) : null;
  const lastLocation = useRef(null);
  const activeRow = useRef(null);
  const reveal = useRef(false);

  useLayoutEffect(() => {
    if (!active) return;
    const path = pathTo(index, currentId);
    const location = JSON.stringify([inside, ...path.map((node) => node.id)]);
    // A data refresh should preserve branches the reader has closed by hand.
    if (location === lastLocation.current) return;
    lastLocation.current = location;
    reveal.current = true;
    setExpanded((previous) => {
      const next = new Map(previous);
      for (const node of path) {
        if (children.has(node.id) && (node.id !== currentId || node.id === inside || node.id === selectedGroup?.id)) {
          next.set(node.id, true);
        }
      }
      if (inside && next.get(inside)) openChildGroups(next, inside, children);
      if (selectedGroup && selectedGroup.id !== inside) openChildGroups(next, selectedGroup.id, children);
      return next;
    });
  }, [active, index, children, currentId, inside, selectedGroup]);

  useLayoutEffect(() => {
    if (visible && active) reveal.current = true;
  }, [visible, active]);

  useLayoutEffect(() => {
    if (!active || !visible || !reveal.current || !activeRow.current) return;
    const frame = requestAnimationFrame(() => {
      const element = activeRow.current;
      const sidebar = element?.closest('.sidebar');
      if (!sidebar || !element.getClientRects().length) return;
      const bounds = sidebar.getBoundingClientRect();
      const top = bounds.top + parseFloat(getComputedStyle(sidebar).paddingTop)
        + sidebar.querySelector('.sidebar-map-heading').offsetHeight;
      const row = element.getBoundingClientRect();
      if (row.top < top) sidebar.scrollTop += row.top - top;
      else if (row.bottom > bounds.bottom) sidebar.scrollTop += row.bottom - bounds.bottom;
      reveal.current = false;
    });
    return () => cancelAnimationFrame(frame);
  }, [active, visible, rows, currentId, inside]);

  function toggle(id) {
    setExpanded((previous) => {
      const next = new Map(previous);
      next.set(id, !previous.get(id));
      if (next.get(id)) openChildGroups(next, id, children);
      return next;
    });
  }

  function toggleTasks(id) {
    setOpenTaskLists((previous) => {
      const next = new Set(previous);
      if (next.has(id)) next.delete(id);
      else next.add(id);
      return next;
    });
  }

  return (
    <div className="sidebar-map-tree">
      <div id="sidebar-tree-panel" className="sidebar-explorer-panel">
        {rows.length ? (
          <ul aria-label={t('Hierarchy of the project')}>
            {rows.map(({ node, depth }) => {
              const isMap = opensDiagram(node, children);
              const styleKey = nodeAppearanceKey(node);
              const appearance = Object.hasOwn(nodeAppearances, styleKey) ? nodeAppearances[styleKey] : nodeAppearances.action;
              const Icon = appearance.icon;
              const isExpanded = Boolean(expanded.get(node.id));
              const onSelect = node.type === 'group' ? onGroup : isMap ? onOpen : onNode;
              const linkedTasks = nodeTasks.get(node.id);
              const tasksOpen = openTaskLists.has(node.id);
              const tasksId = taskListPrefix + '-tasks-' + node.id;
              const tasksLabel = t('Tasks pinned to “{label}”', { label: node.label });
              return (
                <li key={node.id} className="sidebar-tree-item" style={{ '--tree-indent': Math.min(depth, 6) * 9 + 'px' }}>
                  <div className="sidebar-tree-row" ref={currentId === node.id ? activeRow : undefined}>
                    {children.has(node.id) ? (
                      <button type="button" className="sidebar-tree-toggle" aria-expanded={isExpanded}
                        aria-label={(isExpanded ? t('Collapse') : t('Expand')) + ' · ' + node.label}
                        onClick={() => toggle(node.id)}>
                        {isExpanded ? <ChevronDown size={13} aria-hidden="true" /> : <ChevronRight size={13} aria-hidden="true" />}
                      </button>
                    ) : <span aria-hidden="true" className="sidebar-tree-toggle-space" />}
                    <button type="button" className="sidebar-tree-name" title={node.label}
                      aria-current={currentId === node.id && selectedGroup?.id !== node.id ? 'location' : undefined}
                      aria-pressed={node.type === 'group' ? selectedGroup?.id === node.id : undefined}
                      onClick={() => onSelect(node.id)}>
                      <Icon size={14} aria-hidden="true" /><span>{node.label}</span>
                    </button>
                    {node.type === 'group' && children.has(node.id) && (
                      <button type="button" className="sidebar-open-group"
                        aria-label={t('Open the subdiagram · {label}', { label: node.label })}
                        title={t('Open the subdiagram · {label}', { label: node.label })}
                        onClick={() => onOpen(node.id)}>
                        <ArrowUpRight size={14} aria-hidden="true" />
                      </button>
                    )}
                    {linkedTasks && (
                      <button type="button" className="sidebar-node-tasks-toggle"
                        aria-label={tasksLabel + ' (' + linkedTasks.length + ')'} title={tasksLabel}
                        aria-expanded={tasksOpen} aria-controls={tasksId} onClick={() => toggleTasks(node.id)}>
                        <ListChecks size={13} aria-hidden="true" />{linkedTasks.length}
                      </button>
                    )}
                  </div>
                  {linkedTasks && (
                    <div className="sidebar-node-tasks" id={tasksId} hidden={!tasksOpen}>
                      {tasksOpen && <SidebarTasks tasks={linkedTasks} onTask={onOpenTask} label={tasksLabel} />}
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        ) : <p className="sidebar-tree-empty">{t('No nodes on the map.')}</p>}
      </div>
    </div>
  );
}
