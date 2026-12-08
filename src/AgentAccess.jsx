import React, { useCallback, useEffect, useState } from 'react';
import {
  Bot,
  Check,
  Copy,
  ExternalLink,
  Info,
  KeyRound,
  LoaderCircle,
  LogIn,
  LogOut,
  RefreshCw,
  Sparkles,
  Terminal,
} from 'lucide-react';
import {
  STATE,
  activeMethod,
  checkedText,
  clockText,
  loginAction,
  providerState,
  readyCount,
  stateDetail,
} from './agentAccess.mjs';
import AgentUsage from './AgentUsage.jsx';
import Trans from './Trans.jsx';
import { t } from './i18n.mjs';
import { useConfirm } from './shell/ConfirmDialog.jsx';
import './agentAccess.css';

export const AgentAccessIcon = KeyRound;

const COMPOSE = 'docker compose -f compose.yaml -f compose.agents.yaml';
const KEYS_SOON = t('Adding API keys in the app is not available yet.');

async function call(path, body) {
  const res = await fetch(path, body === undefined ? undefined : {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || t('The operation failed.'));
  return data;
}

function StatePill({ state }) {
  const { tone, label } = STATE[state];
  return <span className={'access-pill ' + tone}>{label}</span>;
}

function CopyButton({ value, label }) {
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
    <button type="button" className="btn small iconbtn" aria-label={label} title={label} onClick={copy}>
      {copied ? <Check size={14} /> : <Copy size={14} />}
    </button>
  );
}

function Method({ index, title, hint, on, active, status, actions }) {
  return (
    <li className={'access-method' + (active ? ' active' : '')}>
      <span className="access-order" aria-hidden="true">
        {index}
      </span>
      <div className="access-method-body">
        <div className="access-method-title">
          <strong>{title}</strong>
          {active && (
            <span className="access-active">
              <Check size={12} aria-hidden="true" /> {t('in use now')}
            </span>
          )}
        </div>
        <small>{hint}</small>
        <span className={'access-status ' + (on ? 'on' : 'off')}>{status}</span>
      </div>
      {actions && <div className="access-actions">{actions}</div>}
    </li>
  );
}

// Claude Code reports the plan in lower case (max, pro).
function planName(plan) {
  return plan.charAt(0).toUpperCase() + plan.slice(1);
}

function DeviceLogin({ login, busy, onCancel }) {
  return (
    <section className="access-login" aria-live="polite" aria-label={t('Codex sign-in')}>
      <ol>
        <li>
          <span>{t('Open the OpenAI page and sign in with your ChatGPT account.')}</span>
          <a className="btn small primary" href={login.url} target="_blank" rel="noreferrer noopener">
            <ExternalLink size={14} /> {t('Open the sign-in page')}
          </a>
        </li>
        <li>
          <span>{t('Enter the one-time code:')}</span>
          <div className="access-code">
            <code>{login.code}</code>
            <CopyButton value={login.code} label={t('Copy the code')} />
          </div>
        </li>
      </ol>
      <footer>
        <span>
          <LoaderCircle size={14} className="access-spin" aria-hidden="true" />{' '}
          {t('Waiting for the confirmation · the code is valid until {time}', { time: clockText(login.expires_at) })}
        </span>
        <button type="button" className="btn small" disabled={busy} onClick={onCancel}>
          {t('Cancel')}
        </button>
      </footer>
      <small>{t('Enter the code only if you started the sign-in yourself on this page.')}</small>
      <small>
        {t('OpenAI accepts the code only when device code sign-in is turned on in ChatGPT: Settings → Security.')}
      </small>
    </section>
  );
}

function ClaudeGuide({ command, signingOut, onClose }) {
  return (
    <section className="access-login" aria-live="polite" aria-label={signingOut ? t('Claude sign-out') : t('Claude sign-in')}>
      <ol>
        <li>
          <span>{t('Copy the command and run it in a terminal on this computer:')}</span>
          <div className="access-code block">
            <pre>{command}</pre>
            <CopyButton value={command} label={t('Copy the command')} />
          </div>
        </li>
        {!signingOut && (
          <li>
            {t('Open the link that the terminal shows and sign in with your Claude account. If the terminal asks for a code, paste it there.')}
          </li>
        )}
      </ol>
      <footer>
        <span>
          <LoaderCircle size={14} className="access-spin" aria-hidden="true" />{' '}
          {signingOut ? t('Waiting for the sign-out…') : t('Waiting for the sign-in…')}
        </span>
        <button type="button" className="btn small" onClick={onClose}>
          {t('Close')}
        </button>
      </footer>
      <small>{t('You sign in within Claude Code itself, as Anthropic requires. Tenetmap does not see your sign-in data.')}</small>
    </section>
  );
}

