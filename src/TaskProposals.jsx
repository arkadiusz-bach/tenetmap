import React, { useState } from 'react';
import { Check, X } from 'lucide-react';
import Markdown from './Markdown.jsx';
import { FIELD_NAMES, shown } from './TaskTimeline.jsx';
import { language, t } from './i18n.mjs';
import './taskProposals.css';

// Changes of a task's fields that a member proposed (propose_task_change over MCP). The owner sees the old and the
// new value of each field and accepts the whole proposal or rejects it; a field changed since then makes it stale.
const LONG = new Set(['description', 'criteria']);

function Value({ field, value, kind }) {
  if (LONG.has(field) && value) return <Markdown className={'tp-text ' + kind}>{value}</Markdown>;
  return <span className={'tp-value ' + kind}>{shown(field, value)}</span>;
}

function Proposal({ proposal, task, busy, request }) {
  const [note, setNote] = useState('');
  const [rejecting, setRejecting] = useState(false);
  const stale = Object.entries(proposal.changes)
    .filter(([field, [before]]) => JSON.stringify(task[field] ?? null) !== JSON.stringify(before ?? null))
    .map(([field]) => FIELD_NAMES[field] || field);
  const decide = (action, extra = {}) =>
    request({ action, task_id: task.id, proposal_id: proposal.id, ...extra });
  return (
    <div className={'tp' + (stale.length ? ' stale' : '')}>
      <div className="tp-head">
        <b>{t('{name} proposes a change', { name: proposal.author })}</b>
        <small className="muted">{new Date(proposal.time).toLocaleString(language)}</small>
      </div>
      {proposal.reason && <p className="tp-reason">{proposal.reason}</p>}
      <dl className="tp-fields">
        {Object.entries(proposal.changes).map(([field, [before, after]]) => (
          <React.Fragment key={field}>
            <dt>{FIELD_NAMES[field] || field}</dt>
            <dd>
              <Value field={field} value={before} kind="before" />
              <span className="tp-arrow" aria-hidden="true">→</span>
              <Value field={field} value={after} kind="after" />
            </dd>
          </React.Fragment>
        ))}
      </dl>
      {stale.length > 0 && (
        <p className="tp-stale" role="status">
          {t('The task changed since then ({fields}). Reject it and ask for a new proposal.', { fields: stale.join(', ') })}
        </p>
      )}
      {rejecting ? (
        <div className="tp-actions">
          <input value={note} onChange={(e) => setNote(e.target.value)} maxLength={2000} autoFocus
            placeholder={t('Why not? The author sees it (optional).')} aria-label={t('Why not?')} />
          <button type="button" className="btn small" disabled={busy}
            onClick={() => decide('reject_change', note.trim() ? { note: note.trim() } : {})}>
            {t('Reject')}
          </button>
          <button type="button" className="btn small" onClick={() => setRejecting(false)}>{t('Cancel')}</button>
        </div>
      ) : (
        <div className="tp-actions">
          <button type="button" className="btn small primary" disabled={busy || stale.length > 0}
            onClick={() => decide('accept_change')}>
            <Check size={14} aria-hidden="true" /> {t('Accept the change')}
          </button>
          <button type="button" className="btn small" disabled={busy} onClick={() => setRejecting(true)}>
            <X size={14} aria-hidden="true" /> {t('Reject')}
          </button>
        </div>
      )}
    </div>
  );
}

export default function TaskProposals({ task, busy, request }) {
  const pending = (task.proposals || []).filter((p) => p.state === 'pending');
  if (!pending.length || !request) return null;
  return (
    <section className="tp-list" aria-label={t('Proposed changes')}>
      <h4>{t('Proposed changes')}</h4>
      {pending.map((proposal) => (
        <Proposal key={proposal.id} proposal={proposal} task={task} busy={busy} request={request} />
      ))}
    </section>
  );
}
