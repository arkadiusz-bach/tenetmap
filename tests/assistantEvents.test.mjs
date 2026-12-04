import test from 'node:test';
import assert from 'node:assert/strict';
import { conversationFor, summarizeRun, toolLabel } from '../src/assistantEvents.mjs';

const events = [
  { kind: 'tool', tool: 'check_change', input: {} },
  { kind: 'tool_result', tool: 'check_change', ok: true },
  { kind: 'tool', tool: 'propose_map_change', input: {} },
  { kind: 'tool_result', tool: 'propose_map_change', ok: true, draft: 'd1', version: 1 },
  { kind: 'tool', tool: 'create_task', input: {} },
  { kind: 'tool_result', tool: 'create_task', ok: true, task: 't-1', title: 'Check the limit' },
  { kind: 'text', text: 'I prepared a draft and a task.' },
  { kind: 'done', ok: true, text: 'I prepared a draft and a task.' },
];

test('steps, answer, drafts and tasks of a finished run', () => {
  const run = summarizeRun(events, 'done');
  assert.deepEqual(
    run.steps.map((s) => [s.label, s.state]),
    [
      ['Checks the change against the assumptions', 'ok'],
      ['Prepares a draft change', 'ok'],
      ['Creates a task', 'ok'],
    ],
  );
  assert.equal(run.answer, 'I prepared a draft and a task.');
  assert.deepEqual(run.drafts, [{ id: 'd1', version: 1 }]);
  assert.deepEqual(run.tasks, [{ id: 't-1', title: 'Check the limit' }]);
  assert.equal(run.error, '');
  assert.equal(run.running, false);
});

test('a running step stays running until the run stops', () => {
  const partial = events.slice(0, 3);
  assert.equal(summarizeRun(partial, 'running').steps.at(-1).state, 'running');
  const cancelled = [...partial, { kind: 'done', ok: false, text: 'Stopped at your request.' }];
  const run = summarizeRun(cancelled, 'cancelled');
  assert.equal(run.steps.at(-1).state, 'stopped');
  assert.equal(run.error, 'Stopped at your request.');
});

test('failed tool calls keep their error, final text falls back to done', () => {
  const run = summarizeRun(
    [
      { kind: 'tool', tool: 'create_task' },
      { kind: 'tool_result', tool: 'create_task', ok: false, error: 'No anchor' },
      { kind: 'done', ok: true, text: 'The task could not be created.' },
    ],
    'done',
  );
  assert.equal(run.steps[0].state, 'error');
  assert.equal(run.steps[0].error, 'No anchor');
  assert.equal(run.answer, 'The task could not be created.');
});

test('labels and conversation memory', () => {
  assert.equal(toolLabel('get_rules'), 'Reads the assumptions');
  assert.equal(toolLabel('unknown_tool'), 'unknown_tool');
  const turns = Array.from({ length: 15 }, (_, i) => ({ role: i % 2 ? 'assistant' : 'user', text: 'm' + i, run: 'x' }));
  const memory = conversationFor([...turns, { role: 'assistant', text: '' }]);
  assert.equal(memory.length, 12);
  assert.deepEqual(memory[0], { role: 'assistant', text: 'm3' });
});

test('stored runs become user and assistant turns again', async () => {
  const { turnsFromRuns } = await import('../src/assistantEvents.mjs');
  const turns = turnsFromRuns([
    { id: 'r1', provider: 'Claude', message: 'How many tasks?', state: 'done',
      events: [{ kind: 'text', text: 'Five.' }, { kind: 'done', ok: true, text: 'Five.' }] },
    { id: 'r2', provider: 'Claude', message: 'And now?', state: 'running', events: [] },
  ]);
  assert.deepEqual(turns.map((t) => [t.role, t.text, t.state]), [
    ['user', 'How many tasks?', undefined],
    ['assistant', 'Five.', 'done'],
    ['user', 'And now?', undefined],
    ['assistant', '', 'running'],
  ]);
});
