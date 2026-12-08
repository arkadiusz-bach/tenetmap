import test from 'node:test';
import assert from 'node:assert/strict';
import { decodeStored, encodeStored, loadStored, saveStored } from '../src/stored.mjs';

// A storage like the browser's, kept in a Map.
function memory(entries = {}) {
  const data = new Map(Object.entries(entries));
  return {
    data,
    getItem: (key) => (data.has(key) ? data.get(key) : null),
    setItem: (key, value) => data.set(key, String(value)),
  };
}

// A storage the browser refuses, as in a private window or with site data blocked.
const refused = {
  getItem() {
    throw new Error('SecurityError');
  },
  setItem() {
    throw new Error('QuotaExceededError');
  },
};

test('values come back as they were saved, objects and false included', () => {
  const saved = [[false, true], [true, false], [0, 1], [12, 1], ['list', 'board'], ['', 'board'], [[], [1]],
    [[{ name: 'Mine', quick: 'mine' }], []], [{ work: true }, {}]];
  for (const [value, initial] of saved) assert.deepEqual(decodeStored(encodeStored(value), initial), value);
});

test('the plain values of older versions are still read', () => {
  assert.equal(decodeStored('false', true), false);
  assert.equal(decodeStored('true', false), true);
  assert.equal(decodeStored('list', 'board'), 'list');
  assert.equal(decodeStored('owner', ''), 'owner');
  // A word an older version saved for a text setting stays a word, even when it reads as JSON.
  assert.equal(decodeStored('true', 'auto'), 'true');
});

test('an unreadable value or one of another kind gives the default', () => {
  assert.deepEqual(decodeStored('[object Object]', []), []);
  assert.deepEqual(decodeStored('{"name":', []), []);
  assert.deepEqual(decodeStored('5', []), []);
  assert.deepEqual(decodeStored('null', {}), {});
  assert.deepEqual(decodeStored('[1,2]', {}), {});
  assert.deepEqual(decodeStored('{"a":1}', 'board'), 'board');
  assert.equal(decodeStored('"open"', false), false);
  assert.equal(decodeStored(null, 'auto'), 'auto');
  assert.equal(decodeStored(undefined, 'auto'), 'auto');
});

test('without a default of its own any readable value is taken', () => {
  assert.deepEqual(decodeStored('{"a":1}', null), { a: 1 });
  assert.equal(decodeStored('word', undefined), 'word');
});

test('nothing to save is saved as null', () => {
  assert.equal(encodeStored(undefined), 'null');
  assert.equal(encodeStored(null), 'null');
});

test('reading and writing go through the storage and survive a refusing one', () => {
  const storage = memory({ 'board.views': '[object Object]', 'board.compact': 'false' });
  assert.deepEqual(loadStored('board.views', [], storage), []);
  assert.equal(loadStored('board.compact', true, storage), false);
  assert.equal(loadStored('board.missing', 'auto', storage), 'auto');
  saveStored('board.views', [{ name: 'Mine' }], storage);
  assert.equal(storage.data.get('board.views'), '[{"name":"Mine"}]');
  assert.deepEqual(loadStored('board.views', [], storage), [{ name: 'Mine' }]);
  assert.equal(loadStored('board.views', 'x', refused), 'x');
  assert.doesNotThrow(() => saveStored('board.views', [], refused));
});
