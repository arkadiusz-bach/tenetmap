// The difference between two versions of a scenario's logic (TEN-72): the logic of a task's branch against main, of
// main against the map, of a draft against the map. diffLogic lays both trees over each other: one tree in the order
// of the code with every node of the new version and every node of the old one that is gone, each marked
//   _d: 'added' | 'removed' | 'changed' | 'moved' (only its line moved) | undefined (the same)
//   _was: the node of the old version (changed, moved), _fields: [{field, before, after}] of a changed node.
// The view Logic draws that tree (src/scenarioLogic.mjs logicLayout keeps the marks in the node's src) and lists the
// changes; sourceOf and lineURL below say in which repository and commit a line of code is.

// What a node says: two nodes with the same key are the same node, perhaps on another line.
const keyOf = (n) => [n.t, n.in || '', n.l || '', n.c || '', n.to || '', n.k || ''].join('\x1f');
// The fields compared besides the key; line and file only move a node.
const FIELDS = ['t', 'in', 'l', 'c', 'to', 'k', 'v', 's', 'code', 'join'];
const same = (a, b) => JSON.stringify(a ?? null) === JSON.stringify(b ?? null);

const valid = (n) => n && typeof n === 'object' && typeof n.t === 'string';

// The longest common subsequence of two lists by a key: the pairs [i, j] in order.
function lcs(a, b, key) {
  const ka = a.map(key);
  const kb = b.map(key);
  const n = a.length;
  const m = b.length;
  const dp = Array.from({ length: n + 1 }, () => new Array(m + 1).fill(0));
  for (let i = n - 1; i >= 0; i--) {
    for (let j = m - 1; j >= 0; j--) dp[i][j] = ka[i] === kb[j] ? dp[i + 1][j + 1] + 1 : Math.max(dp[i + 1][j], dp[i][j + 1]);
  }
  const pairs = [];
  for (let i = 0, j = 0; i < n && j < m;) {
    if (ka[i] === kb[j]) {
      pairs.push([i, j]);
      i++;
      j++;
    } else if (dp[i + 1][j] >= dp[i][j + 1]) i++;
    else j++;
  }
  return pairs;
}

// A whole subtree marked as added or removed.
function mark(node, d) {
  // a removed node keeps the node of the old version it is, so the changes of several tasks meet on it (overlayTasks)
  const out = d === 'removed' ? { ...node, _d: d, _was: node } : { ...node, _d: d };
  if (Array.isArray(node.do)) out.do = node.do.filter(valid).map((n) => mark(n, d));
  if (Array.isArray(node.br)) out.br = node.br.map((b) => ({ ...b, _d: d, do: (b?.do || []).filter(valid).map((n) => mark(n, d)) }));
  return out;
}

// Two versions of one node: the fields that differ, its children laid over each other.
function pair(a, b) {
  const fields = [];
  for (const f of FIELDS) if (!same(a[f], b[f])) fields.push({ field: f, before: a[f], after: b[f] });
  const out = { ...b, _was: a };
  if (Array.isArray(a.do) || Array.isArray(b.do)) out.do = list(a.do, b.do);
  if (Array.isArray(a.br) || Array.isArray(b.br)) {
    const { branches, changed } = branchesOf(a.br || [], b.br || []);
    out.br = branches;
    for (const c of changed) fields.push(c);
  }
  if (fields.length) {
    out._d = 'changed';
    out._fields = fields;
  } else if (!same(a.line, b.line) || !same(a.file, b.file)) out._d = 'moved';
  return out;
}

