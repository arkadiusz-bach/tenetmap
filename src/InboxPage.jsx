import React, { useEffect, useRef, useState } from 'react';
import { ChevronDown, ChevronRight, CircleHelp, FilePen, GitPullRequest, History, Link2, ListChecks, ListFilter, Send, Trash2, TriangleAlert, X } from 'lucide-react';
import { conflictSteps } from './logicSignals.mjs';
import { t, tn } from './i18n.mjs';
import {
  alsoCounts, draftHeading, draftKindText, draftOfTask, inboxItemHref, inboxKinds, inboxRowKey, inboxTime, reasonBeyondHeading,
  staleBase, subjectsText, timelineName, triageMove,
} from './inbox.mjs';
import { useConfirm } from './shell/ConfirmDialog.jsx';
import { usePage } from './shell/PageContext.jsx';
import InlineEditor from './tasks/InlineEditor.jsx';
import './inboxPage.css';
import AssumptionFromAnswer from './AssumptionFromAnswer.jsx';
import { api } from './request.mjs';
import { TaskChangeFields } from './TaskProposals.jsx';
import { FIELD_NAMES } from './tasks/eventText.mjs';

const KINDS = {
  draft: { icon: GitPullRequest, name: () => t('Draft to decide') },
  result: { icon: ListChecks, name: () => t('Result to accept') },
  conflict: { icon: TriangleAlert, name: () => t('Conflict between tasks') },
  task_change: { icon: FilePen, name: () => t('Proposed change of a task') },
  question: { icon: CircleHelp, name: () => t('Question from an agent') },
  triage: { icon: ListFilter, name: () => t('New task in Triage') },
};
// What a draft changes, as its page names it (src/SystemPage.jsx).
const DRAFT_KINDS = { logic: () => t('Logic from the code'), assumptions: () => t('Assumptions'), elements: () => t('Elements of the System') };

// What a draft is beside its title: what it changes, the task it was made for, how many changes and its version.
// The decision is taken on its own page, under its changes, so the row only leads there.
export function DraftFacts({ item }) {
  const kinds = item.draft_kinds || [];
  if (item.assumption) return <AssumptionFromAnswer from={item.assumption} />;
  if (!kinds.length && !item.task_id && !item.changes) return null;
  return (
    <span className="inbox-draft">
      {kinds.map((k) => <span key={k} className="inbox-chip">{DRAFT_KINDS[k]?.() || k}</span>)}
      {item.task_id && (
        <span className="inbox-chip task" title={item.task_label || ''}>
          {t('Task')} {item.task_id}{item.task_label ? ' · ' + item.task_label : ''}
        </span>
      )}
      {item.changes > 0 && <span className="inbox-draft-n">{t('{count} changes', { count: item.changes })}</span>}
      {item.version > 1 && <span className="inbox-draft-n">{t('Version {version}', { version: item.version })}</span>}
      {item.subjects?.length > 0 && <span className="inbox-draft-n inbox-subjects">{t('Changes: {names}', { names: subjectsText(item.subjects) })}</span>}
      <DraftMarks draft={item} />
    </span>
  );
}

// What a draft cannot be decided as it is (TEN-125): it was read on an older revision of the map, so approving it may
// meet a conflict, or its task is in the trash.
export function DraftMarks({ draft }) {
  return (
    <>
      {staleBase(draft) && (
        <span className="inbox-chip stale" title={t('The project changed since the draft was written: approving it may meet a conflict.')}>
          <TriangleAlert size={12} aria-hidden="true" /> {t('Old base: revision {base}, project at {revision}', { base: draft.base_revision, revision: draft.revision })}
        </span>
      )}
      {draft.task_deleted && (
        <span className="inbox-chip trashed" title={t('The task of this draft is in the trash: restore the task, or reject the draft.')}>
          <Trash2 size={12} aria-hidden="true" /> {t('Task in the trash')}
        </span>
      )}
    </>
  );
}

// The drafts that wait in the task of an entry besides it, each by its ID and heading, so drafts of one task are
// told apart without opening them (TEN-125).
function OtherDrafts({ drafts }) {
  return (
    <ul className="inbox-drafts">
      {drafts.map((d) => (
        <li key={d.id} title={d.reason || ''}>
          <code className="inbox-id">{String(d.id).slice(0, 8)}</code> {draftHeading(d)}
          {d.subjects?.length > 0 && <small className="inbox-subjects"> · {subjectsText(d.subjects)}</small>}
          <DraftMarks draft={d} />
        </li>
      ))}
    </ul>
  );
}

