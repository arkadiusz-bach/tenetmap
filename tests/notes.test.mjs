import test from 'node:test';
import assert from 'node:assert/strict';
import {
  DEFAULT_FILTER,
  NOTE_CATEGORIES,
  artifactKindName,
  categoryFilterName,
  categoryName,
  confidenceName,
  debounced,
  digestParts,
  driftMark,
  elementIndex,
  filterChanged,
  foldContent,
  groupNotes,
  groupTitle,
  isHandoff,
  linkedElement,
  linkedTask,
  linksKey,
  noteBody,
  noteByline,
  noteChanges,
  noteCode,
  notePageParams,
  noteQuery,
  pageKindName,
  parseTags,
  scopeFilterName,
  statusFilterName,
  TASK_CHOICES,
  taskChoices,
  taskIndex,
} from '../src/knowledge/notes.mjs';
import {
  createNote,
  deleteNote,
  listNotes,
  pinNote,
  readKnowledge,
  reopenNote,
  resolveNote,
  updateNote,
} from '../src/knowledge/notesApi.mjs';

const NOW = Date.parse('2026-12-06T12:00:00Z');
const note = (fields) => ({
  id: 'mem-' + fields.title,
  projectId: 'orders',
  scope: 'long_term',
  category: 'decision',
  content: '',
  status: 'active',
  pinned: false,
  createdBy: 'Codex',
  updatedBy: 'Codex',
  ...fields,
});

test('the categories the server knows, handoffs first, and a category from a newer server keeps its word', () => {
  assert.deepEqual(NOTE_CATEGORIES,
    ['handoff', 'architecture', 'invariant', 'pitfall', 'decision', 'workflow', 'session_context', 'hypothesis']);
  assert.deepEqual(NOTE_CATEGORIES.map(categoryName),
    ['Handoff', 'Architecture', 'Invariant', 'Pitfall', 'Decision', 'Workflow', 'Session context', 'Hypothesis']);
  assert.deepEqual(NOTE_CATEGORIES.map(categoryFilterName),
    ['Handoffs', 'Architecture', 'Invariants', 'Pitfalls', 'Decisions', 'Workflows', 'Session context', 'Hypotheses']);
  assert.equal(categoryFilterName(''), 'All categories');
  // Unknown words, also those that name what every object has, stay as they are.
  for (const word of ['runbook', 'toString', 'constructor', '__proto__']) {
    assert.equal(categoryName(word), word);
    assert.equal(categoryFilterName(word), word);
  }
  assert.equal(categoryName(undefined), '');
  assert.equal(isHandoff({ category: 'handoff' }), true);
  assert.equal(isHandoff({ category: 'Handoff' }), false);
  assert.equal(isHandoff(null), false);
});

test('the names of the filters, the confidence and the kinds', () => {
  assert.deepEqual(['active', 'resolved', 'all'].map(statusFilterName), ['Active', 'Resolved', 'All']);
  assert.deepEqual(['', 'long_term', 'short_term'].map(scopeFilterName), ['All', 'Long-term', 'Short-term']);
  assert.deepEqual(['verified', 'inferred', 'high', 'medium', 'low', 'gut feeling', ''].map(confidenceName),
    ['verified', 'inferred', 'high', 'medium', 'low', 'gut feeling', '']);
  assert.deepEqual(['wiki', 'doc', 'slides'].map(pageKindName), ['Wiki', 'Documentation', 'slides']);
  assert.deepEqual(['html', 'reactflow', 'class_diagram', 'mermaid', 'markdown', 'code_report', 'video'].map(artifactKindName),
    ['HTML page', 'React Flow', 'Class diagram', 'Mermaid', 'Report', 'Code analysis', 'video']);
});

