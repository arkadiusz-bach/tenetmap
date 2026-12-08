import React, { useEffect, useRef, useState } from 'react';
import { Plus, Trash2, X } from 'lucide-react';
import { t } from './i18n.mjs';
import MarkdownEditor from './MarkdownEditor.jsx';
import { describe, unitItem } from './system.mjs';
import { assumptionPlaces, featureGroups, formValues, freePosition, missingField, newScenarioFields, newScenarioRequest, unitChange, unitForm } from './systemEdit.mjs';
import { LIFE_LABELS } from './SystemStates.jsx';

// Editing what the System shows from the map: the project's assumptions and the product functions (task T-28), and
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
async function changeUnits(pid, { method = 'POST', path = '/change', body }) {
  const res = await fetch('/api/projects/' + encodeURIComponent(pid) + '/units' + path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  });
  const data = await res.json();
  if (!res.ok) throw Object.assign(Error(data.error || t('Connection error.')), { status: res.status });
  return data;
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
export function AssumptionEditor({ project, node, onDraft, onClose }) {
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
      onDraft(await propose({ project_id: project.id, base_revision: project.revision, operations, reason }));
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
        <p className="sys-flink-note">{t('Saving makes a draft of the map, which opens here for a decision. A binding assumption changes only after approval.')}</p>
      </form>
    </Dialog>
  );
}

/** The form of one product function or group of them: new when f is null. */
export function FeatureEditor({ project, features, f, onDraft, onClose }) {
  const node = f ? project.nodes.find((n) => n.id === f.id) : null;
  const groups = featureGroups(features).filter((g) => g.id !== f?.id);
  const [form, setForm] = useState(() => ({
    label: node?.label || '',
    description: node?.description || '',
    parent: node ? node.parent || '' : groups[0]?.id || '',
    group: node ? node.type === 'group' : false,
  }));
  const [removing, setRemoving] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const save = async (ev) => {
    ev?.preventDefault();
    setError('');
    let operations;
    let reason;
    if (removing) {
      operations = [{ op: 'remove', kind: 'node', id: node.id }];
      reason = t('Remove the product function “{label}”', { label: node.label });
    } else {
      const label = form.label.trim();
      if (!label) return setError(t('Enter the name of the product function.'));
      const values = { label, description: form.description.trim(), parent: form.parent || null };
      if (node) {
        for (const key of Object.keys(values)) if ((node[key] ?? (key === 'description' ? '' : null)) === values[key]) delete values[key];
        if (!Object.keys(values).length) return onClose();
        operations = [{ op: 'update', kind: 'node', id: node.id, values }];
        reason = values.parent !== undefined && !values.label
          ? t('Move the product function “{label}” to another group', { label })
          : t('Change the product function “{label}”', { label });
      } else {
        const peers = project.nodes.filter((n) => (n.parent ?? null) === values.parent);
        operations = [{ op: 'add', kind: 'node', id: crypto.randomUUID(),
          values: { ...values, type: form.group ? 'group' : 'action', assumptions: [], ...freePosition(peers) } }];
        reason = t('Add the product function “{label}”', { label });
      }
    }
    setBusy(true);
    try {
      onDraft(await propose({ project_id: project.id, base_revision: project.revision, operations, reason }));
    } catch (e) {
      setError(e.message);
      setBusy(false);
    }
  };
  const children = node ? project.nodes.filter((n) => n.parent === node.id).length : 0;
  return (
    <Dialog title={node ? t('Edit the product function') : t('New product function')} onClose={onClose}>
      <form className="sys-edit-form" onSubmit={save}>
        {removing ? (
          <p>
            {t('“{label}” is removed from the map together with its link to the System.', { label: node.label })}{' '}
            {children > 0 && t('It holds {count} other elements; they are removed with it.', { count: children })}
          </p>
        ) : (
          <>
            <label className="field">
              {t('Name')}
              <input autoFocus value={form.label} maxLength={200} onChange={(ev) => setForm({ ...form, label: ev.target.value })}
                placeholder={t('What the product does, e.g. Share a link')} />
            </label>
            <label className="field">
              {t('Group')}
              <select value={form.parent} onChange={(ev) => setForm({ ...form, parent: ev.target.value })}>
                <option value="">{t('No group (top level)')}</option>
                {groups.map((g) => <option key={g.id} value={g.id}>{g.path}</option>)}
              </select>
            </label>
            {!node && (
              <label className="field checkbox">
                <input type="checkbox" checked={form.group} onChange={(ev) => setForm({ ...form, group: ev.target.checked })} />
                {t('A group of product functions, not a single function')}
              </label>
            )}
            <div className="field">
              {t('Description')}
              <MarkdownEditor value={form.description} onChange={(v) => setForm((x) => ({ ...x, description: v }))} onSubmit={save}
                label={t('Description')} placeholder={t('What the user gets from it, in Markdown')} />
            </div>
          </>
        )}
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
        <p className="sys-flink-note">{t('Saving makes a draft of the map, which opens here for a decision.')}</p>
      </form>
    </Dialog>
  );
}

