import React, { useEffect, useState } from 'react';
import {
  ArrowRightLeft,
  Building2,
  Check,
  ChevronDown,
  ChevronRight,
  Copy,
  FolderGit2,
  MailPlus,
  Pencil,
  Plus,
  RefreshCw,
  ShieldCheck,
  Users,
} from 'lucide-react';
import { api } from '../request.mjs';
import { t } from '../i18n.mjs';
import './auth.css';

export const TenantsIcon = Building2;

function slugSuggestion(name) {
  return String(name || '')
    .normalize('NFKD')
    .replace(/[\u0300-\u036f]/g, '')
    .replace(/ł/g, 'l')
    .replace(/Ł/g, 'L')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
    .slice(0, 48);
}

function fmtDate(iso) {
  if (!iso) return '—';
  try {
    return new Date(iso).toLocaleDateString();
  } catch {
    return iso;
  }
}

function CopyField({ label, value }) {
  const [copied, setCopied] = useState(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      setCopied(false);
    }
  }
  return (
    <label className="field">
      {label}
      <div className="access-copy-row">
        <input readOnly value={value} onFocus={(e) => e.target.select()} />
        <button type="button" className="btn iconbtn" onClick={copy} aria-label={t('Copy: {label}', { label })}>
          {copied ? <Check size={15} /> : <Copy size={15} />}
        </button>
      </div>
    </label>
  );
}

