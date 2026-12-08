import React, { useMemo, useRef, useState } from 'react';
import { Diamond, Pencil, Plus, Trash2 } from 'lucide-react';
import { t, tn } from '../i18n.mjs';
import { Chip, Section } from '../shell/Page.jsx';
import InlineEditor from '../tasks/InlineEditor.jsx';
import ProgressBar from './ProgressBar.jsx';
import { Confirm, focusKey, focusTarget, formatDay, useFocusLater, useWaiting } from './parts.jsx';
import {
  MAX_MILESTONE_NAME, milestoneChanged, milestoneProblem, nextMilestone, progressBy, sortMilestones,
} from './projects.mjs';
import { deleteMilestone, saveMilestone } from './projectsApi.mjs';
import './projects.css';

// <MilestoneForm milestones milestone? onSave onCancel />: the name, the target date and a short description of a
// milestone, new or (with milestone) changed. A name the server would refuse (empty, too long, another milestone's)
// is named before anything is sent. onSave(values) answers whether the server took it; the form stays open when not.
// It is an inline editor (src/tasks/InlineEditor.jsx): it takes the focus when it opens, and Escape closes it, but
// with changed fields the first Escape asks before they are thrown away.
export function MilestoneForm({ milestones, milestone = null, onSave, onCancel }) {
  const [name, setName] = useState(milestone?.name || '');
  const [target, setTarget] = useState(milestone?.target || '');
  const [description, setDescription] = useState(milestone?.description || '');
  const [problem, setProblem] = useState('');
  const [saving, setSaving] = useState(false);
  async function submit(event) {
    event.preventDefault();
    if (saving) return;
    const values = { name: name.trim(), target, description: description.trim() };
    const found = milestoneProblem(milestones, values, milestone?.id);
    setProblem(found);
    if (found) return;
    setSaving(true);
    await onSave(milestone ? { id: milestone.id, ...values } : values);
    setSaving(false);
  }
  return (
    <InlineEditor className="pj-form" onCancel={onCancel}
      dirty={milestoneChanged(milestone, { name, target, description })}>
      <form className="pj-form-body" aria-label={milestone ? t('Edit the milestone') : t('New milestone')}
        onSubmit={submit}>
        <div className="pj-form-row">
          <input className="pj-input pj-grow" aria-label={t('Name')} placeholder={t('Name of the milestone')}
            maxLength={MAX_MILESTONE_NAME * 2} value={name} onChange={(event) => setName(event.target.value)} />
          <input className="pj-input" type="date" aria-label={t('Target date')} title={t('Target date')} value={target}
            onChange={(event) => setTarget(event.target.value)} />
        </div>
        <textarea className="pj-input" rows={2} aria-label={t('Description')}
          placeholder={t('What it means to reach it (optional)')} value={description}
          onChange={(event) => setDescription(event.target.value)} />
        {problem && <p className="pj-problem" role="alert">{problem}</p>}
        <div className="pj-form-actions">
          <button type="submit" className="btn small primary" disabled={saving}>
            {milestone ? t('Save') : t('Add milestone')}
          </button>
          <button type="button" className="btn small" onClick={onCancel}>{t('Cancel')}</button>
        </div>
      </form>
    </InlineEditor>
  );
}

