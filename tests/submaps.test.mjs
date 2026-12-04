import test from 'node:test';
import assert from 'node:assert/strict';
import { containingLevel, highlightedGroupNodes, isFolderHeader, pathTo, projectLevel, visibleNodeTypes } from '../src/submaps.mjs';

const node = (id, parent = null, type = 'action') => ({ id, parent, type, x: 30, y: 80 });
const edge = (id, source, target) => ({ id, source, target, label: id });
test('selecting a group highlights visible members, selecting a member highlights its group chain', () => {
  const nodes = new Map([
    node('ops', null, 'group'), node('pay', 'ops', 'group'), node('card', 'pay'), node('receipt', 'ops'),
    node('unrelated'),
  ].map((item) => [item.id, item]));
  const children = new Map([['ops', ['pay', 'receipt']], ['pay', ['card']]]);
  const folded = new Set(['pay']);
  assert.deepEqual(highlightedGroupNodes(nodes, children, folded, 'ops'), new Set(['pay', 'receipt']));
  assert.deepEqual(highlightedGroupNodes(nodes, children, new Set(), 'card'), new Set(['ops', 'pay']));
  assert.deepEqual(highlightedGroupNodes(nodes, children, folded, 'unrelated'), new Set());
});
const project = {
  nodes: [
    node('cart'),
    node('pay'),
    node('try', 'pay'),
    node('retry', 'try'),
    node('ops', null, 'group'),
    node('ship', 'ops'),
    node('label', 'ship'),
    node('api', 'pay', 'group'),
    node('bank', 'api'),
  ],
  edges: [
    edge('e-entry', 'cart', 'try'),
    edge('e-internal', 'try', 'bank'),
    edge('e-deep', 'retry', 'bank'),
    edge('e-self', 'bank', 'bank'),
    edge('e-out', 'bank', 'label'),
  ],
  tasks: [{ id: 'todo', anchors: ['retry', 'try', 'e-deep'] }],
};
const ids = (items) => items.map((item) => item.id).sort();

test('preserves local coordinates, inline groups and stable boundary-edge IDs', () => {
  const original = structuredClone(project);
  const root = projectLevel(project, [], null);
  assert.deepEqual(ids(root.nodes), ['cart', 'ops', 'pay', 'ship']);
  assert.deepEqual(root.edges, [edge('e-entry', 'cart', 'pay'), edge('e-out', 'pay', 'ship')]);
  assert.deepEqual(root.tasks[0].anchors, ['pay']);
  assert.equal(root.submapCounts.pay, 2);
  assert.deepEqual(root.changes, []);
  const pay = projectLevel(project, [], 'pay');
  assert.deepEqual(ids(pay.nodes), ['api', 'bank', 'try']);
  assert.equal(pay.nodes.find((n) => n.id === 'api').parent, null);
  assert.equal(pay.nodeParents.get('api'), 'pay');
  assert.equal(pay.nodeParents.get('bank'), 'api');
  const groupTab = projectLevel(project, [], 'api');
  assert.equal(groupTab.nodes[0].parent, null);
  assert.equal(groupTab.nodeParents.get('bank'), 'api');
  assert.deepEqual(
    pay.nodes.find((n) => n.id === 'bank'),
    node('bank', 'api'),
  );
  assert.deepEqual(pay.edges, [
    edge('e-internal', 'try', 'bank'),
    edge('e-deep', 'try', 'bank'),
    edge('e-self', 'bank', 'bank'),
  ]);
  assert.deepEqual(pay.tasks[0].anchors, ['try', 'e-deep']);
  assert.deepEqual(
    pathTo(project.nodes, 'bank').map((n) => n.id),
    ['pay', 'api', 'bank'],
  );
  assert.equal(containingLevel(project.nodes, 'bank'), 'pay');
  assert.equal(containingLevel(project.nodes, 'ship'), null);
  assert.equal(containingLevel(project.nodes, 'retry'), 'try');
  assert.deepEqual(project, original);
});

test('moving an ordinary node between levels keeps both versions addressable for review', () => {
  const old = project.nodes.find((n) => n.id === 'try');
  const moved = { ...old, parent: 'ship', x: 250 };
  const draft = [{ kind: 'node', id: 'try', before: old, after: moved }];
  const root = projectLevel(project, draft, null);
  assert.deepEqual(
    root.changes.find((c) => c.id === 'e-entry'),
    {
      kind: 'edge',
      id: 'e-entry',
      before: edge('e-entry', 'cart', 'pay'),
      after: edge('e-entry', 'cart', 'ship'),
    },
  );
  assert.equal(root.submapCounts.ship, 2);
  const oldLevel = projectLevel(project, draft, 'pay');
  assert.equal(oldLevel.nodeParents.get('try'), 'pay');
  assert.deepEqual(
    oldLevel.changes.find((c) => c.id === 'try'),
    {
      kind: 'node',
      id: 'try',
      before: { ...old, parent: null },
      after: null,
    },
  );
  const newLevel = projectLevel(project, draft, 'ship');
  assert.equal(newLevel.nodeParents.get('try'), 'ship');
  assert.deepEqual(
    newLevel.changes.find((c) => c.id === 'try'),
    {
      kind: 'node',
      id: 'try',
      before: null,
      after: { ...moved, parent: null },
    },
  );
});