test('the filter becomes the query of the list: active by default, empty values left out', () => {
  assert.deepEqual(DEFAULT_FILTER, { status: 'active', category: '', scope: '', q: '', task: '', element: '' });
  assert.ok(Object.isFrozen(DEFAULT_FILTER));
  assert.equal(noteQuery('orders', DEFAULT_FILTER), 'project=orders&status=active');
  assert.equal(noteQuery('orders', { ...DEFAULT_FILTER, status: 'all' }), 'project=orders');
  assert.equal(noteQuery('orders', { ...DEFAULT_FILTER, status: 'resolved' }), 'project=orders&status=resolved');
  assert.equal(
    noteQuery('orders', { status: 'active', category: 'handoff', scope: 'short_term', q: '  idempotency key ', task: 'ORD-5', element: 'e-declined' }),
    'project=orders&status=active&scope=short_term&category=handoff&task=ORD-5&element=e-declined&q=idempotency+key',
  );
  // A filter without some of its fields (an older caller) asks for the default status and nothing else.
  assert.equal(noteQuery('orders', {}), 'project=orders&status=active');
  assert.equal(noteQuery('a&b', { q: 'x=1&y' }), 'project=a%26b&status=active&q=x%3D1%26y');
  assert.equal(filterChanged(DEFAULT_FILTER), false);
  assert.equal(filterChanged({ ...DEFAULT_FILTER, q: '  ' }), false);
  for (const change of [{ status: 'all' }, { category: 'pitfall' }, { scope: 'long_term' }, { q: 'x' }, { task: 'ORD-1' }, { element: 'pay' }]) {
    assert.equal(filterChanged({ ...DEFAULT_FILTER, ...change }), true, JSON.stringify(change));
  }
});

test('notes come pinned first, then handoffs, then the rest, then resolved ones, each newest first', () => {
  const notes = [
    note({ title: 'old', updatedAt: '2026-12-01T10:00:00Z' }),
    note({ title: 'handoff-old', category: 'handoff', updatedAt: '2026-12-02T10:00:00Z' }),
    note({ title: 'resolved-pinned', pinned: true, status: 'resolved', updatedAt: '2026-12-05T10:00:00Z' }),
    note({ title: 'new', updatedAt: '2026-12-04T10:00:00Z' }),
    note({ title: 'pinned-handoff', category: 'handoff', pinned: true, updatedAt: '2026-12-01T09:00:00Z' }),
    note({ title: 'handoff-new', category: 'handoff', updatedAt: '2026-12-03T10:00:00+02:00' }),
    note({ title: 'pinned', pinned: true, updatedAt: '2026-12-02T09:00:00Z' }),
    note({ title: 'newer-server', category: 'runbook', status: 'archived', updatedAt: '2026-12-03T00:00:00Z' }),
    note({ title: 'no-time' }),
    note({ title: 'created-only', createdAt: '2026-12-02T12:00:00Z' }),
  ];
  const groups = groupNotes(notes);
  assert.deepEqual(groups.map((group) => [group.key, group.notes.map((n) => n.title)]), [
    ['pinned', ['pinned', 'pinned-handoff']],
    ['handoffs', ['handoff-new', 'handoff-old']],
    ['notes', ['new', 'newer-server', 'created-only', 'old', 'no-time']],
    ['resolved', ['resolved-pinned']],
  ]);
  assert.deepEqual(groups.map((group) => groupTitle(group.key)), ['Pinned', 'Handoffs', 'Notes', 'Resolved']);
  // Equal times keep the server's order; empty groups are left out; nothing that is not a note gets in.
  const same = ['a', 'b', 'c'].map((title) => note({ title, updatedAt: '2026-12-01T10:00:00Z' }));
  assert.deepEqual(groupNotes([...same, null, 'x']), [{ key: 'notes', notes: same }]);
  assert.deepEqual(groupNotes(undefined), []);
  assert.deepEqual(groupNotes([]), []);
});

