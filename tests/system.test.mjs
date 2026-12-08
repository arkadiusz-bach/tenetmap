import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import {
  anchorAddress, childrenOf, counts, describe, exchangeScenarios, functionMessages, indexUnits, isUnitAnchor, lanesOf, routeOf, scenarioMessageRef, scenarioMessages,
  tasksAt, unitAnchor, verificationList, assumptionRows, unitParents, withUnitPlaces, unitPlaces, unitQuestions,
  workPeople, draftMarks, draftMarksBefore, draftSummary, changeLines, filterAssumptions, systemTargets, findTargets,
} from '../src/system.mjs';
import { workIndex, workLens, workMarks } from '../src/workMarks.mjs';

const units = {
  participants: { agent: { n: 'Agent' }, mcp: { n: 'MCP' }, store: { n: 'Store' } },
  project: { assumptions: [{ id: 'P1', t: 'The map is the source of truth.', src: 'Roadmap', v: 'plan' }] },
  services: [
    { id: 'srv', n: 'Server', k: 'usluga', v: 'kod', ref: 'main.go:29', as: [{ id: 'U1', t: 'Go.', src: 'go.mod', v: 'kod' }],
      procs: [{ id: 'p', n: 'process', threads: [{ id: 'http', n: 'HTTP', f: ['claim'], v: 'kod', par: true }] }] },
    { id: 'gh', n: 'GitHub', k: 'zewn', as: [], procs: [] },
  ],
  functions: [{ id: 'claim', svc: 'srv', th: 'http', n: 'Claim', v: 'kod', ref: 'mcp.go:384', lanes: ['agent', 'mcp', 'store'], steps: [
    { n: 'Authenticate', lane: 'mcp', v: 'plan', ref: 'mcp.go:390', as: ['Tokens are hashed.'], seq: [['agent', 'mcp', 'claim_task'], ['mcp', 'agent', 'ok', 1]] },
    { n: 'Claim', lane: 'store', v: 'kod', as: [], seq: [['mcp', 'store', 'UPDATE', 0, 'alt']], sync: 's1' },
  ] }],
  sync: [{ id: 's1', a: ['http', 'claim'], b: ['http', 'claim'], t: 'Shared database.', k: 'SQLite' }],
  exchanges: [{ id: 'x-agent-srv', a: 'gh', b: 'srv', pr: 'MCP', w: 'tasks', sc: ['flow'] }],
  scenarios: [{ id: 'flow', n: 'Task', d: 'A task.', lanes: ['agent', 'mcp'], m: [['agent', 'mcp', 'claim_task', 'claim', 1]] }],
};
const ix = indexUnits(units);

test('routes come from the hash, with or without the unit: prefix', () => {
  assert.equal(routeOf('#u-srv'), 'u-srv');
  assert.equal(routeOf('#unit:k-claim-2'), 'k-claim-2');
  assert.equal(routeOf('#relations'), 'relations');
  assert.equal(routeOf('#scenarios'), 'scenarios');
  assert.equal(routeOf('#w-flow?message=read-request&outcome=timeout'), 'w-flow');
  assert.equal(routeOf('#features'), 'features');
  assert.equal(routeOf(''), 'overview');
  assert.equal(routeOf('#nonsense'), 'overview');
  assert.equal(routeOf('#%E0%A4%A'), 'overview');
});

test('scenario outcomes belong to the exact message in its handling step', () => {
  const request = ['agent', 'mcp', 'read', 'claim', 1];
  const response = ['mcp', 'agent', 'read', 'claim', 1, 1];
  const outcome = { id: 'timeout', label: 'Timeout', description: 'Try again' };
  const detail = { id: 'read-request', from: 'agent', to: 'mcp', label: 'read', receiver: 'f-claim', outcomes: [outcome] };
  const scenario = { m: [response, request], details: { 'k-claim-1': [detail] } };
  const messages = scenarioMessages(ix, scenario);
  assert.deepEqual(messages[1].detail, detail);
  assert.deepEqual(scenarioMessageRef(messages[1]), ['message', 'read-request']);
  assert.deepEqual(scenarioMessageRef(messages[0]), ['occurrence', '1']);
  assert.equal(messages[0].detail, undefined);
  assert.equal(scenarioMessages(ix, { m: [request] })[0].detail, undefined);
  assert.deepEqual(scenarioMessages(ix, { m: [request], details: {
    'k-claim-1': [{ ...detail, outcomes: [null, 'bad', outcome] }],
  } })[0].detail.outcomes, [outcome]);
});

