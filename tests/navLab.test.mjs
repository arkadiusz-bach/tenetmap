import test from 'node:test';
import assert from 'node:assert/strict';
import { indexUnits } from '../src/system.mjs';
import { navLevels, navParent, navTree } from '../src/navLab.mjs';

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