test('long content folds after eight lines, short content stays whole', () => {
  assert.deepEqual(foldContent('one\ntwo'), { text: 'one\ntwo', folded: false });
  assert.deepEqual(foldContent(undefined), { text: '', folded: false });
  const eight = Array.from({ length: 8 }, (_, i) => 'line ' + (i + 1)).join('\n');
  assert.deepEqual(foldContent(eight), { text: eight, folded: false });
  assert.deepEqual(foldContent(eight + '\n\n\n'), { text: eight + '\n\n\n', folded: false }, 'blank lines at the end do not count');
  const twelve = Array.from({ length: 12 }, (_, i) => 'line ' + (i + 1)).join('\n');
  assert.deepEqual(foldContent(twelve), { text: eight, folded: true });
  assert.deepEqual(foldContent(twelve, 4), { text: 'line 1\nline 2\nline 3\nline 4', folded: true });
  // A long paragraph takes as many lines as it wraps to, and is cut at a word with an ellipsis.
  const words = Array.from({ length: 400 }, (_, i) => 'word' + i).join(' ');
  const cut = foldContent(words);
  assert.equal(cut.folded, true);
  assert.ok(cut.text.endsWith('…'), cut.text.slice(-20));
  assert.ok(cut.text.length <= 8 * 96 + 1, String(cut.text.length));
  assert.ok(words.startsWith(cut.text.slice(0, -1)), 'the cut keeps the start of the text');
  assert.match(cut.text, /word\d+…$/, 'cut after a whole word');
  // A cut inside a fenced block of code closes the block, so the rest of the note does not turn into code.
  const code = 'Run this:\n```sh\n' + Array.from({ length: 12 }, (_, i) => 'step ' + i).join('\n') + '\n```\nDone.';
  const folded = foldContent(code);
  assert.equal(folded.folded, true);
  assert.equal(folded.text, 'Run this:\n```sh\nstep 0\nstep 1\nstep 2\nstep 3\nstep 4\nstep 5\n```');
  const tilde = foldContent('~~~\n' + 'x\n'.repeat(10));
  assert.ok(tilde.text.endsWith('\n~~~'), tilde.text);
});

test('who wrote a note, who changed it and when', () => {
  assert.deepEqual(
    noteByline({ createdBy: 'Codex', updatedBy: 'Codex', createdAt: '2026-12-06T09:00:00Z', updatedAt: '2026-12-06T10:00:00Z' }, NOW),
    { author: 'Codex', editor: '', at: '2026-12-06T10:00:00Z', when: '2 h ago', line: 'Codex · 2 h ago' },
  );
  assert.deepEqual(
    noteByline({ createdBy: 'Codex', updatedBy: 'Anna', updatedAt: '2026-12-04T10:00:00Z' }, NOW),
    { author: 'Codex', editor: 'Anna', at: '2026-12-04T10:00:00Z', when: '2 days ago', line: 'Codex · edited by Anna · 2 days ago' },
  );
  // A note handed to an agent names only who changed it last.
  assert.equal(noteByline({ updatedBy: 'Claude', updatedAt: '2026-12-06T11:59:30Z' }, NOW).line, 'Claude · a moment ago');
  // Missing or broken fields leave their part out.
  assert.deepEqual(noteByline({}, NOW), { author: '', editor: '', at: '', when: '', line: '' });
  assert.deepEqual(noteByline(null, NOW), { author: '', editor: '', at: '', when: '', line: '' });
  assert.deepEqual(noteByline({ createdBy: '  ', updatedBy: 7, updatedAt: 'not a time' }, NOW),
    { author: '', editor: '', at: '', when: '', line: '' });
  assert.equal(noteByline({ createdBy: 'Codex', createdAt: '2026-12-05T12:00:00Z' }, NOW).line, 'Codex · yesterday');
});

test('a drift mark only when the code the note cites moved on', () => {
  assert.equal(driftMark(undefined), null);
  assert.equal(driftMark({ status: 'fresh', commitsBehind: 0 }), null);
  assert.equal(driftMark({ status: 'unknown' }), null);
  assert.deepEqual(driftMark({ status: 'drifted', commitsBehind: 1 }), { commits: 1, text: '1 commit since the note' });
  assert.deepEqual(driftMark({ status: 'drifted', commitsBehind: 4 }), { commits: 4, text: '4 commits since the note' });
  assert.deepEqual(driftMark({ status: 'drifted' }), { commits: 0, text: 'The code changed since the note' });
});