// <Milestones milestones tasks day pid teamRequest queue openPage />: the milestones of a project by their target,
// each with its date, the progress of the tasks that carry it, a link to those tasks on the Tasks page, and edit and
// delete (the question says how many tasks lose it). The next milestone (the server's rule) is marked.
export default function Milestones({ milestones, tasks, day, pid, teamRequest, queue, openPage }) {
  const list = useMemo(() => sortMilestones(milestones), [milestones]);
  const progress = useMemo(() => progressBy(tasks, 'milestone'), [tasks]);
  const next = nextMilestone(milestones, day);
  const [form, setForm] = useState(''); // 'new' or the id of the milestone being changed
  const [asking, setAsking] = useState('');
  const waiting = useWaiting(); // the deletes on their way ('delete:' and the id)
  const root = useRef(null);
  const focusLater = useFocusLater();

  function close(key) {
    setForm('');
    focusLater(() => focusKey(root.current, key));
  }
  async function save(values) {
    const saved = await queue(() => saveMilestone(teamRequest, pid, values));
    if (saved) close(values.id ? 'edit:' + values.id : 'add');
    return Boolean(saved);
  }
  // Sent once: a second press while the delete is on its way does nothing.
  async function remove(milestone) {
    const key = 'delete:' + milestone.id;
    if (waiting.has(key)) return;
    const removed = await waiting.run([key], () => queue(() => deleteMilestone(teamRequest, pid, milestone.id)));
    setAsking('');
    // Add milestone is hidden while its form is open: then the section's first control (the form's first field).
    focusLater(() => focusTarget(root.current, removed ? 'add' : key));
  }
  // Every task that carries the milestone loses it, the canceled ones too.
  const carried = (id) => {
    const own = progress.get(id);
    return own ? own.total + own.counts.canceled : 0;
  };
  const question = (milestone) => {
    const count = carried(milestone.id);
    return count
      ? tn('Delete “{name}”? {count} task loses it.', 'Delete “{name}”? {count} tasks lose it.', count,
        { name: milestone.name })
      : t('Delete “{name}”? No task carries it.', { name: milestone.name });
  };

  // root holds the section's own buttons too (Add milestone is in its header), for the focus after a form or a
  // question.
  return (
    <div className="pj-part" ref={root}>
      <Section title={t('Milestones')} count={list.length}
        actions={form !== 'new' && (
          <button type="button" className="btn small" data-focus="add" onClick={() => setForm('new')}>
            <Plus size={14} aria-hidden="true" /> {t('Add milestone')}
          </button>
        )}>
        <div>
          {form === 'new' && <MilestoneForm milestones={milestones} onSave={save} onCancel={() => close('add')} />}
          {!list.length && form !== 'new' && (
            <p className="pj-empty-line">
              {t('No milestones yet. A milestone is a goal with a date; the tasks that carry it show its progress.')}
            </p>
          )}
          {list.length > 0 && (
            <ul className="pj-list" aria-label={t('Milestones')}>
              {list.map((milestone) => {
                if (form === milestone.id) {
                  return (
                    <li key={milestone.id}>
                      <MilestoneForm milestones={milestones} milestone={milestone} onSave={save}
                        onCancel={() => close('edit:' + milestone.id)} />
                    </li>
                  );
                }
                const own = progress.get(milestone.id);
                const done = own?.done || 0;
                const total = own?.total || 0;
                const late = milestone.target && milestone.target < day && !(total && done === total);
                return (
                  <li key={milestone.id} className="pj-ms">
                    <div className="pj-ms-line">
                      <Diamond className="pj-ms-mark" size={13} aria-hidden="true" />
                      <button type="button" className="pj-link pj-ms-name"
                        title={t('{name}: open the tasks of this milestone', { name: milestone.name })}
                        onClick={() => openPage('board', { milestone: milestone.id })}>
                        {milestone.name}
                      </button>
                      {next?.id === milestone.id && <Chip tone="accent">{t('Next')}</Chip>}
                      <span className="pj-fill" />
                      <span className={'pj-ms-date' + (late ? ' late' : '')}>
                        {milestone.target ? formatDay(milestone.target) : t('No date')}
                      </span>
                      <ProgressBar size="small" done={done} started={own?.counts.started || 0} total={total}
                        label={t('Progress of {name}', { name: milestone.name })} />
                      <span className="pj-count">{done}/{total}</span>
                      <button type="button" className="iconbtn" data-focus={'edit:' + milestone.id}
                        aria-label={t('Edit {name}', { name: milestone.name })} title={t('Edit')}
                        onClick={() => setForm(milestone.id)}>
                        <Pencil size={14} aria-hidden="true" />
                      </button>
                      <button type="button" className="iconbtn" data-focus={'delete:' + milestone.id}
                        aria-label={t('Delete {name}', { name: milestone.name })} title={t('Delete')}
                        onClick={() => setAsking(milestone.id)}>
                        <Trash2 size={14} aria-hidden="true" />
                      </button>
                    </div>
                    {milestone.description && <p className="pj-ms-desc">{milestone.description}</p>}
                    {asking === milestone.id && (
                      <Confirm text={question(milestone)} confirm={t('Delete')} onConfirm={() => remove(milestone)}
                        busy={waiting.has('delete:' + milestone.id)}
                        onCancel={() => {
                          setAsking('');
                          focusLater(() => focusKey(root.current, 'delete:' + milestone.id));
                        }} />
                    )}
                  </li>
                );
              })}
            </ul>
          )}
        </div>
      </Section>
    </div>
  );
}
