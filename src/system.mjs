// The model by services of a project (GET /api/projects/{id}/units) as the System view reads it: indexes, the
// fixed addresses of its elements and what each address shows. Pure functions, so the view and the tests share
// them.
//
// Addresses: u-<service>, p-<service>-<process>, t-<service>-<thread>, f-<function>, k-<step> (the step's own id; k-<function>-<n> for a
// step that has none yet, so the address stays when the steps move), x-<exchange> (its own id,
// which starts with x-), w-<scenario>, s-<meeting point of threads>. A task pins to one with the anchor
// unit:<address>; the lists of the view have their own routes (overview, services, relations, assumptions,
// verification).

export const UNIT_ANCHOR = 'unit:';
export const LIST_ROUTES = ['overview', 'services', 'relations', 'scenarios', 'assumptions', 'verification', 'proposals', 'features', 'history'];
export const STATES = ['brak', 'zal', 'plan', 'kod'];
/** The life states of an element, from the first thought to the end. */
export const LIVES = ['idea', 'planned', 'building', 'live', 'retired'];
/** The verification states of an element that should be in the code, least certain first. */
export const VERIFICATIONS = ['not_in_code', 'unanchored', 'anchored', 'confirmed'];
const STATED = ['service', 'thread', 'function', 'step', 'exchange', 'meeting', 'scenario'];
const UNBUILT = ['idea', 'planned', 'retired'];

export const unitAnchor = (address) => UNIT_ANCHOR + address;
export const isUnitAnchor = (anchor) => typeof anchor === 'string' && /^unit:[uftkxws]-[A-Za-z0-9_.-]+$/.test(anchor);
/**
 * The id an anchor names: the address of unit:<address>, else the anchor itself. Elements of the System are nodes
 * and edges of the map with their addresses as ids, so a task pinned to one by its bare id shows there too.
 */
export const anchorAddress = (anchor) => (isUnitAnchor(anchor) ? anchor.slice(UNIT_ANCHOR.length) : anchor);

/**
 * The two states of an element of a kind, as internal/store/unitstate.go works them out; the tests of both sides
 * read one table (internal/store/testdata/unit-states.json). life says whether the thing exists; verification how
 * far its description was checked against the code, null when there is nothing to check; both are null for a kind
 * without states. above is the life state of the element it stands under.
 *
 * The life state is the one the element names. Without one, an element that is not in the code (v: brak) is
 * planned; one under an element that is not expected in the code (an idea, planned, retired) shares that state; any
 * other is live. An element that is not expected in the code, and an external system, have nothing to check.
 */
export function unitStates(kind, item, above) {
  if (!STATED.includes(kind)) return { life: null, verification: null };
  const v = item?.v;
  const life = LIVES.includes(item?.life) ? item.life : v === 'brak' ? 'planned' : UNBUILT.includes(above) ? above : 'live';
  if (UNBUILT.includes(life) || (kind === 'service' && item?.k === 'zewn')) return { life, verification: null };
  const anchored = typeof item?.ref === 'string' && item.ref.trim() !== '';
  return { life, verification: v === 'brak' ? 'not_in_code' : v === 'kod' && anchored ? 'confirmed' : anchored ? 'anchored' : 'unanchored' };
}

/** The address of the step at place i (0-based) of a function. */
export const stepAddress = (f, i) => f?.steps?.[i]?.id || 'k-' + f?.id + '-' + (i + 1);

/** Indexes of a model; a missing list counts as empty. */
export function indexUnits(units = {}) {
  const services = units.services || [];
  const functions = units.functions || [];
  const scenarios = units.scenarios || [];
  const exchanges = units.exchanges || [];
  const sync = units.sync || [];
  return {
    units,
    participants: units.participants || {},
    project: units.project || { assumptions: [] },
    services,
    functions,
    scenarios,
    exchanges,
    sync,
    service: new Map(services.map((s) => [s.id, s])),
    process: new Map(services.flatMap((s) => (s.procs || []).map((p) => ['p-' + s.id + '-' + p.id, { s, p }]))),
    fn: new Map(functions.map((f) => [f.id, f])),
    scenario: new Map(scenarios.map((s) => [s.id, s])),
    exchange: new Map(exchanges.map((x) => [x.id, x])),
    meeting: new Map(sync.map((s) => [s.id, s])),
    step: new Map(functions.flatMap((f) => (f.steps || []).map((step, i) => [stepAddress(f, i), { f, n: i + 1 }]))),
  };
}

export const threadsOf = (service) => (service?.procs || []).flatMap((p) => (p.threads || []).map((t) => ({ ...t, proc: p })));
export const threadOf = (ix, serviceId, threadId) => threadsOf(ix.service.get(serviceId)).find((t) => t.id === threadId);
export const isProgram = (service) => service?.k === 'usluga';