// The link of an entry (TEN-125): it opens the inbox with this entry in view; a click copies it.
function ItemLink({ item }) {
  const [copied, setCopied] = useState(false);
  const href = inboxItemHref(item, globalThis.location?.search || '');
  return (
    <a className="inbox-link" href={href} title={copied ? t('Link copied') : t('Link to this entry')} aria-label={t('Link to this entry')}
      onClick={(e) => {
        e.preventDefault();
        const url = new URL(href, globalThis.location.href).toString();
        navigator.clipboard?.writeText(url).then(() => {
          setCopied(true);
          setTimeout(() => setCopied(false), 1500);
        }, () => {});
      }}>
      <Link2 size={13} aria-hidden="true" />{copied && <small> {t('Link copied')}</small>}
    </a>
  );
}

// The rest of what waits in the task of an entry, counted (TEN-72: one entry per task).
const ALSO_NAMES = {
  result: (n) => tn('{count} result', '{count} results', n),
  conflict: (n) => tn('{count} conflict', '{count} conflicts', n),
  triage: (n) => tn('{count} task in Triage', '{count} tasks in Triage', n),
  task_change: (n) => tn('{count} proposed change', '{count} proposed changes', n),
  question: (n) => tn('{count} question', '{count} questions', n),
  draft: (n) => tn('{count} draft', '{count} drafts', n),
};

// What happened in the task of an entry, newest first: drafts, results, questions, decisions and comments, read when
// the entry is opened.
function TaskTimeline({ item }) {
  const [read, setRead] = useState(null);
  useEffect(() => {
    let current = true;
    const q = new URLSearchParams({ project: item.project_id, task: item.task_id });
    api('/api/inbox/task?' + q).then(
      (data) => current && setRead({ list: data.timeline || [] }),
      (e) => current && setRead({ error: e.message }),
    );
    return () => { current = false; };
  }, [item.project_id, item.task_id, item.at, (item.also || []).length]);
  if (!read) return <p className="muted inbox-tl-note">{t('Loading…')}</p>;
  if (read.error) return <p className="sys-err">{read.error}</p>;
  if (!read.list.length) return <p className="muted inbox-tl-note">{t('Nothing happened in this task yet.')}</p>;
  return (
    <ol className="inbox-tl" aria-label={t('History of the task, newest first')}>
      {read.list.map((e, i) => (
        <li key={i} className={'inbox-tl-row ev-' + e.event + (e.status ? ' st-' + e.status : '')}>
          <span className="inbox-tl-head">
            <b>{timelineName(e)}</b>
            {e.actor ? ' · ' + e.actor : ''}
            {e.at ? ' · ' + inboxTime(e.at) : ''}
            {e.event === 'draft' && e.id && <>{' · '}<code className="inbox-id">{String(e.id).slice(0, 8)}</code></>}
          </span>
          {e.text && <span className="inbox-tl-text">{e.text}</span>}
        </li>
      ))}
    </ol>
  );
}

const FILTERS = ['all', 'draft', 'result', 'task_change', 'question', 'triage'];
const FILTER_NAMES = {
  all: () => t('All'),
  draft: () => t('Drafts'),
  result: () => t('Results'),
  task_change: () => t('Changes'),
  question: () => t('Questions'),
  triage: () => t('Triage'),
};

// Where the task of an entry meets main or another open task on the same step (TEN-103), one line each.
function InboxConflicts({ list }) {
  return (
    <span className="inbox-conflicts">
      {list.map((c, i) => (
        <small key={i} className={'inbox-conflict' + (c.main ? ' main' : '')}>
          <TriangleAlert size={13} aria-hidden="true" />{' '}
          {c.main
            ? t('Conflict with main in {scenario}: {steps}.', { scenario: c.scenario_label || c.scenario, steps: conflictSteps(c) })
            : t('Conflict with {task} in {scenario}: {steps}.', { task: c.other, scenario: c.scenario_label || c.scenario, steps: conflictSteps(c) })}
        </small>
      ))}
    </span>
  );
}

