import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { counts, describe, indexUnits, unbuiltList, unitStates, verificationList, LIVES, VERIFICATIONS } from '../src/system.mjs';

const read = (path) => JSON.parse(fs.readFileSync(new URL(path, import.meta.url), 'utf8'));

// The table of the two states is one file for the server and for the views: internal/store/unitstate_test.go reads
// the same rows for internal/store/unitstate.go.
test('the two states of an element follow the table the server follows', () => {
  const table = read('../internal/store/testdata/unit-states.json');
  assert.ok(table.length >= 30);
  for (const row of table) {
    assert.deepEqual(unitStates(row.kind, row.item, row.above), { life: row.life, verification: row.verification },
      row.why + ': ' + row.kind + ' ' + JSON.stringify(row.item) + (row.above ? ' under ' + row.above : ''));
  }
  assert.deepEqual(unitStates('step', undefined), { life: 'live', verification: 'unanchored' }, 'a missing element reads as an empty one');
  for (const row of table) {
    assert.ok(row.life === null || LIVES.includes(row.life), row.why);
    assert.ok(row.verification === null || VERIFICATIONS.includes(row.verification), row.why);
  }
});

// The states of an element depend on the elements above it, and the server and the views walk their own trees: both
// index one small model (internal/store/unitstate_test.go reads the same file) and have to give the same states.
test('the states of elements in their places are the ones the server gives', () => {
  const { model, states } = read('../internal/store/testdata/unit-states-tree.json');
  const ix = indexUnits(model);
  const addresses = Object.keys(states);
  assert.ok(addresses.length >= 25);
  for (const address of addresses) {
    const d = describe(ix, address);
    assert.ok(d, address + ' is in the model');
    assert.deepEqual([d.life, d.verification], states[address], address);
  }
  // The two lists of the verification page hold every element but someone else's systems, each in one of them.
  const waiting = verificationList(ix).map((e) => e.address);
  const unbuilt = unbuiltList(ix).map((e) => e.address);
  const inCode = addresses.filter((a) => states[a][1] !== null);
  const notBuilt = addresses.filter((a) => ['idea', 'planned', 'retired'].includes(states[a][0]));
  assert.deepEqual([...waiting].sort(), [...inCode].sort());
  assert.deepEqual([...unbuilt].sort(), [...notBuilt].sort());
  assert.deepEqual(addresses.filter((a) => !waiting.includes(a) && !unbuilt.includes(a)), ['u-ext']);
});

test('planned functions of Tenetmap are planned with their steps and do not wait for a check', () => {
  const ix = indexUnits(read('../internal/store/testdata/units-tenetmap.json'));
  for (const address of ['f-cli-scan', 'k-cli-scan-1', 'k-cli-scan-4', 'f-srv-http-wiki', 'k-srv-http-wiki-3']) {
    const d = describe(ix, address);
    assert.equal(d.life, 'planned', address);
    assert.equal(d.verification, null, address);
  }
  const waiting = verificationList(ix);
  const unbuilt = unbuiltList(ix);
  assert.ok(!waiting.some((e) => /^[fk]-(cli-scan|srv-http-wiki)/.test(e.address)), 'the verification list leaves them out');
  assert.deepEqual(unbuilt.filter((e) => e.kind === 'function').map((e) => e.address).sort(), ['f-cli-scan', 'f-srv-http-wiki']);
  assert.equal(unbuilt.filter((e) => /^k-(cli-scan|srv-http-wiki)-/.test(e.address)).length, 7, 'their seven steps');
  assert.ok(unbuilt.every((e) => !e.verification));
  // The menu counts what waits for a check: nothing planned, nothing confirmed.
  assert.equal(counts(ix).unverified, waiting.filter((e) => e.verification !== 'confirmed').length);
  const stated = ix.services.filter((s) => s.k !== 'zewn').length + ix.services.flatMap((s) => s.procs || []).flatMap((p) => p.threads || []).length +
    ix.functions.length + ix.functions.flatMap((f) => f.steps || []).length + ix.sync.length + ix.exchanges.length + ix.scenarios.length;
  assert.equal(waiting.length + unbuilt.length, stated, 'every element with states is in one of the two lists');
  // A function confirmed in the code with its own place; a step said to be in the code without one.
  assert.equal(describe(ix, 'f-srv-http-claim').verification, 'confirmed');
  const loose = waiting.find((e) => e.kind === 'step' && e.v === 'kod');
  assert.equal(loose.verification, 'unanchored', 'a step without its own reference is not confirmed');
  // The least certain come first.
  const ranks = waiting.map((e) => VERIFICATIONS.indexOf(e.verification));
  assert.deepEqual(ranks, [...ranks].sort((a, b) => a - b));
});

test('a life state of its own wins over the element above and over v', () => {
  const model = read('../internal/store/testdata/units-tenetmap.json');
  const scan = model.functions.find((f) => f.id === 'cli-scan');
  scan.life = 'building';
  scan.steps[0].life = 'planned';
  const ix = indexUnits(model);
  assert.deepEqual([describe(ix, 'f-cli-scan').life, describe(ix, 'f-cli-scan').verification], ['building', 'not_in_code']);
  assert.equal(describe(ix, 'k-cli-scan-1').life, 'planned');
  assert.deepEqual([describe(ix, 'k-cli-scan-2').life, describe(ix, 'k-cli-scan-2').verification], ['live', 'unanchored']);
  // A whole service that is retired takes its threads, functions and steps with it.
  model.services.find((s) => s.id === 'hdr').life = 'retired';
  const retired = indexUnits(model);
  const below = unbuiltList(retired).filter((e) => e.service === 'hdr' || e.address === 'u-hdr');
  assert.ok(below.length > 5 && below.every((e) => e.life === 'retired'), 'everything under a retired service is retired');
});
