import React, { createContext, useContext, useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  ArrowLeftRight, ChevronDown, ChevronRight, Copy, Diamond, LayoutGrid, ListChecks, ListOrdered, Maximize2,
  Bot, Check, Download, GitPullRequest, Info, Layers, Link2, Minus, PanelRightOpen, Pencil, Pin, PinOff, Plus, Search, SquareFunction, Unlink, UserRound, Waypoints, X,
} from 'lucide-react';
import { t, tn } from './i18n.mjs';
import Markdown from './Markdown.jsx';
import {
  anchorAddress, assumptionRows, counts, describe, exchangeScenarios, functionMessages, indexUnits, isProgram, lanesOf, routeOf, scenarioMessageRef, scenarioMessages,
  meetingEnds, tasksAt, threadOf, threadsOf, unbuiltList, unitAnchor, unitItem, verificationList,
  unitParents, unitPlaces, unitQuestions, withUnitPlaces, workPeople,
  assumptionTags, assumptionsMarkdown, changeLines, leadText, draftMarks, draftMarksBefore, draftSummary, featureLinks, findTargets, systemTargets, filterAssumptions, stepAddress, groupAssumptions, inScope, readFilters, scopeChoices, writeFilters,
  wrapWords,
} from './system.mjs';
import { WORK_LENSES, workIndex, workLens, workMarks } from './workMarks.mjs';
import { WorkLens, WorkLensMenu, WorkMarks } from './WorkMarks.jsx';
import { initials } from './team.mjs';
import SystemTree from './SystemTree.jsx';
import ScenarioMessage from './ScenarioMessage.jsx';
import ExecutionFlow from './ExecutionFlow.jsx';
import StepLogic from './StepLogic.jsx';
import SequenceArrow from './SequenceArrow.jsx';
import { scenarioExecutionSequence } from './scenarioExecutionSequence.mjs';
import { scenarioExecution } from './executionGraph.mjs';
import './scenarioExecution.css';
import { ScenarioIntent, ScenarioList } from './ScenarioIntent.jsx';
import ScenarioOutcomePicker from './ScenarioOutcomePicker.jsx';
import { architectureLabels, architectureTrace, diagramLevel, enterMarkAt, panelOnLeft, runsAt } from './systemTree.mjs';
import { AssumptionEditor, ElementAssumptionsEditor, ElementFieldsEditor, FeatureEditor } from './SystemEdit.jsx';
import SystemHistory from './SystemHistory.jsx';
import SystemStart from './SystemStart.jsx';
import { CheckBadge, ElementState, LifeBadge, boxClass } from './SystemStates.jsx';
import './system.css';
import { hasScenarioMap } from './scenarioMap.mjs';
import { KEPT_ROUTES } from './systemSection.mjs';
import './architectureDiagram.css';
import './systemDiagram.css';

// The System view: the project's model by services, from the overview of services and exchanges down to the
// sequence of one step. The model comes from GET /api/projects/{id}/units; the place in it is the location hash
// (#u-srv, #f-srv-http-claim, #k-srv-http-claim-2), so every element has its own address, and a task pinned to
// it carries the anchor unit:<address>.

// ---------- the model, shared by the menu and the page
const cache = new Map();
const listeners = new Set();
const unitsURL = (pid) => '/api/projects/' + encodeURIComponent(pid) + '/units';
const reads = new Map(); // key -> the number of its latest read, so an older answer never replaces a newer one
async function loadUnits(key, url) {
  const n = (reads.get(key) || 0) + 1;
  reads.set(key, n);
  let entry;
  try {
    const res = await fetch(url);
    const data = await res.json();
    entry = res.ok ? { data } : { error: data.error || t('Connection error.') };
  } catch (e) {
    entry = { error: e.message };
  }
  if (reads.get(key) !== n) return;
  cache.set(key, entry);
  listeners.forEach((fn) => fn());
}
// Forget what was read of a project, the model and its drafts, after a decision changed them. Every view that uses
// the model reads it again (useUnits).
function forgetUnits(pid) {
  for (const key of [...cache.keys()]) if (key === pid || key.startsWith(pid + '|')) cache.delete(key);
  listeners.forEach((fn) => fn());
  draftReaders.get(pid)?.();
}

// The draft shown over the model: {pid, id, version}, shared by the menu and the page. It is shown only when the user
// opens it (the bell, Proposals, a link with ?proposal=) and lives only as long as the page: a reload or a new tab
// starts without it, so no draft stands over the System by itself. Earlier versions kept it for the tab.
let draftValue = null;
try {
  sessionStorage.removeItem('tenetmap.system.draft');
} catch {
  // no storage, nothing to forget
}
const draftListeners = new Set();
function setSystemDraft(next) {
  const url = new URL(location.href);
  if (url.searchParams.has('draft') && url.searchParams.get('draft') !== next?.id) {
    url.searchParams.delete('draft');
    history.replaceState(history.state, '', url);
  }
  draftValue = next;
  for (const listener of draftListeners) listener(next);
}
/** Shows a draft of the map over the System, as a link to a draft from the inbox, a task or a question does. */
export function showSystemDraft(pid, id) {
  setSystemDraft({ pid, id, version: null });
}
/** Drops the preview of a draft that a link asked for but no project has, so it does not stay over every page. */
export function dropSystemDraft(id) {
  if (draftValue?.id === id) setSystemDraft(null);
}
function useSystemDraft() {
  const [value, setValue] = useState(draftValue);
  useEffect(() => {
    draftListeners.add(setValue);
    return () => draftListeners.delete(setValue);
  }, []);
  return [value, setSystemDraft];
}

export function useUnits(pid, current = false) {
  const [draft] = useSystemDraft();
  const shown = !current && draft && draft.pid === pid ? draft : null;
  const key = shown ? pid + '|' + shown.id + '|' + (shown.version || '') : pid;
  const url = shown
    ? unitsURL(pid) + '?' + new URLSearchParams({ draft: shown.id, ...(shown.version ? { version: shown.version } : {}) })
    : unitsURL(pid);
  const [, tick] = useState(0);
  useEffect(() => {
    const fn = () => tick((n) => n + 1);
    listeners.add(fn);
    return () => listeners.delete(fn);
  }, []);
  // Read the model whenever nothing is known of it: at the first use of a key, and after forgetUnits dropped it
  // while the key stayed (a draft compared with the current map keeps its address).
  useEffect(() => {
    if (pid && !cache.has(key)) {
      cache.set(key, { loading: true });
      loadUnits(key, url);
    }
  });
  const entry = cache.get(key) || { loading: true };
  const ix = useMemo(() => indexUnits(entry.data?.units || {}), [entry.data]);
  return { ...entry, ix, reload: () => loadUnits(key, url) };
}

// The open drafts of the map that change the System, read again every half minute.
const drafts = new Map();
const draftReaders = new Map();
function useDrafts(pid) {
  const [, tick] = useState(0);
  useEffect(() => {
    if (!pid) return undefined;
    const fn = () => tick((n) => n + 1);
    listeners.add(fn);
    let alive = true;
    const read = async () => {
      try {
        const res = await fetch(unitsURL(pid) + '/drafts');
        const data = await res.json();
        if (alive && res.ok) {
          drafts.set(pid, data.drafts || []);
          listeners.forEach((f) => f());
        }
      } catch {
        // the next round tries again
      }
    };
    if (!drafts.has(pid)) read();
    draftReaders.set(pid, read);
    const timer = setInterval(read, 30000);
    return () => {
      alive = false;
      if (draftReaders.get(pid) === read) draftReaders.delete(pid);
      clearInterval(timer);
      listeners.delete(fn);
    };
  }, [pid]);
  return drafts.get(pid) || [];
}

export function useSystemRoute() {
  const [route, setRoute] = useState(() => routeOf(location.hash));
  useEffect(() => {
    const on = () => setRoute(routeOf(location.hash));
    addEventListener('hashchange', on);
    return () => removeEventListener('hashchange', on);
  }, []);
  return route;
}
// The query after the route in the hash (#assumptions?in=u-srv&lv=k): the filters of a list, as a link to send.
// Writing it replaces the address without a new entry and without a reload.
function useHashQuery() {
  const read = () => location.hash.split('?')[1] || '';
  const [query, setQuery] = useState(read);
  useEffect(() => {
    const on = () => setQuery(read());
    addEventListener('hashchange', on);
    return () => removeEventListener('hashchange', on);
  }, []);
  const write = (next) => {
    const base = location.hash.split('?')[0] || '#overview';
    history.replaceState(history.state, '', location.pathname + location.search + base + (next ? '?' + next : ''));
    setQuery(next);
  };
  return [query, write];
}

const SCOPE_KINDS = { service: t('Service'), thread: t('Thread'), function: t('Function') };
const LEVEL_NAMES = { project: t('Project'), service: t('Service'), step: t('Step') };