// Function ids are global, thread ids belong to a service. Follow both functions before placing a meeting on a diagram.
export function meetingEnds(ix, meeting) {
  return [meeting.a, meeting.b].map((pair) => {
    const fn = ix.fn.get(pair?.[1]);
    return fn && fn.th === pair[0] ? fn : null;
  });
}

// The states of a thread and of a function in their places: each under the life state of the element above it.
const threadStates = (service, thread) => unitStates('thread', thread, unitStates('service', service).life);
const functionStates = (ix, f) => unitStates('function', f, threadStates(ix.service.get(f.svc), threadOf(ix, f.svc, f.th)).life);

/** The route of the view from a location hash: a list route or an address; the overview when unknown. */
export function routeOf(hash) {
  let h = '';
  try {
    h = decodeURIComponent(String(hash || '').replace(/^#/, ''));
  } catch {
    h = '';
  }
  if (h.startsWith(UNIT_ANCHOR)) h = h.slice(UNIT_ANCHOR.length);
  h = h.split('?')[0];
  return LIST_ROUTES.includes(h) || /^[uftkxws]-./.test(h) || /^p-.+-.+$/.test(h) ? h : 'overview';
}

/** The messages of a function's steps for a sequence diagram; only names one step (1-based). */
export function functionMessages(f, only) {
  return (f?.steps || []).flatMap((s, i) =>
    only && only !== i + 1
      ? []
      : (s.seq || []).map((q) => ({
          from: q[0], to: q[1], label: q[2], reply: q[3] === 1, alt: q[4] === 'alt',
          group: stepAddress(f, i), groupTitle: i + 1, groupNote: s.n,
        })),
  );
}

/** The messages of a scenario, each in the group of the step that handles it. */
export function scenarioMessages(ix, scenario) {
  return (scenario?.m || []).map((q, i) => {
    const f = ix.fn.get(q[3]);
    const group = f ? stepAddress(f, q[4] - 1) : 'k-' + q[3] + '-' + q[4];
    // Optional message details belong to the scenario, keyed by the stable address of its handling step.
    const options = scenario.details?.[group];
    const detail = Array.isArray(options) && options.find((d) =>
      typeof d?.id === 'string' && d.id && d.from === q[0] && d.to === q[1] && d.label === q[2]);
    const outcomes = Array.isArray(detail?.outcomes) ? detail.outcomes.filter((o) =>
      typeof o?.id === 'string' && typeof o.label === 'string' && typeof o.description === 'string') : [];
    const destination = ix.participants[q[1]]?.svc || q[1];
    const sender = ix.participants[q[0]]?.svc || q[0];
    const handlers = !detail?.receiver && q[5] !== 1 && sender !== destination
      ? ix.functions.filter((f) => f.svc === destination && f.entry === q[2]) : [];
    return {
      from: q[0], to: q[1], label: q[2], reply: q[5] === 1, alt: false,
      number: i + 1,
      receiver: detail?.receiver || (handlers.length === 1 ? 'f-' + handlers[0].id : null),
      group, ...(detail ? { detail: { ...detail, outcomes } } : {}), groupTitle: f ? f.n : q[3], groupNote: f?.steps?.[q[4] - 1]?.n || '',
    };
  });
}

/** Only show messages the endpoints distinguish within a scenario already linked to the exchange. */
export function exchangeScenarios(ix, exchange) {
  return (exchange.sc || []).map((id) => ix.scenario.get(id)).filter(Boolean).map((scenario) => {
    const linked = ix.exchanges.filter((x) => x.sc?.includes(scenario.id));
    const messages = scenarioMessages(ix, scenario).filter((m) => {
      const from = ix.participants[m.from]?.svc || m.from;
      const to = ix.participants[m.to]?.svc || m.to;
      const direct = linked.filter((x) => x.a === from && x.b === to || x.both && x.a === to && x.b === from);
      if (direct.length === 1) return direct[0] === exchange;
      if (direct.length > 1) {
        const named = direct.filter((x) => m.label && (x.pr === m.label || x.pr?.endsWith(' ' + m.label)));
        return named.length === 1 && named[0] === exchange;
      }
      if (!m.reply) return false;
      const requests = linked.filter((x) => x.a === to && x.b === from);
      return requests.length === 1 && requests[0] === exchange;
    });
    return { scenario, messages };
  });
}

/** Older scenarios have a numbered occurrence while annotated messages keep their explicit id. */
export function scenarioMessageRef(message) {
  return message.detail ? ['message', message.detail.id] : ['occurrence', String(message.number)];
}

/** The lanes of a sequence: the given order first, then any participant the messages add. */
export function lanesOf(order, messages) {
  const used = [...new Set(messages.flatMap((m) => [m.from, m.to]))];
  return (order || []).filter((l) => used.includes(l)).concat(used.filter((l) => !(order || []).includes(l)));
}

/** What an address shows: its kind, title, state, description, place and links; null for an unknown address. */
export function describe(ix, address) {
  const m = /^([a-z])-(.*)$/.exec(address || '');
  if (!m) return null;
  const [, k, id] = m;
  const overview = ['overview'];
  if (k === 'u') {
    const s = ix.service.get(id);
    if (!s) return null;
    const threads = threadsOf(s);
    return {
      address, kind: 'service:' + s.k, title: s.n, v: s.v, ...unitStates('service', s), service: isProgram(s) ? id : null, ref: s.ref,
      text: s.tech, run: s.run, where: s.where, code: s.code, tests: s.tests, threads: threads.length,
      functions: threads.reduce((n, t) => n + (t.f || []).length, 0), place: [overview], open: isProgram(s) ? address : null,
      check: isProgram(s) ? 'service' : s.k === 'lib' ? 'library' : '',
    };
  }
  if (k === 'p') {
    const at = ix.process.get(address);
    if (!at) return null;
    return {
      address, kind: 'process', title: at.p.n, service: at.s.id, text: at.p.d, ref: at.p.ref,
      place: [overview, ['u-' + at.s.id, at.s.n]], open: address,
    };
  }
  if (k === 't') {
    for (const s of ix.services) {
      if (!id.startsWith(s.id + '-')) continue;
      const t = threadOf(ix, s.id, id.slice(s.id.length + 1));
      if (!t) continue;
      return {
        address, kind: 'thread', title: t.n, v: t.v || 'zal', ...threadStates(s, t), ref: t.ref, service: s.id, text: t.d, note: t.note,
        process: t.proc, parallel: Boolean(t.par), functions: (t.f || []).length, features: t.features,
        place: [overview, ['u-' + s.id, s.n], ['p-' + s.id + '-' + t.proc.id, t.proc.n]],
        open: s.procs.length > 1 ? 'p-' + s.id + '-' + t.proc.id : 'u-' + s.id, check: 'thread',
      };
    }
    return null;
  }
  if (k === 'f') {
    const f = ix.fn.get(id);
    if (!f) return null;
    const s = ix.service.get(f.svc);
    const t = threadOf(ix, f.svc, f.th);
    return {
      address, kind: 'function', title: f.n, v: f.v, ...functionStates(ix, f), service: f.svc, text: f.goal, entry: f.entry, ref: f.ref,
      process: t?.proc, steps: (f.steps || []).length, place: [overview, ['u-' + f.svc, s?.n || f.svc], ['t-' + f.svc + '-' + f.th, t?.n || f.th]], open: address,
      check: 'function',
    };
  }
  if (k === 'k') {
    const at = ix.step?.get(address);
    const f = at?.f;
    const n = at?.n || 0;
    const step = f?.steps?.[n - 1];
    if (!step) return null;
    const s = ix.service.get(f.svc);
    const t = threadOf(ix, f.svc, f.th);
    return {
      address, kind: 'step', number: n, of: f.steps.length, title: step.n, v: step.v || 'zal',
      ...unitStates('step', step, functionStates(ix, f).life), ref: step.ref || null, fnRef: f.ref || null, service: f.svc, text: step.d, step, fn: f, meeting: step.sync,
      process: t?.proc, decision: step.dec, place: [overview, ['u-' + f.svc, s?.n || f.svc], ['t-' + f.svc + '-' + f.th, t?.n || f.th], ['f-' + f.id, f.n]],
      open: address, check: 'step',
    };
  }
  if (k === 'x') {
    const x = ix.exchange.get(address);
    if (!x) return null;
    const a = ix.service.get(x.a);
    const b = ix.service.get(x.b);
    return {
      address, kind: 'exchange', title: (a?.n || x.a) + (x.both ? ' ⇄ ' : ' → ') + (b?.n || x.b), v: x.v || 'zal',
      ...unitStates('exchange', x), text: x.pr + ': ' + x.w + '.', exchange: x, place: [overview], check: 'exchange',
    };
  }
  if (k === 'w') {
    const s = ix.scenario.get(id);
    if (!s) return null;
    return {
      address, kind: 'scenario', title: s.n, v: s.v || 'zal', ...unitStates('scenario', s), text: s.d, place: [overview],
      open: address, check: 'scenario',
    };
  }
  if (k === 's') {
    const y = ix.meeting.get(id);
    if (!y) return null;
    const [from, to] = meetingEnds(ix, y);
    const svc = from && to && from.svc === to.svc ? ix.service.get(from.svc) : null;
    const a = from && threadOf(ix, from.svc, from.th);
    const b = to && threadOf(ix, to.svc, to.th);
    return {
      address, kind: 'meeting', title: (a?.n || y.a?.[0] || '?') + ' ↔ ' + (b?.n || y.b?.[0] || '?'), v: y.v || 'zal', ...unitStates('meeting', y),
      service: svc?.id,
      text: y.t, mechanism: y.k, meeting: y, ends: [from, to].filter(Boolean),
      place: svc ? [overview, ['u-' + svc.id, svc.n]] : [overview], open: svc ? 'u-' + svc.id : null,
      check: 'meeting',
    };
  }
  return null;
}

/** The addresses directly below one: threads of a service, functions of a thread, steps of a function. */
export function childrenOf(ix, address) {
  const m = /^([a-z])-(.*)$/.exec(address || '');
  if (!m) return [];
  const [, k, id] = m;
  if (k === 'u') {
    const s = ix.service.get(id);
    if (s?.procs?.length > 1) return s.procs.map((p) => 'p-' + id + '-' + p.id);
    return threadsOf(s).map((t) => 't-' + id + '-' + t.id);
  }
  if (k === 'p') {
    const at = ix.process.get(address);
    return (at?.p.threads || []).map((t) => 't-' + at.s.id + '-' + t.id);
  }
  if (k === 't') {
    const d = describe(ix, address);
    const t = d && threadOf(ix, d.service, id.slice(d.service.length + 1));
    return (t?.f || []).map((f) => 'f-' + f);
  }
  if (k === 'f') return (ix.fn.get(id)?.steps || []).map((_, i) => stepAddress(ix.fn.get(id), i));
  return [];
}

/** Tasks pinned to an address, in either form of the anchor; with deep also those pinned below it. */
export function tasksAt(ix, tasks, address, deep = false) {
  const wanted = new Set([address]);
  if (deep) {
    const walk = (a) => {
      for (const c of childrenOf(ix, a)) {
        wanted.add(c);
        walk(c);
      }
    };
    walk(address);
  }
  return (tasks || []).filter((task) => (task.anchors || []).some((a) => wanted.has(anchorAddress(a))));
}

/** Every element of the model that has the two states, as describe shows it, in the order of the model. */
function statedElements(ix) {
  const list = [];
  for (const s of ix.services) if (s.k !== 'zewn') list.push(describe(ix, 'u-' + s.id));
  for (const s of ix.services) for (const t of threadsOf(s)) list.push(describe(ix, 't-' + s.id + '-' + t.id));
  for (const y of ix.sync) list.push(describe(ix, 's-' + y.id));
  for (const f of ix.functions) {
    list.push(describe(ix, 'f-' + f.id));
    (f.steps || []).forEach((_, i) => list.push(describe(ix, stepAddress(f, i))));
  }
  for (const x of ix.exchanges) list.push(describe(ix, x.id));
  for (const s of ix.scenarios) list.push(describe(ix, 'w-' + s.id));
  return list.filter(Boolean);
}

/** The elements that should be in the code, for the verification list: least certain first. */
export function verificationList(ix) {
  const rank = (e) => VERIFICATIONS.indexOf(e.verification);
  return statedElements(ix).filter((e) => e.verification).sort((a, b) => rank(a) - rank(b));
}

/** The elements that are not expected in the code: ideas, planned and retired ones. Nothing of them waits for a check. */
export function unbuiltList(ix) {
  return statedElements(ix).filter((e) => UNBUILT.includes(e.life));
}

/** Assumptions on their three levels: project, service and step, each with where it stands. */
export function assumptionRows(ix) {
  // The assumptions of the project come from the map with their status (accepted, proposed, superseded); a model
  // read before the System moved into the map still has its own, with a state like the rest. Each row has a key of
  // its own (as:<id>, as:<service>:<id>, as:<step>:<n>) that opens it in the panel and stays in the address.
  const rows = (ix.project.assumptions || []).map((a) => ({
    key: 'as:' + a.id, level: 'project', text: a.t, description: a.d, why: a.why, decided: a.decided,
    supersededBy: a.superseded_by, source: a.src, v: a.status ? null : a.v, status: a.status, id: a.id, at: 'overview',
  }));
  for (const s of ix.services)
    (s.as || []).forEach((a, i) =>
      rows.push({
        key: 'as:u-' + s.id + ':' + (a.id || i), level: 'service', text: a.t, description: a.d, why: a.why, source: a.src,
        v: a.v, id: a.id, at: 'u-' + s.id, where: s.n, tags: a.tags,
      }),
    );
  for (const f of ix.functions)
    (f.steps || []).forEach((step, i) =>
      (step.as || []).forEach((text, j) =>
        rows.push({
          key: 'as:' + stepAddress(f, i) + ':' + j, level: 'step', text, v: step.v || 'zal', at: stepAddress(f, i),
          where: f.n + ' / ' + (i + 1), step: step.n,
        }),
      ),
    );
  return rows;
}

/** A text cut into lines of at most max characters, broken at spaces; a word longer than that keeps a line of its own. */
export function wrapWords(text, max) {
  const lines = [];
  for (const word of String(text || '').split(/\s+/).filter(Boolean)) {
    const last = lines.length - 1;
    if (last >= 0 && (lines[last] + ' ' + word).length <= max) lines[last] += ' ' + word;
    else lines.push(word);
  }
  return lines;
}

/** The first paragraph of a Markdown description as plain text, for a short preview in a list. */
export function leadText(markdown) {
  const text = String(markdown || '').trim();
  const first = text.split(/\n\s*\n|\n(?=#)/)[0];
  return first
    .replace(/^#+\s*/, '')
    .replace(/\[([^\]]*)\]\([^)]*\)/g, '$1')
    .replace(/[*_`]/g, '')
    .replace(/\s+/g, ' ')
    .trim();
}

/** Markdown with its headings moved so the highest of them has the given level; fenced code stays as it is. */
export function headingLevels(markdown, top) {
  const lines = String(markdown || '').split('\n');
  const level = (l) => {
    const m = /^(#{1,6}) /.exec(l);
    return m ? m[1].length : 0;
  };
  let fence = false;
  let least = 7;
  for (const l of lines) {
    if (l.trim().startsWith('```')) fence = !fence;
    else if (!fence && level(l)) least = Math.min(least, level(l));
  }
  if (least === 7) return lines.join('\n');
  fence = false;
  return lines
    .map((l) => {
      if (l.trim().startsWith('```')) {
        fence = !fence;
        return l;
      }
      const n = fence ? 0 : level(l);
      return n ? '#'.repeat(Math.min(6, n - least + top)) + l.slice(n) : l;
    })
    .join('\n');
}

/**
 * The listed assumptions as one Markdown file, grouped as on the page: each with its id, level, state and place,
 * the whole description and the reason. The same list gives the same text.
 */
export function assumptionsMarkdown(ix, groups, { title, filter, labels }) {
  const out = ['# ' + title, ''];
  if (filter) out.push(filter, '');
  for (const g of groups) {
    out.push('## ' + (g.key === 'project' ? labels.project : g.title), '');
    for (const r of g.rows) {
      out.push('### ' + r.text, '');
      const meta = [r.id && '`' + r.id + '`', labels.levels[r.level], r.status ? labels.status[r.status] || r.status : r.v,
        r.level !== 'project' && r.where, r.source, r.decided && labels.decided + ' ' + r.decided].filter(Boolean);
      out.push(meta.join(' · '), '');
      if (r.supersededBy) out.push(labels.replaced + ' `' + r.supersededBy + '`', '');
      if (r.description) out.push(headingLevels(r.description.trim(), 4), '');
      else if (r.step) out.push(labels.step + ' ' + r.step, '');
      if (r.why && !(r.description || '').includes(r.why)) out.push('**' + labels.why + '** ' + r.why.trim(), '');
    }
  }
  return out.join('\n').replace(/\n{3,}/g, '\n\n').trimEnd() + '\n';
}

/** Counts for the menu and the overview. */
export function counts(ix) {
  const programs = ix.services.filter(isProgram);
  return {
    services: programs.length,
    external: ix.services.filter((s) => s.k === 'zewn').length,
    exchanges: ix.exchanges.length,
    scenarios: ix.scenarios.length,
    assumptions: assumptionRows(ix).length,
    unverified: verificationList(ix).filter((e) => e.verification !== 'confirmed').length,
    steps: ix.functions.reduce((n, f) => n + (f.steps || []).length, 0),
  };
}

/**
 * The element at an address as the model keeps it, with the kind the server names it by: {kind, item}; null when the
 * model has none. The forms of the System read the fields of an element from it.
 */
export function unitItem(ix, address) {
  const m = /^([a-z])-(.*)$/.exec(address || '');
  if (!m) return null;
  const [, k, id] = m;
  const found = (kind, item) => (item ? { kind, item } : null);
  if (k === 'u') return found('service', ix.service.get(id));
  if (k === 't') {
    for (const s of ix.services) {
      if (!id.startsWith(s.id + '-')) continue;
      const thread = (s.procs || []).flatMap((p) => p.threads || []).find((t) => t.id === id.slice(s.id.length + 1));
      if (thread) return { kind: 'thread', item: thread };
    }
    return null;
  }
  if (k === 'f') return found('function', ix.fn.get(id));
  if (k === 'k') {
    const at = ix.step?.get(address);
    return found('step', at?.f?.steps?.[at.n - 1]);
  }
  if (k === 'x') return found('exchange', ix.exchange.get(address));
  if (k === 's') return found('meeting', ix.meeting.get(id));
  if (k === 'w') return found('scenario', ix.scenario.get(id));
  return null;
}

/** The addresses above one, nearest first: a step's function, thread and service; a meeting point's service. */
export function unitParents(ix, address) {
  const d = describe(ix, address);
  if (!d) return [];
  if (d.kind === 'step') return ['f-' + d.fn.id, ...unitParents(ix, 'f-' + d.fn.id)];
  if (d.kind === 'function') {
    const f = ix.fn.get(address.slice(2));
    const thread = 't-' + f.svc + '-' + f.th;
    return [thread, ...unitParents(ix, thread)];
  }
  if (d.kind === 'thread' && d.process && ix.service.get(d.service)?.procs?.length > 1) {
    return ['p-' + d.service + '-' + d.process.id, 'u-' + d.service];
  }
  if (d.kind === 'thread' || d.kind === 'process' || d.kind === 'meeting') return d.service ? ['u-' + d.service] : [];
  return [];
}

/**
 * Tasks with their places in the model: each anchor of the model, in either form, and every address above it, once.
 * A task pinned to two steps of one function counts once on the function, the thread and the service. Anchors outside
 * the model stay out.
 */
export function withUnitPlaces(ix, tasks) {
  return (tasks || []).map((task) => {
    const places = new Set();
    for (const anchor of task.anchors || []) {
      const address = anchorAddress(anchor);
      if (!describe(ix, address)) continue;
      places.add(address);
      for (const p of unitParents(ix, address)) places.add(p);
    }
    return { ...task, anchors: [...places] };
  });
}

/** Questions about an element of the model, pinned to its address. */
export function unitQuestions(questions) {
  return (questions || []).map((q) =>
    isUnitAnchor(q.element_id) ? { ...q, element_id: q.element_id.slice(UNIT_ANCHOR.length) } : q,
  );
}

/** Every address of the model, each mapped to itself: the places work can show on. */
export function unitPlaces(ix) {
  const places = new Map();
  for (const e of verificationList(ix)) places.set(e.address, e.address);
  for (const s of ix.services) places.set('u-' + s.id, 'u-' + s.id);
  for (const p of ix.process.keys()) places.set(p, p);
  return places;
}

/** The people working on an entry of the work index: the owners of tasks under way, blocked or waiting for review. */
export function workPeople(entry, max = 3) {
  if (!entry) return [];
  const people = new Map();
  for (const task of entry.tasks.values()) {
    if (!task.owner || !['in_progress', 'review', 'blocked'].includes(task.status)) continue;
    if (!people.has(task.owner)) people.set(task.owner, { name: task.owner, agent: entry.agents.has(task.id), tasks: [] });
    people.get(task.owner).tasks.push(task.id);
  }
  return [...people.values()].slice(0, max);
}


// ---------- filters of the lists: a place in the tree, levels, tags and words, kept in the hash

const LEVEL_CODES = { project: 'p', service: 's', step: 'k' };
const CODE_LEVELS = { p: 'project', s: 'service', k: 'step' };

/** The address and every address above it. */
export const placeChain = (ix, address) => [address, ...unitParents(ix, address)];

/** Is the element at an address inside a scope (a service, thread or function); everything is in no scope. */
export const inScope = (ix, address, scope) => !scope || placeChain(ix, address).includes(scope);

/** The places a list can narrow to: services, their threads and functions, in the order of the tree. */
export function scopeChoices(ix) {
  const out = [];
  for (const s of ix.services) {
    if (!threadsOf(s).length && s.k === 'zewn') continue;
    out.push({ address: 'u-' + s.id, label: s.n, kind: 'service', depth: 0 });
    for (const th of threadsOf(s)) {
      out.push({ address: 't-' + s.id + '-' + th.id, label: th.n, kind: 'thread', depth: 1, within: s.n });
      for (const f of th.f || []) {
        const F = ix.fn.get(f);
        if (F) out.push({ address: 'f-' + f, label: F.n, kind: 'function', depth: 2, within: s.n });
      }
    }
  }
  return out;
}

/** The tags of an assumption: its service, function, state and source, then its own tags. Keys are stable. */
export function assumptionTags(ix, row) {
  const tags = [];
  const chain = row.at === 'overview' ? [] : placeChain(ix, row.at);
  const service = chain.find((a) => a.startsWith('u-'));
  const fn = chain.find((a) => a.startsWith('f-'));
  if (service) tags.push({ key: 'u:' + service.slice(2), label: ix.service.get(service.slice(2))?.n || service, kind: 'service' });
  else tags.push({ key: 'project', label: 'project', kind: 'level' });
  if (fn) tags.push({ key: 'f:' + fn.slice(2), label: ix.fn.get(fn.slice(2))?.n || fn, kind: 'function' });
  if (row.v) tags.push({ key: 'v:' + row.v, label: row.v, kind: 'state' });
  if (row.status) tags.push({ key: 'st:' + row.status, label: row.status, kind: 'state' });
  if (row.source) tags.push({ key: 'src:' + row.source, label: row.source, kind: 'source' });
  for (const own of row.tags || []) tags.push({ key: 't:' + own, label: own, kind: 'own' });
  return tags;
}

/** Filters from the query of the hash (in, lv, tag, q); unknown values drop out. */
export function readFilters(query) {
  const q = new URLSearchParams(query || '');
  const levels = new Set((q.get('lv') || '').split(',').map((c) => CODE_LEVELS[c]).filter(Boolean));
  return { scope: q.get('in') || '', levels, tags: new Set(q.getAll('tag').filter(Boolean)), q: q.get('q') || '' };
}

/** The query of the hash for filters; empty when nothing narrows the list. */
export function writeFilters(f) {
  const q = new URLSearchParams();
  if (f.scope) q.set('in', f.scope);
  const lv = [...(f.levels || [])].map((l) => LEVEL_CODES[l]).filter(Boolean).sort();
  if (lv.length) q.set('lv', lv.join(','));
  for (const tag of f.tags || []) q.append('tag', tag);
  if (f.q) q.set('q', f.q);
  return q.toString();
}

const fold = (s) => String(s || '').toLocaleLowerCase().normalize('NFD').replace(/[̀-ͯ]/g, '');

/** Assumptions that pass the filters: inside the scope, on a chosen level, with every chosen tag and the words. */
export function filterAssumptions(ix, rows, f) {
  const words = fold(f.q).split(/\s+/).filter(Boolean);
  return rows.filter((row) => {
    if (f.scope && (row.at === 'overview' || !inScope(ix, row.at, f.scope))) return false;
    if (f.levels?.size && !f.levels.has(row.level)) return false;
    if (f.tags?.size) {
      const keys = new Set(assumptionTags(ix, row).map((tag) => tag.key));
      for (const tag of f.tags) if (!keys.has(tag)) return false;
    }
    if (words.length) {
      const text = fold(row.text + ' ' + (row.description || '') + ' ' + (row.why || '') + ' ' + (row.source || '') + ' ' + (row.id || ''));
      if (!words.every((w) => text.includes(w))) return false;
    }
    return true;
  });
}

/** Rows grouped by their place: the project, then each service, its functions and their steps, with counts. */
export function groupAssumptions(ix, rows) {
  const groups = new Map();
  const add = (key, title, address, depth, row) => {
    if (!groups.has(key)) groups.set(key, { key, title, address, depth, rows: [], count: 0 });
    if (row) groups.get(key).rows.push(row);
  };
  for (const row of rows) {
    if (row.at === 'overview') {
      add('project', null, 'overview', 0, row);
      continue;
    }
    const chain = placeChain(ix, row.at);
    const sid = chain.find((a) => a.startsWith('u-'));
    const fid = chain.find((a) => a.startsWith('f-'));
    add(sid, ix.service.get(sid?.slice(2))?.n || sid, sid, 0, fid ? null : row);
    if (fid) add(fid, ix.fn.get(fid.slice(2))?.n || fid, fid, 1, row);
  }
  const rank = new Map([['project', -1]]);
  ix.services.forEach((sv, i) => rank.set('u-' + sv.id, i * 1000));
  ix.functions.forEach((fn, i) => rank.set('f-' + fn.id, ix.services.findIndex((sv) => sv.id === fn.svc) * 1000 + 1 + i));
  const out = [...groups.values()].sort((x, y) => (rank.get(x.key) ?? 1e9) - (rank.get(y.key) ?? 1e9));
  for (const g of out) g.count = g.depth === 0 && g.key !== 'project'
    ? out.filter((x) => x.key === g.key || (x.depth === 1 && placeChain(ix, x.address).includes(g.address))).reduce((n, x) => n + x.rows.length, 0)
    : g.rows.length;
  return out;
}

/**
 * Marks of a draft on the model it would leave: each added or changed address, and 'inside' on every element
 * above one, so a diagram shows where to look. Removed elements are gone from that model and stay in the list.
 */
// The steps of a flow whose message details a change adds, changes or removes (unit.details is keyed by step).
function changedDetails(c) {
  const before = c.before?.unit?.details || {};
  const after = c.after?.unit?.details || {};
  return [...new Set([...Object.keys(before), ...Object.keys(after)])]
    .filter((key) => JSON.stringify(before[key]) !== JSON.stringify(after[key]));
}

export function draftMarks(ix, changes) {
  const marks = new Map();
  for (const c of changes || []) {
    if (c.change === 'removed') continue;
    marks.set(c.address, c.change);
  }
  // A flow that changes only the details of its messages marks the steps those messages belong to.
  for (const c of changes || []) {
    if (c.change === 'changed') for (const key of changedDetails(c)) if (!marks.has(key)) marks.set(key, 'changed');
  }
  for (const c of changes || []) {
    if (c.change === 'removed') continue;
    for (const p of unitParents(ix, c.address)) if (!marks.has(p)) marks.set(p, 'inside');
  }
  return marks;
}

/**
 * The marks of a draft on the model as it is now, for the view before approval: changed and removed addresses and
 * 'inside' above them. Added elements are not in that model yet.
 */
export function draftMarksBefore(ix, changes) {
  const marks = new Map();
  for (const c of changes || []) if (c.change !== 'added') marks.set(c.address, c.change);
  for (const c of changes || []) {
    if (c.change === 'changed') for (const key of changedDetails(c)) if (!marks.has(key)) marks.set(key, 'changed');
  }
  for (const c of changes || []) {
    if (c.change === 'added') continue;
    for (const p of unitParents(ix, c.address)) if (!marks.has(p)) marks.set(p, 'inside');
  }
  return marks;
}

/**
 * What a draft does, element by element, for a sentence a person reads before deciding: the added, changed and
 * removed elements with their kind and name; a changed one also with the fields it changes and, for the details of
 * messages of a flow, the names of those messages.
 */
export function draftSummary(changes) {
  const out = { added: [], changed: [], removed: [] };
  for (const c of changes || []) {
    const entry = { address: c.address, kind: c.kind, type: c.type, relation: c.relation, label: c.label || c.address };
    if (c.change === 'changed') {
      entry.fields = changeLines(c).map((l) => l.field);
      const before = c.before?.unit?.details || {};
      const after = c.after?.unit?.details || {};
      const messages = [];
      for (const key of changedDetails(c)) {
        for (const m of after[key] || before[key] || []) if (m?.label && !messages.includes(m.label)) messages.push(m.label);
      }
      if (messages.length) entry.messages = messages;
    }
    (out[c.change] || out.changed).push(entry);
  }
  return out;
}

// The fields of a change worth a line in the list, in the words of the model; unit holds the rest.
const CHANGE_FIELDS = ['label', 'description', 'rationale', 'status', 'superseded_by', 'decided', 'parent', 'source', 'target', 'assumptions', 'type', 'relation'];

/** What changed in one element: the fields of the map and the keys of its unit object, each with before and after. */
export function changeLines(change) {
  const before = change.before || {};
  const after = change.after || {};
  const lines = [];
  for (const f of CHANGE_FIELDS) {
    if ((change.fields || []).includes(f)) lines.push({ field: f, before: before[f], after: after[f] });
  }
  if ((change.fields || []).includes('unit')) {
    const a = before.unit || {};
    const b = after.unit || {};
    for (const k of [...new Set([...Object.keys(a), ...Object.keys(b)])]) {
      if (k === 'i' || k === 'o') continue;
      if (JSON.stringify(a[k]) !== JSON.stringify(b[k])) lines.push({ field: k, before: a[k], after: b[k] });
    }
  }
  return lines;
}

/**
 * The product functions of the map beside the System (units.features): which are linked to each System address,
 * and which still wait to be assigned. Groups are only headings.
 */
export function featureLinks(units) {
  const features = units?.features || [];
  const byAddress = new Map();
  const unassigned = [];
  const assigned = [];
  for (const f of features) {
    if (f.type === 'group') continue;
    const links = f.system || [];
    if (!links.length) unassigned.push(f);
    else assigned.push(f);
    for (const a of links) {
      if (!byAddress.has(a)) byAddress.set(a, []);
      byAddress.get(a).push(f);
    }
  }
  return { byAddress, unassigned, assigned, total: unassigned.length + assigned.length };
}

/**
 * The elements of the System a product function can be linked to: services, their functions and the steps of
 * those functions, in the order of the model. Each has a kind, a title and where it is, for the search of the
 * page of product functions.
 */
export function systemTargets(ix) {
  const out = [];
  for (const s of ix.services) {
    out.push({ address: 'u-' + s.id, kind: 'service', title: s.n, where: '' });
    for (const f of ix.functions.filter((fn) => fn.svc === s.id)) {
      out.push({ address: 'f-' + f.id, kind: 'function', title: f.n, where: s.n });
      (f.steps || []).forEach((step, i) => {
        out.push({ address: stepAddress(f, i), kind: 'step', title: (i + 1) + '. ' + step.n, where: s.n + ' › ' + f.n });
      });
    }
  }
  return out;
}

/** The targets whose title, place or address hold every word of the query, ignoring case and Polish marks. */
export function findTargets(targets, query, limit = 200) {
  const words = fold(query).replace(/ł/g, 'l').split(/\s+/).filter(Boolean);
  const hits = targets.filter((x) => {
    const text = fold(x.title + ' ' + x.where + ' ' + x.address).replace(/ł/g, 'l');
    return words.every((w) => text.includes(w));
  });
  return hits.slice(0, limit);
}
