import test from 'node:test';
import assert from 'node:assert/strict';
import { assumptionsForHub, isAssumptionHub, projectAssumptionFilter, projectAssumptions } from '../src/assumptions.mjs';

const node = (id, type, parent = null, label = id) => ({ id, type, parent, label });
const relation = (source, target) => ({ source, target, relation: 'assumption' });
const project = {
  nodes: [
    { ...node('global', 'diagram'), diagram_kind: 'assumptions' },
    node('second', 'note', null, ' ZaŁoŻeNiA PrOjEkTu '),
    node('stage', 'diagram'),
    node('local', 'group', 'stage', ' ZAŁOŻENIA '),
    node('root-rule', 'assumption'),
    node('global-rule', 'assumption', 'global'),
    node('other-child', 'action', 'global'),
    node('link-out', 'note', 'stage'),
    node('link-in', 'decision', 'stage'),
    node('local-rule', 'assumption', 'local'),
    node('only-local-link', 'assumption'),
    node('shared', 'action', 'stage'),
    node('second-rule', 'assumption', 'second'),
    node('nested', 'assumption', 'global-rule'),
  ],
  edges: [
    relation('global', 'link-out'),
    relation('link-in', 'global'),
    relation('link-out', 'global'),
    relation('global', 'global-rule'),
    relation('local', 'only-local-link'),
    relation('second', 'shared'),
    relation('shared', 'local'),
    relation('global', 'global'),
    relation('global', 'missing'),
    { source: 'other-child', target: 'global' },
  ],
};
const ids = (nodes) => nodes.map((n) => n.id);

// A hub keeps its Polish name too: “Założenia” means “Assumptions”.
test('recognizes an explicit hub and the usual names in both languages, whatever their case', () => {
  for (const id of ['global', 'second', 'local']) {
    assert.equal(isAssumptionHub(project.nodes.find((n) => n.id === id)), true);
  }
  for (const label of [' Assumptions ', 'PROJECT assumptions', 'General Assumptions']) {
    assert.equal(isAssumptionHub(node('x', 'note', null, label)), true, label);
  }
  assert.equal(isAssumptionHub(null), false);
  assert.equal(isAssumptionHub(node('x', 'note', null, 'Assumptions of the module')), false);
  assert.equal(
    isAssumptionHub({ ...node('flow', 'diagram', null, 'Assumptions'), diagram_kind: 'flow' }),
    false,
  );
});

test('a hub collects its direct assumption children and both directions of a relation once', () => {
  assert.deepEqual(ids(assumptionsForHub(project, 'global')), ['global-rule', 'link-out', 'link-in']);
  assert.deepEqual(ids(assumptionsForHub(project, 'local')), ['local-rule', 'only-local-link', 'shared']);
  assert.deepEqual(assumptionsForHub(project, 'stage'), []);
  assert.deepEqual(assumptionsForHub(project, 'missing'), []);
});

test('the project view joins global hubs with free assumptions in the order of the map', () => {
  assert.deepEqual(ids(projectAssumptions(project)), [
    'root-rule',
    'global-rule',
    'link-out',
    'link-in',
    'only-local-link',
    'shared',
    'second-rule',
  ]);
  const nodes = [node('rule', 'assumption'), node('group', 'group'), node('child', 'assumption', 'group')];
  assert.deepEqual(projectAssumptions({ nodes }), [nodes[0]]);
  assert.deepEqual(projectAssumptions({ nodes: [] }), []);
});

test('groups organize the assumptions within one collection', () => {
  const project = {
    nodes: [
      node('rule', 'assumption', 'subgroup'),
      node('untyped', 'action', 'subgroup'),
      node('subgroup', 'group', 'group'),
      node('group', 'group', 'global'),
      node('global', 'group', null, 'General assumptions'),
      node('local', 'group', 'group', 'Assumptions'),
      node('local-group', 'group', 'local'),
      node('local-rule', 'assumption', 'local-group'),
      node('action', 'action', 'group'),
      node('action-group', 'group', 'action'),
      node('action-rule', 'assumption', 'action-group'),
    ],
    edges: [relation('rule', 'global'), relation('global', 'rule'), relation('group', 'untyped')],
  };
  assert.deepEqual(ids(projectAssumptions(project)), ['rule']);
  assert.deepEqual(ids(assumptionsForHub(project, 'global')), ['rule']);
  assert.deepEqual(ids(assumptionsForHub(project, 'local')), ['local-rule']);
  assert.deepEqual(ids(projectAssumptions({ ...project, edges: [] })), ['rule']);
  const appliesToProject = projectAssumptionFilter(project);
  assert.equal(appliesToProject(node('new', 'assumption', 'subgroup')), true);
  assert.equal(appliesToProject(node('new', 'assumption', 'local-group')), false);
});