test('exchanges open the messages with matching service endpoints and disambiguate parallel exchanges by protocol', () => {
  const exchanges = [
    { id: 'x-http', a: 'gh', b: 'srv', pr: 'HTTPS GET /v1/config', sc: ['flow'] },
    { id: 'x-mcp', a: 'gh', b: 'srv', pr: 'MCP claim_task', sc: ['flow'] },
    { id: 'x-other', a: 'srv', b: 'gh', pr: 'webhook', sc: ['other'] },
  ];
  const model = indexUnits({
    ...units, exchanges,
    participants: { agent: { svc: 'gh' }, mcp: { svc: 'srv' }, store: { svc: 'srv' } },
    functions: [{ ...units.functions[0], entry: 'GET /v1/config' }],
    scenarios: [{ id: 'flow', m: [
      ['agent', 'mcp', 'GET /v1/config', 'claim', 1],
      ['agent', 'mcp', 'generic call', 'claim', 1],
      ['agent', 'mcp', 'claim_task', 'claim', 2],
      ['mcp', 'agent', 'reply with no protocol', 'claim', 2, 1],
    ] }],
  });
  const [http] = exchangeScenarios(model, exchanges[0]);
  assert.deepEqual(http.messages.map((m) => [m.label, m.receiver]), [['GET /v1/config', 'f-claim']]);
  assert.deepEqual(exchangeScenarios(model, exchanges[1])[0].messages.map((m) => m.label), ['claim_task']);
  const onlyHTTP = indexUnits({ ...model.units, exchanges: [exchanges[0]] });
  assert.deepEqual(exchangeScenarios(onlyHTTP, exchanges[0])[0].messages.map((m) => m.number), [1, 2, 3, 4]);
});

test('anchors name addresses of the model', () => {
  assert.equal(unitAnchor('k-claim-2'), 'unit:k-claim-2');
  assert.ok(isUnitAnchor('unit:f-claim'));
  assert.ok(!isUnitAnchor('unit:q-claim'));
  assert.ok(!isUnitAnchor('srv'));
  assert.ok(!isUnitAnchor('unit:p-srv-p'), 'a process has no page, so it is no address');
  assert.equal(anchorAddress('unit:k-claim-2'), 'k-claim-2');
  assert.equal(anchorAddress('k-claim-2'), 'k-claim-2');
  assert.equal(anchorAddress('map-node'), 'map-node');
});

test('every kind of address describes its element', () => {
  assert.equal(describe(ix, 'u-srv').functions, 1);
  assert.equal(describe(ix, 't-srv-http').parallel, true);
  assert.equal(describe(ix, 'f-claim').steps, 2);
  const step = describe(ix, 'k-claim-2');
  assert.equal(step.number, 2);
  assert.equal(step.ref, null, 'a step without its own reference does not take that of its function');
  assert.equal(step.fnRef, 'mcp.go:384', 'the reference of the function stays a hint');
  assert.equal(describe(ix, 'k-claim-1').ref, 'mcp.go:390', 'a step shows its own reference');
  assert.equal(describe(ix, 'f-claim').ref, 'mcp.go:384');
  const rows = new Map(verificationList(ix).map((e) => [e.address, e.ref]));
  assert.equal(rows.get('k-claim-1'), 'mcp.go:390');
  assert.equal(rows.get('k-claim-2'), null, 'the verification list does not give a step the line of its function');
  assert.equal(step.meeting, 's1');
  assert.equal(describe(ix, 'k-claim-3'), null);
  assert.match(describe(ix, 'x-agent-srv').title, /GitHub → Server/);
  assert.equal(describe(ix, 'w-flow').title, 'Task');
  assert.equal(describe(ix, 's-s1').mechanism, 'SQLite');
  assert.equal(describe(ix, 'u-none'), null);
});

test('sequences keep the order of the steps and mark replies and alternatives', () => {
  const all = functionMessages(ix.fn.get('claim'));
  assert.deepEqual(all.map((m) => m.group), ['k-claim-1', 'k-claim-1', 'k-claim-2']);
  assert.equal(all[1].reply, true);
  assert.equal(all[2].alt, true);
  assert.equal(functionMessages(ix.fn.get('claim'), 2).length, 1);
  assert.deepEqual(lanesOf(['store', 'agent'], all), ['store', 'agent', 'mcp']);
  assert.equal(scenarioMessages(ix, ix.scenario.get('flow'))[0].group, 'k-claim-1');
});