function ProviderCard({ provider, login, busy, onLogin, onCancel, onLogout, onRefresh }) {
  const [guide, setGuide] = useState(false);
  const signedIn = provider.subscription.signed_in;
  const [startedSignedIn, setStartedSignedIn] = useState(signedIn);
  // While the owner signs in or out in the terminal, follow the status and close when it flips.
  useEffect(() => {
    if (!guide) return undefined;
    if (signedIn !== startedSignedIn) {
      setGuide(false);
      return undefined;
    }
    const timer = setInterval(onRefresh, 3000);
    return () => clearInterval(timer);
  }, [guide, signedIn, startedSignedIn, onRefresh]);
  function openGuide() {
    setStartedSignedIn(signedIn);
    setGuide(true);
  }
  const state = providerState(provider);
  const method = activeMethod(provider);
  const action = loginAction(provider, login);
  const Icon = provider.id === 'claude' ? Sparkles : Bot;
  const { subscription, api_key: key, cli } = provider;
  const mine = login?.provider === provider.id ? login : null;
  const subscriptionAction = {
    login: (
      <button type="button" className="btn small primary" disabled={busy} onClick={onLogin}>
        <LogIn size={14} /> {t('Sign in')}
      </button>
    ),
    pending: null,
    logout: (
      <button type="button" className="btn small" disabled={busy} onClick={onLogout}>
        <LogOut size={14} /> {t('Sign out')}
      </button>
    ),
    unavailable: (
      <button type="button" className="btn small primary" disabled title={t('Needs the agents image.')}>
        <LogIn size={14} /> {t('Sign in')}
      </button>
    ),
    guide: guide ? null : signedIn ? (
      <button type="button" className="btn small" onClick={openGuide}>
        <LogOut size={14} /> {t('Sign out')}
      </button>
    ) : (
      <button type="button" className="btn small primary" onClick={openGuide}>
        <LogIn size={14} /> {t('Sign in')}
      </button>
    ),
  }[action];
  return (
    <article className={'access-card ' + STATE[state].tone} aria-label={provider.name}>
      <header>
        <span className={'access-logo ' + provider.id}>
          <Icon size={20} aria-hidden="true" />
        </span>
        <div>
          <h3>{provider.name}</h3>
          <small>
            {provider.vendor} · {t('in the Assistant as “{name}”', { name: provider.panel })}
          </small>
        </div>
        <StatePill state={state} />
      </header>
      <p className="access-detail">{stateDetail(provider)}</p>
      <ol className="access-methods">
        <Method
          index={1}
          title={t('{plan} subscription', { plan: provider.plan })}
          hint={
            action === 'guide'
              ? t('Sign-in with a Claude account through Claude Code, within the limits of the plan.')
              : t('Sign-in with a ChatGPT account from this page, within the limits of the plan.')
          }
          on={subscription.signed_in}
          active={method === 'subscription'}
          status={
            action === 'pending'
              ? t('Signing in…')
              : subscription.signed_in
                ? subscription.plan
                  ? t('Signed in · {plan} plan', { plan: planName(subscription.plan) })
                  : t('Signed in')
                : t('Signed out')
          }
          actions={subscriptionAction}
        />
        <Method
          index={2}
          title={t('API key (fallback)')}
          hint={t('Used when there is no subscription sign-in. Paid by usage.')}
          on={key.set}
          active={method === 'api_key'}
          status={key.set ? t('Set · {source}', { source: key.source }) : t('None · variable {variable}', { variable: key.env })}
          actions={
            <button type="button" className="btn small" disabled title={KEYS_SOON}>
              <KeyRound size={14} /> {key.set ? t('Change the key') : t('Add a key')}
            </button>
          }
        />
      </ol>
      {action === 'pending' && mine.url && <DeviceLogin login={mine} busy={busy} onCancel={onCancel} />}
      {mine && ['failed', 'cancelled'].includes(mine.state) && (
        <p className="access-login-note">
          {mine.message}
          {mine.state === 'failed' &&
            ' ' + t('If OpenAI rejected the code, turn on device code sign-in in ChatGPT: Settings → Security.')}
        </p>
      )}
      {action === 'guide' && guide && provider.commands && (
        <ClaudeGuide
          command={signedIn ? provider.commands.logout : provider.commands.login}
          signingOut={signedIn}
          onClose={() => setGuide(false)}
        />
      )}
      <footer>
        <span className={'access-cli ' + (cli.installed ? 'on' : 'off')}>
          <Terminal size={14} aria-hidden="true" />
          {cli.installed
            ? `${cli.command} ${cli.version || ''}`.trim()
            : t('{command} · not in the server image', { command: cli.command })}
        </span>
        <details>
          <summary>{t('API key by hand')}</summary>
          <p>
            <Trans
              text={t('Set the variable {variable} of the service {service} in the Compose file and rebuild the container.')}
              values={{ variable: <code>{key.env}</code>, service: <code>tenetmap</code> }}
            />
          </p>
        </details>
      </footer>
    </article>
  );
}

