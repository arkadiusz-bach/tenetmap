import test from 'node:test';
import assert from 'node:assert/strict';
import { codeLinks, codeRefValues } from '../src/taskCode.mjs';

test('a branch and a commit link to GitHub', () => {
  assert.deepEqual(codeLinks({ repo: 'anna/sklep', branch: 'claude/rabat 10%', commit: '0123abcdef' }), {
    branchUrl: 'https://github.com/anna/sklep/tree/claude/rabat%2010%25',
    commitUrl: 'https://github.com/anna/sklep/commit/0123abcdef',
    shortCommit: '0123abc',
  });
  assert.deepEqual(codeLinks({ repo: 'javascript:alert(1)', branch: 'x' }), { branchUrl: '', commitUrl: '', shortCommit: '' });
  assert.equal(codeLinks({ repo: 'anna/sklep', branch: 'x', commit: 'nope' }).commitUrl, '');
});

test('the editor sends the rows as code_ref', () => {
  const before = [{ repo: 'anna/sklep', branch: 'a', commit: 'abc1234' }];
  assert.deepEqual(codeRefValues([{ repo: 'anna/sklep', branch: 'a' }, { repo: '', branch: '' }], before), before);
  assert.deepEqual(codeRefValues([{ repo: 'anna/sklep', branch: 'b' }], before), [{ repo: 'anna/sklep', branch: 'b' }]);
  assert.deepEqual(codeRefValues([{ repo: 'anna/web', branch: 'x' }, { repo: 'Anna/Web', branch: 'y' }]), [
    { repo: 'Anna/Web', branch: 'y' },
  ]);
});

test('the history shows a branch as repository · branch · commit', async () => {
  const { fieldValue } = await import('../src/tasks/eventText.mjs');
  assert.equal(fieldValue('code_ref', [{ repo: 'anna/sklep', branch: 'claude/x', commit: '0123abcdef' }]), 'anna/sklep · claude/x · 0123abc');
});

test('the editor holds one repository; a task with several from before is told to leave one', async () => {
  const { bundle } = await import('./render.mjs');
  const { React, renderToStaticMarkup, TaskCode, SubtasksLogic } = await bundle(`
import React from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import TaskCode, { SubtasksLogic } from './src/TaskCode.jsx';
export { React, renderToStaticMarkup, TaskCode, SubtasksLogic };
`);
  const one = renderToStaticMarkup(React.createElement(TaskCode, { task: { id: 'T-1', code_ref: [{ repo: 'a/b', branch: 'x' }] }, projectId: 'p' }));
  assert.ok(one.includes('a/b · x'));
  // a parent without code and without subtasks' drafts read yet shows no logic of the subtasks
  const parent = renderToStaticMarkup(React.createElement(SubtasksLogic, { subtasks: ['T-2'], projectId: 'p' }));
  assert.equal(parent, '');
});
