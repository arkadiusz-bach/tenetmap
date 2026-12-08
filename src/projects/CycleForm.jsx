import React, { useState } from 'react';
import { t, tn } from '../i18n.mjs';
import { escapeCloses } from './parts.jsx';
import { MAX_CYCLE_NAME, cycleProblem, daysBetween, isDay, nextCycleDates } from './projects.mjs';
import './projects.css';

// <CycleForm cycles cycle? day onSave onCancel />: the name (optional) and the dates of an iteration, new or (with
// cycle) changed. A new one is offered the days after the last one (nextCycleDates). The server refuses an iteration
// that ends before it starts or overlaps another; the form says so in the server's words as soon as the dates are
// known, and sends nothing then. onSave(values) answers whether the server took it; the form stays open when not.
export default function CycleForm({ cycles, cycle = null, day, onSave, onCancel }) {
  const [offered] = useState(() => (cycle ? { start: cycle.start, end: cycle.end } : nextCycleDates(cycles, day)));
  const [name, setName] = useState(cycle?.name || '');
  const [start, setStart] = useState(offered.start);
  const [end, setEnd] = useState(offered.end);
  const [tried, setTried] = useState(false);
  const [saving, setSaving] = useState(false);
  const values = { name: name.trim(), start, end };
  const problem = cycleProblem(cycles, values, cycle?.id);
  // An overlap or dates in the wrong order show at once; a missing date only after a try.
  const shown = problem && (tried || (isDay(start) && isDay(end))) ? problem : '';
  const length = isDay(start) && isDay(end) && start <= end ? daysBetween(start, end) + 1 : 0;

  async function submit(event) {
    event.preventDefault();
    setTried(true);
    if (problem || saving) return;
    setSaving(true);
    await onSave(cycle ? { id: cycle.id, ...values } : values);
    setSaving(false);
  }
  return (
    <form className="pj-form" aria-label={cycle ? t('Edit the iteration') : t('New iteration')} onSubmit={submit}
      onKeyDown={escapeCloses(onCancel)}>
      <div className="pj-form-row">
        <input className="pj-input pj-grow" autoFocus aria-label={t('Name')} placeholder={t('Name (optional)')}
          maxLength={MAX_CYCLE_NAME * 2} value={name} onChange={(event) => setName(event.target.value)} />
        <label className="pj-date-label">
          <span>{t('Start')}</span>
          <input className="pj-input" type="date" value={start} onChange={(event) => setStart(event.target.value)} />
        </label>
        <label className="pj-date-label">
          <span>{t('End')}</span>
          <input className="pj-input" type="date" value={end} onChange={(event) => setEnd(event.target.value)} />
        </label>
        {length > 0 && <span className="pj-muted">{tn('{count} day', '{count} days', length)}</span>}
      </div>
      {shown && <p className="pj-problem" role="alert">{shown}</p>}
      <div className="pj-form-actions">
        <button type="submit" className="btn small primary" disabled={saving}>
          {cycle ? t('Save') : t('Create iteration')}
        </button>
        <button type="button" className="btn small" onClick={onCancel}>{t('Cancel')}</button>
      </div>
    </form>
  );
}
