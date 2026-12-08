import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import { describe, indexUnits, unitItem, LIVES } from '../src/system.mjs';
import { formValues, missingField, newScenarioFields, newScenarioRequest, unitChange, unitForm } from '../src/systemEdit.mjs';

const model = () => JSON.parse(fs.readFileSync(new URL('../internal/store/testdata/units-tenetmap.json', import.meta.url), 'utf8'));

test('every kind of element of the System has its form, with the states at the end', () => {
  const keys = (kind) => unitForm(kind).map((f) => f.key);
  assert.deepEqual(keys('service'), ['n', 'sh', 'tech', 'run', 'where', 'life', 'v', 'ref']);
  assert.deepEqual(keys('thread'), ['n', 'd', 'note', 'life', 'v', 'ref']);
  assert.deepEqual(keys('function'), ['n', 'entry', 'goal', 'life', 'v', 'ref']);
  assert.deepEqual(keys('step'), ['n', 'd', 'dec', 'life', 'v', 'ref']);
  assert.deepEqual(keys('exchange'), ['pr', 'w', 'life', 'v', 'ref']);
  assert.deepEqual(keys('meeting'), ['k', 't', 'life', 'v', 'ref']);
  assert.deepEqual(keys('scenario'), ['n', 'entry', 'goal', 'alternative', 'd', 'life', 'v', 'ref']);
  assert.deepEqual(unitForm('process'), [], 'a kind without a form');
  // The name is required where the server refuses an element without one; an exchange and a meeting point have none.
  for (const kind of ['service', 'thread', 'function', 'step', 'scenario']) assert.equal(unitForm(kind)[0].required, true, kind);
  for (const kind of ['exchange', 'meeting']) assert.ok(unitForm(kind).every((f) => !f.required), kind);
  const life = unitForm('step').find((f) => f.key === 'life');
  assert.deepEqual(life.choices, ['', ...LIVES]);
  assert.deepEqual(unitForm('step').find((f) => f.key === 'v').choices, ['', 'kod', 'plan', 'zal', 'brak']);
  // The model holds no line numbers: a place in the code is a file and a symbol, and the form says so.
  for (const kind of ['service', 'thread', 'function', 'step', 'exchange', 'meeting', 'scenario']) {
    const ref = unitForm(kind).find((f) => f.key === 'ref');
    assert.match(ref.label, /path:symbol/, kind);
    assert.match(ref.hint, /without a line number/, kind);
    assert.doesNotMatch(ref.label + ref.hint, /file:line/, kind);
  }
  // No form touches what an element consists of or where it stands.
  for (const kind of ['service', 'thread', 'function', 'step', 'exchange', 'meeting', 'scenario'])
    for (const key of keys(kind)) assert.ok(!['id', 'procs', 'threads', 'f', 'steps', 'svc', 'th', 'a', 'b', 'seq', 'as', 'm', 'lanes'].includes(key), kind + '.' + key);
});

test('an address gives the element as the model keeps it, for every kind the views show', () => {
  const ix = indexUnits(model());
  const kinds = { 'u-srv': 'service', 't-srv-main': 'thread', 'f-srv-http-claim': 'function', 'k-srv-http-claim-2': 'step', 'x-owner-web': 'exchange', 's-s5': 'meeting', 'w-sesja': 'scenario' };
  for (const [address, kind] of Object.entries(kinds)) {
    const found = unitItem(ix, address);
    assert.equal(found?.kind, kind, address);
    // The same element the views describe: its name or text is the one of the model.
    const d = describe(ix, address);
    assert.ok(d, address);
    if (found.item.n) assert.equal(d.title, found.item.n, address);
  }
  assert.equal(unitItem(ix, 'k-srv-http-claim-2').item, ix.fn.get('srv-http-claim').steps[1], 'the step itself, not a copy');
  assert.equal(unitItem(ix, 't-srv-main').item.id, 'main');
  for (const address of ['', 'overview', 'u-none', 't-srv-none', 'f-none', 'k-none-1', 'x-none', 's-none', 'w-none', 'p-srv-serve', 'as:u-srv:1'])
    assert.equal(unitItem(ix, address), null, address);
});

test('the form starts from the fields of the element, as texts', () => {
  const ix = indexUnits(model());
  const { kind, item } = unitItem(ix, 'f-srv-http-claim');
  const values = formValues(kind, item);
  assert.deepEqual(Object.keys(values), ['n', 'entry', 'goal', 'life', 'v', 'ref']);
  assert.equal(values.n, item.n);
  assert.equal(values.entry, item.entry);
  assert.equal(values.life, '', 'no life state of its own');
  assert.equal(values.v, 'kod');
  // A field that is no text in the model shows empty, and stays out of the change unless the owner writes it.
  assert.equal(formValues('step', { n: 'A', d: 7, dec: null }).d, '');
  assert.deepEqual(unitChange('k-a-1', 'step', { n: 'A', d: 7 }, formValues('step', { n: 'A', d: 7 })), { operations: [], fields: [] });
  assert.deepEqual(formValues('step', undefined), { n: '', d: '', dec: '', life: '', v: '', ref: '' });
});