// A refusal with an optional note, asked in place: the reason a new task in Triage is declined with, or the note a
// proposed change of a task is rejected with. Escape closes it, after a question when a note is typed.
function RefusalForm({ value, onChange, busy, onSubmit, onClose, returnTo, placeholder, label, submitLabel, closeLabel }) {
  return (
    <InlineEditor onCancel={onClose} returnTo={returnTo} dirty={Boolean(value?.trim())}>
      <form className="inbox-answer" onSubmit={(e) => {
        e.preventDefault();
        if (!busy) onSubmit();
      }}>
        <textarea value={value} onChange={(e) => onChange(e.target.value)} rows={2}
          placeholder={placeholder} aria-label={label} />
        <div className="inbox-answer-tools">
          <button type="submit" className="btn small danger" aria-disabled={busy || undefined}>{submitLabel}</button>
          <button type="button" className="btn small" onClick={onClose}>{closeLabel}</button>
        </div>
      </form>
    </InlineEditor>
  );
}

// One thing that waits for the owner, with the decision taken right here: a result is accepted, a proposed
// change is accepted or rejected, a question is answered without opening the task, and a new task in Triage is
// accepted into To do or declined (canceled, with an optional reason).
function InboxRow({ item, busy, request, onOpen, focused }) {
  const [answer, setAnswer] = useState(null);
  const [reason, setReason] = useState(null);
  const [rejection, setRejection] = useState(null);
  const declineButton = useRef(null);
  const rejectButton = useRef(null);
  const [confirmDialog, askToConfirm] = useConfirm();
  const [history, setHistory] = useState(false);
  const [showChange, setShowChange] = useState(false);
  const also = alsoCounts(item);
  const { openProject } = usePage();
  const kind = KINDS[item.kind] || KINDS.question;
  const Icon = kind.icon;
  const send = (path, body) => request(path, { ...body, project_id: item.project_id });
  // A saved decision closes the answer form; after a refusal the form keeps the text for another try.
  const onDone = (pending) => pending.then((saved) => saved && setAnswer(null));
  const triaged = (status, extra = {}) => send('/api/task', triageMove(item, status, extra));
  return (
    <li className={'inbox-row ' + item.kind + (focused ? ' focused' : '')} id={'inbox-' + inboxRowKey(item)}>
      <span className="inbox-kind" title={item.kind === 'draft' ? draftKindText(item) : kind.name()}>
        <Icon size={16} aria-hidden="true" />
      </span>
      <div className="inbox-main">
        <strong>{item.kind === 'draft' ? draftHeading(item) : item.label || item.id} <ItemLink item={item} /></strong>
        {item.kind === 'draft' && reasonBeyondHeading(item) && <small className="inbox-reason" title={item.label}>{item.label}</small>}
        <small>
          {item.kind === 'draft' ? draftKindText(item) : kind.name()}
          {item.actor ? ' · ' + item.actor : ''}
          {item.project_name ? ' · ' + item.project_name : ''}
          {item.at ? ' · ' + inboxTime(item.at) : ''}
          {(item.kind === 'draft' || item.kind === 'task_change') && (
            <>{' · '}<code className="inbox-id" title={t('The ID, as agents name it')}>{item.kind === 'draft' ? String(item.id).slice(0, 8) : item.id}</code></>
          )}
        </small>
        {item.kind === 'draft' && <DraftFacts item={item} />}
        {item.kind !== 'draft' && item.kind !== 'triage' && item.task_id && (
          <span className="inbox-draft">
            <span className="inbox-chip task" title={item.task_label || ''}>{t('Task')} {item.task_id}</span>
          </span>
        )}
        {item.conflicts?.length > 0 && <InboxConflicts list={item.conflicts} />}
        {also.length > 0 && (
          <small className="inbox-also">
            {t('Also waiting in this task:')} {also.map((a) => ALSO_NAMES[a.kind](a.count)).join(', ')}
          </small>
        )}
        {item.drafts?.length > 0 && <OtherDrafts drafts={item.drafts} />}
        {item.kind === 'task_change' && item.reason && <small className="inbox-reason">{item.reason}</small>}
        {item.kind === 'task_change' && item.changes && Object.keys(item.changes).length > 0 && (
          <>
            <button type="button" className="linklike inbox-tl-toggle" aria-expanded={showChange} onClick={() => setShowChange((v) => !v)}>
              {showChange ? <ChevronDown size={13} aria-hidden="true" /> : <ChevronRight size={13} aria-hidden="true" />}
              <FilePen size={13} aria-hidden="true" /> {t('What it changes: {fields}', { fields: Object.keys(item.changes).map((f) => FIELD_NAMES[f] || f).join(', ') })}
            </button>
          </>
        )}
        {item.task_id && item.kind !== 'triage' && (
          <button type="button" className="linklike inbox-tl-toggle" aria-expanded={history} onClick={() => setHistory((v) => !v)}>
            {history ? <ChevronDown size={13} aria-hidden="true" /> : <ChevronRight size={13} aria-hidden="true" />}
            <History size={13} aria-hidden="true" /> {t('History of the task')}
          </button>
        )}
        {history && <TaskTimeline item={item} />}
        {answer !== null && (
          <form className="inbox-answer" onSubmit={(e) => {
            e.preventDefault();
            const text = answer.trim();
            if (!text || busy) return;
            onDone(send('/api/question', { action: 'answer', question_id: item.id, text }));
          }}>
            <textarea value={answer} onChange={(e) => setAnswer(e.target.value)} rows={2} autoFocus
              placeholder={t('Write the answer')} aria-label={t('Write the answer')} />
            <div className="inbox-answer-tools">
              <button type="submit" className="btn small" disabled={busy || !answer.trim()}>
                <Send size={13} aria-hidden="true" /> {t('Answer')}
              </button>
              <button type="button" className="btn small" onClick={() => setAnswer(null)}>
                <X size={13} aria-hidden="true" /> {t('Cancel')}
              </button>
            </div>
          </form>
        )}
        {item.kind === 'triage' && reason !== null && (
          <RefusalForm value={reason} onChange={setReason} busy={busy} returnTo={declineButton}
            placeholder={t('Why it will not be done (optional)')} label={t('Reason (optional)')}
            submitLabel={t('Decline')} closeLabel={t('Keep the task')}
            onClose={() => setReason(null)}
            onSubmit={() => triaged('canceled', { feedback: reason.trim() }).then((saved) => saved && setReason(null))} />
        )}
        {item.kind === 'task_change' && rejection !== null && (
          <RefusalForm value={rejection} onChange={setRejection} busy={busy} returnTo={rejectButton}
            placeholder={t('Note of the rejection (optional)')} label={t('Note of the rejection (optional)')}
            submitLabel={t('Reject the change')} closeLabel={t('Cancel')}
            onClose={() => setRejection(null)}
            onSubmit={() => send('/api/task', {
              action: 'reject_change', task_id: item.task_id, proposal_id: item.id, note: rejection.trim(),
            }).then((saved) => saved && setRejection(null))} />
        )}
      </div>
      <div className="inbox-actions">
        {item.kind === 'result' && (
          <button type="button" className="btn small primary" disabled={busy || item.drafts?.length > 0}
            title={item.drafts?.length ? t('A change of the diagrams of this task waits for a decision: open the task and decide it first.') : undefined}
            onClick={async () => {
              const yes = await askToConfirm({
                title: t('Accept the result without reading it?'),
                confirmLabel: t('Accept the result'),
              });
              if (yes) onDone(send('/api/task', { action: 'review', task_id: item.task_id, decision: 'accept', feedback: '' }));
            }}>
            {t('Accept the result')}
          </button>
        )}
        {item.kind === 'task_change' && (
          <>
            <button type="button" className="btn small primary" disabled={busy}
              onClick={() => onDone(send('/api/task', { action: 'accept_change', task_id: item.task_id, proposal_id: item.id }))}>
              {t('Accept the change')}
            </button>
            <button ref={rejectButton} type="button" className="btn small" disabled={busy} aria-expanded={rejection !== null}
              onClick={() => setRejection(rejection === null ? '' : null)}>
              {t('Reject the change')}
            </button>
          </>
        )}
        {item.kind === 'triage' && (
          <>
            <button type="button" className="btn small primary" aria-disabled={busy || undefined}
              onClick={() => !busy && triaged('todo')}>
              {t('Accept')}
            </button>
            <button ref={declineButton} type="button" className="btn small" aria-expanded={reason !== null}
              onClick={() => setReason(reason === null ? '' : null)}>
              {t('Decline')}
            </button>
            <button type="button" className="btn small" onClick={() => openProject(item.project_id, 'triage')}>
              {t('Open Triage')}
            </button>
          </>
        )}
        {item.kind === 'question' && answer === null && (
          <button type="button" className="btn small" disabled={busy} onClick={() => setAnswer('')}>
            {t('Answer')}
          </button>
        )}
        <button type="button" className={'btn small' + (item.kind === 'draft' ? ' primary' : '')}
          onClick={() => { setAnswer(null); onOpen(item); }}>
          {draftOfTask(item) ? t('Open the task and decide') : item.kind === 'draft' ? t('Open the draft and decide') : t('Open the item')}
        </button>
      </div>
      {confirmDialog}
      {/* the diff of a proposed change takes the whole width of the entry, under its actions (TEN-133) */}
      {showChange && <div className="inbox-change"><TaskChangeFields changes={item.changes} /></div>}
    </li>
  );
}