test('tasks are found at an address and below it', () => {
  const tasks = [
    { id: 'a', anchors: ['unit:u-srv'] },
    { id: 'b', anchors: ['unit:k-claim-1'] },
    { id: 'c', anchors: ['map-node'] },
  ];
  assert.deepEqual(childrenOf(ix, 'u-srv'), ['t-srv-http']);
  assert.deepEqual(childrenOf(ix, 't-srv-http'), ['f-claim']);
  assert.deepEqual(tasksAt(ix, tasks, 'u-srv').map((t) => t.id), ['a']);
  assert.deepEqual(tasksAt(ix, tasks, 'u-srv', true).map((t) => t.id), ['a', 'b']);
  // An element of the System is a node of the map with its address as id, so a task pinned by that id counts too.
  const bare = [{ id: 'd', anchors: ['f-claim'] }, { id: 'e', anchors: ['u-srv'] }];
  assert.deepEqual(tasksAt(ix, bare, 'f-claim').map((t) => t.id), ['d']);
  assert.deepEqual(tasksAt(ix, bare, 'u-srv', true).map((t) => t.id), ['d', 'e']);
});

test('the lists count what the menu shows', () => {
  const c = counts(ix);
  assert.equal(c.services, 1);
  assert.equal(c.external, 1);
  assert.equal(c.steps, 2);
  assert.equal(c.assumptions, 3);
  assert.deepEqual(assumptionRows(ix).map((r) => r.level), ['project', 'service', 'step']);
  const list = verificationList(ix);
  assert.equal(list[0].verification, 'unanchored', 'the least certain come first');
  assert.equal(list.at(-1).verification, 'confirmed');
  assert.equal(c.unverified, list.length - 2, 'the service and the function are confirmed with their own places');
});

test('an empty model is an empty view', () => {
  const empty = indexUnits({});
  assert.equal(counts(empty).services, 0);
  assert.deepEqual(verificationList(empty), []);
});

test('the model of Tenetmap from the prototype reads without gaps', { skip: !process.env.UNITS_FILE }, () => {
  const model = indexUnits(JSON.parse(fs.readFileSync(process.env.UNITS_FILE, 'utf8')));
  const list = verificationList(model);
  assert.ok(list.length > 100);
  for (const f of model.functions) for (const m of functionMessages(f)) assert.ok(model.participants[m.from] && model.participants[m.to], m.label);
  for (const s of model.scenarios) for (const m of scenarioMessages(model, s)) assert.ok(model.participants[m.from], m.label);
});

test('work counts once on each level above the steps it is pinned to', () => {
  assert.deepEqual(unitParents(ix, 'k-claim-2'), ['f-claim', 't-srv-http', 'u-srv']);
  assert.deepEqual(unitParents(ix, 's-s1'), ['u-srv']);
  assert.deepEqual(unitParents(ix, 'x-agent-srv'), []);
  const tasks = [
    { id: 'a', status: 'in_progress', owner: 'bot', anchors: ['unit:k-claim-1', 'unit:k-claim-2'] },
    { id: 'b', status: 'review', owner: 'Ola', reviewer: 'Ola', anchors: ['unit:f-claim', 'map-node'] },
    { id: 'c', status: 'done', owner: 'Ola', anchors: ['unit:u-srv'] },
    { id: 'd', status: 'blocked', owner: 'Ola', anchors: ['unit:k-claim-9'] },
  ];
  const placed = withUnitPlaces(ix, tasks);
  assert.deepEqual(withUnitPlaces(ix, [{ id: 'e', anchors: ['k-claim-2', 'map-node'] }])[0].anchors,
    ['k-claim-2', 'f-claim', 't-srv-http', 'u-srv'], 'a task pinned by the bare address has the same places');
  assert.deepEqual(placed[0].anchors, ['k-claim-1', 'f-claim', 't-srv-http', 'u-srv', 'k-claim-2']);
  assert.deepEqual(placed[1].anchors, ['f-claim', 't-srv-http', 'u-srv'], 'anchors outside the model stay out');
  assert.deepEqual(placed[3].anchors, [], 'a step that is gone has no place');
  const members = [{ name: 'bot', kind: 'agent' }, { name: 'Ola', kind: 'human' }];
  const work = workIndex({ tasks: placed, anchors: unitPlaces(ix), members,
    questions: unitQuestions([{ id: 'q', status: 'open', element_id: 'unit:k-claim-2' }]) });
  assert.deepEqual(workMarks(work.get('u-srv')).map((m) => [m.key, m.count]), [['agent', 1], ['review', 1]]);
  assert.deepEqual(workMarks(work.get('k-claim-2')).map((m) => [m.key, m.count]), [['agent', 1], ['question', 1]]);
  assert.deepEqual(workPeople(work.get('f-claim')).map((p) => [p.name, p.agent]), [['bot', true], ['Ola', false]]);
  assert.deepEqual([...workLens(work, 'waiting', { me: 'Ola' }).ids].sort(), ['f-claim', 'k-claim-2', 't-srv-http', 'u-srv']);
  assert.deepEqual([...workLens(work, 'agents', {}).ids].sort(), ['f-claim', 'k-claim-1', 'k-claim-2', 't-srv-http', 'u-srv']);
  assert.equal(workLens(work, 'mine', { me: 'Ola' }).count, 1);
});

