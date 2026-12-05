// How the agent access page reads the server's provider status (GET /api/agents).
// Pure functions so they can be tested without a browser.
import { t } from './i18n.mjs';

export const STATE = {
  ready: { tone: 'ok', label: t('Connected') },
  fallback: { tone: 'ok', label: t('API key') },
  signed_out: { tone: 'warn', label: t('Signed out') },
  no_cli: { tone: 'off', label: t('No program') },
};

// Which way the panel would reach the provider right now. The CLI prefers its own
// subscription login and falls back to the API key, so the page shows the same order.
export function providerState(provider) {
  if (!provider?.cli?.installed) return 'no_cli';
  if (provider.subscription?.signed_in) return 'ready';
  if (provider.api_key?.set) return 'fallback';
  return 'signed_out';
}

export function activeMethod(provider) {
  const state = providerState(provider);
  if (state === 'ready') return 'subscription';
  if (state === 'fallback') return 'api_key';
  return null;
}

export function stateDetail(provider) {
  const state = providerState(provider);
  if (state === 'no_cli')
    return t('The server has no {command} program. Run the agents image to use {name}.', {
      command: provider.cli.command,
      name: provider.name,
    });
  if (state === 'ready') return t('The Assistant uses the {plan} subscription.', { plan: provider.plan });
  if (state === 'fallback')
    return t('No subscription sign-in. The Assistant uses the {variable} key.', { variable: provider.api_key.env });
  return t('The program is installed but has neither a sign-in nor an API key.');
}

export function readyCount(status) {
  return (status?.providers || []).filter((p) => activeMethod(p)).length;
}

export function checkedText(seconds, now = Date.now()) {
  if (!seconds) return '';
  const diff = Math.max(0, Math.round(now / 1000 - seconds));
  if (diff < 10) return t('checked a moment ago');
  if (diff < 60) return t('checked {seconds} s ago', { seconds: diff });
  const minutes = Math.round(diff / 60);
  return minutes < 60 ? t('checked {minutes} min ago', { minutes }) : t('checked over an hour ago');
}

// Only Codex signs in from the app (OpenAI allows it for third-party tools).
// Claude is signed in by the owner directly in Claude Code; the app only detects it.
export const APP_LOGIN = new Set(['openai']);

export function loginAction(provider, login) {
  if (!APP_LOGIN.has(provider?.id)) return 'guide';
  if (!provider.cli?.installed) return 'unavailable';
  if (login?.provider === provider.id && login.state === 'pending') return 'pending';
  return provider.subscription?.signed_in ? 'logout' : 'login';
}

export function clockText(seconds) {
  if (!seconds) return '';
  const date = new Date(seconds * 1000);
  return `${String(date.getHours()).padStart(2, '0')}:${String(date.getMinutes()).padStart(2, '0')}`;
}