// The branches of a decision or a fork: matched by their guard, else by their place; a branch only in one version is
// added or removed with all its nodes, and a guard or error branch that changed is a change of the node.
function branchesOf(before, after) {
  const a = before.filter(Boolean);
  const b = after.filter(Boolean);
  const pairs = lcs(a, b, (x) => x.g || '');
  const out = [];
  const changed = [];
  let i = 0;
  let j = 0;
  const flush = (ui, uj) => {
    // between two matched branches: pair the rest by place, then what is left over
    while (i < ui && j < uj) {
      changed.push({ field: 'br', before: a[i].g, after: b[j].g });
      out.push({ ...b[j], _was: a[i], do: list(a[i].do, b[j].do) });
      i++;
      j++;
    }
    for (; i < ui; i++) {
      changed.push({ field: 'br', before: a[i].g, after: undefined });
      out.push({ ...a[i], _d: 'removed', do: (a[i].do || []).filter(valid).map((n) => mark(n, 'removed')) });
    }
    for (; j < uj; j++) {
      changed.push({ field: 'br', before: undefined, after: b[j].g });
      out.push({ ...b[j], _d: 'added', do: (b[j].do || []).filter(valid).map((n) => mark(n, 'added')) });
    }
  };
  for (const [pi, pj] of pairs) {
    flush(pi, pj);
    if (!same(a[pi].v, b[pj].v)) changed.push({ field: 'v', before: a[pi].v, after: b[pj].v });
    out.push({ ...b[pj], _was: a[pi], do: list(a[pi].do, b[pj].do) });
    i = pi + 1;
    j = pj + 1;
  }
  flush(a.length, b.length);
  return { branches: out, changed };
}

// Two lists of nodes laid over each other: the nodes both have (same key) stay in place; between them a node of the
// same kind in the same lane, or of the same kind and label in another lane, is a pair that changed; the rest of the
// old list is removed and of the new list added, the removed first, as a diff of text shows them.
function list(before, after) {
  const a = (before || []).filter(valid);
  const b = (after || []).filter(valid);
  const pairs = lcs(a, b, keyOf);
  const out = [];
  let i = 0;
  let j = 0;
  const gap = (ui, uj) => {
    const olds = a.slice(i, ui);
    const news = b.slice(j, uj);
    const used = new Set();
    const match = new Map(); // index in news → old node
    const label = (x) => x.l || x.c || '';
    for (const want of [(x, y) => x.t === y.t && (x.in || '') === (y.in || ''), (x, y) => x.t === y.t && label(x) === label(y)]) {
      let from = 0;
      news.forEach((n, k) => {
        if (match.has(k)) return;
        for (let o = from; o < olds.length; o++) {
          if (!used.has(o) && want(olds[o], n)) {
            used.add(o);
            match.set(k, olds[o]);
            from = o + 1;
            break;
          }
        }
      });
    }
    olds.forEach((n, o) => { if (!used.has(o)) out.push(mark(n, 'removed')); });
    news.forEach((n, k) => out.push(match.has(k) ? pair(match.get(k), n) : mark(n, 'added')));
    i = ui;
    j = uj;
  };
  for (const [pi, pj] of pairs) {
    gap(pi, pj);
    out.push(pair(a[pi], b[pj]));
    i = pi + 1;
    j = pj + 1;
  }
  gap(a.length, b.length);
  return out;
}

/**
 * The logic of after laid over that of before (either may be null): {logic, counts, changes}. logic has the lanes of
 * after and those only before had (marked removed), and the merged tree of nodes; counts {added, removed, changed,
 * moved}; changes lists the marked nodes in the order of the tree.
 */
export function diffLogic(before, after) {
  const lanesA = (before?.lanes || []).filter((l) => l && l.id);
  const lanesB = (after?.lanes || []).filter((l) => l && l.id);
  const had = new Set(lanesA.map((l) => l.id));
  const has = new Set(lanesB.map((l) => l.id));
  const lanes = [
    ...lanesB.map((l) => (had.has(l.id) || !before ? l : { ...l, _d: 'added' })),
    ...lanesA.filter((l) => !has.has(l.id)).map((l) => ({ ...l, _d: 'removed' })),
  ];
  const nodes = list(before?.nodes, after?.nodes);
  const counts = { added: 0, removed: 0, changed: 0, moved: 0 };
  const changes = [];
  const walk = (items) => {
    for (const n of items || []) {
      if (n._d) {
        counts[n._d]++;
        changes.push(n);
      }
      walk(n.do);
      for (const b of n.br || []) walk(b.do);
    }
  };
  walk(nodes);
  return { logic: { ...(after || before || {}), lanes, nodes }, counts, changes };
}

