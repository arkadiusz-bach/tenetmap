import test from 'node:test';
import assert from 'node:assert/strict';
import {
  activeMethod,
  checkedText,
  clockText,
  loginAction,
  providerState,
  readyCount,
  stateDetail,
} from '../src/agentAccess.mjs';

const base = {
  name: 'Claude',
  plan: 'Claude Pro or Max',
  cli: { command: 'claude', installed: true, version: '2.1' },
  subscription: { signed_in: false, source: null },
  api_key: { set: false, env: 'ANTHROPIC_API_KEY', source: null },
};
const withKey = { ...base, api_key: { ...base.api_key, set: true } };
const signedIn = { ...withKey, subscription: { signed_in: true, source: 'claude auth status', plan: 'max' } };
const noCli = { ...signedIn, cli: { ...base.cli, installed: false } };

test('subscription wins over the API key, the key is the fallback', () => {
  assert.equal(providerState(signedIn), 'ready');
  assert.equal(activeMethod(signedIn), 'subscription');
  assert.equal(providerState(withKey), 'fallback');
  assert.equal(activeMethod(withKey), 'api_key');
  assert.equal(providerState(base), 'signed_out');
  assert.equal(activeMethod(base), null);
});

test('without the CLI nothing is usable, even with a stored login', () => {
  assert.equal(providerState(noCli), 'no_cli');
  assert.equal(activeMethod(noCli), null);
  assert.match(stateDetail(noCli), /agents image/);
  assert.equal(providerState(undefined), 'no_cli');
});

test('details name the plan or the key variable', () => {
  assert.match(stateDetail(signedIn), /Claude Pro or Max/);
  assert.match(stateDetail(withKey), /ANTHROPIC_API_KEY/);
});

test('readyCount counts providers the panel can reach', () => {
  assert.equal(readyCount({ providers: [signedIn, withKey, base, noCli] }), 2);
  assert.equal(readyCount(null), 0);
});

test('checkedText', () => {
  const now = 1_000_000_000;
  assert.equal(checkedText(now / 1000, now), 'checked a moment ago');
  assert.equal(checkedText(now / 1000 - 30, now), 'checked 30 s ago');
  assert.equal(checkedText(now / 1000 - 300, now), 'checked 5 min ago');
  assert.equal(checkedText(0, now), '');
});

test('only Codex signs in from the app, Claude gets a guide', () => {
  const codex = { ...base, id: 'openai', cli: { ...base.cli, command: 'codex' } };
  assert.equal(loginAction({ ...signedIn, id: 'claude' }), 'guide');
  assert.equal(loginAction({ ...base, id: 'claude' }), 'guide');
  assert.equal(loginAction(codex), 'login');
  assert.equal(loginAction({ ...codex, subscription: { signed_in: true } }), 'logout');
  assert.equal(loginAction({ ...codex, cli: { installed: false } }), 'unavailable');
  assert.equal(loginAction(codex, { provider: 'openai', state: 'pending' }), 'pending');
  assert.equal(loginAction(codex, { provider: 'openai', state: 'failed' }), 'login');
});

test('clockText', () => {
  const at = new Date(2026, 11, 4, 9, 5).getTime() / 1000;
  assert.equal(clockText(at), '09:05');
  assert.equal(clockText(null), '');
});
