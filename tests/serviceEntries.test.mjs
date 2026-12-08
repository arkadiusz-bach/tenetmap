import assert from 'node:assert/strict';
import test from 'node:test';
import { childrenOf, describe, indexUnits, meetingEnds, routeOf, unitParents } from '../src/system.mjs';
import { diagramLevel, navLevels, navParent } from '../src/systemTree.mjs';

const ix = indexUnits({
  services: [
    { id: 'api', n: 'API', k: 'usluga', procs: [
      { id: 'front', n: 'Front', threads: [{ id: 'main', n: 'API main', f: ['get'] }] },
    ] },
    { id: 'my-worker', n: 'Worker', k: 'usluga', procs: [
      { id: 'listen', n: 'Listener', threads: [{ id: 'main', n: 'Worker main', f: ['consume'] }] },
      { id: 'compute', n: 'Compute', threads: [{ id: 'pool', n: 'Worker pool', f: ['run'] }] },
    ] },
  ],
  functions: [
    { id: 'get', svc: 'api', th: 'main' }, { id: 'consume', svc: 'my-worker', th: 'main' },
    { id: 'run', svc: 'my-worker', th: 'pool', steps: [{ n: 'Run', id: 'k-run' }] },
  ],
  sync: [
    { id: 'work', a: ['main', 'consume'], b: ['pool', 'run'] },
    { id: 'cross', a: ['main', 'get'], b: ['main', 'consume'] },
    { id: 'missing', a: ['main', 'absent'], b: ['pool', 'run'] },
  ],
});

test('both functions determine where threads meet even when different services name a thread main', () => {
  const y = describe(ix, 's-work');
  assert.equal(y.service, 'my-worker');
  assert.equal(y.title, 'Worker main ↔ Worker pool');
  assert.deepEqual(meetingEnds(ix, y.meeting).map((f) => f.id), ['consume', 'run']);
  const cross = describe(ix, 's-cross');
  assert.equal(cross.open, null);
  assert.deepEqual(cross.ends.map((f) => f.svc), ['api', 'my-worker']);
  assert.equal(describe(ix, 's-missing').open, null);
});

test('process links and thread links open the right diagram in a service with several processes', () => {
  const process = 'p-my-worker-compute';
  assert.equal(routeOf('#' + process), process);
  assert.equal(describe(ix, process).title, 'Compute');
  assert.equal(describe(ix, 'p-my-worker-absent'), null);
  assert.equal(diagramLevel(ix, 't-my-worker-pool'), process);
  assert.equal(navParent(ix, process), 'u-my-worker');
  assert.deepEqual(navLevels(ix, 'k-run').map((l) => l.address), ['overview', 'u-my-worker', process, 'f-run', 'k-run']);
  assert.deepEqual(childrenOf(ix, 'u-my-worker'), ['p-my-worker-listen', process]);
  assert.deepEqual(childrenOf(ix, process), ['t-my-worker-pool']);
  assert.deepEqual(unitParents(ix, 'k-run'), ['f-run', 't-my-worker-pool', process, 'u-my-worker']);
  assert.equal(diagramLevel(ix, 't-api-main'), 'u-api');
});