/** Whether a diff has anything to show beyond lines that moved. */
export const hasChanges = (counts) => Boolean(counts && (counts.added || counts.removed || counts.changed));

/** A short text of the counts, for the review of a draft: "+1 · −2 · ~3 · 30 moved". */
export function countsText(counts, tr) {
  const parts = [];
  if (counts.added) parts.push(tr.added(counts.added));
  if (counts.removed) parts.push(tr.removed(counts.removed));
  if (counts.changed) parts.push(tr.changed(counts.changed));
  if (counts.moved) parts.push(tr.moved(counts.moved));
  return parts.length ? parts.join(' · ') : tr.none();
}

// ---- where a line of code is

/**
 * The repository and commit a file was read from: the source whose paths have the file, else the only source.
 * sources are those of the logic (logic_source of a draft, or of a run): {repo, ref, commit, paths, task_branch}.
 */
export function sourceOf(sources, file) {
  const list = (sources || []).filter((s) => s && s.repo);
  if (file) {
    const own = list.find((s) => Array.isArray(s.paths) && s.paths.includes(file));
    if (own) return own;
  }
  return list.length === 1 ? list[0] : null;
}

/** The address of a line on GitHub, at the commit the logic was read at (else at its ref); null without a source. */
export function lineURL(source, file, line) {
  if (!source || !file || !/^[\w.-]+\/[\w.-]+$/.test(source.repo)) return null;
  const at = source.commit || source.ref;
  if (!at) return null;
  const segments = (text) => text.split('/').map(encodeURIComponent).join('/');
  return 'https://github.com/' + source.repo + '/blob/' + segments(at) + '/' + segments(file) + (line ? '#L' + Number(line) : '');
}

/** The address of a commit on GitHub. */
export function commitURL(source) {
  if (!source?.commit || !/^[\w.-]+\/[\w.-]+$/.test(source.repo)) return null;
  return 'https://github.com/' + source.repo + '/commit/' + encodeURIComponent(source.commit);
}

// ---- the source of the logic in the address of the page: src=main, src=tasks:TEN-7,TEN-9, src=draft:<id>[@<version>]

/**
 * The source an address names: {kind: 'main'|'plan'|'tasks'|'draft', tasks, draft, version}. main is what is in the
 * code of main, the view's own (no src); plan lays the plan's differences over it, where a task plans what the code
 * does not have yet; tasks the changes of the chosen tasks laid over main (an old src=task:X is one); draft one draft.
 */
export function readSource(value) {
  const v = String(value || '');
  if (v === 'plan') return { kind: 'plan' };
  let m = /^tasks?:(.+)$/.exec(v);
  if (m) {
    const tasks = [...new Set(m[1].split(',').map((x) => x.trim()).filter(Boolean))];
    return tasks.length ? { kind: 'tasks', tasks } : { kind: 'main' };
  }
  m = /^draft:([\w-]+)(?:@(\d+))?$/.exec(v);
  if (m) return { kind: 'draft', draft: m[1], version: m[2] ? Number(m[2]) : null };
  return { kind: 'main' };
}

/** The value of src for a source; '' for what is in the code, which the address leaves out. */
export function writeSource(src) {
  if (!src || src.kind === 'main') return '';
  if (src.kind === 'plan') return 'plan';
  if (src.kind === 'tasks') return src.tasks?.length ? 'tasks:' + src.tasks.join(',') : '';
  if (src.kind === 'draft') return src.draft ? 'draft:' + src.draft + (src.version ? '@' + src.version : '') : '';
  return '';
}

