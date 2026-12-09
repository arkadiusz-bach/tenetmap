import React, { useEffect, useState } from 'react';
import { Building2, KeyRound, LogIn, ShieldCheck, UserPlus } from 'lucide-react';
import { api } from '../request.mjs';
import { t } from '../i18n.mjs';
import './auth.css';

export default function LoginPage({ config, inviteToken = '', initialError = '', onAuthenticated }) {
  const providers = config?.providers || [];
  const hasPassword = providers.some((p) => p.id === 'database');
  const hasBreakglass = Boolean(config?.has_breakglass_admin) && !hasPassword;
  const hasLdap = providers.some((p) => p.id === 'ldap');
  const oauthProviders = providers.filter((p) => p.type === 'oauth' || p.type === 'clerk');
  const clerkProvider = providers.find((p) => p.id === 'clerk');

  const [tab, setTab] = useState(() => {
    if (inviteToken) return 'invite';
    if (hasPassword) return 'database';
    if (hasLdap) return 'ldap';
    return 'oauth';
  });
  const [email, setEmail] = useState('');
  const [username, setUsername] = useState('');
  const [name, setName] = useState('');
  const [password, setPassword] = useState('');
  const [tenant, setTenant] = useState('');
  const [clerkToken, setClerkToken] = useState('');
  const [showClerkToken, setShowClerkToken] = useState(false);
  const [inviteInfo, setInviteInfo] = useState(null);
  const [error, setError] = useState(initialError);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!inviteToken) return;
    setTab('invite');
    api('/api/auth/invitations/preview?token=' + encodeURIComponent(inviteToken))
      .then((data) => {
        setInviteInfo(data);
        if (data?.email) setEmail(data.email);
      })
      .catch((e) => setError(e.message || String(e)));
  }, [inviteToken]);

  async function submitSetup(e) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api('/api/auth/setup', { email: email.trim(), name: name.trim(), password });
      onAuthenticated();
    } catch (err) {
      setError(err.message || String(err));
    } finally {
      setBusy(false);
    }
  }

  async function submitDatabase(e) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      const endpoint = tab === 'register' ? '/api/auth/register' : '/api/auth/login';
      const body = tab === 'register'
        ? { email: email.trim(), name: name.trim(), password }
        : { email: email.trim(), password, tenant: tenant.trim(), provider: 'database' };
      await api(endpoint, body);
      onAuthenticated();
    } catch (err) {
      setError(err.message || String(err));
    } finally {
      setBusy(false);
    }
  }

  async function submitLdap(e) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api('/api/auth/ldap/login', { username: username.trim(), password, tenant: tenant.trim() });
      onAuthenticated();
    } catch (err) {
      setError(err.message || String(err));
    } finally {
      setBusy(false);
    }
  }

  async function submitInvite(e) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api('/api/auth/invitations/accept', { token: inviteToken, name: name.trim(), password });
      history.replaceState(null, '', '/');
      onAuthenticated();
    } catch (err) {
      setError(err.message || String(err));
    } finally {
      setBusy(false);
    }
  }

  async function submitClerkExchange(e) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api('/api/auth/clerk/exchange', {
        token: clerkToken.trim(),
        invite_token: inviteToken,
        tenant: tenant.trim(),
      });
      onAuthenticated();
    } catch (err) {
      setError(err.message || String(err));
    } finally {
      setBusy(false);
    }
  }

  function oauthHref(startUrl) {
    const params = new URLSearchParams();
    if (inviteToken) params.set('invite', inviteToken);
    if (tenant.trim()) params.set('tenant', tenant.trim());
    const qs = params.toString();
    return qs ? `${startUrl}?${qs}` : startUrl;
  }

  return (
    <div className="auth-screen">
      <section className="auth-card" aria-label={t('Sign in to Tenetmap')}>
        <div className="auth-brand">
          <img src="/mark.svg" alt="Tenetmap" />
          <span>Tenetmap</span>
        </div>

        {error && (
          <div className="alert" role="alert">
            {error}
          </div>
        )}

        {tab === 'setup' && (
          <>
            <div>
              <h2>{t('Create super administrator')}</h2>
              <p className="auth-subtitle">
                {t('No accounts exist yet. Create the initial super administrator to manage workspaces, users and API keys.')}
              </p>
            </div>
            <form className="auth-form" onSubmit={submitSetup}>
              <label className="field">
                {t('Your name')}
                <input required autoFocus value={name} onChange={(e) => setName(e.target.value)} placeholder={t('e.g. Anna')} />
              </label>
              <label className="field">
                {t('Email')}
                <input type="email" required value={email} onChange={(e) => setEmail(e.target.value)} placeholder="admin@company.com" />
              </label>
              <label className="field">
                {t('Password')}
                <input type="password" required minLength={8} value={password} onChange={(e) => setPassword(e.target.value)} />
              </label>
              <button className="btn primary" disabled={busy}>
                <ShieldCheck size={16} /> {t('Create super administrator')}
              </button>
            </form>
          </>
        )}

        {tab === 'invite' && (
          <>
            <div>
              <h2>{t('Accept invitation')}</h2>
              <p className="auth-subtitle">{t('You have been invited to join a Tenetmap workspace.')}</p>
            </div>
            {inviteInfo && (
              <div className="auth-invite-box">
                <div><strong>{t('Workspace')}:</strong> {inviteInfo.tenant_name || inviteInfo.tenant_id}</div>
                {inviteInfo.project_id && <div><strong>{t('Project')}:</strong> {inviteInfo.project_id}</div>}
                <div><strong>{t('Email')}:</strong> {inviteInfo.email}</div>
                <div><strong>{t('Role')}:</strong> {inviteInfo.role}</div>
              </div>
            )}
            {hasPassword && (
              <form className="auth-form" onSubmit={submitInvite}>
                <label className="field">
                  {t('Your name')}
                  <input required value={name} onChange={(e) => setName(e.target.value)} placeholder={t('e.g. Anna')} />
                </label>
                <label className="field">
                  {t('Password')}
                  <input type="password" required minLength={8} value={password} onChange={(e) => setPassword(e.target.value)} />
                </label>
                <button className="btn primary" disabled={busy}>
                  <UserPlus size={16} /> {t('Create account and join')}
                </button>
              </form>
            )}
            {oauthProviders.length > 0 && (
              <>
                <div className="auth-divider">{t('or continue with')}</div>
                <div className="auth-oauth-list">
                  {oauthProviders.filter((p) => p.start_url).map((p) => (
                    <a key={p.id} className="auth-oauth-btn" href={oauthHref(p.start_url)}>
                      <LogIn size={15} /> {t('Continue with {provider}', { provider: p.name })}
                    </a>
                  ))}
                </div>
              </>
            )}
            <div className="auth-footer-links">
              <button type="button" className="textbtn" onClick={() => setTab(hasPassword ? 'database' : 'ldap')}>
                {t('Already have an account? Sign in')}
              </button>
            </div>
          </>
        )}

        {tab !== 'setup' && tab !== 'invite' && (
          <>
            <div>
              <h2>{tab === 'register' ? t('Create an account') : t('Sign in')}</h2>
              <p className="auth-subtitle">
                {config?.multitenant
                  ? t('Sign in to access your company workspace.')
                  : t('Sign in to access your Tenetmap workspace.')}
              </p>
            </div>

            {(hasPassword && hasLdap) && (
              <div className="auth-tabs" role="tablist">
                <button
                  type="button"
                  role="tab"
                  aria-selected={tab === 'database' || tab === 'register'}
                  className={'auth-tab' + (tab === 'database' || tab === 'register' ? ' active' : '')}
                  onClick={() => setTab('database')}
                >
                  <KeyRound size={14} /> {t('Password')}
                </button>
                <button
                  type="button"
                  role="tab"
                  aria-selected={tab === 'ldap'}
                  className={'auth-tab' + (tab === 'ldap' ? ' active' : '')}
                  onClick={() => setTab('ldap')}
                >
                  <Building2 size={14} /> LDAP
                </button>
              </div>
            )}

            {(tab === 'database' || tab === 'register') && (hasPassword || hasBreakglass) && (
              <form className="auth-form" onSubmit={submitDatabase}>
                {tab === 'register' && (
                  <label className="field">
                    {t('Your name')}
                    <input required value={name} onChange={(e) => setName(e.target.value)} placeholder={t('e.g. Anna')} />
                  </label>
                )}
                <label className="field">
                  {t('Email')}
                  <input type="email" required autoFocus value={email} onChange={(e) => setEmail(e.target.value)} placeholder="you@company.com" />
                </label>
                <label className="field">
                  {t('Password')}
                  <input type="password" required minLength={tab === 'register' ? 8 : 1} value={password} onChange={(e) => setPassword(e.target.value)} />
                </label>
                {config?.multitenant && tab !== 'register' && (
                  <label className="field">
                    {t('Workspace slug (optional)')}
                    <input value={tenant} onChange={(e) => setTenant(e.target.value)} placeholder="acme" />
                  </label>
                )}
                <button className="btn primary" disabled={busy}>
                  <LogIn size={16} /> {tab === 'register' ? t('Create an account') : t('Sign in')}
                </button>
              </form>
            )}

            {tab === 'ldap' && hasLdap && (
              <form className="auth-form" onSubmit={submitLdap}>
                <label className="field">
                  {t('LDAP username or email')}
                  <input required autoFocus value={username} onChange={(e) => setUsername(e.target.value)} placeholder="jdoe" />
                </label>
                <label className="field">
                  {t('Password')}
                  <input type="password" required value={password} onChange={(e) => setPassword(e.target.value)} />
                </label>
                {config?.multitenant && (
                  <label className="field">
                    {t('Workspace slug (optional)')}
                    <input value={tenant} onChange={(e) => setTenant(e.target.value)} placeholder="acme" />
                  </label>
                )}
                <button className="btn primary" disabled={busy}>
                  <Building2 size={16} /> {t('Sign in with LDAP')}
                </button>
              </form>
            )}

            {oauthProviders.length > 0 && (
              <>
                {(hasPassword || hasLdap) && <div className="auth-divider">{t('or continue with')}</div>}
                <div className="auth-oauth-list">
                  {oauthProviders.filter((p) => p.start_url).map((p) => (
                    <a key={p.id} className="auth-oauth-btn" href={oauthHref(p.start_url)}>
                      <LogIn size={15} /> {t('Continue with {provider}', { provider: p.name })}
                    </a>
                  ))}
                  {clerkProvider && !clerkProvider.start_url && (
                    <button type="button" className="auth-oauth-btn" onClick={() => setShowClerkToken((v) => !v)}>
                      <KeyRound size={15} /> {t('Sign in with Clerk token')}
                    </button>
                  )}
                </div>
              </>
            )}

            {showClerkToken && clerkProvider && (
              <form className="auth-form" onSubmit={submitClerkExchange}>
                <label className="field">
                  {t('Clerk session JWT')}
                  <input required value={clerkToken} onChange={(e) => setClerkToken(e.target.value)} placeholder="eyJ..." />
                </label>
                <button className="btn primary" disabled={busy}>
                  {t('Verify Clerk token')}
                </button>
              </form>
            )}

            {hasBreakglass && tab !== 'database' && (
              <div className="auth-footer-links">
                <button type="button" className="textbtn" onClick={() => setTab('database')}>
                  {t('Super administrator local sign-in')}
                </button>
              </div>
            )}
            {hasPassword && config?.allow_self_register && (
              <div className="auth-footer-links">
                {tab === 'register' ? (
                  <button type="button" className="textbtn" onClick={() => setTab('database')}>
                    {t('Already have an account? Sign in')}
                  </button>
                ) : (
                  <button type="button" className="textbtn" onClick={() => setTab('register')}>
                    {t('Create an account')}
                  </button>
                )}
              </div>
            )}
          </>
        )}
      </section>
    </div>
  );
}
