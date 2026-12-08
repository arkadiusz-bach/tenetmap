import React, { useEffect, useId, useRef, useState } from 'react';
import { Bot, NotebookText, Plus } from 'lucide-react';
import { usePage } from '../shell/PageContext.jsx';
import { memoryNoteSaved } from '../shell/requests.mjs';
import { t } from '../i18n.mjs';
import { KnowledgeDigest } from './KnowledgeDigest.jsx';
import NoteForm from './NoteForm.jsx';
import { digestParts, notePageParams } from './notes.mjs';
import { createNote, readKnowledge } from './notesApi.mjs';
import './notes.css';

// The card of what the next agent will get, for a task (the task window) or a map element (the element panel): the
// digest the server hands an agent, a compact form to add a note to it, and a link to every note of the subject on the
// memory page. A server without the knowledge (Atlas off, no access) leaves one line saying so, and the window around
// the card works as before.
//
//   <KnowledgeCard variant projectId project subject newNote emptyText allLabel allParams refreshKey? />
//
// variant: 'task' (a card of the task window) or 'element' (a part of the element panel). subject: {task} or
// {element}, the id the knowledge is read for. newNote: the starting values of the form ({category, taskId} or
// {category, elementId}). allParams: the params of the memory page that list the subject's notes. refreshKey: the
// digest is read again when it changes (the task or the map changed).
export default function KnowledgeCard({ variant, projectId, project, subject, newNote, emptyText, allLabel, allParams, refreshKey = '' }) {
  const { openPage } = usePage();
  const [state, setState] = useState({ key: '', knowledge: null, error: '' });
  const [reload, setReload] = useState(0);
  const [adding, setAdding] = useState(false);
  const [focusAdd, setFocusAdd] = useState(false);
  const addButton = useRef(null);
  const heading = useRef(null);
  // Retry pressed: once the digest comes, the button is gone, and the focus goes to the card's heading.
  const retried = useRef(false);
  const headingId = useId();
  const key = projectId + '\n' + (subject.task ? 'task ' + subject.task : 'element ' + subject.element);

  useEffect(() => {
    let current = true;
    readKnowledge(projectId, subject).then(
      (knowledge) => current && setState({ key, knowledge, error: '' }),
      (failure) => current && setState({ key, knowledge: null, error: failure?.message || String(failure) }),
    );
    return () => {
      current = false;
    };
  }, [key, refreshKey, reload]);

  useEffect(() => {
    if (!retried.current || state.key !== key || state.error) return;
    retried.current = false;
    const active = document.activeElement;
    if (!active || active === document.body || !active.isConnected) heading.current?.focus();
  }, [state]);

  // A closed form gives the focus back to the button that opened it.
  useEffect(() => {
    if (!focusAdd || adding) return;
    setFocusAdd(false);
    addButton.current?.focus();
  }, [focusAdd, adding]);

  // The digest of another subject is never shown, not even while this one loads.
  const shown = state.key === key ? state : null;
  const parts = shown?.knowledge ? digestParts(shown.knowledge) : null;
  const failed = Boolean(shown?.error);
  const title = t('What the next agent will get');
  const count = parts?.count || 0;
  const closeForm = () => {
    setAdding(false);
    setFocusAdd(true);
  };

  const body = (
    <div className="nt-card-body">
      {!shown && <p className="nt-muted">{t('Reading what agents get…')}</p>}
      {failed && (
        <p className="nt-muted">
          {t('Knowledge is unavailable.')} <span className="nt-reason">{shown.error}</span>
        </p>
      )}
      {parts && !count && <p className="nt-muted">{emptyText}</p>}
      {parts && count > 0 && (
        <KnowledgeDigest knowledge={shown.knowledge}
          onOpenNote={(note) => openPage('atlas-memory', notePageParams(note))}
          onOpenPage={(slug) => openPage('kb', { slug })}
          onOpenArtifact={(slug) => openPage('atlas-artifacts', { slug })} />
      )}
    </div>
  );
  // A form being written stays open whatever the digest does meanwhile (read again, or failing).
  const foot = (
    <div className="nt-card-foot">
      {adding ? (
        <NoteForm compact project={project} initial={newNote} label={t('Add a note for the next person or agent')}
          submitLabel={t('Add the note')}
          onSubmit={async (values) => {
            await createNote(projectId, values);
            memoryNoteSaved.send();
            closeForm();
            setReload((n) => n + 1);
          }}
          onCancel={closeForm} />
      ) : failed ? (
        <button type="button" className="nt-action"
          onClick={() => {
            retried.current = true;
            setReload((n) => n + 1);
          }}>
          {t('Retry')}
        </button>
      ) : (
        <>
          <button ref={addButton} type="button" className="nt-action" onClick={() => setAdding(true)}>
            <Plus size={13} aria-hidden="true" />
            {t('Add a note for the next person or agent')}
          </button>
          <button type="button" className="nt-action" onClick={() => openPage('atlas-memory', allParams)}>
            <NotebookText size={13} aria-hidden="true" />
            {allLabel}
          </button>
        </>
      )}
    </div>
  );

  if (variant === 'element') {
    return (
      <section className="nt-card panel" aria-labelledby={headingId}>
        <h4 ref={heading} id={headingId} tabIndex={-1} className="nt-card-title">
          {title} {count > 0 && <b>{count}</b>}
        </h4>
        {body}
        {foot}
      </section>
    );
  }
  return (
    <section className="cu-card nt-card" aria-labelledby={headingId}>
      <div className="cu-card-head">
        <h4 ref={heading} id={headingId} tabIndex={-1}>
          <Bot size={14} aria-hidden="true" />
          {title}
          {count > 0 && <span className="cu-count">{count}</span>}
        </h4>
      </div>
      {body}
      {foot}
    </section>
  );
}