test('the digest is shown as the server bounded it: every note once, in its order, handoffs apart', () => {
  assert.deepEqual(digestParts({}), { handoffs: [], notes: [], pages: [], artifacts: [], count: 0 });
  assert.deepEqual(digestParts(null), { handoffs: [], notes: [], pages: [], artifacts: [], count: 0 });
  assert.deepEqual(digestParts({ notes: 'x', pages: {}, artifacts: [null, 1] }),
    { handoffs: [], notes: [], pages: [], artifacts: [], count: 0 });
  const pages = [{ slug: 'payments/overview', kind: 'wiki', title: 'Payments', updatedAt: '2026-12-01T10:00:00Z' }];
  assert.deepEqual(digestParts({ pages }), { handoffs: [], notes: [], pages, artifacts: [], count: 1 });
  const notes = [
    { id: 'a', category: 'invariant', title: 'A' },
    { id: 'b', category: 'handoff', title: 'B', truncated: true },
    { id: 'c', category: 'runbook', title: 'C' },
    { id: 'd', category: 'handoff', title: 'D', pinned: true },
    { id: 'e', category: 'pitfall', title: 'E', pinned: true },
  ];
  const artifacts = [{ slug: 'flow', kind: 'mermaid', title: 'Flow', version: 3 }];
  const parts = digestParts({ notes, pages, artifacts, later: [{ id: 'z' }] });
  assert.deepEqual(parts.handoffs.map((n) => n.id), ['b', 'd']);
  assert.deepEqual(parts.notes.map((n) => n.id), ['a', 'c', 'e']);
  assert.equal(parts.count, 7);
  assert.equal(parts.handoffs[0], notes[1], 'the notes themselves, not copies cut again');
  assert.deepEqual([...parts.handoffs, ...parts.notes].map((n) => n.id).sort(), notes.map((n) => n.id).sort());
});

test('a note opens the memory page where it can be corrected', () => {
  assert.deepEqual(notePageParams({ taskId: 'ORD-5', elementId: 'pay' }), { for_task: 'ORD-5' });
  assert.deepEqual(notePageParams({ elementId: 'pay' }), { for_element: 'pay' });
  assert.deepEqual(notePageParams({ pinned: true }), {});
  assert.deepEqual(notePageParams(undefined), {});
});

test('the code a note cites: its citations with their lines, then the related paths not cited already', () => {
  assert.deepEqual(noteCode({}), []);
  assert.deepEqual(noteCode(undefined), []);
  const note = {
    citations: [{ path: 'pay/retry.go', startLine: 12, endLine: 30, symbol: 'Retry' }, { path: '' }, null, { path: 'pay/retry.go', startLine: 12 },
      { path: 'pay/client.go' }],
    relatedPaths: ['pay/retry.go', 'docs/payments.md', 'docs/payments.md', '', 7],
  };
  assert.deepEqual(noteCode(note), [
    { label: 'pay/retry.go:12', ref: { path: 'pay/retry.go', startLine: 12, symbol: 'Retry' } },
    { label: 'pay/client.go', ref: { path: 'pay/client.go', startLine: 1 } },
    { label: 'docs/payments.md', ref: { path: 'docs/payments.md', startLine: 1 } },
  ]);
});

test('the task picker offers every open task, newest first, and the task already chosen first', () => {
  const tasks = [
    { id: 'T-1', label: 'First', status: 'done' },
    { id: 'T-2', label: 'Second', status: 'todo' },
    { id: 'T-3', label: 'Third', status: 'canceled' },
    { id: 'T-4', label: 'Fourth', status: 'in_progress' },
    { id: 'T-5', label: 'Fifth', status: 'triage' },
    { id: 'T-6', label: 'Sixth', status: 'parked' },
  ];
  const ids = (list) => list.map((task) => task.id);
  // The project keeps its tasks in the order they were made: the newest is the last one.
  assert.deepEqual(ids(taskChoices(tasks, '')), ['T-6', 'T-5', 'T-4', 'T-2'], 'a status the app does not know counts as open');
  assert.deepEqual(ids(taskChoices(tasks, 'T-1')), ['T-1', 'T-6', 'T-5', 'T-4', 'T-2'], 'a closed task already chosen stays');
  assert.deepEqual(ids(taskChoices(tasks, 'T-4')), ['T-4', 'T-6', 'T-5', 'T-2'], 'the chosen task once, first');
  assert.deepEqual(ids(taskChoices(tasks, 'T-99')), ['T-6', 'T-5', 'T-4', 'T-2'], 'a task that is gone is not made up');
  assert.deepEqual(taskChoices(undefined, ''), []);

  // Thousands of tasks all go to the menu, which draws the first TASK_CHOICES matches of its search.
  assert.equal(TASK_CHOICES, 100);
  const many = Array.from({ length: 2500 }, (_, i) => ({ id: 'M-' + i, label: 'Task ' + i, status: 'todo' }));
  const offered = taskChoices(many, '');
  assert.equal(offered.length, 2500, 'every open task can be found');
  assert.equal(offered[0].id, 'M-2499');
  assert.equal(offered.at(-1).id, 'M-0');
  const chosen = taskChoices(many, 'M-0');
  assert.equal(chosen.length, 2500, 'the chosen task once');
  assert.equal(chosen[0].id, 'M-0');
  assert.equal(chosen[0], many[0], 'the tasks themselves');
});

