import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { KEPT_ROUTES, mapAddress, mapTarget } from '../src/systemSection.mjs';
import { hasScenarioMap } from '../src/scenarioMap.mjs';

const units = {
  services: [{ id: 'api' }, { id: 'api-gw' }, { id: 'web' }],
  functions: [{ id: 'api-zapis', svc: 'api', steps: [{ id: 'k-api-zapis-1' }] }],
  scenarios: [{ id: 'koszyk', steps: [{ a: 'web', b: 'api', l: 'x' }] }, { id: 'stary', execution: [] }],
};

test('the kept pages of the old System view stay pages of their own', () => {
  assert.deepEqual(KEPT_ROUTES, ['assumptions', 'verification', 'proposals', 'history', 'features']);
  for (const route of KEPT_ROUTES) assert.equal(mapTarget(route, units), null, route);
});

test('an old address of Architecture opens the map where it pointed', () => {
  for (const route of ['overview', 'services', 'relations', 'scenarios', 'x-1', 's-1'])
    assert.deepEqual(mapTarget(route, units), {}, route);
  assert.deepEqual(mapTarget('w-koszyk', units), { scenario: 'koszyk' });
  assert.deepEqual(mapTarget('w-stary', units), {}, 'a scenario without steps is not on the map');
  assert.deepEqual(mapTarget('u-api', units), { el: 'api', level: 'containers' });
  assert.deepEqual(mapTarget('u-api/repo', units), { el: 'api', level: 'containers' });
  assert.deepEqual(mapTarget('u-nic', units), {});
  assert.deepEqual(mapTarget('t-api-gw-main', units), { el: 'api-gw', level: 'containers' }, 'the longest service id');
  assert.deepEqual(mapTarget('p-web-1', units), { el: 'web', level: 'containers' });
  assert.deepEqual(mapTarget('f-api-zapis', units), { el: 'api', level: 'containers' });
  assert.deepEqual(mapTarget('k-api-zapis-1', units), { el: 'api', level: 'containers' });
  assert.deepEqual(mapTarget('k-api-zapis-9', units), { el: 'api', level: 'containers' });
});

test('the address of the map keeps the project and the task and drops the hash and the rest', () => {
  assert.equal(mapAddress('?project=p&page=system&scenario=old&task=T-1', { el: 'api', level: 'containers' }),
    '?project=p&page=system&task=T-1&el=api&level=containers');
  assert.equal(mapAddress('?project=p&page=system', {}), '?project=p&page=system');
});

test('the System menu opens the map in place of Architecture for a model the map draws, and the app has no scenario-map page', () => {
  assert.equal(hasScenarioMap(units), true);
  const nav = readFileSync(new URL('../src/SystemPage.jsx', import.meta.url), 'utf8');
  // the tree of Architecture and Relations leave the menu when the map shows; Knowledge and changes stay
  assert.match(nav, /const map = hasScenarioMap\(data\?\.units\);/);
  assert.match(nav, /\{!map && data && rows\.length > 0 && \(/);
  assert.match(nav, /\{!map && item\('relations'/);
  assert.doesNotMatch(nav, /t\('Architecture'\)/);
  const app = readFileSync(new URL('../src/app.jsx', import.meta.url), 'utf8');
  assert.doesNotMatch(app, /'scenario-map'/);
  assert.match(app, /<SystemSection /);
});
