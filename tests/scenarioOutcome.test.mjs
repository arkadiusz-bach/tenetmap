import test from 'node:test';
import assert from 'node:assert/strict';
import { outcomeContext } from '../src/scenarioOutcome.mjs';
import { indexUnits } from '../src/system.mjs';

const ix = indexUnits({
  functions: [
    { id: 'check', svc: 'client', steps: [{ id: 'k-compare', n: 'Check the local build' }] },
    { id: 'config', svc: 'api', steps: [{ id: 'k-send', n: 'Return the configuration' }] },
  ],
});

test('a branch can trace a decision and its input across service boundaries', () => {
  const result = outcomeContext(ix, {
    cause: 'k-compare', sources: [{ field: 'min_build', step: 'k-send' }],
    evidence: { test: 'TestOldBuild', revision: 'build-104', result: 'failed' },
  });
  assert.equal(result.cause.address, 'k-compare');
  assert.equal(result.cause.service, 'client');
  assert.equal(result.sources[0].field, 'min_build');
  assert.equal(result.sources[0].producer.service, 'api');
  assert.deepEqual(result.evidence, { test: 'TestOldBuild', revision: 'build-104', result: 'failed' });
});

test('a missing run stays unknown, and malformed optional fields in older maps can be read', () => {
  assert.deepEqual(outcomeContext(ix), { cause: null, sources: [], evidence: null });
  assert.deepEqual(outcomeContext(ix, {
    cause: 'k-removed', sources: [null, { step: 'k-send', field: false }, { field: 'x', step: 'k-gone' }],
    evidence: { test: 'A proposed check', result: {}, revision: null },
  }), { cause: null, sources: [], evidence: { test: 'A proposed check', result: '', revision: '' } });
});