/**
 * The query of GET /api/projects/{id}/units/logic for a scenario and a source. The tasks are read all at once (every
 * task with a draft of logic, with main under them): the view lists them with their counts and lays the chosen ones
 * over main.
 */
export function sourceQuery(scenario, src) {
  const q = new URLSearchParams({ scenario, source: src.kind === 'plan' ? 'main' : src.kind });
  if (src.kind === 'draft') {
    q.set('draft', src.draft);
    if (src.version) q.set('version', String(src.version));
  }
  return q.toString();
}

/**
 * The tasks of the picker of the view Code in rows (TEN-72): a change across several repositories is a parent task
 * without code with a subtask for each repository (assumption z-zadanie-jedno-repo), so the subtasks of one parent
 * stand under a row of the parent, which chooses them all. [{parent: {id, label, tasks: [ids]}} | {task, sub}]
 */
export function pickerRows(tasks = []) {
  const ids = new Set(tasks.map((x) => String(x.task_id)));
  const byParent = new Map();
  for (const x of tasks) {
    const parent = x.parent == null || x.parent === '' ? null : String(x.parent);
    if (!parent || ids.has(parent)) continue; // a parent with code of its own is a task like any other
    if (!byParent.has(parent)) byParent.set(parent, { id: parent, label: x.parent_label || '', tasks: [] });
    byParent.get(parent).tasks.push(String(x.task_id));
  }
  const rows = [];
  const done = new Set();
  for (const x of tasks) {
    const parent = x.parent == null ? null : byParent.get(String(x.parent));
    if (parent) {
      if (done.has(parent.id)) continue;
      done.add(parent.id);
      rows.push({ parent });
      for (const y of tasks) if (parent.tasks.includes(String(y.task_id))) rows.push({ task: y, sub: true });
    } else {
      rows.push({ task: x, sub: false });
    }
  }
  return rows;
}

/** The chosen tasks after a click on a parent's row: all its subtasks, or none of them when all were chosen. */
export function toggleParent(chosen, parent) {
  const all = parent.tasks.every((id) => chosen.includes(id));
  return all ? chosen.filter((id) => !parent.tasks.includes(id)) : [...chosen, ...parent.tasks.filter((id) => !chosen.includes(id))];
}

/** The address of the view Logic of a scenario from a source, for a link from a task or a draft. */
export function logicHref(pid, scenario, src) {
  const q = new URLSearchParams({ project: pid, page: 'system', scenario, level: 'code', view: 'logic' });
  const value = writeSource(src);
  if (value) q.set('src', value);
  return '/?' + q.toString();
}

// ---- the lines of the code items of a service, for the review of a draft (parts of a unit)

/**
 * The code items of a service's parts that a draft changes: [{key, id, kind, before, after, fields, methods}]
 * (key: part#id), kind 'line' when only the lines of the item or its methods moved, 'changed' for any other field,
 * 'added' or 'removed'; before and after are the item's lines. A changed item names its fields that changed (fields)
 * and each method whose line moved or that came or went (methods: {n, before, after}, null where it is not), so the
 * review says what changed and not only that something did.
 */