test('a change sends only the fields that differ, an emptied one as null', () => {
  const ix = indexUnits(model());
  const step = unitItem(ix, 'k-srv-http-claim-2');
  const same = formValues(step.kind, step.item);
  assert.deepEqual(unitChange('k-srv-http-claim-2', step.kind, step.item, same), { operations: [], fields: [] }, 'nothing changed');
  // The owner corrects the description of a step: one update with one field, well under 2,000 characters.
  const fixed = unitChange('k-srv-http-claim-2', step.kind, step.item, { ...same, d: '  ' + same.d + ' Poprawka.  ' });
  assert.deepEqual(fixed.operations, [{ op: 'update', address: 'k-srv-http-claim-2', values: { d: same.d + ' Poprawka.' } }]);
  assert.equal(fixed.fields.length, 1);
  assert.ok(JSON.stringify(fixed.operations).length < 2000);
  // The entry of a function and its states, in the order of the form.
  const f = unitItem(ix, 'f-srv-http-claim');
  const changed = unitChange('f-srv-http-claim', f.kind, f.item, { ...formValues(f.kind, f.item), entry: 'tool claim_task', life: 'building', v: 'plan', ref: '' });
  assert.deepEqual(changed.operations, [{ op: 'update', address: 'f-srv-http-claim', values: { entry: 'tool claim_task', life: 'building', v: 'plan', ref: null } }]);
  assert.equal(changed.fields.length, 4);
  // Blanks around a text are no change, and a text of blanks only empties the field.
  assert.deepEqual(unitChange('k-a-1', 'step', { n: 'A', d: 'Text.' }, { n: ' A ', d: 'Text.\n' }).operations, []);
  assert.deepEqual(unitChange('k-a-1', 'step', { n: 'A', d: 'Text.' }, { n: 'A', d: '   ' }).operations, [{ op: 'update', address: 'k-a-1', values: { d: null } }]);
  // Lines inside a text stay.
  assert.deepEqual(unitChange('k-a-1', 'step', { n: 'A' }, { n: 'A', d: 'One.\n\nTwo.' }).operations[0].values, { d: 'One.\n\nTwo.' });
  // A value the form does not hold (a field of another kind) is not sent.
  assert.deepEqual(unitChange('x-a-b', 'exchange', { pr: 'HTTP' }, { pr: 'HTTP', n: 'Name', steps: [] }).operations, []);
});

test('the form names the required field it misses', () => {
  assert.equal(missingField('step', { n: '  ', d: 'x' })?.key, 'n');
  assert.equal(missingField('step', { n: 'A' }), null);
  assert.equal(missingField('exchange', {}), null);
});

test('a scenario can be proposed before there are services, with a trigger and an observable outcome', () => {
  const values = { n: ' Join ', entry: 'Click Join', goal: ' Joined ', alternative: ' ', life: 'planned' };
  const fields = newScenarioFields();
  for (const key of ['n', 'entry', 'goal']) {
    assert.equal(missingField('scenario', { ...values, [key]: ' ' }, fields)?.key, key);
  }
  assert.equal(missingField('scenario', values, fields), null);
  const unit = { n: 'Join', entry: 'Click Join', goal: 'Joined', life: 'planned' };
  const ready = newScenarioRequest('join', values, 8, false);
  assert.equal(ready.body.expected_revision, 8);
  assert.deepEqual(ready.body.operations, [{ op: 'add', address: 'w-join', values: unit }]);
  const first = newScenarioRequest('join', values, 0, true);
  assert.equal(first.method, 'PUT');
  assert.deepEqual(first.body.units, { scenarios: [{ id: 'join', ...unit }] });
  assert.ok(!('approve' in first.body));
});

test('documenting existing behavior records no claim of verification and can be extended without replacing the sequence', () => {
  const fields = { n: 'Join', entry: 'Click Join', goal: 'Joined', alternative: 'Already a member', life: 'live' };
  const operation = newScenarioRequest('join', fields, 8, false).body.operations[0];
  assert.deepEqual(operation.values, fields);
  const existing = { n: 'Join', m: [['person', 'app', 'join', 'join', 1]], details: { 'k-join-1': [] } };
  const changes = unitChange('w-join', 'scenario', existing, { ...formValues('scenario', existing), goal: 'Joined' }).operations;
  assert.deepEqual(changes, [{ op: 'update', address: 'w-join', values: { goal: 'Joined' } }]);
});
