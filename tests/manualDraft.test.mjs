import test from 'node:test';
import assert from 'node:assert/strict';
import { previewDraft, compileDraft } from '../src/manualDraft.mjs';

const diagram = {
  id: 'map',
  revision: 3,
  name: 'Mapa',
  nodes: [
    { id: 'root', type: 'action', x: 30, y: 30, parent: null, label: 'Process' },
    { id: 'section', type: 'group', x: 10, y: 30, parent: 'root', label: 'Group' },
    { id: 'leaf', type: 'action', x: 12, y: 12, parent: 'section', label: 'Step' },
    { id: 'other', type: 'action', x: 300, y: 30, parent: null, label: 'Second process' },
  ],
  edges: [
    { id: 'path', source: 'root', target: 'other', label: 'Next' },
    { id: 'nested', source: 'leaf', target: 'other', label: 'Done' },
  ],
  tasks: [{ id: 't', status: 'todo', owner: 'Anna', anchors: ['section', 'nested', 'other'] }],
};
const op = (kind, id, action, values) => ({ kind, id, op: action, ...(values && { values }) });

test('an isolated node can be added, moved, connected and renamed across several edits before publication', () => {
  const snapshot = structuredClone(diagram);
  const added = previewDraft(diagram, [op('node', 'new', 'add', { label: 'Standalone' })]);
  assert.deepEqual(added.edges, diagram.edges);
  assert.deepEqual(added.nodes.at(-1), {
    id: 'new',
    label: 'Standalone',
    type: 'action',
    x: 0,
    y: 150,
    description: '',
    assumptions: [],
    parent: null,
    owner: null,
  });
  const working = previewDraft(added, [
    op('node', 'new', 'update', { label: 'New name', parent: 'root', x: 25, y: 35 }),
    op('edge', 'to-new', 'add', { source: 'root', target: 'new' }),
    op('task', 't', 'update', { anchors: ['new', 'to-new'] }),
  ]);
  const compiled = compileDraft(diagram, working);
  assert.deepEqual(
    compiled.map(({ op, kind }) => [op, kind]),
    [
      ['add', 'node'],
      ['add', 'edge'],
      ['update', 'task'],
    ],
  );
  assert.equal(compiled[0].values.label, 'New name');
  assert.equal(compiled[0].values.x, 25);
  assert.ok(compiled.every(({ values }) => !Object.hasOwn(values, 'id')));
  assert.deepEqual(previewDraft(diagram, compiled), working);
  assert.deepEqual(diagram, snapshot);
  assert.deepEqual(added.nodes.at(-1).label, 'Standalone');
});

test('removing a parent cascades once, while reparented children and reassigned task anchors survive', () => {
  const working = previewDraft(diagram, [
    op('node', 'root', 'remove'),
    op('node', 'leaf', 'update', { parent: 'other' }),
    op('task', 't', 'update', { anchors: ['other', 'leaf'] }),
  ]);
  assert.deepEqual(
    working.nodes.map((n) => n.id),
    ['leaf', 'other'],
  );
  assert.deepEqual(
    working.edges.map((e) => e.id),
    ['nested'],
  );
  const compiled = compileDraft(diagram, working);
  assert.equal(compiled.length, 3);
  assert.deepEqual(
    compiled.filter((e) => e.op === 'remove'),
    [op('node', 'root', 'remove')],
  );
  assert.deepEqual(previewDraft(diagram, compiled), working);

  const cascade = previewDraft(diagram, [op('node', 'root', 'remove')]);
  assert.deepEqual(cascade.tasks[0].anchors, ['other']);
  assert.deepEqual(compileDraft(diagram, cascade), [op('node', 'root', 'remove')]);
});

test('an edge moved away from a removed endpoint and its task survive review', () => {
  const working = previewDraft(diagram, [
    op('node', 'leaf', 'remove'),
    op('edge', 'nested', 'update', { source: 'root' }),
  ]);
  assert.deepEqual(working.tasks[0].anchors, diagram.tasks[0].anchors);
  const compiled = compileDraft(diagram, working);
  assert.deepEqual(previewDraft(diagram, compiled), working);
  assert.deepEqual(compiled[1], op('edge', 'nested', 'update', { source: 'root' }));
});

test('clearing a sequence compiles as null, restoring it cancels the edit', () => {
  const sequence = { participants: ['A', 'B'], messages: [{ from: 'A', to: 'B', label: 'OK' }] };
  const base = previewDraft(diagram, [op('node', 'root', 'update', { sequence })]);
  const cleared = previewDraft(base, [op('node', 'root', 'update', { sequence: null })]);
  assert.equal(Object.hasOwn(cleared.nodes[0], 'sequence'), false);
  assert.deepEqual(compileDraft(base, cleared), [op('node', 'root', 'update', { sequence: null })]);
  const restored = previewDraft(cleared, [
    op('node', 'root', 'update', {
      sequence: { messages: sequence.messages, participants: sequence.participants },
    }),
  ]);
  assert.deepEqual(compileDraft(base, restored), []);
});

test('adding and removing a new subtree drops its nodes, edges and temporary task anchor', () => {
  const working = previewDraft(diagram, [
    op('node', 'new-root', 'add', { label: 'Process' }),
    op('node', 'new-leaf', 'add', { label: 'Step', parent: 'new-root' }),
    op('edge', 'new-path', 'add', { source: 'new-leaf', target: 'other' }),
    op('task', 't', 'update', { anchors: [...diagram.tasks[0].anchors, 'new-path'] }),
  ]);
  const canceled = previewDraft(working, [op('node', 'new-root', 'remove')]);
  assert.deepEqual(compileDraft(diagram, canceled), []);
});

test('a stale operation is reported before the working copy is replaced', () => {
  const snapshot = structuredClone(diagram);
  assert.throws(
    () => previewDraft(diagram, [op('node', 'missing', 'update', { label: 'A' })]),
    /no longer exists/,
  );
  assert.throws(() => previewDraft(diagram, [op('node', 'root', 'add', { label: 'A' })]), /already exists/);
  assert.throws(() => compileDraft({ ...diagram, revision: 4 }, diagram), /base revision/);
  assert.throws(() => compileDraft({ ...diagram, id: 'another' }, diagram), /another project/);
  assert.deepEqual(diagram, snapshot);
});
