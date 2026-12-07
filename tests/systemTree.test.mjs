import test from 'node:test';
import assert from 'node:assert/strict';
import { indexUnits } from '../src/system.mjs';
import { navLevels, navParent, navTree } from '../src/systemTree.mjs';

const ix = indexUnits({
  services: [
    { id: 'ext', n: 'Bank', k: 'zewn' },
    { id: 'srv', n: 'Server', k: 'usluga', procs: [{ id: 'p', n: 'Process', threads: [{ id: 'main', n: 'Main', f: ['login'] }] }] },
  ],
  functions: [{ id: 'login', svc: 'srv', th: 'main', n: 'Log in', steps: [{ n: 'Read the form' }, { n: 'Check the password', v: 'kod' }] }],
});

test('the levels of a step lead from the overview through its service and function', () => {
  assert.deepEqual(navLevels(ix, 'k-login-2').map((l) => l.address), ['overview', 'u-srv', 'f-login', 'k-login-2']);
  assert.equal(navParent(ix, 'k-login-2'), 'f-login');
  assert.equal(navParent(ix, 'f-login'), 'u-srv');
  assert.equal(navParent(ix, 'u-srv'), 'overview');
  assert.equal(navParent(ix, 'overview'), null);
});

test('the tree puts programs first and lists their threads, functions and steps', () => {
  const tree = navTree(ix);
  assert.deepEqual(tree.map((s) => s.address), ['u-srv', 'u-ext']);
  assert.equal(tree[0].functions, 1);
  assert.deepEqual(tree[0].threads[0].functions[0].steps.map((s) => [s.address, s.v]), [['k-login-1', 'zal'], ['k-login-2', 'kod']]);
  assert.equal(tree[1].external, true);
});

test('the preview shows only over a block and goes over empty canvas or the mark that goes inside', async () => {
  const { peekAddress } = await import('../src/systemTree.mjs');
  const el = (a, enter = false) => ({
    closest: (sel) => (sel === '.sys-enter' ? (enter ? {} : null) : a ? { dataset: { a } } : null),
  });
  assert.equal(peekAddress(el('f-x')), 'f-x');
  assert.equal(peekAddress(el('k-f-x-1')), 'k-f-x-1');
  assert.equal(peekAddress(el('u-srv')), 'u-srv');
  assert.equal(peekAddress(el(null)), null);
  assert.equal(peekAddress(el('t-a')), null);
  assert.equal(peekAddress(el('f-x', true)), null);
  assert.equal(peekAddress(null), null);
  assert.equal(peekAddress({}), null);
});
