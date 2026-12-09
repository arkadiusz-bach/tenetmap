import React, { useEffect, useRef, useState } from 'react';
import { Building2, Check, ChevronRight, LogOut, Settings, ShieldCheck, UserRound } from 'lucide-react';
import { t } from './i18n.mjs';

// The person at the bottom of the menu. A click opens their own menu: personal settings (language, theme),
// workspace switcher (in multi-tenant mode), access & audit, agent connections, and sign out when auth is enabled.
export default function UserMenu({
  name,
  initials,
  role,
  authEnabled = false,
  multitenant = false,
  tenants = [],
  currentTenantId = '',
  onSettings,
  onProfile,
  onAccess,
  onSwitchTenant,
  onLogout,
}) {
  const [open, setOpen] = useState(false);
  const [place, setPlace] = useState(null);
  const root = useRef(null);
  const list = useRef(null);
  useEffect(() => {
    if (!open) return undefined;
    const outside = (e) => { if (!root.current?.contains(e.target)) setOpen(false); };
    const escape = (e) => {
      if (e.key !== 'Escape') return;
      // Handled: the menu at the side around this one on a phone stays open (src/shell/useEscape.js).
      e.preventDefault();
      setOpen(false);
      root.current?.querySelector('.identity')?.focus();
    };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', escape);
    requestAnimationFrame(() => list.current?.querySelector('[role="menuitem"]')?.focus());
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('keydown', escape);
    };
  }, [open]);
  const choose = (action) => () => {
    setOpen(false);
    action?.();
  };
  return (
    <div className="user-menu" ref={root}>
      <button
        type="button"
        className="identity"
        aria-haspopup="menu"
        aria-expanded={open}
        aria-label={t('You: {name}', { name })}
        title={t('Your settings, name and agent connections')}
        onClick={(e) => {
          // Fixed to the window above the button, or beside it when the menu is collapsed, so the scrolling
          // menu does not cut the list off.
          const box = e.currentTarget.getBoundingClientRect();
          const bottom = window.innerHeight - box.top + 6;
          setPlace(box.width < 80 ? { left: box.right + 8, bottom: window.innerHeight - box.bottom } : { left: box.left, bottom, width: Math.max(box.width, 230) });
          setOpen((v) => !v);
        }}
      >
        <span className="avatar">{initials}</span>
        <span>
          {name}
          <small>{role}</small>
        </span>
        <ChevronRight size={14} />
      </button>
      {open && (
        <div className="project-switcher-list user-menu-list" role="menu" ref={list} aria-label={name} style={place || undefined}>
          <button type="button" role="menuitem" onClick={choose(onSettings)}>
            <Settings size={15} aria-hidden="true" />
            {t('Your settings')}
          </button>
          <button type="button" role="menuitem" onClick={choose(onProfile)}>
            <UserRound size={15} aria-hidden="true" />
            {t('Your name and agent connections')}
          </button>
          {onAccess && (
            <button type="button" role="menuitem" onClick={choose(onAccess)}>
              <ShieldCheck size={15} aria-hidden="true" />
              {t('Access & audit')}
            </button>
          )}
          {multitenant && tenants.length > 1 && onSwitchTenant && (
            <>
              <div className="user-menu-sep" />
              <div className="user-menu-heading">{t('Workspaces')}</div>
              {tenants.map((ten) => (
                <button
                  key={ten.tenant_id}
                  type="button"
                  role="menuitem"
                  onClick={choose(() => ten.tenant_id !== currentTenantId && onSwitchTenant(ten.tenant_id))}
                >
                  {ten.tenant_id === currentTenantId ? <Check size={15} aria-hidden="true" /> : <Building2 size={15} aria-hidden="true" />}
                  {ten.tenant_name || ten.tenant_id}
                </button>
              ))}
            </>
          )}
          {authEnabled && onLogout && (
            <>
              <div className="user-menu-sep" />
              <button type="button" role="menuitem" onClick={choose(onLogout)}>
                <LogOut size={15} aria-hidden="true" />
                {t('Sign out')}
              </button>
            </>
          )}
        </div>
      )}
    </div>
  );
}