test('assumptions narrow to a place in the tree, levels, tags and words, and the filters fit in the hash', async () => {
  const { groupAssumptions, readFilters, writeFilters, assumptionTags, scopeChoices, inScope } = await import('../src/system.mjs');
  const rows = assumptionRows(ix);
  const all = readFilters('');
  assert.equal(filterAssumptions(ix, rows, all).length, 3);
  const srv = readFilters('in=u-srv');
  assert.deepEqual(filterAssumptions(ix, rows, srv).map((r) => r.level), ['service', 'step'], 'the service and its steps, no project');
  assert.deepEqual(filterAssumptions(ix, rows, readFilters('in=f-claim')).map((r) => r.level), ['step']);
  assert.deepEqual(filterAssumptions(ix, rows, readFilters('in=u-srv&lv=k')).map((r) => r.text), ['Tokens are hashed.']);
  assert.deepEqual(filterAssumptions(ix, rows, readFilters('lv=p,s')).map((r) => r.level), ['project', 'service']);
  assert.deepEqual(filterAssumptions(ix, rows, readFilters('tag=v:kod')).map((r) => r.id), ['U1']);
  assert.deepEqual(filterAssumptions(ix, rows, readFilters('q=TOKENS')).length, 1);
  assert.deepEqual(assumptionTags(ix, rows[2]).map((tag) => tag.key), ['u:srv', 'f:claim', 'v:plan']);
  const f = readFilters('in=u-srv&lv=k,s&tag=v:kod&tag=u:srv&q=go');
  assert.equal(writeFilters(f), 'in=u-srv&lv=k%2Cs&tag=v%3Akod&tag=u%3Asrv&q=go');
  assert.deepEqual(readFilters(writeFilters(f)), f);
  assert.equal(writeFilters(readFilters('')), '');
  const groups = groupAssumptions(ix, rows);
  assert.deepEqual(groups.map((g) => [g.key, g.count]), [['project', 1], ['u-srv', 2], ['f-claim', 1]]);
  assert.deepEqual(scopeChoices(ix).map((c) => c.address), ['u-srv', 't-srv-http', 'f-claim']);
  assert.ok(inScope(ix, 'k-claim-1', 't-srv-http'));
  assert.equal(routeOf('#assumptions?in=u-srv'), 'assumptions');
});

test('a step keeps its own address when the steps move', () => {
  const moved = structuredClone(units);
  const steps = moved.functions[0].steps;
  steps[0].id = 'k-claim-1';
  steps[1].id = 'k-claim-2';
  steps.reverse();
  const mx = indexUnits(moved);
  const first = describe(mx, 'k-claim-1');
  assert.equal(first.title, 'Authenticate');
  assert.equal(first.number, 2);
  assert.equal(describe(mx, 'k-claim-2').number, 1);
  assert.deepEqual(childrenOf(mx, 'f-claim'), ['k-claim-2', 'k-claim-1']);
  assert.equal(scenarioMessages(mx, mx.scenarios[0])[0].group, 'k-claim-2');
  assert.equal(functionMessages(mx.functions[0])[0].group, 'k-claim-2');
});

