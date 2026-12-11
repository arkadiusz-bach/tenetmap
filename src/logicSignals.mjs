// Signals of the logic that tasks change (TEN-72): which open drafts of logic_generate change which scenarios, so a
// task's card and the scenario picker say that the code of a task changes a scenario, before anyone opens the view.
import { useEffect, useState } from 'react';

/**
 * The open drafts of logic (those with logic_source) by task and by scenario. byTask maps a task id to the scenarios
 * its branch changes ([{id, label, added, changed, removed}], the nodes of each); byScenario maps a scenario id to the
 * tasks that change it, with '' for main.
 */
export function logicChanges(drafts = [], tasks = {}) {
  const byTask = new Map();
  const byScenario = new Map();
  for (const d of drafts) {
    if (!d?.logic_source || d.logic_ref || !(d.status === 'pending' || d.status === 'changes_requested')) continue;
    const task = d.task_id == null ? '' : String(d.task_id);
    for (const s of d.scenarios || []) {
      if (!s?.id) continue;
      if (task) {
        const list = byTask.get(task) || [];
        if (!list.some((x) => x.id === s.id)) {
          list.push({ id: s.id, label: s.label || s.id, added: s.added || 0, changed: s.changed || 0, removed: s.removed || 0 });
        }
        byTask.set(task, list);
      }
      const tasks = byScenario.get(s.id) || [];
      if (!tasks.includes(task)) tasks.push(task);
      byScenario.set(s.id, tasks);
    }
  }
  return { byTask, byScenario, work: taskWork(tasks) };
}

/**
 * What each open task changes and where it meets another task or main (TEN-103), from the drafts list's tasks:
 * a Map of task id → {scenarios: [{id, label, plan, code, steps}], conflicts: [{other, other_label, scenario,
 * scenario_label, main, steps: [{label, steps, what, new}], proposal}]}.
 */
export function taskWork(tasks = {}) {
  const out = new Map();
  for (const [id, w] of Object.entries(tasks || {})) {
    out.set(String(id), { scenarios: w?.scenarios || [], conflicts: w?.conflicts || [] });
  }
  return out;
}

/** A step of a conflict in words: "5. Wczytaj koszyk", a new step after another "5. Wczytaj koszyk → +Sprawdź limit". */
export function stepName(s) {
  let name = s.what === 'added' ? (s.label ? s.label + ' → +' + (s.new || '') : '+' + (s.new || '')) : s.label || '';
  if (s.steps?.length) name = s.steps[0] + '. ' + name;
  return name;
}

/** The steps of a conflict in words, joined. */
export function conflictSteps(c) {
  return (c.steps || []).map(stepName).join(', ');
}

/** The nodes all the scenarios of a task add, change and remove: {added, changed, removed}. */
export function logicTotals(scenarios = []) {
  const out = { added: 0, changed: 0, removed: 0 };
  for (const s of scenarios) for (const k of Object.keys(out)) out[k] += s[k] || 0;
  return out;
}

const EMPTY = { byTask: new Map(), byScenario: new Map(), work: new Map() };
const known = new Map(); // pid -> the last answer, shared by every user of the hook
const readers = new Map(); // pid -> the reads of the hooks in use, to read again at once after a decision

/** Reads the signals of a project again now, after a decision on a draft. */
export function refreshLogicChanges(pid) {
  for (const read of readers.get(pid) || []) read();
}

/** logicChanges of a project's open drafts, read when first used and again every minute. */
export function useLogicChanges(pid) {
  const [value, setValue] = useState(() => known.get(pid) || EMPTY);
  useEffect(() => {
    if (!pid) return undefined;
    let alive = true;
    const read = async () => {
      try {
        const res = await fetch('/api/projects/' + encodeURIComponent(pid) + '/units/drafts');
        if (!res.ok) return;
        const data = await res.json();
        const next = logicChanges(data.drafts || [], data.tasks || {});
        known.set(pid, next);
        if (alive) setValue(next);
      } catch {
        // the next round tries again
      }
    };
    read();
    const timer = setInterval(read, 60000);
    if (!readers.has(pid)) readers.set(pid, new Set());
    readers.get(pid).add(read);
    return () => {
      alive = false;
      readers.get(pid)?.delete(read);
      clearInterval(timer);
    };
  }, [pid]);
  return value;
}
