import React, { useEffect, useState } from 'react';
import { GitBranch, GitCommitHorizontal, Plus, Trash2, Workflow } from 'lucide-react';
import { t } from './i18n.mjs';
import { api } from './request.mjs';
import { codeLinks, codeRefValues } from './taskCode.mjs';
import { logicHref } from './logicDiff.mjs';
import { logicTotals, useLogicChanges } from './logicSignals.mjs';
import { LogicCounts } from './tasks/TaskSignals.jsx';

// "Logic of this branch": the view Logic of the scenarios that the last generation from the task's branch changed
// (logic_generate with task_id), compared with main (TEN-72). Without a generation it says how to make one.
export function BranchLogic({ task, projectId }) {
  const [scenarios, setScenarios] = useState(null);
  // the open draft of the branch: the nodes it adds, changes and removes in each scenario
  const open = useLogicChanges(projectId).byTask.get(String(task.id)) || [];
  useEffect(() => {
    let current = true;
    api('/api/logic/runs?' + new URLSearchParams({ project: projectId, task: task.id })).then(
      (data) => {
        const run = (data.runs || []).find((r) => r.changed) || (data.runs || [])[0];
        if (current) setScenarios(run?.changed ? String(run.changed).split(',').filter(Boolean) : []);
      },
      () => current && setScenarios([]),
    );
    return () => { current = false; };
  }, [projectId, task.id]);
  if (scenarios === null) return null;
  const src = { kind: 'tasks', tasks: [String(task.id)] };
  if (!scenarios.length) {
    return (
      <span className="taskcode-logic muted" title={t('An agent generates it after a push: logic_generate with task_id, or tenetmap logic --task.')}>
        <Workflow size={13} aria-hidden="true" /> {t('No logic generated from this branch yet')}
      </span>
    );
  }
  return (
    <span className="taskcode-logic">
      <a className="btn small" href={logicHref(projectId, scenarios[0], src)}>
        <Workflow size={13} aria-hidden="true" /> {t('Logic of this branch')}
        {open.length > 0 && <span className="board-chip logic"><LogicCounts counts={logicTotals(open)} /></span>}
      </a>
      {scenarios.length > 1 && scenarios.map((id) => {
        const one = open.find((s) => s.id === id);
        return (
          <a key={id} className="taskcode-logic-sc" href={logicHref(projectId, id, src)}>
            {one?.label || id}{one && <span className="board-chip logic"><LogicCounts counts={one} /></span>}
          </a>
        );
      })}
    </span>
  );
}

// The logic of a parent task without code: the changes of its subtasks, each in its own repository, laid over the
// code together in the view Code (TEN-72). Nothing while no subtask has an open draft of logic.
export function SubtasksLogic({ subtasks, projectId }) {
  const byTask = useLogicChanges(projectId).byTask;
  const withLogic = subtasks.filter((id) => byTask.has(id));
  if (!withLogic.length) return null;
  const scenarios = [];
  for (const id of withLogic) for (const sc of byTask.get(id)) if (!scenarios.some((x) => x.id === sc.id)) scenarios.push(sc);
  const all = withLogic.flatMap((id) => byTask.get(id));
  return (
    <span className="taskcode-logic">
      <a className="btn small" href={logicHref(projectId, scenarios[0].id, { kind: 'tasks', tasks: withLogic })}
        title={t('The changes of the subtasks {tasks} together', { tasks: withLogic.join(', ') })}>
        <Workflow size={13} aria-hidden="true" /> {t('Logic of the subtasks')}
        <span className="board-chip logic"><LogicCounts counts={logicTotals(all)} /></span>
      </a>
    </span>
  );
}

