import React, { useState } from 'react';
import { Building2, KeyRound, LogIn, ShieldCheck } from 'lucide-react';
import { api } from '../request.mjs';
import { t } from '../i18n.mjs';
import './auth.css';

// Dedicated first-run setup wizard shown automatically when authentication is enabled
// and no active super administrator exists yet.
export default function SetupWizard({ config, initialError = '', onComplete }) {
  const providers = config?.providers || [];
  const hasLdap = providers.some((p) => p.id === 'ldap');
  const oauthProviders = providers.filter((p) => (p.type === 'oauth' || p.type === 'clerk') && p.start_url);
  const multitenant = Boolean(config?.multitenant);
  const requiresSetupToken = Boolean(config?.requires_setup_token);

  const [workspaceName, setWorkspaceName] = useState(config?.default_tenant_name || 'Default Workspace');
  const [workspaceSlug, setWorkspaceSlug] = useState('');
  const [workspaceDomain, setWorkspaceDomain] = useState('');
  const [name, setName] = useState('');
  const [email, setEmail] = useState('');
  const [password, setPassword] = useState('');
  const [confirmPassword, setConfirmPassword] = useState('');
  const [setupToken, setSetupToken] = useState('');

  // Optional LDAP direct claim when LDAP is enabled
  const [showLdapClaim, setShowLdapClaim] = useState(false);
  const [ldapUsername, setLdapUsername] = useState('');
  const [ldapPassword, setLdapPassword] = useState('');

  const [error, setError] = useState(initialError);
  const [busy, setBusy] = useState(false);

  const passwordMismatch = confirmPassword.length > 0 && password !== confirmPassword;

  async function submitLocalSetup(e) {
    e.preventDefault();
    if (password !== confirmPassword) {
      setError(t('Passwords do not match.'));
      return;
    }
    setBusy(true);
    setError('');
    try {
      await api('/api/auth/setup', {
        name: name.trim(),
        email: email.trim(),
        password,
        workspace_name: workspaceName.trim(),
        workspace_slug: workspaceSlug.trim(),
        workspace_domain: workspaceDomain.trim(),
        setup_token: setupToken.trim(),
      });
      onComplete();
    } catch (err) {
      setError(err.message || String(err));
    } finally {
      setBusy(false);
    }
  }

  async function submitLdapClaim(e) {
    e.preventDefault();
    setBusy(true);
    setError('');
    try {
      await api('/api/auth/ldap/login', {
        username: ldapUsername.trim(),
        password: ldapPassword,
      });
      onComplete();
    } catch (err) {
      setError(err.message || String(err));
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="auth-screen">
      <section className="auth-card auth-card-wide" aria-label={t('First-run setup')}>
        <div className="auth-brand">
          <img src="/mark.svg" alt="Tenetmap" />
          <span>Tenetmap</span>
          <span className="access-badge accent">{t('First-run setup')}</span>
        </div>

        <div>
          <h2>{t('Create super administrator')}</h2>
          <p className="auth-subtitle">
            {t('No super administrator exists yet. Complete this initial setup to create the administrator account and configure your workspace.')}
          </p>
        </div>

        <div className="access-actions">
          <span className="access-badge">
            {t('Mode')}: {(config?.modes || []).join(', ')}
          </span>
          <span className="access-badge">
            {multitenant ? t('Multi-tenant mode') : t('Standard mode')}
          </span>
        </div>

        {error && (
          <div className="alert" role="alert">
            {error}
          </div>
        )}

        <form className="auth-form" onSubmit={submitLocalSetup}>
          <div className="auth-section-title">
            <Building2 size={14} /> {multitenant ? t('Initial company workspace') : t('Workspace')}
          </div>

          <label className="field">
            {t('Company / workspace name')}
            <input
              required
              value={workspaceName}
              onChange={(e) => setWorkspaceName(e.target.value)}
              placeholder="Acme Corp"
            />
          </label>

          {multitenant && (
            <div className="auth-two-col">
              <label className="field">
                {t('Slug (optional)')}
                <input
                  value={workspaceSlug}
                  onChange={(e) => setWorkspaceSlug(e.target.value)}
                  placeholder="acme"
                />
              </label>
              <label className="field">
                {t('Email domain (optional)')}
                <input
                  value={workspaceDomain}
                  onChange={(e) => setWorkspaceDomain(e.target.value)}
                  placeholder="acme.com"
                />
              </label>
            </div>
          )}

          <div className="auth-section-title">
            <ShieldCheck size={14} /> {t('Super administrator account')}
          </div>

          <div className="auth-two-col">
            <label className="field">
              {t('Your name')}
              <input
                required
                autoFocus
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder={t('e.g. Anna')}
              />
            </label>
            <label className="field">
              {t('Email')}
              <input
                type="email"
                required
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                placeholder="admin@company.com"
              />
            </label>
          </div>

          <div className="auth-two-col">
            <label className="field">
              {t('Password')}
              <input
                type="password"
                required
                minLength={8}
                autoComplete="new-password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder={t('At least 8 characters')}
              />
            </label>
            <label className="field">
              {t('Confirm password')}
              <input
                type="password"
                required
                minLength={8}
                autoComplete="new-password"
                value={confirmPassword}
                onChange={(e) => setConfirmPassword(e.target.value)}
              />
            </label>
          </div>

          {passwordMismatch && (
            <div className="access-meta">{t('Passwords do not match.')}</div>
          )}

          {requiresSetupToken && (
            <label className="field">
              {t('Setup token')}
              <input
                required
                value={setupToken}
                onChange={(e) => setSetupToken(e.target.value)}
                placeholder="TENETMAP_SETUP_TOKEN"
              />
            </label>
          )}

          <button className="btn primary" disabled={busy || passwordMismatch}>
            <ShieldCheck size={16} /> {t('Finish setup and sign in')}
          </button>
        </form>

        {(oauthProviders.length > 0 || hasLdap) && !requiresSetupToken && (
          <>
            <div className="auth-divider">{t('or claim super admin via external sign-in')}</div>
            <div className="auth-oauth-list">
              {oauthProviders.map((p) => (
                <a key={p.id} className="auth-oauth-btn" href={p.start_url}>
                  <LogIn size={15} /> {t('Continue with {provider}', { provider: p.name })}
                </a>
              ))}
              {hasLdap && (
                <button type="button" className="auth-oauth-btn" onClick={() => setShowLdapClaim((v) => !v)}>
                  <KeyRound size={15} /> {t('Sign in with LDAP')}
                </button>
              )}
            </div>
            {showLdapClaim && (
              <form className="auth-form" onSubmit={submitLdapClaim}>
                <label className="field">
                  {t('LDAP username or email')}
                  <input required value={ldapUsername} onChange={(e) => setLdapUsername(e.target.value)} placeholder="jdoe" />
                </label>
                <label className="field">
                  {t('Password')}
                  <input type="password" required value={ldapPassword} onChange={(e) => setLdapPassword(e.target.value)} />
                </label>
                <button className="btn primary" disabled={busy}>
                  <Building2 size={15} /> {t('Claim super admin with LDAP')}
                </button>
              </form>
            )}
          </>
        )}
      </section>
    </div>
  );
}
