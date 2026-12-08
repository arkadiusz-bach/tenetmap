import test from 'node:test';
import assert from 'node:assert/strict';
import { REQUEST_TIMEOUT, createRequests } from '../src/shell/requests.mjs';

test('a request waits for a receiver and is taken once', () => {
  const requests = createRequests();
  let taken = 0;
  requests.send();
  requests.send();
  const stop = requests.receive(() => taken++);
  assert.equal(taken, 1);
  requests.send();
  assert.equal(taken, 2);
  stop();
  requests.send();
  assert.equal(taken, 2);
  requests.receive(() => taken++);
  assert.equal(taken, 3);
});

test('without a request a new receiver gets nothing', () => {
  const requests = createRequests();
  let taken = 0;
  requests.receive(() => taken++);
  assert.equal(taken, 0);
});

test('with two receivers only one takes a request', () => {
  const requests = createRequests();
  const taken = [];
  requests.receive(() => taken.push('a'));
  requests.receive(() => taken.push('b'));
  requests.send();
  assert.deepEqual(taken, ['a']);
});

test('a request nobody takes in time is dropped', () => {
  let clock = 0;
  const requests = createRequests({ now: () => clock });
  let taken = 0;
  requests.send();
  clock = REQUEST_TIMEOUT;
  const stop = requests.receive(() => taken++);
  assert.equal(taken, 1, 'taken just in time');
  stop();
  requests.send();
  clock += REQUEST_TIMEOUT + 1;
  requests.receive(() => taken++);
  assert.equal(taken, 1, 'too late: a board that opens much later does not open its form');
  requests.send();
  assert.equal(taken, 2, 'a fresh request still works');
  assert.ok(REQUEST_TIMEOUT >= 2000 && REQUEST_TIMEOUT <= 10000);
});
