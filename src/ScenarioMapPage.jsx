import React, { useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import {
  ChevronDown, ChevronLeft, ChevronRight, ChevronUp, Expand, ExternalLink, GitBranch, GitCommitHorizontal, ListOrdered, Maximize2,
  Minimize2, Minus, PanelRightClose, SquareArrowOutUpRight, PanelRightOpen, Plus, Route, Search,
} from 'lucide-react';
import { t, tn } from './i18n.mjs';
import { EmptyState, Tabs } from './shell/Page.jsx';
import { DraftPreviewLabel, ElementHistory, shortId, unitsURL, useDrafts, useSystemDraft, useUnits } from './SystemPage.jsx';
import { draftLinks, draftModel, draftsByTask, stepMarks } from './mapDraft.mjs';
import {
  LEVELS, anchorOf, c4Index, containersOf, frameDepths, hasScenarioMap, lanesOf, layout, mapArrows,
  focusLinks, levelLinks, linkKinds, openState, pathOf, placeLabels, readState, resolve, routeLinks, scenariosAt, svgPath, crossingsOf,
  filterSteps, pickerGroups, mainStepOf, pressTracker, clickPick, linkPick, pickedLink, arrowStep, groupPick, pickedGroup, panelBack, groupSteps, badgeRow, pillWidth, badgeMax, fitView, framesOf, panBy, pathElements, revealView, wheelFactor, zoomAt, SCALE,
  tasksAt, touched, variantFrames,
  variantSteps, variantsOf, writeState, codeSteps, isCode,
} from './scenarioMap.mjs';
import { CODE_W, hasLogic, logicLayout, logicMarks, pageMode, stepAt, tagSpot } from './scenarioLogic.mjs';
import { StageChip } from './StageChip.jsx';
import { chosenLogic, commitURL, diffLogic, draftStage, hasChanges, lineURL, taskStage, overlayTasks, pickerRows, readSource, sourceOf, sourceQuery, toggleParent, writeSource } from './logicDiff.mjs';
import { api } from './request.mjs';
import { useLogicChanges } from './logicSignals.mjs';
import './system.css';
import './scenarioMap.css';

// The scenario map: the model by services as one C4 canvas (context → containers → components, a container opens
// in place), a scenario chosen on the left with its variants (the main path, each error branch, everything with the
// frames), its steps numbered on the map with the rest dimmed, the run of the steps under the map, the same steps as
// a sequence, and a panel with the details and the code of a step or an element. The pure part is
// src/scenarioMap.mjs; the page's state is in its address (scenario, variant, step, view, level, surroundings). The wheel
// zooms the map round the pointer and a drag moves it; K opens the window with every step of the variant.

const KIND = {
  person: () => t('Person'),
  ext: () => t('External system'),
  system: () => t('Software system'),
  cont: () => t('Container'),
  comp: () => t('Component'),
  table: () => t('Table'),
  code: () => t('Code'),
  col: () => t('Column'),
};
// The kinds of code inside a component (the fourth level of C4) and the relations between them.
const CODE_KIND = {
  class: () => t('Class'),
  iface: () => t('Interface'),
  func: () => t('Code function'),
  entity: () => t('Entity'),
};
const kindName = (e) => (e.kind === 'code' ? CODE_KIND[e.ck]?.() || KIND.code() : KIND[e.kind]?.() || '');
const STEP_KIND = {
  call: () => t('Call'),
  ret: () => t('Return'),
  async: () => t('Asynchronous message'),
  self: () => t('Inside one element'),
};
const FRAME = { alt: 'alt', opt: 'opt', bg: () => t('in the background') };
const frameName = (f) => (typeof FRAME[f.t] === 'function' ? FRAME[f.t]() : FRAME[f.t] || f.t);

// Lines of a text that fit a width, at most max lines, the last one cut with an ellipsis.
function wrap(text, width, size, max) {
  const per = Math.max(4, Math.floor(width / (size * 0.56)));
  const words = String(text || '').split(/\s+/).filter(Boolean);
  const lines = [];
  let line = '';
  for (const word of words) {
    const next = line ? line + ' ' + word : word;
    if (next.length <= per) line = next;
    else {
      if (line) lines.push(line);
      line = word.length > per ? word.slice(0, per - 1) + '…' : word;
    }
    if (lines.length === max) break;
  }
  if (line && lines.length < max) lines.push(line);
  if (lines.length === max && words.join(' ').length > lines.join(' ').length) {
    lines[max - 1] = lines[max - 1].replace(/.?$/, '…');
  }
  return lines;
}

// The model a task's draft leaves (GET …/units?draft=<id>&version=<n>), null while it is read or without a draft.
function useDraftUnits(pid, d) {
  const [read, setRead] = useState(null);
  const key = d ? d.id + '@' + d.version : '';
  useEffect(() => {
    if (!pid || !d) return undefined;
    let current = true;
    const q = new URLSearchParams({ draft: d.id, version: String(d.version) });
    api(unitsURL(pid) + '?' + q).then((out) => current && setRead({ key, units: out.units, base: out.base_units || null }),
      () => current && setRead({ key, units: null, base: null }));
    return () => { current = false; };
  }, [pid, key]); // eslint-disable-line react-hooks/exhaustive-deps
  // a task's plan approved already stands in the map: it is laid over the map as it was before it (base)
  return read?.key === key ? read : null;
}

function useAddressState() {
  const [state, setState] = useState(() => readState(window.location.search));
  const update = (change) => setState((old) => {
    const next = { ...old, ...change };
    const search = writeState(window.location.search, next);
    window.history.replaceState(window.history.state, '', search + window.location.hash);
    return next;
  });
  return [state, update];
}

export default function ScenarioMapPage({ pid, project, openTask, request, busy }) {
  const { data, loading, error } = useUnits(pid);
  const [draft, setDraft] = useSystemDraft();
  const [state, update] = useAddressState();
  // A task chosen on the map or the sequence lays its draft over the System (TEN-72): the model the draft leaves, with
  // what it removes put back as ghosts and every change marked (src/mapDraft.mjs). The view Code has its own tasks.
  const previewing = Boolean(draft && draft.pid === pid);
  const byTask = draftsByTask(useDrafts(pid), state.scenario);
  const taskDraft = !previewing && state.view !== 'logic' ? byTask.find((x) => x.task_id === state.tk)?.draft || null : null;
  const draftRead = useDraftUnits(pid, taskDraft);
  const draftUnits = draftRead?.units || null;
  const baseUnits = draftRead?.base || data?.units;
  const overlay = useMemo(() => (draftUnits && baseUnits ? draftModel(baseUnits, draftUnits) : null), [baseUnits, draftUnits]);
  const units = overlay ? overlay.units : data?.units;
  const ix = useMemo(() => c4Index(units || {}), [units]);
  const baseIx = useMemo(() => (overlay ? c4Index(baseUnits || {}) : null), [overlay, baseUnits]);
  const scenarios = useMemo(() => (units?.scenarios || []).filter((s) => (s.steps || []).length), [units]);
  // What the panel needs for the work on an element: its assumptions, the tasks pinned to it with the form that pins
  // a new one, and its history (the same as the panel of the old System view).
  const work = { pid, revision: data?.revision, units, tasks: project?.tasks, openTask, busy,
    createTask: request ? async (body) => Boolean(await request({ action: 'create', ...body })) : null };
  const [manual, setManual] = useState(() => new Map()); // containers opened or closed by hand
  // an element chosen on the map, else the current step; an address with el opens with that element
  const [picked, setPicked] = useState(() => (state.el && ix.elements.has(state.el) ? state.el : null));
  const [tab, setTab] = useState('details');
  const [stepsOpen, setStepsOpen] = useState(false); // the window with the steps of the variant
  const [prefs, setPref] = usePrefs();
  // The element an address names shows in the panel, even when the reader hid the panel before.
  useEffect(() => {
    if (picked && !prefs.panel) setPref('panel', true);
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  const [full, setFull] = useState(false); // the canvas over the whole window
  const [picking, setPicking] = useState(false); // the window that chooses a scenario
  // What the panel showed before a click hid it: a double-click that opens a container shows it again.
  const hidden = useRef(null);
  const holdView = useRef(false); // the panel opened or hidden by a click: the map stays where it is, under the pointer
  const lastStep = useRef(null); // the step a click on its number showed in the panel
  const sc = scenarios.find((s) => s.id === state.scenario) || null;
  // The scenarios whose logic the open drafts of tasks (and of main) change, for the dot in the picker.
  const byScenario = useLogicChanges(pid).byScenario;
  // The code level is the logic of a scenario that describes it: without one it is not there, and an address that
  // asks for it opens the components. On it the only view is Logic; the levels above keep the view chosen last.
  const { level, view, codeOk } = pageMode(sc, state.level, state.view);
  const variants = useMemo(() => variantsOf(sc), [sc]);
  const variant = variants.some((v) => v.key === state.variant) ? state.variant : 'main';
  // On the code level a step's ends are the classes and functions it names (af, bf); above it they lift as before.
  const steps = useMemo(() => (sc ? codeSteps(ix, variantSteps(sc, variant)) : []), [ix, sc, variant]);
  const frames = useMemo(() => (sc ? frameDepths(variantFrames(sc, variant, steps)) : []), [sc, variant, steps]);
  // the steps of the scenario the task's draft adds or changes, and how many it removes
  const changedSteps = useMemo(() => {
    if (!overlay || !sc) return null;
    const was = (baseUnits?.scenarios || []).find((x) => x.id === sc.id);
    return stepMarks(was ? variantSteps(was, variant) : [], variantSteps(sc, variant));
  }, [overlay, baseUnits, sc, variant]);
  const stepNo = Math.min(Math.max(state.step, 1), steps.length || 1);
  // Everything with frames shows only in the sequence: the map alone goes back to the main path, at the same step or
  // the nearest one before it.
  useEffect(() => {
    if (sc && variant === 'all' && view !== 'sequence') update({ variant: 'main', step: mainStepOf(sc, stepNo) });
  }, [sc, variant, view]); // eslint-disable-line react-hooks/exhaustive-deps
  const current = steps[stepNo - 1] || null;
  // The view Code shows the logic in the code of main (TEN-72): no tabs, nothing of a task until one is chosen. The
  // tasks that change the scenario are listed beside, and the chosen ones (one or several, src=tasks:…) are laid over
  // main; the plan differs from main only where a task plans what the code does not have yet, which one line says
  // and src=plan lays over the code. The marks of a diff ride on the nodes (src/logicDiff.mjs).
  const source = useMemo(() => readSource(state.src), [state.src]);
  const logicOn = sc && view === 'logic' ? sc.id : null;
  const fetched = useLogicSource(pid, logicOn, source.kind === 'tasks' ? TASKS_SOURCE : source);
  const ofTasks = useLogicSource(pid, logicOn && source.kind !== 'tasks' ? logicOn : null, TASKS_SOURCE);
  const tasksData = source.kind === 'tasks' ? fetched : ofTasks;
  const underTasks = tasksData.data?.logic ?? null; // main's logic (the plan's when main has none yet)
  // a task only planned counts against the logic its plan was made on, so it shows its own change, not another
  // task's plan approved before it
  const taskCounts = useMemo(() => new Map((tasksData.data?.tasks || []).filter((x) => x.logic)
    .map((x) => [String(x.task_id), diffLogic(x.kind === 'plan' && 'plan_before' in x ? x.plan_before ?? null : underTasks, x.logic).counts])),
  [tasksData.data, underTasks]);
  const diff = useMemo(() => {
    if (source.kind === 'tasks') {
      const all = tasksData.data?.tasks || [];
      const chosen = chosenLogic(all, source.tasks, state.tv);
      if (!chosen.length) return null;
      // one task with a plan and code: Difference lays its code over its plan (what the code does other than planned)
      const one = chosen.length === 1 ? all.find((x) => String(x.task_id) === chosen[0].id) : null;
      if (one && state.tv === 'diff' && taskStage(one).both) return diffLogic(one.plan_logic, one.logic);
      // one task's plan (only planned, or Plan of one with code): against the logic it was made on
      // (a plan that gives the scenario its first logic is all added: plan_before is null)
      if (one && 'plan_before' in one && (one.kind === 'plan' || (state.tv === 'plan' && taskStage(one).both))) {
        return diffLogic(one.plan_before ?? null, one.plan_logic);
      }
      // a scenario neither main nor the plan gives logic yet: the tasks' logic is all new, laid over nothing; what
      // several add is counted on the start of the scenario (TEN-138)
      return overlayTasks(underTasks, chosen, { startLabel: t('Start of the scenario') });
    }
    if (source.kind === 'draft' && fetched.data?.logic) return diffLogic(fetched.data.base?.logic ?? null, fetched.data.logic);
    if (source.kind === 'plan' && fetched.data?.base?.logic) return diffLogic(fetched.data.logic ?? null, fetched.data.base.logic);
    return null;
  }, [source, fetched.data, tasksData.data, underTasks, state.tv]);
  // The plan against the code, for the one line above main: what the plan has that the code has not (yet).
  const planLine = useMemo(() => {
    if ((source.kind !== 'main' && source.kind !== 'plan') || !fetched.data) return null;
    const code = fetched.data.logic ?? null;
    const plan = fetched.data.base?.logic ?? null;
    return { inCode: fetched.data.in_code ?? Boolean(code), planned: Boolean(plan),
      counts: plan ? diffLogic(code, plan).counts : null };
  }, [source.kind, fetched.data]);
  const shownLogic = source.kind === 'main' ? fetched.data?.logic : diff?.logic;
  const logicLay = useMemo(() => (shownLogic && hasLogic({ logic: shownLogic }) ? logicLayout(ix, shownLogic) : null), [ix, shownLogic]);
  const needed = useMemo(() => (sc ? containersOf(ix, steps) : null), [ix, sc, steps]);
  const opened = useMemo(() => openState(ix, level, manual, needed), [ix, level, manual, needed]);
  // With a scenario the map shows only what its steps pass, laid out anew, unless the surroundings are asked for.
  const only = useMemo(() => (sc && !state.surroundings ? pathElements(ix, steps) : null), [ix, sc, steps, state.surroundings]);
  const lay = useMemo(() => layout(ix, opened, only), [ix, opened, only]);
  const at = (id) => resolve(ix, lay, id);

  const go = (n) => {
    if (!steps.length) return;
    update({ step: Math.min(Math.max(n, 1), steps.length) });
    setPicked(null);
    lastStep.current = null;
  };
  // ← and → walk the steps, unless a field or a row of tabs has the keys.
  useEffect(() => {
    const onKey = (ev) => {
      if (picking || stepsOpen || ev.altKey || ev.ctrlKey || ev.metaKey) return;
      const target = ev.target;
      if (target?.closest?.('input, textarea, select, [contenteditable="true"], [role="dialog"]')) return;
      if (ev.key === 's' || ev.key === 'S') setPicking(true);
      else if ((ev.key === 'k' || ev.key === 'K') && sc) setStepsOpen(true);
      else if (ev.key === 'f' || ev.key === 'F') setFull((f) => !f);
      else if (ev.key === 'Escape' && full) setFull(false);
      else if (!sc || target?.closest?.('[role="tablist"]')) return;
      else if (ev.key === 'ArrowRight') go(stepNo + 1);
      else if (ev.key === 'ArrowLeft') go(stepNo - 1);
      else return;
      ev.preventDefault();
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });

  if (error) {
    return (
      <section className="scm-page">
        <p className="error">{String(error)}</p>
        {draft && draft.pid === pid && (
          <p><button type="button" className="btn small" onClick={() => setDraft(null)}>{t('Close the preview')}</button></p>
        )}
      </section>
    );
  }
  if (loading || !data) return <section className="scm-page"><p className="muted">{t('Loading the model…')}</p></section>;
  if (!hasScenarioMap(units)) {
    return (
      <section className="scm-page">
        <MapDraftBar pid={pid} data={data} draft={draft} setDraft={setDraft} />
        <EmptyState icon={Route} title={t('No scenario map yet')}
          text={t('The scenario map draws scenarios whose steps name the containers and components they pass. An agent writes them into the model with put_units: services with c4, sys and parts, scenarios with steps and frames.')} />
      </section>
    );
  }

  // Everything with frames is the sequence's: chosen on the map alone, it opens the sequence.
  const chooseScenario = (id, key = 'main') => {
    update({ scenario: id, variant: key, step: 1, level: null, ...(key === 'all' && state.view === 'map' ? { view: 'sequence' } : {}) });
    setPicked(null);
    setManual(new Map());
  };
  // A double-click that opens or closes a container keeps the panel as it was: when its first click hid the panel,
  // the panel comes back.
  const restore = () => {
    const was = panelBack(hidden.current, Date.now());
    hidden.current = null;
    if (!was) return;
    setPicked(was.picked);
    lastStep.current = was.step;
    setPanel(true);
  };
  const isOpen = (id) => opened.containers.has(id) || opened.parts.has(id);
  const toggle = (id) => {
    restore();
    setManual((m) => new Map(m).set(id, !isOpen(id)));
  };
  const setPanel = (open) => {
    if (prefs.panel === open) return;
    holdView.current = true;
    setTimeout(() => { holdView.current = false; }, 400);
    setPref('panel', open);
  };
  // Hiding is at once, as showing; what the panel showed is kept for a double-click.
  const hide = () => {
    hidden.current = { picked, step: lastStep.current, at: Date.now() };
    setPicked(null);
    lastStep.current = null;
    setPanel(false);
  };
  // A click on an element, a relation or a group of steps shows it in the panel (a hidden panel opens); a click on
  // what the panel shows hides the panel, and the next one shows it again; a click on something else changes what
  // the panel shows. A click on the empty canvas lets the choice go.
  const selectElement = (id, ev) => {
    const what = clickPick(prefs.panel && picked === id, ev?.detail ?? 1);
    if (what === 'show') {
      hidden.current = null;
      setPicked(id);
      setTab('details');
      setPanel(true);
    } else if (what === 'hide') {
      hide();
    }
  };
  const clearPick = () => {
    setPicked(null);
  };
  // A step chosen on a canvas (its number, its arrow, its message) shows in the panel; a second click on the number
  // of the step the panel shows hides the panel, the step stays the current one.
  const showStep = (n, ev) => {
    const shown = prefs.panel && !picked && stepNo === n && lastStep.current === n;
    const what = clickPick(shown, ev?.detail ?? 1);
    if (what === 'show') {
      hidden.current = null;
      go(n);
      if (ev) lastStep.current = n;
      setPanel(true);
    } else if (what === 'hide') {
      hide();
    }
  };
  const linkKey = pickedLink(picked);
  const link = linkKey && !sc ? levelLinks(ix, scenarios, at).find((l) => l.a + '>' + l.b === linkKey) : null;
  const groupKey = pickedGroup(picked);
  const group = groupKey && sc ? groupSteps(ix, steps, at, groupKey) : [];
  const offMap = new Set(groupKey ? badgeRow(group, stepNo, { max: badgeMax(ix, lay, groupKey) }).pill?.ns || [] : []);
  const logicKey = view === 'logic' && logicLay ? pickedLogic(picked) : null;
  const plainPicked = picked && !linkKey && !groupKey && !pickedLogic(picked) ? picked : null;
  // A step a node of the logic names: in the variant shown, else in the branch it belongs to.
  const logicStep = (i) => {
    const to = stepAt(sc, variantSteps, variant, i);
    if (!to) return;
    if (to.variant !== variant) update({ variant: to.variant, step: to.n });
    else update({ step: to.n });
    setPicked(null);
    lastStep.current = null;
  };
  // What a group's ends need to show its steps one by one: the system opened to its containers, a container to
  // its parts.
  const groupEnds = groupKey ? (ix.elements.has(groupKey) ? [groupKey] : groupKey.split('>')) : [];
  const closed = groupEnds.filter((id) => {
    const e = ix.elements.get(id);
    const deep = e && (e.kind === 'comp' || e.kind === 'table') && level !== 'code'; // their code only on the code level
    return (e?.kind === 'system' && level === 'context') || (e && e.kind !== 'system' && !deep && e.children.length && !isOpen(id));
  });
  const expandGroup = () => {
    for (const id of closed) {
      if (ix.elements.get(id).kind === 'system') update({ level: 'containers' });
      else setManual((m) => new Map(m).set(id, true));
    }
    setPicked(null);
  };
  const levelItems = LEVELS.map((key) => ({
    id: key,
    label: { context: t('Context'), containers: t('Containers'), components: t('Components'), code: t('Code') }[key],
    ...(key === 'code' && !codeOk ? { disabled: true, title: t('Choose a scenario with described logic') } : {}),
  }));
  const logicOnly = t('On the Code level there is only Logic');
  const viewItems = level === 'code'
    ? [{ id: 'map', label: t('Map'), disabled: true, title: logicOnly }, { id: 'sequence', label: t('Sequence'), disabled: true, title: logicOnly },
      { id: 'logic', label: t('Logic') }]
    : [{ id: 'map', label: t('Map') }, { id: 'sequence', label: t('Sequence') }];
  const counts = { steps: steps.length };
  const errorVariants = variants.filter((v) => v.kind === 'error');
  const scIndex = scenarios.findIndex((x) => x.id === sc?.id);

  return (
    <section className={'scm-page' + (full ? ' scm-full' : '') + (prefs.panel ? '' : ' scm-no-panel')}>
      <MapDraftBar pid={pid} data={data} draft={draft} setDraft={setDraft} />
      <header className="scm-bar">
        <div className="scm-pick">
          <button type="button" className="scm-pick-open" onClick={() => setPicking(true)} aria-haspopup="dialog"
            title={t('Choose a scenario') + ' (S)'}>
            <ListOrdered size={15} aria-hidden="true" />
            <span>{sc ? (scIndex + 1) + '. ' + sc.n : t('Whole system')}</span>
            {sc && byScenario.has(sc.id) && <ChangedBy tasks={byScenario.get(sc.id)} />}
            <ChevronDown size={14} aria-hidden="true" />
          </button>
        </div>
        {sc ? (
          <>
            <label className={'scm-variant' + (variant.startsWith('err:') ? ' err' : '')}>
              <span className="scm-variant-name">{t('Variant')}</span>
              <select value={variant} aria-label={t('Variants of the scenario')}
                onChange={(ev) => { update({ variant: ev.target.value, step: 1 }); setPicked(null); }}>
                <option value="main">{t('Main path')}</option>
                {errorVariants.length > 0 && (
                  <optgroup label={t('Error branches')}>
                    {errorVariants.map((v) => <option key={v.key} value={v.key}>{v.name}</option>)}
                  </optgroup>
                )}
                {view === 'sequence' && <option value="all">{t('Everything with frames')}</option>}
              </select>
            </label>
            <span className="scm-bar-space" />
            <div className="scm-stepper">
              <button type="button" className="btn small" disabled={stepNo <= 1} onClick={() => go(stepNo - 1)}
                aria-label={t('Previous step')} title={t('Previous step') + ' (←)'}><ChevronLeft size={15} /></button>
              <button type="button" className="scm-steps-open" onClick={() => setStepsOpen(true)} aria-haspopup="dialog"
                aria-label={t('Step {n} of {count}', { n: stepNo, count: counts.steps }) + ' · ' + t('All the steps')}
                title={t('All the steps') + ' (K)'}>
                <ListOrdered size={15} aria-hidden="true" />
                <span>{t('Steps')}</span>
                <b aria-live="polite">{stepNo}/{counts.steps}</b>
              </button>
              <button type="button" className="btn small" disabled={stepNo >= steps.length} onClick={() => go(stepNo + 1)}
                aria-label={t('Next step')} title={t('Next step') + ' (→)'}><ChevronRight size={15} /></button>
            </div>
          </>
        ) : <span className="scm-bar-space" />}
        <Segmented label={t('Level of detail')} items={levelItems} value={level}
          onChange={(id) => { update({ level: id }); setManual(new Map()); }} />
        {sc && <Segmented label={t('View')} items={viewItems} value={view} onChange={(id) => update({ view: id })} />}
        <button type="button" className="btn small" aria-pressed={prefs.panel} onClick={() => setPref('panel', !prefs.panel)}
          aria-label={prefs.panel ? t('Hide the panel') : t('Show the panel')} title={prefs.panel ? t('Hide the panel') : t('Show the panel')}>
          {prefs.panel ? <PanelRightClose size={15} /> : <PanelRightOpen size={15} />}
        </button>
      </header>
      <div className="scm-body">
        <div className={'scm-main scm-view-' + view}>
          {(view === 'map' || view === 'sequence') && !previewing && (byTask.length > 0 || state.tk) && (
            <TaskDraftBar byTask={byTask} chosen={state.tk} overlay={overlay} steps={changedSteps} loading={Boolean(taskDraft && !draftUnits)}
              onChoose={(tk) => update({ tk })} openTask={openTask} tasks={project?.tasks} />
          )}
          {view === 'map' && (
            <MapCanvas key={level + ' ' + (sc?.id || '') + ' ' + variant + ' ' + Boolean(only)}
              draft={overlay ? { marks: overlay.marks, baseIx, baseScenarios: (baseUnits?.scenarios || []).filter((x) => (x.steps || []).length) } : null}
              ix={ix} lay={lay} level={level} at={at} sc={sc} steps={steps} current={current} scenarios={scenarios}
              opened={opened} picked={picked} surroundings={state.surroundings}
              setSurroundings={(v) => update({ surroundings: v })}
              onStep={showStep} onElement={selectElement} onToggle={toggle} onClear={clearPick} holdView={holdView}
              onSystem={() => { restore(); update({ level: 'containers' }); }}
              full={full} setFull={setFull} />
          )}
          {sc && view === 'logic' && (
            <LogicSourceBar pid={pid} source={source} fetched={fetched} tasksData={tasksData} taskCounts={taskCounts}
              planLine={planLine} diff={diff} lay={logicLay} taskView={state.tv} openTask={openTask}
              onTaskView={(tv) => { update({ tv }); setPicked(null); }}
              onSource={(next, tv = '') => { update({ src: writeSource(next), tv }); setPicked(null); }}
              onPick={(id) => { hidden.current = null; setPicked('logic:' + id); setTab('details'); setPanel(true); }}
              picked={pickedLogic(picked)} />
          )}
          {sc && view === 'logic' && (logicLay ? (
            <LogicCanvas key={sc.id + ' ' + state.src} ix={ix} lay={logicLay} sc={sc} variant={variant} current={current} picked={picked}
              multi={source.kind === 'tasks' && source.tasks.length > 1}
              onNode={selectElement} onElement={selectElement} onClear={clearPick} holdView={holdView} full={full} setFull={setFull} />
          ) : (
            <div className="scm-canvas-wrap scm-nologic">
              {fetched.error ? <p className="error">{fetched.error}</p>
                : fetched.loading || !fetched.data ? <p className="muted">{t('Loading the logic…')}</p>
                : source.kind === 'main' && planLine?.planned
                  ? <EmptyState icon={Route} title={t('Not in the code yet')} text={t('This scenario is only planned. The line above shows the plan.')} />
                : source.kind === 'main' || source.kind === 'plan'
                  ? <EmptyState icon={Route} title={t('No logic for this scenario')}
                    text={t('The model does not describe this scenario in the code yet. An agent adds it with put_units: logic on the scenario, with lanes for the classes and functions and nodes for the actions, calls, decisions, loops and ends, each with its line of code and its steps.')} />
                : <EmptyState icon={Route} title={t('No logic from this source')} text={fetched.data.note || ''} />}
            </div>
          ))}
          {sc && (view === 'map' || view === 'logic') && (
            <StepRun ix={ix} steps={steps} current={stepNo} onStep={go} open={prefs.run} onOpen={(v) => setPref('run', v)} />
          )}
          {sc && view === 'sequence' && (
            <SequenceCanvas ix={ix} steps={steps} frames={frames} at={at} current={stepNo} onStep={showStep}
              onElement={selectElement} picked={picked} marks={changedSteps?.marks} elementMarks={overlay?.marks} />
          )}
        </div>
        {prefs.panel && (
          <aside className="scm-panel" aria-label={t('Details')}>
            <Tabs label={t('Details')} value={tab} onChange={setTab}
              items={[{ id: 'details', label: t('Details') }, { id: 'code', label: t('Code') }]} />
            <div className="scm-panel-body">
              {link ? (
                <LinkPanel ix={ix} link={link} scenarios={scenarios} onScenario={chooseScenario} onElement={selectElement} />
              ) : group.length ? (
                <StepsPanel ix={ix} gkey={groupKey} steps={group} offMap={offMap} current={stepNo} onStep={showStep}
                  onExpand={closed.length ? expandGroup : null} />
              ) : logicKey ? (
                <LogicPanel ix={ix} sc={sc} lay={logicLay} id={logicKey} onStep={logicStep} onElement={selectElement}
                  {...panelSources(source, fetched.data, tasksData.data)} />
              ) : plainPicked ? (
                <ElementPanel ix={ix} id={plainPicked} level={level} tab={tab} scenarios={scenarios} tasks={project?.tasks}
                  onScenario={chooseScenario} openTask={openTask} onClose={() => setPicked(null)} back={Boolean(current)}
                  work={work} />
              ) : current ? (
                <StepPanel ix={ix} sc={sc} step={current} count={steps.length} frames={frames} tab={tab}
                  tasks={project?.tasks} openTask={openTask} onElement={selectElement} work={work} />
              ) : (
                <SystemPanel ix={ix} scenarios={scenarios} units={units} />
              )}
            </div>
          </aside>
        )}
      </div>
      {stepsOpen && sc && (
        <StepPicker ix={ix} steps={steps} frames={frames} current={stepNo}
          onPick={(n) => { go(n); setStepsOpen(false); }} onClose={() => setStepsOpen(false)} />
      )}
      {picking && (
        <ScenarioPicker scenarios={scenarios} changed={byScenario} onClose={() => setPicking(false)}
          current={sc?.id || ''} variant={variant}
          onPick={(id, key) => { setPicking(false); chooseScenario(id, key); }} />
      )}
    </section>
  );
}

// The layout the reader chose (the panel, the run of the steps), kept in this browser.
const PREFS = 'tenetmap.scenarioMap.layout';
function usePrefs() {
  const [prefs, setPrefs] = useState(() => {
    try {
      return { panel: true, run: false, ...JSON.parse(window.localStorage.getItem(PREFS) || '{}') };
    } catch {
      return { panel: true, run: false };
    }
  });
  const setPref = (key, value) => setPrefs((old) => {
    const next = { ...old, [key]: value };
    try {
      window.localStorage.setItem(PREFS, JSON.stringify(next));
    } catch {
      // a browser without storage keeps the choice until the page reloads
    }
    return next;
  });
  return [prefs, setPref];
}

// A dot that says the code of tasks (or of main, '') changes the logic of a scenario; with words, their ids too.
export function ChangedBy({ tasks, words = false }) {
  const names = tasks.map((id) => id || t('main'));
  const title = t('The code changes the logic of this scenario: {names}', { names: names.join(', ') });
  return (
    <span className={'scm-changed' + (words ? ' words' : '')} title={title} aria-label={title}>
      <span className="scm-changed-dot" aria-hidden="true" />
      {words && <span>{t('changed by {names}', { names: names.join(', ') })}</span>}
    </span>
  );
}

// The window that chooses a scenario: a search with the focus, the scenarios by group with their steps and a short
// description, and the whole system first. ↑ ↓ move, Enter chooses, Esc closes.
function ScenarioPicker({ scenarios, current, variant, changed = new Map(), onPick, onClose }) {
  const [query, setQuery] = useState('');
  const [open, setOpen] = useState(() => new Set(current ? [current] : []));
  const label = (v) => (v.kind === 'main' ? t('Main path') : v.kind === 'all' ? t('Everything with frames') : v.name);
  const groups = pickerGroups(scenarios, query, open, label);
  // The rows the keys walk: the whole system, then each scenario with the variants shown under it.
  const rows = [
    ...(query ? [] : [{ id: '', key: 'main' }]),
    ...groups.flatMap((g) => g.items.flatMap((it) => [
      { id: it.sc.id, key: null, item: it },
      ...it.variants.map((v) => ({ id: it.sc.id, key: v.key, v })),
    ])),
  ];
  const rowKey = (r) => r.id + '|' + (r.key || '');
  const startAt = Math.max(0, rows.findIndex((r) => r.id === current && (r.key === variant || (!current && r.key === 'main'))));
  const [active, setActive] = useState(startAt);
  const list = useRef(null);
  const typed = useRef(false);
  useEffect(() => {
    if (typed.current) setActive(0);
    typed.current = true;
  }, [query]);
  useEffect(() => {
    list.current?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
  }, [active]);
  const toggleOpen = (id, to) => setOpen((o) => {
    const next = new Set(o);
    if (to ?? !next.has(id)) next.add(id);
    else next.delete(id);
    return next;
  });
  const pick = (r) => onPick(r.id, r.key || 'main');
  const keys = (ev) => {
    const r = rows[active];
    if (ev.key === 'ArrowDown') setActive((a) => Math.min(a + 1, rows.length - 1));
    else if (ev.key === 'ArrowUp') setActive((a) => Math.max(a - 1, 0));
    else if (ev.key === 'ArrowRight' && r?.id && r.key === null) toggleOpen(r.id, true);
    else if (ev.key === 'ArrowLeft' && r?.id) {
      if (r.key === null) toggleOpen(r.id, false);
      else setActive(rows.findIndex((x) => x.id === r.id && x.key === null));
    } else if (ev.key === 'Enter') { if (r) pick(r); }
    else if (ev.key === 'Escape') onClose();
    else return;
    ev.preventDefault();
    ev.stopPropagation();
  };
  const at = (r) => rows.findIndex((x) => rowKey(x) === rowKey(r));
  return (
    <div className="scm-picker-back" onMouseDown={(ev) => { if (ev.target === ev.currentTarget) onClose(); }}>
      <div className="scm-picker" role="dialog" aria-modal="true" aria-label={t('Choose a scenario')} onKeyDown={keys}>
        <label className="scm-picker-search">
          <Search size={15} aria-hidden="true" />
          <input autoFocus value={query} onChange={(ev) => setQuery(ev.target.value)} placeholder={t('Search the scenarios and their variants…')}
            aria-label={t('Search the scenarios and their variants…')} />
          <kbd>Esc</kbd>
        </label>
        <ul ref={list} className="scm-picker-list" role="tree" aria-label={t('Scenarios')}>
          {!query && (
            <li role="none">
              <button type="button" role="treeitem" data-active={active === 0} aria-current={!current ? 'true' : undefined}
                onMouseEnter={() => setActive(0)} onClick={() => onPick('', 'main')}>
                <span className="scm-picker-name">{t('Whole system')}</span>
                <span className="scm-picker-text">{t('relations from every scenario')}</span>
              </button>
            </li>
          )}
          {groups.map((g) => (
            <li key={'g' + g.group} className="scm-picker-group" role="none">
              <h3>{g.group || t('Other')}</h3>
              <ul role="group">
                {g.items.map((it) => {
                  const row = { id: it.sc.id, key: null };
                  const n = at(row);
                  const errors = it.all - 2;
                  return (
                    <li key={it.sc.id} role="none">
                      <div className="scm-picker-row">
                        <button type="button" className="scm-picker-twist" tabIndex={-1} aria-hidden="true"
                          onClick={() => toggleOpen(it.sc.id)}>
                          {it.open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
                        </button>
                        <button type="button" role="treeitem" aria-expanded={it.open} data-active={n === active}
                          aria-current={it.sc.id === current ? 'true' : undefined}
                          onMouseEnter={() => setActive(n)} onClick={() => pick(row)}>
                          <span className="scm-picker-name">{it.sc.n}</span>
                          <span className="scm-picker-extra">
                            {tn('{count} step', '{count} steps', (it.sc.steps || []).filter((st) => !st.err).length)}
                            {errors > 0 ? ' · ' + tn('{count} error branch', '{count} error branches', errors) : ''}
                          </span>
                          {changed.has(it.sc.id) && <ChangedBy tasks={changed.get(it.sc.id)} words />}
                          {it.sc.d && <span className="scm-picker-text">{it.sc.d}</span>}
                        </button>
                      </div>
                      {it.variants.length > 0 && (
                        <ul role="group" className="scm-picker-variants">
                          {it.variants.map((v) => {
                            const vr = { id: it.sc.id, key: v.key };
                            const m = at(vr);
                            return (
                              <li key={v.key} role="none">
                                <button type="button" role="treeitem" data-active={m === active} className={v.kind === 'error' ? 'err' : ''}
                                  aria-current={it.sc.id === current && v.key === variant ? 'true' : undefined}
                                  onMouseEnter={() => setActive(m)} onClick={() => pick(vr)}>
                                  <span className="scm-picker-name">{label(v)}</span>
                                  <span className="scm-picker-extra">
                                    {v.kind === 'all' ? t('sequence only') + ' · ' : ''}
                                    {v.after != null ? t('leaves after step {n}', { n: v.after }) + ' · ' : ''}
                                    {tn('{count} step', '{count} steps', v.count)}
                                  </span>
                                </button>
                              </li>
                            );
                          })}
                        </ul>
                      )}
                    </li>
                  );
                })}
              </ul>
            </li>
          ))}
          {!rows.length && <li className="muted scm-picker-none">{t('No scenario matches.')}</li>}
        </ul>
        <p className="scm-picker-help">{t('↑ ↓ to move, → ← to open and close the variants, Enter to choose, S opens this window')}</p>
      </div>
    </div>
  );
}

// A drag on a canvas moves it: onMove gets the move in screen pixels. A press that does not move is a click as
// before; the click that ends a drag is swallowed, so a drag never chooses what it started on.
function useDrag(ref, onMove) {
  const move = useRef(onMove);
  move.current = onMove;
  useEffect(() => {
    const el = ref.current;
    if (!el) return undefined;
    const press = pressTracker();
    let swallow = false;
    const down = (ev) => {
      press.down(ev.clientX, ev.clientY, ev.button, Boolean(ev.target.closest?.('button, input, select, a, [role="button"]')));
    };
    const drag = (ev) => {
      const d = press.move(ev.clientX, ev.clientY);
      if (!d) return;
      if (d.first) {
        el.classList.add('dragging');
        el.setPointerCapture?.(ev.pointerId);
      }
      move.current(d.dx, d.dy);
    };
    const up = (ev) => {
      if (press.up().dragged) {
        el.classList.remove('dragging');
        if (el.hasPointerCapture?.(ev.pointerId)) el.releasePointerCapture(ev.pointerId);
        swallow = true;
        setTimeout(() => { swallow = false; }, 0);
      }
    };
    const click = (ev) => {
      if (!swallow) return;
      swallow = false;
      ev.stopPropagation();
      ev.preventDefault();
    };
    el.addEventListener('pointerdown', down);
    el.addEventListener('pointermove', drag);
    el.addEventListener('pointerup', up);
    el.addEventListener('pointercancel', up);
    el.addEventListener('click', click, true);
    return () => {
      el.removeEventListener('pointerdown', down);
      el.removeEventListener('pointermove', drag);
      el.removeEventListener('pointerup', up);
      el.removeEventListener('pointercancel', up);
      el.removeEventListener('click', click, true);
    };
  }, [ref]);
}

// The window with every step of the variant: its number, ends, label, kind and frames, a search over them, the
// keys ↑ ↓ Enter and Esc; choosing a step goes to it.
function StepPicker({ ix, steps, frames, current, onPick, onClose }) {
  const [query, setQuery] = useState('');
  const kindWord = (s) => STEP_KIND[s.k || 'call']?.() || '';
  const rows = filterSteps(steps, frames, query, (id) => longName(ix, id), kindWord);
  const [active, setActive] = useState(() => Math.max(0, rows.findIndex((s) => s.n === current)));
  const list = useRef(null);
  const typed = useRef(false);
  useEffect(() => {
    if (typed.current) setActive(0);
    typed.current = true;
  }, [query]);
  useEffect(() => {
    list.current?.querySelector('[data-active="true"]')?.scrollIntoView({ block: 'nearest' });
  }, [active]);
  const keys = (ev) => {
    if (ev.key === 'ArrowDown') setActive((a) => Math.min(a + 1, rows.length - 1));
    else if (ev.key === 'ArrowUp') setActive((a) => Math.max(a - 1, 0));
    else if (ev.key === 'Enter') { if (rows[active]) onPick(rows[active].n); }
    else if (ev.key === 'Escape') onClose();
    else return;
    ev.preventDefault();
    ev.stopPropagation();
  };
  return (
    <div className="scm-picker-back" onMouseDown={(ev) => { if (ev.target === ev.currentTarget) onClose(); }}>
      <div className="scm-picker scm-step-picker" role="dialog" aria-modal="true" aria-label={t('All the steps')} onKeyDown={keys}>
        <label className="scm-picker-search">
          <Search size={15} aria-hidden="true" />
          <input autoFocus value={query} onChange={(ev) => setQuery(ev.target.value)} placeholder={t('Search the steps…')}
            aria-label={t('Search the steps…')} />
          <kbd>Esc</kbd>
        </label>
        <ol ref={list} className="scm-picker-list scm-step-list">
          {rows.map((s, at) => (
            <li key={s.n}>
              <button type="button" data-active={at === active} aria-current={s.n === current ? 'step' : undefined}
                className={s.err ? 'err' : ''} onMouseEnter={() => setActive(at)} onClick={() => onPick(s.n)}>
                <i>{s.n}</i>
                <span className="scm-step-ends">{shortName(ix, s.a)} → {shortName(ix, s.b)}</span>
                <span className="scm-step-label">{s.l}</span>
                <span className="scm-step-tags">
                  <span className={'scm-tag scm-tag-' + (s.k || 'call')}>{kindWord(s)}</span>
                  {framesOf(frames, s.n).map((f, i) => (
                    <span key={i} className="scm-tag scm-tag-frame" title={f.c}>{frameName(f)}{f.c ? ' [' + f.c + ']' : ''}</span>
                  ))}
                  {s.err && <span className="scm-tag scm-tag-err">{s.err}</span>}
                </span>
              </button>
            </li>
          ))}
          {!rows.length && <li className="muted scm-picker-none">{t('No step matches.')}</li>}
        </ol>
        <p className="scm-picker-help">{t('↑ ↓ to move, Enter to go to the step, K opens this window')}</p>
      </div>
    </div>
  );
}

function Segmented({ label, items, value, onChange }) {
  return (
    <div className="scm-segmented" role="group" aria-label={label}>
      {items.map((item) => (
        <button key={item.id} type="button" aria-pressed={item.id === value} className={item.id === value ? 'on' : ''}
          aria-disabled={item.disabled || undefined} title={item.title}
          onClick={() => item.id !== value && !item.disabled && onChange(item.id)}>{item.label}</button>
      ))}
    </div>
  );
}

// The C4 canvas. Without a scenario it draws the relations of all of them; with one, the steps of the variant as
// numbered arrows, the current one stressed, and dims what the variant does not touch.
function MapCanvas({ ix, lay, level, at, sc, steps, current, scenarios, opened, picked, surroundings, setSurroundings, onStep, onElement,
  onToggle, onSystem, onClear, holdView, full, setFull, draft = null }) {
  const margin = 40;
  const vb = { x: lay.x - margin, y: lay.y - margin, w: lay.w + margin * 2, h: lay.h + margin * 2 };
  const lit = useMemo(() => (sc ? touched(ix, steps, at) : null), [ix, sc, steps, lay]); // eslint-disable-line react-hooks/exhaustive-deps
  const arrows = useMemo(() => (sc ? mapArrows(steps, at) : null), [sc, steps, lay]); // eslint-disable-line react-hooks/exhaustive-deps
  // Without a scenario: only the general relations, between persons, external systems, systems and containers, on
  // every level (C4); a part's relations are its container's. The element under the pointer or chosen stresses its
  // own. The lines part to part are a chosen scenario's.
  const [hover, setHover] = useState(null);
  // with a task's draft the relations it adds and removes are marked (the removed ones drawn as ghosts)
  const links = useMemo(() => (sc ? [] : draft ? draftLinks(levelLinks(draft.baseIx, draft.baseScenarios, at), levelLinks(ix, scenarios, at))
    : levelLinks(ix, scenarios, at)), [sc, scenarios, lay, draft]); // eslint-disable-line react-hooks/exhaustive-deps
  // A chosen relation stresses itself and its ends, unless the pointer is over an element.
  const linkOn = sc ? null : pickedLink(picked);
  const focusRaw = sc ? null : hover || (linkOn ? null : picked);
  const focusEl = focusRaw ? ix.elements.get(focusRaw) : null;
  const focus = focusEl && (focusEl.kind === 'comp' || focusEl.kind === 'table') ? focusEl.parent : focusRaw;
  const focused = useMemo(() => (focus ? new Set(focusLinks(ix, links, focus).map((l) => l.a + '>' + l.b))
    : new Set(linkOn ? [linkOn] : [])), [ix, links, focus, linkOn]);
  const stress = focus || linkOn;
  const near = useMemo(() => {
    if (!focus && !linkOn) return null;
    const out = new Set(focus ? pathOf(ix, focusRaw) : []);
    if (focus) for (const id of pathOf(ix, focus)) out.add(id);
    for (const l of links) {
      if (!focused.has(l.a + '>' + l.b)) continue;
      for (const end of [l.a, l.b]) for (const id of pathOf(ix, end)) out.add(id);
    }
    // what is inside a stressed container stays lit too
    for (const [id, e] of ix.elements) if (e.parent && out.has(e.parent) && e.kind !== 'cont') out.add(id);
    return out;
  }, [ix, focus, focusRaw, focused, links, linkOn]);
  const errors = useMemo(() => new Set(steps.filter((s) => s.err).map((s) => s.n)), [steps]);
  // A step in words, for the marks' tips: its number, its ends and its label.
  const describe = (n) => {
    const s = steps.find((x) => x.n === n);
    return s ? n + '. ' + longName(ix, s.a) + ' → ' + longName(ix, s.b) + ': ' + s.l : String(n);
  };
  const curA = current ? at(current.a) : null;
  const curB = current ? at(current.b) : null;
  const order = [...lay.boxes.values()].sort((a, b) => depth(ix, a.id) - depth(ix, b.id));
  // The view: by default the map fits the canvas, but never so small that its texts cannot be read; the wheel zooms
  // round the pointer (a pinch too), a drag moves the map, the buttons zoom round the middle or fit the whole map.
  const box = useRef(null);
  const [room, setRoom] = useState({ w: 900, h: 600 });
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return undefined;
    const measure = () => {
      // When a click opened the panel the canvas narrows, but what was under the pointer stays there.
      if (holdView?.current) {
        holdView.current = false;
        setView((old) => old || live.current);
      }
      setRoom({ w: Math.max(el.clientWidth, 100), h: Math.max(el.clientHeight, 100) });
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    return () => watch.disconnect();
  }, []);
  const [view, setView] = useState(null); // null: the default view
  // Without a scenario the whole map fits the window (not below 38 %); a scenario keeps its texts readable.
  const auto = fitView(vb, room, sc ? 0.66 : 0.38);
  const v = view || auto;
  const live = useRef(auto);
  live.current = auto;
  useEffect(() => {
    const el = box.current;
    if (!el) return undefined;
    const onWheel = (ev) => {
      ev.preventDefault();
      const r = el.getBoundingClientRect();
      const factor = wheelFactor(ev);
      setView((old) => zoomAt(old || live.current, factor, ev.clientX - r.left, ev.clientY - r.top));
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, []);
  useDrag(box, (dx, dy) => setView((old) => panBy(old || live.current, dx, dy)));
  const zoomBy = (factor) => setView((old) => zoomAt(old || live.current, factor, room.w / 2, room.h / 2));
  // The lines: each leaves and enters by the side facing the other end, in level and upright runs round the boxes
  // between them; the labels and the numbers of the steps sit where they cover no box and no other label.
  const keyOf = (l) => l.a + '>' + l.b;
  const routes = useMemo(() => routeLinks(ix, lay, (arrows ? arrows.pairs : links).map((l) => ({ key: keyOf(l), a: l.a, b: l.b }))),
    [ix, lay, arrows, links]);
  // Where two lines cross, the level one jumps the other on a small bridge.
  const hops = useMemo(() => {
    const out = new Map();
    for (const [key, i, x] of crossingsOf(routes)) {
      if (!out.has(key)) out.set(key, []);
      out.get(key).push([i, x]);
    }
    return out;
  }, [routes]);
  const labels = useMemo(() => {
    if (arrows) {
      const sizes = new Map(arrows.pairs.map((pr) => [keyOf(pr), { w: badgeRow(pr.steps, null).width, h: 22 }]));
      return placeLabels(ix, lay, routes, sizes, { on: true });
    }
    const sizes = new Map(links.map((l) => [keyOf(l), textBox(linkLabel(l))]));
    return placeLabels(ix, lay, routes, sizes);
  }, [ix, lay, routes, arrows, links]); // eslint-disable-line react-hooks/exhaustive-deps
  // The current step's arrow comes into view when it is off the canvas; a map in view does not move.
  useEffect(() => {
    if (!current) return;
    const pair = arrows?.pairs.find((p) => p.steps.some((s) => s.n === current.n));
    const pts = pair ? routes.get(keyOf(pair)) : null;
    const one = lay.boxes.get(at(current.a));
    let rect = one ? { x: one.x, y: one.y, w: one.w, h: one.h } : null;
    if (pts) {
      const xs = pts.map((p) => p[0]);
      const ys = pts.map((p) => p[1]);
      rect = { x: Math.min(...xs), y: Math.min(...ys), w: Math.max(...xs) - Math.min(...xs), h: Math.max(...ys) - Math.min(...ys) };
    }
    if (!rect) return;
    setView((old) => {
      const from = old || live.current;
      const next = revealView(from, rect, room, 30, vb);
      return next === from ? old : next;
    });
  }, [current?.n, sc?.id]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div className="scm-canvas-wrap">
      <div className="scm-zoom" role="group" aria-label={t('Zoom')}>
        {sc && (
          <button type="button" className={'btn small scm-all' + (surroundings ? ' on' : '')} aria-pressed={surroundings}
            onClick={() => setSurroundings(!surroundings)} title={t('Also the elements the scenario does not pass, dimmed')}>
            {t('Surroundings')}
          </button>
        )}
        <button type="button" className="btn small" aria-pressed={full} onClick={() => setFull(!full)}
          aria-label={full ? t('Leave full screen') : t('Full screen')} title={(full ? t('Leave full screen') : t('Full screen')) + ' (F)'}>
          {full ? <Minimize2 size={14} /> : <Expand size={14} />}
        </button>
        <button type="button" className="btn small" aria-label={t('Zoom out')} title={t('Zoom out') + ' · ' + Math.round(v.s * 100) + ' %'}
          disabled={v.s <= SCALE.min} onClick={() => zoomBy(1 / 1.25)}><Minus size={14} /></button>
        <button type="button" className="btn small" aria-label={t('Fit to the window')} title={t('Fit to the window')}
          onClick={() => setView(fitView(vb, room))}><Maximize2 size={14} /></button>
        <button type="button" className="btn small" aria-label={t('Zoom in')} title={t('Zoom in') + ' · ' + Math.round(v.s * 100) + ' %'}
          disabled={v.s >= SCALE.max} onClick={() => zoomBy(1.25)}><Plus size={14} /></button>
      </div>
      <div className="scm-canvas" ref={box}>
        <svg className="scm-map" onClick={() => picked && onClear()} viewBox={`${v.x} ${v.y} ${room.w / v.s} ${room.h / v.s}`} width={room.w} height={room.h}
          role="img" aria-label={t('C4 map')}>
          <defs>
            <marker id="scm-head" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M0 0L10 5L0 10z" className="scm-head" />
            </marker>
            <marker id="scm-head-on" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M0 0L10 5L0 10z" className="scm-head-on" />
            </marker>
          </defs>
          {order.map((b) => (
            <Box key={b.id} ix={ix} box={b} lay={lay} dim={(lit && !lit.has(b.id)) || (near && !near.has(b.id))} picked={picked === b.id}
              onHover={sc ? undefined : setHover}
              open={opened.containers.has(b.id) || opened.parts.has(b.id)}
              end={b.id === curA || b.id === curB} level={level} onElement={onElement} onToggle={onToggle} onSystem={onSystem}
              mark={draft?.marks.get(b.id)} />
          ))}
          {links.map((l) => routes.has(keyOf(l)) && (
            <Link key={'l' + keyOf(l)} link={l} pts={routes.get(keyOf(l))} hops={hops.get(keyOf(l))}
              faint={Boolean(stress) && !focused.has(keyOf(l))} strong={focused.has(keyOf(l))}
              picked={linkOn === keyOf(l)} onPick={(ev) => onElement(linkPick(l.a, l.b), ev)}
              label={stress && !focused.has(keyOf(l)) ? null : labels.get(keyOf(l))} />
          ))}
          {arrows?.pairs.map((pair) => {
            const pts = routes.get(keyOf(pair));
            if (!pts) return null;
            const spot = labels.get(keyOf(pair));
            const on = pair.steps.some((s) => s.n === current?.n);
            const forward = pair.steps.some((s) => s.from === pair.a);
            const backward = pair.steps.some((s) => s.from === pair.b);
            const head = on ? 'url(#scm-head-on)' : 'url(#scm-head)';
            const curForward = on && current && at(current.a) === pair.a;
            return (
              <g key={pair.a + '>' + pair.b} className={'scm-arrow' + (on ? ' on' : '')}>
                <path d={svgPath(pts, 8, hops.get(keyOf(pair)))}
                  markerEnd={(on ? curForward : forward) ? head : undefined}
                  markerStart={(on ? !curForward : backward) ? head : undefined}
                  strokeDasharray={on && current.k === 'ret' ? '6 4' : undefined} />
                {/* a wide line nobody sees takes the clicks: each click goes to the next step along the arrow */}
                <path className="scm-hit" d={svgPath(pts, 8)}
                  onClick={(ev) => { ev.stopPropagation(); onStep(arrowStep(pair, current?.n)); }}>
                  <title>{tn('{count} step', '{count} steps', pair.steps.length) + ': ' + pair.steps.map((x) => x.n).join(', ')}</title>
                </path>
                <Badges steps={pair.steps} x={spot.x + spot.w / 2} y={spot.y + spot.h / 2} current={current?.n}
                  errors={errors} onStep={onStep} describe={describe} picked={picked === groupPick(keyOf(pair))}
                  onGroup={(ev) => onElement(groupPick(keyOf(pair)), ev)} />
              </g>
            );
          })}
          {arrows && [...arrows.self].map(([id, numbers]) => {
            const b = lay.boxes.get(id);
            return (
              <Badges key={'self-' + id} steps={numbers.map((n) => ({ n }))} x={b.x + b.w - 12} y={b.y - 2} current={current?.n}
                errors={errors} onStep={onStep} describe={describe} align="end" max={badgeMax(ix, lay, id)} picked={picked === groupPick(id)}
                onGroup={(ev) => onElement(groupPick(id), ev)} />
            );
          })}
        </svg>
      </div>
    </div>
  );
}

const depth = (ix, id) => {
  const e = ix.elements.get(id);
  return e?.kind === 'system' ? 0 : isCode(e?.kind) ? 3 : e?.kind === 'comp' || e?.kind === 'table' ? 2 : 1;
};

// The size of a relation's label.
const textBox = (text) => ({ w: Math.round(text.length * 5.9 + 6), h: 14 });
const linkLabel = (link) => {
  const words = { http: 'HTTP', sql: 'SQL', async: t('async'), call: t('calls') };
  return linkKinds(link).map((k) => words[k]).join(' · ');
};

// The numbered marks of the steps on one arrow or inside one box, as many as fit, the current one always among them,
// and one more mark of the same shape for those that do not ('+9'). A number goes to its step; the '+n' mark shows
// the steps in the panel. Each mark's tip names its steps.
function Badges({ steps, x, y, current, errors, onStep, onGroup, describe, picked = false, max, align = 'middle' }) {
  const row = badgeRow(steps, current, { max });
  const r = 10;
  const step = r * 2 + 3;
  const x0 = align === 'end' ? x - row.width : x - row.width / 2;
  const pill = row.pill;
  const w = pill ? pillWidth(pill.label) : 0;
  return (
    <g className="scm-badges">
      {row.shown.map((n, i) => (
        <g key={n} className={'scm-badge' + (n === current ? ' on' : '') + (errors.has(n) ? ' err' : '')}
          transform={`translate(${x0 + r + i * step} ${y})`} onClick={(ev) => { ev.stopPropagation(); onStep(n, ev); }}
          role="button" tabIndex={-1} aria-label={t('Step {n}', { n })}>
          <title>{describe(n)}</title>
          <circle r={r} />
          <text dy="4" textAnchor="middle">{n}</text>
        </g>
      ))}
      {pill && (
        <g className={'scm-badge scm-pill' + (pill.on ? ' on' : '') + (picked ? ' picked' : '')}
          transform={`translate(${x0 + row.shown.length * step} ${y})`} onClick={(ev) => { ev.stopPropagation(); onGroup(ev); }}
          role="button" tabIndex={-1} aria-label={tn('{count} step', '{count} steps', pill.ns.length)}>
          <title>{pill.ns.map(describe).join('\n')}</title>
          <rect x="0" y={-r} width={w} height={r * 2} rx={r} />
          <text x={w / 2} dy="4" textAnchor="middle">{pill.label}</text>
        </g>
      )}
    </g>
  );
}

// One relation without a scenario: a line with arrowheads where calls go, a bridge where it jumps another line, and
// a label of what passes it where placeLabels found room for it.
function Link({ link, pts, hops, label, faint = false, strong = false, picked = false, onPick }) {
  const text = linkLabel(link);
  return (
    <g className={'scm-link' + (faint ? ' faint' : '') + (strong ? ' strong' : '') + (picked ? ' picked' : '') + (link.d ? ' d-' + link.d : '')}
      onClick={(ev) => { ev.stopPropagation(); onPick(ev); }}>
      <title>{text + ' · ' + tn('{count} scenario', '{count} scenarios', link.scenarios.length)}</title>
      <path d={svgPath(pts, 8, hops)} markerEnd={link.forward ? 'url(#scm-head)' : undefined}
        markerStart={link.backward ? 'url(#scm-head)' : undefined} />
      <path className="scm-hit" d={svgPath(pts, 8)} />
      {label && <text x={label.x + label.w / 2} y={label.y + label.h - 3} textAnchor="middle">{text}</text>}
    </g>
  );
}

// The sign of a change a task's draft makes on an element of the map, beside its colour.
const MARK_SIGN = { added: '+', removed: '−', changed: '~', inside: '•' };
const MARK_TIP = {
  added: () => t('Added by the task'), removed: () => t('Removed by the task'), changed: () => t('Changed by the task'),
  inside: () => t('The task changes something inside'),
};

function Box({ ix, box, dim, picked, open, end, level, onElement, onToggle, onSystem, onHover, mark }) {
  const e = ix.elements.get(box.id);
  if (!e) return null;
  const cls = ['scm-box', 'scm-' + e.kind, e.store ? 'scm-store' : '', dim ? 'dim' : '', picked ? 'picked' : '', end ? 'end' : '',
    open && e.kind !== 'system' ? 'open' : '', mark ? 'd-' + mark : ''].filter(Boolean).join(' ');
  const sign = mark && (
    <g className={'scm-dsign d-' + mark} transform={`translate(${box.x + box.w - 9} ${box.y - 9})`}>
      <title>{MARK_TIP[mark]()}</title>
      <circle r="9" />
      <text y="4" textAnchor="middle">{MARK_SIGN[mark]}</text>
    </g>
  );
  if (e.kind === 'system' && box.open) {
    return (
      <g className={'scm-boundary' + (dim ? ' dim' : '') + (mark ? ' d-' + mark : '')}>
        <rect x={box.x} y={box.y} width={box.w} height={box.h} rx="14" />
        <text x={box.x + 14} y={box.y + 21} className="scm-boundary-name">{e.n} <tspan>[{KIND.system()}]</tspan></text>
        {sign}
      </g>
    );
  }
  const small = e.kind === 'comp' || e.kind === 'table';
  const pad = small ? 9 : 14;
  const kindText = e.kind === 'cont' || small ? (e.tech ? KIND[e.kind]() + ': ' + e.tech : KIND[e.kind]()) : KIND[e.kind]();
  // only a container opens in place; the code inside a component is the view Logic's
  const canOpen = e.kind === 'cont' && e.children.length > 0;
  const lines = open || small ? [] : wrap(e.d, box.w - pad * 2, 11.5, e.kind === 'system' ? 3 : 2);
  return (
    <g className={cls} onClick={(ev) => { ev.stopPropagation(); onElement(box.id, ev); }}
      onMouseEnter={onHover ? (ev) => { ev.stopPropagation(); onHover(box.id); } : undefined}
      onMouseLeave={onHover ? () => onHover((h) => (h === box.id ? null : h)) : undefined}
      onDoubleClick={(ev) => { ev.stopPropagation(); if (canOpen) onToggle(box.id); else if (e.kind === 'system') onSystem(); }}>
      <title>{e.n + ' · ' + KIND[e.kind]() + (canOpen ? ' · ' + t('double-click opens or closes it') : '')}</title>
      <rect x={box.x} y={box.y} width={box.w} height={box.h} rx={e.kind === 'person' ? 22 : small ? 7 : 10} />
      {e.store && !small && <path className="scm-cap" d={`M${box.x} ${box.y + 12} q${box.w / 2} 16 ${box.w} 0`} />}
      {e.kind === 'table' && <line className="scm-cap" x1={box.x} x2={box.x + box.w} y1={box.y + 18} y2={box.y + 18} />}
      <text x={box.x + pad} y={box.y + (small ? (e.kind === 'table' ? 13 : 20) : e.store ? 32 : 24)} className="scm-name">
        {wrap(e.n, box.w - pad * 2 - (canOpen ? 22 : 0), small ? 12 : 14, 1)[0]}
      </text>
      <text x={box.x + pad} y={box.y + (small ? (e.kind === 'table' ? 33 : 38) : e.store ? 48 : 40)} className="scm-kind">
        {wrap(e.kind === 'table' ? e.sql || kindText : kindText, box.w - pad * 2, 10.5, 1)[0]}
      </text>
      {lines.map((l, i) => (
        <text key={i} x={box.x + pad} y={box.y + (e.store ? 68 : 62) + i * 15} className="scm-desc">{l}</text>
      ))}
      {canOpen && (
        <g className="scm-open" role="button" aria-label={(open ? t('Close') : t('Open')) + ' · ' + e.n}
          transform={`translate(${box.x + box.w - 26} ${box.y + 8})`}
          onClick={(ev) => { ev.stopPropagation(); onToggle(box.id); }}>
          <rect width="18" height="18" rx="4" />
          <path d={open ? 'M5 9h8' : 'M5 9h8M9 5v8'} />
        </g>
      )}
      {!open && canOpen && (
        <text x={box.x + box.w - pad} y={box.y + box.h - 9} textAnchor="end" className="scm-count">
          {tn('{count} part', '{count} parts', e.children.length)}
        </text>
      )}
      {sign}
    </g>
  );
}

// The run of the steps under the map: every step of the variant in order, the current one stressed.
// The run of the steps under the map: every step of the variant in order, the current one stressed. Folded, it keeps
// one line with the current step and the button that unfolds it.
function StepRun({ ix, steps, current, onStep, open, onOpen }) {
  const list = useRef(null);
  useEffect(() => {
    const el = list.current?.querySelector('[aria-current="step"]');
    const box = list.current;
    if (el && box && (el.offsetTop < box.scrollTop || el.offsetTop + el.offsetHeight > box.scrollTop + box.clientHeight)) {
      box.scrollTop = el.offsetTop - box.clientHeight / 3;
    }
  }, [current, steps, open]);
  const now = steps[current - 1];
  return (
    <div className={'scm-run-box' + (open ? '' : ' folded')}>
      <button type="button" className="scm-run-toggle" aria-expanded={open} onClick={() => onOpen(!open)}>
        {open ? <ChevronDown size={14} aria-hidden="true" /> : <ChevronUp size={14} aria-hidden="true" />}
        <span>{t('Steps')} <b>{steps.length}</b></span>
        {!open && now && <span className="scm-run-now">{now.n}. {shortName(ix, now.a)} → {shortName(ix, now.b)}: {now.l}</span>}
      </button>
      {open && (
        <ol className="scm-run" ref={list} aria-label={t('Steps')}>
          {steps.map((s) => (
            <li key={s.n}>
              <button type="button" aria-current={s.n === current ? 'step' : undefined} className={s.err ? 'err' : ''}
                onClick={() => onStep(s.n)}>
                <i>{s.n}</i>
                <span className="scm-run-ends">{shortName(ix, s.a)} → {shortName(ix, s.b)}</span>
                <span className="scm-run-label">{s.l}</span>
              </button>
            </li>
          ))}
        </ol>
      )}
    </div>
  );
}

const shortName = (ix, id) => ix.elements.get(id)?.n || id;
const longName = (ix, id) => pathOf(ix, id).filter((p) => ix.elements.get(p)?.kind !== 'system').map((p) => ix.elements.get(p).n).join(' › ') || id;

// The steps of a variant as a sequence: a lane for every element they touch on the current level.
function SequenceCanvas({ ix, steps, frames, at, current, onStep, onElement, picked, marks = null, elementMarks = null }) {
  const lanes = lanesOf(ix, steps, at);
  const LW = 150;
  const ROW = 40;
  const TOP = 18;
  const HEAD = 60;
  const x = new Map(lanes.map((id, i) => [id, LW / 2 + i * LW]));
  const width = Math.max(lanes.length * LW, 320);
  const height = TOP + steps.length * ROW + 24;
  const row = (n) => TOP + (n - 1) * ROW + ROW / 2 + 6;
  const ref = useRef(null);
  // The wheel scrolls; ctrl and the wheel (or a pinch) zoom round the pointer; a drag moves the diagram.
  const [z, setZ] = useState(1);
  const anchor = useRef(null);
  useEffect(() => {
    const el = ref.current;
    if (!el) return undefined;
    const onWheel = (ev) => {
      if (!ev.ctrlKey && !ev.metaKey) return;
      ev.preventDefault();
      const r = el.getBoundingClientRect();
      const factor = wheelFactor(ev);
      setZ((old) => {
        const next = Math.min(2.5, Math.max(0.4, old * factor));
        anchor.current = { px: ev.clientX - r.left, py: ev.clientY - r.top, ratio: next / old };
        return next;
      });
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, []);
  useLayoutEffect(() => {
    const el = ref.current;
    const a = anchor.current;
    if (!el || !a) return;
    anchor.current = null;
    el.scrollLeft = (el.scrollLeft + a.px) * a.ratio - a.px;
    el.scrollTop = (el.scrollTop + a.py) * a.ratio - a.py;
  }, [z]);
  useDrag(ref, (dx, dy) => {
    ref.current.scrollLeft -= dx;
    ref.current.scrollTop -= dy;
  });
  // The current step comes into view when it is off the visible part, across and down; one in view stays put.
  useEffect(() => {
    const el = ref.current;
    const s = steps[current - 1];
    if (!el || !s) return;
    const y = (HEAD + row(s.n)) * z;
    if (y < el.scrollTop + (HEAD + ROW) * z || y > el.scrollTop + el.clientHeight - ROW * z) el.scrollTop = y - el.clientHeight / 3;
    const xs = [x.get(at(s.a)), x.get(at(s.b))].filter((v) => v !== undefined).map((v) => v * z);
    const left = Math.min(...xs) - 70 * z;
    const right = Math.max(...xs) + 70 * z;
    if (left < el.scrollLeft || right > el.scrollLeft + el.clientWidth) {
      el.scrollLeft = right - left > el.clientWidth ? left : left - (el.clientWidth - (right - left)) / 2;
    }
  }, [current, steps]); // eslint-disable-line react-hooks/exhaustive-deps
  return (
    <div className="scm-seq-wrap" ref={ref}>
      {/* the heads of the lanes stay at the top while the steps scroll under them */}
      <div className="scm-seq-head" style={{ width: width * z }}>
        <svg width={width * z} height={HEAD * z} viewBox={`0 0 ${width} ${HEAD}`} aria-hidden="true">
          {lanes.map((id) => {
            const e = ix.elements.get(id);
            return (
              <g key={id} className={'scm-lane scm-' + e.kind + (picked === id ? ' picked' : '') + (elementMarks?.get(id) ? ' d-' + elementMarks.get(id) : '')}
                onClick={(ev) => onElement(id, ev)}>
                <title>{longName(ix, id)}</title>
                <rect x={x.get(id) - LW / 2 + 6} y={6} width={LW - 12} height={48} rx={e.kind === 'person' ? 16 : 8} />
                <text x={x.get(id)} y={27} textAnchor="middle" className="scm-name">{wrap(e.n, LW - 24, 12.5, 1)[0]}</text>
                <text x={x.get(id)} y={43} textAnchor="middle" className="scm-kind">{KIND[e.kind]()}</text>
              </g>
            );
          })}
        </svg>
      </div>
      <svg className="scm-seq" width={width * z} height={height * z} viewBox={`0 0 ${width} ${height}`} role="img"
        aria-label={t('Sequence diagram')}>
        <defs>
          <marker id="scm-seq-fill" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto-start-reverse">
            <path d="M0 0L10 5L0 10z" className="scm-seq-headfill" />
          </marker>
          <marker id="scm-seq-open" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="8" markerHeight="8" orient="auto-start-reverse">
            <path d="M0 0L10 5L0 10" className="scm-seq-headopen" />
          </marker>
        </defs>
        {steps.map((s) => (
          <rect key={'bg' + s.n} className={'scm-seq-row' + (s.n === current ? ' on' : '')} x="0" y={row(s.n) - ROW / 2 - 4}
            width={width} height={ROW} onClick={(ev) => onStep(s.n, ev)} />
        ))}
        {lanes.map((id) => (
          <line key={id} className="scm-lifeline" x1={x.get(id)} x2={x.get(id)} y1={0} y2={height - 8} />
        ))}
        {frames.map((f, i) => {
          const inside = steps.filter((s) => s.n >= f.a && s.n <= f.b);
          const xs = inside.flatMap((s) => [x.get(at(s.a)), x.get(at(s.b))]).filter((v) => v !== undefined);
          const left = Math.min(...xs) - 64 + f.depth * 7;
          const right = Math.max(...xs) + 64 - f.depth * 7;
          const top = row(f.a) - ROW / 2 - 2 + f.depth * 4;
          const bottom = row(f.b) + ROW / 2 - 8 - f.depth * 4;
          const name = frameName(f);
          return (
            <g key={'f' + i} className={'scm-frame scm-frame-' + f.t}>
              <rect x={left} y={top} width={right - left} height={bottom - top} rx="4" />
              <path d={`M${left} ${top}h${name.length * 7 + 14}v10l-6 6h${-(name.length * 7 + 8)}z`} />
              <text x={left + 5} y={top + 12}>{name}</text>
              {f.c && <text className="scm-frame-c" x={left + name.length * 7 + 20} y={top + 12}>[{f.c}]</text>}
            </g>
          );
        })}
        {steps.map((s) => {
          const a = at(s.a);
          const b = at(s.b);
          const xa = x.get(a);
          const xb = x.get(b);
          const y = row(s.n);
          const on = s.n === current;
          const cls = 'scm-msg scm-msg-' + (s.k || 'call') + (on ? ' on' : '') + (s.err ? ' err' : '') + (marks?.get(s.n) ? ' d-' + marks.get(s.n) : '');
          const marker = s.k === 'call' || !s.k ? 'url(#scm-seq-fill)' : 'url(#scm-seq-open)';
          if (a === b || s.k === 'self') {
            return (
              <g key={s.n} className={cls} onClick={(ev) => onStep(s.n, ev)}>
                <path d={`M${xa} ${y - 8}h34v16h-32`} markerEnd={marker} />
                <circle className="scm-msg-n" cx={xa - 14} cy={y} r="9" />
                <text className="scm-msg-nt" x={xa - 14} y={y + 4} textAnchor="middle">{s.n}</text>
                <text className="scm-msg-l" x={xa + 40} y={y + 4}>{s.l}</text>
              </g>
            );
          }
          const dir = xb > xa ? 1 : -1;
          return (
            <g key={s.n} className={cls} onClick={(ev) => onStep(s.n, ev)}>
              <line x1={xa} x2={xb - dir * 2} y1={y} y2={y} markerEnd={marker} />
              <circle className="scm-msg-n" cx={xa + dir * 12} cy={y} r="9" />
              <text className="scm-msg-nt" x={xa + dir * 12} y={y + 4} textAnchor="middle">{s.n}</text>
              <text className="scm-msg-l" x={(xa + xb) / 2 + dir * 10} y={y - 6} textAnchor="middle">
                {wrap(s.l, Math.max(Math.abs(xb - xa) - 16, 170), 11.5, 1)[0]}
              </text>
            </g>
          );
        })}
      </svg>
    </div>
  );
}

function Pinned({ tasks, anchors, openTask }) {
  const list = tasksAt(tasks, anchors);
  return (
    <section className="scm-sec">
      <h4>{t('Tasks')} <b>{list.length}</b></h4>
      {list.length ? (
        <ul className="scm-tasks">
          {list.map((task) => (
            <li key={task.id}>
              <button type="button" className="linklike" onClick={() => openTask?.(task.id)}>
                <span className="scm-task-id">{task.id}</span> {task.label}
              </button>
              <span className="muted"> · {task.status}</span>
            </li>
          ))}
        </ul>
      ) : <p className="muted">{t('No task is pinned here.')}</p>}
    </section>
  );
}

// The work on an element of the model, as the panel of the old System view had it: the assumptions of its service,
// the tasks pinned to its address (a component or table has none of its own: its service's), a form that pins a new
// task there, and the history of the element. also: more anchors whose tasks are listed (the ends of a step).
function ElementWork({ work, address, assumptions = [], also = [] }) {
  const [form, setForm] = useState(null);
  useEffect(() => setForm(null), [address]);
  const anchor = 'unit:' + address;
  const submit = async (ev) => {
    ev.preventDefault();
    const f = form;
    if (![f.label, f.goal, f.scope, f.criteria].every((v) => v.trim())) {
      setForm({ ...f, error: t('A task needs a title, a goal, a scope and an acceptance criterion.') });
      return;
    }
    const description = '**' + t('Goal.') + '** ' + f.goal.trim() + '\n\n**' + t('Scope.') + '** ' + f.scope.trim();
    const ok = await work.createTask({ label: f.label.trim(), anchors: [anchor], description, criteria: f.criteria.trim() });
    if (ok !== false) setForm(null);
  };
  const field = (key, label, Tag = 'textarea') => (
    <label>{label}<Tag value={form[key]} onChange={(ev) => setForm({ ...form, [key]: ev.target.value })} required /></label>
  );
  return (
    <>
      {assumptions.length > 0 && (
        <section className="scm-sec">
          <h4>{t('Assumptions')} <b>{assumptions.length}</b></h4>
          <ul className="scm-assumptions">
            {assumptions.map((a, i) => (
              <li key={a?.id || i}>{a?.id ? <span className="scm-task-id">{a.id}</span> : null} {typeof a === 'string' ? a : a?.t}</li>
            ))}
          </ul>
        </section>
      )}
      <Pinned tasks={work.tasks} anchors={[anchor, ...also]} openTask={work.openTask} />
      {work.createTask && (
        <section className="scm-sec">
          {form ? (
            <form className="sys-form" onSubmit={submit}>
              {field('label', t('Title'), 'input')}
              {field('goal', t('Goal'))}
              {field('scope', t('Scope'))}
              {field('criteria', t('Acceptance criterion'))}
              {form.error && <div className="sys-err">{form.error}</div>}
              <div className="sys-row">
                <button type="submit" className="btn primary small" disabled={work.busy}>{t('Save')}</button>
                <button type="button" className="btn small" onClick={() => setForm(null)}>{t('Cancel')}</button>
              </div>
            </form>
          ) : (
            <button type="button" className="btn small" disabled={work.busy}
              onClick={() => setForm({ label: '', goal: '', scope: '', criteria: '' })}>{t('Pin a task')}</button>
          )}
        </section>
      )}
      <details className="scm-sec">
        <summary>{t('History of the element')}</summary>
        <ElementHistory pid={work.pid} address={address} revision={work.revision} />
      </details>
    </>
  );
}

function Code({ title, text }) {
  if (!text) return null;
  return (
    <section className="scm-sec">
      <h4>{title}</h4>
      <pre className="scm-code">{text}</pre>
    </section>
  );
}

function CodeOf({ ix, id }) {
  const e = ix.elements.get(id);
  if (!e) return null;
  const rows = [[t('File'), e.file && e.line ? e.file + ':' + e.line : e.file], [t('Interface'), e.api], [t('Columns'), e.sql],
    [t('Test'), e.test]].filter(([, v]) => v);
  return (
    <section className="scm-sec">
      <h4>{longName(ix, id)} <small className="muted">{kindName(e)}</small></h4>
      {rows.length ? (
        <dl className="scm-dl">
          {rows.map(([k, v]) => <React.Fragment key={k}><dt>{k}</dt><dd><code>{v}</code></dd></React.Fragment>)}
        </dl>
      ) : <p className="muted">{t('The model names no code for this element.')}</p>}
    </section>
  );
}

// The method a step's end names (af or bf, 'Class.method'), with its signature and line where the model gives them.
function methodText(ix, id, f) {
  if (!f) return '';
  const e = ix.elements.get(id);
  const name = String(f).split('.').slice(1).join('.') || String(f);
  const m = e?.kind === 'code' ? e.m.find((x) => x.n === name) : null;
  const cls = e?.kind === 'code' && e.ck !== 'func' ? e.n + '.' : '';
  return m ? cls + (m.sig || m.n) + (m.line ? '  :' + m.line : '') : String(f);
}

function StepPanel({ ix, sc, step, count, frames, tab, tasks, openTask, onElement, work }) {
  const inFrames = frames.filter((f) => step.n >= f.a && step.n <= f.b);
  const end = (id) => (
    <button type="button" className="linklike" onClick={() => onElement(id)}>{longName(ix, id)}</button>
  );
  if (tab === 'code') {
    return (
      <>
        <Code title="HTTP" text={step.http} />
        <Code title="SQL" text={step.sql} />
        <CodeOf ix={ix} id={step.a} />
        {step.b !== step.a && <CodeOf ix={ix} id={step.b} />}
        {step.test && <Code title={t('Test')} text={step.test} />}
      </>
    );
  }
  return (
    <>
      <p className="scm-eyebrow">{t('Step {n} of {count}', { n: step.n, count })} · {STEP_KIND[step.k || 'call']()}</p>
      <h3 className="scm-panel-title">{step.l}</h3>
      <p className="scm-ends">{end(step.a)} <span aria-hidden="true">→</span> {end(step.b)}</p>
      {(step.af || step.bf) && (
        <p className="scm-methods-line">
          <code>{methodText(ix, step.a, step.af) || '…'}</code> <span aria-hidden="true">→</span> <code>{methodText(ix, step.b, step.bf) || '…'}</code>
        </p>
      )}
      {step.err && <p className="scm-err-chip">{t('Error branch: {name}', { name: step.err })}</p>}
      {step.d && <p>{step.d}</p>}
      {inFrames.length > 0 && (
        <p className="muted">{inFrames.map((f) => frameName(f) + (f.c ? ' [' + f.c + ']' : '')).join(' · ')}</p>
      )}
      <Code title="HTTP" text={step.http} />
      <Code title="SQL" text={step.sql} />
      <section className="scm-sec">
        <h4>{t('Scenario')}</h4>
        <p><b>{sc.n}</b>{sc.d ? ' · ' + sc.d : ''}</p>
      </section>
      <ElementWork work={work} address={'w-' + sc.id} also={[anchorOf(ix, step.a), anchorOf(ix, step.b)]} />
    </>
  );
}

function ElementPanel({ ix, id, level, tab, scenarios, tasks, onScenario, openTask, onClose, back, work }) {
  const e = ix.elements.get(id);
  if (!e) return null;
  if (tab === 'code') {
    return (
      <>
        <CodeOf ix={ix} id={id} />
        {e.children.filter((c) => (level === 'code' || !isCode(ix.elements.get(c).kind)) && (ix.elements.get(c).file || ix.elements.get(c).sql)).map((c) => <CodeOf key={c} ix={ix} id={c} />)}
      </>
    );
  }
  const using = scenariosAt(ix, scenarios, id);
  return (
    <>
      {back && <button type="button" className="btn small scm-back" onClick={onClose}><ChevronLeft size={14} /> {t('Back to the step')}</button>}
      <p className="scm-eyebrow">{kindName(e)}{e.tech ? ' · ' + e.tech : ''}</p>
      <h3 className="scm-panel-title">{e.n}</h3>
      {pathOf(ix, id).length > 1 && <p className="muted">{pathOf(ix, id).slice(0, -1).map((p) => ix.elements.get(p).n).join(' › ')}</p>}
      {e.d && <p>{e.d}</p>}
      {e.kind === 'code' && e.m.length > 0 && (
        <section className="scm-sec">
          <h4>{t('Methods')} <b>{e.m.length}</b></h4>
          <ul className="scm-methods">
            {e.m.map((m) => <li key={m.n}><code>{m.sig || m.n}</code>{m.line ? <span className="muted"> · {t('line {n}', { n: m.line })}</span> : null}</li>)}
          </ul>
        </section>
      )}
      {e.kind === 'col' && (
        <p><code>{e.t}</code>{e.pk ? ' · ' + t('Primary key') : ''}{e.fk ? ' · ' + t('Foreign key to {target}', { target: e.fk }) : ''}</p>
      )}
      {e.children.length > 0 && (level === 'code' || (e.kind !== 'comp' && e.kind !== 'table')) && (
        <section className="scm-sec">
          <h4>{e.kind === 'system' ? t('Containers') : e.kind === 'cont' ? t('Components and tables') : e.kind === 'table' ? t('Columns')
            : t('Code')} <b>{e.children.length}</b></h4>
          <p className="muted">{e.children.map((c) => ix.elements.get(c).n).join(', ')}</p>
        </section>
      )}
      {e.kind === 'comp' && !e.children.length && level === 'code' && (
        <p className="muted">{t('No code details: the model does not describe the inside of this component.')}</p>
      )}
      <section className="scm-sec">
        <h4>{t('Scenarios through it')} <b>{using.length}</b></h4>
        {using.length ? (
          <ul className="scm-tasks">
            {using.map((s) => <li key={s.id}><button type="button" className="linklike" onClick={() => onScenario(s.id)}>{s.n}</button></li>)}
          </ul>
        ) : <p className="muted">{t('No scenario passes it.')}</p>}
      </section>
      {e.kind === 'system' ? null : <ElementWork work={work} address={'u-' + e.service}
        assumptions={(work.units?.services || []).find((s) => s.id === e.service)?.as} />}
    </>
  );
}

// A group of steps chosen by its mark: the steps inside a box or between two boxes that the map does not draw one by
// one; a step goes to it, and the button opens the boxes so the map draws them.
function StepsPanel({ ix, gkey, steps, offMap, current, onStep, onExpand }) {
  const name = (id) => ix.elements.get(id)?.n || id;
  const inside = ix.elements.has(gkey);
  const [a, b] = inside ? [gkey, gkey] : gkey.split('>');
  return (
    <>
      <p className="scm-eyebrow">{tn('{count} step', '{count} steps', steps.length)}</p>
      <h3 className="scm-panel-title">
        {inside ? t('Steps inside: {name}', { name: name(a) }) : t('Steps on this connection: {a} ↔ {b}', { a: name(a), b: name(b) })}
      </h3>
      {onExpand && (
        <button type="button" className="btn small scm-expand" onClick={onExpand}>{t('Expand to see them on the map')}</button>
      )}
      {offMap.size > 0 ? (
        <>
          <h4 className="scm-group-head">{t('Not on the map')} <b>{offMap.size}</b></h4>
          <StepList ix={ix} steps={steps.filter((s) => offMap.has(s.n))} current={current} onStep={onStep} />
          <h4 className="scm-group-head">{t('On the map')} <b>{steps.length - offMap.size}</b></h4>
          <StepList ix={ix} steps={steps.filter((s) => !offMap.has(s.n))} current={current} onStep={onStep} />
        </>
      ) : <StepList ix={ix} steps={steps} current={current} onStep={onStep} />}
    </>
  );
}

// Steps as a list: number, ends, label and kind; a step goes to it.
function StepList({ ix, steps, current, onStep }) {
  return (
    <ol className="scm-group-steps">
      {steps.map((s) => (
        <li key={s.n}>
          <button type="button" className={s.err ? 'err' : ''} aria-current={s.n === current ? 'step' : undefined} onClick={() => onStep(s.n)}>
            <b>{s.n}</b>
            <span>
              <span className="scm-group-ends">{longName(ix, s.a)} → {longName(ix, s.b)}</span>
              <span className="scm-group-label">{s.l}</span>
            </span>
            <span className={'scm-tag scm-tag-' + (s.k || 'call')}>{STEP_KIND[s.k || 'call']?.() || ''}</span>
          </button>
        </li>
      ))}
    </ol>
  );
}

// A relation chosen on the map without a scenario: its two ends, what passes it and the scenarios along it.
function LinkPanel({ ix, link, scenarios, onScenario, onElement }) {
  const a = ix.elements.get(link.a);
  const b = ix.elements.get(link.b);
  if (!a || !b) return null;
  const arrow = link.forward && link.backward ? '↔' : link.backward ? '←' : '→';
  const along = scenarios.filter((s) => link.scenarios.includes(s.id));
  const end = (id, e) => <button type="button" className="linklike" onClick={() => onElement(id)}>{e.n}</button>;
  return (
    <>
      <p className="scm-eyebrow">{t('Relation')} · {linkLabel(link)}</p>
      <h3 className="scm-panel-title">{a.n} {arrow} {b.n}</h3>
      <p>{end(link.a, a)} <span className="muted">({KIND[a.kind]()})</span> {arrow} {end(link.b, b)} <span className="muted">({KIND[b.kind]()})</span></p>
      <section className="scm-sec">
        <h4>{t('Scenarios through it')} <b>{along.length}</b></h4>
        <ul className="scm-tasks">
          {along.map((s) => <li key={s.id}><button type="button" className="linklike" onClick={() => onScenario(s.id)}>{s.n}</button></li>)}
        </ul>
      </section>
    </>
  );
}

function SystemPanel({ ix, scenarios, units }) {
  const n = (kind) => [...ix.elements.values()].filter((e) => e.kind === kind).length;
  return (
    <>
      <h3 className="scm-panel-title">{units?.project?.n || t('Whole system')}</h3>
      {units?.project?.d && <p>{units.project.d}</p>}
      <dl className="scm-dl">
        <dt>{t('People')}</dt><dd>{n('person')}</dd>
        <dt>{t('External systems')}</dt><dd>{n('ext')}</dd>
        <dt>{t('Containers')}</dt><dd>{n('cont')}</dd>
        <dt>{t('Components and tables')}</dt><dd>{n('comp') + n('table')}</dd>
        <dt>{t('Scenarios')}</dt><dd>{scenarios.length}</dd>
      </dl>
      <p className="muted">{t('Choose a scenario above (S) to see its steps on the map. Double-click a container to open it in place; point at an element to see its connections.')}</p>
    </>
  );
}


// The view Logic: the activity of a scenario in the code (src/scenarioLogic.mjs), from top to bottom, a lane for each
// class or function, beside the code line by line. The current step lights its nodes, the variant its path (an error
// branch in red), the rest is dimmed; a click on a node or on its line of code shows it in the panel.
export const pickedLogic = (picked) => (typeof picked === 'string' && picked.startsWith('logic:') ? picked.slice(6) : null);
const LOGIC_KIND = {
  act: () => t('Action'), call: () => t('Call'), if: () => t('Decision'), merge: () => t('Merge'), fork: () => t('Fork'),
  join: () => t('Join'), end: () => t('End'), frame: () => t('Region'), start: () => t('Start'),
};
const clip = (text, n) => (text.length > n ? text.slice(0, n - 1) + '…' : text);
const DIFF_WORD = {
  added: () => t('Added'), removed: () => t('Removed'), changed: () => t('Changed'), moved: () => t('Moved to another line'),
};
// The fields of a node of the logic, in the panel of a change.
const FIELD_NAMES = {
  t: () => t('Kind'), in: () => t('Lane'), l: () => t('Label'), c: () => t('Condition'), to: () => t('Calls'),
  k: () => t('End'), v: () => t('Error branch'), s: () => t('Steps'), code: () => t('Code'), join: () => t('Join'),
  br: () => t('Branch'),
};
const fieldText = (v) => (v === undefined || v === null || v === '' ? '—' : Array.isArray(v) ? v.join(', ') : typeof v === 'object' ? JSON.stringify(v) : String(v));

// The logic of a scenario from a source (GET /api/projects/{id}/units/logic): {data, loading, error}. Read for the plan
// too, for the sources the view can switch to.
const TASKS_SOURCE = { kind: 'tasks', tasks: [] };

// The repositories and commits the panel links a node's line to: the source's own and those it is compared with. The
// changes of one task are its branch's lines; of several, main's tree with each task's lines in that task's sources.
function panelSources(source, data, tasks) {
  if (source.kind === 'plan') return { sources: data?.sources, baseSources: data?.sources }; // the plan over main
  if (source.kind !== 'tasks') return { sources: data?.sources, baseSources: data?.base?.sources };
  const bySource = new Map((tasks?.tasks || []).map((x) => [String(x.task_id), x.sources || []]));
  const one = source.tasks.length === 1 ? bySource.get(source.tasks[0]) : null;
  return { sources: one || tasks?.sources, baseSources: tasks?.sources, taskSources: bySource };
}

function useLogicSource(pid, scenario, source) {
  const [state, setState] = useState({ data: null, loading: false, error: '' });
  const query = scenario ? sourceQuery(scenario, source) : '';
  useEffect(() => {
    if (!pid || !query) return undefined;
    let current = true;
    setState((old) => ({ data: old.key === query ? old.data : null, loading: true, error: '', key: query }));
    api('/api/projects/' + encodeURIComponent(pid) + '/units/logic?' + query).then(
      (data) => current && setState({ data, loading: false, error: '', key: query }),
      (err) => current && setState({ data: null, loading: false, error: String(err?.message || err), key: query }),
    );
    return () => { current = false; };
  }, [pid, query]);
  // until the answer for this scenario and source comes, nothing of the one before
  return state.key === query ? state : { data: null, loading: Boolean(query), error: '' };
}

const DIFF_NAMES = {
  added: (n) => tn('{count} added', '{count} added', n),
  removed: (n) => tn('{count} removed', '{count} removed', n),
  changed: (n) => tn('{count} changed', '{count} changed', n),
  moved: (n) => tn('{count} moved to another line', '{count} moved to another line', n),
};
const DIFF_SIGN = { added: '+', removed: '−', changed: '~', moved: '↕' };
const short = (sha) => (sha ? String(sha).slice(0, 7) : '');

// One repository the logic was read from: repo · ref · commit, the branch of the task stressed.
function SourceChip({ s }) {
  const url = commitURL(s);
  return (
    <span className={'scm-src-chip' + (s.task_branch ? ' scm-src-branch' : '')} title={s.task_branch ? t('The branch of the task') : t('The main branch')}>
      <GitBranch size={12} aria-hidden="true" />
      <span>{s.repo}</span>
      <b>{s.ref}</b>
      {s.commit && (url
        ? <a href={url} target="_blank" rel="noreferrer"><GitCommitHorizontal size={12} aria-hidden="true" /><code>{short(s.commit)}</code></a>
        : <code>{short(s.commit)}</code>)}
    </span>
  );
}

// Above the map and the sequence: the tasks whose drafts change the System (TEN-72). The chosen one lays its draft over
// the System, with the counts of what it adds, changes and removes; the decision is in the task's window.
function TaskDraftBar({ byTask, chosen, overlay, steps, loading, onChoose, openTask, tasks }) {
  const labelOf = (id) => (tasks || []).find((x) => String(x.id) === id)?.label || '';
  const task = (tasks || []).find((x) => String(x.id) === chosen);
  const c = overlay?.counts;
  const chosenDraft = byTask.find((x) => x.task_id === chosen)?.draft || null;
  return (
    <div className="scm-src" role="region" aria-label={t('Changes of a task')}>
      <div className="scm-src-row">
        <label className="scm-tdraft">
          <span>{t('Changes of a task')}</span>
          <select value={chosen} onChange={(ev) => onChoose(ev.target.value)}>
            <option value="">{t('None: the System as it is')}</option>
            {byTask.map((x) => (
              <option key={x.task_id} value={x.task_id}>{x.task_id} · {labelOf(x.task_id) || x.draft.reason} ({shortId(x.draft.id)}){draftStage(x.draft).approved ? ' · ' + t('Planned') : ' · ' + t('Planned · to decide')}</option>
            ))}
          </select>
        </label>
        {chosenDraft && <StageChip stage={draftStage(chosenDraft)} />}
        {loading && <span className="muted">{t('Loading…')}</span>}
        {c && ['added', 'removed', 'changed'].map((k) => (
          <span key={k} className={'sys-chg d-' + k + (c[k] ? '' : ' zero')}>{DIFF_SIGN[k]} {DIFF_NAMES[k](c[k])}</span>
        ))}
        {steps && (steps.marks.size > 0 || steps.removed > 0) && (
          <span className="muted">{t('Steps: {added} added or changed, {removed} removed', { added: steps.marks.size, removed: steps.removed })}</span>
        )}
        {task && openTask && (
          <button type="button" className="linklike" onClick={() => openTask(task.id)}>{t('Open the task and decide')}</button>
        )}
      </div>
    </div>
  );
}

// Above the logic of main's code: the tasks that change the scenario, by their titles with their counts, the chosen
// ones laid over the code (TEN-72), and one line on the plan, which differs from the code only where a task plans
// what the code does not have yet, with a button that lays it over the code. The repositories, branches and commits
// are in the details, not in the way.
// The ref of main the view Code reads (the first source of main's logic), 'main' when it says none.
const mainRefOf = (tasksData) => (tasksData?.data?.sources || []).map((s) => s.ref).find(Boolean) || 'main';

export function LogicSourceBar({ pid, source, fetched, tasksData, taskCounts = new Map(), planLine = null, diff, lay, onSource, onPick, picked, taskView = '', onTaskView = () => {}, openTask = null }) {
  const data = fetched.data;
  const all = tasksData?.data?.tasks || [];
  const chosen = source.kind === 'tasks' ? source.tasks : [];
  const setTasks = (next) => onSource(next.length ? { kind: 'tasks', tasks: next } : { kind: 'main' });
  // The changes in the order of the diagram, for ‹ and ›; lines that only moved are not walked.
  const changes = lay && diff ? lay.nodes.filter((n) => (n.src?._d && n.src._d !== 'moved') || n.src?._adds) : [];
  const at = changes.findIndex((n) => n.id === picked);
  const step = (by) => {
    if (!changes.length) return;
    const next = at < 0 ? (by > 0 ? 0 : changes.length - 1) : (at + by + changes.length) % changes.length;
    onPick(changes[next].id);
  };
  const p = data?.proposal;
  const shownSources = source.kind === 'tasks' ? tasksData?.data?.sources || [] : data?.sources || [];
  const chosenTasks = all.filter((x) => chosen.includes(String(x.task_id)));
  const both = chosenTasks.length === 1 && taskStage(chosenTasks[0]).both ? chosenTasks[0] : null;
  return (
    <div className="scm-src" role="region" aria-label={t('Source of the logic')}>
      <div className="scm-src-row">
        <TaskPicker tasks={all} counts={taskCounts} chosen={chosen} loading={tasksData?.loading} onChange={setTasks} openTask={openTask} />
        {source.kind === 'draft' && p && (
          <a className="scm-src-draft" href={'/?' + new URLSearchParams({ project: pid, proposal: p.id })}>
            {t('Draft, version {version}', { version: p.version })} <ExternalLink size={12} aria-hidden="true" />
          </a>
        )}
        {chosenTasks.map((x) => (
          <React.Fragment key={x.task_id}>
            <StageChip task={x} />
            {openTask && <OpenTask id={String(x.task_id)} openTask={openTask} named={chosenTasks.length > 1} />}
          </React.Fragment>
        ))}
        {both && (
          <span className="seg scm-tview" role="group" aria-label={t('What of {task} to show', { task: both.task_id })}>
            {[['plan', t('Plan')], ['', t('Code')], ['diff', t('Difference')]].map(([v, label]) => (
              <button key={v || 'code'} type="button" className={'btn small' + (taskView === v ? ' on' : '')}
                aria-pressed={taskView === v} onClick={() => onTaskView(v)}>{label}</button>
            ))}
          </span>
        )}
        {fetched.loading && <span className="muted">{t('Loading…')}</span>}
      </div>
      {planLine && <PlanLine line={planLine} shown={source.kind === 'plan'} onSource={onSource}
        pinned={all.filter((x) => x.plan_logic && (x.plan_proposal?.status || 'approved') === 'approved')}
        mainRef={(data?.sources || []).map((s) => s.ref).find(Boolean) || 'main'} />}
      {diff && (
        <div className="scm-src-row scm-src-diff">
          <span className="scm-src-label">
            {source.kind === 'tasks' ? (both && taskView === 'diff' ? t('The code of the branch {branch} against the plan of {task}', { task: both.task_id, branch: taskStage(both).branch || '?' })
              : both && taskView === 'plan' ? t('What the plan of {task} changes', { task: both.task_id })
              : chosenTasks.length === 1 && chosenTasks[0].kind === 'plan' ? t('What the plan of {task} changes', { task: chosenTasks[0].task_id })
              : chosenTasks.length === 1 && taskStage(chosenTasks[0]).branch
                ? t('The code of the branch {branch} against {ref}', { branch: taskStage(chosenTasks[0]).branch, ref: mainRefOf(tasksData) })
                : t('Changes of {tasks} over the code of {ref}', { tasks: chosen.join(', '), ref: mainRefOf(tasksData) }))
              : source.kind === 'plan' ? t('The plan over the code') : t('Compared with the plan')}
          </span>
          {['added', 'removed', 'changed'].map((k) => (
            <span key={k} className={'sys-chg d-' + k + (diff.counts[k] ? '' : ' zero')}>
              <span aria-hidden="true">{DIFF_SIGN[k]} </span>{DIFF_NAMES[k](diff.counts[k])}
            </span>
          ))}
          {diff.conflicts > 0 && (
            <span className="sys-chg d-conflict" title={t('Nodes that more than one chosen task changes')}>
              ⚠ {tn('{count} node changed by several tasks', '{count} nodes changed by several tasks', diff.conflicts)}
            </span>
          )}
          {changes.length > 0 ? (
            <span className="scm-src-walk">
              <button type="button" className="btn small" onClick={() => step(-1)} aria-label={t('Previous change')} title={t('Previous change')}>
                <ChevronUp size={14} />
              </button>
              <span>{at < 0 ? '–' : at + 1}/{changes.length}</span>
              <button type="button" className="btn small" onClick={() => step(1)} aria-label={t('Next change')} title={t('Next change')}>
                <ChevronDown size={14} />
              </button>
            </span>
          ) : <span className="muted">{t('No node added, removed or changed.')}</span>}
        </div>
      )}
      {(shownSources.length > 0 || chosenTasks.length > 0) && (
        <details className="scm-src-details">
          <summary>{t('Code: repositories and commits')}</summary>
          {shownSources.length > 1 && (
            <p className="muted scm-src-note">
              {tn('The scenario runs through the code of {count} repository.', 'The scenario runs through the code of {count} repositories.', shownSources.length)}
            </p>
          )}
          <div className="scm-src-row">
            <span className="scm-src-label">{source.kind === 'draft' ? t('Draft') : t('Code from:')}</span>
            {shownSources.map((s) => <SourceChip key={s.repo} s={s} />)}
          </div>
          {chosenTasks.map((x) => (
            <div key={x.task_id} className="scm-src-row">
              <span className="scm-src-label">{t('Code from ({task}):', { task: x.task_id })}</span>
              {(x.sources || []).map((s) => <SourceChip key={s.repo} s={s} />)}
            </div>
          ))}
        </details>
      )}
    </div>
  );
}

// The one line on the plan above main's code: the scenario is only planned, the plan differs from the code (with its
// counts), or the code matches it; the button lays the plan over the code and takes it away.
// The plan of the System holds the approved plans of open tasks (TEN-72), so the line names them, with a link that
// shows the task's plan, and says the code is main's.
function PlanLine({ line, shown, onSource, pinned = [], mainRef = 'main' }) {
  const counts = line.counts;
  const differs = counts && hasChanges(counts);
  const ids = pinned.map((x) => String(x.task_id));
  const what = ids.length
    ? <>{tn('The approved plan of the task', 'The approved plans of the tasks', ids.length)}{' '}
      {ids.map((id, i) => (
        <React.Fragment key={id}>{i > 0 && ', '}
          <button type="button" className="linklike" title={t('Show the plan of {task}', { task: id })}
            onClick={() => onSource({ kind: 'tasks', tasks: [id] }, ids.length === 1 ? 'plan' : '')}>{id}</button>
        </React.Fragment>
      ))}</>
    : t('The plan of the System');
  const toggle = (
    <button type="button" className="linklike" onClick={() => onSource({ kind: shown ? 'main' : 'plan' })}>
      {shown ? t('Hide the plan') : t('Show the plan')}
    </button>
  );
  if (!line.planned) return null;
  return (
    <div className="scm-src-row muted scm-src-plan">
      {!line.inCode ? <span>{t('Not in the code yet: this scenario is only planned.')}</span>
        : differs ? <span>{what}{' '}{t('differs from the code of {ref}: {counts}.', { ref: mainRef, counts: ['added', 'removed', 'changed'].filter((k) => counts[k]).map((k) => DIFF_NAMES[k](counts[k])).join(', ') })}</span>
        : <span>{t('The code matches the plan.')}</span>}
      {(differs || !line.inCode || shown) && toggle}
    </div>
  );
}

// The tasks that change the scenario, by their titles with their counts against the code: one or several are chosen
// and laid over it. Nothing is chosen at first.
// Opens the window of a task from the view Code (TEN-72): the picker and the line above the diagram lead to it.
function OpenTask({ id, openTask, named = true }) {
  return (
    <button type="button" className="btn small scm-open-task" title={t('Open the task {task}', { task: id })}
      aria-label={t('Open the task {task}', { task: id })}
      onClick={(ev) => { ev.preventDefault(); ev.stopPropagation(); openTask(id); }}>
      <SquareArrowOutUpRight size={13} aria-hidden="true" />{named ? ' ' + id : ' ' + t('Open the task')}
    </button>
  );
}

function TaskPicker({ tasks, counts, chosen, loading, onChange, openTask = null }) {
  const [open, setOpen] = useState(false);
  const ref = useRef(null);
  useEffect(() => {
    if (!open) return undefined;
    const away = (ev) => { if (ref.current && !ref.current.contains(ev.target)) setOpen(false); };
    const key = (ev) => { if (ev.key === 'Escape') setOpen(false); };
    document.addEventListener('mousedown', away);
    document.addEventListener('keydown', key);
    return () => { document.removeEventListener('mousedown', away); document.removeEventListener('keydown', key); };
  }, [open]);
  const toggle = (id) => onChange(chosen.includes(id) ? chosen.filter((x) => x !== id) : [...chosen, id]);
  return (
    <div className="scm-tpick" ref={ref}>
      <button type="button" className={'btn small' + (chosen.length ? ' on' : '')} aria-expanded={open} aria-haspopup="true"
        disabled={!tasks.length && !chosen.length} onClick={() => setOpen((v) => !v)}
        title={tasks.length ? t('Choose the tasks whose changes to show') : loading ? t('Loading…') : t('No task changes this scenario')}>
        {t('Changed by tasks ({count})', { count: tasks.length })}
        {chosen.length > 0 && <b> · {chosen.join(', ')}</b>}
        <ChevronDown size={13} aria-hidden="true" />
      </button>
      {open && (
        <div className="scm-tpick-list" role="group" aria-label={t('Tasks that change the scenario')}>
          {pickerRows(tasks).map((row) => {
            if (row.parent) {
              const p = row.parent;
              const all = p.tasks.every((id) => chosen.includes(id));
              const some = !all && p.tasks.some((id) => chosen.includes(id));
              return (
                <label key={'p:' + p.id} className="scm-tpick-row scm-tpick-parent" title={t('Chooses all its subtasks')}>
                  <input type="checkbox" checked={all}
                    ref={(el) => { if (el) el.indeterminate = some; }} onChange={() => onChange(toggleParent(chosen, p))} />
                  <span className="scm-tpick-name"><b>{p.id}</b> {p.label}</span>
                  <span className="muted">{tn('{count} subtask', '{count} subtasks', p.tasks.length)}</span>
                </label>
              );
            }
            const x = row.task;
            const id = String(x.task_id);
            const c = counts.get(id);
            return (
              <label key={id} className={'scm-tpick-row' + (row.sub ? ' scm-tpick-sub' : '')}>
                <input type="checkbox" checked={chosen.includes(id)} onChange={() => toggle(id)} />
                {openTask ? (
                  <button type="button" className="linklike scm-tpick-name" title={t('Open the task {task}', { task: id })}
                    onClick={(ev) => { ev.preventDefault(); setOpen(false); openTask(id); }}><b>{id}</b> {x.label}</button>
                ) : <span className="scm-tpick-name"><b>{id}</b> {x.label}</span>}
                {c && ['added', 'removed', 'changed'].filter((k) => c[k]).map((k) => (
                  <span key={k} className={'sys-chg d-' + k}>{DIFF_SIGN[k]}{c[k]}</span>
                ))}
                {!x.logic && <span className="muted">{t('no logic yet')}</span>}
                {x.logic && <StageChip task={x} />}
                {openTask && (
                  <button type="button" className="btn small icon scm-open-task" title={t('Open the task {task}', { task: id })}
                    aria-label={t('Open the task {task}', { task: id })}
                    onClick={(ev) => { ev.preventDefault(); setOpen(false); openTask(id); }}>
                    <SquareArrowOutUpRight size={13} aria-hidden="true" />
                  </button>
                )}
              </label>
            );
          })}
          {chosen.length > 0 && <button type="button" className="linklike" onClick={() => onChange([])}>{t('Show no task')}</button>}
        </div>
      )}
    </div>
  );
}

export function LogicCanvas({ ix, lay, sc, variant, current, picked, onNode, onElement, onClear, holdView, full, setFull, multi = false }) {
  const marks = useMemo(() => logicMarks(lay, variant, current?.i ?? null), [lay, variant, current?.i]);
  const [hover, setHover] = useState(null);
  const chosen = pickedLogic(picked);
  const margin = 30;
  const vb = { x: -margin, y: -margin, w: lay.w + margin * 2, h: lay.h + margin * 2 };
  const box = useRef(null);
  const [room, setRoom] = useState({ w: 900, h: 600 });
  const [view, setView] = useState(null);
  useLayoutEffect(() => {
    const el = box.current;
    if (!el) return undefined;
    const measure = () => {
      if (holdView?.current) {
        holdView.current = false;
        setView((old) => old || live.current);
      }
      setRoom({ w: Math.max(el.clientWidth, 100), h: Math.max(el.clientHeight, 100) });
    };
    measure();
    const watch = new ResizeObserver(measure);
    watch.observe(el);
    return () => watch.disconnect();
  }, []);
  // By default the diagram fills the width of the canvas from its top, but its texts stay readable.
  const s = Math.min(1, Math.max(0.6, room.w / vb.w));
  const auto = { s, x: vb.x, y: vb.y };
  const v = view || auto;
  const live = useRef(auto);
  live.current = auto;
  useEffect(() => {
    const el = box.current;
    if (!el) return undefined;
    const onWheel = (ev) => {
      ev.preventDefault();
      const r = el.getBoundingClientRect();
      setView((old) => zoomAt(old || live.current, wheelFactor(ev), ev.clientX - r.left, ev.clientY - r.top));
    };
    el.addEventListener('wheel', onWheel, { passive: false });
    return () => el.removeEventListener('wheel', onWheel);
  }, []);
  useDrag(box, (dx, dy) => setView((old) => panBy(old || live.current, dx, dy)));
  const zoomBy = (factor) => setView((old) => zoomAt(old || live.current, factor, room.w / 2, room.h / 2));
  // The nodes of the current step come into view.
  useEffect(() => {
    const lit = lay.nodes.filter((n) => marks.on.has(n.id));
    if (!lit.length) return;
    const x0 = Math.min(...lit.map((n) => n.x - n.w / 2));
    const y0 = Math.min(...lit.map((n) => n.y));
    const x1 = Math.max(...lit.map((n) => n.x + n.w / 2));
    const y1 = Math.max(...lit.map((n) => n.y + n.h));
    setView((old) => {
      const from = old || live.current;
      const next = revealView(from, { x: x0, y: y0, w: x1 - x0, h: y1 - y0 }, room, 40, vb);
      if (next === from) return old;
      // the code beside stays in view when the nodes fit with it
      return x1 + 40 / from.s <= vb.x + room.w / from.s ? { ...next, x: vb.x } : next;
    });
  }, [current?.i, sc.id, variant]); // eslint-disable-line react-hooks/exhaustive-deps
  // A node chosen from outside the canvas (the walk through the changes) comes into view.
  useEffect(() => {
    const n = chosen && lay.nodes.find((x) => x.id === chosen);
    if (!n) return;
    setView((old) => {
      const from = old || live.current;
      const next = revealView(from, { x: n.x - n.w / 2, y: n.y, w: n.w, h: n.h }, room, 60, vb);
      return next === from ? old : next;
    });
  }, [chosen]); // eslint-disable-line react-hooks/exhaustive-deps
  const byId = new Map(lay.nodes.map((n) => [n.id, n]));
  const markOf = (id) => byId.get(id)?.src?._d || null;
  const cls = (n) => ['scm-ln', 'scm-ln-' + n.kind, n.src?._d ? 'd-' + n.src._d : '', marks.path.has(n.id) ? '' : 'dim', marks.err.has(n.id) ? 'err' : '',
    marks.on.has(n.id) ? 'now' : '', chosen === n.id ? 'picked' : '', hover === n.id ? 'hover' : '',
    n.kind === 'end' && n.src.k === 'err' ? 'bad' : '', n.src?._conflict ? 'conflict' : '', n.src?._adds ? 'adds' : ''].filter(Boolean).join(' ');
  const pick = (n) => (ev) => { ev.stopPropagation(); onNode('logic:' + n.id, ev); };
  const bands = lay.nodes.filter((n) => n.kind !== 'start' && n.kind !== 'frame' && (marks.on.has(n.id) || chosen === n.id || hover === n.id));
  return (
    <div className="scm-canvas-wrap">
      <div className="scm-zoom" role="group" aria-label={t('Zoom')}>
        <button type="button" className="btn small" aria-pressed={full} onClick={() => setFull(!full)}
          aria-label={full ? t('Leave full screen') : t('Full screen')} title={(full ? t('Leave full screen') : t('Full screen')) + ' (F)'}>
          {full ? <Minimize2 size={14} /> : <Expand size={14} />}
        </button>
        <button type="button" className="btn small" aria-label={t('Zoom out')} title={t('Zoom out') + ' · ' + Math.round(v.s * 100) + ' %'}
          disabled={v.s <= SCALE.min} onClick={() => zoomBy(1 / 1.25)}><Minus size={14} /></button>
        <button type="button" className="btn small" aria-label={t('Fit to the window')} title={t('Fit to the window')}
          onClick={() => setView(fitView(vb, room))}><Maximize2 size={14} /></button>
        <button type="button" className="btn small" aria-label={t('Zoom in')} title={t('Zoom in') + ' · ' + Math.round(v.s * 100) + ' %'}
          disabled={v.s >= SCALE.max} onClick={() => zoomBy(1.25)}><Plus size={14} /></button>
      </div>
      <div className="scm-canvas" ref={box}>
        <svg className="scm-map scm-logic" onClick={() => picked && onClear()} viewBox={`${v.x} ${v.y} ${room.w / v.s} ${room.h / v.s}`}
          width={room.w} height={room.h} role="img" aria-label={t('Logic of the scenario in the code')}>
          <defs>
            <marker id="scm-lhead" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M0 0L10 5L0 10z" className="scm-head" />
            </marker>
            <marker id="scm-lhead-err" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
              <path d="M0 0L10 5L0 10z" className="scm-head-err" />
            </marker>
          </defs>
          <g className="scm-lanes">
            <rect className="scm-codecol" x={0} y={0} width={CODE_W} height={lay.h} rx={8} />
            <text className="scm-lane-name" x={14} y={24}>{t('Code, line by line')}</text>
            {lay.lanes.map((l, i) => {
              const e = ix.elements.get(l.el);
              const parent = e?.parent ? ix.elements.get(e.parent) : null;
              return (
                <g key={l.id || i} className={'scm-swim' + (i % 2 ? ' odd' : '') + (l.d ? ' d-' + l.d : '')}>
                  <rect x={l.x} y={0} width={l.w} height={lay.h} />
                  <g className="scm-swim-head" onClick={(ev) => { ev.stopPropagation(); if (e) onElement(l.el, ev); }}>
                    <rect x={l.x} y={0} width={l.w} height={lay.head} />
                    <text className="scm-lane-name" x={l.x + 12} y={24}>{clip(l.n, Math.floor(l.w / 8))}</text>
                    <text className="scm-lane-kind" x={l.x + 12} y={42}>
                      {e ? '«' + kindName(e).toLowerCase() + '»' + (parent ? ' · ' + parent.n : '') : ''}
                    </text>
                  </g>
                </g>
              );
            })}
          </g>
          {bands.map((n) => <rect key={'b' + n.id} className={'scm-band' + (marks.on.has(n.id) ? ' now' : '')} x={0} y={n.y - 6} width={lay.w} height={n.h + 12} />)}
          <g className="scm-codelines">
            {lay.code.map((c) => {
              const n = byId.get(c.node);
              return (
                <g key={c.node} className={'scm-codeline' + (n.src?._d ? ' d-' + n.src._d : '') + (marks.path.has(n.id) ? '' : ' dim') + (marks.err.has(n.id) ? ' err' : '')
                  + (marks.on.has(n.id) ? ' now' : '') + (chosen === n.id ? ' picked' : '')}
                  onClick={pick(n)} onMouseEnter={() => setHover(n.id)} onMouseLeave={() => setHover(null)}>
                  {c.fileHead && c.file && <text className="scm-codefile" x={14} y={c.y - n.h / 2 - 8}>{c.file}</text>}
                  <rect className="scm-hit" x={4} y={c.y - 11} width={CODE_W - 8} height={22} />
                  <text className="scm-codeno" x={52} y={c.y + 4} textAnchor="end">{c.line ?? ''}</text>
                  <text className="scm-codetext" x={62} y={c.y + 4}>{clip(c.code || '', 58)}</text>
                  <title>{(c.file ? c.file + (c.line ? ':' + c.line : '') + '\n' : '') + (c.code || '')}</title>
                </g>
              );
            })}
          </g>
          {lay.frames.map((f) => (
            <g key={f.head} className={'scm-lframe scm-lframe-' + f.kind + (marks.path.has(f.head) ? '' : ' dim')}>
              <rect x={f.x} y={f.y} width={f.w} height={f.h} rx={6} />
              <path d={`M${f.x} ${f.y + 18}H${f.x + Math.min(f.w, f.c.length * 6.2 + 60)}l8 -8V${f.y}`} />
              <text x={f.x + 8} y={f.y + 13}>{f.kind === 'loop' ? 'loop [' + f.c + ']' : f.c}</text>
            </g>
          ))}
          <g className="scm-ledges">
            {lay.edges.map((e, i) => {
              const on = marks.path.has(e.from) && marks.path.has(e.to);
              const err = marks.err.has(e.to);
              const ends = [markOf(e.from), markOf(e.to)];
              const d = ends.includes('removed') ? ' d-removed' : ends.includes('added') ? ' d-added' : '';
              return (
                <g key={i} className={'scm-ledge' + (on ? '' : ' dim') + (err ? ' err' : '') + d}>
                  <path d={svgPath(e.pts, 6)} markerEnd={err ? 'url(#scm-lhead-err)' : 'url(#scm-lhead)'} />
                  {e.g && <text x={e.guard[0]} y={e.guard[1]} textAnchor={e.guard[2]}>[{e.g}]</text>}
                </g>
              );
            })}
          </g>
          {lay.nodes.map((n) => <LogicNode key={n.id} n={n} cls={cls(n)} onPick={pick(n)} onHover={setHover} />)}
          {lay.nodes.filter((n) => n.src?._d && n.src._d !== 'moved' && n.w > 0 && n.kind !== 'start').map((n) => (
            <g key={'d' + n.id} className={'scm-dmark d-' + n.src._d} aria-hidden="true">
              <circle cx={n.x - n.w / 2} cy={n.y} r={9} />
              <text x={n.x - n.w / 2} y={n.y + 4} textAnchor="middle">{DIFF_SIGN[n.src._d]}</text>
            </g>
          ))}
          {multi && lay.nodes.filter((n) => n.src?._tasks || n.src?._adds).map((n) => {
            // a loop or a transaction is drawn as its frame: its tags and what tasks add after it go beside the frame
            const at = tagSpot(lay, n);
            if (!at) return null;
            const tags = [...new Set((n.src._tasks || []).map((x) => x.task))];
            return (
              <g key={'t' + n.id} className={'scm-ttag' + (n.src._conflict ? ' conflict' : '')} aria-hidden="true">
                {tags.length > 0 && <text x={at.x} y={at.top}>{(n.src._conflict ? '⚠ ' : '') + tags.join(', ')}</text>}
                {(n.src._adds || []).map((a, i) => (
                  <text key={a.task} className={'scm-tadd' + (n.src._addsConflict ? ' conflict' : '')} x={at.x} y={at.under + i * 12}>
                    {(n.src._addsConflict ? '⚠ ' : '') + tn('+{count} node from {task}', '+{count} nodes from {task}', a.count, { task: a.task })}
                  </text>
                ))}
              </g>
            );
          })}
        </svg>
      </div>
    </div>
  );
}

function LogicNode({ n, cls, onPick, onHover }) {
  const { x, y, w, h, src } = n;
  const hoverOn = () => onHover(n.id);
  const hoverOff = () => onHover(null);
  if (n.kind === 'frame') return null;
  if (n.kind === 'start') return <circle className="scm-ln scm-ln-start" cx={x} cy={y + h / 2} r={h / 2} />;
  const tip = <title>{LOGIC_KIND[n.kind]?.() + ': ' + (src.l || src.c || '') + (src.to ? ' → ' + src.to : '')}</title>;
  const common = { className: cls, onClick: onPick, onMouseEnter: hoverOn, onMouseLeave: hoverOff };
  if (n.kind === 'merge') {
    return <g {...common}>{tip}<path d={`M${x} ${y}L${x + w / 2} ${y + h / 2}L${x} ${y + h}L${x - w / 2} ${y + h / 2}Z`} /></g>;
  }
  if (n.kind === 'fork' || n.kind === 'join') {
    return (
      <g {...common}>{tip}
        <rect className="scm-bar" x={n.bar[0]} y={y} width={n.bar[1] - n.bar[0]} height={h} rx={2} />
        {src.c && <text className="scm-bar-label" x={n.bar[1]} y={y - 6} textAnchor="end">{src.c}</text>}
      </g>
    );
  }
  if (n.kind === 'if') {
    const lines = wrap(src.c, w * 0.62, 11, 2);
    return (
      <g {...common}>{tip}
        <path d={`M${x} ${y}L${x + w / 2} ${y + h / 2}L${x} ${y + h}L${x - w / 2} ${y + h / 2}Z`} />
        {lines.map((line, i) => <text key={i} x={x} y={y + h / 2 + 4 + (i - (lines.length - 1) / 2) * 13} textAnchor="middle">{line}</text>)}
      </g>
    );
  }
  if (n.kind === 'end') {
    return (
      <g {...common}>{tip}
        <rect x={x - w / 2} y={y} width={w} height={h} rx={h / 2} />
        <circle className="scm-final" cx={x - w / 2 + 17} cy={y + h / 2} r={8} />
        <circle className="scm-final-dot" cx={x - w / 2 + 17} cy={y + h / 2} r={4.5} />
        <text x={x - w / 2 + 32} y={y + h / 2 + 4}>{clip(src.l || '', 24)}</text>
      </g>
    );
  }
  const lines = wrap(src.l, w - 24, 12, n.kind === 'call' ? 1 : 2);
  return (
    <g {...common}>{tip}
      <rect x={x - w / 2} y={y} width={w} height={h} rx={10} />
      {n.kind === 'call' ? (
        <>
          <text x={x} y={y + 18} textAnchor="middle">{lines[0]}</text>
          <text className="scm-ln-to" x={x} y={y + 35} textAnchor="middle">→ {clip(src.to || '', 26)}</text>
          {/* the rake of a call of another activity (UML) */}
          <path className="scm-rake" d={`M${x + w / 2 - 16} ${y + 7}v10M${x + w / 2 - 21} ${y + 17}v-5h10v5`} />
        </>
      ) : lines.map((line, i) => <text key={i} x={x} y={y + h / 2 + 4 + (i - (lines.length - 1) / 2) * 14} textAnchor="middle">{line}</text>)}
    </g>
  );
}

// A node of the logic in the panel: what it is, its lane, its line of code and the steps of the scenario it is part of.
export function LogicPanel({ ix, sc, lay, id, onStep, onElement, sources = [], baseSources = [], taskSources = null }) {
  const n = lay.nodes.find((x) => x.id === id);
  if (!n) return null;
  const src = n.src || {};
  const lane = lay.lanes[n.lane];
  const steps = n.s.map((i) => ({ i, st: (sc.steps || [])[i - 1] })).filter((x) => x.st);
  const outs = n.kind === 'if' ? (src.br || []) : [];
  // The line on GitHub at the commit it was read at: a removed node's in the logic it was compared with.
  const removed = src._d === 'removed';
  const link = (from, file, line) => {
    const s = sourceOf(from, file);
    const url = lineURL(s, file, line);
    return url ? (
      <a className="scm-gh" href={url} target="_blank" rel="noreferrer" title={t('The line on GitHub')}>
        {file}{line ? ':' + line : ''} · <code>{short(s.commit) || s.ref}</code> <ExternalLink size={12} aria-hidden="true" />
      </a>
    ) : null;
  };
  const was = removed ? null : src._was;
  const oldFile = was ? was.file || n.file : n.file;
  // several tasks laid over main: which of them change or remove this node and which add nodes after it
  return (
    <>
      {/* the mark of the start of a scenario main gives no logic yet (TEN-138) is no node of the code */}
      <p className="scm-eyebrow">{src._start ? t('No logic in main yet') : LOGIC_KIND[n.kind]?.()}{n.v ? ' · ' + n.v : ''}</p>
      <h3 className={'scm-panel-title' + (removed ? ' scm-gone' : '')}>{src.l || src.c || LOGIC_KIND[n.kind]?.()}</h3>
      {src._d && (
        <section className={'scm-sec scm-dsec d-' + src._d}>
          <h4><span className={'sys-chg d-' + src._d}>{DIFF_SIGN[src._d]} {DIFF_WORD[src._d]()}</span></h4>
          {src._d === 'changed' && (
            <dl className="sys-diff">
              {(src._fields || []).map((f, i) => (
                <React.Fragment key={f.field + i}>
                  <dt>{FIELD_NAMES[f.field]?.() || f.field}</dt>
                  <dd><del>{fieldText(f.before)}</del> <ins>{fieldText(f.after)}</ins></dd>
                </React.Fragment>
              ))}
            </dl>
          )}
          {was && (was.line !== src.line || (was.file || '') !== (src.file || '')) && (
            <p className="scm-dline">{t('Line')} <del>{(was.file ? was.file + ':' : '') + (was.line ?? '—')}</del> → <ins>{(src.file ? src.file + ':' : '') + (src.line ?? '—')}</ins></p>
          )}
          {was && was.line != null && link(baseSources, oldFile, was.line) && (
            <p className="scm-dline">{t('Before:')} {link(baseSources, oldFile, was.line)}</p>
          )}
        </section>
      )}
      {taskSources && (src._tasks?.length > 0 || src._adds) && (
        <section className={'scm-sec scm-tsec' + (src._conflict || src._addsConflict ? ' conflict' : '')}>
          <h4>{src._conflict ? '⚠ ' + t('Changed by several tasks') : src._addsConflict ? '⚠ ' + t('Several tasks add nodes here') : t('Tasks')}</h4>
          <ul className="scm-methods">
            {(src._tasks || []).map((x, i) => (
              <li key={x.task + i}>
                <b>{x.task}</b> <span className={'sys-chg d-' + x.d}>{DIFF_SIGN[x.d]} {DIFF_WORD[x.d]()}</span>
                {x.fields?.length > 0 && <span className="muted"> {x.fields.map((f) => FIELD_NAMES[f.field]?.() || f.field).join(', ')}</span>}
              </li>
            ))}
            {(src._adds || []).map((a) => (
              <li key={'a' + a.task}>
                <b>{a.task}</b> {src._start
                  ? tn('adds {count} node at the start', 'adds {count} nodes at the start', a.count)
                  : tn('adds {count} node after it', 'adds {count} nodes after it', a.count)}
                {a.labels.length > 0 && <span className="muted">: {a.labels.join(', ')}</span>}
              </li>
            ))}
          </ul>
        </section>
      )}
      {lane?.el && (
        <p><button type="button" className="linklike" onClick={(ev) => onElement(lane.el, ev)}>{longName(ix, lane.el)}</button></p>
      )}
      {src.to && <p>{t('Calls the method')} <code>{src.to}</code></p>}
      {outs.length > 0 && (
        <section className="scm-sec">
          <h4>{t('Branches')}</h4>
          <ul className="scm-methods">
            {outs.map((b, i) => <li key={i}><code>[{b.g}]</code>{b.v ? ' · ' + b.v : ''}</li>)}
          </ul>
        </section>
      )}
      {(src.code || src.line) && (
        <section className="scm-sec">
          <h4>{t('Code')} <small className="muted">{(n.file || '') + (src.line ? ':' + src.line : '')}</small></h4>
          {link(removed ? baseSources : sources, n.file, src.line)}
          {src.code && <pre className={'scm-code' + (removed ? ' scm-gone' : '')}>{src.code}</pre>}
        </section>
      )}
      {!src._start && <section className="scm-sec">
        <h4>{t('Steps of the scenario')} <b>{steps.length}</b></h4>
        {steps.length ? (
          <ol className="scm-group-steps">
            {steps.map(({ i, st }) => (
              <li key={i}>
                <button type="button" className={st.err ? 'err' : ''} onClick={() => onStep(i)}>
                  <b>{i}</b>
                  <span>
                    <span className="scm-group-ends">{longName(ix, st.a)} → {longName(ix, st.b)}</span>
                    <span className="scm-group-label">{st.l}{st.err ? ' · ' + st.err : ''}</span>
                  </span>
                </button>
              </li>
            ))}
          </ol>
        ) : <p className="muted">{t('This node is deeper than the steps of the scenario.')}</p>}
      </section>}
    </>
  );
}

// The model the map draws is a draft's whenever a draft was opened in this tab (from the inbox, the bell or a link): a
// small label says so on every level and view, with the draft's title and Close, so a draft never passes for the map
// (TEN-100). The decision is on the draft's own page, not here (TEN-72).
export function MapDraftBar({ pid, data, setDraft }) {
  return <DraftPreviewLabel pid={pid} data={data} setDraft={setDraft} />;
}