test('editing a note sends only what the form changed, with the version of the note it opened at', async () => {
  const initial = { category: 'handoff', title: 'Retries', content: 'Left: the 5xx case.', taskId: 'ORD-5', elementId: '', tags: ['payments'] };
  assert.deepEqual(noteChanges(initial, { ...initial }), {}, 'nothing changed, nothing to send');
  assert.deepEqual(noteChanges(initial, { ...initial, title: ' Retries ', tags: ['payments'] }), {}, 'spaces around a title are no change');
  assert.deepEqual(noteChanges(initial, { ...initial, title: 'Retry rules' }), { title: 'Retry rules' });
  assert.deepEqual(noteChanges(initial, { ...initial, taskId: '', tags: ['payments', 'later'] }), { taskId: '', tags: ['payments', 'later'] });
  assert.deepEqual(noteChanges({ title: 'T', content: 'C' }, { category: 'architecture', title: 'T', content: 'C', taskId: '', elementId: '', tags: [] }),
    { category: 'architecture' }, 'fields the note did not have count as empty; a category given is sent');
  // The version goes with the change; the server refuses it when someone changed the note meanwhile.
  const { requests } = await sent(() => updateNote('orders', 'mem-7', { title: 'Retry rules' }, '2026-12-01T10:00:00Z'));
  assert.deepEqual(requests, [{ url: '/api/atlas/memories', method: 'POST',
    body: { id: 'mem-7', projectId: 'orders', title: 'Retry rules', expectedUpdatedAt: '2026-12-01T10:00:00Z' } }]);
});

test('the memory cards build their links again only when a task or a map element changes its name', () => {
  const project = {
    revision: 4,
    tasks: [{ id: 'ORD-5', label: 'Handle a payment retry', status: 'todo', updated_at: '2026-12-01T10:00:00Z' }],
    nodes: [{ id: 'pay', label: 'Payment', x: 10 }, { id: 'ok', label: 'Paid' }],
    edges: [{ id: 'e1', source: 'pay', target: 'ok' }],
  };
  const key = linksKey(project);
  // A poll brings a new document: the same names, the same key, whatever else moved.
  assert.equal(linksKey(JSON.parse(JSON.stringify(project))), key);
  assert.equal(linksKey({ ...project, tasks: [{ ...project.tasks[0], status: 'done', updated_at: 'later' }], nodes: [{ ...project.nodes[0], x: 99 }, project.nodes[1]] }), key);
  // A renamed or a new task, a renamed element and an arrow moved to other ends change it, though the revision does not move.
  assert.notEqual(linksKey({ ...project, tasks: [{ ...project.tasks[0], label: 'Retry payments' }] }), key);
  assert.notEqual(linksKey({ ...project, tasks: [...project.tasks, { id: 'ORD-6', label: 'New' }] }), key);
  assert.notEqual(linksKey({ ...project, nodes: [{ ...project.nodes[0], label: 'Payments' }, project.nodes[1]] }), key);
  assert.notEqual(linksKey({ ...project, edges: [{ ...project.edges[0], target: 'pay' }] }), key);
  assert.equal(linksKey(null), linksKey({}));
});

test('a debounced value is handed on once it stops changing, and a cancelled one never', () => {
  // A clock of the test's own: setTimeout and clearTimeout that run only when the test moves the time on.
  let now = 0;
  let waiting = [];
  const timers = {
    setTimeout(run, ms) {
      const timer = { run, at: now + ms };
      waiting.push(timer);
      return timer;
    },
    clearTimeout(timer) {
      waiting = waiting.filter((item) => item !== timer);
    },
  };
  const pass = (ms) => {
    now += ms;
    for (const timer of waiting.filter((item) => item.at <= now)) {
      waiting = waiting.filter((item) => item !== timer);
      timer.run();
    }
  };
  const heard = [];
  const search = debounced((value) => heard.push(value), 250, timers);

  search.push('p');
  pass(100);
  search.push('pa');
  pass(100);
  search.push('pay');
  pass(249);
  assert.deepEqual(heard, [], 'nothing while typing goes on');
  pass(1);
  assert.deepEqual(heard, ['pay'], 'only the last value, once');
  pass(1000);
  assert.deepEqual(heard, ['pay']);

  search.push('payments');
  search.cancel();
  pass(1000);
  assert.deepEqual(heard, ['pay'], 'a cancelled value is dropped');
  assert.equal(waiting.length, 0);
});

