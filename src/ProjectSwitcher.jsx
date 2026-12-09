import React, { useEffect, useRef, useState } from 'react';
import { Building2, Check, ChevronDown, ChevronRight, ChevronsUpDown, Plus, Settings, Settings2 } from 'lucide-react';
import { t } from './i18n.mjs';
import './projectSwitcher.css';

// The first letter of a project's name, for the square that stands for it in the collapsed menu.
export const projectInitial = (name) => (String(name || '').trim()[0] || '?').toLocaleUpperCase();

// Unified Tenant -> Project tree switcher at the top of the sidebar.
// In multi-tenant mode, displays the active tenant and project on one trigger button and opens
// a hierarchical Tenant -> Projects tree where clicking any project switches both tenant and project.
// In standard single-tenant mode, renders the flat list of projects.
export default function ProjectSwitcher({
  projects,
  current,
  waiting = {},
  onSwitch,
  onNew,
  onSettings,
  multitenant = false,
  tenants = [],
  tenantTree = null,
  currentTenantId = '',
  currentTenantName = '',
  isSuperAdmin = false,
  onSwitchTenant,
  onSelectTenantProject,
  onManageTenants,
  onOpenMenu,
}) {
  const [open, setOpen] = useState(false);
  const [place, setPlace] = useState(null);
  const [collapsedTenants, setCollapsedTenants] = useState({});
  const root = useRef(null);
  const list = useRef(null);
  const active = projects.find((p) => p.id === current);

  useEffect(() => {
    if (!open) return undefined;
    onOpenMenu?.();
    const outside = (e) => { if (!root.current?.contains(e.target)) setOpen(false); };
    const keys = (e) => {
      if (e.key === 'Escape') {
        // Handled: the menu at the side around the switcher on a phone stays open (src/shell/useEscape.js).
        e.preventDefault();
        setOpen(false);
        root.current?.querySelector('.project-switcher-trigger')?.focus();
        return;
      }
      if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
      const items = [...(list.current?.querySelectorAll('[role="menuitem"], [role="menuitemradio"]') || [])];
      if (!items.length) return;
      e.preventDefault();
      const at = items.indexOf(document.activeElement);
      const next = e.key === 'ArrowDown' ? (at + 1) % items.length : (at - 1 + items.length) % items.length;
      items[next].focus();
    };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', keys);
    requestAnimationFrame(() => list.current?.querySelector('[aria-checked="true"], [role="menuitem"]')?.focus());
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('keydown', keys);
    };
  }, [open]);

  const choose = (action) => () => {
    setOpen(false);
    action?.();
  };

  const name = active?.name || t('No projects');
  const activeTenantLabel =
    currentTenantName ||
    tenants.find((ten) => (ten.tenant_id || ten.id) === currentTenantId)?.tenant_name ||
    currentTenantId ||
    t('Tenant');
  const topSubtitle = multitenant ? activeTenantLabel : t('Project');
  const markChar = active ? projectInitial(active.name) : multitenant ? projectInitial(activeTenantLabel) : '–';

  // Build hierarchical tree: prefer live /api/auth/switcher-tree; fallback to tenants + current tenant's projects.
  const treeNodes = multitenant
    ? (Array.isArray(tenantTree) && tenantTree.length > 0
      ? tenantTree
      : tenants.map((ten) => {
        const id = ten.tenant_id || ten.id;
        return {
          id,
          name: ten.tenant_name || ten.name || id,
          status: ten.tenant_status || ten.status || 'active',
          projects: id === currentTenantId ? projects : [],
        };
      }))
    : [];

  const isTenantExpanded = (tenId) => {
    if (Object.hasOwn(collapsedTenants, tenId)) return !collapsedTenants[tenId];
    return treeNodes.length <= 6 || tenId === currentTenantId;
  };

  const toggleTenant = (tenId) => {
    setCollapsedTenants((prev) => ({ ...prev, [tenId]: isTenantExpanded(tenId) }));
  };

  return (
    <div className="project-switcher" ref={root}>
      <button
        type="button"
        className="project-switcher-trigger"
        aria-haspopup="menu"
        aria-expanded={open}
        title={multitenant ? `${activeTenantLabel} · ${name}` : t('Project: {name}', { name })}
        aria-label={t('Project: {name}. Change the project', { name })}
        onClick={(e) => {
          // The list is fixed to the window, so the scrolling menu does not cut it off. Below the button in the
          // open menu, and beside the narrow one when the menu is collapsed.
          const box = e.currentTarget.getBoundingClientRect();
          const narrow = box.width < 80;
          setPlace(narrow ? { left: box.right + 8, top: box.top } : { left: box.left, top: box.bottom + 4, width: Math.max(box.width, 286) });
          setOpen((v) => !v);
        }}
      >
        <span className="project-switcher-mark" aria-hidden="true">
          {markChar}
          {projects.some((p) => p.id !== current && waiting[p.id]) && <i className="project-switcher-alert" />}
        </span>
        <span className="project-switcher-text">
          <small className="project-switcher-tenant-sub">
            {multitenant && <Building2 size={10} aria-hidden="true" />}
            <span>{topSubtitle}</span>
          </small>
          <b>{name}</b>
        </span>
        <ChevronsUpDown size={15} aria-hidden="true" className="project-switcher-chevron" />
      </button>

      {open && (
        <div className="project-switcher-list switcher-tree-popover" role="menu" ref={list} aria-label={t('Projects')} style={place || undefined}>
          {multitenant ? (
            <>
              <div className="switcher-section-head">
                <small className="project-switcher-group">{t('Tenants & projects')}</small>
                {onManageTenants && (
                  <button
                    type="button"
                    className="switcher-head-link"
                    onClick={choose(onManageTenants)}
                  >
                    {isSuperAdmin ? t('Manage') : t('Open')}
                  </button>
                )}
              </div>
              <div className="switcher-tree-scroll">
                {treeNodes.map((ten) => {
                  const isCurrentTenant = ten.id === currentTenantId;
                  const expanded = isTenantExpanded(ten.id);
                  const tenProjects = ten.projects || [];
                  const suspended = ten.status && ten.status !== 'active';
                  return (
                    <div key={ten.id} className={'switcher-tree-node' + (isCurrentTenant ? ' current-tenant' : '')}>
                      <div className="switcher-tree-tenant-row">
                        <button
                          type="button"
                          className="switcher-tree-toggle"
                          aria-expanded={expanded}
                          aria-label={t('Toggle tenant details')}
                          onClick={() => toggleTenant(ten.id)}
                        >
                          {expanded ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                        </button>
                        <button
                          type="button"
                          role="menuitemradio"
                          aria-checked={isCurrentTenant && !active}
                          className={'switcher-tree-tenant-btn' + (isCurrentTenant ? ' current' : '')}
                          disabled={suspended}
                          title={ten.name}
                          onClick={choose(() => {
                            if (!isCurrentTenant) onSwitchTenant?.(ten.id);
                          })}
                        >
                          <span className="switcher-tenant-mark" aria-hidden="true">
                            <Building2 size={12} />
                          </span>
                          <span className="project-switcher-name">{ten.name}</span>
                          <span className="switcher-tree-count">{tenProjects.length}</span>
                        </button>
                      </div>

                      {expanded && (
                        <div className="switcher-tree-children">
                          {tenProjects.length > 0 ? (
                            tenProjects.map((p) => {
                              const isCurrentProj = isCurrentTenant && p.id === current;
                              return (
                                <button
                                  type="button"
                                  role="menuitemradio"
                                  aria-checked={isCurrentProj}
                                  key={p.id}
                                  className={'switcher-tree-project' + (isCurrentProj ? ' current' : '')}
                                  disabled={suspended}
                                  title={`${ten.name} / ${p.name}`}
                                  onClick={choose(() => {
                                    if (isCurrentTenant) onSwitch(p.id);
                                    else onSelectTenantProject?.(ten.id, p.id);
                                  })}
                                >
                                  <span className="project-switcher-mark" aria-hidden="true">{projectInitial(p.name)}</span>
                                  <span className="project-switcher-name">{p.name}</span>
                                  {isCurrentTenant && waiting[p.id] > 0 && (
                                    <span className="project-switcher-count" title={t('Waiting for you: {count}', { count: waiting[p.id] })}>
                                      {waiting[p.id]}
                                    </span>
                                  )}
                                  {isCurrentProj && <Check size={14} aria-hidden="true" />}
                                </button>
                              );
                            })
                          ) : (
                            <div className="switcher-empty">{t('No projects')}</div>
                          )}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            </>
          ) : (
            <>
              <small className="project-switcher-group">{t('Projects')}</small>
              <div className="project-switcher-projects">
                {projects.length > 0 ? (
                  projects.map((p) => (
                    <button
                      type="button"
                      role="menuitemradio"
                      aria-checked={p.id === current}
                      key={p.id}
                      className={p.id === current ? 'current' : ''}
                      title={p.name}
                      onClick={choose(() => onSwitch(p.id))}
                    >
                      <span className="project-switcher-mark" aria-hidden="true">{projectInitial(p.name)}</span>
                      <span className="project-switcher-name">{p.name}</span>
                      {waiting[p.id] > 0 && (
                        <span className="project-switcher-count" title={t('Waiting for you: {count}', { count: waiting[p.id] })}>
                          {waiting[p.id]}
                        </span>
                      )}
                      {p.id === current && <Check size={15} aria-hidden="true" />}
                    </button>
                  ))
                ) : (
                  <div className="switcher-empty">{t('No projects')}</div>
                )}
              </div>
            </>
          )}

          <hr />
          <button type="button" role="menuitem" onClick={choose(onNew)}>
            <Plus size={15} aria-hidden="true" />
            {t('New project')}
          </button>
          {active && (
            <button type="button" role="menuitem" onClick={choose(onSettings)}>
              <Settings size={15} aria-hidden="true" />
              {t('Project settings')}
            </button>
          )}
          {multitenant && onManageTenants && (
            <button type="button" role="menuitem" onClick={choose(onManageTenants)}>
              {isSuperAdmin ? <Plus size={15} aria-hidden="true" /> : <Settings2 size={15} aria-hidden="true" />}
              {isSuperAdmin ? t('Manage & add tenants') : t('Open tenants panel')}
            </button>
          )}
        </div>
      )}
    </div>
  );
}
