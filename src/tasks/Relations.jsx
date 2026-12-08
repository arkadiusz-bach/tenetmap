import React, { useMemo, useRef, useState } from 'react';
import { Link2, Network, Plus, X } from 'lucide-react';
import { t } from '../i18n.mjs';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { isClosed } from './status.mjs';
import { MAX_RELATED, relateEdits, relatedCandidates, relationsOf, unrelateEdits } from './relations.mjs';
import TaskPicker from './TaskPicker.jsx';
import './taskWindow.css';

// One linked task: its status icon, ID and title, a button that opens it. A task that is gone keeps its ID.
function TaskLine({ link, finished = false, onOpen, trailing = null }) {
  const { id, task } = link;
  return (
    <li className={'tw-rel-row' + (finished ? ' finished' : '')}>
      <button type="button" className="tw-rel-open" disabled={!task} onClick={() => task && onOpen?.(task)}>
        {task ? <StatusIcon status={task.status} /> : <span className="tw-rel-gone" aria-hidden="true" />}
        <span className="tw-rel-id">{id}</span>
        <span className="tw-rel-title">{task ? task.label || task.id : t('(deleted)')}</span>
      </button>
      {trailing}
    </li>
  );
}

// <Relations task project busy request onOpenTask />: the card of the task window with the task's links, each group
// only when it has any: Blocked by (its prerequisites; a done or canceled one counts as finished), Blocks, Related
// (both ways; added with a TaskPicker and removed here), Duplicate of and Duplicated by. Computed from the project's
// task list (src/tasks/relations.mjs). request is the task window's: {action: 'edit', task_id, values, …}; without
// it the card only shows. onOpenTask(task) opens a linked task.
export default function Relations({ task, project, busy, request, onOpenTask, onDependencies }) {
  const tasks = project.tasks;
  const relations = useMemo(() => relationsOf(task, tasks), [task, tasks]);
  const [picking, setPicking] = useState(false);
  const [problem, setProblem] = useState('');
  const addButton = useRef(null);
  // Only while the picker is open: every other task not related yet.
  const candidates = useMemo(() => (picking ? relatedCandidates(task, tasks) : []), [picking, task, tasks]);
  const byId = useMemo(() => new Map(tasks.map((item) => [item.id, item])), [tasks]);
  const full = (task.related || []).length >= MAX_RELATED;
  const { blockedBy, blocks, related, duplicateOf, duplicatedBy } = relations;
  const count = blockedBy.length + blocks.length + related.length + (duplicateOf ? 1 : 0) + duplicatedBy.length;
  if (!count && !request) return null;

  // Each edit names the task it changes; the ones of another task are checked against that task's own version.
  async function send(edits) {
    setProblem('');
    for (const edit of edits) {
      const target = edit.task_id === task.id ? task : byId.get(edit.task_id);
      const saved = await request({ action: 'edit', task_id: edit.task_id, values: edit.values,
        expected_updated_at: target?.updated_at });
      if (!saved) return false;
    }
    return true;
  }
  async function relate(other) {
    let edits;
    try {
      edits = relateEdits(task, other.id);
    } catch (error) {
      setProblem(error.message);
      return;
    }
    await send(edits);
  }
  async function unrelate(id) {
    if (await send(unrelateEdits(task, id, tasks))) addButton.current?.focus();
  }

  const group = (title, items, row) =>
    items.length > 0 && (
      <div className="tw-rel-group">
        <h5 className="tw-rel-head">{title}</h5>
        <ul className="tw-rel-list">{items.map(row)}</ul>
      </div>
    );
  const line = (link, extra = {}) => <TaskLine key={link.id} link={link} onOpen={onOpenTask} {...extra} />;

  return (
    <section className="cu-card tw-rel" aria-label={t('Relations')}>
      <div className="cu-card-head">
        <h4>
          <Link2 size={14} aria-hidden="true" /> {t('Relations')}
          {count > 0 && <span className="cu-count">{count}</span>}
        </h4>
        {request && (
          <button ref={addButton} type="button" className="tw-rel-add" aria-disabled={busy || full || undefined}
            title={full ? t('A task relates to at most {count} other tasks.', { count: MAX_RELATED }) : undefined}
            aria-haspopup="menu" aria-expanded={picking} onClick={() => setPicking((open) => !open && !busy && !full)}>
            <Plus size={13} aria-hidden="true" /> {t('Related task')}
          </button>
        )}
      </div>
      {picking && (
        <TaskPicker anchor={addButton.current} tasks={candidates} title={t('Related task')}
          onPick={relate} onClose={() => setPicking(false)} />
      )}
      {problem && <p className="tw-rel-problem" role="alert">{problem}</p>}
      {group(t('Blocked by'), blockedBy, (link) => line(link, { finished: isClosed(link.task?.status) }))}
      {group(t('Blocks'), blocks, (link) => line(link))}
      {onDependencies && (blockedBy.length > 0 || blocks.length > 0) && (
        <button type="button" className="textbtn tw-rel-graph" onClick={() => onDependencies(task)}>
          <Network size={13} aria-hidden="true" /> {t('Dependency graph')}
        </button>
      )}
      {group(t('Related'), related, (link) =>
        line(link, {
          trailing: request && (
            <button type="button" className="tw-rel-remove" aria-disabled={busy || undefined}
              aria-label={t('Remove {id} from the related tasks', { id: link.id })}
              title={t('Remove {id} from the related tasks', { id: link.id })} onClick={() => !busy && unrelate(link.id)}>
              <X size={13} aria-hidden="true" />
            </button>
          ),
        }))}
      {group(t('Duplicate of'), duplicateOf ? [duplicateOf] : [], (link) => line(link))}
      {group(t('Duplicated by'), duplicatedBy, (link) => line(link))}
      {!count && <p className="tw-rel-empty">{t('No links to other tasks yet.')}</p>}
    </section>
  );
}