// Dedicated Tenants (Companies) management panel for Super Admins and multi-tenant users.
export default function TenantsPage({
  authMe,
  authConfig,
  onSwitchTenant,
  onRefreshAuth,
  onOpenAccess,
}) {
  const principal = authMe?.principal;
  const isSuperAdmin = Boolean(principal?.is_super_admin);
  const authEnabled = Boolean(authConfig?.enabled);
  const multitenant = Boolean(authConfig?.multitenant);

  const [tenants, setTenants] = useState([]);
  const [allProjects, setAllProjects] = useState([]);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [notice, setNotice] = useState('');

  // Create form
  const [createOpen, setCreateOpen] = useState(true);
  const [slugTouched, setSlugTouched] = useState(false);
  const [createForm, setCreateForm] = useState({ name: '', slug: '', domain: '' });

  // Edit / invite / details per tenant
  const [editingId, setEditingId] = useState('');
  const [editForm, setEditForm] = useState({ name: '', domain: '' });
  const [invitingId, setInvitingId] = useState('');
  const [inviteForm, setInviteForm] = useState({ email: '', role: 'admin' });
  const [revealedInvite, setRevealedInvite] = useState(null);
  const [expandedId, setExpandedId] = useState('');
  const [tenantUsers, setTenantUsers] = useState({});

  async function load() {
    setError('');
    try {
      const [tenRes, projRes] = await Promise.all([
        api('/api/auth/tenants'),
        isSuperAdmin ? api('/api/auth/tenants/projects') : Promise.resolve({ projects: [] }),
      ]);
      setTenants(tenRes.tenants || []);
      setAllProjects(projRes.projects || []);
    } catch (e) {
      setError(e.message || String(e));
    }
  }

  useEffect(() => {
    void load();
  }, [principal?.tenant_id, isSuperAdmin]);

  async function runAction(fn, okMsg = '') {
    setBusy(true);
    setError('');
    setNotice('');
    try {
      await fn();
      if (okMsg) setNotice(okMsg);
    } catch (e) {
      setError(e.message || String(e));
    } finally {
      setBusy(false);
    }
  }

  async function toggleDetails(tenantId) {
    if (expandedId === tenantId) {
      setExpandedId('');
      return;
    }
    setExpandedId(tenantId);
    if (isSuperAdmin || principal?.can_admin) {
      try {
        const res = await api('/api/auth/users?tenant_id=' + encodeURIComponent(tenantId));
        setTenantUsers((prev) => ({ ...prev, [tenantId]: res.users || [] }));
      } catch {
        // ignore if user cannot view members
      }
    }
  }

  const activeCount = tenants.filter((ten) => ten.status === 'active').length;
  const suspendedCount = tenants.filter((ten) => ten.status !== 'active').length;

  return (
    <section className="access-page">
      <div className="access-head">
        <div>
          <h2><Building2 size={20} /> {t('Tenants')}</h2>
          <p>
            {multitenant
              ? t('Create and manage isolated company tenants, switch active context, invite tenant administrators and assign projects.')
              : t('Multi-tenant isolation is currently off (standard mode). Start the server with TENETMAP_MULTITENANT=true or --multitenant to isolate companies.')}
          </p>
        </div>
        <div className="access-actions">
          <span className={'access-badge ' + (multitenant ? 'ok' : '')}>
            {multitenant ? t('Multi-tenant mode') : t('Standard mode')}
          </span>
          <button type="button" className="btn small" onClick={() => void load()} disabled={busy}>
            <RefreshCw size={13} /> {t('Refresh')}
          </button>
          {onOpenAccess && (
            <button type="button" className="btn small" onClick={onOpenAccess}>
              <ShieldCheck size={13} /> {t('Access & audit')}
            </button>
          )}
          {isSuperAdmin && (
            <button type="button" className="btn small primary" onClick={() => setCreateOpen((v) => !v)}>
              <Plus size={14} /> {t('New tenant')}
            </button>
          )}
        </div>
      </div>

      {/* Summary metrics */}
      <div className="tenants-stats">
        <div className="tenant-stat-card">
          <span className="access-meta">{t('Total tenants')}</span>
          <strong>{tenants.length}</strong>
        </div>
        <div className="tenant-stat-card">
          <span className="access-meta">{t('Active')}</span>
          <strong>{activeCount}</strong>
        </div>
        <div className="tenant-stat-card">
          <span className="access-meta">{t('Suspended')}</span>
          <strong>{suspendedCount}</strong>
        </div>
        <div className="tenant-stat-card">
          <span className="access-meta">{t('Current tenant')}</span>
          <strong>{principal?.tenant_name || principal?.tenant_id || '—'}</strong>
        </div>
      </div>

      {error && <div className="alert" role="alert">{error}</div>}
      {notice && <div className="toast" role="status"><Check size={15} /> {notice}</div>}

      {revealedInvite && (
        <div className="access-secret-box">
          <strong>{t('Invitation created for {email}', { email: revealedInvite.invitation?.email })}</strong>
          <CopyField label={t('Invitation link')} value={revealedInvite.invite_url} />
          <CopyField label={t('Invitation token')} value={revealedInvite.token} />
          <div>
            <button type="button" className="btn small" onClick={() => setRevealedInvite(null)}>{t('Dismiss')}</button>
          </div>
        </div>
      )}

      {/* Create Tenant Form (Super Admin) */}
      {isSuperAdmin && createOpen && (
        <div className="access-card">
          <h3><Plus size={16} /> {t('Add new tenant')}</h3>
          <form
            className="access-grid-form"
            onSubmit={(e) => {
              e.preventDefault();
              runAction(async () => {
                await api('/api/auth/tenants', {
                  name: createForm.name.trim(),
                  slug: createForm.slug.trim(),
                  domain: createForm.domain.trim(),
                });
                setCreateForm({ name: '', slug: '', domain: '' });
                setSlugTouched(false);
                await load();
                onRefreshAuth?.();
              }, t('Tenant created.'));
            }}
          >
            <label className="field">
              {t('Company / tenant name')}
              <input
                required
                value={createForm.name}
                onChange={(e) => {
                  const nextName = e.target.value;
                  setCreateForm((prev) => ({
                    ...prev,
                    name: nextName,
                    slug: slugTouched ? prev.slug : slugSuggestion(nextName),
                  }));
                }}
                placeholder="Acme Corp"
              />
            </label>
            <label className="field">
              {t('Slug')}
              <input
                value={createForm.slug}
                onChange={(e) => {
                  setSlugTouched(true);
                  setCreateForm((prev) => ({ ...prev, slug: e.target.value }));
                }}
                placeholder="acme-corp"
              />
            </label>
            <label className="field">
              {t('Email domain (optional)')}
              <input
                value={createForm.domain}
                onChange={(e) => setCreateForm((prev) => ({ ...prev, domain: e.target.value }))}
                placeholder="acme.com"
              />
            </label>
            <button className="btn primary" disabled={busy || !createForm.name.trim()}>
              <Plus size={15} /> {t('Create tenant')}
            </button>
          </form>
        </div>
      )}

      {/* Tenant Cards */}
      <div className="tenants-list">
        {tenants.map((ten) => {
          const isCurrent = principal?.tenant_id === ten.id;
          const isExpanded = expandedId === ten.id;
          const isEditing = editingId === ten.id;
          const isInviting = invitingId === ten.id;
          const projectsInTenant = allProjects.filter((p) => p.tenant_id === ten.id);
          const usersInTenant = tenantUsers[ten.id] || [];

          return (
            <article key={ten.id} className={'access-card tenant-card' + (isCurrent ? ' current' : '')}>
              <div className="tenant-card-head">
                <div className="tenant-card-title">
                  <button
                    type="button"
                    className="btn iconbtn"
                    aria-expanded={isExpanded}
                    aria-label={t('Toggle tenant details')}
                    onClick={() => void toggleDetails(ten.id)}
                  >
                    {isExpanded ? <ChevronDown size={16} /> : <ChevronRight size={16} />}
                  </button>
                  <div>
                    <div className="tenant-name-row">
                      <strong>{ten.name}</strong>
                      <span className="access-mono access-meta">{ten.slug}</span>
                      {isCurrent && <span className="access-badge accent">{t('Current')}</span>}
                      <span className={'access-badge ' + (ten.status === 'active' ? 'ok' : 'danger')}>
                        {ten.status === 'active' ? t('Active') : t('Suspended')}
                      </span>
                    </div>
                    <div className="access-meta tenant-sub-row">
                      <span><FolderGit2 size={12} /> {t('Projects')}: {ten.project_count ?? 0}</span>
                      <span><Users size={12} /> {t('Users')}: {ten.member_count ?? 0}</span>
                      {ten.domain && <span>{t('Domain')}: {ten.domain}</span>}
                      <span>{t('Created')}: {fmtDate(ten.created_at)}</span>
                    </div>
                  </div>
                </div>

                <div className="access-actions">
                  {!isCurrent && authEnabled && ten.status === 'active' && (
                    <button
                      type="button"
                      className="btn small primary"
                      disabled={busy}
                      onClick={() => onSwitchTenant?.(ten.id)}
                    >
                      <ArrowRightLeft size={13} /> {t('Switch')}
                    </button>
                  )}
                  {isSuperAdmin && (
                    <>
                      <button
                        type="button"
                        className="btn small"
                        disabled={busy}
                        onClick={() => {
                          setInvitingId(isInviting ? '' : ten.id);
                          setInviteForm({ email: '', role: 'admin' });
                        }}
                      >
                        <MailPlus size={13} /> {t('Invite')}
                      </button>
                      <button
                        type="button"
                        className="btn small"
                        disabled={busy}
                        onClick={() => {
                          setEditingId(isEditing ? '' : ten.id);
                          setEditForm({ name: ten.name, domain: ten.domain || '' });
                        }}
                      >
                        <Pencil size={13} /> {t('Edit')}
                      </button>
                      {ten.id !== 'default' && (
                        <button
                          type="button"
                          className={'btn small ' + (ten.status === 'active' ? 'danger' : '')}
                          disabled={busy}
                          onClick={() => runAction(async () => {
                            await api(`/api/auth/tenants/${encodeURIComponent(ten.id)}`, {
                              status: ten.status === 'active' ? 'suspended' : 'active',
                            });
                            await load();
                            onRefreshAuth?.();
                          }, t('Tenant updated.'))}
                        >
                          {ten.status === 'active' ? t('Suspend') : t('Activate')}
                        </button>
                      )}
                    </>
                  )}
                </div>
              </div>

              {/* Inline Edit Tenant */}
              {isEditing && isSuperAdmin && (
                <form
                  className="access-grid-form tenant-inline-form"
                  onSubmit={(e) => {
                    e.preventDefault();
                    runAction(async () => {
                      await api(`/api/auth/tenants/${encodeURIComponent(ten.id)}`, {
                        name: editForm.name.trim(),
                        domain: editForm.domain.trim(),
                      });
                      setEditingId('');
                      await load();
                      onRefreshAuth?.();
                    }, t('Tenant updated.'));
                  }}
                >
                  <label className="field">
                    {t('Company / tenant name')}
                    <input required value={editForm.name} onChange={(e) => setEditForm({ ...editForm, name: e.target.value })} />
                  </label>
                  <label className="field">
                    {t('Email domain (optional)')}
                    <input value={editForm.domain} onChange={(e) => setEditForm({ ...editForm, domain: e.target.value })} placeholder="acme.com" />
                  </label>
                  <div className="access-actions">
                    <button className="btn small primary" disabled={busy}>{t('Save')}</button>
                    <button type="button" className="btn small" onClick={() => setEditingId('')}>{t('Cancel')}</button>
                  </div>
                </form>
              )}

              {/* Inline Invite User to this Tenant */}
              {isInviting && isSuperAdmin && (
                <form
                  className="access-grid-form tenant-inline-form"
                  onSubmit={(e) => {
                    e.preventDefault();
                    runAction(async () => {
                      const res = await api('/api/auth/invitations', {
                        tenant_id: ten.id,
                        email: inviteForm.email.trim(),
                        role: inviteForm.role,
                      });
                      setRevealedInvite(res);
                      setInvitingId('');
                      setInviteForm({ email: '', role: 'admin' });
                    }, t('Invitation created.'));
                  }}
                >
                  <label className="field">
                    {t('Email')}
                    <input
                      type="email"
                      required
                      value={inviteForm.email}
                      onChange={(e) => setInviteForm({ ...inviteForm, email: e.target.value })}
                      placeholder="admin@company.com"
                    />
                  </label>
                  <label className="field">
                    {t('Role')}
                    <select value={inviteForm.role} onChange={(e) => setInviteForm({ ...inviteForm, role: e.target.value })}>
                      <option value="admin">{t('Admin')}</option>
                      <option value="write">{t('Write')}</option>
                      <option value="read">{t('Read')}</option>
                    </select>
                  </label>
                  <div className="access-actions">
                    <button className="btn small primary" disabled={busy}>{t('Create invitation')}</button>
                    <button type="button" className="btn small" onClick={() => setInvitingId('')}>{t('Cancel')}</button>
                  </div>
                </form>
              )}

              {/* Expanded Details: Projects & Members */}
              {isExpanded && (
                <div className="tenant-details">
                  <div>
                    <h4>{t('Projects')} ({projectsInTenant.length})</h4>
                    {projectsInTenant.length > 0 ? (
                      <ul className="tenant-mini-list">
                        {projectsInTenant.map((p) => (
                          <li key={p.id}>
                            <span>{p.name}</span>
                            <code className="access-meta">{p.id}</code>
                          </li>
                        ))}
                      </ul>
                    ) : (
                      <p className="access-meta">{t('No projects in this tenant yet.')}</p>
                    )}
                  </div>
                  <div>
                    <h4>{t('Users')} ({usersInTenant.length})</h4>
                    {usersInTenant.length > 0 ? (
                      <ul className="tenant-mini-list">
                        {usersInTenant.map((u) => (
                          <li key={u.id}>
                            <span>{u.name} <span className="access-meta">({u.email})</span></span>
                            <span className="access-badge">{u.global_role === 'super_admin' ? t('Super admin') : u.tenant_role}</span>
                          </li>
                        ))}
                      </ul>
                    ) : (
                      <p className="access-meta">{t('No users in this tenant yet.')}</p>
                    )}
                  </div>
                </div>
              )}
            </article>
          );
        })}
      </div>

      {/* Global Project-to-Tenant Assignment Table (Super Admin) */}
      {isSuperAdmin && allProjects.length > 0 && tenants.length > 0 && (
        <div className="access-card">
          <h3><FolderGit2 size={16} /> {t('Project assignment across tenants')}</h3>
          <div className="access-table-wrap">
            <table className="access-table">
              <thead>
                <tr>
                  <th>{t('Project')}</th>
                  <th>ID</th>
                  <th>{t('Tenant')}</th>
                </tr>
              </thead>
              <tbody>
                {allProjects.map((p) => (
                  <tr key={p.id}>
                    <td><strong>{p.name}</strong></td>
                    <td className="access-mono">{p.id}</td>
                    <td>
                      <select
                        aria-label={t('Tenant')}
                        value={p.tenant_id || 'default'}
                        disabled={busy}
                        onChange={(e) => runAction(async () => {
                          await api('/api/auth/tenants/assign-project', {
                            project_id: p.id,
                            tenant_id: e.target.value,
                          });
                          await load();
                        }, t('Project tenant updated.'))}
                      >
                        {tenants.map((ten) => (
                          <option key={ten.id} value={ten.id}>{ten.name} ({ten.slug})</option>
                        ))}
                      </select>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </section>
  );
}