test('added and removed descendants are shown on their own level in the draft', () => {
  const before = project.nodes.find((n) => n.id === 'retry');
  const added = node('new', 'try');
  const changes = [
    { kind: 'node', id: 'retry', before, after: null },
    { kind: 'node', id: 'new', before: null, after: added },
  ];
  const view = projectLevel(project, changes, 'try');
  assert.deepEqual(
    view.changes.filter((c) => c.kind === 'node'),
    [
      { kind: 'node', id: 'retry', before: { ...before, parent: null }, after: null },
      { kind: 'node', id: 'new', before: null, after: { ...added, parent: null } },
    ],
  );
  assert.equal(view.submapCounts.new, 0);
  assert.equal(view.submapCounts.retry, 0);
});

const link = (id, source, target) => ({ ...edge(id, source, target), relation: 'assumption' });
const rulesProject = {
  nodes: [
    { ...node('rules'), label: ' Project assumptions ' },
    node('group', 'rules', 'group'), { ...node('child', 'group'), y: 450 },
    node('other'), node('remote', 'other'), node('remote-child', 'remote'), node('peer', 'other'),
    { ...node('local', 'other', 'diagram'), diagram_kind: 'assumptions' },
  ],
  edges: [
    link('out', 'rules', 'remote'), link('back', 'remote', 'rules'), link('peer-link', 'peer', 'rules'),
    link('group-link', 'rules', 'group'), link('child-link', 'rules', 'child'), link('self', 'rules', 'rules'),
    link('local-link', 'remote', 'local'), edge('unrelated', 'remote', 'peer'),
  ],
  tasks: [{ id: 'todo', anchors: ['remote', 'unrelated'] }],
};

test('assumption hubs show original children and isolated references below them in both directions', () => {
  const saved = structuredClone(rulesProject);
  const rules = projectLevel(rulesProject, [], 'rules');
  assert.deepEqual(ids(rules.nodes), ['child', 'group', 'peer', 'remote']);
  const [peer, remote] = rules.nodes.filter((n) => n.externalReference);
  assert.equal(peer.id, 'peer');
  assert.equal(remote.id, 'remote');
  assert.equal(peer.parent, null);
  assert.equal(rules.nodeParents.get(peer.id), 'other');
  assert.equal(peer.y, remote.y);
  assert(peer.y > 80 + 450);
  assert.notEqual(peer.x, remote.x);
  assert.equal(rules.nodes.find((n) => n.id === 'child').externalReference, undefined);
  assert.deepEqual(rules.edges, []);
  assert.deepEqual(rules.tasks[0].anchors, ['remote']);
  assert.equal(rules.submapCounts.remote, 1);
  assert.equal(projectLevel(rulesProject, [], 'other').submapCounts.local, 1);
  assert.deepEqual(ids(projectLevel(rulesProject, [], 'local').nodes), ['remote']);
  assert.deepEqual(rulesProject, saved);
});

test('reviewing hub relations preserves unchanged reference slots and captures links with no children', () => {
  const old = rulesProject.edges.find((e) => e.id === 'peer-link');
  const moved = rulesProject.nodes.find((n) => n.id === 'child');
  const proposal = [
    { kind: 'edge', id: old.id, before: old, after: { ...old, relation: null } },
    { kind: 'node', id: moved.id, before: moved, after: { ...moved, y: 750 } },
    { kind: 'edge', id: 'new-link', before: null, after: link('new-link', 'rules', 'other') },
  ];
  const draft = projectLevel(rulesProject, proposal, 'rules');
  assert.deepEqual(ids(draft.changes), ['child', 'other', 'peer']);
  assert.equal(draft.changes.find((c) => c.id === 'peer').before.externalReference, true);
  assert.equal(draft.changes.find((c) => c.id === 'other').after.externalReference, true);
});

test('the legend follows folded groups and types in a proposal preview', () => {
  const group = node('folder', null, 'group');
  const stop = node('stop', 'folder', 'end');
  const level = { nodes: [group, stop], changes: [{kind: 'node', id: 'stop', before: stop, after: {...stop, type: 'blocked_end'}}] };
  assert.deepEqual(visibleNodeTypes(level, ['folder']), new Set(['group']));
  assert.deepEqual(visibleNodeTypes(level, []), new Set(['group', 'blocked_end']));
});

test('the main map identifies an assumptions collection separately from ordinary folders', () => {
  const hub = { ...node('rules', null, 'group'), label: 'General assumptions' };
  const entry = node('rule', 'rules', 'assumption');
  const folder = { ...node('other', null, 'group'), label: 'Checkout' };
  const level = {nodes: [hub, entry, folder], changes: []};
  assert.deepEqual(visibleNodeTypes(level, ['rules']), new Set(['assumption_hub', 'group']));
  assert.deepEqual(visibleNodeTypes(level, []), new Set(['assumption_hub', 'assumption', 'group']));
});

test('hiding structural folders reveals nested card types despite stored folds', () => {
  const outer = { ...node('rules', null, 'group'), label: 'General assumptions' };
  const inner = node('chapter', 'rules', 'group');
  const card = node('card', 'chapter', 'action');
  const level = { nodes: [outer, inner, card], changes: [] };
  const folded = [outer.id, inner.id];
  assert.deepEqual(visibleNodeTypes(level, folded, true), new Set(['action']));

  const empty = node('empty', 'chapter', 'group');
  const shortcut = { ...outer, id: 'ref', externalReference: true };
  level.nodes.push(empty, shortcut);
  assert.deepEqual(visibleNodeTypes(level, folded, true), new Set(['action', 'group', 'assumption_hub']));
  const children = new Map([[outer.id, [inner.id]], [card.id, ['own-map']], [shortcut.id, ['remote-card']]]);
  assert.equal(isFolderHeader(outer, children), true);
  assert.equal(isFolderHeader(empty, children), false);
  assert.equal(isFolderHeader(card, children), false);
  assert.equal(isFolderHeader(shortcut, children), false);
});