export default function AgentAccessPage({ onMembers }) {
  const [status, setStatus] = useState(null);
  const [login, setLogin] = useState(null);
  const [error, setError] = useState('');
  const [loading, setLoading] = useState(false);
  const [busy, setBusy] = useState(false);
  const [, tick] = useState(0);
  const [confirmDialog, askToConfirm] = useConfirm();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [data, current] = await Promise.all([call('/api/agents'), call('/api/agents/login')]);
      setStatus(data);
      setLogin(current);
      setError('');
    } catch (e) {
      setError(e.message || t('Could not check the access of the agents.'));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    load();
    const timer = setInterval(() => tick((n) => n + 1), 15000);
    return () => clearInterval(timer);
  }, [load]);

  const pending = login?.state === 'pending';
  useEffect(() => {
    if (!pending) return undefined;
    const timer = setInterval(async () => {
      try {
        const current = await call('/api/agents/login');
        setLogin(current);
        if (current.state !== 'pending') load();
      } catch {
        // The next poll tries again.
      }
    }, 2000);
    return () => clearInterval(timer);
  }, [pending, load]);

  async function act(path, body, after) {
    setBusy(true);
    setError('');
    try {
      const data = await call(path, body);
      after?.(data);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }

  const providers = status?.providers || [];
  return (
    <section className="access-page" aria-busy={loading}>
      <div className="access-summary">
        <div>
          <h2>
            {status
              ? t('Agents ready: {ready} of {total}', { ready: readyCount(status), total: providers.length })
              : t('Checking the access…')}
          </h2>
          <p>
            {t('These sign-ins serve the Assistant in the app: on your request it adds tasks and prepares map changes for your review. It uses the subscription first and the API key when there is none.')}
          </p>
          <p>
            {t('Agents that work on tasks do not use these sign-ins: they connect over MCP with their own login, see the Members page.')}
            {' '}<button type="button" className="btn small" onClick={onMembers}>{t('Members')}</button>
          </p>
        </div>
        <div className="access-summary-actions">
          {status && <small>{checkedText(status.checked_at)}</small>}
          <button type="button" className="btn small" onClick={load} disabled={loading}>
            <RefreshCw size={14} className={loading ? 'access-spin' : ''} /> {t('Check again')}
          </button>
        </div>
      </div>

      <div className="access-note" role="note">
        <Info size={16} aria-hidden="true" />
        <p>
          {t(
            'The sign-in data stays in the Codex and Claude Code programs on the server. Tenetmap only checks whether it is active and never shows or saves the tokens.',
          )}
        </p>
      </div>

      {error && (
        <p className="access-error" role="alert">
          {error}
        </p>
      )}
      {status?.image === 'standalone' && (
        <p className="access-image">
          <Trans
            text={t('The server runs from the image without the agent programs. The Claude and Codex models need the {image} image: {command}')}
            values={{ image: <code>agents</code>, command: <code>{COMPOSE} up -d --build</code> }}
          />
        </p>
      )}

      <div className="access-grid">
        {providers.map((provider) => (
          <ProviderCard
            key={provider.id}
            provider={provider}
            login={login}
            busy={busy}
            onLogin={() => act('/api/agents/login', { provider: provider.id }, setLogin)}
            onCancel={() => act('/api/agents/login/cancel', {}, setLogin)}
            onRefresh={load}
            onLogout={async () => {
              const yes = await askToConfirm({
                title: t('Sign {name} out on the server?', { name: provider.name }),
                confirmLabel: t('Sign out'),
                danger: true,
              });
              if (yes) act('/api/agents/logout', { provider: provider.id }, setStatus);
            }}
          />
        ))}
      </div>

      <AgentUsage />
      {confirmDialog}
    </section>
  );
}
