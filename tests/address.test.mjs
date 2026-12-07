import test from 'node:test';
import assert from 'node:assert/strict';
import { popstateAction } from '../src/address.mjs';

const pages = ['board', 'system', 'people'];

test('a move of the hash alone keeps the page as it is', () => {
  assert.deepEqual(popstateAction('?project=a&page=system', '?project=a&page=system', pages), { action: 'stay' });
});

test('a step between pages of one project changes the page without a reload', () => {
  assert.deepEqual(popstateAction('?project=a&page=board', '?project=a&page=system', pages), { action: 'page', page: 'system' });
});

test('another project, the map or a deep link rehydrate the address', () => {
  assert.equal(popstateAction('?project=a&page=board', '?project=b&page=board', pages).action, 'reload');
  assert.equal(popstateAction('?project=a&page=board', '?project=a', pages).action, 'reload');
  assert.equal(popstateAction('?project=a&page=board', '?project=a&page=board&task=t-1', pages).action, 'reload');
  assert.equal(popstateAction('?project=a&page=board', '?project=a&page=nothing', pages).action, 'reload');
});
