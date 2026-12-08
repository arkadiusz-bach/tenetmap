import { describe } from './system.mjs';

// Older maps could carry arbitrary fields in an outcome. Only present resolvable step links
// and recorded text, without deriving a test result from the unit's verification state.
export function outcomeContext(ix, outcome) {
  const step = (address) => typeof address === 'string' && ix.step.has(address) ? describe(ix, address) : null;
  const text = (value) => typeof value === 'string' ? value.trim() : '';
  const sources = [];
  for (const item of Array.isArray(outcome?.sources) ? outcome.sources : []) {
    const producer = step(item?.step);
    const field = text(item?.field);
    if (producer && field) sources.push({ field, producer });
  }
  const record = outcome?.evidence;
  const test = text(record?.test);
  return {
    cause: step(outcome?.cause),
    sources,
    evidence: test ? { test, result: text(record.result), revision: text(record.revision) } : null,
  };
}