test('a draft marks what it adds and changes, and the places above them', () => {
  const marks = draftMarks(ix, [
    { address: 'k-claim-2', change: 'changed' },
    { address: 'x-agent-srv', change: 'added' },
    { address: 'k-gone-1', change: 'removed' },
  ]);
  assert.equal(marks.get('k-claim-2'), 'changed');
  assert.equal(marks.get('f-claim'), 'inside');
  assert.equal(marks.get('u-srv'), 'inside');
  assert.equal(marks.get('x-agent-srv'), 'added');
  assert.equal(marks.has('k-gone-1'), false);
  const lines = changeLines({
    fields: ['label', 'unit'],
    before: { label: 'Claim', unit: { v: 'plan', i: 1 } },
    after: { label: 'Claim a task', unit: { v: 'kod', ref: 'a.go:1', i: 2 } },
  });
  assert.deepEqual(lines.map((l) => l.field), ['label', 'v', 'ref']);
});

test('before approval a draft marks what it changes and removes, not what it adds', () => {
  const marks = draftMarksBefore(ix, [
    { address: 'k-claim-2', change: 'removed' },
    { address: 'x-agent-srv', change: 'added' },
  ]);
  assert.equal(marks.get('k-claim-2'), 'removed');
  assert.equal(marks.get('f-claim'), 'inside');
  assert.equal(marks.has('x-agent-srv'), false);
});

test('the summary of a draft names its elements and the messages whose details change', () => {
  const summary = draftSummary([
    { address: 'u-w', kind: 'node', type: 'service', change: 'added', label: 'Worker' },
    { address: 'w-start', kind: 'node', type: 'diagram', change: 'changed', label: 'Start', fields: ['unit'],
      before: { unit: { m: [1] } },
      after: { unit: { m: [1], details: { 'k-1': [{ id: 'r', label: 'GET /v1/config', outcomes: [] }] } } } },
    { address: 'f-old', kind: 'node', type: 'function', change: 'removed', label: 'Old' },
  ]);
  assert.deepEqual(summary.added.map((e) => e.label), ['Worker']);
  assert.deepEqual(summary.changed[0].fields, ['details']);
  assert.deepEqual(summary.changed[0].messages, ['GET /v1/config']);
  assert.deepEqual(summary.removed.map((e) => e.address), ['f-old']);
});

test('assumptions of the project from the map keep their status and filter by it', () => {
  const mapped = structuredClone(units);
  mapped.project.assumptions = [
    { id: 'z-a', t: 'Binding rule.', d: 'Why.', src: 'Assumptions › Product', status: 'accepted', from: 'map', level: 'project' },
    { id: 'z-b', t: 'Old rule.', src: 'Assumptions › Product', status: 'superseded', from: 'map', level: 'project' },
  ];
  const mx = indexUnits(mapped);
  const rows = assumptionRows(mx).filter((r) => r.level === 'project');
  assert.deepEqual(rows.map((r) => [r.id, r.status, r.v]), [['z-a', 'accepted', null], ['z-b', 'superseded', null]]);
  const old = filterAssumptions(mx, assumptionRows(mx), { scope: '', levels: new Set(), tags: new Set(['st:superseded']), q: '' });
  assert.deepEqual(old.map((r) => r.id), ['z-b']);
  const why = filterAssumptions(mx, assumptionRows(mx), { scope: '', levels: new Set(), tags: new Set(), q: 'why' });
  assert.deepEqual(why.map((r) => r.id), ['z-a']);
});

test('product functions of the map are linked to System addresses or wait to be assigned', async () => {
  const { featureLinks } = await import('../src/system.mjs');
  const links = featureLinks({
    features: [
      { id: 'pr', label: 'Tasks', type: 'group', path: [] },
      { id: 'pr-claim', label: 'Claim', type: 'action', path: ['Tasks'], system: ['f-claim', 'u-srv'] },
      { id: 'pr-board', label: 'Board', type: 'action', path: ['Tasks'], system: [] },
      { id: 'pr-q', label: 'Questions', type: 'action', path: ['Tasks'], system: null },
    ],
  });
  assert.deepEqual(links.unassigned.map((f) => f.id), ['pr-board', 'pr-q']);
  assert.deepEqual(links.byAddress.get('f-claim').map((f) => f.id), ['pr-claim']);
  assert.equal(links.total, 3);
  assert.deepEqual(featureLinks({}).unassigned, []);
});

