import React, { useId, useMemo, useRef, useState } from 'react';
import { Megaphone, Trash2 } from 'lucide-react';
import { t } from '../i18n.mjs';
import Markdown from '../Markdown.jsx';
import MarkdownEditor from '../MarkdownEditor.jsx';
import { Avatar } from '../TaskFields.jsx';
import { sinceText } from '../team.mjs';
import { Section } from '../shell/Page.jsx';
import { usePage } from '../shell/PageContext.jsx';
import {
  Confirm, HEALTH_TONES, HealthChip, escapeCloses, focusKey, focusTarget, formatTime, healthName, useFocusInside,
  useFocusLater, useWaiting,
} from './parts.jsx';
import { closeSummary } from './iterations.mjs';
import { HEALTHS } from './projects.mjs';
import { deleteUpdate, postUpdate } from './projectsApi.mjs';
import './projects.css';

// How many updates the feed shows before "Show older updates".
const FEED_PAGE = 10;

// <Updates updates members me pid teamRequest queue />: the status updates of a project, newest first: each with its
// health, author, time and text (Markdown); a form to post one (health and text, Ctrl+Enter posts) and, on one's own
// updates, a delete behind a question. updates is the project's list (newest last, as the server keeps it); queue runs
// a request after the ones before it (createQueue of src/projects/projects.mjs). The update the close of an iteration
// posts shows its record in the reader's language, with the way to the iteration's report (UpdateText); the project's
// iterations and openPage come from the page (usePage).
export default function Updates({ updates, members, me, pid, teamRequest, queue }) {
  const { project, openPage } = usePage();
  const feed = useMemo(() => [...(updates || [])].reverse(), [updates]);
  const latest = feed[0];
  const [composing, setComposing] = useState(false);
  const [health, setHealth] = useState('on_track');
  const [text, setText] = useState('');
  const [sending, setSending] = useState(false);
  const [asking, setAsking] = useState('');
  const waiting = useWaiting(); // the deletes on their way ('delete:' and the id)
  const [all, setAll] = useState(false);
  const root = useRef(null);
  const focusLater = useFocusLater();

  function open() {
    // A new update starts from the health of the latest one; a draft given up with Escape is still there.
    if (!text) setHealth(latest?.health && HEALTHS.includes(latest.health) ? latest.health : 'on_track');
    setComposing(true);
  }
  function close() {
    setComposing(false);
    focusLater(() => focusKey(root.current, 'post'));
  }
  async function post() {
    if (!text.trim() || sending) return;
    setSending(true);
    const saved = await queue(() => postUpdate(teamRequest, pid, { health, text }));
    setSending(false);
    if (!saved) return; // the app shows why; the draft stays
    setText('');
    close();
  }
  // Sent once: a second press while the delete is on its way does nothing.
  async function remove(id) {
    const key = 'delete:' + id;
    if (waiting.has(key)) return;
    const removed = await waiting.run([key], () => queue(() => deleteUpdate(teamRequest, pid, id)));
    setAsking('');
    // Post update is hidden while the form is open: then the section's first control (the form's first field).
    focusLater(() => focusTarget(root.current, removed ? 'post' : key));
  }

  const shown = all ? feed : feed.slice(0, FEED_PAGE);
  // root holds the section's own buttons too (Post update is in its header), for the focus after a form or a question.
  return (
    <div className="pj-part" ref={root}>
      <Section title={t('Updates')} count={feed.length}
        actions={!composing && (
          <button type="button" className="btn small" data-focus="post" onClick={open}>
            <Megaphone size={14} aria-hidden="true" /> {t('Post update')}
          </button>
        )}>
        <div className="pj-updates">
          {composing && (
            <UpdateForm health={health} onHealth={setHealth} text={text} onText={setText} sending={sending}
              onPost={post} onClose={close} />
          )}
          {!feed.length && !composing && (
            <p className="pj-empty-line">
              {t('No updates yet. An update tells people and agents how the project is going.')}
            </p>
          )}
          {shown.map((update) => (
            <article key={update.id} className="pj-update" tabIndex={-1} data-focus={'update:' + update.id}>
              <header className="pj-update-head">
                <HealthChip health={update.health} />
                <Avatar name={update.author || ''} members={members} size={18} />
                <span className="pj-update-author">{update.author}</span>
                <time className="pj-update-time" dateTime={update.time} title={formatTime(update.time)}>
                  {sinceText(update.time)}
                </time>
                {update.author === me && asking !== update.id && (
                  <button type="button" className="iconbtn pj-update-delete" data-focus={'delete:' + update.id}
                    aria-label={t('Delete this update')} title={t('Delete this update')}
                    onClick={() => setAsking(update.id)}>
                    <Trash2 size={14} aria-hidden="true" />
                  </button>
                )}
              </header>
              {asking === update.id && (
                <Confirm text={t('Delete this update? People and agents will no longer see it.')} confirm={t('Delete')}
                  onConfirm={() => remove(update.id)} busy={waiting.has('delete:' + update.id)}
                  onCancel={() => {
                    setAsking('');
                    focusLater(() => focusKey(root.current, 'delete:' + update.id));
                  }} />
              )}
              <UpdateText update={update} cycles={project?.cycles} openPage={openPage} />
            </article>
          ))}
          {feed.length > shown.length && (
            <button type="button" className="pj-more"
              onClick={() => {
                // The button goes with the press: the focus moves to the first update it showed.
                setAll(true);
                focusLater(() => focusTarget(root.current, 'update:' + feed[FEED_PAGE].id));
              }}>
              {t('Show older updates ({count})', { count: feed.length - shown.length })}
            </button>
          )}
        </div>
      </Section>
    </div>
  );
}

