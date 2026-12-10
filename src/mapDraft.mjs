// A draft of the model on the System map (TEN-64): what the draft adds, removes and changes among the elements of C4
// (systems, persons, external systems, containers, their parts and the code in them) and among the relations the
// scenarios draw between them. The map draws the model the draft leaves with the removed elements put back as
// ghosts, so a person sees what goes as well as what comes.
import { partId } from './scenarioMap.mjs';

const same = (a, b) => JSON.stringify(a ?? null) === JSON.stringify(b ?? null);
const byId = (list) => new Map((list || []).filter((x) => x?.id).map((x) => [x.id, x]));

// The fields of an element whose change a person reads on the map; places, sizes and lines of code are left out
// (they move with every layout or edit above them and change nothing of what the element is).
const SERVICE_FIELDS = ['n', 'd', 'tech', 'c4', 'sys', 'k', 'file'];
const PART_FIELDS = ['n', 'd', 'k', 'file', 'api', 'sql', 'test', 'cols'];
const CODE_FIELDS = ['n', 'd', 'k', 'file', 'sig'];
const SYSTEM_FIELDS = ['n', 'd'];

function changedFields(before, after, fields) {
  return fields.filter((f) => !same(before[f], after[f]));
}

// The methods of a code item by name, without their lines: a method that came or went is a change, a line is not.
const methods = (c) => (c.m || []).filter((m) => m?.n).map((m) => m.sig || m.n).sort();

/**
 * The model to draw for a draft and the marks of its changes: {units, marks, fields, counts}.
 * units is after with each removed system, service, part and code item of before put back in its place; marks maps
 * an element id of the map (c4Index) to added, removed or changed, and to inside for each element above a change;
 * fields maps a changed id to [{field, before, after}]; counts are the added, removed and changed elements.
 */
export function draftModel(before = {}, after = {}) {
  const marks = new Map();
  const fields = new Map();
  const units = { ...after };
  const mark = (id, d, list) => {
    marks.set(id, d);
    if (list?.length) fields.set(id, list);
  };
  const lines = (a, b, names) => changedFields(a, b, names).map((f) => ({ field: f, before: a[f], after: b[f] }));

  // the system boundaries
  const sysA = byId(before.systems);
  const sysB = byId(after.systems);
  const systems = [...(after.systems || [])];
  for (const [id, s] of sysB) {
    const old = sysA.get(id);
    if (!old) mark(id, 'added');
    else if (changedFields(old, s, SYSTEM_FIELDS).length) mark(id, 'changed', lines(old, s, SYSTEM_FIELDS));
  }
  for (const [id, s] of sysA) if (!sysB.has(id)) { systems.push(s); mark(id, 'removed'); }
  if (systems.length) units.systems = systems;

  // the services (persons, external systems, containers) with their parts and the code in them
  const svcA = byId(before.services);
  const svcB = byId(after.services);
  const services = [];
  for (const s of after.services || []) {
    const old = s?.id ? svcA.get(s.id) : null;
    if (!s?.id) { services.push(s); continue; }
    if (!old) {
      mark(s.id, 'added');
      for (const p of s.parts || []) if (p?.id) mark(partId(s.id, p.id), 'added');
      services.push(s);
      continue;
    }
    if (changedFields(old, s, SERVICE_FIELDS).length) mark(s.id, 'changed', lines(old, s, SERVICE_FIELDS));
    const partsA = byId(old.parts);
    const partsB = byId(s.parts);
    const parts = [...(s.parts || [])];
    for (const p of s.parts || []) {
      if (!p?.id) continue;
      const id = partId(s.id, p.id);
      const was = partsA.get(p.id);
      if (!was) { mark(id, 'added'); continue; }
      if (changedFields(was, p, PART_FIELDS).length) mark(id, 'changed', lines(was, p, PART_FIELDS));
      const codeA = byId(was.code);
      const codeB = byId(p.code);
      const code = [...(p.code || [])];
      for (const c of p.code || []) {
        if (!c?.id) continue;
        const cid = id + '#' + c.id;
        const prev = codeA.get(c.id);
        if (!prev) mark(cid, 'added');
        else {
          const list = lines(prev, c, CODE_FIELDS);
          if (!same(methods(prev), methods(c))) list.push({ field: 'm', before: methods(prev).join(', '), after: methods(c).join(', ') });
          if (list.length) mark(cid, 'changed', list);
        }
      }
      for (const [cidOld, c] of codeA) if (!codeB.has(cidOld)) { code.push(c); mark(id + '#' + cidOld, 'removed'); }
      if (code.length !== (p.code || []).length) parts[parts.indexOf(p)] = { ...p, code };
    }
    for (const [pid, p] of partsA) if (!partsB.has(pid)) { parts.push(p); mark(partId(s.id, pid), 'removed'); }
    services.push(parts.length !== (s.parts || []).length || parts.some((p, i) => p !== s.parts[i]) ? { ...s, parts } : s);
  }
  for (const [id, s] of svcA) {
    if (svcB.has(id)) continue;
    services.push(s);
    mark(id, 'removed');
    for (const p of s.parts || []) if (p?.id) mark(partId(id, p.id), 'removed');
  }
  units.services = services;

  const counts = { added: 0, removed: 0, changed: 0 };
  for (const d of marks.values()) counts[d] += 1;
  // the elements above a change, so a closed container shows that something inside it changes
  const parentOf = parents(units);
  for (const [id, d] of [...marks]) {
    if (d === 'inside') continue;
    for (let p = parentOf.get(id); p; p = parentOf.get(p)) if (!marks.has(p)) marks.set(p, 'inside');
  }
  return { units, marks, fields, counts };
}