// The code of a task in its panel: "repo · branch · commit", linked to GitHub, or that the task changes nothing in a
// repository. One task with code is one repository and one branch (assumption z-zadanie-jedno-repo): a change across
// several repositories is a parent task without code with a subtask for each. The owner changes it here (onSave: the
// values of an edit, code_ref and no_code); the repositories offered are those of the project's settings. A task
// that names several repositories from before keeps them until the owner leaves one.
export default function TaskCode({ task, projectId, busy, onSave, subtasks = [] }) {
  const refs = Array.isArray(task.code_ref) ? task.code_ref : [];
  const [editing, setEditing] = useState(false);
  const [rows, setRows] = useState([]);
  const [noCode, setNoCode] = useState(false);
  const [repos, setRepos] = useState(null);

  useEffect(() => {
    if (!editing || repos !== null) return;
    let current = true;
    api('/api/project/settings?project=' + encodeURIComponent(projectId)).then(
      (data) => current && setRepos((data.repos || []).map((r) => r.repo)),
      () => current && setRepos([]),
    );
    return () => { current = false; };
  }, [editing, repos, projectId]);

  function open() {
    setRows(refs.length ? refs.map((r) => ({ repo: r.repo, branch: r.branch })) : [{ repo: '', branch: '' }]);
    setNoCode(task.no_code === true);
    setEditing(true);
  }
  function change(i, field, value) {
    setRows((list) => list.map((row, j) => (j === i ? { ...row, [field]: value } : row)));
  }
  async function save(e) {
    e.preventDefault();
    const codeRef = noCode ? [] : codeRefValues(rows, refs);
    const saved = await onSave({ code_ref: codeRef.length ? codeRef : null, no_code: noCode || null });
    if (saved) setEditing(false);
  }

  if (editing) {
    const listId = 'taskcode-repos-' + task.id;
    return (
      <form className="taskcode-edit" onSubmit={save}>
        <label className="taskcode-nocode">
          <input type="checkbox" checked={noCode} disabled={busy} onChange={(e) => setNoCode(e.target.checked)} />
          {t('The task changes nothing in a repository')}
        </label>
        {!noCode && rows.map((row, i) => (
          <div className="taskcode-row" key={i}>
            <input list={listId} value={row.repo} placeholder={t('owner/name')} aria-label={t('Repository')}
              disabled={busy} onChange={(e) => change(i, 'repo', e.target.value)} />
            <input value={row.branch} placeholder={t('branch')} aria-label={t('Branch')} disabled={busy}
              onChange={(e) => change(i, 'branch', e.target.value)} />
            <button type="button" className="cu-ghostbtn" title={t('Remove')} aria-label={t('Remove')} disabled={busy}
              onClick={() => setRows((list) => list.filter((_, j) => j !== i))}>
              <Trash2 size={13} aria-hidden="true" />
            </button>
          </div>
        ))}
        <datalist id={listId}>{(repos || []).map((r) => <option key={r} value={r} />)}</datalist>
        {!noCode && rows.length > 1 && (
          <p className="taskcode-many" role="status">
            {t('A task is one repository and one branch. Leave one here and make a subtask for each other repository.')}
          </p>
        )}
        <div className="taskcode-actions">
          {!noCode && rows.length === 0 && (
            <button type="button" className="cu-ghostbtn" disabled={busy}
              onClick={() => setRows([{ repo: '', branch: '' }])}>
              <Plus size={13} aria-hidden="true" /> {t('Repository')}
            </button>
          )}
          <span className="taskcode-spacer" />
          <button type="button" className="btn small" disabled={busy} onClick={() => setEditing(false)}>{t('Cancel')}</button>
          <button type="submit" className="btn small primary" disabled={busy || (!noCode && rows.length > 1)}>{t('Save')}</button>
        </div>
      </form>
    );
  }

  const body = refs.length ? (
    refs.map((ref) => {
      const { branchUrl, commitUrl, shortCommit } = codeLinks(ref);
      return (
        <span className="taskcode-ref" key={ref.repo}>
          <GitBranch size={13} aria-hidden="true" />
          {branchUrl ? (
            <a href={branchUrl} target="_blank" rel="noreferrer">{ref.repo} · {ref.branch}</a>
          ) : (
            <span>{ref.repo} · {ref.branch}</span>
          )}
          {shortCommit && (
            <a className="taskcode-commit" href={commitUrl} target="_blank" rel="noreferrer" title={ref.commit}>
              <GitCommitHorizontal size={13} aria-hidden="true" /><code>{shortCommit}</code>
            </a>
          )}
        </span>
      );
    })
  ) : (
    <span className="muted">{task.no_code ? t('No change in a repository') : t('No branch')}</span>
  );
  return (
    <div className="cu-prop-val taskcode">
      {body}
      {refs.length > 0 && <BranchLogic task={task} projectId={projectId} />}
      {refs.length === 0 && subtasks.length > 0 && <SubtasksLogic subtasks={subtasks} projectId={projectId} />}
      {onSave && (
        <button type="button" className="cu-ghostbtn taskcode-change" disabled={busy} onClick={open}>
          {t('Edit')}
        </button>
      )}
    </div>
  );
}