test('tags are read from a line separated by commas', () => {
  assert.deepEqual(parseTags(' payments, #testing ,, payments,\nlater '), ['payments', 'testing', 'later']);
  assert.deepEqual(parseTags(''), []);
  assert.deepEqual(parseTags(undefined), []);
});

test('a new note and a change name the project, and an empty link is sent to unlink it', () => {
  const values = { category: 'handoff', title: ' Retries ', content: ' Left: the 5xx case. ', taskId: 'ORD-5', elementId: '', tags: ['payments'] };
  assert.deepEqual(noteBody('orders', values), {
    projectId: 'orders', scope: 'long_term', category: 'handoff', title: 'Retries', content: 'Left: the 5xx case.', tags: ['payments'], taskId: 'ORD-5',
  });
  assert.deepEqual(noteBody('orders', { title: 'T', content: 'C' }),
    { projectId: 'orders', scope: 'long_term', category: 'architecture', title: 'T', content: 'C' });
  assert.deepEqual(noteBody('orders', values, 'mem-1'), {
    id: 'mem-1', projectId: 'orders', category: 'handoff', title: 'Retries', content: 'Left: the 5xx case.', tags: ['payments'], taskId: 'ORD-5', elementId: '',
  });
  // A category the app does not know is kept as it is when the note is changed.
  assert.equal(noteBody('orders', { ...values, category: 'runbook' }, 'mem-1').category, 'runbook');
});

test('the task and the map element a note is linked to, found or not', () => {
  const project = {
    tasks: [{ id: 'ORD-5', label: 'Handle a payment retry' }],
    nodes: [{ id: 'pay', label: 'Payment' }, { id: 'ok', label: 'Paid' }, { id: 'u-srv', label: 'Server' }],
    edges: [{ id: 'e1', source: 'pay', target: 'ok' }, { id: 'e2', source: 'pay', target: 'gone', label: 'Declined' }],
  };
  const tasks = taskIndex(project);
  const elements = elementIndex(project);
  assert.deepEqual(linkedTask(tasks, 'ORD-5'), { id: 'ORD-5', label: 'Handle a payment retry', found: true });
  assert.deepEqual(linkedTask(tasks, 'ORD-9'), { id: 'ORD-9', label: '', found: false });
  assert.equal(linkedTask(tasks, ''), null);
  assert.deepEqual(linkedElement(elements, 'pay'), { id: 'pay', name: 'Payment', found: true });
  assert.deepEqual(linkedElement(elements, 'e1'), { id: 'e1', name: 'Payment → Paid', found: true });
  assert.deepEqual(linkedElement(elements, 'e2'), { id: 'e2', name: 'Declined', found: true });
  assert.deepEqual(linkedElement(elements, 'old'), { id: 'old', name: 'old', found: false });
  // A note kept under the anchor of an element of the System (unit:<address>) is linked to the element whose id is
  // the address, as a note kept under the address is.
  assert.deepEqual(linkedElement(elements, 'u-srv'), { id: 'u-srv', name: 'Server', found: true });
  assert.deepEqual(linkedElement(elements, 'unit:u-srv'), { id: 'unit:u-srv', name: 'Server', found: true });
  assert.equal(linkedElement(elements, undefined), null);
  assert.equal(taskIndex(null).size, 0);
  assert.equal(elementIndex(undefined).size, 0);
});

// The request layer, with a fetch that records what is sent and answers with the given status and body.
async function sent(call, answer = { status: 200, body: {} }) {
  const requests = [];
  const realFetch = globalThis.fetch;
  globalThis.fetch = async (url, init = {}) => {
    requests.push({ url, method: init.method || 'GET', body: init.body ? JSON.parse(init.body) : undefined });
    return { ok: answer.status < 300, status: answer.status, json: async () => answer.body };
  };
  try {
    const result = await call();
    return { requests, result };
  } finally {
    globalThis.fetch = realFetch;
  }
}

