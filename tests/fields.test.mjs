import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { ESTIMATES, cycleTitle, estimateChoices } from '../src/tasks/fields.mjs';

// The fields of a task that the Tasks page, the task window and the history name alike (src/tasks/fields.mjs).
const read = (path) => readFileSync(new URL('../src/' + path, import.meta.url), 'utf8');

test('estimates: the usual points and none, a stored value outside them shown as it is', () => {
  assert.deepEqual(ESTIMATES, [1, 2, 3, 5, 8, 13, 21]);
  const plain = estimateChoices(undefined);
  assert.deepEqual(plain.map((choice) => choice.value), [null, 1, 2, 3, 5, 8, 13, 21]);
  assert.deepEqual(plain.filter((choice) => choice.checked).map((choice) => choice.value), [null]);
  assert.deepEqual(plain.map((choice) => choice.label).slice(0, 3), ['No estimate', '1 point', '2 points']);
  const odd = estimateChoices(4);
  assert.deepEqual(odd.map((choice) => choice.value), [null, 1, 2, 3, 4, 5, 8, 13, 21]);
  assert.deepEqual(odd.filter((choice) => choice.checked).map((choice) => choice.value), [4]);
  assert.deepEqual(estimateChoices(0).filter((choice) => choice.checked).map((choice) => choice.value), [0]);
  assert.deepEqual(estimateChoices(100).at(-1).value, 100);
  assert.equal(new Set(odd.map((choice) => choice.id)).size, odd.length, 'every choice has its own id');
});

test('an iteration is named by its number and its name, the same everywhere', () => {
  assert.equal(cycleTitle({ id: 'cy-2', number: 2, name: 'Payments hardening' }), 'Iteration 2 · Payments hardening');
  assert.equal(cycleTitle({ id: 'cy-3', number: 3 }), 'Iteration 3');
  assert.equal(cycleTitle({ id: 'cy-4', name: 'Launch' }), 'Launch', 'an iteration without a number (an older server)');
  assert.equal(cycleTitle({ id: 'cy-5' }), 'cy-5');
  assert.equal(cycleTitle(null), '');
});

test('one estimate scale, one estimate menu and one cycle name for the list, the board, the window and the history', () => {
  for (const path of ['tasks/viewState.mjs', 'tasks/taskWindow.mjs']) {
    assert.doesNotMatch(read(path), /\[1, 2, 3, 5, 8, 13, 21\]/, path + ' keeps no scale of its own');
  }
  // The Tasks page's estimate menu is the task window's: "No estimate" first, a stored value outside the scale checked.
  const menus = read('tasks/TaskMenus.jsx');
  assert.match(menus, /estimateChoices\(one \? one\.estimate : undefined\)/);
  assert.doesNotMatch(menus, /\[\.\.\.ESTIMATES, null\]/);
  // The list row names a cycle as the board card, the window's menu and the history do.
  assert.match(read('tasks/TaskRow.jsx'), /cycleTitle\(cycle\)/);
  assert.doesNotMatch(read('tasks/eventText.mjs'), /export function cycleName/);
  assert.match(read('tasks/taskWindow.mjs'), /cycleTitle\(item\)/);
});