// The text of an update. One the close of an iteration posted (with its record, iteration) reads in the reader's
// language, from the record (closeSummary), not from the text kept with it (in the language of whoever completed it,
// English when the server did), and leads to the iteration's report while the project has it. Any other is Markdown.
function UpdateText({ update, cycles, openPage }) {
  const record = update.iteration;
  const summary = record && typeof record === 'object' ? closeSummary(record, cycles) : '';
  if (!summary) return <Markdown className="pj-update-text">{update.text}</Markdown>;
  const known = (cycles || []).some((cycle) => cycle?.id === record.cycle);
  return (
    <div className="pj-update-text pj-update-iteration">
      <p>{summary}</p>
      {known && (
        <button type="button" className="pj-link pj-update-report"
          onClick={() => openPage('cycles', { report: record.cycle })}>{t('Open the report')}</button>
      )}
    </div>
  );
}

// The form of a new update: the health (three radio buttons) and the text (Markdown; Ctrl+Enter posts). The draft
// lives in Updates, so a form closed with Escape opens again with it.
function UpdateForm({ health, onHealth, text, onText, sending, onPost, onClose }) {
  const form = useRef(null);
  const group = useId();
  useFocusInside(form);
  return (
    <form ref={form} className="pj-form pj-update-form" aria-label={t('New update')}
      onSubmit={(event) => {
        event.preventDefault();
        onPost();
      }}
      onKeyDown={escapeCloses(onClose)}>
      <fieldset className="pj-health-pick">
        <legend className="pj-sr">{t('Health')}</legend>
        {HEALTHS.map((value) => (
          <label key={value} className={'pj-health-option' + (health === value ? ' on' : '')}>
            <input type="radio" name={group} value={value} checked={health === value}
              onChange={() => onHealth(value)} />
            <span className={'pj-health-dot ' + HEALTH_TONES[value]} aria-hidden="true" />
            {healthName(value)}
          </label>
        ))}
      </fieldset>
      <MarkdownEditor value={text} onChange={onText} onSubmit={onPost} label={t('Text of the update')}
        placeholder={t('How is the project going? What changed, what is at risk, what comes next?')} />
      <div className="pj-form-actions">
        <button type="submit" className="btn small primary" disabled={sending || !text.trim()}>
          {t('Post update')}
        </button>
        <button type="button" className="btn small" onClick={onClose}>{t('Cancel')}</button>
      </div>
    </form>
  );
}