export function partsLines(before, after) {
  const items = (parts) => {
    const out = new Map();
    for (const p of parts || []) for (const c of p?.code || []) if (c?.id) out.set((p.id || '') + '#' + c.id, c);
    return out;
  };
  const noLines = (c) => ({ ...c, line: null, m: (c.m || []).map((m) => ({ ...m, line: null })) });
  const a = items(before);
  const b = items(after);
  const out = [];
  for (const [key, c] of b) {
    const old = a.get(key);
    if (!old) out.push({ key, id: c.id, kind: 'added', before: null, after: c.line ?? null });
    else if (!same(old, c)) {
      const kind = same(noLines(old), noLines(c)) ? 'line' : 'changed';
      const fields = kind === 'line' ? [] : [...new Set([...Object.keys(old), ...Object.keys(c)])]
        .filter((f) => f !== 'line' && f !== 'm' && !same(old[f], c[f]));
      if (kind === 'changed' && !same(noLines({ m: old.m }), noLines({ m: c.m }))) fields.push('m');
      out.push({ key, id: c.id, kind, before: old.line ?? null, after: c.line ?? null, fields, methods: methodLines(old.m, c.m) });
    }
  }
  for (const [key, c] of a) if (!b.has(key)) out.push({ key, id: c.id, kind: 'removed', before: c.line ?? null, after: null });
  return out;
}

/**
 * The parts of a service a draft adds, removes or changes by their own fields (not their code items, partsLines):
 * [{id, n, kind}] with kind 'added', 'removed' or 'changed', so a new component without code says it came.
 */
export function partsOwn(before, after) {
  const own = (p) => { const { code, ...rest } = p || {}; return rest; };
  const byId = (parts) => new Map((parts || []).filter((p) => p?.id).map((p) => [p.id, p]));
  const a = byId(before);
  const b = byId(after);
  const out = [];
  for (const [id, p] of b) {
    const old = a.get(id);
    if (!old) out.push({ id, n: p.n || id, kind: 'added' });
    else if (!same(own(old), own(p))) out.push({ id, n: p.n || id, kind: 'changed' });
  }
  for (const [id, p] of a) if (!b.has(id)) out.push({ id, n: p.n || id, kind: 'removed' });
  return out;
}

// The methods of a code item whose line moved, that came or that went: [{n, before, after}], in the order of after.
function methodLines(before, after) {
  const key = (m) => m?.sig || m?.n;
  const a = new Map((before || []).filter(key).map((m) => [key(m), m]));
  const b = new Map((after || []).filter(key).map((m) => [key(m), m]));
  const out = [];
  for (const [k, m] of b) {
    const old = a.get(k);
    if (!old || (old.line ?? null) !== (m.line ?? null)) out.push({ n: m.n || k, before: old ? old.line ?? null : null, after: m.line ?? null });
  }
  for (const [k, m] of a) if (!b.has(k)) out.push({ n: m.n || k, before: m.line ?? null, after: null });
  return out;
}

// ---- the changes of several tasks laid over main

/**
 * The changes of the chosen tasks laid over the logic of main: {logic, counts, changes, conflicts}. tasks are
 * [{id, logic}]. With one task it is that task's diff (its added nodes in their places); with several, main's tree
 * with each node a task changes or removes marked (_d, and _tasks: [{task, d, fields}]), a node more than one task
 * touches marked _conflict, and the nodes a task adds drawn in their places, marked added with the task (TEN-103).
 * Where more than one task adds nodes at the same place (after the same node of main, or at the start of the same
 * list) the order of them is only known when they are merged: they are counted on that node (_adds: [{task, count,
 * labels}], with _addsConflict) rather than drawn. When main has no node there (no logic yet, or an empty list) they
 * are counted on a mark of the start of the scenario (_start, labeled options.startLabel) in the lane of the first
 * node added (TEN-138).
 */
