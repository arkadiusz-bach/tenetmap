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
  const out = { ...node, _d: d };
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

// ---- the source of the logic in the address of the page: src=main, src=task:TEN-7, src=draft:<id>[@<version>]

/** The source an address names: {kind: 'plan'|'main'|'task'|'draft', task, draft, version}. */
export function readSource(value) {
  const v = String(value || '');
  if (v === 'main') return { kind: 'main' };
  let m = /^task:(.+)$/.exec(v);
  if (m) return { kind: 'task', task: m[1] };
  m = /^draft:([\w-]+)(?:@(\d+))?$/.exec(v);
  if (m) return { kind: 'draft', draft: m[1], version: m[2] ? Number(m[2]) : null };
  return { kind: 'plan' };
}

/** The value of src for a source; '' for the plan, which the address leaves out. */
export function writeSource(src) {
  if (!src || src.kind === 'plan') return '';
  if (src.kind === 'main') return 'main';
  if (src.kind === 'task') return src.task ? 'task:' + src.task : '';
  if (src.kind === 'draft') return src.draft ? 'draft:' + src.draft + (src.version ? '@' + src.version : '') : '';
  return '';
}

/** The query of GET /api/projects/{id}/units/logic for a scenario and a source. */
export function sourceQuery(scenario, src) {
  const q = new URLSearchParams({ scenario, source: src.kind });
  if (src.kind === 'task') q.set('task', src.task);
  if (src.kind === 'draft') {
    q.set('draft', src.draft);
    if (src.version) q.set('version', String(src.version));
  }
  return q.toString();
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