test('every assumption row has its own key, and a project one carries its reason and decision', () => {
  const mapped = structuredClone(units);
  mapped.project.assumptions = [
    { id: 'z-a', t: 'Rule.', d: 'Long text.', why: 'Because.', decided: '2026-12-05', src: 'A', status: 'accepted', from: 'map', level: 'project' },
    { id: 'z-b', t: 'Old.', src: 'A', status: 'superseded', superseded_by: 'z-a', from: 'map', level: 'project' },
  ];
  const rows = assumptionRows(indexUnits(mapped));
  assert.equal(new Set(rows.map((r) => r.key)).size, rows.length);
  assert.ok(rows.every((r) => r.key.startsWith('as:')));
  const a = rows.find((r) => r.id === 'z-a');
  assert.deepEqual([a.key, a.why, a.decided], ['as:z-a', 'Because.', '2026-12-05']);
  assert.equal(rows.find((r) => r.id === 'z-b').supersededBy, 'z-a');
});

test('a list shows the first paragraph of a Markdown description as plain text', async () => {
  const { leadText } = await import('../src/system.mjs');
  assert.equal(leadText('Agents get **binding** rules from `the map`.\n\n### Co obowiązuje\n\n- one'), 'Agents get binding rules from the map.');
  assert.equal(leadText('One line\n### Heading'), 'One line');
  assert.equal(leadText('See [the docs](https://x.y) now.'), 'See the docs now.');
});

test('the listed assumptions export as one Markdown file with their whole descriptions', async () => {
  const { assumptionsMarkdown, headingLevels } = await import('../src/system.mjs');
  assert.equal(headingLevels('Lead.\n\n### A\n\n```\n### code\n```', 4), 'Lead.\n\n#### A\n\n```\n### code\n```');
  const mapped = structuredClone(units);
  mapped.project.assumptions = [
    { id: 'z-a', t: 'Rule.', d: 'Lead.\n\n### Co obowiązuje\n\n- one', why: 'Because.', src: 'A', status: 'accepted', from: 'map', level: 'project' },
  ];
  const mx = indexUnits(mapped);
  const rows = assumptionRows(mx).filter((r) => r.level === 'project');
  const groups = [{ key: 'project', rows }];
  const labels = { project: 'Projekt', levels: { project: 'Projekt' }, status: { accepted: 'Obowiązuje' }, decided: 'z', replaced: 'R', why: 'Dlaczego:', step: 'Krok:' };
  const md = assumptionsMarkdown(mx, groups, { title: 'Założenia', filter: '', labels });
  assert.equal(md, '# Założenia\n\n## Projekt\n\n### Rule.\n\n`z-a` · Projekt · Obowiązuje · A\n\nLead.\n\n#### Co obowiązuje\n\n- one\n\n**Dlaczego:** Because.\n');
  assert.equal(assumptionsMarkdown(mx, groups, { title: 'Założenia', filter: '', labels }), md);
});

test('a product function is linked to a service, a function or a step, found by words without Polish marks', () => {
  const ix = indexUnits({
    services: [{ id: 'srv', n: 'Serwer', k: 'usluga' }, { id: 'web', n: 'Aplikacja', k: 'usluga' }],
    functions: [{ id: 'srv-rules', svc: 'srv', th: 'http', n: 'Założenia dla agenta', steps: [{ id: 'k-srv-rules-1', n: 'Podaj spis' }, { n: 'Dopasuj zmianę' }] }],
  });
  const targets = systemTargets(ix);
  assert.deepEqual(targets.map((x) => [x.kind, x.address]), [
    ['service', 'u-srv'], ['function', 'f-srv-rules'], ['step', 'k-srv-rules-1'], ['step', 'k-srv-rules-2'], ['service', 'u-web'],
  ]);
  assert.equal(targets[3].where, 'Serwer › Założenia dla agenta');
  assert.deepEqual(findTargets(targets, 'zalozenia dopasuj').map((x) => x.address), ['k-srv-rules-2']);
  assert.deepEqual(findTargets(targets, 'APLIK').map((x) => x.address), ['u-web']);
  assert.equal(findTargets(targets, '').length, 5);
  assert.equal(findTargets(targets, '', 2).length, 2);
});

