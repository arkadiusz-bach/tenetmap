// What the System's editors work out without the page: where new elements of the map go (task T-28) and the form of
// one element of the System (stage 1 of code sync).
import { isAssumptionHub } from './assumptions.mjs';
import { t } from './i18n.mjs';
import { LIVES, STATES } from './system.mjs';

/** The places of the project's assumptions: each top-level collection and the groups inside it, with their paths. */
export function assumptionPlaces(nodes) {
  const byParent = new Map();
  for (const n of nodes) {
    const k = n.parent ?? null;
    if (!byParent.has(k)) byParent.set(k, []);
    byParent.get(k).push(n);
  }
  const out = [];
  const walk = (n, path) => {
    out.push({ id: n.id, path: path.concat(n.label || n.id).join(' › ') });
    for (const c of byParent.get(n.id) || []) if (c.type === 'group') walk(c, path.concat(n.label || n.id));
  };
  for (const hub of byParent.get(null) || []) if (isAssumptionHub(hub)) walk(hub, []);
  return out;
}

/** The groups of product functions, with their paths, from the features the System lists. */
export function featureGroups(features) {
  return (features || [])
    .filter((f) => f.type === 'group')
    .map((f) => ({ id: f.id, path: [...(f.path || []), f.label].join(' › ') }));
}

/** A free place for a new node among `nodes`: rows of three cards, clear of the ones already there. */
export function freePosition(nodes) {
  for (let i = 0; ; i++) {
    const x = 30 + (i % 3) * 270;
    const y = 20 + Math.floor(i / 3) * 164;
    // Leave room between the 212 px cards for arrows when adding to an existing row.
    if (nodes.every((node) => Math.abs(node.x - x) >= 238 || Math.abs(node.y - y) >= 95)) {
      return { x, y };
    }
  }
}

// ---------- the form of one element of the System
//
// The owner corrects single fields of an element by hand. The form holds the texts of the element and its states;
// what an element consists of (its steps, its sequence, its assumptions) and where it stands is not edited here.
// The change goes to the server as the operations propose_unit_change takes from an agent, and becomes a draft.

const line = (key, label, more) => ({ key, label, type: 'line', ...more });
const text = (key, label, more) => ({ key, label, type: 'text', ...more });

export const scenarioIntentFields = () => [
  text('entry', t('Trigger')),
  text('goal', t('Expected outcome')),
  text('alternative', t('Alternative outcome')),
];

export function newScenarioFields() {
  return [
    line('n', t('Name'), { required: true }),
    ...scenarioIntentFields().map((field) => ({ ...field, required: field.key !== 'alternative' })),
    { key: 'life', label: t('Life state'), type: 'choice', choices: ['planned', 'live'] },
  ];
}

// All projects created in the UI start with a System. An older project can still have an empty table model.
// In that case the first scenario and the System root are proposed together using the whole-model endpoint.
export function newScenarioRequest(id, values, revision, initialize) {
  const scenario = { n: values.n.trim(), entry: values.entry.trim(), goal: values.goal.trim(), life: values.life };
  if (values.alternative?.trim()) scenario.alternative = values.alternative.trim();
  const base = { expected_revision: revision, reason: t('Add scenario “{name}”', { name: scenario.n }) };
  return initialize
    ? { method: 'PUT', path: '', body: { ...base, units: { scenarios: [{ id, ...scenario }] } } }
    : { method: 'POST', path: '/change', body: { ...base, operations: [{ op: 'add', address: 'w-' + id, values: scenario }] } };
}

/** The fields of the form of an element by its kind (unitItem names it), in the order of the form; [] for a kind without a form. */
export function unitForm(kind) {
  const name = line('n', t('Name'), { required: true });
  const own = {
    service: [name, line('sh', t('Short name')), line('tech', t('Technology')), line('run', t('How it runs')), line('where', t('Where it runs'))],
    thread: [name, text('d', t('Description')), text('note', t('Note'))],
    function: [name, line('entry', t('Entry point')), text('goal', t('Goal'))],
    step: [name, text('d', t('Description')), line('dec', t('Decision'), { hint: t('The question the step answers, when it is a decision.') })],
    exchange: [line('pr', t('Protocol')), line('w', t('What it carries'))],
    meeting: [line('k', t('Mechanism')), text('t', t('Description'))],
    scenario: [name, ...scenarioIntentFields(), text('d', t('Description'))],
  }[kind];
  if (!own) return [];
  return [
    ...own,
    { key: 'life', label: t('Life state'), type: 'choice', choices: ['', ...LIVES],
      hint: t('Not set: planned when it is not in the code, the state of an element above it that is not built, live otherwise.') },
    { key: 'v', label: t('State of the description'), type: 'choice', choices: ['', ...[...STATES].reverse()] },
    line('ref', t('In the code (path:symbol)'),
      { hint: t('The file and the function or type, without a line number, e.g. internal/server/server.go:Server.route. Separate several places with a semicolon.') }),
  ];
}

/** What the form shows for an element: every field of its kind as a text, empty when the element has none. */
export function formValues(kind, item) {
  return Object.fromEntries(unitForm(kind).map((f) => [f.key, typeof item?.[f.key] === 'string' ? item[f.key] : '']));
}

/**
 * What the form changed: {operations, fields}. operations is one update of the element with only the fields that
 * differ from the model, an emptied one as null (the server removes it), or [] when nothing differs; fields are the
 * labels of the changed fields, for the reason of the draft. Texts lose the blanks around them.
 */
export function unitChange(address, kind, item, values) {
  const was = formValues(kind, item);
  const changed = {};
  const fields = [];
  for (const f of unitForm(kind)) {
    const now = String(values?.[f.key] ?? '').trim();
    if (now === was[f.key].trim()) continue;
    changed[f.key] = now === '' ? null : now;
    fields.push(f.label);
  }
  return { operations: fields.length ? [{ op: 'update', address, values: changed }] : [], fields };
}

/** The first required field the form leaves empty, or null: the server refuses an element without its name. */
export function missingField(kind, values, fields = unitForm(kind)) {
  return fields.find((f) => f.required && !String(values?.[f.key] ?? '').trim()) || null;
}