// Filters of a list: the place in the tree with a search by name, levels, words and active tags, the count and Clear.
function ListFilters({ ix, f, set, shown, total, levels = true, extra = null }) {
  const choices = useMemo(() => scopeChoices(ix), [ix]);
  const nameOf = (c) => c.label + ' · ' + SCOPE_KINDS[c.kind] + (c.within ? ' · ' + c.within : '');
  const [typed, setTyped] = useState('');
  const scope = choices.find((c) => c.address === f.scope);
  const pickScope = (text) => {
    setTyped(text);
    const found = choices.find((c) => nameOf(c) === text);
    if (found) {
      set({ ...f, scope: found.address });
      setTyped('');
    }
  };
  const toggleLevel = (level) => {
    const next = new Set(f.levels);
    next.has(level) ? next.delete(level) : next.add(level);
    set({ ...f, levels: next });
  };
  const dropTag = (tag) => {
    const next = new Set(f.tags);
    next.delete(tag);
    set({ ...f, tags: next });
  };
  const busy = f.scope || f.levels.size || f.tags.size || f.q;
  return (
    <div className="sys-filters">
      <div className="sys-filters-row">
        <label className="sys-scope">
          <span>{t('Where')}</span>
          {scope ? (
            <span className="sys-chip on">
              {SCOPE_KINDS[scope.kind]}: {scope.label}
              <button type="button" aria-label={t('The whole project')} onClick={() => set({ ...f, scope: '' })}><X size={12} /></button>
            </span>
          ) : (
            <>
              <input list="sys-scopes" value={typed} placeholder={t('The whole project · type a service, thread or function')}
                onChange={(ev) => pickScope(ev.target.value)} />
              <datalist id="sys-scopes">
                {choices.map((c) => <option key={c.address} value={nameOf(c)} />)}
              </datalist>
            </>
          )}
        </label>
        {levels && (
          <span className="sys-levels" role="group" aria-label={t('Level')}>
            {Object.entries(LEVEL_NAMES).map(([level, label]) => (
              <button key={level} type="button" className={'btn small' + (f.levels.has(level) ? ' active' : '')}
                aria-pressed={f.levels.has(level)} onClick={() => toggleLevel(level)}>{label}</button>
            ))}
          </span>
        )}
        <input className="sys-search" type="search" value={f.q} placeholder={t('Search in the text and the source')}
          onChange={(ev) => set({ ...f, q: ev.target.value })} />
        <span className="sys-count">{t('{shown} of {total}', { shown, total })}</span>
        {busy ? <button type="button" className="btn small" onClick={() => set({ scope: '', levels: new Set(), tags: new Set(), q: '' })}>{t('Clear')}</button> : null}
        {extra && <span className="sys-filters-extra">{extra}</span>}
      </div>
      {f.tags.size > 0 && (
        <div className="sys-filters-row">
          {[...f.tags].map((tag) => (
            <span key={tag} className="sys-chip on">
              {tag.replace(/^[a-z]+:/, '')}
              <button type="button" aria-label={t('Remove the tag {tag}', { tag })} onClick={() => dropTag(tag)}><X size={12} /></button>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}

const go = (route) => {
  if (location.hash.slice(1) !== route) location.hash = route;
};

function exchangeRoute(service, protocol, selection) {
  const q = new URLSearchParams();
  if (service) q.set('service', service);
  if (protocol) q.set('protocol', protocol);
  if (selection) q.set('sel', selection);
  return 'relations' + (q.size ? '?' + q : '');
}

function ExchangeScenarios({ ix, exchange, service, protocol, detailed = false }) {
  const traces = exchangeScenarios(ix, exchange);
  if (!traces.length) return detailed ? <div className="sys-place">{t('No scenario yet.')}</div> : '—';
  return (
    <ul className="sys-exchange-scenarios">
      {traces.map(({ scenario, messages }) => {
        const q = new URLSearchParams({ exchange: exchange.id });
        if (service) q.set('service', service);
        if (protocol) q.set('protocol', protocol);
        const path = '#w-' + scenario.id;
        const messagePath = (m) => path + '?' + new URLSearchParams([...q, scenarioMessageRef(m)]);
        return (
          <li key={scenario.id}>
            {detailed || !messages.length
              ? <a href={path + '?' + q}>{scenario.n}</a>
              : <a href={messagePath(messages.find((m) => !m.reply) || messages[0])}>{scenario.n}</a>}
            {detailed && messages.length > 0 && (
              <ul>
                {messages.map((m) => {
                  const handler = m.receiver && describe(ix, m.receiver);
                  return (
                    <li key={m.number}>
                      <a href={messagePath(m)}>{m.label}</a>
                      {handler && (
                        <a className="sys-exchange-handler" href={'#' + m.receiver + '?' + new URLSearchParams([
                          ...q, scenarioMessageRef(m), ['flow', 'w-' + scenario.id], ['closed', '1'],
                        ])}>{t('Receiving function')} · {handler.title}</a>
                      )}
                    </li>
                  );
                })}
              </ul>
            )}
          </li>
        );
      })}
    </ul>
  );
}

const SERVICE_COLORS = { srv: 'var(--sys-srv)', web: 'var(--sys-web)', hdr: 'var(--sys-hdr)', cli: 'var(--sys-cli)', db: 'var(--sys-db)' };
const colorOf = (id) => SERVICE_COLORS[id] || 'var(--sys-ext)';
const STATE_LABELS = {
  kod: t('in the code'),
  plan: t('from the plan'),
  zal: t('assumed'),
  brak: t('not in the code'),
};
const STATE_HINTS = {
  kod: t('The model marks this assumption as checked against the code.'),
  plan: t('From the plan, the roadmap or decisions; to check against the code.'),
  zal: t('Assumed in the model; to check against the code.'),
  brak: t('In the plan, not in the code yet.'),
};
// The state v of an assumption; an element shows its two states instead (ElementState).
function StateBadge({ v }) {
  if (!STATE_LABELS[v]) return null;
  return <span className={'sys-badge s-' + v} title={STATE_HINTS[v]}>{STATE_LABELS[v]}</span>;
}
// The status of an assumption of the project on the map: it binds, is proposed, or is superseded.
const RULE_LABELS = { accepted: t('Binding'), proposed: t('Proposal'), superseded: t('Superseded') };
function RuleBadge({ status }) {
  return <span className={'sys-badge r-' + status}>{RULE_LABELS[status] || status}</span>;
}
const KIND_LABELS = {
  'service:usluga': t('Service'),
  'service:dane': t('Data store'),
  'service:lib': t('Shared part'),
  'service:zewn': t('External system'),
  process: t('Process'),
  thread: t('Thread'),
  function: t('Function'),
  exchange: t('Exchange between services'),
  scenario: t('Flow'),
  meeting: t('Meeting point of threads'),
};
const kindLabel = (d) =>
  d.kind === 'step' ? t('Step {number} of {count}', { number: d.number, count: d.of }) : KIND_LABELS[d.kind] || d.kind;
const CHECKS = {
  service: t('Name the folder and the entry point of the program; confirm that every file of code belongs to this one service.'),
  library: t('List the shared packages and the programs that compile them in.'),
  thread: t('Name the place where the thread starts (go …, a loop, a handler) with the file and symbol.'),
  function: t('Confirm the entry point and the order of the steps in the code.'),
  step: t('Name the function of this step with its file; check that its calls match the sequence.'),
  exchange: t('Name the client and the handler on both sides (route, MCP tool, command).'),
  scenario: t('Go through the scenario in the application and compare the order of the calls.'),
  meeting: t('Name the channel, lock or write through which the threads meet.'),
};
const sourceReference = (ix, e) => {
  const ref = e.ref ?? unitItem(ix, e.address)?.item?.ref;
  return typeof ref === 'string' ? ref.trim() : '';
};
const short = (s, n) => (s.length > n ? s.slice(0, n - 1) + '…' : s);

// ---------- a diagram that pans and zooms
const READABLE = 0.72;
// A page that is one big diagram gives it the whole middle; the description and the legend wait behind ⓘ.
const FullPage = createContext(null);

function InfoButton({ children }) {
  const [open, setOpen] = useState(false);
  const root = useRef(null);
  useEffect(() => {
    if (!open) return undefined;
    const key = (ev) => {
      if (ev.key === 'Escape') {
        ev.stopPropagation();
        setOpen(false);
      }
    };
    const down = (ev) => {
      if (!root.current?.contains(ev.target)) setOpen(false);
    };
    addEventListener('keydown', key, true);
    addEventListener('pointerdown', down, true);
    return () => {
      removeEventListener('keydown', key, true);
      removeEventListener('pointerdown', down, true);
    };
  }, [open]);
  return (
    <span className="sys-info" ref={root}>
      <button type="button" className={'btn small' + (open ? ' active' : '')} aria-expanded={open}
        aria-label={t('About this diagram')} title={t('About this diagram')} onClick={() => setOpen(!open)}>
        <Info size={14} />
      </button>
      {open && <div className="sys-info-pop" role="dialog" aria-label={t('About this diagram')}>{children}</div>}
    </span>
  );
}

function PanCanvas({ width, height, overview = false, resetKey, focusLane, focusMessage, cameraStore, className = '', children }) {
  const page = useContext(FullPage);
  const full = Boolean(page);
  const box = useRef(null);
  const svg = useRef(null);
  const z = useRef({ s: 1, tx: 0, ty: 0, fit: true });
  const drag = useRef(null);
  const moved = useRef(false);
  const [label, setLabel] = useState('100%');
  const apply = (revealLane = false, revealMessage = false) => {
    const cv = box.current;
    const el = svg.current;
    if (!cv || !el) return;
    const v = z.current;
    const fitting = v.fit;
    const narrowSequence = cv.closest('.scenario-sequence') && matchMedia('(max-width: 760px)').matches;
    const overlayHeader = full && !narrowSequence;
    if (fitting) {
      const cw = cv.clientWidth;
      if (!overview && !full) {
        // A wide diagram keeps a readable size and pans sideways instead of shrinking to fit.
        const k0 = Math.min(1, Math.max(READABLE, (cw - 24) / width));
        cv.style.height = Math.round(Math.max(220, Math.min(height * k0 + 56, innerHeight * 0.78))) + 'px';
      }
      const ch = cv.clientHeight;
      const k = overview
        ? Math.min(cw / (width + 20), (ch - (full ? 60 : 0)) / (height + 20))
        : Math.min(1, Math.max(READABLE, Math.min((cw - 24) / width, (ch - (full ? 80 : 56)) / height)));
      v.s = k;
      v.tx = overview ? (cw - width * k) / 2 : Math.max(12, (cw - width * k) / 2);
      // On a full page the title and the tools float at the top; the diagram starts below them.
      v.ty = overview ? Math.max(full ? 52 : 0, (ch - height * k) / 2) : overlayHeader ? 56 : 12;
      v.fit = false;
    }
    if (focusMessage && (fitting || revealMessage)) {
      const arrow = el.querySelector(`[data-seq-number="${CSS.escape(focusMessage)}"] path.arr`)?.getBBox();
      if (arrow) {
        const k = v.s;
        if (arrow.width * k + 32 <= cv.clientWidth)
          v.tx = Math.max(16 - arrow.x * k, Math.min(v.tx, cv.clientWidth - 16 - (arrow.x + arrow.width) * k));
        const top = overlayHeader ? 72 : 24;
        const detail = narrowSequence && cv.closest('.sys-page')?.querySelector('.scenario-message');
        const panelTop = detail ? detail.getBoundingClientRect().top - cv.getBoundingClientRect().top - 14 : cv.clientHeight;
        const bottom = Math.max(top, Math.min(cv.clientHeight - 55, panelTop));
        v.ty = Math.max(top - arrow.y * k, Math.min(v.ty, bottom - (arrow.y + arrow.height) * k));
      }
    }
    if (focusLane && (fitting || revealLane)) {
      const lane = el.querySelector(`[data-a="${CSS.escape(focusLane)}"] > rect.lane`)?.getBBox();
      if (lane) {
        const panel = cv.closest('.sys-page')?.querySelector('.sys-panel');
        const viewport = cv.closest('.nl-diagram') || cv;
        const room = panel ? panel.getBoundingClientRect().left - viewport.getBoundingClientRect().left : cv.clientWidth;
        // A phone's inspector covers the canvas. Keep the whole lane in view when the inspector closes.
        const right = room >= lane.width * v.s + 24 ? Math.min(room, cv.clientWidth) : cv.clientWidth;
        v.tx = Math.max(12 - lane.x * v.s, Math.min(v.tx, right - 12 - (lane.x + lane.width) * v.s));
      }
    }
    el.style.transform = `translate(${v.tx}px,${v.ty}px) scale(${v.s})`;
    if (overview) {
      el.classList.toggle('far', v.s < 0.5);
      el.style.setProperty('--fs', (15 / v.s).toFixed(1));
    }
    setLabel(Math.round(v.s * 100) + '%');
  };
  const rememberCamera = () => {
    cameraStore?.set(resetKey, { ...z.current, w: box.current.clientWidth, h: box.current.clientHeight, message: focusMessage });
  };
  const zoomBy = (f, cx, cy) => {
    const cv = box.current;
    const v = z.current;
    if (cx == null) {
      cx = cv.clientWidth / 2;
      cy = cv.clientHeight / 2;
    }
    const ns = Math.min(3, Math.max(0.1, v.s * f));
    v.tx = cx - ((cx - v.tx) * ns) / v.s;
    v.ty = cy - ((cy - v.ty) * ns) / v.s;
    v.s = ns;
    apply();
    rememberCamera();
  };
  const fit = () => {
    cameraStore?.delete(resetKey);
    z.current.fit = true;
    apply();
  };
  const restoreCamera = () => {
    const saved = cameraStore?.get(resetKey);
    if (!saved || saved.w !== box.current.clientWidth || saved.h !== box.current.clientHeight) return fit();
    z.current = { ...saved };
    apply(false, saved.message !== focusMessage);
    if (saved.message !== focusMessage) rememberCamera();
  };
  const onResize = useRef(restoreCamera);
  useLayoutEffect(() => { onResize.current = restoreCamera; });
  useLayoutEffect(restoreCamera, [resetKey, width, height, cameraStore]);
  const lastMessage = useRef(focusMessage);
  useLayoutEffect(() => {
    if (focusMessage && focusMessage !== lastMessage.current) {
      apply(false, true);
      rememberCamera();
    }
    lastMessage.current = focusMessage;
  }, [focusMessage]);
  useLayoutEffect(() => {
    if (focusLane) apply(true);
  }, [focusLane]);
  useEffect(() => {
    const cv = box.current;
    const wheel = (ev) => {
      if (!overview && !ev.ctrlKey && !ev.metaKey) return;
      ev.preventDefault();
      const r = cv.getBoundingClientRect();
      zoomBy(ev.deltaY < 0 ? 1.12 : 0.89, ev.clientX - r.left, ev.clientY - r.top);
    };
    const resize = () => onResize.current();
    cv.addEventListener('wheel', wheel, { passive: false });
    const observer = new ResizeObserver(resize);
    observer.observe(cv);
    return () => {
      cv.removeEventListener('wheel', wheel);
      observer.disconnect();
    };
  }, [overview, resetKey, cameraStore]);
  return (
    <div
      ref={box}
      className={'sys-canvas' + (overview ? ' overview' : '') + (full ? ' full' : '') + (className ? ' ' + className : '')}
      onPointerDown={(ev) => {
        if (ev.target.closest('.sys-zoom') || ev.button !== 0) return;
        moved.current = false;
        drag.current = { x: ev.clientX, y: ev.clientY, tx: z.current.tx, ty: z.current.ty };
      }}
      onPointerMove={(ev) => {
        const d = drag.current;
        if (!d) return;
        const dx = ev.clientX - d.x;
        const dy = ev.clientY - d.y;
        if (Math.abs(dx) + Math.abs(dy) > 4) {
          if (!moved.current) box.current.setPointerCapture?.(ev.pointerId);
          moved.current = true;
        }
        if (moved.current) {
          z.current.tx = d.tx + dx;
          z.current.ty = d.ty + dy;
          apply();
          rememberCamera();
        }
      }}
      onPointerUp={() => {
        drag.current = null;
      }}
      onClickCapture={(ev) => {
        if (moved.current) {
          ev.stopPropagation();
          moved.current = false;
        }
      }}
    >
      <svg ref={svg} viewBox={`0 0 ${width} ${height}`} width={width} height={height}>
        {children}
      </svg>
      <div className="sys-zoom">
        <button type="button" className="btn small" aria-label={t('Zoom out')} onClick={() => zoomBy(0.8)}>
          <Minus size={14} />
        </button>
        <button type="button" className="btn small" onClick={fit} title={t('Fit the whole diagram')}>
          <Maximize2 size={14} /> {label}
        </button>
        <button type="button" className="btn small" aria-label={t('Zoom in')} onClick={() => zoomBy(1.25)}>
          <Plus size={14} />
        </button>
      </div>
    </div>
  );
}

const Arrowhead = ({ id, fill = 'var(--sys-wire)', size = 7 }) => (
  <defs>
    <marker id={id} viewBox="0 0 10 10" refX="9" refY="5" markerWidth={size} markerHeight={size} orient="auto-start-reverse">
      <path d="M0,0L10,5L0,10z" fill={fill} />
    </marker>
  </defs>
);
const stateClass = (v) => (v === 'zal' ? ' zal' : v === 'brak' ? ' brak' : '');
// One click selects an element and shows it in the panel; a double click opens its page.
const pick = (address, ctx) => ({
  'data-a': address,
  className: 'clk' + (ctx.sel === address ? ' sel' : '') + (ctx.lit ? (ctx.lit.has(address) ? ' lit' : ' dim') : '') +
    (ctx.marks?.has(address) ? ' d-' + ctx.marks.get(address) : ''),
  onClick: (ev) => {
    ev.stopPropagation();
    ctx.select(ctx.sel === address ? null : address);
  },
  onDoubleClick: ctx.open ? () => ctx.open(address) : undefined,
});

// The mark of a block that has a diagram inside: a click on it goes in, like a double click on the block. Only
// the canvas that zooms between levels passes ctx.enter; a block without a diagram inside has no mark.
function EnterMark({ x, y, size, address, ctx }) {
  if (!ctx.enter) return null;
  return (
    <g className="sys-enter" role="button" tabIndex={0} aria-label={t('Go into the diagram')}
      onClick={(ev) => { ev.stopPropagation(); ctx.enter(address); }} onDoubleClick={(ev) => ev.stopPropagation()}
      onKeyDown={(ev) => { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); ev.stopPropagation(); ctx.enter(address); } }}>
      <title>{t('Go into the diagram (or double click the block)')}</title>
      <rect x={x} y={y} width={size} height={size} rx="6" />
      <path d={`M${x + 8},${y + 6}h8v8M${x + 16},${y + 6}l-9,9`} />
    </g>
  );
}

// ---------- work on the model: tasks, results to accept, blockers and questions, counted once up the tree
let lensValue = '';
const lensListeners = new Set();
// The work filter is shared by the page and the Structure tree, so both light the same elements.
function useSystemLens() {
  const [value, setValue] = useState(lensValue);
  useEffect(() => {
    lensListeners.add(setValue);
    return () => lensListeners.delete(setValue);
  }, []);
  const set = (next) => {
    lensValue = next;
    for (const listener of lensListeners) listener(next);
  };
  return [value, set];
}

function useSystemWork({ ix, tasks, questions, members, me }) {
  return useMemo(() => {
    const work = workIndex({
      tasks: withUnitPlaces(ix, tasks), questions: unitQuestions(questions), anchors: unitPlaces(ix), members: members || [],
    });
    const lenses = Object.fromEntries(WORK_LENSES.map(([key]) => [key, workLens(work, key, { me })]));
    return { work, lenses };
  }, [ix, tasks, questions, members, me]);
}

// The marks of an element and the people working on it: a robot for an agent, a person for a human, with initials.
function SysWork({ entry, max = 2 }) {
  if (!workMarks(entry).length) return null;
  return (
    <span className="sys-workline">
      <WorkMarks entry={entry} className="sys-marks" />
      {workPeople(entry, max).map((p) => (
        <span key={p.name} className={'sys-person' + (p.agent ? ' agent' : '')} title={p.name + ' · ' + p.tasks.join(', ')}>
          {p.agent ? <Bot size={11} aria-hidden="true" /> : <UserRound size={11} aria-hidden="true" />}
          {initials(p.name)}
        </span>
      ))}
    </span>
  );
}

// The same in a diagram, right-aligned at (x, y).
function SvgWork({ x, y, entry, w = 190 }) {
  if (!workMarks(entry).length) return null;
  return (
    <foreignObject x={x - w} y={y} width={w} height="22" className="sys-fo">
      <div className="sys-fo-in"><SysWork entry={entry} /></div>
    </foreignObject>
  );
}

function ArchitectureIcon({ icon: Icon, x, y, tone = 'var(--sys-diagram-active)' }) {
  return (
    <g className="sys-architecture-icon" style={{ '--sys-architecture-icon': tone }} aria-hidden="true">
      <rect x={x} y={y} width="23" height="23" rx="6" />
      <Icon x={x + 4.5} y={y + 4.5} width="14" height="14" />
    </g>
  );
}

function ArchitectureCaption({ x, y, width, title, detail, children, overview }) {
  return (
    <foreignObject className={'sys-architecture-caption' + (overview ? ' near' : '')} x={x} y={y} width={width} height={children ? 54 : 39}>
      <div>
        <strong>{title}</strong>
        {detail && <span className={overview ? undefined : 'mono'}>{detail}</span>}
        {children && <small>{children}</small>}
      </div>
    </foreignObject>
  );
}

// ---------- the overview: services as blocks, exchanges as arrows
function Overview({ ix, ctx }) {
  const marker = useId();
  const trace = architectureTrace(ix, ctx.sel);
  const labels = useMemo(() => architectureLabels(ix.services, ix.exchanges), [ix]);
  const exchanges = [...ix.exchanges].sort((a, b) => Number(trace.links.has(a.id)) - Number(trace.links.has(b.id))).map((x) => {
    const pts = x.pts || [];
    if (pts.length < 2) return null;
    const d = 'M' + pts.map((p) => p.join(',')).join('L');
    const label = labels.get(x.id);
    const related = trace.links.has(x.id);
    const arrow = `url(#${marker}${related ? '-focus' : ''})`;
    const edge = pick(x.id, { ...ctx, open: null });
    const description = describe(ix, x.id);
    const title = [description?.title, x.pr, x.w].filter(Boolean).join(' · ');
    return (
      <g key={x.id} {...edge} className={edge.className + (related ? ' sys-trace' : '')}
        role="button" tabIndex={0} aria-label={title} aria-pressed={ctx.sel === x.id}
        onKeyDown={(ev) => {
          if (ev.key !== 'Enter' && ev.key !== ' ') return;
          ev.preventDefault();
          edge.onClick(ev);
        }}>
        <title>{title}</title>
        <path d={d} className="arr" markerEnd={arrow} markerStart={x.both ? arrow : undefined} />
        <path d={d} className="sys-exchange-hit" stroke="transparent" strokeWidth="16" fill="none" />
        {label && (
          <g className="near sys-exchange-label">
            <rect className="lbl" x={label.x} y={label.y} width={label.w} height={label.h} rx="5" />
            <text x={label.x + label.w / 2} y={label.y + label.h / 2} dominantBaseline="central"
              textAnchor="middle" fontSize="12" fontWeight="600">{label.text}</text>
            <SvgWork x={label.x + label.w} y={label.y - 20} entry={ctx.work?.get(x.id)} />
          </g>
        )}
      </g>
    );
  });
  const blocks = ix.services.map((s) => {
    if (s.x == null) return null;
    const ext = s.k === 'zewn';
    const lib = s.k === 'lib';
    const count = tasksAt(ix, ctx.tasks, 'u-' + s.id, true).length;
    const procs = [];
    let y = s.y + 62;
    for (const p of s.procs || []) {
      const threads = p.threads || [];
      procs.push(<text key={p.id + 'n'} x={s.x + 18} y={y + 4} fontSize="11" className="mut mono near">{p.n}</text>);
      y += 12;
      const ph = threads.length * (s.id === 'srv' ? 70 : Math.min(52, (s.h - 90) / Math.max(1, threads.length)));
      procs.push(<rect key={p.id + 'r'} x={s.x + 14} y={y} width={s.w - 28} height={ph + 8} rx="8" className="near sys-process-outline" />);
      y += 6;
      const rh = ph / Math.max(1, threads.length);
      for (const th of threads) {
        const names = (th.f || []).map((f) => ix.fn.get(f)?.n || f).join(' · ');
        const a = 't-' + s.id + '-' + th.id;
        procs.push(
          <g key={a} {...pick(a, { ...ctx, open: null })}>
            <rect className="box soft near sys-architecture-overview-thread" x={s.x + 20} y={y} width={s.w - 40} height={rh - 6} rx="6" />
            <text className="near" x={s.x + 30} y={y + 17} fontSize="12.5" fontWeight="600">{th.n}{th.par ? ' ⫴' : ''}</text>
            <text className="near mut" x={s.x + s.w - 30} y={y + 17} fontSize="11" textAnchor="end">
              {t('{count} functions', { count: (th.f || []).length })}
            </text>
            {rh > 40 && <text className="near mut" x={s.x + 30} y={y + 34} fontSize="10.5">{short(names, Math.floor(s.w / 5.6))}</text>}
            <SvgWork x={s.x + s.w - 24} y={y - 10} entry={ctx.work?.get(a)} />
          </g>,
        );
        y += rh;
      }
      y += 10;
    }
    const threads = threadsOf(s);
    const functions = threads.reduce((n, th) => n + (th.f || []).length, 0);
    // The mark that goes inside sits in the top right corner of the block, clear of the threads below its header.
    const enters = Boolean(ctx.enter) && isProgram(s) && threads.length > 0;
    const address = 'u-' + s.id;
    const card = pick(address, { ...ctx, open: isProgram(s) ? ctx.open : null });
    const work = ctx.work?.get(address);
    const taskLabel = !work && count > 0 ? t('{count} tasks', { count }) : null;
    const captionWidth = s.w - 52 - (enters ? 28 : 0) - (taskLabel ? taskLabel.length * 6 + 8 : 0);
    return (
      <g key={s.id} {...card} className={card.className + (trace.services.has(s.id) ? ' sys-related' : '')}>
        <rect className={'box sys-architecture-service' + (ext ? ' external' : '') + boxClass(describe(ix, address))}
          x={s.x} y={s.y} width={s.w} height={s.h} rx="10" strokeDasharray={ext || lib ? '6 5' : undefined}
          role="button" tabIndex={0} aria-label={s.n} aria-pressed={ctx.sel === address}
          onKeyDown={(ev) => {
            if (ev.key !== 'Enter' && ev.key !== ' ') return;
            ev.preventDefault();
            card.onClick(ev);
          }} />
        <title>{[s.n, s.tech].filter(Boolean).join(' · ')}</title>
        <g className="near"><ArchitectureIcon icon={ext ? Link2 : lib ? Layers : Waypoints} x={s.x + 12} y={s.y + 12} tone={colorOf(s.id)} /></g>
        <ArchitectureCaption x={s.x + 44} y={s.y + 13} width={Math.max(1, captionWidth)} title={s.n} detail={s.tech} overview />
        <text className="farv" x={s.x + 12} y={s.y + Math.min(s.h / 2, 70)} style={{ fontSize: `calc(var(--fs, 30) * ${ext ? 0.8 : 1}px)` }} fontWeight="700">
          {s.sh || s.n}
        </text>
        {threads.length > 0 && (
          <text className="farv mut" x={s.x + 12} y={s.y + Math.min(s.h / 2, 70)} dy="1.4em" style={{ fontSize: 'calc(var(--fs, 30) * 0.7px)' }}>
            {t('{threads} threads · {functions} functions', { threads: threads.length, functions })}
          </text>
        )}
        {enters && <EnterMark {...enterMarkAt(s, { top: 14, right: 8 })} address={'u-' + s.id} ctx={ctx} />}
        {work ? <SvgWork x={s.x + s.w - 8} y={s.y - 11} entry={work} />
          : taskLabel && <text className="near acc" x={s.x + s.w - (enters ? 38 : 12)} y={s.y + 25} textAnchor="end" fontSize="11">{taskLabel}</text>}
        {procs}
      </g>
    );
  });
  const W = Math.max(400, ...ix.services.filter((s) => s.x != null).map((s) => s.x + s.w + 40));
  const H = Math.max(300, ...ix.services.filter((s) => s.x != null).map((s) => s.y + s.h + 60));
  return (
    <PanCanvas width={W} height={H} overview resetKey="overview" className="sys-architecture-diagram">
      <Arrowhead id={marker} fill="var(--sys-architecture-wire)" size={6} />
      <Arrowhead id={marker + '-focus'} fill="var(--sys-focus)" size={5} />
      <g>{exchanges}</g>
      {blocks}
    </PanCanvas>
  );
}

// A service contains independent entry points, grouped by the process and thread that handle them.
function ServiceDiagram({ ix, s, process, ctx }) {
  const processes = process ? [process] : s.procs || [];
  if (!processes.length) return <p className="sys-lead">{t('This part has no threads of its own.')}</p>;
  const CW = 230, GAP = 48, CH = 64, CG = 12, TOP = 77, L = 30;
  const EMPTY_HEIGHT = 35;
  const pos = new Map();
  const selectedFunctions = new Set();
  let maxY = TOP + EMPTY_HEIGHT;
  let columns = 0;
  const groups = processes.map((p) => {
    const first = columns;
    const processSelected = ctx.sel === 'p-' + s.id + '-' + p.id;
    const lanes = (p.threads || []).map((th, i) => {
      const x = L + (first + i) * (CW + GAP);
      const threadSelected = ctx.sel === 't-' + s.id + '-' + th.id;
      (th.f || []).forEach((f, j) => {
        const y = TOP + j * (CH + CG);
        pos.set(f, { x, y });
        maxY = Math.max(maxY, y + CH);
        if (processSelected || threadSelected || ctx.sel === 'f-' + f) selectedFunctions.add(f);
      });
      return { th, x };
    });
    const count = Math.max(lanes.length, 1);
    columns += count;
    return { p, lanes, left: L + first * (CW + GAP) - 22, width: count * (CW + GAP) - GAP + 44 };
  });
  const W = L * 2 + columns * (CW + GAP) - GAP;
  const H = maxY + 36;
  const meetings = ix.sync.flatMap((meeting) => {
    const ends = meetingEnds(ix, meeting);
    return ends.every((f) => f?.svc === s.id && pos.has(f.id)) ? [{ meeting, ends }] : [];
  });
  const tracedMeetings = new Set();
  const relatedFunctions = new Set(selectedFunctions);
  for (const { meeting, ends } of meetings) {
    if (ctx.sel === 's-' + meeting.id || ends.some((f) => selectedFunctions.has(f.id))) {
      tracedMeetings.add(meeting.id);
      ends.forEach((f) => relatedFunctions.add(f.id));
    }
  }
  return (
    <PanCanvas width={W} height={H} resetKey={process ? 'p-' + s.id + '-' + process.id : 'u-' + s.id}
      focusLane={ctx.focusLane} className="sys-architecture-diagram">
      {groups.map(({ p, lanes, left, width }) => (
        <g key={p.id} {...pick('p-' + s.id + '-' + p.id, ctx)}>
          <title>{p.n}</title>
          <rect className="sys-service-frame" x={left} y="8" width={width} height={H - 16} rx="12" />
          <text x={left + 12} y="28" fontSize="12" className="mut mono">{short(p.n || p.id, Math.floor((width - 24) / 7.5))}</text>
          {!lanes.length && <text x={left + 12} y="59" fontSize="12" className="mut">{t('This part has no threads of its own.')}</text>}
        </g>
      ))}
      {groups.flatMap(({ lanes }) => lanes).map(({ th, x }) => {
        const a = 't-' + s.id + '-' + th.id;
        const lane = pick(a, { ...ctx, open: null });
        const functions = th.f || [];
        const empty = functions.length === 0;
        const related = ctx.sel !== a && functions.some((id) => relatedFunctions.has(id));
        return (
          <g key={th.id}>
            <g {...lane} className={lane.className + (related ? ' sys-related' : '')}>
              <title>{th.n}{th.par ? ' · ' + t('Concurrent executions') : ''}</title>
              <rect className="lane sys-service-lane" x={x - 10} y="38" width={CW + 20}
                height={empty ? TOP + EMPTY_HEIGHT - 28 : H - 56} rx="10" />
              <rect className="sys-service-lane-head" x={x - 10} y="38" width={CW + 20} height="31" rx="8" />
              <ArchitectureIcon icon={th.par ? ArrowLeftRight : Layers} x={x} y={42} tone="var(--sys-wire)" />
              <text x={x + 30} y="58" fontSize="13" fontWeight="650">{short(th.n || th.id, 28)}</text>
              <SvgWork x={x + CW + 6} y="42" entry={ctx.work?.get(a)} />
              {empty && <g className="sys-architecture-empty">
                <rect x={x} y={TOP} width={CW} height={EMPTY_HEIGHT} rx="7" />
                <text x={x + 12} y={TOP + 22} className="mut" fontSize="12">{t('No functions assigned.')}</text>
              </g>}
            </g>
            {functions.map((f) => {
              const F = ix.fn.get(f);
              const p = pos.get(f);
              if (!F) return null;
              const count = tasksAt(ix, ctx.tasks, 'f-' + f, true).length;
              const card = pick('f-' + f, ctx);
              return (
                <g key={f}>
                  <g {...card} className={card.className + (ctx.sel !== 'f-' + f && relatedFunctions.has(f) ? ' sys-related' : '')}>
                    <title>{[F.n, F.entry && t('Entry point:') + ' ' + F.entry].filter(Boolean).join(' · ')}</title>
                    <rect className={'box sys-architecture-function' + boxClass(describe(ix, 'f-' + f))} x={p.x} y={p.y} width={CW} height={CH} rx="8" />
                    <ArchitectureIcon icon={SquareFunction} x={p.x + 10} y={p.y + 10} />
                    <ArchitectureCaption x={p.x + 41} y={p.y + 9} width={CW - (ctx.enter ? 76 : 53)} title={F.n} detail={F.entry}>
                      {t('{count} steps', { count: (F.steps || []).length })}
                      {count > 0 && <span className="sys-architecture-count">{' · ' + t('{count} tasks', { count })}</span>}
                    </ArchitectureCaption>
                    <EnterMark {...enterMarkAt({ x: p.x, y: p.y, w: CW })} address={'f-' + f} ctx={ctx} />
                    <SvgWork x={p.x + CW - 6} y={p.y - 11} entry={ctx.work?.get('f-' + f)} />
                  </g>
                </g>
              );
            })}
          </g>
        );
      })}
      {meetings.map(({ meeting: y, ends }, k) => {
        const [pa, pb] = ends.map((f) => pos.get(f.id));
        const [A, B] = pa.x < pb.x ? [pa, pb] : [pb, pa];
        const sameLane = A.x === B.x;
        const ya = A.y + CH / 2 + 8, yb = B.y + CH / 2 - 8;
        const mx = sameLane ? A.x + CW + 15 : (A.x + CW + B.x) / 2, my = (ya + yb) / 2;
        const address = 's-' + y.id;
        const connector = pick(address, { ...ctx, open: null });
        const path = `M${A.x + CW},${ya}H${mx}V${yb}H${sameLane ? B.x + CW : B.x}`;
        const label = [y.k, y.t].filter(Boolean).join(' · ') || t('Meeting point of threads');
        return (
          <g key={y.id} {...connector} className={connector.className + ' sys-service-meeting' + (tracedMeetings.has(y.id) ? ' sys-trace' : '')}
            role="button" tabIndex={0} aria-label={label} aria-pressed={ctx.sel === address}
            onKeyDown={(ev) => {
              if (ev.key === 'Enter' || ev.key === ' ') {
                ev.preventDefault();
                connector.onClick(ev);
              }
            }}>
            <title>{label}</title>
            <path className="sys-sync" d={path} />
            <path className="sys-sync-hit" d={path} />
            <rect className="syncd" x={mx - 11} y={my - 11} width="22" height="22" transform={`rotate(45 ${mx} ${my})`} />
            <text x={mx} y={my + 4} textAnchor="middle" fontSize="11" fontWeight="700" className="sys-sync-number">{k + 1}</text>
            <SvgWork x={mx + 12} y={my - 30} entry={ctx.work?.get(address)} />
          </g>
        );
      })}
    </PanCanvas>
  );
}

// ---------- a function as an activity: steps in the lanes of their participants
function Activity({ ix, f, focus, ctx }) {
  const lanes = f.lanes || [];
  const LW = 168, TOP = 58, RH = 84, BW = 150, BH = 58, L = 46;
  const W = L + lanes.length * LW + 16;
  const H = TOP + (f.steps || []).length * RH + 14;
  const cx = (i) => L + Math.max(0, lanes.indexOf(f.steps[i].lane)) * LW + LW / 2;
  const addresses = f.steps.map((_, i) => stepAddress(f, i));
  const selected = addresses.indexOf(ctx.sel);
  const active = selected === -1 ? (focus || 0) - 1 : selected;
  return (
    <PanCanvas width={W} height={H} resetKey={'a-' + f.id}>
      <Arrowhead id="sys-ah3" fill="var(--sys-wire)" />
      <Arrowhead id="sys-ah3-trace" fill="var(--sys-focus)" />
      {lanes.map((l, i) => {
        const x = L + i * LW;
        const p = ix.participants[l] || { n: l };
        return (
          <g key={l}>
            <rect className={'sys-activity-lane ' + (i % 2 ? 'lane2' : 'lane')} x={x} y="6" width={LW} height={H - 12} rx="6" />
            <text x={x + LW / 2} y="26" textAnchor="middle" fontSize="12.5" fontWeight="700">{p.n}</text>
            <text x={x + LW / 2} y="42" textAnchor="middle" fontSize="10.5" className="mut">{p.s}</text>
          </g>
        );
      })}
      {f.steps.map((s, i) => {
        if (!i) return null;
        const x1 = cx(i - 1), y1 = TOP + (i - 1) * RH + BH, x2 = cx(i), y2 = TOP + i * RH;
        const trace = active === i - 1 || active === i;
        return (
          <g key={'e' + i} className={trace ? 'sys-trace' : undefined}>
            <path className="arr" d={`M${x1},${y1}V${(y1 + y2) / 2}H${x2}V${y2 - 2}`} markerEnd={trace ? 'url(#sys-ah3-trace)' : 'url(#sys-ah3)'} />
          </g>
        );
      })}
      {f.steps.map((s, i) => {
        const a = addresses[i];
        const x = cx(i) - BW / 2, y = TOP + i * RH;
        const count = tasksAt(ix, ctx.tasks, a).length;
        const on = active === i;
        const related = active >= 0 && Math.abs(active - i) === 1;
        const cut = s.n.length > 21 ? s.n.lastIndexOf(' ', 21) : -1;
        const name = cut > 0 ? [s.n.slice(0, cut), short(s.n.slice(cut + 1), 22)] : [short(s.n, 22)];
        const props = pick(a, ctx);
        return (
          <g key={a} {...props} className={props.className + (on && selected < 0 ? ' sel' : '') + (related ? ' sys-related' : '')}
            opacity={focus && !on && !related ? 0.55 : 1}>
            <title>{s.n}</title>
            <rect className={'box' + boxClass(describe(ix, a))} x={x} y={y} width={BW} height={BH} rx={s.dec ? 4 : 10} />
            <text x={x + 10} y={y + 16} fontSize="10.5" className="mut">
              {i + 1}{s.dec ? ' · ◇ ' + short(s.dec, 16) : ''}{s.sync ? ' · ◆' : ''}
            </text>
            {name.map((line, j) => (
              <text key={j} x={x + 10} y={y + 32 + j * 14} fontSize="12.5" fontWeight="600">{line}</text>
            ))}
            {ctx.work?.get(a) ? <SvgWork x={x + BW - 4} y={y - 11} entry={ctx.work.get(a)} />
              : count > 0 && <text x={x + BW - 8} y={y + BH - 6} textAnchor="end" fontSize="10.5" className="acc">{t('{count} tasks', { count })}</text>}
          </g>
        );
      })}
    </PanCanvas>
  );
}

// ---------- a sequence: a lane for each participant, the calls grouped by the step that makes them
function Sequence({ ix, lanes, messages, ctx, link = false, lw = 200, resetKey, cameraStore, activeMessage, onMessage, selectedOutcome }) {
  const marker = useId();
  const focusMarker = marker + '-focus';
  const G = 140, TOP = 64, RH = 40;
  const LW = Math.max(140, Math.min(lw, (ctx.width - 60 - G - 20) / Math.max(1, lanes.length)));
  const xi = Object.fromEntries(lanes.map((l, i) => [l, G + i * LW + LW / 2]));
  const W = G + lanes.length * LW + 20;
  const H = TOP + messages.length * RH + 30;
  // An outcome explains the selected exchange. Later messages on the main path may never run on this branch.
  // Keep the original canvas dimensions so switching an outcome or returning from its cause preserves the camera.
  const activeIndex = messages.indexOf(activeMessage);
  const focusY = TOP + activeIndex * RH + 14;
  const end = selectedOutcome && activeIndex >= 0 ? activeIndex + 1 : messages.length;
  const bottom = TOP + end * RH;
  const groups = [];
  for (let i = 0; i < end; ) {
    let j = i;
    while (j + 1 < end && messages[j + 1].group === messages[i].group) j++;
    groups.push([i, j]);
    i = j + 1;
  }
  return (
    <PanCanvas className="sys-sequence-diagram" width={W} height={H} resetKey={resetKey} cameraStore={cameraStore} focusMessage={activeMessage?.number}>
      <Arrowhead id={marker} fill="var(--sys-wire, var(--ink))" />
      <Arrowhead id={focusMarker} fill="var(--sys-focus, var(--accent))" />
      {lanes.map((l) => {
        const x = xi[l];
        const p = ix.participants[l] || { n: l };
        const connected = activeIndex >= 0 && (activeMessage.from === l || activeMessage.to === l);
        return (
          <g key={l} className={'sys-sequence-participant' + (connected ? ' is-connected' : '')}>
            <line className="life" x1={x} y1={TOP - 12} x2={x} y2={selectedOutcome ? bottom : H - 8} />
            {connected && <line className="life sys-sequence-focus" x1={x} y1={TOP - 12} x2={x} y2={focusY} />}
            <rect className="box" x={x - LW / 2 + 8} y="8" width={LW - 16} height="42" rx="8" style={{ '--participant-border': colorOf(p.svc) }} />
            <text x={x} y="26" textAnchor="middle" fontSize="12.5" fontWeight="700">{short(p.n, Math.floor(LW / 7.5))}</text>
            <text x={x} y="41" textAnchor="middle" fontSize="10.5" className="mut">{short(p.s || '', Math.floor(LW / 6))}</text>
          </g>
        );
      })}
      {groups.map(([a, b]) => {
        const m = messages[a];
        const y1 = TOP + a * RH - 4, y2 = TOP + (b + 1) * RH - 8;
        const on = ctx.sel === m.group;
        const dim = link && ctx.sel?.startsWith('k-') && !on && activeMessage?.group !== m.group;
        const props = pick(m.group, ctx);
        return (
          <g key={a} {...props} className={props.className + ' grp' + (on ? ' hi' : '') + (dim ? ' dim' : '')}>
            <rect className="grpbox" x="6" y={y1} width={W - 12} height={y2 - y1} rx="8" />
            <text x="16" y={y1 + 18} fontSize="11.5" fontWeight="700">
              {typeof m.groupTitle === 'number' ? t('Step {number}', { number: m.groupTitle }) : short(String(m.groupTitle), 18)}
            </text>
            <text x="16" y={y1 + 33} fontSize="10.5" className="mut">{short(m.groupNote || '', 20)}</text>
            {messages.slice(a, b + 1).map((q, r) => {
              const y = TOP + (a + r) * RH + 14;
              const selected = activeMessage === q;
              return <SequenceArrow key={r} message={q} x1={xi[q.from]} x2={xi[q.to]} y={y}
                hitX={G - 12} hitWidth={W - G + 6} rowHeight={RH} selected={selected}
                markerEnd={'url(#' + (selected ? focusMarker : marker) + ')'} onSelect={onMessage ? () => onMessage(q) : null} />;
            })}
          </g>
        );
      })}
      {selectedOutcome && <text className="scenario-outcome-caption" x="16" y={bottom + 15} fontSize="12" fontWeight="600">
        <title>{selectedOutcome.label}</title>{short(selectedOutcome.label, Math.floor((W - 32) / 8))}
      </text>}
    </PanCanvas>
  );
}

// The address of a page of the System view, for a new tab.
const systemHref = (pid, route) => '/?' + new URLSearchParams({ project: pid, page: 'system' }) + '#' + route;

// ---------- the menu of the System section, in the sidebar of the project
export function SystemNav({ pid, tasks, questions, members, me, active, onOpen, taskNav, wikiLink, repositoryLink, renderGroup }) {
  const { ix, data } = useUnits(pid);
  const openDrafts = useDrafts(pid);
  const { work, lenses } = useSystemWork({ ix, tasks, questions, members, me });
  const [lens] = useSystemLens();
  const lit = lens && lenses[lens] ? lenses[lens].ids : null;
  const route = useSystemRoute();
  const [open, setOpen] = useState(() => new Set());
  const c = counts(ix);
  const cur = active ? route : null;
  // A click stays in the app; Ctrl, Cmd or the middle button opens the address in a new tab.
  const follow = (route) => ({
    onClick: (ev) => {
      if (ev.ctrlKey || ev.metaKey || ev.shiftKey) {
        window.open(systemHref(pid, route), '_blank', 'noopener');
        return;
      }
      onOpen(route);
    },
    onAuxClick: (ev) => {
      if (ev.button === 1) window.open(systemHref(pid, route), '_blank', 'noopener');
    },
  });
  const item = (r, Icon, label, n, selected = cur === r) => (
    <button key={r} type="button" className={'nav sys-nav' + (selected ? ' active' : '')}
      title={label} aria-label={label} aria-current={selected ? 'page' : undefined} {...follow(r)}>
      <Icon size={18} />
      <span>{label}</span>
      {n > 0 && <b>{n}</b>}
    </button>
  );
  const rows = useMemo(() => structureRows(ix), [ix]);
  const current = currentRow(rows, cur);
  const treeOpen = open.has('root');
  const architectureSubview = cur === 'relations' || cur === 'verification';
  // The branches above the open page open with it; a branch closed by hand stays closed until the page changes.
  useEffect(() => {
    if (!current && !architectureSubview) return;
    setOpen((o) => {
      const n = new Set(o);
      if (architectureSubview) n.add('root');
      for (let r = rows.find((x) => x.key === current)?.parent; r; r = rows.find((x) => x.key === r)?.parent) n.add(r);
      return n.size === o.size ? o : n;
    });
  }, [architectureSubview, current, rows]);
  // The row of the open level comes into view, whether a click in the tree or on the diagram chose it.
  useEffect(() => {
    if (!current) return;
    requestAnimationFrame(() => document.querySelector('.sys-structure [aria-current="location"]')?.scrollIntoView({ block: 'nearest' }));
  }, [current]);
  const visible = rows.filter((r) => {
    if (r.key === 'root') return false;
    for (let p = r.parent; p; p = rows.find((x) => x.key === p)?.parent) if (!open.has(p)) return false;
    return true;
  });
  const toggle = (key) => setOpen((o) => {
    const n = new Set(o);
    n.has(key) ? n.delete(key) : n.add(key);
    return n;
  });
  const projectNavigation = (
    <>
      <div className="sys-architecture-link">
        {item('overview', LayoutGrid, t('System'), null, Boolean(current) || architectureSubview)}
        {data && rows.length > 1 && (
          <button type="button" className="sidebar-tree-toggle sys-architecture-toggle" aria-expanded={treeOpen}
            aria-controls="sidebar-architecture-tree"
            aria-label={(treeOpen ? t('Collapse') : t('Expand')) + ' · ' + t('Structure')} onClick={() => toggle('root')}>
            {treeOpen ? <ChevronDown size={14} aria-hidden="true" /> : <ChevronRight size={14} aria-hidden="true" />}
          </button>
        )}
      </div>
      {data && rows.length > 1 && (
        <section id="sidebar-architecture-tree" className="sidebar-explorer sys-structure" hidden={!treeOpen} aria-label={t('Structure')}>
          <div className="sh-nav-children">
            {item('relations', ArrowLeftRight, t('Service exchanges'), c.exchanges)}
            {item('verification', ListChecks, t('To verify'), c.unverified)}
          </div>
          <div className="sidebar-map-tree">
            <div className="sidebar-explorer-panel">
              <ul aria-label={t('Structure')}>
                {visible.map((r) => {
                  const hasChildren = rows.some((x) => x.parent === r.key);
                  const expanded = open.has(r.key);
                  const taskCount = r.address ? tasksAt(ix, tasks, r.address, true).length : 0;
                  const entry = work.get(r.address);
                  const dim = lit && !lit.has(r.address);
                  const Icon = r.icon;
                  return (
                    <li key={r.key} className={'sidebar-tree-item' + (dim ? ' sys-dim' : '')} style={{ '--tree-indent': Math.min(r.depth, 6) * 9 + 'px' }}>
                      <div className="sidebar-tree-row">
                        {hasChildren ? (
                          <button type="button" className="sidebar-tree-toggle" aria-expanded={expanded}
                            aria-label={(expanded ? t('Collapse') : t('Expand')) + ' · ' + r.label} onClick={() => toggle(r.key)}>
                            {expanded ? <ChevronDown size={13} aria-hidden="true" /> : <ChevronRight size={13} aria-hidden="true" />}
                          </button>
                        ) : <span aria-hidden="true" className="sidebar-tree-toggle-space" />}
                        <button type="button" className="sidebar-tree-name" title={r.label}
                          aria-current={current === r.key ? 'location' : undefined}
                          {...follow(r.address)}>
                          {r.color ? <i className="sys-dot" aria-hidden="true" style={{ background: r.color }} /> : <Icon size={14} aria-hidden="true" />}
                          <span>{r.label}</span>
                        </button>
                        {workMarks(entry).length > 0 ? <SysWork entry={entry} max={1} /> : taskCount > 0 ? (
                          <span className="sidebar-node-tasks" title={t('Tasks')}>
                            <ListChecks size={13} aria-hidden="true" />{taskCount}
                          </span>
                        ) : r.count > 0 ? <span className="sidebar-node-tasks sys-count" title={r.countTitle}>{r.count}</span> : null}
                      </div>
                    </li>
                  );
                })}
              </ul>
            </div>
          </div>
        </section>
      )}
      {taskNav}
      {item('scenarios', ListOrdered, t('Scenarios'), c.scenarios, cur === 'scenarios' || cur?.startsWith('w-'))}
      {item('assumptions', Diamond, t('Assumptions'), c.assumptions)}
      {wikiLink}
      {item('proposals', GitPullRequest, t('Model changes'), openDrafts.length, cur === 'proposals' || cur === 'history')}
      {repositoryLink}
    </>
  );
  // A model the System map draws (src/SystemSection.jsx): one item System opens the map, which holds the structure,
  // the scenarios and the code; the old tree, exchanges, verification and scenarios are not in the menu.
  const mapNavigation = (
    <>
      {item('overview', LayoutGrid, t('System'), null, cur !== null && !KEPT_ROUTES.includes(cur))}
      {taskNav}
      {item('assumptions', Diamond, t('Assumptions'), c.assumptions)}
      {wikiLink}
      {item('proposals', GitPullRequest, t('Model changes'), openDrafts.length, cur === 'proposals' || cur === 'history')}
      {repositoryLink}
    </>
  );
  return renderGroup('project-pages', t('Project'), hasScenarioMap(data?.units) ? mapNavigation : projectNavigation);
}

// The architecture tree shows the services and the execution contexts and steps they own.
function structureRows(ix) {
  const rows = [{ key: 'root', depth: 0, label: t('System'), icon: LayoutGrid, address: 'overview' }];
  for (const s of ix.services.filter(isProgram)) {
    const sk = 'u:' + s.id;
    rows.push({ key: sk, parent: 'root', depth: 1, label: s.n, address: 'u-' + s.id, color: colorOf(s.id) });
    const showProcesses = s.procs?.length > 1;
    for (const p of s.procs || []) {
      const pk = 'p:' + s.id + ':' + p.id;
      if (showProcesses) rows.push({ key: pk, parent: sk, depth: 2, label: p.n, icon: Layers, address: 'p-' + s.id + '-' + p.id });
      for (const th of p.threads || []) {
        const tk = 't:' + s.id + ':' + th.id;
        const depth = showProcesses ? 3 : 2;
        rows.push({ key: tk, parent: showProcesses ? pk : sk, depth, label: th.n, icon: Waypoints, address: 't-' + s.id + '-' + th.id });
        for (const f of th.f || []) {
          const F = ix.fn.get(f);
          if (!F) continue;
          rows.push({ key: 'f:' + f, parent: tk, depth: depth + 1, label: F.n, icon: SquareFunction, address: 'f-' + f,
            count: (F.steps || []).length, countTitle: t('Steps') });
          (F.steps || []).forEach((step, i) => {
            const a = stepAddress(F, i);
            rows.push({ key: 'k:' + a, parent: 'f:' + f, depth: depth + 2, label: step.n, icon: ChevronRight, address: a });
          });
        }
      }
    }
  }
  return rows;
}

// The row of the open page: a step belongs to its function, a meeting point to its service.
function currentRow(rows, route) {
  if (!route) return null;
  if (route === 'overview') return 'root';
  const m = /^([a-z])-(.*)$/.exec(route);
  if (!m) return null;
  const [, k, id] = m;
  if (k === 'k') return rows.some((r) => r.key === 'k:' + route) ? 'k:' + route : 'f:' + id.replace(/-\d+$/, '');
  return rows.find((r) => r.address === route)?.key || null;
}

// ---------- the panel: the selected element or the page, its assumptions and tasks
// The width of the panel: dragged at its inner edge, kept in the browser; Enlarge uses 60% of the window.
const PANEL_MIN = 300;
const clampPanel = (w) => Math.round(Math.min(Math.max(w, PANEL_MIN), Math.max(PANEL_MIN, innerWidth * 0.7)));
function usePanelWidth(left) {
  const [state, setState] = useState(() => readJSON('tenetmap.system.panelwidth', { width: 380, before: null }));
  const save = (next) => {
    setState(next);
    saveJSON('tenetmap.system.panelwidth', next);
  };
  const startDrag = (ev) => {
    ev.preventDefault();
    const handle = ev.currentTarget;
    const origin = ev.clientX;
    const initial = clampPanel(state.width);
    const direction = left && matchMedia('(min-width: 1101px)').matches ? 1 : -1;
    const dragWidth = (e) => clampPanel(initial + (e.clientX - origin) * direction);
    handle.setPointerCapture?.(ev.pointerId);
    document.body.classList.add('agentrail-resizing');
    const move = (e) => setState((s) => ({ ...s, width: dragWidth(e) }));
    const stop = (e) => {
      handle.removeEventListener('pointermove', move);
      handle.removeEventListener('pointerup', stop);
      handle.removeEventListener('pointercancel', stop);
      document.body.classList.remove('agentrail-resizing');
      save({ width: dragWidth(e), before: null });
    };
    handle.addEventListener('pointermove', move);
    handle.addEventListener('pointerup', stop);
    handle.addEventListener('pointercancel', stop);
  };
  const nudge = (ev) => {
    const step = left && matchMedia('(min-width: 1101px)').matches ? -40 : 40;
    if (ev.key === 'ArrowLeft') save({ width: clampPanel(state.width + step), before: null });
    else if (ev.key === 'ArrowRight') save({ width: clampPanel(state.width - step), before: null });
    else return;
    ev.preventDefault();
  };
  const enlarged = state.before != null;
  const toggleLarge = () =>
    save(enlarged ? { width: state.before, before: null } : { width: clampPanel(innerWidth * 0.6), before: state.width });
  return { width: clampPanel(state.width), enlarged, toggleLarge, startDrag, nudge, reset: () => save({ width: 380, before: null }) };
}

// The history of an element: accepted changes with who, when, in which draft and the values before and after,
// and the open drafts that would change it. Read when the panel shows the element.
export function ElementHistory({ pid, address, revision }) {
  const [state, setState] = useState({ loading: true });
  const [all, setAll] = useState(false);
  useEffect(() => {
    let alive = true;
    setState({ loading: true });
    setAll(false);
    fetch(unitsURL(pid) + '/history?' + new URLSearchParams({ address }))
      .then((res) => res.json().then((data) => (res.ok ? data : Promise.reject(Error(data.error)))))
      .then((data) => alive && setState({ data }), (e) => alive && setState({ error: e.message }));
    return () => {
      alive = false;
    };
  }, [pid, address, revision]);
  if (state.loading) return <div className="sys-place">{t('Loading…')}</div>;
  if (state.error) return <div className="sys-err">{state.error}</div>;
  const { open = [], entries = [] } = state.data;
  if (!open.length && !entries.length) return <div className="sys-place">{t('No change of this element has been recorded yet.')}</div>;
  const shown = all ? entries : entries.slice(0, 5);
  const when = (iso) => (iso ? new Date(iso).toLocaleString() : '');
  const Entry = ({ h }) => {
    const lines = h.change === 'changed' ? changeLines(h) : [];
    return (
      <li className={'sys-hist d-' + h.change}>
        <div className="sys-hist-head">
          <span className={'sys-chg d-' + h.change}>{CHANGE_NAMES[h.change]}</span>
          {h.state !== 'approved' && <span className={'sys-status s-' + h.state}>{STATUS_NAMES[h.state] || h.state}</span>}
          {h.address !== address && <span className="sys-hist-el">{h.label || h.address}</span>}
          <span className="sys-draft-meta">{when(h.time)}{h.revision ? ' · ' + t('revision {revision}', { revision: h.revision }) : ''}</span>
        </div>
        <div className="sys-draft-meta">
          {h.reviewer && h.reviewer !== h.author
            ? t('{author} proposed, {reviewer} approved', { author: h.author, reviewer: h.reviewer })
            : h.author}
          {' · '}{t('draft “{reason}”, version {version}', { reason: h.reason, version: h.version })}
        </div>
        {lines.length > 0 && (
          <dl className="sys-diff">
            {lines.map((l) => (
              <React.Fragment key={l.field}>
                <dt>{l.field}</dt>
                <dd><del>{shortValue(l.before)}</del> <ins>{shortValue(l.after)}</ins></dd>
              </React.Fragment>
            ))}
          </dl>
        )}
      </li>
    );
  };
  return (
    <ol className="sys-history">
      {open.map((h, i) => <Entry key={'o' + i} h={{ ...h, reviewer: null }} />)}
      {shown.map((h, i) => <Entry key={i} h={h} />)}
      {entries.length > shown.length && (
        <li><button type="button" className="btn small" onClick={() => setAll(true)}>{t('Show older entries ({count})', { count: entries.length - shown.length })}</button></li>
      )}
    </ol>
  );
}

// One assumption in the panel: the whole text, why, its state and level, where it stands, its tasks and history.
function AssumptionDetails({ ix, pid, revision, a, tasks, onOpenTask, onSelect, onEdit, extras }) {
  const place = a.at !== 'overview' ? describe(ix, a.at) : null;
  const pinned = (tasks || []).filter((task) =>
    (task.anchors || []).some((x) => (a.level === 'project' ? x === a.id : anchorAddress(x) === a.at)));
  const historyAt = a.level === 'project' ? a.id : a.at;
  const successor = a.supersededBy && (ix.project.assumptions || []).find((x) => x.id === a.supersededBy);
  return (
    <>
      <div className="sys-kind">
        {t('Assumption')} · {LEVEL_NAMES[a.level]} {a.status ? <RuleBadge status={a.status} /> : <StateBadge v={a.v} />}
      </div>
      <h3>{a.text}</h3>
      {a.source && <div className="sys-place">{a.source}</div>}
      {onEdit && a.level === 'project' && a.id && (
        <div className="sys-edit-open">
          <button type="button" className="btn small" onClick={() => onEdit(a.id)}><Pencil size={14} /> {t('Edit the assumption')}</button>
        </div>
      )}
      <h5>{t('Description')}</h5>
      {a.description ? (
        <Markdown className="sys-desc sys-md">{a.description}</Markdown>
      ) : (
        <div className="sys-desc">{a.step ? t('Step: {name}', { name: a.step }) : t('No description beyond the title.')}</div>
      )}
      {a.why && !(a.description || '').includes(a.why) && (
        <>
          <h5>{t('Why')}</h5>
          <Markdown className="sys-desc sys-md">{a.why}</Markdown>
        </>
      )}
      {(a.decided || successor) && (
        <div className="sys-place">
          {a.decided && t('Decided on {date}', { date: a.decided })}
          {a.decided && successor && ' · '}
          {successor && (
            <>
              {t('Replaced by:')}{' '}
              <button type="button" className="linkish" onClick={() => onSelect('as:' + successor.id)}>{successor.t}</button>
            </>
          )}
        </div>
      )}
      <h5>{t('Where it applies')}</h5>
      <div className="sys-place">
        {place ? (
          <a href={'#' + (place.open || 'overview')} onClick={(ev) => { ev.preventDefault(); onSelect(a.at, place.open || 'overview'); }}>
            {kindLabel(place)}: {place.title}
          </a>
        ) : (
          t('The whole project')
        )}
        {a.id ? <> · <code>{a.id}</code></> : null}
      </div>
      <h5>{t('Tasks')}</h5>
      {pinned.length ? (
        pinned.map((task) => (
          <button key={task.id} type="button" className="sys-task" onClick={() => onOpenTask(task)}>
            <b>{task.label}</b>
            <small>{task.id}</small>
          </button>
        ))
      ) : (
        <div className="sys-place">{t('No tasks are pinned here.')}</div>
      )}
      {extras && a.level === 'project' && a.id && extras(a.id, 'rule')}
      {revision != null && (
        <details className="sys-history-box" open>
          <summary>{a.level === 'project' ? t('History of the assumption') : t('History of the element')}</summary>
          <ElementHistory pid={pid} address={historyAt} revision={revision} />
        </details>
      )}
    </>
  );
}

// extras(id, kind) is what the app adds about an element or an assumption of the project (its knowledge and its
// anchors in the code; kind is 'element' or 'rule'): an element of the System is a node or an edge of the map with its
// address as its id.
function Panel({ ix, pid, revision, page, sel, tasks, members, onClose, onSelect, onOpenTask, onCreateTask, busy, onEditAssumption, onEditElement, onEditFields, extras, exchangeService, exchangeProtocol, left }) {
  const size = usePanelWidth(left);
  const panelClass = 'sys-panel' + (left ? ' sys-panel-left' : '');
  const e = (sel && describe(ix, sel)) || page;
  const featuresAt = useMemo(() => featureLinks(ix.units).byAddress, [ix]);
  // The product functions an element carries out: its own links and those of the places above it.
  const features = e.address
    ? [...new Map([e.address, ...unitParents(ix, e.address)].flatMap((a) => (featuresAt.get(a) || []).map((f) => [f.id, f]))).values()]
    : [];
  const [form, setForm] = useState(null);
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    setForm(null);
    setCopied(false);
  }, [e?.address]);
  // The lists step aside for the open panel, so a chosen row keeps its tags and chevron in view.
  useEffect(() => {
    document.documentElement.style.setProperty('--sys-panel-w', size.width + 'px');
    return () => document.documentElement.style.removeProperty('--sys-panel-w');
  }, [size.width]);
  const picked = sel?.startsWith('as:') ? assumptionRows(ix).find((r) => r.key === sel) : null;
  if (picked) {
    return (
      <aside className={panelClass} aria-label={t('Details')} style={{ width: size.width + 'px' }}>
        <div className="agentrail-resize" role="separator" aria-orientation="vertical" tabIndex={0}
          aria-label={t('Change the width of the panel')}
          title={t('Drag to change the width. A double click restores the default.')}
          onPointerDown={size.startDrag} onDoubleClick={size.reset} onKeyDown={size.nudge} />
        <div className="sys-panel-body">
          <div className="sys-panel-tools">
            <button type="button" className={'btn small' + (size.enlarged ? ' active' : '')} aria-pressed={size.enlarged}
              onClick={size.toggleLarge} title={size.enlarged ? t('Back to the previous width') : t('Widen the panel')}>
              <Maximize2 size={14} /> {size.enlarged ? t('Narrower') : t('Enlarge')}
            </button>
            <button type="button" className="btn small" onClick={onClose} title={t('Close (Esc or \\)')} aria-label={t('Close')}>
              <X size={15} />
            </button>
          </div>
          <AssumptionDetails ix={ix} pid={pid} revision={revision} a={picked} tasks={tasks} onOpenTask={onOpenTask} onSelect={onSelect} onEdit={onEditAssumption} extras={extras} />
        </div>
      </aside>
    );
  }
  if (!e) return null;
  const openPage = e.kind === 'thread' ? e.address : e.open;
  const isPage = !sel || sel === page?.address;
  const service = e.service && ix.service.get(e.service);
  const stepAs = e.step ? e.step.as || [] : [];
  const projectAssumptions = ix.project.assumptions || [];
  const currentAssumptions = projectAssumptions.filter((a) => !a.status || a.status === 'accepted');
  const otherAssumptions = projectAssumptions.filter((a) => a.status && a.status !== 'accepted');
  const ref = sourceReference(ix, e);
  const own = e.address && /^[uftkxws]-/.test(e.address) ? tasksAt(ix, tasks, e.address) : [];
  const below = e.address && /^[utf]-/.test(e.address) ? tasksAt(ix, tasks, e.address, true).filter((task) => !own.includes(task)) : [];
  const Assumption = ({ a, go }) => {
    const cls = 'sys-as' + (a.status ? ' r-' + a.status : stateClass(a.v) + (a.v === 'plan' ? ' plan' : ''));
    const body = (
      <>
        {a.t}
        <small>{a.status && <RuleBadge status={a.status} />} {[a.id, a.src].filter(Boolean).join(' · ')}</small>
      </>
    );
    return go ? (
      <button type="button" className={cls + ' clk'} onClick={go} title={t('Open the assumption')}>{body}</button>
    ) : (
      <div className={cls}>{body}</div>
    );
  };
  const TaskItem = ({ task }) => {
    const agent = (members || []).some((m) => m.name === task.owner && m.kind === 'agent');
    const revision = task.rules_revision || task.claimed_revision;
    return (
      <button type="button" className="sys-task" onClick={() => onOpenTask(task)}>
        <b>{task.label}</b>
        <span className="sys-task-meta">
          <span className={'sys-status s-' + task.status}>
            {{ todo: t('To do'), in_progress: t('In progress'), blocked: t('Blocked'), review: t('To review'), done: t('Done') }[task.status] || task.status}
          </span>
          {task.owner && (
            <span className={'sys-person' + (agent ? ' agent' : '')} title={task.owner}>
              {agent ? <Bot size={11} aria-hidden="true" /> : <UserRound size={11} aria-hidden="true" />}
              {task.owner}
            </span>
          )}
          {revision ? <span className="sys-rev" title={t('Assumptions')}>{'r' + revision}</span> : null}
          {task.rules_drift?.length > 0 && (
            <span className="sys-drift" title={t('The assumptions this task builds on changed after it was claimed')}>{t('To check again')}</span>
          )}
        </span>
        <small>{task.id}</small>
      </button>
    );
  };
  const submit = async (ev) => {
    ev.preventDefault();
    const f = form;
    if (![f.label, f.goal, f.scope, f.criteria].every((v) => v.trim())) {
      setForm({ ...f, error: t('A task needs a title, a goal, a scope and an acceptance criterion.') });
      return;
    }
    const description = '**' + t('Goal.') + '** ' + f.goal.trim() + '\n\n**' + t('Scope.') + '** ' + f.scope.trim();
    const ok = await onCreateTask({ label: f.label.trim(), anchors: [unitAnchor(e.address)], description, criteria: f.criteria.trim() });
    if (ok !== false) setForm(null);
  };
  return (
    <aside className={panelClass} aria-label={t('Details')} style={{ width: size.width + 'px' }}>
      <div className="agentrail-resize" role="separator" aria-orientation="vertical" tabIndex={0}
        aria-label={t('Change the width of the panel')}
        title={t('Drag to change the width. A double click restores the default.')}
        onPointerDown={size.startDrag} onDoubleClick={size.reset} onKeyDown={size.nudge} />
      <div className="sys-panel-body">
      <div className="sys-panel-tools">
        {onEditFields && e.address && unitItem(ix, e.address) && (
          <button type="button" className="btn small" onClick={() => onEditFields(e.address)} title={t('Correct the texts and the states of this element by hand')}>
            <Pencil size={14} /> {t('Edit')}
          </button>
        )}
        <button type="button" className={'btn small' + (size.enlarged ? ' active' : '')} aria-pressed={size.enlarged}
          onClick={size.toggleLarge} title={size.enlarged ? t('Back to the previous width') : t('Widen the panel')}>
          <Maximize2 size={14} /> {size.enlarged ? t('Narrower') : t('Enlarge')}
        </button>
        <button type="button" className="btn small" onClick={onClose} title={t('Close (Esc or \\)')} aria-label={t('Close')}>
          <X size={15} />
        </button>
      </div>
      <div className="sys-kind">
        {isPage && t('About the page') + ' · '}
        {e.kindText || kindLabel(e)} <ElementState e={e} />
      </div>
      <h3>{e.title}</h3>
      {e.place && (
        <div className="sys-place">
          {e.place.map(([r, label], i) => (
            <span key={i}>
              {i > 0 && ' › '}
              {r ? <a href={'#' + r}>{r === 'overview' ? t('System') : label}</a> : label}
            </span>
          ))}
        </div>
      )}
      {e.kind === 'scenario' && <ScenarioIntent scenario={ix.scenario.get(e.address.slice(2))} />}
      {(e.text || e.kind !== 'scenario') && (
        <>
          <h5>{t('Description')}</h5>
          {e.step?.flow && <StepLogic key={e.address} step={e.step} />}
          <Markdown className="sys-desc sys-md">{e.text || ''}</Markdown>
        </>
      )}
      {e.run && <div className="sys-place">{t('Runs as: {where}', { where: e.run })}</div>}
      {e.where && <div className="sys-place">{t('Where: {where}', { where: e.where })}</div>}
      {e.entry && <div className="sys-place">{t('Entry point:')} <code>{e.entry}</code></div>}
      {ref && <div className="sys-place">{t('Recorded source reference')} <code>{ref}</code></div>}
      {!ref && e.fnRef && <div className="sys-place">{t('Reference for its function')} <code>{e.fnRef}</code></div>}
      {e.note && <div className="sys-place">{e.note}</div>}
      {e.mechanism && <div className="sys-place">{t('Mechanism: {name}', { name: e.mechanism })}</div>}
      {e.ends?.length > 0 && (
        <div className="sys-place">{e.ends.map((f, index) => <React.Fragment key={index}>
          {index > 0 && ' ↔ '}<a href={'#f-' + f.id}>{ix.service.get(f.svc)?.n} · {f.n}</a>
        </React.Fragment>)}</div>
      )}
      {(e.code || e.tests) && (
        <div className="sys-place">
          {t('Code:')} <code>{[...(e.code || []), ...(e.tests || [])].join(', ')}</code>
        </div>
      )}
      {openPage && openPage !== page?.address && (
        <p>
          <a className="btn primary small" href={'#' + openPage}>{/^[upft]-/.test(openPage) ? t('Open the diagram') : t('Open the page')}</a>
        </p>
      )}
      {e.exchange && (
        <>
          <h5>{t('Sequence diagrams with this exchange')}</h5>
          <ExchangeScenarios ix={ix} exchange={e.exchange} service={exchangeService} protocol={exchangeProtocol} detailed />
        </>
      )}
      {e.address?.startsWith('u-') && ix.exchanges.some((x) => x.a === e.address.slice(2) || x.b === e.address.slice(2)) && (
        <p><a className="btn small" href={'#' + exchangeRoute(e.address.slice(2))}>{t('Service exchanges')}</a></p>
      )}
      {e.meeting && ix.meeting.get(e.meeting) && e.kind === 'step' && (
        <>
          <h5>{t('Meeting point')}</h5>
          <div className="sys-desc">
            <button type="button" className="linkish" onClick={() => onSelect('s-' + e.meeting, 'u-' + e.service)}>
              {describe(ix, 's-' + e.meeting)?.title}
            </button>
            : {ix.meeting.get(e.meeting).t}
          </div>
        </>
      )}
      {e.step && (
        <>
          <h5>{t('Part of the sequence')}</h5>
          <div className="sys-place">
            {functionMessages(e.fn, e.number).map((q, i) => (
              <div key={i}>
                {(ix.participants[q.from]?.n || q.from) + ' → ' + (ix.participants[q.to]?.n || q.to) + ': '}
                <code>{q.label}</code>
              </div>
            ))}
          </div>
        </>
      )}
      <h5>{t('Assumptions')}</h5>
      {e.step && (
        <>
          <div className="sys-kind">{t('Step ({count})', { count: stepAs.length })}</div>
          {stepAs.length ? stepAs.map((text, i) => <Assumption key={i} a={{ t: text, v: e.step.v, src: '' }} go={() => onSelect('as:' + e.address + ':' + i, 'assumptions')} />) : (
            <div className="sys-place">{t('The step has no assumptions of its own.')}</div>
          )}
          {onEditElement && (
            <div className="sys-edit-open">
              <button type="button" className="btn small" onClick={() => onEditElement(e.address, e.title)}><Pencil size={14} /> {t('Edit the assumptions of the step')}</button>
            </div>
          )}
        </>
      )}
      {service && (service.as || []).length > 0 && (
        <details open={!e.step}>
          <summary>{t('Service: {name} ({count})', { name: service.n, count: service.as.length })}</summary>
          {service.as.map((a, i) => <Assumption key={i} a={a} go={() => onSelect('as:u-' + service.id + ':' + (a.id || i), 'assumptions')} />)}
        </details>
      )}
      {service && onEditElement && !e.step && (
        <div className="sys-edit-open">
          <button type="button" className="btn small" onClick={() => onEditElement('u-' + service.id, service.n)}><Pencil size={14} /> {t('Edit the assumptions of the service')}</button>
        </div>
      )}
      {currentAssumptions.length > 0 && (
        <details open={!service && !e.exchange}>
          <summary>{t('Project ({count})', { count: currentAssumptions.length })}</summary>
          {currentAssumptions.map((a, i) => <Assumption key={a.id || i} a={a} go={a.id ? () => onSelect('as:' + a.id, 'assumptions') : null} />)}
        </details>
      )}
      {otherAssumptions.length > 0 && (
        <details>
          <summary>{t('Proposed and superseded project assumptions ({count})', { count: otherAssumptions.length })}</summary>
          {otherAssumptions.map((a, i) => <Assumption key={a.id || i} a={a} go={a.id ? () => onSelect('as:' + a.id, 'assumptions') : null} />)}
        </details>
      )}
      {e.address && /^[uftkxws]-/.test(e.address) && (
        <>
          <h5>
            {t('Tasks')}
            <button type="button" className="btn small" disabled={busy}
              onClick={() => setForm(form ? null : { label: '', goal: '', scope: '', criteria: '' })}>
              {t('Pin a task')}
            </button>
          </h5>
          {form && (
            <form className="sys-form" onSubmit={submit}>
              <label>{t('Title')}<input value={form.label} onChange={(ev) => setForm({ ...form, label: ev.target.value })} required /></label>
              <label>{t('Goal')}<textarea value={form.goal} onChange={(ev) => setForm({ ...form, goal: ev.target.value })} required /></label>
              <label>{t('Scope')}<textarea value={form.scope} onChange={(ev) => setForm({ ...form, scope: ev.target.value })} required /></label>
              <label>{t('Acceptance criterion')}<textarea value={form.criteria} onChange={(ev) => setForm({ ...form, criteria: ev.target.value })} required /></label>
              {form.error && <div className="sys-err">{form.error}</div>}
              <div className="sys-row">
                <button type="submit" className="btn primary small" disabled={busy}>{t('Save')}</button>
                <button type="button" className="btn small" onClick={() => setForm(null)}>{t('Cancel')}</button>
              </div>
            </form>
          )}
          {own.map((task) => <TaskItem key={task.id} task={task} />)}
          {!own.length && !form && <div className="sys-place">{t('No tasks are pinned here.')}</div>}
          {below.length > 0 && (
            <details>
              <summary>{t('Tasks further down ({count})', { count: below.length })}</summary>
              {below.map((task) => <TaskItem key={task.id} task={task} />)}
            </details>
          )}
        </>
      )}
      {e.check && e.verification && e.verification !== 'confirmed' && CHECKS[e.check] && (
        <>
          <h5>{t('To verify with the code')}</h5>
          <div className="sys-as zal">{CHECKS[e.check]}</div>
        </>
      )}
      {features.length > 0 && (
        <>
          <h5>{t('Product functions')}</h5>
          {features.map((f) => (
            <div key={f.id} className="sys-as">
              {f.label}
              <small>{f.path.join(' › ')}</small>
            </div>
          ))}
        </>
      )}
      {extras && e.address && /^[uftkxws]-/.test(e.address) && extras(e.address, 'element')}
      {e.address && /^[uftkxws]-/.test(e.address) && revision != null && (
        <details className="sys-history-box">
          <summary>{t('History of the element')}</summary>
          <ElementHistory pid={pid} address={e.address} revision={revision} />
        </details>
      )}
      {e.address && /^[uftkxws]-/.test(e.address) && (
        <>
          <h5>{t('Fixed address (task anchor)')}</h5>
          <div className="sys-addr">
            <code>{unitAnchor(e.address)}</code>
            <button type="button" className="btn small" onClick={() => {
              try {
                navigator.clipboard.writeText(unitAnchor(e.address)).then(() => setCopied(true), () => {});
              } catch {}
            }}>
              <Copy size={13} /> {copied ? t('Copied') : t('Copy')}
            </button>
          </div>
        </>
      )}
    </div>
    </aside>
  );
}

// ---------- the floating window with the steps of the page
function readJSON(key, fallback) {
  try {
    return { ...fallback, ...(JSON.parse(localStorage.getItem(key)) || {}) };
  } catch {
    return fallback;
  }
}
function saveJSON(key, value) {
  try {
    localStorage.setItem(key, JSON.stringify(value));
  } catch {}
}
function StepWindow({ title, steps, sel, win, setWin, onPick }) {
  const ref = useRef(null);
  if (!win.open || !steps.length) return null;
  const x = win.x == null ? Math.max(10, innerWidth - 740) : Math.min(win.x, innerWidth - 120);
  const y = Math.min(win.y, innerHeight - 60);
  return (
    <div ref={ref} className="sys-win" style={{ left: x, top: y }} role="dialog" aria-label={title}>
      <div
        className="sys-win-head"
        onPointerDown={(ev) => {
          if (ev.target.closest('button')) return;
          const el = ref.current;
          const ox = ev.clientX - el.offsetLeft, oy = ev.clientY - el.offsetTop;
          let last = { x: el.offsetLeft, y: el.offsetTop };
          const move = (e) => {
            last = { x: Math.max(0, e.clientX - ox), y: Math.max(52, e.clientY - oy) };
            el.style.left = last.x + 'px';
            el.style.top = last.y + 'px';
          };
          const up = () => {
            removeEventListener('pointermove', move);
            removeEventListener('pointerup', up);
            setWin((w) => ({ ...w, ...last }));
          };
          addEventListener('pointermove', move);
          addEventListener('pointerup', up);
        }}
      >
        <b>{title}</b>
        <button type="button" className={win.pin ? 'on' : ''} title={t('A pinned window stays when you go to other pages')}
          onClick={() => setWin((w) => ({ ...w, pin: !w.pin }))}>
          {win.pin ? <Pin size={13} /> : <PinOff size={13} />} {win.pin ? t('Pinned') : t('Pin')}
        </button>
        <button type="button" aria-label={t('Close')} onClick={() => setWin((w) => ({ ...w, open: false }))}>
          <X size={14} />
        </button>
      </div>
      <ol>
        {steps.map((s, i) => (
          <li key={i} className={s.sel && sel === s.sel ? 'cur' : ''} onClick={() => onPick(s)}>
            {s.title}
            <br />
            <small>{s.sub}</small>
          </li>
        ))}
      </ol>
    </div>
  );
}

// ---------- the link of a product function to the System, chosen on the page of product functions
const TARGET_KINDS = { service: t('Service'), function: t('Function'), step: t('Step') };

async function proposeFeatureLink(body) {
  const res = await fetch('/api/feature/link', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw Error(data.error || t('Connection error.'));
  return data;
}

function FeatureLink({ pid, f, targets, name, onDraft }) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const root = useRef(null);
  useEffect(() => {
    if (!open) return undefined;
    const key = (ev) => {
      if (ev.key === 'Escape') {
        ev.stopPropagation();
        setOpen(false);
      }
    };
    const down = (ev) => {
      if (!root.current?.contains(ev.target)) setOpen(false);
    };
    addEventListener('keydown', key, true);
    addEventListener('pointerdown', down, true);
    return () => {
      removeEventListener('keydown', key, true);
      removeEventListener('pointerdown', down, true);
    };
  }, [open]);
  const linked = (f.system || []).length > 0;
  const save = async (system) => {
    setBusy(true);
    setError('');
    try {
      const reason = system.length
        ? t('Link the product function {name} to {target}', { name: f.label, target: system.map(name).join(', ') })
        : t('Unlink the product function {name} from the System', { name: f.label });
      const draft = await proposeFeatureLink({ project_id: pid, id: f.id, system, reason });
      setOpen(false);
      setQuery('');
      onDraft(draft);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  };
  const hits = open ? findTargets(targets, query) : [];
  return (
    <span className="sys-flink" ref={root}>
      <button type="button" className={'btn small' + (open ? ' active' : '')} disabled={busy} aria-expanded={open}
        onClick={() => setOpen(!open)}>
        <Link2 size={14} />{linked ? t('Change the link') : t('Assign to…')}
      </button>
      {linked && (
        <button type="button" className="btn small" disabled={busy} onClick={() => save([])} title={t('Unlink from the System')}
          aria-label={t('Unlink from the System')}>
          <Unlink size={14} />
        </button>
      )}
      {error && <span className="sys-flink-err" role="alert">{error}</span>}
      {open && (
        <div className="sys-flink-pop">
          <label className="sys-flink-search">
            <Search size={14} />
            <input autoFocus value={query} onChange={(ev) => setQuery(ev.target.value)}
              placeholder={t('Service, function or step')} aria-label={t('Find an element of the System')} />
          </label>
          <ul role="listbox" aria-label={t('Elements of the System')}>
            {hits.map((x) => (
              <li key={x.address}>
                <button type="button" disabled={busy} className={(f.system || []).includes(x.address) ? 'cur' : ''}
                  onClick={() => save([x.address])}>
                  <span className="sys-flink-kind">{TARGET_KINDS[x.kind]}</span>
                  <span className="sys-flink-title">{x.title}{x.where && <small>{x.where}</small>}</span>
                </button>
              </li>
            ))}
            {!hits.length && <li className="sys-none">{t('No element of the System matches.')}</li>}
          </ul>
          <p className="sys-flink-note">{t('The choice makes a draft of the map, which opens for a decision.')}</p>
        </div>
      )}
    </span>
  );
}

// ---------- a draft of the map shown over the model, decided here like on the old Proposals page
const CHANGE_NAMES = { added: t('Added'), changed: t('Changed'), removed: t('Removed') };
const TYPE_NAMES = {
  service: t('Service'), process: t('Process'), thread: t('Thread'), function: t('Function'), action: t('Step'),
  diagram: t('Flow'), group: t('System'), assumption: t('Assumption'),
};
const changeKind = (c) =>
  c.kind === 'edge' ? (c.relation === 'sync' ? t('Meeting point of threads') : t('Exchange between services')) : TYPE_NAMES[c.type] || c.type;

async function decideDraft(body) {
  const res = await fetch('/api/decision', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw Error(data.error || t('Connection error.'));
  return data;
}

// The kind and name of an element as the object of a sentence ("adds the service „Worker”").
const OBJECT_NAMES = {
  service: (name) => t('the service {name}', { name }), process: (name) => t('the process {name}', { name }),
  thread: (name) => t('the thread {name}', { name }), function: (name) => t('the function {name}', { name }),
  action: (name) => t('the step {name}', { name }), diagram: (name) => t('the flow {name}', { name }),
  assumption: (name) => t('the assumption {name}', { name }), group: (name) => t('the system {name}', { name }),
};
const objectName = (e) => {
  const name = '„' + e.label + '”';
  if (e.kind === 'edge') return e.relation === 'sync' ? t('the meeting point of threads {name}', { name }) : t('the exchange {name}', { name });
  return (OBJECT_NAMES[e.type] || ((n) => n))(name);
};
// The fields of a changed element in words.
const FIELD_WORDS = {
  label: () => t('name'), description: () => t('description'), rationale: () => t('rationale'), status: () => t('state'),
  superseded_by: () => t('replacement'), decided: () => t('date of the decision'), parent: () => t('place'),
  assumptions: () => t('assumptions'), m: () => t('messages'), lanes: () => t('participants'), steps: () => t('steps'),
  ref: () => t('place in the code'), v: () => t('state'), n: () => t('name'), as: () => t('assumptions'),
  details: () => t('details of messages'),
};
const fieldWords = (e) => {
  if (e.messages?.length) {
    const rest = e.fields.filter((f) => f !== 'details').map((f) => (FIELD_WORDS[f] ? FIELD_WORDS[f]() : f));
    const details = tn('details of the message {names}', 'details of the messages {names}', e.messages.length,
      { names: e.messages.map((m) => '„' + m + '”').join(', ') });
    return [details, ...rest].join(', ');
  }
  return [...new Set((e.fields || []).map((f) => (FIELD_WORDS[f] ? FIELD_WORDS[f]() : f)))].join(', ');
};
const listOf = (items, show) => {
  const shown = items.slice(0, 3).map(show);
  if (items.length > 3) shown.push(t('{count} more', { count: items.length - 3 }));
  return shown.join(', ');
};

/** One sentence: what approving the draft does to the System. */
export function draftSentence(summary) {
  const parts = [];
  if (summary.added.length) parts.push(t('adds {list}', { list: listOf(summary.added, objectName) }));
  if (summary.changed.length) parts.push(t('changes {list}', {
    list: listOf(summary.changed, (e) => objectName(e) + (e.fields?.length ? ' (' + fieldWords(e) + ')' : '')),
  }));
  if (summary.removed.length) parts.push(t('removes {list}', { list: listOf(summary.removed, objectName) }));
  if (!parts.length) return t('Approval does not change the System.');
  return t('After approval the draft {what}.', { what: parts.join('; ') });
}

function DraftBar({ pid, ix, data, draft, setDraft, before, setBefore, onPick }) {
  const p = data.proposal;
  const [feedback, setFeedback] = useState('');
  const [asking, setAsking] = useState(false);
  const [compare, setCompare] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  useEffect(() => {
    setConfirm(false);
    setAsking(false);
    setError('');
  }, [p.id, p.version]);
  const latest = p.version === p.latest;
  const pending = latest && p.status === 'pending';
  const open = latest && (p.status === 'pending' || p.status === 'changes_requested');
  const outdated = p.base_revision !== data.revision;
  const rules = p.rule_changes?.length || 0;
  const summary = useMemo(() => draftSummary(data.changes), [data.changes]);
  const numbers = [
    summary.added.length && tn('adds {count} element', 'adds {count} elements', summary.added.length),
    summary.changed.length && tn('changes {count} element', 'changes {count} elements', summary.changed.length),
    summary.removed.length && tn('removes {count} element', 'removes {count} elements', summary.removed.length),
  ].filter(Boolean);
  const close = () => {
    setBefore(false);
    setDraft(null);
  };
  const decide = async (action) => {
    setBusy(true);
    setError('');
    try {
      await decideDraft({ id: p.id, version: p.version, action, feedback, confirm_rules: action === 'approve' && confirm });
      setFeedback('');
      setAsking(false);
      if (action === 'rebase') {
        setDraft({ ...draft, version: null });
      } else {
        close();
      }
      forgetUnits(pid);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <div className="sys-draftbar" role="region" aria-label={t('A draft of the map')}>
      <div className="sys-draftbar-row">
        <GitPullRequest size={16} aria-hidden="true" />
        <b>{t('Draft of a change of the System')}</b>
        <span className={'sys-status s-' + p.status}>{STATUS_NAMES[p.status] || p.status}</span>
        {p.versions?.length > 1 ? (
          <select aria-label={t('Version')} value={p.version}
            onChange={(ev) => setDraft({ ...draft, version: Number(ev.target.value) === p.latest ? null : Number(ev.target.value) })}>
            {p.versions.map((v) => <option key={v} value={v}>{t('Version {version}', { version: v })}</option>)}
          </select>
        ) : (
          <span className="sys-draft-meta">{t('Version {version}', { version: p.version })}</span>
        )}
        <span className="sys-draft-spacer" />
        <button type="button" className={'btn small' + (compare ? ' on' : '')} aria-expanded={compare} onClick={() => setCompare((c) => !c)}>
          <ArrowLeftRight size={14} aria-hidden="true" /> {t('Show before and after')}
        </button>
        <button type="button" className="btn small sys-draft-close" onClick={close} title={t('Close the preview of the draft')}
          aria-label={t('Close the preview of the draft')}><X size={14} /></button>
      </div>
      <p className="sys-draft-sentence">{draftSentence(summary)}</p>
      <div className="sys-draftbar-row sys-draft-meta">
        <span className="sys-draft-reason" title={p.reason}>{t('{author}: {reason}', { author: p.author, reason: p.reason })}</span>
        {numbers.length > 0 && <span className="sys-draft-numbers">{numbers.join(', ')}</span>}
      </div>
      <div className="sys-draftbar-row sys-draft-legend" aria-label={t('Colours of the diagram')}>
        {!before && summary.added.length > 0 && <span className="sys-chg d-added">{t('new')}</span>}
        {summary.changed.length > 0 && <span className="sys-chg d-changed">{t('changed')}</span>}
        {before && summary.removed.length > 0 && <span className="sys-chg d-removed"><s>{t('removed')}</s></span>}
        <span className="sys-chg d-inside">{t('contains a change')}</span>
        {!before && summary.removed.length > 0 && <span className="sys-draft-meta">{t('Removed elements show under Now.')}</span>}
        <span className="sys-draft-view" role="group" aria-label={t('The diagram shows')}>
          <button type="button" className={'btn small' + (before ? ' on' : '')} aria-pressed={before} onClick={() => setBefore(true)}
            title={t('The System as it is now; changed and removed elements are marked.')}>{t('Now')}</button>
          <button type="button" className={'btn small' + (!before ? ' on' : '')} aria-pressed={!before} onClick={() => setBefore(false)}
            title={t('The System as it will be after approval; new and changed elements are marked.')}>{t('After approval')}</button>
        </span>
      </div>
      {compare && (
        <div className="sys-draft-compare">
          <DraftChanges ix={ix} changes={data.changes || []} onPick={(address, page) => onPick?.(address, page)} />
        </div>
      )}
      {open && (
        <div className="sys-draftbar-row sys-draft-decide">
          {!pending ? null : outdated ? (
            <button type="button" className="btn small" disabled={busy} onClick={() => decide('rebase')}
              title={t('The map changed since the draft was made; compare it with the current map before deciding.')}>{t('Compare with the current map')}</button>
          ) : (
            <>
              {rules > 0 && (
                <label className="sys-draft-confirm">
                  <input type="checkbox" checked={confirm} onChange={(ev) => setConfirm(ev.target.checked)} />
                  {t('I understand that approval changes the binding assumptions ({count}). Agents will get the new version.', { count: rules })}
                </label>
              )}
              <button type="button" className="btn small primary" disabled={busy || (rules > 0 && !confirm)} onClick={() => decide('approve')}
                title={t('The changes go into the System and the draft is closed.')}>
                <Check size={14} aria-hidden="true" /> {t('Approve')}
              </button>
            </>
          )}
          {pending && !asking && (
            <button type="button" className="btn small" disabled={busy} onClick={() => setAsking(true)}
              title={t('The author gets your feedback and sends a new version; the System does not change.')}>{t('Ask for changes')}</button>
          )}
          <button type="button" className="btn small danger" disabled={busy} onClick={() => decide('reject')}
            title={t('The draft is closed without changing the System.')}>{t('Reject')}</button>
        </div>
      )}
      {open && pending && asking && (
        <div className="sys-draftbar-row sys-draft-ask">
          <textarea className="sys-draft-feedback" value={feedback} autoFocus rows={2} placeholder={t('What should the author change?')}
            aria-label={t('Feedback for the author')} onChange={(ev) => setFeedback(ev.target.value)} />
          <button type="button" className="btn small primary" disabled={busy || !feedback.trim()} onClick={() => decide('request_changes')}>
            {t('Send the feedback')}
          </button>
          <button type="button" className="btn small" disabled={busy} onClick={() => setAsking(false)}>{t('Cancel')}</button>
        </div>
      )}
      {!latest && <div className="sys-draftbar-row sys-draft-meta">{t('An older version: only the newest can be decided.')}</div>}
      {latest && !open && p.review?.at && (
        <div className="sys-draftbar-row sys-draft-meta" role="status">
          {t('Decided: {status} by {reviewer} on {time}{revision}. Read only.', {
            status: (STATUS_NAMES[p.status] || p.status).toLocaleLowerCase(), reviewer: p.review.reviewer || '—',
            time: new Date(p.review.at).toLocaleString(), revision: p.review.revision ? ' · ' + t('revision {revision}', { revision: p.review.revision }) : '',
          })}
        </div>
      )}
      {p.feedback && <div className="sys-draftbar-row sys-draft-meta">{t('Feedback: {text}', { text: p.feedback })}</div>}
      {error && <div className="sys-draftbar-row sys-err">{error}</div>}
    </div>
  );
}
const STATUS_NAMES = {
  pending: t('Waiting for a decision'), changes_requested: t('Changes requested'), approved: t('Approved'),
  rejected: t('Rejected'), superseded: t('Older version'),
};

// The details of the messages of a flow in words: each message with its receiver and its outcomes.
const detailsText = (v, ix) => Object.values(v).flat().map((m) => {
  const parts = ['„' + (m.label || m.id) + '”'];
  if (m.receiver) parts.push(t('receiver {name}', { name: (ix && describe(ix, m.receiver)?.title) || m.receiver }));
  if (m.outcomes?.length) parts.push(t('outcomes: {list}', { list: m.outcomes.map((o) => o.label || o.id).join(', ') }));
  return parts.join(' · ');
}).join('; ');
const fieldValue = (field, v, ix) => (field === 'details' && v && typeof v === 'object' ? shortValue(detailsText(v, ix)) : shortValue(v));
const shortValue = (v) => {
  if (v === undefined || v === null || v === '') return '—';
  const text = typeof v === 'string' ? v : JSON.stringify(v);
  return text.length > 160 ? text.slice(0, 159) + '…' : text;
};

// The changes of a draft to the System, by element, with before and after.
function DraftChanges({ ix, changes, onPick }) {
  if (!changes.length) return <p className="sys-lead">{t('This draft does not change the System.')}</p>;
  return (
    <table className="sys-table sys-changes">
      <thead><tr><th>{t('Element')}</th><th>{t('Kind')}</th><th>{t('Change')}</th><th>{t('Before')}</th><th>{t('After')}</th></tr></thead>
      <tbody>
        {changes.map((c) => {
          const lines = c.change === 'changed' ? changeLines(c) : [];
          // An assumption of the project opens in its own panel on the Assumptions page.
          const rule = c.type === 'assumption' && c.change !== 'removed';
          const d = c.change !== 'removed' && !rule ? describe(ix, c.address) : null;
          const pick = rule ? () => onPick('as:' + c.address, 'assumptions') : d ? () => onPick(c.address, d.open) : null;
          return (
            <tr key={c.kind + c.address} className={'d-row d-' + c.change + (pick ? ' clk' : '')} onClick={() => pick && pick()}>
              <td>{c.change === 'removed' ? <s>{c.label || c.address}</s> : c.label || c.address}<small className="sys-where">{c.address}</small></td>
              <td>{changeKind(c)}</td>
              <td><span className={'sys-chg d-' + c.change}>{CHANGE_NAMES[c.change]}</span></td>
              <td colSpan={lines.length ? 2 : 1}>
                {lines.length ? (
                  <dl className="sys-diff">
                    {lines.map((l) => (
                      <React.Fragment key={l.field}>
                        <dt>{FIELD_WORDS[l.field] ? FIELD_WORDS[l.field]() : l.field}</dt>
                        <dd><del>{fieldValue(l.field, l.before, ix)}</del> <ins>{fieldValue(l.field, l.after, ix)}</ins></dd>
                      </React.Fragment>
                    ))}
                  </dl>
                ) : c.change === 'removed' ? shortValue(c.before?.description || c.before?.label) : '—'}
              </td>
              {!lines.length && <td>{c.change === 'added' ? shortValue(c.after?.description || c.after?.label) : '—'}</td>}
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

// ---------- the page
export default function SystemPage({ pid, project, tasks, questions, members, me, busy, onOpenTask, onCreateTask, onNavigate, elementExtras = null }) {
  // The open editor: of an assumption or a product function (T-28), {kind, node} or {kind, f}; of the assumptions or
  // the fields of an element of the System, {kind, address}; null when closed.
  const [edit, setEdit] = useState(null);
  const drafted = useUnits(pid);
  // With a draft open, the diagrams show the System after approval, or as it is now when the user asks for before.
  const now = useUnits(pid, true);
  const [draft, setDraft] = useSystemDraft();
  const [beforeView, setBefore] = useState(false);
  const before = Boolean(beforeView && drafted.data?.proposal && now.data);
  const { error, loading } = drafted;
  const ix = before ? now.ix : drafted.ix;
  const data = before ? { ...now.data, proposal: drafted.data.proposal, changes: drafted.data.changes } : drafted.data;
  useEffect(() => setBefore(false), [draft?.id]);
  const openDrafts = useDrafts(pid);
  // A word over each marked element of a diagram, so the colour is not the only sign: new, changed, removed.
  useLayoutEffect(() => {
    const root = main.current;
    if (!root) return;
    root.querySelectorAll('svg .sys-dtag').forEach((n) => n.remove());
    if (!data?.proposal) return;
    const words = { added: t('new'), changed: t('changed'), removed: t('removed') };
    for (const [change, word] of Object.entries(words)) {
      root.querySelectorAll('svg .d-' + change).forEach((g) => {
        if (!(g instanceof SVGGraphicsElement) || g.tagName.toLowerCase() !== 'g') return;
        // The word sits over the shape of the element (its box, the box of a group of messages, its lane), not over
        // everything the element draws.
        const shape = g.querySelector(':scope > .box, :scope > .grpbox, :scope > rect.lane');
        let box;
        try {
          box = (shape || g).getBBox();
        } catch {
          return;
        }
        if (!box.width) return;
        const line = g.querySelector(':scope > .arr');
        const tag = document.createElementNS('http://www.w3.org/2000/svg', 'text');
        tag.setAttribute('class', 'sys-dtag d-' + change);
        tag.setAttribute('x', String(line ? box.x + box.width / 2 : box.x + box.width - 6));
        tag.setAttribute('y', String(line ? box.y + box.height / 2 - 6 : box.y - 4));
        tag.setAttribute('text-anchor', line ? 'middle' : 'end');
        tag.textContent = word;
        g.appendChild(tag);
      });
    }
  });
  const marks = useMemo(() => (!data?.proposal ? null : before ? draftMarksBefore(ix, data.changes) : draftMarks(ix, data.changes)), [ix, data, before]);
  const { work, lenses } = useSystemWork({ ix, tasks, questions, members, me });
  const [lens, setLens] = useSystemLens();
  const route = useSystemRoute();
  const [hashQuery, setHashQuery] = useHashQuery();
  const filters = useMemo(() => readFilters(hashQuery), [hashQuery]);
  const traceParams = new URLSearchParams(hashQuery);
  const onScenario = route.startsWith('w-');
  const tracedFlow = traceParams.get('flow');
  const scopedRuns = useMemo(() => runsAt(ix, route), [ix, route]);
  const scopedRun = !tracedFlow && (scopedRuns.find(({ scenario }) => scenario.id === traceParams.get('scenario')) || scopedRuns[0]);
  const scenarioView = traceParams.get('view');
  const inRun = onScenario || Boolean(scopedRun && scenarioView !== 'structure');
  const scenarioRoute = onScenario ? route : scopedRun ? 'w-' + scopedRun.scenario.id : tracedFlow;
  const scenario = scenarioRoute?.startsWith('w-') ? ix.scenario.get(scenarioRoute.slice(2)) : null;
  const previousOrigin = traceParams.get('runFrom');
  const runOrigin = scopedRun ? route : tracedFlow && /^[upt]-[\w.-]+$/.test(previousOrigin || '') && describe(ix, previousOrigin) ? previousOrigin : null;
  const runAddress = runOrigin || scenarioRoute;
  const messages = useMemo(() => scenarioMessages(ix, scenario), [ix, scenario]);
  const activeMessage = messages.find((m) => {
    const [key, value] = scenarioMessageRef(m);
    return traceParams.get(key) === value;
  });
  const selectedOutcome = activeMessage?.detail?.outcomes.find((o) => o.id === traceParams.get('outcome'));
  const outcome = selectedOutcome?.id;
  const cameras = useMemo(() => new Map(), [pid, draft?.id, draft?.version]);
  const exchangeContext = ix.exchange.get(traceParams.get('exchange'));
  const exchangeService = ix.service.has(traceParams.get('service')) ? traceParams.get('service') : '';
  const exchangeProtocol = traceParams.get('protocol') || '';
  const composed = useMemo(() => scopedRun?.execution || scenarioExecution(ix, scenario), [ix, scenario, scopedRun]);
  const composedRows = useMemo(() => scenarioExecutionSequence(ix, composed, messages), [ix, composed, messages]);
  const messageRow = composedRows?.find((row) => row.message === activeMessage && row.kind === 'message');
  const showExecution = Boolean(inRun && composed && (scopedRun
    ? scenarioView !== 'sequence' || !composedRows
    : scenarioView === 'execution' || (scenarioView !== 'sequence' && !activeMessage && !exchangeContext)));
  const showComposedSequence = Boolean(inRun && composedRows && !showExecution);
  const showComposed = showExecution || showComposedSequence;
  const composedView = showComposedSequence ? 'sequence' : 'execution';
  const executionStep = traceParams.get('runStep') || messageRow?.step?.id || (showComposedSequence ? activeMessage?.group : null);
  const executionScrolls = useMemo(() => new Map(), [pid, draft?.id, draft?.version]);
  function traceQuery(message, result, destination = runAddress) {
    const q = new URLSearchParams();
    if (exchangeContext) {
      q.set('exchange', exchangeContext.id);
      if (exchangeService) q.set('service', exchangeService);
      if (exchangeProtocol) q.set('protocol', exchangeProtocol);
    }
    if (message) q.set(...scenarioMessageRef(message));
    if (message && destination !== runAddress) {
      q.set('flow', scenarioRoute);
      if (runOrigin) q.set('runFrom', runOrigin);
    }
    if (runOrigin && destination === runOrigin && scenario) q.set('scenario', scenario.id);
    if (result) q.set('outcome', result);
    if (scenarioView) q.set('view', scenarioView);
    if (scenarioView && composed && executionStep) q.set('runStep', executionStep);
    return q.toString();
  }
  const goFromMessage = (address) => {
    if (!activeMessage) return go(address);
    const q = new URLSearchParams(traceQuery(activeMessage, outcome, address));
    // On a phone, let the reader see the receiver's steps before opening its possible outcomes.
    if (address === activeMessage.receiver && matchMedia('(max-width: 760px)').matches) q.set('closed', '1');
    go(address + '?' + q);
  };
  // The chosen row stays in the list's address, so a link opens it again.
  const listed = route === 'assumptions' || route === 'verification' || route === 'relations';
  const selParam = new URLSearchParams(hashQuery).get('sel');
  const withSel = (query, address) => {
    const q = new URLSearchParams(query);
    if (address) q.set('sel', address);
    else q.delete('sel');
    return q.toString();
  };
  const setFilters = (next) => setHashQuery(withSel(writeFilters(next), listed ? selParam : null));
  // The panel slides over the page. A selection on a wide architecture canvas can put it on the clearer side.
  const routeSelection = listed ? selParam : null;
  const [sel, setSelected] = useState(routeSelection);
  const [panel, setPanel] = useState(() => Boolean(sessionStorage.getItem('tenetmap.system.preselect') || routeSelection));
  const [leftPanel, setLeftPanel] = useState(false);
  const main = useRef(null);
  const setSel = (address) => {
    if (route === 'overview') {
      const target = address && matchMedia('(min-width: 1101px)').matches
        && main.current?.querySelector(`.sys-canvas [data-a="${CSS.escape(address)}"]`);
      const width = clampPanel(readJSON('tenetmap.system.panelwidth', { width: 380 }).width);
      setLeftPanel(Boolean(target && panelOnLeft(main.current.getBoundingClientRect(), target.getBoundingClientRect(), width)));
    }
    setSelected(address);
    setPanel(Boolean(address));
    if (listed && (address || null) !== (selParam || null)) setHashQuery(withSel(hashQuery, address));
  };
  // A row of a list opens its details; the same row again closes them.
  const toggleSel = (address) => setSel(sel === address && panel ? null : address);
  const [win, setWinState] = useState(() => readJSON('tenetmap.system.steps', { open: false, pin: false, x: null, y: 140 }));
  const [width, setWidth] = useState(1100);
  const setWin = (fn) => setWinState((w) => {
    const next = typeof fn === 'function' ? fn(w) : fn;
    saveJSON('tenetmap.system.steps', next);
    return next;
  });
  const togglePanel = () => setPanel((open) => !open);
  const previous = useRef(route);
  useEffect(() => {
    if (previous.current === route) return;
    previous.current = route;
    const pre = sessionStorage.getItem('tenetmap.system.preselect');
    sessionStorage.removeItem('tenetmap.system.preselect');
    const next = pre || routeSelection;
    setSelected(next);
    setPanel(Boolean(next));
    if (pre && listed) setHashQuery(withSel(hashQuery, pre));
    if (!win.pin && win.open) setWin((w) => ({ ...w, open: false }));
  }, [route]);
  const linkedExchange = route === 'relations' && ix.exchange.has(selParam) ? selParam : null;
  useEffect(() => {
    if (route !== 'relations') return;
    setSelected(linkedExchange);
    setPanel(Boolean(linkedExchange));
  }, [route, linkedExchange]);
  useEffect(() => {
    const el = main.current;
    if (!el) return;
    const observer = new ResizeObserver(() => setWidth(el.clientWidth));
    observer.observe(el);
    return () => observer.disconnect();
  }, [data]);
  useEffect(() => {
    const key = (ev) => {
      // A key the app's shell has handled (it prevents its default), such as Ctrl+\ for the side menu or the Escape
      // that closes the task window, is not the panel's.
      if (ev.defaultPrevented) return;
      if (ev.target.closest('input,textarea,select,[contenteditable="true"]')) return;
      if (ev.key === '\\') togglePanel();
      else if (ev.key === 'Escape' && !document.querySelector('.modal, [role="dialog"], dialog[open], .sidebar.mobile-open')) setPanel(false);
    };
    addEventListener('keydown', key);
    return () => removeEventListener('keydown', key);
  }, []);

  if (loading) return <section className="sys-empty"><p>{t('Loading…')}</p></section>;
  if (error)
    return (
      <section className="sys-empty">
        <p className="sys-err">{error}</p>
        {draft && <button type="button" className="btn small" onClick={() => setDraft(null)}>{t('Close the preview')}</button>}
      </section>
    );
  const lit = lens && lenses[lens] ? lenses[lens].ids : null;
  const ctx = { sel, select: setSel, open: go, tasks, width, work, lit, marks };
  const canEdit = Boolean(project?.id === pid && project.nodes && !data.proposal && data.source === 'map');
  const initialize = data.source === 'table' && data.revision === 0 && !Object.keys(data.units || {}).length;
  const canAddScenario = canEdit || (initialize && project?.id === pid && !data.proposal);
  const addScenario = canAddScenario ? () => setEdit({ kind: 'newScenario' }) : null;
  const editDraft = (d, address) => {
    setEdit(null);
    forgetUnits(pid);
    setDraft({ pid, id: d.id, version: null });
    if (address) go(address);
  };
  const scenarioForm = edit?.kind === 'newScenario' && (
    <ElementFieldsEditor key={pid} pid={pid} ix={ix} revision={initialize ? project.revision : data.revision}
      newScenario initialize={initialize} onDraft={editDraft} onClose={() => setEdit(null)}
      onReload={() => { setEdit(null); forgetUnits(pid); }} />
  );
  // A scenario can describe behavior before the project has any services.
  if (!ix.services.length && !onScenario && !['proposals', 'history', 'assumptions', 'relations', 'scenarios', 'features'].includes(route))
    return (
      <>
        <SystemStart pid={pid} name={ix.units.project?.name || project?.name} assumptions={ix.project.assumptions || []} tasks={tasks || []}
          openDrafts={openDrafts} onNavigate={onNavigate} scenarios={ix.scenarios} onAddScenario={addScenario}
          onAddAssumption={canEdit ? () => setEdit({ kind: 'assumption', node: null }) : null}
          draftBar={data.proposal ? <DraftBar pid={pid} ix={ix} data={data} draft={draft} setDraft={setDraft} before={before} setBefore={setBefore} /> : null} />
        {scenarioForm}
        {edit?.kind === 'assumption' && (
          <AssumptionEditor project={project} node={edit.node} onDraft={editDraft} onClose={() => setEdit(null)} />
        )}
      </>
    );
  const selectAt = (address, pageRoute) => {
    if (pageRoute && pageRoute !== route) {
      sessionStorage.setItem('tenetmap.system.preselect', address);
      go(pageRoute);
    } else setSel(address);
  };
  function pickMessage(message) {
    setSel(null);
    setHashQuery(traceQuery(message, activeMessage === message ? outcome : null));
  }
  function pickExecutionStep(address) {
    if (executionStep === address) return;
    if (sel) setSel(null);
    const q = new URLSearchParams(traceQuery());
    q.set('view', composedView);
    q.set('runStep', address);
    setHashQuery(q.toString());
  }
  function executionMessageQuery(message, result, address, destination = runAddress) {
    const q = new URLSearchParams(traceQuery(message, result, destination));
    q.set('view', composedView);
    if (address) q.set('runStep', address);
    return q;
  }
  function pickComposedMessage(message, address) {
    if (sel) setSel(null);
    const q = executionMessageQuery(message, message === activeMessage ? outcome : null, address || message.group);
    setHashQuery(q.toString());
  }
  function renderExecutionStep(address, reveal, rememberScroll) {
    const message = ((messageRow?.step?.id === address || activeMessage?.group === address) && activeMessage)
      || messages.find((item) => item.group === address && (item.receiver || item.detail?.outcomes.length));
    if (!message) return null;
    const picked = message === activeMessage ? outcome : null;
    return <ScenarioMessage embedded message={message} detail={message.detail} ix={ix} scenario={scenario} outcome={picked}
      onOutcome={(id) => setHashQuery(executionMessageQuery(message, id, address).toString())}
      onOpen={(destination) => {
        if (composed.steps.some((step) => step.id === destination)) {
          reveal(destination);
          return;
        }
        rememberScroll();
        const q = executionMessageQuery(message, picked, address, destination);
        q.set('closed', '1');
        go(destination + '?' + q.toString());
      }} />;
  }
  function changeScenarioView(view) {
    const q = new URLSearchParams(hashQuery);
    q.set('view', view);
    if (executionStep) q.set('runStep', executionStep);
    setSel(null);
    setHashQuery(q.toString());
  }

  function renderComposedRun() {
    return <ExecutionFlow key={route + ':' + scenarioRoute} ix={ix} service={ix.service.get(composed.svc)} initialFunction={composed} ctx={ctx}
      scenario={{ key: route + ':' + scenarioRoute + ':' + composedView, step: executionStep, scrolls: executionScrolls,
        onPick: pickExecutionStep, onOpen: go, renderStep: renderExecutionStep,
        outcome: selectedOutcome ? { from: messageRow?.step?.id || activeMessage.group, next: selectedOutcome.next || null } : null,
        sequence: showComposedSequence ? { rows: composedRows, lanes: scenario.lanes || lanesOf([], messages),
          activeMessage, onMessage: pickComposedMessage } : null }} />;
  }
  function selectRun(id) {
    const q = new URLSearchParams(hashQuery);
    for (const key of ['message', 'occurrence', 'outcome', 'runStep', 'closed']) q.delete(key);
    q.set('scenario', id);
    setSel(null);
    setHashQuery(q.toString());
  }

  const receiverOpen = activeMessage && route === activeMessage.receiver;
  const receiverOutcomes = receiverOpen && activeMessage.detail?.outcomes.length > 0;
  const showMessage = activeMessage && !panel && ((onScenario && !showComposed) || receiverOutcomes) && !traceParams.has('closed');
  const closeMessage = () => {
    traceParams.set('closed', '1');
    setHashQuery(traceParams.toString());
  };
  const c = counts(ix);
  let pg = null;
  const listPage = (address, title, text, kind = t('List')) => ({ address, title, text, kindText: kind });
  if (route === 'overview') {
    pg = {
      title: t('Services and exchanges'),
      lead: t('Services are programs that run on their own; arrows say what flows between them. Click a block, a thread or an arrow; a double click opens the page of a service. Zoom out to keep only titles and numbers.'),
      full: true,
      body: <Overview ix={ix} ctx={ctx} />,
      steps: ix.scenarios.map((s) => ({ title: s.n, sub: (s.lanes || []).map((l) => ix.participants[l]?.n || l).join(' → '), go: 'w-' + s.id })),
      stepsTitle: t('Flows'),
      page: listPage('overview', t('System'),
        t('{services} services, {external} external systems, {exchanges} exchanges; {scenarios} exchanges have their own sequence diagrams.', c), t('Page')),
    };
  } else if (/^[upt]-/.test(route)) {
    const level = diagramLevel(ix, route);
    const at = ix.process.get(level);
    const s = at?.s || ix.service.get(level?.slice(2));
    if (s) {
      const threads = at ? at.p.threads || [] : threadsOf(s);
      pg = {
        title: at?.p.n || s.n,
        lead: [s.tech, s.run, t('Choose an entry point to follow its steps.')].filter(Boolean).join(' · '),
        crumbs: [['overview', t('System')]],
        full: true,
        body: <ServiceDiagram ix={ix} s={s} process={at?.p} ctx={ctx} />,
        steps: threads.flatMap((th) => (th.f || []).map((f) => ({ title: ix.fn.get(f)?.n || f, sub: [th.n, ix.fn.get(f)?.entry].filter(Boolean).join(' · '), go: 'f-' + f }))),
        stepsTitle: t('Entry points'),
        page: describe(ix, route),
      };
    }
  } else if (route.startsWith('f-')) {
    const f = ix.fn.get(route.slice(2));
    if (f) {
      const messages = functionMessages(f);
      const th = threadOf(ix, f.svc, f.th);
      pg = {
        title: f.n,
        lead: f.goal,
        entry: f.entry,
        crumbs: [['overview', t('System')], ['u-' + f.svc, ix.service.get(f.svc)?.n || f.svc], [null, th?.n || f.th]],
        body: (
          <>
            <div className="sys-sec"><h2>{t('Activity')}</h2><span>{t('steps in the lanes of their participants; a click marks the step and its part of the sequence, a double click opens the step')}</span></div>
            <Activity ix={ix} f={f} ctx={ctx} />
            <div className="sys-sec"><h2>{t('Sequence, step by step')}</h2><span>{t('the same steps as the activity; each step is one part')}</span></div>
            <Sequence ix={ix} lanes={lanesOf(f.lanes, messages)} messages={messages} ctx={ctx} link resetKey={'s-' + f.id} />
          </>
        ),
        steps: f.steps.map((s, i) => ({ title: s.n, sub: ix.participants[s.lane]?.n || s.lane, sel: stepAddress(f, i) })),
        stepsTitle: t('What happens step by step'),
        page: describe(ix, route),
      };
    }
  } else if (route.startsWith('k-')) {
    const d = describe(ix, route);
    if (d) {
      const f = d.fn, n = d.number;
      const messages = functionMessages(f, n);
      pg = {
        title: t('Step {number}. {name}', { number: n, name: d.title }),
        lead: t('The description of the step is in the panel. Here are its part of the sequence and its place in the function.'),
        crumbs: [['overview', t('System')], ['u-' + f.svc, ix.service.get(f.svc)?.n || f.svc], ['f-' + f.id, f.n]],
        body: (
          <>
            <div className="sys-stepnav">
              {n > 1 && <a className="btn small" href={'#' + stepAddress(f, n - 2)}>← {t('Step {number}', { number: n - 1 })}</a>}
              {n < f.steps.length && <a className="btn small" href={'#' + stepAddress(f, n)}>{t('Step {number}', { number: n + 1 })} →</a>}
              <a className="btn small" href={'#f-' + f.id}>{t('The whole function')}</a>
            </div>
            <div className="sys-sec"><h2>{t('Sequence of the step')}</h2><span>{t('{count} calls', { count: messages.length })}{d.decision ? ' · ' + t('decision: {name}', { name: d.decision }) : ''}</span></div>
            <Sequence ix={ix} lanes={lanesOf([], messages)} messages={messages} ctx={ctx} resetKey={route} />
            <div className="sys-sec"><h2>{t('Place in the function')}</h2><span>{f.n}</span></div>
            <Activity ix={ix} f={f} focus={n} ctx={ctx} />
          </>
        ),
        steps: messages.map((q) => ({ title: q.label, sub: (ix.participants[q.from]?.n || q.from) + ' → ' + (ix.participants[q.to]?.n || q.to) })),
        stepsTitle: t('Step {number}: the calls in order', { number: n }),
        page: d,
      };
    }
  } else if (route.startsWith('w-')) {
    const s = scenario;
    if (s) {
      pg = {
        title: s.n,
        lead: !showComposed && messages.length ? [s.d, t('One lane for each service. The group at the left names the function and step that handle a call; a click shows the step in the panel.')].filter(Boolean).join(' ') : s.d,
        crumbs: [['overview', t('System')], ['scenarios', t('Scenarios')]],
        full: showComposed || messages.length > 0,
        body: showComposed ? renderComposedRun() : !messages.length ? (
          <section aria-label={t('Scenario details')}>
            <ElementState e={describe(ix, route)} />
            <ScenarioIntent scenario={s} />
            <p className="sys-place">{t('This scenario has no modeled steps yet.')}</p>
            {canEdit && <button type="button" className="btn small" onClick={() => setEdit({ kind: 'fields', address: route })}>
              <Pencil size={14} /> {t('Edit')}
            </button>}
          </section>
        ) : <Sequence ix={ix} lanes={s.lanes || lanesOf([], messages)} messages={messages} ctx={{ ...ctx, select: (address) => {
          if (activeMessage) setHashQuery(traceQuery());
          setSel(address);
        } }} link lw={190} resetKey={route} cameraStore={cameras} activeMessage={activeMessage} onMessage={pickMessage} selectedOutcome={selectedOutcome} />,
        steps: (selectedOutcome ? messages.slice(0, messages.indexOf(activeMessage) + 1) : messages).map((q) => ({ title: q.label, sub: (ix.participants[q.from]?.n || q.from) + ' → ' + (ix.participants[q.to]?.n || q.to), sel: q.group, message: q })),
        stepsTitle: t('The exchange in order'),
        page: describe(ix, route),
      };
    }
  } else if (route === 'services') {
    const row = (s) => {
      const threads = threadsOf(s);
      const n = threads.reduce((k, th) => k + (th.f || []).length, 0);
      const rel = ix.exchanges.filter((x) => x.a === s.id || x.b === s.id).length;
      const count = tasksAt(ix, tasks, 'u-' + s.id, true).length;
      return (
        <tr key={s.id} className={'clk' + (sel === 'u-' + s.id ? ' selr' : '')} onClick={() => setSel('u-' + s.id)}>
          <td><i className="sys-dot" style={{ background: colorOf(s.id) }} /><b>{s.n}</b>{isProgram(s) && <> · <a href={'#u-' + s.id} onClick={(ev) => ev.stopPropagation()}>{t('open')}</a></>}</td>
          <td>{s.tech}</td>
          <td className="num">{threads.length || ''}</td>
          <td className="num">{n || ''}</td>
          <td className="num">{rel}</td>
          <td className="num">{(s.as || []).length || ''}</td>
          <td className="num">{count || ''}</td>
          <td><ElementState e={describe(ix, 'u-' + s.id)} /></td>
        </tr>
      );
    };
    const group = (label, list) => [
      <tr key={label} className="grp"><td colSpan="8">{label}</td></tr>,
      ...list.map(row),
    ];
    pg = {
      title: t('Services'),
      lead: t('Programs that run on their own and what they talk to. Click a row to see it in the panel.'),
      body: (
        <table className="sys-table">
          <thead><tr><th>{t('Service')}</th><th>{t('Technology')}</th><th className="num">{t('Threads')}</th><th className="num">{t('Functions')}</th><th className="num">{t('Relations')}</th><th className="num">{t('Assumptions')}</th><th className="num">{t('Tasks')}</th><th>{t('State')}</th></tr></thead>
          <tbody>
            {group(t('Services'), ix.services.filter(isProgram))}
            {group(t('Data and shared parts'), ix.services.filter((s) => s.k === 'dane' || s.k === 'lib'))}
            {group(t('Outside the system'), ix.services.filter((s) => s.k === 'zewn'))}
          </tbody>
        </table>
      ),
      steps: ix.services.filter(isProgram).map((s) => ({ title: s.n, sub: s.tech, go: 'u-' + s.id })),
      stepsTitle: t('Services'),
      page: listPage('services', t('Services'), t('All services, data stores, shared parts and external systems.')),
    };
  } else if (route === 'scenarios') {
    pg = {
      title: t('Scenarios'),
      body: (
        <div className="sys-scenario-catalog">
          {ix.scenarios.length ? <ScenarioList scenarios={ix.scenarios} /> : <p>{t('No scenario yet.')}</p>}
        </div>
      ),
      steps: [],
      page: listPage('scenarios', t('Scenarios'), ''),
    };
  } else if (route === 'relations') {
    const protocols = [...new Set(ix.exchanges.map((x) => x.pr).filter(Boolean))].sort();
    const rows = ix.exchanges.filter((x) => (!exchangeService || x.a === exchangeService || x.b === exchangeService)
      && (!exchangeProtocol || x.pr === exchangeProtocol));
    const setExchangeFilters = (service, protocol) => {
      setSelected(null);
      setPanel(false);
      setHashQuery(exchangeRoute(service, protocol).split('?')[1] || '');
    };
    pg = {
      title: t('Service exchanges'),
      lead: t('Every arrow of the architecture as a row: who talks to whom, with which protocol and what it sends.'),
      crumbs: [['overview', t('System')]],
      body: (
        <>
          <div className="sys-exchange-filters">
            <label>{t('Service')}
              <select value={exchangeService} onChange={(ev) => setExchangeFilters(ev.target.value, exchangeProtocol)}>
                <option value="">{t('All services')}</option>
                {ix.services.map((s) => <option key={s.id} value={s.id}>{s.n || s.id}</option>)}
              </select>
            </label>
            <label>{t('Protocol')}
              <select value={exchangeProtocol} onChange={(ev) => setExchangeFilters(exchangeService, ev.target.value)}>
                <option value="">{t('All protocols')}</option>
                {protocols.map((p) => <option key={p}>{p}</option>)}
              </select>
            </label>
          </div>
          {rows.length ? (
            <div className="sys-exchanges-table">
              <table className="sys-table">
                <thead><tr><th>{t('From')}</th><th /><th>{t('To')}</th><th>{t('Protocol')}</th><th>{t('What it sends')}</th><th>{t('Scenarios')}</th><th className="num">{t('Tasks')}</th></tr></thead>
                <tbody>
                  {rows.map((x) => (
                    <tr key={x.id} className={'clk' + (sel === x.id ? ' selr' : '')}
                      onClick={(ev) => { if (!ev.target.closest('button,a')) toggleSel(x.id); }}>
                      <td><i className="sys-dot" style={{ background: colorOf(x.a) }} />{ix.service.get(x.a)?.n || x.a}</td>
                      <td>{x.both ? '⇄' : '→'}</td>
                      <td><i className="sys-dot" style={{ background: colorOf(x.b) }} />{ix.service.get(x.b)?.n || x.b}</td>
                      <td><button className="sys-exchange-details" type="button" aria-expanded={sel === x.id && panel}
                        onClick={() => toggleSel(x.id)}><code>{x.pr || t('Details')}</code></button></td>
                      <td>{x.w}</td>
                      <td><ExchangeScenarios ix={ix} exchange={x} service={exchangeService} protocol={exchangeProtocol} /></td>
                      <td className="num">{tasksAt(ix, tasks, x.id).length || ''}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          ) : <p className="sys-lead">{t('No exchanges match the filters.')}</p>}
        </>
      ),
      steps: [],
      page: listPage('relations', t('Service exchanges'), t('{exchanges} relations between services and {scenarios} flows, each an exchange step by step.', c)),
    };
  } else if (route === 'assumptions') {
    const all = assumptionRows(ix);
    const rows = filterAssumptions(ix, all, filters);
    const groups = groupAssumptions(ix, rows);
    const addTag = (tag) => setFilters({ ...filters, tags: new Set([...filters.tags, tag]) });
    pg = {
      title: t('Assumptions on three levels'),
      lead: t('Project, service and step. Choose a place in the tree to see its assumptions with those of everything inside it; a tag narrows the list.'),
      tools: (
        <ListFilters ix={ix} f={filters} set={setFilters} shown={rows.length} total={all.length}
          extra={<>
            <button type="button" className="btn small" disabled={!rows.length} title={t('Download the listed assumptions as one Markdown file')}
              onClick={() => {
                const text = assumptionsMarkdown(ix, groups, {
                  title: t('Assumptions of {name}', { name: ix.units.project?.name || pid }),
                  filter: rows.length < all.length ? t('{shown} of {total} assumptions, as filtered on the page.', { shown: rows.length, total: all.length }) : '',
                  labels: {
                    project: t('Project'), levels: LEVEL_NAMES, status: RULE_LABELS, decided: t('decided'),
                    replaced: t('Replaced by:'), why: t('Why') + ':', step: t('Step:'),
                  },
                });
                const url = URL.createObjectURL(new Blob([text], { type: 'text/markdown;charset=utf-8' }));
                const link = Object.assign(document.createElement('a'), { href: url, download: 'assumptions-' + pid + '.md' });
                link.click();
                setTimeout(() => URL.revokeObjectURL(url), 1000);
              }}>
              <Download size={14} /> {t('Export .md')}
            </button>
            {canEdit && (
              <button type="button" className="btn small primary" onClick={() => setEdit({ kind: 'assumption', node: null })}>
                <Plus size={14} /> {t('New assumption')}
              </button>
            )}
          </>} />
      ),
      body: (
        <div className="sys-aslist" role="list">
          {groups.map((g) => (
            <section key={g.key} className={'sys-asgroup' + (g.depth ? ' sub' : '')} role="group" aria-label={g.title || t('Project')}>
              <div className="sys-asgroup-head">
                {g.key === 'project' ? t('Project') : <a href={'#' + g.address}>{g.title}</a>}
                <span className="sys-grpcount">{g.count}</span>
              </div>
              {g.rows.map((r) => {
                const open = sel === r.key && panel;
                return (
                  <div key={r.key} role="listitem" className={'sys-asrow' + (open ? ' on' : '') + (r.level === 'project' && marks?.get(r.id) ? ' d-' + marks.get(r.id) : '')}>
                    <button type="button" className="sys-asrow-main" aria-expanded={open} onClick={() => toggleSel(r.key)}>
                      <span className="sys-asrow-title">{r.text}</span>
                      {(r.description || r.step) && <span className="sys-asrow-desc">{r.description ? leadText(r.description) : t('Step: {name}', { name: r.step })}</span>}
                      <small className="sys-where">
                        {LEVEL_NAMES[r.level]}{r.level !== 'project' && r.where ? ' · ' + r.where : ''}{r.id ? ' · ' + r.id : ''}
                      </small>
                    </button>
                    <span className="sys-asrow-side">
                      <span className="sys-tags">
                        {assumptionTags(ix, r).filter((tag) => tag.kind !== 'state' && tag.kind !== 'level').map((tag) => (
                          <button key={tag.key} type="button" className={'sys-chip' + (filters.tags.has(tag.key) ? ' on' : '')}
                            onClick={() => addTag(tag.key)} title={t('Show only this tag')}>{tag.label}</button>
                        ))}
                      </span>
                      <button type="button" className="sys-tagbtn" onClick={() => addTag(r.status ? 'st:' + r.status : 'v:' + r.v)}
                        title={t('Show only this state')}>{r.status ? <RuleBadge status={r.status} /> : <StateBadge v={r.v} />}</button>
                      <button type="button" className="sys-asrow-chev" aria-label={open ? t('Close') : t('Details')} onClick={() => toggleSel(r.key)}>
                        <ChevronRight size={16} />
                      </button>
                    </span>
                  </div>
                );
              })}
            </section>
          ))}
          {!rows.length && <div className="sys-none">{t('No assumption matches the filters.')}</div>}
        </div>
      ),
      steps: [],
      page: listPage('assumptions', t('Assumptions'), t('The assumptions of the model on three levels. Binding assumptions of the project stay on the map.'), t('Page')),
    };
  } else if (route === 'features') {
    const links = featureLinks(data.units);
    const name = (address) => describe(ix, address)?.title || address;
    const targets = systemTargets(ix);
    const onDraft = (d) => {
      forgetUnits(pid);
      setDraft({ pid, id: d.id, version: null });
    };
    const row = (f) => (
      <tr key={f.id}>
        <td>{f.label}<small className="sys-where">{f.id}</small></td>
        <td>{f.path.join(' › ')}</td>
        <td className="sys-tags">
          {(f.system || []).map((a) => (
            <a key={a} className="sys-chip" href={'#' + (describe(ix, a)?.open || 'overview')}
              onClick={(ev) => { ev.preventDefault(); selectAt(a, describe(ix, a)?.open); }}>{name(a)}</a>
          ))}
        </td>
        <td className="sys-flink-cell">
          {!data.proposal && <FeatureLink pid={pid} f={f} targets={targets} name={name} onDraft={onDraft} />}
          {canEdit && (
            <button type="button" className="btn small" title={t('Edit the product function')} aria-label={t('Edit the product function')}
              onClick={() => setEdit({ kind: 'feature', f })}><Pencil size={14} /></button>
          )}
        </td>
      </tr>
    );
    pg = {
      title: t('Product functions'),
      tools: canEdit && (
        <div className="sys-edit-open">
          <button type="button" className="btn small primary" onClick={() => setEdit({ kind: 'feature', f: null })}>
            <Plus size={14} /> {t('New product function')}
          </button>
        </div>
      ),
      lead: t('The steps and groups of the map that say what the product does. Each is linked to the services, functions or steps of the System that carry it out; the ones without a link wait to be assigned. A link is a change of the map: the field unit.system of the element.'),
      body: (
        <>
          <div className="sys-sec"><h2>{t('To assign')}</h2><span>{t('{count} without a place in the System', { count: links.unassigned.length })}</span></div>
          <table className="sys-table">
            <thead><tr><th>{t('Function of the product')}</th><th>{t('Group')}</th><th>{t('In the System')}</th><th>{t('Link')}</th></tr></thead>
            <tbody>
              {links.unassigned.map(row)}
              {!links.unassigned.length && <tr><td colSpan={4} className="sys-none">{t('Every function of the product has its place in the System.')}</td></tr>}
            </tbody>
          </table>
          <div className="sys-sec"><h2>{t('Assigned')}</h2><span>{t('{count} linked', { count: links.assigned.length })}</span></div>
          <table className="sys-table">
            <thead><tr><th>{t('Function of the product')}</th><th>{t('Group')}</th><th>{t('In the System')}</th><th>{t('Link')}</th></tr></thead>
            <tbody>{links.assigned.map(row)}</tbody>
          </table>
        </>
      ),
      steps: [],
      page: listPage('features', t('Product functions'), t('What the product does, from the map, and where it lives in the System.'), t('Page')),
    };
  } else if (route === 'history') {
    pg = {
      title: t('History of the project'),
      lead: t('Every approved change of the map, the newest first: who proposed it, who approved it, why and which elements it changed. Open a revision to see the differences; an element leads to its place in the System.'),
      body: (
        <SystemHistory pid={pid} ix={ix} revision={data.revision} events={project?.id === pid ? project.history : []}
          onPick={(to) => (to.address ? selectAt(to.address, to.page) : go(to.page))} query={hashQuery} setQuery={setHashQuery} />
      ),
      steps: [],
      page: listPage('history', t('History'), t('The approved changes of the project.'), t('Page')),
    };
  } else if (route === 'proposals') {
    const p = data.proposal;
    const when = (iso) => (iso ? new Date(iso).toLocaleString() : '');
    pg = {
      title: p ? t('Draft: {reason}', { reason: p.reason }) : t('Proposals'),
      lead: p
        ? t('The diagrams show the System as this version would leave it: new elements in green, changed ones in amber, the places above them with a dashed frame. Now in the bar shows the System as it is, with the elements the draft removes crossed out.') +
          (p.other_changes ? ' ' + t('The draft also changes {count} elements of the map outside the System.', { count: p.other_changes }) : '')
        : t('Drafts of the map that change the System and wait for a decision. Open one to see it on the diagrams.'),
      body: (
        <>
          {p && <DraftChanges ix={ix} changes={data.changes || []} onPick={(address, page) => selectAt(address, page)} />}
          <div className="sys-sec"><h2>{t('Waiting for a decision')}</h2><span>{t('{count} drafts', { count: openDrafts.length })}</span></div>
          <table className="sys-table">
            <thead><tr><th>{t('Draft')}</th><th>{t('Author')}</th><th className="num">{t('Changes of the System')}</th><th>{t('State')}</th><th>{t('Updated')}</th></tr></thead>
            <tbody>
              {openDrafts.map((d) => (
                <tr key={d.id} className={'clk' + (p?.id === d.id ? ' selr' : '')} onClick={() => setDraft({ pid, id: d.id, version: null })}>
                  <td>{d.reason}<small className="sys-where">{t('Version {version}', { version: d.version })}</small></td>
                  <td>{d.author}</td>
                  <td className="num">{d.changes}</td>
                  <td><span className={'sys-status s-' + d.status}>{STATUS_NAMES[d.status] || d.status}</span></td>
                  <td>{when(d.updated_at)}</td>
                </tr>
              ))}
              {!openDrafts.length && <tr><td colSpan={5} className="sys-none">{t('No draft waits for a decision.')}</td></tr>}
            </tbody>
          </table>
        </>
      ),
      steps: [],
      page: listPage('proposals', t('Proposals'), t('Drafts of the map that change the System.'), t('Page')),
    };
  } else if (route === 'verification') {
    // Recorded reviews are shown with their references. The model revision and source commit apply to the model as a whole.
    const words = filters.q.toLocaleLowerCase().split(/\s+/).filter(Boolean);
    const shown = (e) => {
      if (!inScope(ix, e.address, filters.scope)) return false;
      const text = (e.title + ' ' + sourceReference(ix, e)).toLocaleLowerCase();
      return words.every((w) => text.includes(w));
    };
    const every = verificationList(ix);
    const later = unbuiltList(ix);
    const list = every.filter(shown);
    const unbuilt = later.filter(shown);
    const reviewed = list.filter((e) => e.verification === 'confirmed').length;
    const row = (e) => {
      const ref = sourceReference(ix, e);
      const nextCheck = e.verification && e.verification !== 'confirmed' && CHECKS[e.check];
      return (
        <tr key={e.address} className={'clk' + (sel === e.address && panel ? ' selr' : '')} onClick={() => toggleSel(e.address)}>
          <td>{e.open ? <a href={'#' + e.open} onClick={(ev) => { ev.stopPropagation(); if (e.open !== e.address) selectAt(e.address, e.open); else go(e.open); ev.preventDefault(); }}>{e.title}</a> : e.title}</td>
          <td>{kindLabel(e)}</td>
          <td><ElementState e={e} /></td>
          <td>
            {ref && <code>{ref}</code>}
            {nextCheck && <div className="sys-where">{nextCheck}</div>}
          </td>
        </tr>
      );
    };
    pg = {
      title: t('Verification with the code · {reviewed} of {count} with a recorded review', { reviewed, count: list.length }),
      lead: t('This view shows reviews and source references recorded in the model.') +
        ' ' + t('Model revision {revision}.', { revision: data.revision }) +
        ' ' + (ix.units.commit ? t('Source commit recorded in the model is {commit}.', { commit: ix.units.commit }) : t('The model has no recorded source commit.')),
      tools: <ListFilters ix={ix} f={filters} set={setFilters} shown={list.length + unbuilt.length} total={every.length + later.length} levels={false} />,
      body: (
        <table className="sys-table">
          <thead><tr>
            <th scope="col">{t('Element')}</th>
            <th scope="col">{t('Kind')}</th>
            <th scope="col">{t('State')}</th>
            <th scope="col">{t('Source reference or next check')}</th>
          </tr></thead>
          <tbody>
            {unbuilt.length > 0 && <tr className="grp"><td colSpan="4">{t('Expected in the code: {count}', { count: list.length })}</td></tr>}
            {list.map(row)}
            {unbuilt.length > 0 && (
              <tr className="grp"><td colSpan="4">{t('Planned, ideas and retired: {count}. Nothing here waits for a check.', { count: unbuilt.length })}</td></tr>
            )}
            {unbuilt.map(row)}
          </tbody>
        </table>
      ),
      steps: [],
      page: listPage('verification', t('Verification with the code'), t('The elements of the model to confirm in the code.'), t('Page')),
    };
  }
  if (!pg) {
    return (
      <section className="sys-empty">
        <h3>{t('This element is not in the model')}</h3>
        <p><code>{route}</code></p>
        <p><a className="btn small" href="#overview">{t('System')}</a></p>
      </section>
    );
  }
  const lead = (
    <>
      {pg.lead}
      {pg.entry && <> {t('Entry point:')} <code>{pg.entry}</code>.</>}
    </>
  );
  // The assumptions carry their state v; every other page shows the two states of the elements.
  const legend = route === 'assumptions' ? (
    <div className="sys-legend">
      <StateBadge v="kod" /> · <StateBadge v="plan" /> · <StateBadge v="zal" /> · <StateBadge v="brak" />
    </div>
  ) : (
    <div className="sys-legend">
      <CheckBadge state="confirmed" /> · <CheckBadge state="anchored" /> · <CheckBadge state="unanchored" /> · <LifeBadge life="planned" />
    </div>
  );
  // The diagrams of the System (overview, service, thread, function, step) share one canvas that zooms between them.
  const navOn = route === 'overview' || (/^[upftk]-/.test(route) && Boolean(describe(ix, route)));
  // The window of the page's list says what it lists; pages that are lists already (the architecture with its flows
  // in the menu, the services, the relations) have none.
  const orderLabel = /^[up]-/.test(route) ? t('Entry points')
    : route.startsWith('f-') ? t('Steps in order')
    : route.startsWith('k-') ? t('Calls in order')
    : route.startsWith('w-') && !showComposed ? t('Messages in order') : null;
  const draftBar = data.proposal && <DraftBar pid={pid} ix={ix} data={data} draft={draft} setDraft={setDraft} before={before} setBefore={setBefore}
    onPick={(address, page) => selectAt(address, page)} />;
  const compactReview = showComposed || (navOn && route !== 'overview')
    || (onScenario && messages.some((m) => m.detail)) || activeMessage;
  const serviceAt = route.startsWith('u-') ? route.slice(2) : pg.page?.service;
  const toolButtons = (
    <>
      {/^[upt]-/.test(route) && serviceAt && ix.exchanges.some((x) => x.a === serviceAt || x.b === serviceAt) && (
        <a className="btn small" href={'#' + exchangeRoute(serviceAt)}>{t('Service exchanges')}</a>
      )}
      {(route === 'proposals' || route === 'history') && (
        <nav className="sys-change-links" aria-label={t('Model changes')}>
          <a className={'btn small' + (route === 'proposals' ? ' active' : '')} href="#proposals"
            aria-current={route === 'proposals' ? 'page' : undefined}>{t('Proposals')}</a>
          <a className={'btn small' + (route === 'history' ? ' active' : '')} href="#history"
            aria-current={route === 'history' ? 'page' : undefined}>{t('History')}</a>
        </nav>
      )}
      {route === 'scenarios' && (
        <>
          {(ix.units.features || []).length > 0 && <a className="btn small" href="#features">{t('Product functions')}</a>}
          {addScenario && <button type="button" className="btn small primary" onClick={addScenario}>
            <Plus size={14} /> {t('New scenario')}
          </button>}
        </>
      )}
      {onScenario && composed && messages.length > 0 && (
        <span className="nl-views" role="group" aria-label={t('Diagram')}>
          <button type="button" className="btn small" aria-pressed={showExecution} onClick={() => changeScenarioView('execution')}>{t('Execution')}</button>
          <button type="button" className="btn small" aria-pressed={!showExecution} onClick={() => changeScenarioView('sequence')}>{t('Sequence')}</button>
        </span>
      )}
      {onScenario && !showComposed && <ScenarioOutcomePicker messages={messages} activeMessage={activeMessage} outcome={outcome}
        onChange={(messageId, outcomeId) => {
          setSel(null);
          setHashQuery(traceQuery(messageId ? messages.find((m) => m.detail?.id === messageId) : null, outcomeId));
        }} />}
      {!scopedRun && pg.steps.length > 0 && orderLabel && (
        <button type="button" className={'btn small' + (win.open ? ' active' : '')} aria-pressed={win.open} aria-label={orderLabel}
          title={t('A window with the steps of this page')} onClick={() => setWin((w) => ({ ...w, open: !w.open }))}>
          <ListOrdered size={15} /> <span className="sys-tool-label">{orderLabel}</span>
        </button>
      )}
      {!panel && route !== 'scenarios' && (
        <button type="button" className="btn small" onClick={() => setPanel(true)} aria-label={t('Panel')} title={t('Show the panel (key \\)')}>
          <PanelRightOpen size={15} /> <span className="sys-tool-label">{t('Panel')}</span>
        </button>
      )}
    </>
  );
  return (
    <div className="sys-page" onClickCapture={(ev) => {
      if (!activeMessage || inRun || scopedRun || ev.defaultPrevented || ev.ctrlKey || ev.metaKey || ev.shiftKey || ev.altKey) return;
      const href = ev.target.closest?.('a')?.getAttribute('href');
      if (/^#[upftk]-[^?]+$/.test(href || '')) {
        ev.preventDefault();
        ev.stopPropagation();
        goFromMessage(href.slice(1));
      }
    }}>
      <main ref={main} className={'sys-main' + (pg.full || navOn ? ' full' : '') + (data.proposal ? ' drafting' : '') + (listed && panel ? ' aside' : '')} onClick={(ev) => {
        // The empty background of a diagram or of the page clears the choice and closes the panel.
        const empty = ev.target === main.current || ev.target.classList?.contains('sys-canvas') ||
          (ev.target.closest('.sys-canvas > svg') && !ev.target.closest('.clk'));
        if (empty) {
          setSel(null);
          if (showMessage) closeMessage();
        }
      }}>
        {draftBar && (compactReview ? (
          <details className="sys-scenario-draft">
            <summary>{t('A draft of the map')} · {t('Version')} {data.proposal.version}</summary>
            {draftBar}
          </details>
        ) : draftBar)}
        {onScenario && exchangeContext && (
          <div className="sys-scenario-return">
            <a className="btn small" href={'#' + exchangeRoute(exchangeService, exchangeProtocol, exchangeContext.id)}>
              ← {t('Back to exchanges')}
            </a>
          </div>
        )}
        {activeMessage && !inRun && !scopedRun && (
          <div className="sys-scenario-return">
            <a className="btn small" href={'#' + runAddress + '?' + traceQuery(activeMessage, outcome)}>
              ← {t('Back to {scenario}', { scenario: scenario.n })} · {activeMessage.label}
            </a>
            {receiverOutcomes && !showMessage && <button type="button" className="btn small" onClick={() => {
              setSel(null);
              traceParams.delete('closed');
              setHashQuery(traceParams.toString());
            }}>{t('Possible outcomes')}</button>}
          </div>
        )}
        {navOn ? (
          <div className="sys-fullbody">
            <FullPage.Provider value={{ full: true }}>
              <SystemTree ix={ix} parts={{ Overview, ServiceDiagram, Sequence }} route={route} ctx={ctx} go={activeMessage && !scopedRun ? goFromMessage : go}
                scopedRun={scopedRun && showComposed ? renderComposedRun() : null}
                scopedTools={scopedRun && <>
                  {scopedRuns.length > 1 ? <select className="nl-run-picker" aria-label={t('Scenarios')}
                    value={scenario.id} onChange={(event) => selectRun(event.target.value)}>
                    {scopedRuns.map(({ scenario: run }) => <option key={run.id} value={run.id}>{run.n}</option>)}
                  </select> : <a className="btn small" href={'#' + scenarioRoute}>{scenario.n}</a>}
                  <span className="nl-views" role="group" aria-label={t('Diagram')}>
                    <button type="button" className="btn small" aria-pressed={showExecution} onClick={() => changeScenarioView('execution')}>{t('Execution')}</button>
                    {composedRows && messages.length > 0 && <button type="button" className="btn small" aria-pressed={showComposedSequence}
                      onClick={() => changeScenarioView('sequence')}>{t('Sequence')}</button>}
                    <button type="button" className="btn small" aria-pressed={!inRun} onClick={() => changeScenarioView('structure')}>{t('Structure')}</button>
                  </span>
                </>}
                info={<InfoButton><p>{lead}</p>{legend}</InfoButton>}
                tools={<><WorkLens value={lens} lenses={lenses} onChange={setLens} /><WorkLensMenu value={lens} lenses={lenses} onChange={setLens} />{toolButtons}</>} />
            </FullPage.Provider>
          </div>
        ) : pg.full ? (
          <div className={'sys-fullbody' + (showComposed ? ' ex-scenario-page' : onScenario ? ' scenario-sequence' : '')}>
            <div className="sys-fullhead">
              <div className="sys-headleft">
              <div className="sys-corner">
                {pg.crumbs && (
                  <nav className="sys-crumbs" aria-label={t('Where you are')}>
                    {pg.crumbs.map(([r, label], i) => (
                      <span key={i}>{r ? <a href={'#' + r}>{label}</a> : label} › </span>
                    ))}
                  </nav>
                )}
                <h2 className="sys-title">{pg.title}</h2>
              </div>
              <InfoButton><p>{lead}</p>{legend}</InfoButton>
              </div>
              <div className="sys-tools float">
                <WorkLens value={lens} lenses={lenses} onChange={setLens} />
                <WorkLensMenu value={lens} lenses={lenses} onChange={setLens} />
                {toolButtons}
              </div>
            </div>
            <FullPage.Provider value={{ full: true }}>{pg.body}</FullPage.Provider>
          </div>
        ) : (
          <>
            <div className="sys-head">
              <div>
                {pg.crumbs && (
                  <nav className="sys-crumbs" aria-label={t('Where you are')}>
                    {pg.crumbs.map(([r, label], i) => (
                      <span key={i}>{r ? <a href={'#' + r}>{label}</a> : label} › </span>
                    ))}
                  </nav>
                )}
                <h2 className="sys-title">{pg.title}</h2>
                {(pg.lead || pg.entry) && <p className="sys-lead">{lead}</p>}
              </div>
              <div className="sys-tools">{toolButtons}</div>
            </div>
            {pg.tools}
            {!onScenario && route !== 'scenarios' && <>
              <div className="sys-lens">
                <WorkLens value={lens} lenses={lenses} onChange={setLens} />
              </div>
              {legend}
            </>}
            {pg.body}
          </>
        )}
      </main>
      {scenarioForm}
      {showMessage && (
        <ScenarioMessage message={activeMessage} detail={activeMessage.detail} ix={ix} scenario={scenario}
          outcome={outcome} atReceiver={receiverOpen} onOpen={goFromMessage} onClose={closeMessage}
          onOutcome={(id) => setHashQuery(traceQuery(activeMessage, id, route))} />
      )}
      {panel && (
        <Panel ix={ix} pid={pid} revision={data.source === 'map' ? data.revision : null} page={pg.page} sel={sel} tasks={tasks} members={members} busy={busy} onClose={() => setSel(null)} onSelect={selectAt}
          left={route === 'overview' && Boolean(sel) && leftPanel}
          exchangeService={route === 'relations' ? exchangeService : undefined} exchangeProtocol={route === 'relations' ? exchangeProtocol : undefined}
          onOpenTask={onOpenTask} onCreateTask={onCreateTask} extras={elementExtras}
          onEditAssumption={canEdit ? (id) => setEdit({ kind: 'assumption', node: project.nodes.find((n) => n.id === id) }) : null}
          onEditElement={canEdit ? (address, title) => setEdit({ kind: 'element', address, title }) : null}
          onEditFields={canEdit ? (address) => setEdit({ kind: 'fields', address }) : null} />
      )}
      {edit?.kind === 'assumption' && (
        <AssumptionEditor project={project} node={edit.node} onDraft={editDraft} onClose={() => setEdit(null)} />
      )}
      {edit?.kind === 'element' && (
        <ElementAssumptionsEditor project={project} address={edit.address} title={edit.title} onDraft={editDraft} onClose={() => setEdit(null)} />
      )}
      {edit?.kind === 'feature' && (
        <FeatureEditor project={project} features={data.units.features} f={edit.f} onDraft={editDraft} onClose={() => setEdit(null)} />
      )}
      {edit?.kind === 'fields' && (
        <ElementFieldsEditor pid={pid} ix={ix} revision={data.revision} address={edit.address} onDraft={editDraft} onClose={() => setEdit(null)}
          onReload={() => { setEdit(null); forgetUnits(pid); }} />
      )}
      <StepWindow title={pg.stepsTitle} steps={pg.steps} sel={sel} win={win} setWin={setWin}
        onPick={(s) => {
          if (s.message) pickMessage(s.message);
          else if (s.go) goFromMessage(s.go);
          else if (s.sel) { if (onScenario && activeMessage) setHashQuery(traceQuery()); setSel(s.sel); }
        }} />
    </div>
  );
}