test('resolve, reopen, pin and delete act on the note within its project', async () => {
  const cases = [
    [() => resolveNote('orders', 'mem-7'), '/api/atlas/memories/resolve', { projectId: 'orders', id: 'mem-7' }],
    [() => reopenNote('orders', 'mem-7'), '/api/atlas/memories', { id: 'mem-7', projectId: 'orders', status: 'active' }],
    [() => pinNote('orders', 'mem-7', true), '/api/atlas/memories', { id: 'mem-7', projectId: 'orders', pinned: true }],
    [() => pinNote('orders', 'mem-7', false), '/api/atlas/memories', { id: 'mem-7', projectId: 'orders', pinned: false }],
    [() => deleteNote('orders', 'mem-7'), '/api/atlas/memories/delete', { projectId: 'orders', id: 'mem-7' }],
    [() => createNote('orders', { category: 'pitfall', title: 'T', content: 'C' }), '/api/atlas/memories',
      { projectId: 'orders', scope: 'long_term', category: 'pitfall', title: 'T', content: 'C' }],
    // A change sends the fields it has; a link it does not name stays as it is.
    [() => updateNote('orders', 'mem-7', { category: 'pitfall', title: 'T', content: 'C', tags: [] }), '/api/atlas/memories',
      { id: 'mem-7', projectId: 'orders', category: 'pitfall', title: 'T', content: 'C', tags: [] }],
    [() => updateNote('orders', 'mem-7', { title: 'T', content: 'C', taskId: '', elementId: 'pay' }), '/api/atlas/memories',
      { id: 'mem-7', projectId: 'orders', title: 'T', content: 'C', taskId: '', elementId: 'pay' }],
  ];
  for (const [call, url, body] of cases) {
    const { requests } = await sent(call);
    assert.deepEqual(requests, [{ url, method: 'POST', body }]);
  }
});

test('the list and the digest are read with the filter and the subject', async () => {
  const listed = await sent(() => listNotes('orders', { ...DEFAULT_FILTER, task: 'ORD-5' }), { status: 200, body: [{ id: 'm' }] });
  assert.deepEqual(listed.requests, [{ url: '/api/atlas/memories?project=orders&status=active&task=ORD-5', method: 'GET', body: undefined }]);
  assert.deepEqual(listed.result, [{ id: 'm' }]);
  assert.deepEqual((await sent(() => listNotes('orders', DEFAULT_FILTER), { status: 200, body: null })).result, []);

  const task = await sent(() => readKnowledge('orders', { task: 'ORD-5' }), { status: 200, body: { notes: [{ id: 'm' }] } });
  assert.deepEqual(task.requests.map((r) => r.url), ['/api/atlas/knowledge?project=orders&task=ORD-5']);
  assert.deepEqual(task.result, { notes: [{ id: 'm' }] });
  const element = await sent(() => readKnowledge('orders', { element: 'e declined' }), { status: 200, body: [] });
  assert.deepEqual(element.requests.map((r) => r.url), ['/api/atlas/knowledge?project=orders&element=e+declined']);
  assert.deepEqual(element.result, {}, 'an answer that is not an object counts as nothing known');
});

test('a refusal of the server reaches the caller in its own words', async () => {
  await assert.rejects(
    sent(() => createNote('orders', { title: '', content: '' }), { status: 400, body: { error: 'Missing fields of the memory: title, content.' } }),
    (error) => error.message === 'Missing fields of the memory: title, content.' && error.status === 400,
  );
  await assert.rejects(sent(() => readKnowledge('orders', { task: 'ORD-5' }), { status: 404, body: null }),
    (error) => error.message === 'Connection error.' && error.status === 404);
  const realFetch = globalThis.fetch;
  globalThis.fetch = async () => {
    throw new TypeError('Failed to fetch');
  };
  try {
    await assert.rejects(listNotes('orders', DEFAULT_FILTER), (error) => error.message === 'Connection error.');
  } finally {
    globalThis.fetch = realFetch;
  }
});