test('new assumptions go into a collection of the project or a group inside it', async () => {
  const { assumptionPlaces, featureGroups } = await import('../src/systemEdit.mjs');
  const nodes = [
    { id: 'hub', label: 'Założenia', type: 'group', parent: null },
    { id: 'tech', label: 'Technika', type: 'group', parent: 'hub' },
    { id: 'r1', label: 'A rule', type: 'assumption', parent: 'tech' },
    { id: 'app', label: 'Aplikacja', type: 'group', parent: null },
  ];
  assert.deepEqual(assumptionPlaces(nodes), [{ id: 'hub', path: 'Założenia' }, { id: 'tech', path: 'Założenia › Technika' }]);
  assert.deepEqual(featureGroups([{ id: 'g', type: 'group', label: 'Share', path: ['App'] }, { id: 'f', type: 'action', label: 'x', path: [] }]),
    [{ id: 'g', path: 'App › Share' }]);
});

test('the history is filtered by an element, a person and a period', async () => {
  const { filterHistory, historyPeople } = await import('../src/systemHistory.mjs');
  const entries = [
    { revision: 3, time: '2026-12-07T10:00:00Z', author: 'Ola', reviewer: 'Jan', reason: 'Nowy krok', changes: [{ address: 'k-a-1', label: 'Zapis' }] },
    { revision: 2, time: '2026-12-05T10:00:00Z', author: 'Jan', reviewer: 'Jan', reason: 'Założenia', changes: [{ address: 'z1', label: 'Łączność' }] },
    { task: true, time: '2026-12-06T10:00:00Z', actor: 'Agent', event: 'task_comment', task_id: 'T-1', comment: 'Postęp' },
  ];
  assert.deepEqual(historyPeople(entries), ['Agent', 'Jan', 'Ola']);
  assert.deepEqual(filterHistory(entries, { q: 'k-a-1' }).map((e) => e.revision), [3]);
  assert.deepEqual(filterHistory(entries, { q: 'lacznosc' }).map((e) => e.revision), [2]);
  assert.deepEqual(filterHistory(entries, { who: 'Ola' }).map((e) => e.revision), [3]);
  assert.equal(filterHistory(entries, { from: '2026-12-06', to: '2026-12-06' })[0].task_id, 'T-1');
});

test('the history keeps the events of tasks that came with a draft', async () => {
  const { isTaskEvent } = await import('../src/systemHistory.mjs');
  assert.equal(isTaskEvent({ event: 'task_comment' }), true);
  assert.equal(isTaskEvent({ event: 'task_change_accepted', proposal_id: 'p1' }), true);
  assert.equal(isTaskEvent({ event: 'tasks_pinned_to_system', proposal_id: 'p1' }), true);
  assert.equal(isTaskEvent({ event: 'approved', proposal_id: 'p1' }), false);
  assert.equal(isTaskEvent({ event: 'rejected', proposal_id: 'p1' }), false);
});

test('the filters of the history live in the address', async () => {
  const { readHistoryFilters, writeHistoryFilters } = await import('../src/systemHistory.mjs');
  const f = { q: 'krok', who: 'Ola', from: '2026-12-01', to: '', tasks: true, open: [12, 13] };
  const query = writeHistoryFilters(f);
  assert.equal(query, 'q=krok&who=Ola&from=2026-12-01&tasks=1&open=13%2C12');
  assert.deepEqual(readHistoryFilters(query), { ...f, open: [13, 12] });
  assert.deepEqual(readHistoryFilters('from=yesterday&open=x'), { q: '', who: '', from: '', to: '', tasks: false, open: [] });
  assert.equal(writeHistoryFilters(readHistoryFilters('')), '');
});

test('a note under a diagram is cut into lines that fit the frame, at spaces', async () => {
  const { wrapWords } = await import('../src/system.mjs');
  const note = 'Jeden wątek: funkcjonalności po kolei, tak jak przechodzi je użytkownik albo polecenie.';
  const lines = wrapWords(note, 40);
  assert.deepEqual(lines, ['Jeden wątek: funkcjonalności po kolei,', 'tak jak przechodzi je użytkownik albo', 'polecenie.']);
  assert.ok(lines.every((line) => line.length <= 40));
  assert.equal(lines.join(' '), note);
  // A text that fits stays one line, a word longer than the limit keeps a line of its own, an empty text gives none.
  assert.deepEqual(wrapWords('One thread.', 40), ['One thread.']);
  assert.deepEqual(wrapWords('a internationalisation b', 6), ['a', 'internationalisation', 'b']);
  assert.deepEqual(wrapWords('', 40), []);
  assert.deepEqual(wrapWords(null, 40), []);
});
