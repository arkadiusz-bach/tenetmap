import test from 'node:test';
import assert from 'node:assert/strict';
import { formatCost, formatDuration, formatTokens, runState, whenText } from '../src/agentUsage.mjs';

test('tokens', () => {
  assert.equal(formatTokens(0), '0');
  assert.equal(formatTokens(950), '950');
  assert.equal(formatTokens(1234), '1.2K');
  assert.equal(formatTokens(45678), '46K');
  assert.equal(formatTokens(2_500_000), '2.5M');
  // Polish puts a no-break space before the unit.
  const polish = [1234, 45678, 2_500_000].map((n) => formatTokens(n, 'pl').replaceAll('\u00a0', ' '));
  assert.deepEqual(polish, ['1,2 tys.', '46 tys.', '2,5 mln']);
});

test('durations and cost', () => {
  assert.equal(formatDuration(42), '42 s');
  assert.equal(formatDuration(65), '1 min 05 s');
  assert.equal(formatDuration(3720), '1 h 02 min');
  assert.equal(formatCost(null), '');
  assert.equal(formatCost(0.004), '<0.01 USD');
  assert.equal(formatCost(1.5), '1.50 USD');
  assert.equal(formatCost(0.004, 'pl'), '<0,01 USD');
  assert.equal(formatCost(1.5, 'pl'), '1,50 USD');
});

test('when a run started', () => {
  const now = new Date(2026, 11, 4, 18, 0).getTime();
  const at = (d, h, m) => new Date(2026, 11, d, h, m).getTime() / 1000;
  assert.equal(whenText(at(4, 9, 5), now), 'today 09:05');
  assert.equal(whenText(at(3, 23, 59), now), 'yesterday 23:59');
  assert.equal(whenText(at(1, 7, 0), now), 'Dec 1 07:00');
  assert.equal(whenText(at(1, 7, 0), now, 'pl'), '1 gru 07:00');
});

test('run states', () => {
  assert.equal(runState('done').label, 'Finished');
  assert.equal(runState('weird').label, 'weird');
});