// The parent of each element of the map: a code item's part, a part's service, a container's system.
function parents(units) {
  const out = new Map();
  for (const s of units.services || []) {
    if (!s?.id) continue;
    if (s.sys) out.set(s.id, s.sys);
    for (const p of s.parts || []) {
      if (!p?.id) continue;
      const id = partId(s.id, p.id);
      out.set(id, s.id);
      for (const c of p.code || []) if (c?.id) out.set(id + '#' + c.id, id);
    }
  }
  return out;
}

const linkKey = (l) => l.a + '\u0000' + l.b;

/**
 * The relations of the map with the draft's change on each: links (after) marked added when before had no relation
 * between the same two ends, and each relation of before that after has not put back, marked removed.
 */
export function draftLinks(before = [], after = []) {
  const had = new Set(before.map(linkKey));
  const has = new Set(after.map(linkKey));
  const out = after.map((l) => (had.has(linkKey(l)) ? l : { ...l, d: 'added' }));
  for (const l of before) if (!has.has(linkKey(l))) out.push({ ...l, d: 'removed' });
  return out;
}

/** The changed elements in the order of the map (services, their parts, the code), for the previous / next buttons. */
export function changeOrder(units, marks) {
  const out = [];
  const add = (id) => {
    const d = marks.get(id);
    if (d && d !== 'inside') out.push(id);
  };
  for (const s of units.systems || []) if (s?.id) add(s.id);
  for (const s of units.services || []) {
    if (!s?.id) continue;
    add(s.id);
    for (const p of s.parts || []) {
      if (!p?.id) continue;
      const id = partId(s.id, p.id);
      add(id);
      for (const c of p.code || []) if (c?.id) add(id + '#' + c.id);
    }
  }
  return out;
}

const stepKey = (s) => [s.a, s.b, s.l, s.k || ''].join('\u0000');

/**
 * The steps of a variant as a draft changes them (TEN-72): marks maps the number of a step the draft leaves to
 * added or changed (it stands for a step of before that it does not repeat: between the same ends, else at the same
 * place), and removed counts the steps of before the draft has not kept.
 */
export function stepMarks(before = [], after = []) {
  // the steps that stay as they were, matched by what they say; what is left on each side changed, came or went
  const left = new Map();
  for (const s of before) left.set(stepKey(s), [...(left.get(stepKey(s)) || []), s]);
  const fresh = [];
  for (const s of after) {
    const same = left.get(stepKey(s));
    if (same?.length) same.shift();
    else fresh.push(s);
  }
  const gone = [...left.values()].flat();
  const marks = new Map();
  // a new step stands for a gone one between the same ends, else at the same place; one without a pair is new
  for (const same of [(g, s) => g.a === s.a && g.b === s.b, (g, s) => g.i === s.i]) {
    for (const s of fresh) {
      if (marks.has(s.n)) continue;
      const at = gone.findIndex((g) => same(g, s));
      if (at >= 0) {
        gone.splice(at, 1);
        marks.set(s.n, 'changed');
      }
    }
  }
  for (const s of fresh) if (!marks.has(s.n)) marks.set(s.n, 'added');
  return { marks: new Map([...marks].sort((x, y) => x[0] - y[0])), removed: gone.length };
}

/** How many steps of a scenario a draft adds, changes and removes, from the steps before and after: {added, changed, removed}. */
export function stepsChange(before, after) {
  const numbered = (steps) => (Array.isArray(steps) ? steps : []).map((s, i) => ({ ...s, n: i + 1, i }));
  const { marks, removed } = stepMarks(numbered(before), numbered(after));
  const out = { added: 0, changed: 0, removed };
  for (const d of marks.values()) out[d]++;
  return out;
}

/**
 * The drafts the map and the sequence can lay over the System, by task: [{task_id, draft}] (TEN-72). With a scenario,
 * only those that change it or an element of the System other than a scenario: a draft that changes only another
 * scenario has nothing to show here.
 */
export function draftsByTask(drafts = [], scenario = '') {
  const out = new Map();
  const here = (d) => {
    if (!scenario || !Array.isArray(d.addresses)) return true;
    return d.addresses.some((a) => a === 'w-' + scenario || !String(a).startsWith('w-'));
  };
  for (const d of drafts) {
    if (d.task_id == null || d.task_id === '' || d.logic_source) continue; // the logic of a branch is the view Code's
    if (!here(d)) continue;
    const id = String(d.task_id);
    if (!out.has(id)) out.set(id, d);
  }
  return [...out].map(([task_id, draft]) => ({ task_id, draft }));
}