export function overlayTasks(main, tasks, options = {}) {
  const list = (tasks || []).filter((x) => x && x.logic);
  if (list.length === 1) {
    const d = diffLogic(main, list[0].logic);
    const tag = (items) => {
      for (const n of items || []) {
        if (n._d && n._d !== 'moved') n._tasks = [{ task: list[0].id, d: n._d, fields: n._fields || [] }];
        tag(n.do);
        for (const b of n.br || []) tag(b.do);
      }
    };
    tag(d.logic.nodes);
    return { ...d, conflicts: 0 };
  }
  const ROOT = {}; // the owner of main's own list of nodes
  const touched = new Map(); // node of main → [{task, d, fields}]
  const after = new Map(); // node of main → [{task, nodes}]: what a task adds right after it
  const start = new Map(); // owner of a list of main (ROOT, a node for its do, a branch) → [{task, nodes}]
  const inBranches = new Map(); // node of main → [{task, nodes}]: the nodes of branches a task gives it, counted on it
  const size = (n) => 1 + (n.do || []).reduce((k, c) => k + size(c), 0) + (n.br || []).reduce((k, b) => k + (b.do || []).reduce((j, c) => j + size(c), 0), 0);
  const addTo = (map, key, task, n) => {
    const all = map.get(key) || [];
    let one = all.find((x) => x.task === task);
    if (!one) all.push((one = { task, nodes: [] }));
    one.nodes.push(n);
    map.set(key, all);
  };
  for (const { id, logic } of list) {
    const d = diffLogic(main, logic);
    const walk = (items, owner) => {
      let before = null; // the last node of main met in this list
      for (const n of items || []) {
        if (n._d === 'added') {
          if (before) addTo(after, before, id, n);
          else addTo(start, owner, id, n);
        } else if (n._was) {
          if (n._d === 'changed' || n._d === 'removed') {
            const all = touched.get(n._was) || [];
            all.push({ task: id, d: n._d, fields: n._fields || [] });
            touched.set(n._was, all);
          }
          before = n._was;
          if (n._d !== 'removed') {
            walk(n.do, n._was);
            for (const b of n.br || []) {
              if (b._d === 'added') for (const c of b.do || []) addTo(inBranches, n._was, id, c);
              else if (b._was) walk(b.do, b._was);
            }
          }
        }
      }
    };
    walk(d.logic.nodes, ROOT);
  }
  const counts = { added: 0, removed: 0, changed: 0, moved: 0 };
  const changes = [];
  let conflicts = 0;
  // the nodes one task adds at a place, drawn and marked with the task; several tasks at one place are counted on
  // the node next to it (anchor), with ⚠
  const placed = (entries, anchor) => {
    if (!entries) return [];
    if (entries.length === 1) {
      const { task, nodes } = entries[0];
      const tag = (n) => {
        n._tasks = [{ task, d: 'added', fields: [] }];
        counts.added++;
        changes.push(n);
        for (const c of n.do || []) tag(c);
        for (const b of n.br || []) for (const c of b.do || []) tag(c);
      };
      nodes.forEach(tag);
      return nodes;
    }
    if (anchor) {
      anchor._adds = [...(anchor._adds || []), ...entries.map(({ task, nodes }) => ({
        task, count: nodes.reduce((k, n) => k + size(n), 0), labels: nodes.map((n) => n.l || n.c).filter(Boolean),
      }))];
      anchor._addsConflict = true;
      conflicts++;
      counts.added += entries.reduce((k, x) => k + x.nodes.reduce((j, n) => j + size(n), 0), 0);
      if (!changes.includes(anchor)) changes.push(anchor);
    }
    return [];
  };
  // the mark of the start of a scenario main gives no node: several tasks add there, nothing of main stands by it
  let startMark = null;
  const markOfStart = (entries) => {
    const first = entries[0].nodes[0];
    startMark = { t: 'act', in: first.in, l: options.startLabel || 'Start of the scenario', _start: true };
    return startMark;
  };
  const kids = (owner, items, parent) => {
    const nodes = (items || []).filter(valid);
    const copies = nodes.map(copy);
    const entries = start.get(owner);
    const anchor = parent || copies[0] || (owner === ROOT && entries?.length > 1 ? markOfStart(entries) : null);
    const out = placed(entries, anchor);
    if (anchor && anchor === startMark) out.unshift(anchor);
    copies.forEach((c, i) => out.push(c, ...placed(after.get(nodes[i]), c)));
    return out;
  };
  function copy(n) {
    const out = { ...n };
    const hits = touched.get(n);
    if (hits) {
      out._tasks = hits;
      out._d = hits.every((h) => h.d === 'removed') ? 'removed' : 'changed';
      out._fields = hits.flatMap((h) => h.fields);
      if (new Set(hits.map((h) => h.task)).size > 1) {
        out._conflict = true;
        conflicts++;
      }
      counts[out._d]++;
      changes.push(out);
    }
    const branchAdds = inBranches.get(n);
    if (branchAdds) {
      out._adds = branchAdds.map(({ task, nodes }) => ({
        task, count: nodes.reduce((k, c) => k + size(c), 0), labels: nodes.map((c) => c.l || c.c).filter(Boolean),
      }));
      counts.added += out._adds.reduce((k, a) => k + a.count, 0);
      if (!hits) changes.push(out);
    }
    if (Array.isArray(n.do)) out.do = kids(n, n.do, out);
    if (Array.isArray(n.br)) out.br = n.br.map((b) => ({ ...b, do: kids(b, b?.do || [], out) }));
    return out;
  }
  const nodes = kids(ROOT, main?.nodes || [], null);
  // the changes in the order of the tree, as the view steps through them
  const order = [];
  const marked = new Set(changes);
  const walk = (items) => {
    for (const n of items || []) {
      if (marked.has(n)) order.push(n);
      walk(n.do);
      for (const b of n.br || []) walk(b.do);
    }
  };
  walk(nodes);
  // the lane of the mark of the start, from the task whose node it stands for, when main has no such lane
  const lanes = [...(main?.lanes || [])];
  if (startMark && !lanes.some((l) => l?.id === startMark.in)) {
    const lane = list.flatMap(({ logic }) => logic.lanes || []).find((l) => l?.id === startMark.in);
    lanes.push(lane || { id: startMark.in });
  }
  return { logic: { ...(main || {}), lanes, nodes }, counts, changes: order, conflicts };
}

