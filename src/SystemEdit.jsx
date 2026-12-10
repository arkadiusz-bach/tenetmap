import React, { useEffect, useRef, useState } from 'react';
import { Plus, Trash2, X } from 'lucide-react';
import { t } from './i18n.mjs';
import MarkdownEditor from './MarkdownEditor.jsx';
import { describe, unitItem } from './system.mjs';
import { assumptionPlaces, formValues, freePosition, missingField, unitChange, unitForm } from './systemEdit.mjs';
import { LIFE_LABELS } from './SystemStates.jsx';

// Editing what the System shows from the map: the project's assumptions (task T-28), and
// the texts and states of single elements of the System (stage 1 of code sync). Every save is a draft of the map,
// which opens over the System for a decision, the same way as on the old map. What an element consists of (its
// steps, its sequence) is not edited here: agents write that with propose_unit_change.

async function propose(body) {
  const res = await fetch('/api/propose', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw Error(data.error || t('Connection error.'));
  return data;
}

// A change of single elements of the System, the same operations an agent sends with propose_unit_change.
async function changeUnits(pid, body) {
  const res = await fetch('/api/projects/' + encodeURIComponent(pid) + '/units/change', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw Object.assign(Error(data.error || t('Connection error.')), { status: res.status });
  return data;
}

/** The open tasks a draft can belong to: not done, not canceled, not deleted. */
export const openTasks = (tasks) => (tasks || []).filter((x) => !x.deleted_at && x.status !== 'done' && x.status !== 'canceled');

// The task a draft belongs to (assumption z-plan-z-zadania): every draft of the plan, the model and the assumptions
// is filed in an open task and decided in its window.
function TaskField({ tasks, value, onChange }) {
  const list = openTasks(tasks);
  return (
    <label className="field">
      {t('Task')}
      <select value={value} required onChange={(ev) => onChange(ev.target.value)}>
        <option value="">{t('Choose the task')}</option>
        {list.map((x) => <option key={x.id} value={x.id}>{x.id} · {x.label}</option>)}
      </select>
      <small className="sys-flink-note">
        {list.length ? t('The draft belongs to this task and is decided in its window.') : t('No open task: create one on the board first.')}
      </small>
    </label>
  );
}

function Dialog({ title, onClose, children }) {
  const ref = useRef(null);
  useEffect(() => {
    const el = ref.current;
    el.showModal();
    return () => el.close();
  }, []);
  return (
    <dialog ref={ref} className="sys-edit" aria-label={title}
      onCancel={(ev) => { ev.preventDefault(); onClose(); }}
      onClick={(ev) => { if (ev.target === ref.current) onClose(); }}>
      <div className="dialogbody">
        <header>
          <h2>{title}</h2>
          <button type="button" className="btn small" aria-label={t('Close')} onClick={onClose}><X size={15} /></button>
        </header>
        {children}
      </div>
    </dialog>
  );
}

/** The form of one assumption of the project: new when node is null. */
export function AssumptionEditor({ project, tasks, node, onDraft, onClose }) {
  const [task, setTask] = useState('');
  const places = assumptionPlaces(project.nodes);
  const others = project.nodes.filter((n) => n.type === 'assumption' && n.id !== node?.id && places.some((p) => p.id === n.parent));
  const [form, setForm] = useState(() => ({
    label: node?.label || '',
    description: node?.description || '',
    rationale: node?.rationale || '',
    status: node?.status || 'accepted',
    decided: node?.decided || '',
    superseded_by: node?.superseded_by || '',
    parent: node?.parent || places[0]?.id || '',
  }));
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const set = (key) => (ev) => setForm({ ...form, [key]: ev.target.value });
  const save = async (ev) => {
    ev?.preventDefault();
    setError('');
    if (!task) return setError(t('Choose the task the draft belongs to.'));
    let operations;
    let reason;
    if (removing) {
      operations = [{ op: 'remove', kind: 'node', id: node.id }];
      reason = t('Remove the assumption “{label}”', { label: node.label });
    } else {
      const label = form.label.trim();
      if (!label) return setError(t('Enter the assumption.'));
      const values = {
        label,
        description: form.description.trim(),
        status: form.status === 'accepted' ? null : form.status,
        superseded_by: form.status === 'superseded' && form.superseded_by ? form.superseded_by : null,
        rationale: form.rationale.trim() || null,
        decided: form.decided || null,
        parent: form.parent || null,
      };
      // The first assumption of a project without a group of them brings the group along in the same draft.
      const hub = form.parent || node ? [] : [{ op: 'add', kind: 'node', id: crypto.randomUUID(),
        values: { label: t('Assumptions'), type: 'group', x: Math.max(0, ...project.nodes.filter((n) => !n.parent).map((n) => (n.x || 0) + 400)), y: 0 } }];
      if (hub.length) values.parent = hub[0].id;
      if (node) {
        // Only real changes go into the draft, so an untouched field stays out of the diff.
        for (const key of Object.keys(values)) if ((node[key] ?? null) === values[key] || (key === 'description' && (node[key] || '') === values[key])) delete values[key];
        if (!Object.keys(values).length) return onClose();
        operations = [{ op: 'update', kind: 'node', id: node.id, values }];
        reason = t('Change the assumption “{label}”', { label });
      } else {
        const peers = project.nodes.filter((n) => (n.parent ?? null) === form.parent);
        operations = [...hub, { op: 'add', kind: 'node', id: crypto.randomUUID(), values: { ...values, type: 'assumption', assumptions: [], ...freePosition(peers) } }];
        reason = t('Add the assumption “{label}”', { label });
      }
    }
    setBusy(true);
    try {
      const out = await propose({ project_id: project.id, task_id: task, base_revision: project.revision, operations, reason });
      onDraft({ ...out, task_id: task });
    } catch (e) {
      setError(e.message);
      setBusy(false);
    }
  };
  return (
    <Dialog title={node ? t('Edit the assumption') : t('New assumption of the project')} onClose={onClose}>
      <form className="sys-edit-form" onSubmit={save}>
        {removing ? (
          <p>{t('The assumption “{label}” is removed from the project. Tasks pinned only to it must be pinned elsewhere first.', { label: node.label })}</p>
        ) : (
          <>
            <label className="field">
              {t('Assumption')}
              <input autoFocus value={form.label} maxLength={300} onChange={set('label')} placeholder={t('One sentence that holds for the whole project')} />
            </label>
            <div className="field">
              {t('Description')}
              <MarkdownEditor value={form.description} onChange={(v) => setForm((f) => ({ ...f, description: v }))} onSubmit={save}
                label={t('Description')} placeholder={t('What it means in practice, in Markdown')} />
            </div>
            <div className="field">
              {t('Rationale')}
              <MarkdownEditor value={form.rationale} onChange={(v) => setForm((f) => ({ ...f, rationale: v }))} onSubmit={save}
                label={t('Rationale')} placeholder={t('Why it was decided this way and what the alternatives were')} />
            </div>
            <div className="sys-edit-row">
              <label className="field">
                {t('Assumption status')}
                <select value={form.status} onChange={set('status')}>
                  <option value="accepted">{t('Binding')}</option>
                  <option value="proposed">{t('Proposal (not binding)')}</option>
                  <option value="superseded">{t('Superseded')}</option>
                </select>
              </label>
              <label className="field">
                {t('Decision date')}
                <input type="date" value={form.decided} onChange={set('decided')} />
              </label>
            </div>
            {form.status === 'superseded' && (
              <label className="field">
                {t('Superseded by')}
                <select value={form.superseded_by} onChange={set('superseded_by')}>
                  <option value="">{t('No successor')}</option>
                  {others.map((n) => <option key={n.id} value={n.id}>{n.label}</option>)}
                </select>
              </label>
            )}
            {places.length > 1 && (
              <label className="field">
                {t('Group of assumptions')}
                <select value={form.parent} onChange={set('parent')}>
                  {places.map((p) => <option key={p.id} value={p.id}>{p.path}</option>)}
                </select>
              </label>
            )}
          </>
        )}
        <TaskField tasks={tasks} value={task} onChange={setTask} />
        {error && <p className="sys-err" role="alert">{error}</p>}
        <footer className="sys-edit-actions">
          {node && (
            <button type="button" className={'btn small' + (removing ? '' : ' danger')} disabled={busy} onClick={() => setRemoving(!removing)}>
              {removing ? t('Back to editing') : <><Trash2 size={14} /> {t('Remove')}</>}
            </button>
          )}
          <span />
          <button type="button" className="btn small" disabled={busy} onClick={onClose}>{t('Cancel')}</button>
          <button type="submit" className={'btn small ' + (removing ? 'danger' : 'primary')} disabled={busy}>
            {removing ? t('Draft the removal') : t('Save as a draft')}
          </button>
        </footer>
        <p className="sys-flink-note">{t('Saving makes a draft of the task, decided in the window of the task. A binding assumption changes only after approval.')}</p>
      </form>
    </Dialog>
  );
}

const STATES = [['kod', t('in the code')], ['plan', t('from the plan')], ['zal', t('assumed')], ['brak', t('not in the code')]];

/** The own assumptions of a service or a step of the System. A service keeps the id, state and source of each beside
 * its text (unit.as_meta, in the same order); a step keeps only texts. */
export function ElementAssumptionsEditor({ project, tasks, address, title, onDraft, onClose }) {
  const [task, setTask] = useState('');
  const node = project.nodes.find((n) => n.id === address);
  const service = address.startsWith('u-');
  const meta = (service && node?.unit?.as_meta) || [];
  const [rows, setRows] = useState(() =>
    (node?.assumptions || []).map((text, i) => ({ t: text, ...(meta[i] || {}), key: i })));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  if (!node) return null;
  const change = (i, key, value) => setRows(rows.map((r, j) => (j === i ? { ...r, [key]: value } : r)));
  const save = async (ev) => {
    ev?.preventDefault();
    setError('');
    if (!task) return setError(t('Choose the task the draft belongs to.'));
    const kept = rows.map((r) => ({ ...r, t: r.t.trim() })).filter((r) => r.t);
    const values = { assumptions: kept.map((r) => r.t) };
    if (service) {
      const asMeta = kept.map(({ t: _text, key: _key, ...rest }) => Object.fromEntries(Object.entries(rest).filter(([, v]) => v !== '' && v != null)));
      values.unit = { ...(node.unit || {}), as_meta: asMeta };
    }
    if (JSON.stringify(values.assumptions) === JSON.stringify(node.assumptions || []) &&
      (!service || JSON.stringify(values.unit.as_meta) === JSON.stringify(meta))) return onClose();
    setBusy(true);
    try {
      const out = await propose({
        project_id: project.id, task_id: task, base_revision: project.revision,
        operations: [{ op: 'update', kind: 'node', id: address, values }],
        reason: t('Change the assumptions of {name}', { name: title }),
      });
      onDraft({ ...out, task_id: task });
    } catch (e) {
      setError(e.message);
      setBusy(false);
    }
  };
  return (
    <Dialog title={t('Own assumptions: {name}', { name: title })} onClose={onClose}>
      <form className="sys-edit-form" onSubmit={save}>
        <p className="sys-flink-note">{service
          ? t('The assumptions of the service: what holds for all of its threads and functions.')
          : t('The assumptions of the step: what this step relies on.')}</p>
        <ol className="sys-edit-list">
          {rows.map((r, i) => (
            <li key={r.key}>
              <textarea rows={2} value={r.t} aria-label={t('Assumption {number}', { number: i + 1 })} onChange={(ev) => change(i, 't', ev.target.value)} />
              {service && (
                <div className="sys-edit-row">
                  <select aria-label={t('State')} value={r.v || 'zal'} onChange={(ev) => change(i, 'v', ev.target.value)}>
                    {STATES.map(([v, name]) => <option key={v} value={v}>{name}</option>)}
                  </select>
                  <input aria-label={t('Source')} placeholder={t('Source, e.g. a file or a document')} value={r.src || ''} onChange={(ev) => change(i, 'src', ev.target.value)} />
                </div>
              )}
              <button type="button" className="btn small" aria-label={t('Remove')} title={t('Remove')} onClick={() => setRows(rows.filter((_, j) => j !== i))}><Trash2 size={14} /></button>
            </li>
          ))}
        </ol>
        <div>
          <button type="button" className="btn small" onClick={() => setRows([...rows, { t: '', v: 'zal', key: Date.now() }])}>
            <Plus size={14} /> {t('Add an assumption')}
          </button>
        </div>
        <TaskField tasks={tasks} value={task} onChange={setTask} />
        {error && <p className="sys-err" role="alert">{error}</p>}
        <footer className="sys-edit-actions">
          <span />
          <button type="button" className="btn small" disabled={busy} onClick={onClose}>{t('Cancel')}</button>
          <button type="submit" className="btn small primary" disabled={busy}>{t('Save as a draft')}</button>
        </footer>
        <p className="sys-flink-note">{t('Saving makes a draft of the task, decided in the window of the task.')}</p>
      </form>
    </Dialog>
  );
}

const STATE_NAMES = Object.fromEntries(STATES);

/** The texts and states of one element of the System (a service, a thread, a function, a step, an exchange, a
 * meeting point or a scenario), corrected by hand. Only the fields that changed go to the server, as one update of
 * the element. The form keeps the element and the revision it opened with, so whatever the page reads meanwhile, the
 * change is compared with what the owner saw; when an approved draft changed the element since, the server refuses
 * the change and onReload reads the System again. */
export function ElementFieldsEditor({ pid, ix, tasks, revision, address, onDraft, onReload, onClose }) {
  const [task, setTask] = useState('');
  const [base] = useState(() => ({ found: unitItem(ix, address), title: describe(ix, address)?.title || address, revision }));
  const { found, title } = base;
  const [values, setValues] = useState(() => (found ? formValues(found.kind, found.item) : {}));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [stale, setStale] = useState(false);
  if (!found) return null;
  const fields = unitForm(found.kind);
  const set = (key, value) => setValues((v) => ({ ...v, [key]: value }));
  const save = async (ev) => {
    ev?.preventDefault();
    setError('');
    if (!task) return setError(t('Choose the task the draft belongs to.'));
    const missing = missingField(found.kind, values);
    if (missing) return setError(t('Fill in the field “{field}”.', { field: missing.label }));
    const change = unitChange(address, found.kind, found.item, values);
    if (!change.operations.length) return onClose();
    setBusy(true);
    try {
      const out = await changeUnits(pid, {
        expected_revision: base.revision, operations: change.operations, task_id: task,
        reason: t('Change of “{name}”: {fields}', { name: title, fields: change.fields.join(', ') }),
      });
      onDraft({ id: out.proposal.id, task_id: task });
    } catch (e) {
      // 409: an approved draft changed this element after the page read it. The server's words are for agents.
      setStale(e.status === 409);
      setError(e.status === 409 ? t('This element changed after the page read it, so the change was not saved.') : e.message);
      setBusy(false);
    }
  };
  const choiceName = (f, value) => (value === '' ? t('not set') : f.key === 'life' ? LIFE_LABELS[value] : STATE_NAMES[value]) || value;
  return (
    <Dialog title={t('Edit: {name}', { name: title })} onClose={onClose}>
      <form className="sys-edit-form" onSubmit={save}>
        {fields.map((f, i) => (
          <label className="field" key={f.key}>
            {f.label}
            {f.type === 'text' ? (
              <textarea rows={4} autoFocus={i === 0} value={values[f.key]} onChange={(ev) => set(f.key, ev.target.value)} />
            ) : f.type === 'choice' ? (
              <select value={values[f.key]} onChange={(ev) => set(f.key, ev.target.value)}>
                {/* A state the model holds outside the list stays choosable, so opening the form changes nothing. */}
                {[...f.choices, ...(f.choices.includes(values[f.key]) ? [] : [values[f.key]])].map((c) => (
                  <option key={c} value={c}>{choiceName(f, c)}</option>
                ))}
              </select>
            ) : (
              <input autoFocus={i === 0} value={values[f.key]} required={Boolean(f.required)} onChange={(ev) => set(f.key, ev.target.value)} />
            )}
            {f.hint && <small className="sys-flink-note">{f.hint}</small>}
          </label>
        ))}
        <TaskField tasks={tasks} value={task} onChange={setTask} />
        {error && <p className="sys-err" role="alert">{error}</p>}
        <footer className="sys-edit-actions">
          {stale && onReload && (
            <button type="button" className="btn small" onClick={onReload} title={t('Closes the form and shows the element as it is now')}>
              {t('Read the System again')}
            </button>
          )}
          <span />
          <button type="button" className="btn small" disabled={busy} onClick={onClose}>{t('Cancel')}</button>
          <button type="submit" className="btn small primary" disabled={busy || stale}>{t('Save as a draft')}</button>
        </footer>
        <p className="sys-flink-note">{t('Saving makes a draft of the task, decided in the window of the task.')}</p>
      </form>
    </Dialog>
  );
}