// The owner's inbox as a page: everything that waits for a decision in this project or in all of them, with
// the decision taken in place. The bell in the top bar stays as the shortcut to here.
// request(path, body) resolves to true once the change is saved, and to nothing after an error, which the app shows.
// kind, from the address (?kind=draft), is the filter it opens with: the Drafts the System's menu used to list.
export default function InboxPage({ inbox, current, busy, request, onOpen, kind: firstKind = 'all', focus = '' }) {
  const [scope, setScopeState] = useState(() => {
    try {
      return localStorage.getItem('inboxPage.scope') === 'all' ? 'all' : 'project';
    } catch {
      return 'project';
    }
  });
  const setScope = (value) => {
    setScopeState(value);
    try {
      localStorage.setItem('inboxPage.scope', value);
    } catch {
      // Without storage the choice lasts until the page reloads.
    }
  };
  const [kind, setKind] = useState(FILTERS.includes(firstKind) ? firstKind : 'all');
  // an entry the address names (?item=, TEN-125) shows whatever the filters, and comes into view once
  const focused = (item) => Boolean(focus) && inboxRowKey(item) === focus;
  const inScope = (inbox?.items || []).filter((item) => scope === 'all' || item.project_id === current || focused(item));
  const shown = useRef('');
  useEffect(() => {
    if (!focus || shown.current === focus) return;
    const row = document.getElementById('inbox-' + focus);
    if (row) {
      shown.current = focus;
      row.scrollIntoView({ block: 'center' });
    }
  });
  const counts = { all: inScope.length };
  for (const item of inScope) for (const k of inboxKinds(item)) counts[k] = (counts[k] || 0) + 1;
  const items = inScope.filter((item) => kind === 'all' || inboxKinds(item).includes(kind) || focused(item));
  const total = scope === 'all' ? inbox?.total || 0 : inbox?.counts?.[current] || 0;
  return (
    <section className="inbox-page listboard">
      <div className="listbar">
        <h2>{t('Inbox')}</h2>
        <span className="inbox-scope" role="group" aria-label={t('Which projects')}>
          <button type="button" aria-pressed={scope !== 'all'} onClick={() => setScope('project')}>
            {t('This project')}
          </button>
          <button type="button" aria-pressed={scope === 'all'} onClick={() => setScope('all')}>
            {t('All projects')}
          </button>
        </span>
      </div>
      <div className="inbox-filters" role="group" aria-label={t('Kind of work')}>
        {FILTERS.map((key) => (
          <button key={key} type="button" className={'workchip' + (kind === key ? ' sel' : '')}
            aria-pressed={kind === key} onClick={() => setKind(key)}>
            {FILTER_NAMES[key]()}
            {counts[key] > 0 && <b>{counts[key]}</b>}
          </button>
        ))}
      </div>
      {items.length ? (
        <ul className="inbox-rows">
          {items.map((item) => (
            <InboxRow key={inboxRowKey(item)} item={item} busy={busy} request={request} onOpen={onOpen} focused={focused(item)} />
          ))}
        </ul>
      ) : (
        <p className="muted">
          {total
            ? t('Nothing waits for you in this view.')
            : t('Drafts, results, proposed changes of tasks, questions from agents and new tasks in Triage show up here.')}
        </p>
      )}
      {inbox?.items?.length >= 200 && (
        <p className="muted">{t('The newest 200 items show here; the counts cover everything.')}</p>
      )}
    </section>
  );
}
