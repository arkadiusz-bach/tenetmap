function exchangeKey(from, to, receiver) {
  return JSON.stringify([from, to, receiver]);
}

// Keep the scenario's messages in order and add its execution's phase and step headers around them.
export function scenarioExecutionSequence(ix, execution, messages) {
  if (!execution) return null;
  const phases = new Map(execution.phases.map((phase) => [phase.id, phase]));
  const steps = execution.steps.map((step, index) => ({
    kind: 'step', step, phase: phases.get(step.phase), number: index + 1,
  }));
  const indices = new Map(steps.map(({ step }, i) => [step.id, i]));
  const rows = [];
  const pending = new Map();
  let surfaced = -1;

  function showStepsThrough(index) {
    while (surfaced < index) {
      const row = steps[++surfaced];
      if (row.phase !== steps[surfaced - 1]?.phase) rows.push({ kind: 'phase', phase: row.phase });
      rows.push(row);
    }
  }

  for (const message of messages) {
    let index = indices.get(message.group);
    if (index !== undefined && index < surfaced) return null;

    if (message.reply) {
      const fn = ix.step.get(message.group)?.f;
      if (fn) {
        const key = exchangeKey(message.to, message.from, 'f-' + fn.id);
        const request = pending.get(key);
        if (request?.count === 1) {
          pending.delete(key);
          if (index === undefined && request.index !== undefined && request.index >= surfaced) index = request.index;
        } else if (request) {
          // Several requests to the same handler overlap. Their replies cannot be assigned to individual steps.
          pending.set(key, { count: request.count - 1 });
        }
      }
    } else if (message.receiver) {
      const key = exchangeKey(message.from, message.to, message.receiver);
      const request = pending.get(key);
      pending.set(key, request ? { count: request.count + 1 } : { count: 1, index });
    }

    if (index !== undefined) showStepsThrough(index);
    rows.push({ kind: 'message', message, step: steps[index]?.step || null });
  }
  showStepsThrough(steps.length - 1);
  return rows;
}

// A participant can perform local steps even when no message uses its lane.
export function scenarioExecutionLanes(ix, order, rows) {
  const lanes = new Set(order);
  for (const { kind, step, message } of rows) {
    if (kind === 'message') {
      lanes.add(message.from);
      lanes.add(message.to);
    } else if (kind === 'step' && Object.hasOwn(ix.participants, step.lane)) {
      lanes.add(step.lane);
    }
  }
  return [...lanes];
}
