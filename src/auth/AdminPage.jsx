import React, { useEffect, useState } from 'react';
import {
  Ban,
  Bot,
  Building2,
  Check,
  Copy,
  Download,
  FileSearch,
  KeyRound,
  Lock,
  MailPlus,
  RefreshCw,
  RotateCcw,
  ShieldCheck,
  Unlock,
  Users,
} from 'lucide-react';
import { api } from '../request.mjs';
import { t } from '../i18n.mjs';
import './auth.css';

export const AccessIcon = ShieldCheck;

function CopyLine({ label, value }) {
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

function roleLabel(role) {
  switch (role) {
    case 'super_admin': return t('Super admin');
    case 'admin': return t('Admin');
    case 'write': return t('Write');
    case 'read': return t('Read');
    default: return role || '—';
  }
}

function fmtTime(iso) {
  if (!iso) return '—';
  try {
    return new Date(iso).toLocaleString();
  } catch {
    return iso;
  }
}

export default function AdminPage({ section = '', embedded = false, authMe, authConfig, projects = [], onSwitchTenant, onRefreshAuth }) {
  const principal = authMe?.principal;
  const isSuperAdmin = Boolean(principal?.is_super_admin);
  const isAdmin = Boolean(principal?.can_admin);
  const canWrite = Boolean(principal?.can_write);
  const authEnabled = Boolean(authConfig?.enabled);
  const multitenant = Boolean(authConfig?.multitenant);

  const [tab, setTab] = useState(() => section || (isAdmin ? 'users' : canWrite ? 'keys' : 'audit'));
  useEffect(() => {
    if (section) setTab(section);
  }, [section]);
  const [notice, setNotice] = useState('');
  const [error, setError] = useState('');
  const [busy, setBusy] = useState(false);

  // Data state
  const [users, setUsers] = useState([]);
  const [invitations, setInvitations] = useState([]);
  const [apiKeys, setApiKeys] = useState([]);
  const [registrations, setRegistrations] = useState([]);
  const [tenants, setTenants] = useState([]);
  const [auditEvents, setAuditEvents] = useState([]);
  const [auditTotal, setAuditTotal] = useState(0);
  const [sessions, setSessions] = useState([]);

  // Revealed secrets (shown once)
  const [revealedKey, setRevealedKey] = useState(null);
  const [revealedReg, setRevealedReg] = useState(null);
  const [revealedInvite, setRevealedInvite] = useState(null);

  // Forms
  const [newUser, setNewUser] = useState({ email: '', name: '', password: '', role: 'write' });
  const [inviteForm, setInviteForm] = useState({ email: '', role: 'write', project_id: '' });
  const [keyForm, setKeyForm] = useState({ name: '', agent_type: 'claude', project_id: '', role: 'write', environment: '', expires_days: '' });
  const [regForm, setRegForm] = useState({ name: '', project_id: '', role: 'write', auto_approve: true, max_uses: 1, expires_hours: 24 });
  const [tenantForm, setTenantForm] = useState({ name: '', slug: '', domain: '' });
  const [assignForm, setAssignForm] = useState({ project_id: projects[0]?.id || '', tenant_id: principal?.tenant_id || 'default' });
  const [pwForm, setPwForm] = useState({ current_password: '', new_password: '' });
  const [auditFilters, setAuditFilters] = useState({ q: '', action: '', provider: '', status: '' });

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

  async function loadTab(currentTab = tab) {
    try {
      if (currentTab === 'users' && isAdmin) {
        const res = await api('/api/auth/users' + (isSuperAdmin ? '?all=1' : ''));
        setUsers(res.users || []);
      } else if (currentTab === 'invites' && isAdmin) {
        const res = await api('/api/auth/invitations');
        setInvitations(res.invitations || []);
      } else if (currentTab === 'keys') {
        const [kRes, rRes] = await Promise.all([
          api('/api/auth/api-keys'),
          isAdmin ? api('/api/auth/agent-registrations') : Promise.resolve({ registrations: [] }),
        ]);
        setApiKeys(kRes.api_keys || []);
        setRegistrations(rRes.registrations || []);
      } else if (currentTab === 'tenants') {
        const res = await api('/api/auth/tenants');
        setTenants(res.tenants || []);
      } else if (currentTab === 'audit') {
        const params = new URLSearchParams();
        if (auditFilters.q.trim()) params.set('q', auditFilters.q.trim());
        if (auditFilters.action) params.set('action', auditFilters.action);
        if (auditFilters.provider) params.set('provider', auditFilters.provider);
        if (auditFilters.status) params.set('status', auditFilters.status);
        params.set('limit', '200');
        const endpoint = isAdmin ? '/api/auth/audit' : '/api/auth/audit/me';
        const res = await api(`${endpoint}?${params}`);
        setAuditEvents(res.events || []);
        setAuditTotal(res.total || 0);
      } else if (currentTab === 'security') {
        const res = await api('/api/auth/sessions');
        setSessions(res.sessions || []);
      }
    } catch (e) {
      setError(e.message || String(e));
    }
  }

  useEffect(() => {
    void loadTab(tab);
  }, [tab, principal?.tenant_id]);

  const auditExportQuery = () => {
    const p = new URLSearchParams();
    if (auditFilters.q.trim()) p.set('q', auditFilters.q.trim());
    if (auditFilters.action) p.set('action', auditFilters.action);
    if (auditFilters.provider) p.set('provider', auditFilters.provider);
    if (auditFilters.status) p.set('status', auditFilters.status);
    return p.toString();
  };

  return (
    <section className="access-page">
      <div className="access-head">
        <div>
          <h2><ShieldCheck size={20} /> {t('Access & audit')}</h2>
          <p>
            {authEnabled
              ? t('Manage authentication, roles, invitations, agent API keys, workspaces and login audit logs.')
              : t('Authentication is currently set to none (local mode). You can still issue agent API keys and inspect workspace access here.')}
          </p>
        </div>
        <div className="access-actions">
          <span className="access-badge accent">
            {t('Mode')}: {(authConfig?.modes || ['none']).join(', ')}
          </span>
          {multitenant && (
            <span className="access-badge">
              <Building2 size={12} /> {principal?.tenant_name || principal?.tenant_id}
            </span>
          )}
          <span className="access-badge">
            {roleLabel(principal?.global_role || principal?.tenant_role)}
          </span>
        </div>
      </div>

      {error && <div className="alert" role="alert">{error}</div>}
      {notice && <div className="toast" role="status"><Check size={15} /> {notice}</div>}

      {!embedded && (
      <div className="auth-tabs" role="tablist">
        {isAdmin && (
          <button type="button" role="tab" aria-selected={tab === 'users'} className={'auth-tab' + (tab === 'users' ? ' active' : '')} onClick={() => setTab('users')}>
            <Users size={14} /> {t('Users & roles')}
          </button>
        )}
        {isAdmin && (
          <button type="button" role="tab" aria-selected={tab === 'invites'} className={'auth-tab' + (tab === 'invites' ? ' active' : '')} onClick={() => setTab('invites')}>
            <MailPlus size={14} /> {t('Invitations')}
          </button>
        )}
        {canWrite && (
          <button type="button" role="tab" aria-selected={tab === 'keys'} className={'auth-tab' + (tab === 'keys' ? ' active' : '')} onClick={() => setTab('keys')}>
            <Bot size={14} /> {t('Agent API keys')}
          </button>
        )}
        {(isSuperAdmin || multitenant) && (
          <button type="button" role="tab" aria-selected={tab === 'tenants'} className={'auth-tab' + (tab === 'tenants' ? ' active' : '')} onClick={() => setTab('tenants')}>
            <Building2 size={14} /> {t('Workspaces')}
          </button>
        )}
        <button type="button" role="tab" aria-selected={tab === 'audit'} className={'auth-tab' + (tab === 'audit' ? ' active' : '')} onClick={() => setTab('audit')}>
          <FileSearch size={14} /> {t('Audit log')}
        </button>
        <button type="button" role="tab" aria-selected={tab === 'security'} className={'auth-tab' + (tab === 'security' ? ' active' : '')} onClick={() => setTab('security')}>
          <Lock size={14} /> {t('Sessions & security')}
        </button>
      </div>
      )}

      {/* --- USERS & ROLES --- */}
      {tab === 'users' && isAdmin && (
        <>
          <div className="access-card">
            <h3><Users size={16} /> {t('Create user')}</h3>
            <form
              className="access-grid-form"
              onSubmit={(e) => {
                e.preventDefault();
                runAction(async () => {
                  await api('/api/auth/users', newUser);
                  setNewUser({ email: '', name: '', password: '', role: 'write' });
                  await loadTab('users');
                }, t('User created.'));
              }}
            >
              <label className="field">
                {t('Email')}
                <input type="email" required value={newUser.email} onChange={(e) => setNewUser({ ...newUser, email: e.target.value })} placeholder="user@company.com" />
              </label>
              <label className="field">
                {t('Name')}
                <input required value={newUser.name} onChange={(e) => setNewUser({ ...newUser, name: e.target.value })} placeholder="Jan Kowalski" />
              </label>
              <label className="field">
                {t('Password')}
                <input type="password" required minLength={8} value={newUser.password} onChange={(e) => setNewUser({ ...newUser, password: e.target.value })} />
              </label>
              <label className="field">
                {t('Role')}
                <select value={newUser.role} onChange={(e) => setNewUser({ ...newUser, role: e.target.value })}>
                  <option value="read">{t('Read')}</option>
                  <option value="write">{t('Write')}</option>
                  <option value="admin">{t('Admin')}</option>
                  {isSuperAdmin && <option value="super_admin">{t('Super admin')}</option>}
                </select>
              </label>
              <button className="btn primary" disabled={busy}>{t('Add user')}</button>
            </form>
          </div>

          <div className="access-card">
            <h3>{t('Users')} ({users.length})</h3>
            <div className="access-table-wrap">
              <table className="access-table">
                <thead>
                  <tr>
                    <th>{t('Name')}</th>
                    <th>{t('Provider')}</th>
                    <th>{t('Role')}</th>
                    <th>{t('Status')}</th>
                    <th>{t('Last sign-in')}</th>
                    <th>{t('Actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {users.map((u) => {
                    const effectiveRole = u.global_role === 'super_admin' ? 'super_admin' : (u.tenant_role || 'read');
                    const isBlocked = u.status === 'blocked' || u.tenant_status === 'blocked';
                    return (
                      <tr key={u.id}>
                        <td>
                          <div><strong>{u.name}</strong></div>
                          <div className="access-meta">{u.email}</div>
                        </td>
                        <td><span className="access-badge">{u.provider}</span></td>
                        <td>
                          <select
                            aria-label={t('Role')}
                            value={effectiveRole}
                            disabled={busy || (effectiveRole === 'super_admin' && !isSuperAdmin)}
                            onChange={(e) => runAction(async () => {
                              await api(`/api/auth/users/${encodeURIComponent(u.id)}/role`, { role: e.target.value });
                              await loadTab('users');
                            }, t('Role updated.'))}
                          >
                            <option value="read">{t('Read')}</option>
                            <option value="write">{t('Write')}</option>
                            <option value="admin">{t('Admin')}</option>
                            {isSuperAdmin && <option value="super_admin">{t('Super admin')}</option>}
                          </select>
                        </td>
                        <td>
                          <span className={'access-badge ' + (isBlocked ? 'danger' : 'ok')}>
                            {isBlocked ? t('Blocked') : t('Active')}
                          </span>
                          {u.block_reason && <div className="access-meta">{u.block_reason}</div>}
                        </td>
                        <td>
                          <div>{fmtTime(u.last_login_at)}</div>
                          {u.last_login_ip && <div className="access-meta">{u.last_login_provider} · {u.last_login_ip}</div>}
                        </td>
                        <td>
                          <div className="access-actions">
                            {u.id !== principal?.user_id && (
                              isBlocked ? (
                                <button
                                  type="button"
                                  className="btn small"
                                  disabled={busy}
                                  onClick={() => runAction(async () => {
                                    await api(`/api/auth/users/${encodeURIComponent(u.id)}/unblock`, { global: isSuperAdmin });
                                    await loadTab('users');
                                  }, t('User unblocked.'))}
                                >
                                  <Unlock size={13} /> {t('Unblock')}
                                </button>
                              ) : (
                                <button
                                  type="button"
                                  className="btn small danger"
                                  disabled={busy || (effectiveRole === 'super_admin' && !isSuperAdmin)}
                                  onClick={() => runAction(async () => {
                                    await api(`/api/auth/users/${encodeURIComponent(u.id)}/block`, { global: isSuperAdmin, reason: 'Blocked by admin' });
                                    await loadTab('users');
                                  }, t('User blocked.'))}
                                >
                                  <Ban size={13} /> {t('Block')}
                                </button>
                              )
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                  {users.length === 0 && (
                    <tr><td colSpan={6} className="access-meta">{t('No users yet.')}</td></tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}

      {/* --- INVITATIONS --- */}
      {tab === 'invites' && isAdmin && (
        <>
          {revealedInvite && (
            <div className="access-secret-box">
              <strong>{t('Invitation created for {email}', { email: revealedInvite.invitation?.email })}</strong>
              <CopyLine label={t('Invitation link')} value={revealedInvite.invite_url} />
              <CopyLine label={t('Invitation token')} value={revealedInvite.token} />
              <div>
                <button type="button" className="btn small" onClick={() => setRevealedInvite(null)}>{t('Dismiss')}</button>
              </div>
            </div>
          )}

          <div className="access-card">
            <h3><MailPlus size={16} /> {t('Invite to workspace or project')}</h3>
            <form
              className="access-grid-form"
              onSubmit={(e) => {
                e.preventDefault();
                runAction(async () => {
                  const res = await api('/api/auth/invitations', inviteForm);
                  setRevealedInvite(res);
                  setInviteForm({ email: '', role: 'write', project_id: '' });
                  await loadTab('invites');
                }, t('Invitation created.'));
              }}
            >
              <label className="field">
                {t('Email')}
                <input type="email" required value={inviteForm.email} onChange={(e) => setInviteForm({ ...inviteForm, email: e.target.value })} placeholder="colleague@company.com" />
              </label>
              <label className="field">
                {t('Project')}
                <select value={inviteForm.project_id} onChange={(e) => setInviteForm({ ...inviteForm, project_id: e.target.value })}>
                  <option value="">{t('All projects in workspace')}</option>
                  {projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
                </select>
              </label>
              <label className="field">
                {t('Role')}
                <select value={inviteForm.role} onChange={(e) => setInviteForm({ ...inviteForm, role: e.target.value })}>
                  <option value="read">{t('Read')}</option>
                  <option value="write">{t('Write')}</option>
                  <option value="admin">{t('Admin')}</option>
                </select>
              </label>
              <button className="btn primary" disabled={busy}>{t('Create invitation')}</button>
            </form>
          </div>

          <div className="access-card">
            <h3>{t('Invitations')} ({invitations.length})</h3>
            <div className="access-table-wrap">
              <table className="access-table">
                <thead>
                  <tr>
                    <th>{t('Email')}</th>
                    <th>{t('Scope')}</th>
                    <th>{t('Role')}</th>
                    <th>{t('Status')}</th>
                    <th>{t('Expires')}</th>
                    <th>{t('Actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {invitations.map((inv) => (
                    <tr key={inv.id}>
                      <td>{inv.email}</td>
                      <td>{inv.project_id || t('Entire workspace')}</td>
                      <td><span className="access-badge">{roleLabel(inv.role)}</span></td>
                      <td><span className="access-badge">{inv.status}</span></td>
                      <td className="access-meta">{fmtTime(inv.expires_at)}</td>
                      <td>
                        {inv.status === 'pending' && (
                          <button
                            type="button"
                            className="btn small danger"
                            disabled={busy}
                            onClick={() => runAction(async () => {
                              await api(`/api/auth/invitations/${encodeURIComponent(inv.id)}/revoke`, {});
                              await loadTab('invites');
                            }, t('Invitation revoked.'))}
                          >
                            {t('Revoke')}
                          </button>
                        )}
                      </td>
                    </tr>
                  ))}
                  {invitations.length === 0 && (
                    <tr><td colSpan={6} className="access-meta">{t('No invitations yet.')}</td></tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>
        </>
      )}

      {/* --- AGENT API KEYS & SELF-REGISTRATION --- */}
      {tab === 'keys' && canWrite && (
        <>
          {revealedKey && (
            <div className="access-secret-box">
              <strong><KeyRound size={15} /> {t('Agent API key created: {name}', { name: revealedKey.key?.name })}</strong>
              <p className="access-meta">{t('Copy this key now. Tenetmap stores only its SHA-256 hash.')}</p>
              <CopyLine label={t('API key')} value={revealedKey.api_key} />
              <CopyLine
                label={t('Authorization header')}
                value={`Authorization: Bearer ${revealedKey.api_key}`}
              />
              <CopyLine
                label={t('CLI command')}
                value={`tenetmap register --project ${revealedKey.key?.project_id || projects[0]?.id || 'PROJECT_ID'} --server ${location.origin} --api-key ${revealedKey.api_key} --yes`}
              />
              <div>
                <button type="button" className="btn small" onClick={() => setRevealedKey(null)}>{t('Done, key copied')}</button>
              </div>
            </div>
          )}

          {revealedReg && (
            <div className="access-secret-box">
              <strong><Bot size={15} /> {t('Agent registration token created')}</strong>
              <p className="access-meta">{t('Give this one-time token to an agent so it can register itself and obtain its own API key.')}</p>
              <CopyLine label={t('Registration token')} value={revealedReg.token} />
              <CopyLine
                label={t('CLI command')}
                value={`tenetmap register --project ${revealedReg.registration?.project_id || projects[0]?.id || 'PROJECT_ID'} --server ${location.origin} --token ${revealedReg.token} --yes`}
              />
              <div>
                <button type="button" className="btn small" onClick={() => setRevealedReg(null)}>{t('Dismiss')}</button>
              </div>
            </div>
          )}

          <div className="access-card">
            <h3><KeyRound size={16} /> {t('Issue agent API key')}</h3>
            <form
              className="access-grid-form"
              onSubmit={(e) => {
                e.preventDefault();
                runAction(async () => {
                  const res = await api('/api/auth/api-keys', {
                    ...keyForm,
                    expires_days: keyForm.expires_days ? Number(keyForm.expires_days) : 0,
                  });
                  setRevealedKey(res);
                  setKeyForm({ name: '', agent_type: 'claude', project_id: '', role: 'write', environment: '', expires_days: '' });
                  await loadTab('keys');
                }, t('API key created.'));
              }}
            >
              <label className="field">
                {t('Agent name')}
                <input required value={keyForm.name} onChange={(e) => setKeyForm({ ...keyForm, name: e.target.value })} placeholder="Claude · CI · Backend" />
              </label>
              <label className="field">
                {t('Agent type')}
                <select value={keyForm.agent_type} onChange={(e) => setKeyForm({ ...keyForm, agent_type: e.target.value })}>
                  <option value="claude">Claude Code</option>
                  <option value="codex">Codex</option>
                  <option value="ci">CI / Automation</option>
                  <option value="custom">{t('Custom')}</option>
                </select>
              </label>
              <label className="field">
                {t('Project')}
                <select value={keyForm.project_id} onChange={(e) => setKeyForm({ ...keyForm, project_id: e.target.value })}>
                  <option value="">{t('All projects in workspace')}</option>
                  {projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
                </select>
              </label>
              <label className="field">
                {t('Role')}
                <select value={keyForm.role} onChange={(e) => setKeyForm({ ...keyForm, role: e.target.value })}>
                  <option value="read">{t('Read')}</option>
                  <option value="write">{t('Write')}</option>
                  {isAdmin && <option value="admin">{t('Admin')}</option>}
                </select>
              </label>
              <label className="field">
                {t('Expires in days (optional)')}
                <input type="number" min="1" value={keyForm.expires_days} onChange={(e) => setKeyForm({ ...keyForm, expires_days: e.target.value })} placeholder="90" />
              </label>
              <button className="btn primary" disabled={busy}>{t('Create API key')}</button>
            </form>
          </div>

          <div className="access-card">
            <h3>{t('Agent API keys')} ({apiKeys.length})</h3>
            <div className="access-table-wrap">
              <table className="access-table">
                <thead>
                  <tr>
                    <th>{t('Name')}</th>
                    <th>{t('Prefix')}</th>
                    <th>{t('Scope')}</th>
                    <th>{t('Role')}</th>
                    <th>{t('Status')}</th>
                    <th>{t('Last used')}</th>
                    <th>{t('Actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {apiKeys.map((k) => (
                    <tr key={k.id}>
                      <td>
                        <div><strong>{k.name}</strong></div>
                        <div className="access-meta">{k.agent_type}{k.environment ? ' · ' + k.environment : ''}</div>
                      </td>
                      <td className="access-mono">{k.key_prefix}…</td>
                      <td>{k.project_id || t('All projects')}</td>
                      <td><span className="access-badge">{roleLabel(k.role)}</span></td>
                      <td>
                        <span className={'access-badge ' + (k.status === 'active' ? 'ok' : 'danger')}>{k.status}</span>
                      </td>
                      <td className="access-meta">
                        {fmtTime(k.last_used_at)}
                        {k.last_used_ip && <div>{k.last_used_ip}</div>}
                      </td>
                      <td>
                        <div className="access-actions">
                          {k.status === 'pending' && isAdmin && (
                            <button type="button" className="btn small primary" disabled={busy} onClick={() => runAction(async () => {
                              await api(`/api/auth/api-keys/${encodeURIComponent(k.id)}/approve`, {});
                              await loadTab('keys');
                            }, t('API key approved.'))}>
                              <Check size={13} /> {t('Approve')}
                            </button>
                          )}
                          {k.status === 'active' && (
                            <>
                              <button type="button" className="btn small" disabled={busy} onClick={() => runAction(async () => {
                                const res = await api(`/api/auth/api-keys/${encodeURIComponent(k.id)}/rotate`, {});
                                setRevealedKey(res);
                                await loadTab('keys');
                              }, t('API key rotated.'))}>
                                <RotateCcw size={13} /> {t('Rotate')}
                              </button>
                              <button type="button" className="btn small danger" disabled={busy} onClick={() => runAction(async () => {
                                await api(`/api/auth/api-keys/${encodeURIComponent(k.id)}/revoke`, {});
                                await loadTab('keys');
                              }, t('API key revoked.'))}>
                                {t('Revoke')}
                              </button>
                            </>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                  {apiKeys.length === 0 && (
                    <tr><td colSpan={7} className="access-meta">{t('No agent API keys yet.')}</td></tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>

          {isAdmin && (
            <div className="access-card">
              <h3><Bot size={16} /> {t('Agent self-registration tokens')}</h3>
              <form
                className="access-grid-form"
                onSubmit={(e) => {
                  e.preventDefault();
                  runAction(async () => {
                    const res = await api('/api/auth/agent-registrations', {
                      ...regForm,
                      max_uses: Number(regForm.max_uses) || 1,
                      expires_hours: Number(regForm.expires_hours) || 24,
                    });
                    setRevealedReg(res);
                    setRegForm({ name: '', project_id: '', role: 'write', auto_approve: true, max_uses: 1, expires_hours: 24 });
                    await loadTab('keys');
                  }, t('Registration token created.'));
                }}
              >
                <label className="field">
                  {t('Label')}
                  <input value={regForm.name} onChange={(e) => setRegForm({ ...regForm, name: e.target.value })} placeholder="Team onboarding" />
                </label>
                <label className="field">
                  {t('Project')}
                  <select value={regForm.project_id} onChange={(e) => setRegForm({ ...regForm, project_id: e.target.value })}>
                    <option value="">{t('All projects in workspace')}</option>
                    {projects.map((p) => <option key={p.id} value={p.id}>{p.name}</option>)}
                  </select>
                </label>
                <label className="field">
                  {t('Role')}
                  <select value={regForm.role} onChange={(e) => setRegForm({ ...regForm, role: e.target.value })}>
                    <option value="read">{t('Read')}</option>
                    <option value="write">{t('Write')}</option>
                    <option value="admin">{t('Admin')}</option>
                  </select>
                </label>
                <label className="field">
                  {t('Max uses')}
                  <input type="number" min="1" value={regForm.max_uses} onChange={(e) => setRegForm({ ...regForm, max_uses: e.target.value })} />
                </label>
                <label className="field">
                  <span>
                    <input type="checkbox" checked={regForm.auto_approve} onChange={(e) => setRegForm({ ...regForm, auto_approve: e.target.checked })} />{' '}
                    {t('Auto-approve agents')}
                  </span>
                </label>
                <button className="btn primary" disabled={busy}>{t('Generate token')}</button>
              </form>
              {registrations.length > 0 && (
                <div className="access-table-wrap">
                  <table className="access-table">
                    <thead>
                      <tr>
                        <th>{t('Label')}</th>
                        <th>{t('Role')}</th>
                        <th>{t('Uses')}</th>
                        <th>{t('Auto-approve')}</th>
                        <th>{t('Status')}</th>
                        <th>{t('Expires')}</th>
                        <th>{t('Actions')}</th>
                      </tr>
                    </thead>
                    <tbody>
                      {registrations.map((r) => (
                        <tr key={r.id}>
                          <td>{r.name || r.id}</td>
                          <td><span className="access-badge">{roleLabel(r.role)}</span></td>
                          <td>{r.uses} / {r.max_uses}</td>
                          <td>{r.auto_approve ? t('Yes') : t('Manual approval')}</td>
                          <td><span className="access-badge">{r.status}</span></td>
                          <td className="access-meta">{fmtTime(r.expires_at)}</td>
                          <td>
                            {r.status === 'active' && (
                              <button type="button" className="btn small danger" disabled={busy} onClick={() => runAction(async () => {
                                await api(`/api/auth/agent-registrations/${encodeURIComponent(r.id)}/revoke`, {});
                                await loadTab('keys');
                              }, t('Registration token revoked.'))}>
                                {t('Revoke')}
                              </button>
                            )}
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </div>
          )}
        </>
      )}

      {/* --- WORKSPACES (TENANTS) --- */}
      {tab === 'tenants' && (isSuperAdmin || multitenant) && (
        <>
          {isSuperAdmin && (
            <div className="access-card">
              <h3><Building2 size={16} /> {t('Create company workspace')}</h3>
              <form
                className="access-grid-form"
                onSubmit={(e) => {
                  e.preventDefault();
                  runAction(async () => {
                    await api('/api/auth/tenants', tenantForm);
                    setTenantForm({ name: '', slug: '', domain: '' });
                    await loadTab('tenants');
                    onRefreshAuth?.();
                  }, t('Workspace created.'));
                }}
              >
                <label className="field">
                  {t('Company / workspace name')}
                  <input required value={tenantForm.name} onChange={(e) => setTenantForm({ ...tenantForm, name: e.target.value })} placeholder="Acme Corp" />
                </label>
                <label className="field">
                  {t('Slug (optional)')}
                  <input value={tenantForm.slug} onChange={(e) => setTenantForm({ ...tenantForm, slug: e.target.value })} placeholder="acme" />
                </label>
                <label className="field">
                  {t('Email domain (optional)')}
                  <input value={tenantForm.domain} onChange={(e) => setTenantForm({ ...tenantForm, domain: e.target.value })} placeholder="acme.com" />
                </label>
                <button className="btn primary" disabled={busy}>{t('Create workspace')}</button>
              </form>
            </div>
          )}

          <div className="access-card">
            <h3>{t('Workspaces')} ({tenants.length})</h3>
            <div className="access-table-wrap">
              <table className="access-table">
                <thead>
                  <tr>
                    <th>{t('Name')}</th>
                    <th>{t('Slug')}</th>
                    <th>{t('Domain')}</th>
                    <th>{t('Projects')}</th>
                    <th>{t('Users')}</th>
                    <th>{t('Status')}</th>
                    <th>{t('Actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {tenants.map((ten) => (
                    <tr key={ten.id}>
                      <td>
                        <strong>{ten.name}</strong>
                        {principal?.tenant_id === ten.id && <> <span className="access-badge accent">{t('Current')}</span></>}
                      </td>
                      <td className="access-mono">{ten.slug}</td>
                      <td>{ten.domain || '—'}</td>
                      <td>{ten.project_count ?? 0}</td>
                      <td>{ten.member_count ?? 0}</td>
                      <td><span className={'access-badge ' + (ten.status === 'active' ? 'ok' : 'danger')}>{ten.status}</span></td>
                      <td>
                        <div className="access-actions">
                          {principal?.tenant_id !== ten.id && authEnabled && (
                            <button type="button" className="btn small" disabled={busy} onClick={() => onSwitchTenant?.(ten.id)}>
                              {t('Switch')}
                            </button>
                          )}
                          {isSuperAdmin && ten.id !== 'default' && (
                            <button
                              type="button"
                              className="btn small"
                              disabled={busy}
                              onClick={() => runAction(async () => {
                                await api(`/api/auth/tenants/${encodeURIComponent(ten.id)}`, {
                                  status: ten.status === 'active' ? 'suspended' : 'active',
                                });
                                await loadTab('tenants');
                              }, t('Workspace updated.'))}
                            >
                              {ten.status === 'active' ? t('Suspend') : t('Activate')}
                            </button>
                          )}
                        </div>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>

          {isSuperAdmin && projects.length > 0 && tenants.length > 1 && (
            <div className="access-card">
              <h3>{t('Assign project to workspace')}</h3>
              <form
                className="access-grid-form"
                onSubmit={(e) => {
                  e.preventDefault();
                  runAction(async () => {
                    await api('/api/auth/tenants/assign-project', assignForm);
                    await loadTab('tenants');
                  }, t('Project workspace updated.'));
                }}
              >
                <label className="field">
                  {t('Project')}
                  <select value={assignForm.project_id} onChange={(e) => setAssignForm({ ...assignForm, project_id: e.target.value })}>
                    {projects.map((p) => <option key={p.id} value={p.id}>{p.name} ({p.id})</option>)}
                  </select>
                </label>
                <label className="field">
                  {t('Workspace')}
                  <select value={assignForm.tenant_id} onChange={(e) => setAssignForm({ ...assignForm, tenant_id: e.target.value })}>
                    {tenants.map((ten) => <option key={ten.id} value={ten.id}>{ten.name}</option>)}
                  </select>
                </label>
                <button className="btn primary" disabled={busy}>{t('Assign')}</button>
              </form>
            </div>
          )}
        </>
      )}

      {/* --- AUDIT LOG --- */}
      {tab === 'audit' && (
        <div className="access-card">
          <div className="access-head">
            <h3><FileSearch size={16} /> {isAdmin ? t('Login & security audit log') : t('Your sign-in history')} ({auditTotal})</h3>
            <div className="access-actions">
              <button type="button" className="btn small" onClick={() => void loadTab('audit')}>
                <RefreshCw size={13} /> {t('Refresh')}
              </button>
              {isAdmin && (
                <>
                  <a className="btn small" href={'/api/auth/audit/export?format=csv&' + auditExportQuery()} download="tenetmap-audit.csv">
                    <Download size={13} /> CSV
                  </a>
                  <a className="btn small" href={'/api/auth/audit/export?format=json&' + auditExportQuery()} download="tenetmap-audit.json">
                    <Download size={13} /> JSON
                  </a>
                </>
              )}
            </div>
          </div>

          <form
            className="access-filters"
            onSubmit={(e) => {
              e.preventDefault();
              void loadTab('audit');
            }}
          >
            <input
              value={auditFilters.q}
              onChange={(e) => setAuditFilters({ ...auditFilters, q: e.target.value })}
              placeholder={t('Search email, IP, action…')}
            />
            <select value={auditFilters.action} onChange={(e) => setAuditFilters({ ...auditFilters, action: e.target.value })}>
              <option value="">{t('All events')}</option>
              <option value="auth.*">{t('Sign-in & token events')}</option>
              <option value="auth.login.failed">{t('Failed sign-ins')}</option>
              <option value="apikey.*">{t('API key events')}</option>
              <option value="user.*">{t('User & invitation events')}</option>
              <option value="tenant.*">{t('Workspace events')}</option>
            </select>
            <select value={auditFilters.provider} onChange={(e) => setAuditFilters({ ...auditFilters, provider: e.target.value })}>
              <option value="">{t('All providers')}</option>
              <option value="database">Database / JWT</option>
              <option value="google">Google</option>
              <option value="clerk">Clerk</option>
              <option value="oidc">OIDC</option>
              <option value="ldap">LDAP</option>
              <option value="api_key">API Key</option>
            </select>
            <select value={auditFilters.status} onChange={(e) => setAuditFilters({ ...auditFilters, status: e.target.value })}>
              <option value="">{t('All statuses')}</option>
              <option value="success">{t('Success')}</option>
              <option value="failure">{t('Failure')}</option>
              <option value="denied">{t('Denied')}</option>
            </select>
            <button className="btn small primary">{t('Filter')}</button>
          </form>

          <div className="access-table-wrap">
            <table className="access-table">
              <thead>
                <tr>
                  <th>{t('Time')}</th>
                  <th>{t('Actor')}</th>
                  <th>{t('Event')}</th>
                  <th>{t('Provider')}</th>
                  <th>{t('Status')}</th>
                  <th>{t('Target')}</th>
                  <th>{t('IP address')}</th>
                </tr>
              </thead>
              <tbody>
                {auditEvents.map((ev) => (
                  <tr key={ev.id}>
                    <td className="access-meta">{fmtTime(ev.timestamp)}</td>
                    <td>
                      <div>{ev.actor_name || ev.actor_email || ev.actor_type}</div>
                      {ev.actor_email && ev.actor_name && <div className="access-meta">{ev.actor_email}</div>}
                    </td>
                    <td className="access-mono">{ev.action}</td>
                    <td>{ev.provider || '—'}</td>
                    <td>
                      <span className={'access-badge ' + (ev.status === 'success' ? 'ok' : 'danger')}>{ev.status}</span>
                      {ev.reason && <div className="access-meta">{ev.reason}</div>}
                    </td>
                    <td className="access-meta">{ev.target_label || ev.target_id || '—'}</td>
                    <td className="access-mono">{ev.ip_address || '—'}</td>
                  </tr>
                ))}
                {auditEvents.length === 0 && (
                  <tr><td colSpan={7} className="access-meta">{t('No audit events recorded yet.')}</td></tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {/* --- SESSIONS & SECURITY --- */}
      {tab === 'security' && (
        <>
          {authEnabled && (authConfig?.modes || []).includes('database') && principal?.user_id && (
            <div className="access-card">
              <h3><KeyRound size={16} /> {t('Change password')}</h3>
              <form
                className="access-grid-form"
                onSubmit={(e) => {
                  e.preventDefault();
                  runAction(async () => {
                    await api('/api/auth/password', pwForm);
                    setPwForm({ current_password: '', new_password: '' });
                  }, t('Password updated.'));
                }}
              >
                <label className="field">
                  {t('Current password')}
                  <input type="password" required value={pwForm.current_password} onChange={(e) => setPwForm({ ...pwForm, current_password: e.target.value })} />
                </label>
                <label className="field">
                  {t('New password')}
                  <input type="password" required minLength={8} value={pwForm.new_password} onChange={(e) => setPwForm({ ...pwForm, new_password: e.target.value })} />
                </label>
                <button className="btn primary" disabled={busy}>{t('Update password')}</button>
              </form>
            </div>
          )}

          <div className="access-card">
            <div className="access-head">
              <h3><Lock size={16} /> {t('Active sessions')} ({sessions.length})</h3>
              {sessions.length > 0 && (
                <button
                  type="button"
                  className="btn small danger"
                  disabled={busy}
                  onClick={() => runAction(async () => {
                    await api('/api/auth/sessions/revoke-all', {});
                    onRefreshAuth?.();
                  }, t('All sessions revoked.'))}
                >
                  {t('Sign out all sessions')}
                </button>
              )}
            </div>
            <div className="access-table-wrap">
              <table className="access-table">
                <thead>
                  <tr>
                    <th>{t('Provider')}</th>
                    <th>{t('IP address')}</th>
                    <th>{t('Signed in')}</th>
                    <th>{t('Expires')}</th>
                    <th>{t('Actions')}</th>
                  </tr>
                </thead>
                <tbody>
                  {sessions.map((s) => (
                    <tr key={s.id}>
                      <td>
                        {s.provider} {s.current && <span className="access-badge accent">{t('Current')}</span>}
                      </td>
                      <td className="access-mono">{s.ip_address || '—'}</td>
                      <td className="access-meta">{fmtTime(s.created_at)}</td>
                      <td className="access-meta">{fmtTime(s.expires_at)}</td>
                      <td>
                        <button
                          type="button"
                          className="btn small danger"
                          disabled={busy}
                          onClick={() => runAction(async () => {
                            await api(`/api/auth/sessions/${encodeURIComponent(s.id)}/revoke`, {});
                            await loadTab('security');
                          }, t('Session revoked.'))}
                        >
                          {t('Revoke')}
                        </button>
                      </td>
                    </tr>
                  ))}
                  {sessions.length === 0 && (
                    <tr><td colSpan={5} className="access-meta">{t('No active token sessions.')}</td></tr>
                  )}
                </tbody>
              </table>
            </div>
          </div>

          <div className="access-card">
            <h3>{t('OAuth2 & JWKS endpoints')}</h3>
            <div className="access-meta">
              <div>Token: <code>{location.origin}/oauth/token</code></div>
              <div>Revoke: <code>{location.origin}/oauth/revoke</code></div>
              <div>Introspect: <code>{location.origin}/oauth/introspect</code></div>
              <div>JWKS: <code>{location.origin}/.well-known/jwks.json</code></div>
            </div>
          </div>
        </>
      )}
    </section>
  );
}
