import { test } from 'node:test';
import assert from 'node:assert/strict';
import { scenarioExecution } from '../src/executionGraph.mjs';
import { scenarioExecutionLanes, scenarioExecutionSequence } from '../src/scenarioExecutionSequence.mjs';
import { indexUnits, scenarioMessages } from '../src/system.mjs';

function fixture() {
  const phases = [
    { id: 'start', n: 'Start and age', steps: [{ n: 'Tap' }, { n: 'Start' }, { n: 'Engine' }, { n: 'Saves' }, { n: 'Views' }, { n: 'Splash' }, { n: 'First screen' }] },
    { id: 'store', n: 'Store age', life: 'planned', steps: [{ n: 'Read age' }] },
    { id: 'config', n: 'Configuration', steps: [{ n: 'Read country' }, { n: 'Read configuration' }, { n: 'Check age rule' }] },
    { id: 'version', n: 'Version', steps: [{ n: 'Compare build' }] },
    { id: 'menu', n: 'Consent and menu', steps: [{ n: 'Start ads' }, { n: 'Show menu' }] },
  ];
  const ix = indexUnits({
    participants: { player: { svc: 'player' }, phone: { svc: 'phone' }, app: { svc: 'app' }, worker: { svc: 'worker' }, ads: { svc: 'ads' } },
    functions: [
      ...phases.map((phase) => ({ ...phase, svc: 'app', th: 'main' })),
      { id: 'worker-config', svc: 'worker', th: 'request', steps: [{ n: 'Read configuration' }, { id: 'k-worker-reply', n: 'Reply' }] },
    ],
  });
  const scenario = {
    n: 'Startup',
    execution: phases.map((phase) => phase.id),
    m: [
      ['player', 'phone', 'Tap icon', 'start', 1],
      ['phone', 'app', 'Open app', 'start', 2],
      ['player', 'app', 'Enter age', 'start', 7],
      ['app', 'phone', 'Read age signal', 'store', 1],
      ['app', 'phone', 'Read SIM country', 'config', 1],
      ['app', 'worker', 'GET /v1/config', 'config', 2],
      ['worker', 'app', 'Configuration', 'worker-config', 2, 1],
      ['app', 'ads', 'Start ads', 'menu', 1],
      ['app', 'player', 'Menu', 'menu', 2, 1],
    ],
    details: {
      'k-config-2': [{
        id: 'config-request',
        from: 'app', to: 'worker', label: 'GET /v1/config', receiver: 'f-worker-config',
        outcomes: [
          { id: 'reply', label: 'Response received', description: 'Check the age rules.', next: 'k-config-3' },
          { id: 'timeout', label: 'Timeout', description: 'Show the retry screen.' },
        ],
      }],
    },
  };
  return { ix, execution: scenarioExecution(ix, scenario), messages: scenarioMessages(ix, scenario) };
}

test('a composed sequence adds all five phases and fourteen steps without adding messages', () => {
  const { ix, execution, messages } = fixture();
  const rows = scenarioExecutionSequence(ix, execution, messages);
  const phases = rows.filter(({ kind }) => kind === 'phase');
  const steps = rows.filter(({ kind }) => kind === 'step');
  const calls = rows.filter(({ kind }) => kind === 'message');
  assert.deepEqual(phases.map(({ phase }) => phase.id), ['start', 'store', 'config', 'version', 'menu']);
  assert.equal(phases[1].phase, ix.fn.get('store'));
  assert.equal(phases[1].phase.life, 'planned');
  assert.deepEqual(steps.map(({ number }) => number), Array.from({ length: 14 }, (_, i) => i + 1));
  assert.deepEqual(steps.map(({ step }) => step.id), execution.steps.map(({ id }) => id));
  const withMessages = new Set(calls.map(({ step }) => step?.id));
  assert.deepEqual(steps.map(({ step }) => step.id).filter((id) => !withMessages.has(id)), [
    'k-start-3', 'k-start-4', 'k-start-5', 'k-start-6', 'k-config-3', 'k-version-1',
  ]);
  assert.equal(calls.length, 9);
  calls.forEach(({ message }, i) => assert.equal(message, messages[i]));
  assert.equal(calls[5].message.detail.outcomes[0].next, 'k-config-3');
  assert.equal(calls[6].message.group, 'k-worker-reply');
  assert.equal(calls[6].step, calls[5].step);
  assert.equal(calls[6].step.id, 'k-config-2');
});

test('a reply that arrives after a later local step keeps its chronological place', () => {
  const { ix, execution, messages } = fixture();
  const reply = messages[6];
  const later = [...messages.slice(0, 6), messages[7], reply, messages[8]];
  const rows = scenarioExecutionSequence(ix, execution, later);
  const calls = rows.filter(({ kind }) => kind === 'message');
  calls.forEach(({ message }, i) => assert.equal(message, later[i]));
  assert.equal(calls[7].step, null);
});

test('a reply without a uniquely matching request stays ungrouped', () => {
  const { ix, execution, messages } = fixture();
  const request = messages[5];
  const reply = messages[6];
  for (const related of [
    [reply],
    [{ ...request, receiver: 'f-other' }, reply],
    [request, { ...request, label: 'Concurrent request' }, reply, { ...reply }],
  ]) {
    const calls = scenarioExecutionSequence(ix, execution, related).filter(({ kind }) => kind === 'message');
    assert.ok(calls.filter(({ message }) => message.reply).every(({ step }) => step === null));
  }
});

test('out-of-order local messages fall back to the original sequence', () => {
  const { ix, execution, messages } = fixture();
  assert.equal(scenarioExecutionSequence(ix, null, messages), null);
  assert.equal(scenarioExecutionSequence(ix, execution, [messages[1], messages[0]]), null);
});

test('a documented lane is available for a local step without any messages from that participant', () => {
  const { ix, execution, messages } = fixture();
  execution.steps[2].lane = 'engine';
  execution.steps[3].lane = 'unknown';
  ix.participants.engine = { n: 'Engine' };
  const rows = scenarioExecutionSequence(ix, execution, messages);
  assert.deepEqual(scenarioExecutionLanes(ix, ['app', 'player'], rows), ['app', 'player', 'phone', 'engine', 'worker', 'ads']);
});