// ---- where a task's change is: planned, or in the code of its branch (TEN-72)

/**
 * Whether a task's change of a scenario is only planned or in the code of its branch: {kind: 'plan'|'code', branch,
 * both}. both: the task has a plan and code, which the view switches between (Plan / Code / Difference).
 */
export function taskStage(x) {
  if (!x) return null;
  const branch = (x.sources || []).find((s) => s && s.task_branch)?.ref || '';
  const st = { kind: x.kind === 'plan' ? 'plan' : 'code', branch, both: x.kind !== 'plan' && Boolean(x.plan_logic) };
  if (st.kind === 'plan') st.approved = (x.plan_proposal?.status || 'approved') === 'approved';
  return st;
}

/** The views of a task that has a plan and code. */
export const TASK_VIEWS = ['code', 'plan', 'diff'];

/**
 * The logic the view lays over main for the chosen tasks, after the switch of a single task with a plan and code:
 * 'plan' shows its plan, 'diff' (handled by the caller) the plan against its code, else its code.
 */
export function chosenLogic(tasks, chosen, view) {
  const list = (tasks || []).filter((x) => chosen.includes(String(x.task_id)));
  return list.map((x) => ({
    id: String(x.task_id),
    logic: list.length === 1 && view === 'plan' && taskStage(x).both ? x.plan_logic : x.logic,
  }));
}

/**
 * Where a task's draft stands (TEN-72): the logic of its branch is in the code ({kind:'code', branch}); a draft of the
 * plan is planned, approved (pinned to its task until the task closes) or waiting for a decision.
 */
export function draftStage(d) {
  if (!d) return null;
  if (d.logic_source) {
    const srcs = Array.isArray(d.logic_source) ? d.logic_source : [d.logic_source];
    return { kind: 'code', branch: srcs.find((s) => s && s.task_branch)?.ref || srcs[0]?.ref || '' };
  }
  return { kind: 'plan', approved: Boolean(d.pinned) || d.status === 'approved' };
}
