import React, { memo, useEffect, useId, useRef, useState } from 'react';
import {
  AlertTriangle,
  CheckCircle2,
  Clock,
  FileCode2,
  Forward,
  ListTodo,
  MapPin,
  MoreHorizontal,
  Pencil,
  Pin,
  PinOff,
  RotateCcw,
  Trash2,
} from 'lucide-react';
import Markdown from '../Markdown.jsx';
import Menu from '../shell/Menu.jsx';
import { Chip } from '../shell/Page.jsx';
import { Avatar } from '../TaskFields.jsx';
import { language, t } from '../i18n.mjs';
import NoteForm from './NoteForm.jsx';
import {
  categoryName,
  confidenceName,
  driftMark,
  foldContent,
  isHandoff,
  linkedElement,
  linkedTask,
  noteByline,
  noteChanges,
  noteCode,
} from './notes.mjs';
import { deleteNote, pinNote, reopenNote, resolveNote, updateNote } from './notesApi.mjs';
import './notes.css';

// A time of the server (RFC 3339) as a date and an hour of the reader's language; '' for none or one unreadable.
const stamp = (time) =>
  typeof time === 'string' && !Number.isNaN(Date.parse(time))
    ? new Date(time).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' })
    : '';

// One note of the memory page: its category (a handoff is marked apart), title, content (Markdown from agents and
// people, through the app's safe renderer, folded after eight lines), who wrote it and when, how sure the author
// is, the task and the map element it is about (they open), its tags and the code it cites, and the marks pinned,
// resolved and drift (the code it cites moved on). Its actions: edit in place, pin or unpin, resolve or reopen, and
// delete after a confirmation in place.
//
//   <NoteCard note projectId projectOf tasks elements members onChanged onOpenTask onOpenElement onOpenCode? />
//
// tasks and elements: the project's tasks and map elements by id (taskIndex, elementIndex of notes.mjs); projectOf():
// the project document as it is now, for the pickers of the form. onChanged(id) after every change the server took,
// and after an edit it refused because someone changed the note meanwhile: the page reads the list again (and gives
// the focus back to the card of that note, which may have moved to another group). onOpenCode({path, startLine,
// symbol?}) opens the code the note cites; without it the paths are plain text.
//
// An edit sends only the fields the person changed against what the form opened with, under the version of the note
// it opened at: a change someone made meanwhile is refused, not written over (the form says so and keeps the text).
//
// A card renders again only when one of its props changes (memo): the page keeps its callbacks and indexes the same
// from render to render, so typing, a menu, a request of the page or a poll that changed nothing it shows leaves the
// cards and their Markdown alone.
function NoteCard({ note, projectId, projectOf, tasks, elements, members, onChanged, onOpenTask, onOpenElement, onOpenCode }) {
  // The note as the edit form opened on it: {values, updatedAt}, or null while the card is not edited.
  const [opened, setOpened] = useState(null);
  const editing = opened !== null;
  const [confirming, setConfirming] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [menu, setMenu] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [focusBack, setFocusBack] = useState(false);
  const more = useRef(null);
  const cancelButton = useRef(null);
  const mounted = useRef(true);
  const titleId = useId();
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  // An inline editor or confirmation that closes gives the focus back to the button that opened it.
  useEffect(() => {
    if (!focusBack) return;
    setFocusBack(false);
    more.current?.focus();
  }, [focusBack]);
  // The confirmation of a delete starts on Cancel: a second Enter keeps the note.
  useEffect(() => {
    if (confirming) cancelButton.current?.focus();
  }, [confirming]);

  const handoff = isHandoff(note);
  const resolved = note.status === 'resolved';
  const title = note.title || note.id;
  const byline = noteByline(note);
  const drift = driftMark(note.drift);
  const fold = foldContent(note.content);
  const task = linkedTask(tasks, note.taskId);
  const element = linkedElement(elements, note.elementId);
  // A tag given twice (the server keeps tags as they come) is one chip.
  const tags = Array.isArray(note.tags) ? [...new Set(note.tags.filter((tag) => typeof tag === 'string' && tag))] : [];
  const code = noteCode(note);
  const expires = stamp(note.ttlExpiresAt);
  const meta = Boolean(byline.line || note.confidence || expires || task || element);

  async function act(change) {
    setBusy(true);
    setError('');
    try {
      await change();
      await onChanged?.(note.id);
    } catch (failure) {
      if (mounted.current) setError(failure?.message || String(failure));
    } finally {
      if (mounted.current) setBusy(false);
    }
  }

  function choose(item) {
    if (item.id === 'edit') {
      setOpened({
        values: { category: note.category, title: note.title, content: note.content, taskId: note.taskId, elementId: note.elementId, tags },
        updatedAt: note.updatedAt,
      });
    }
    else if (item.id === 'pin') act(() => pinNote(projectId, note.id, !note.pinned));
    else if (item.id === 'resolve') act(() => (resolved ? reopenNote(projectId, note.id) : resolveNote(projectId, note.id)));
    else if (item.id === 'delete') setConfirming(true);
  }

  function closeConfirm() {
    setConfirming(false);
    setFocusBack(true);
  }

  if (editing) {
    return (
      <article className="nt-note editing" data-note={note.id} aria-label={t('Edit the note “{title}”', { title })}>
        <NoteForm project={projectOf?.() ?? null} label={t('Edit the note “{title}”', { title })} submitLabel={t('Save')}
          initial={opened.values}
          onSubmit={async (values) => {
            const changes = noteChanges(opened.values, values);
            const changed = Object.keys(changes).length > 0;
            if (changed) {
              try {
                await updateNote(projectId, note.id, changes, opened.updatedAt);
              } catch (failure) {
                // Someone changed the note meanwhile: the page reads its list again, so the card shows the newest
                // note once the form is closed, and the next edit starts from it.
                if (failure?.status === 409) onChanged?.(note.id);
                throw failure;
              }
            }
            if (mounted.current) {
              setOpened(null);
              setFocusBack(true);
            }
            if (changed) await onChanged?.(note.id);
          }}
          onCancel={() => {
            setOpened(null);
            setFocusBack(true);
          }} />
      </article>
    );
  }

  const actions = [
    { id: 'edit', label: t('Edit'), icon: Pencil },
    note.pinned ? { id: 'pin', label: t('Unpin'), icon: PinOff } : { id: 'pin', label: t('Pin for every agent'), icon: Pin },
    resolved ? { id: 'resolve', label: t('Mark as active'), icon: RotateCcw } : { id: 'resolve', label: t('Mark as resolved'), icon: CheckCircle2 },
    { id: 'delete', label: t('Delete'), icon: Trash2, danger: true },
  ];
  return (
    <article className={'nt-note' + (handoff ? ' handoff' : '') + (resolved ? ' resolved' : '')} data-note={note.id}
      aria-labelledby={titleId}>
      <div className="nt-note-head">
        <span className={'nt-cat' + (handoff ? ' handoff' : '')}>
          {handoff && <Forward size={11} aria-hidden="true" />}
          {categoryName(note.category)}
        </span>
        <h4 id={titleId} className="nt-note-title">{title}</h4>
        {note.pinned && <Chip tone="accent" icon={Pin} title={t('Handed to every agent of the project')}>{t('pinned')}</Chip>}
        {resolved && <Chip tone="ok" icon={CheckCircle2} title={t('Kept for the record; agents are no longer handed it')}>{t('resolved')}</Chip>}
        {drift && <Chip tone="warn" icon={AlertTriangle} title={t('The code this note cites changed since it was written.')}>{drift.text}</Chip>}
        {/* Busy, the button stays focusable (a disabled one would drop the focus): it only waits. */}
        <button ref={more} type="button" className="nt-more" aria-label={t('Actions of the note “{title}”', { title })}
          aria-haspopup="menu" aria-expanded={menu} aria-disabled={busy || undefined} onClick={() => !busy && setMenu((open) => !open)}>
          <MoreHorizontal size={15} aria-hidden="true" />
        </button>
      </div>
      {fold.text && <Markdown className="nt-content">{expanded ? note.content : fold.text}</Markdown>}
      {fold.folded && (
        <button type="button" className="nt-fold" aria-expanded={expanded} onClick={() => setExpanded((open) => !open)}>
          {expanded ? t('Show less') : t('Show more')}
        </button>
      )}
      {meta && (
        <div className="nt-meta">
          {byline.line && (
            <span className="nt-who" title={stamp(byline.at)}>
              {byline.author && <Avatar name={byline.author} members={members} size={18} />}
              {byline.line}
            </span>
          )}
          {note.confidence && <span>{t('Confidence: {level}', { level: confidenceName(note.confidence) })}</span>}
          {expires && (
            <span className="nt-expires">
              <Clock size={11} aria-hidden="true" /> {t('Expires {when}', { when: expires })}
            </span>
          )}
          {task && (task.found ? (
            <button type="button" className="nt-link" title={t('Open the task')} onClick={() => onOpenTask?.(task.id)}>
              <ListTodo size={12} aria-hidden="true" /> <code>{task.id}</code> <span className="nt-link-text">{task.label}</span>
            </button>
          ) : (
            <span className="nt-link gone"><ListTodo size={12} aria-hidden="true" /> <code>{task.id}</code></span>
          ))}
          {element && (element.found ? (
            <button type="button" className="nt-link" title={t('Show in the System')} onClick={() => onOpenElement?.(element.id)}>
              <MapPin size={12} aria-hidden="true" /> <span className="nt-link-text">{element.name}</span>
            </button>
          ) : (
            <span className="nt-link gone"><MapPin size={12} aria-hidden="true" /> <span className="nt-link-text">{element.name}</span></span>
          ))}
        </div>
      )}
      {(tags.length > 0 || code.length > 0) && (
        <div className="nt-tags">
          {tags.map((tag) => <Chip key={'tag ' + tag}>{tag}</Chip>)}
          {code.map(({ label, ref }) => (onOpenCode ? (
            <button key={'code ' + label} type="button" className="nt-path" title={t('Open {path} in the code', { path: label })}
              onClick={() => onOpenCode(ref)}>
              <FileCode2 size={11} aria-hidden="true" /> <span>{label}</span>
            </button>
          ) : (
            <span key={'code ' + label} className="nt-path" title={label}><FileCode2 size={11} aria-hidden="true" /> <span>{label}</span></span>
          )))}
        </div>
      )}
      {confirming && (
        <div className="nt-confirm" role="group" aria-label={t('Delete this note for good?')}
          onKeyDown={(event) => {
            if (event.key !== 'Escape' || event.defaultPrevented) return;
            event.preventDefault();
            event.stopPropagation();
            closeConfirm();
          }}>
          <span>{t('Delete this note for good?')}</span>
          <button type="button" className="btn small danger" aria-disabled={busy || undefined}
            onClick={() => !busy && act(() => deleteNote(projectId, note.id))}>
            {t('Delete')}
          </button>
          <button ref={cancelButton} type="button" className="btn small" onClick={closeConfirm}>{t('Cancel')}</button>
        </div>
      )}
      {error && <div className="nt-error" role="alert">{error}</div>}
      {menu && <Menu anchor={more.current} items={actions} onSelect={choose} onClose={() => setMenu(false)} />}
    </article>
  );
}

export default memo(NoteCard);
