// Signals of the logic that tasks change (TEN-72): which open drafts of logic_generate change which scenarios, so a
// task's card and the scenario picker say that the code of a task changes a scenario, before anyone opens the view.
import { useEffect, useState } from 'react';

/**
 * The open drafts of logic (those with logic_source) by task and by scenario. byTask maps a task id to the scenarios
 * its branch changes ([{id, label}]); byScenario maps a scenario id to the tasks that change it, with '' for main.
 */
export function logicChanges(drafts = []) {
  const byTask = new Map();
  const byScenario = new Map();
  for (const d of drafts) {
    if (!d?.logic_source || !(d.status === 'pending' || d.status === 'changes_requested')) continue;
    const task = d.task_id == null ? '' : String(d.task_id);
    for (const s of d.scenarios || []) {
      if (!s?.id) continue;
      if (task) {
        const list = byTask.get(task) || [];
        if (!list.some((x) => x.id === s.id)) list.push({ id: s.id, label: s.label || s.id });
        byTask.set(task, list);
      }
      const tasks = byScenario.get(s.id) || [];
      if (!tasks.includes(task)) tasks.push(task);
      byScenario.set(s.id, tasks);
    }
  }
  return { byTask, byScenario };
}

const EMPTY = { byTask: new Map(), byScenario: new Map() };
const known = new Map(); // pid -> the last answer, shared by every user of the hook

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
        const next = logicChanges(data.drafts || []);
        known.set(pid, next);
        if (alive) setValue(next);
      } catch {
        // the next round tries again
      }
    };
    read();
    const timer = setInterval(read, 60000);
    return () => {
      alive = false;
      clearInterval(timer);
    };
  }, [pid]);
  return value;
}
