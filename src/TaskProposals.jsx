import React, { useState } from 'react';
import { Check, X } from 'lucide-react';
import { FieldDiff } from './TextDiff.jsx';
import { FIELD_NAMES, shown } from './TaskTimeline.jsx';
import { language, t } from './i18n.mjs';
import { usePage } from './shell/PageContext.jsx';
import { cycleTitle } from './tasks/fields.mjs';
import './taskProposals.css';

// Changes of a task's fields that a member proposed (propose_task_change over MCP). The owner sees the old and the
// new value of each field and accepts the whole proposal or rejects it; a field changed since then makes it stale.
// The iterations are named from the page's project (usePage), the project of the task window.
// The texts of a task show as the diff of a draft (TEN-86, TEN-133): side by side, the changed words marked, the
// unchanged lines folded; a short title inline, old → new. The other fields name their old and new value.
const TEXTS = new Set(['label', 'description', 'criteria']);
const NO_CYCLES = [];

// A proposed iteration (the field cycle) as the iteration menus name it, "Iteration 3 · Name", or none; one the
// project no longer has is "(deleted)", as in the history (fieldValue in src/tasks/eventText.mjs). cycles is null
// outside a project's page, where only the ID is known.
function iterationValue(value, cycles) {
  if (!value) return t('No iteration');
  if (!cycles) return String(value);
  const cycle = cycles.find((item) => item.id === value);
  return cycle ? cycleTitle(cycle) : t('(deleted)');
}

function Value({ field, value, kind, cycles }) {
  return <span className={'tp-value ' + kind}>{field === 'cycle' ? iterationValue(value, cycles) : shown(field, value)}</span>;
}

/**
 * The fields a proposal changes, each by its name: a text as a diff, any other field as its old → new value. Used by
 * the task window and by the entry of the proposal in the Inbox. cycles names the iterations, null where unknown.
 */
export function TaskChangeFields({ changes, cycles = null }) {
  return (
    <dl className="tp-fields">
      {Object.entries(changes || {}).map(([field, [before, after]]) => (
        <React.Fragment key={field}>
          <dt>{FIELD_NAMES[field] || field}</dt>
          <dd className={TEXTS.has(field) ? 'tp-diff' : undefined}>
            {TEXTS.has(field) ? <FieldDiff field={field} before={before} after={after} /> : (
              <>
                <Value field={field} value={before} kind="before" cycles={cycles} />
                <span className="tp-arrow" aria-hidden="true">→</span>
                <Value field={field} value={after} kind="after" cycles={cycles} />
              </>
            )}
          </dd>
        </React.Fragment>
      ))}
    </dl>
  );
}

function Proposal({ proposal, task, cycles, busy, request }) {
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
        <code className="tld-id" title={t('The ID of the proposal, as agents name it')}>{proposal.id}</code>
        <small className="muted">{new Date(proposal.time).toLocaleString(language)}</small>
      </div>
      {proposal.reason && <p className="tp-reason">{proposal.reason}</p>}
      <TaskChangeFields changes={proposal.changes} cycles={cycles} />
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
  const { project } = usePage();
  const cycles = project ? project.cycles || NO_CYCLES : null;
  const pending = (task.proposals || []).filter((p) => p.state === 'pending');
  if (!pending.length || !request) return null;
  return (
    <section className="tp-list" aria-label={t('Proposed changes')}>
      <h4>{t('Proposed changes')}</h4>
      {pending.map((proposal) => (
        <Proposal key={proposal.id} proposal={proposal} task={task} cycles={cycles} busy={busy} request={request} />
      ))}
    </section>
  );
}