const STATES = [['kod', t('in the code')], ['plan', t('from the plan')], ['zal', t('assumed')], ['brak', t('not in the code')]];

/** The own assumptions of a service or a step of the System. A service keeps the id, state and source of each beside
 * its text (unit.as_meta, in the same order); a step keeps only texts. */
export function ElementAssumptionsEditor({ project, address, title, onDraft, onClose }) {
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
      onDraft(await propose({
        project_id: project.id, base_revision: project.revision,
        operations: [{ op: 'update', kind: 'node', id: address, values }],
        reason: t('Change the assumptions of {name}', { name: title }),
      }));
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
        {error && <p className="sys-err" role="alert">{error}</p>}
        <footer className="sys-edit-actions">
          <span />
          <button type="button" className="btn small" disabled={busy} onClick={onClose}>{t('Cancel')}</button>
          <button type="submit" className="btn small primary" disabled={busy}>{t('Save as a draft')}</button>
        </footer>
        <p className="sys-flink-note">{t('Saving makes a draft of the map, which opens here for a decision.')}</p>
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
export function ElementFieldsEditor({ pid, ix, revision, address, newScenario = false, initialize = false, onDraft, onReload, onClose }) {
  const [base] = useState(() => newScenario
    ? { found: { kind: 'scenario', item: { life: 'planned' } }, id: crypto.randomUUID(), revision, initialize }
    : { found: unitItem(ix, address), title: describe(ix, address)?.title || address, revision });
  const { found, title } = base;
  const [values, setValues] = useState(() => (found ? formValues(found.kind, found.item) : {}));
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [stale, setStale] = useState(false);
  if (!found) return null;
  const fields = newScenario ? newScenarioFields() : unitForm(found.kind);
  const set = (key, value) => setValues((v) => ({ ...v, [key]: value }));
  const save = async (ev) => {
    ev?.preventDefault();
    setError('');
    const missing = missingField(found.kind, values, fields);
    if (missing) return setError(t('Fill in the field “{field}”.', { field: missing.label }));
    let request;
    if (newScenario) request = newScenarioRequest(base.id, values, base.revision, base.initialize);
    else {
      const change = unitChange(address, found.kind, found.item, values);
      if (!change.operations.length) return onClose();
      request = { body: { expected_revision: base.revision, operations: change.operations,
        reason: t('Change of “{name}”: {fields}', { name: title, fields: change.fields.join(', ') }) } };
    }
    setBusy(true);
    try {
      const out = await changeUnits(pid, request);
      onDraft({ id: out.proposal.id }, newScenario ? 'w-' + base.id : undefined);
    } catch (e) {
      // 409: an approved draft changed this element after the page read it. The server's words are for agents.
      setStale(e.status === 409);
      setError(e.status === 409 ? t('This element changed after the page read it, so the change was not saved.') : e.message);
      setBusy(false);
    }
  };
  const choiceName = (f, value) => (value === '' ? t('not set') : f.key === 'life' ? LIFE_LABELS[value] : STATE_NAMES[value]) || value;
  return (
    <Dialog title={newScenario ? t('New scenario') : t('Edit: {name}', { name: title })} onClose={onClose}>
      <form className="sys-edit-form" onSubmit={save}>
        {fields.map((f, i) => (
          <label className="field" key={f.key}>
            {f.label}
            {f.type === 'text' ? (
              <textarea rows={newScenario ? 2 : 4} required={Boolean(f.required)} autoFocus={i === 0} value={values[f.key]} onChange={(ev) => set(f.key, ev.target.value)} />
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
        <p className="sys-flink-note">{t('Saving makes a draft of the map, which opens here for a decision.')}</p>
      </form>
    </Dialog>
  );
}
