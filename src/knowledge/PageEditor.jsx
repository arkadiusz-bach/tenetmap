import { AlertTriangle, ChevronDown, Lock, Save } from 'lucide-react';
import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import { language, t } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import { useEscape } from '../shell/useEscape.js';
import { loadStored, tabStorage } from '../stored.mjs';
import { isClosed, statusName } from '../tasks/status.mjs';
import { TASK_CHOICES } from './notes.mjs';
import { PageDiff } from './PageHistory.jsx';
import { kindLabel } from './PageReader.jsx';
import {
  BODY_MAX,
  KINDS,
  SLUG_MAX,
  SUMMARY_MAX,
  TITLE_MAX,
  byteLength,
  changedFields,
  draftChanged,
  draftFrom,
  draftKeeper,
  slugFromTitle,
  slugProblem,
  withoutLeadingTitle,
} from './pages.mjs';
import { pagesApi, saveDraft } from './pagesApi.mjs';
import RichMarkdown from './RichMarkdown.jsx';
import { When, Who } from './WikiParts.jsx';

// value, once it has stayed the same for delay ms (at once without a delay): the preview of a long text follows the
// typing after a pause instead of at each key.
function useSettled(value, delay) {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    if (!delay) return undefined;
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return delay ? settled : value;
}

const kib = (bytes) => new Intl.NumberFormat(language, { maximumFractionDigits: 1 }).format(bytes / 1024) + ' KiB';
const runes = (text) => [...String(text ?? '').trim()].length;

const FIELD_NAMES = {
  title: () => t('Title'),
  kind: () => t('Kind'),
  summary: () => t('Summary'),
  tags: () => t('Tags'),
  relatedPaths: () => t('Related code'),
  taskId: () => t('Linked task'),
  body: () => t('Text'),
};
const namesOf = (fields) => new Intl.ListFormat(language, { type: 'conjunction' }).format(fields.map((field) => FIELD_NAMES[field]()));

// The items of the menu of the linked task: none and the chosen task (one that is gone by its ID), then every other
// task of the project, the open ones first. Each is named by its ID and name, which the menu's search reads; the menu
// draws the first TASK_CHOICES that match.
export function taskItems(tasks, chosen) {
  const item = (task, section) => ({
    id: task.id,
    label: task.label ? `${task.id} ${task.label}` : task.id,
    hint: task.status ? statusName(task.status) : '',
    checked: task.id === chosen,
    section,
  });
  const current = chosen ? (tasks.find((task) => task.id === chosen) ?? { id: chosen }) : null;
  const rest = tasks.filter((task) => task.id !== chosen);
  return [
    { id: '', label: t('No linked task'), checked: !chosen },
    ...(current ? [item(current, '')] : []),
    ...rest.filter((task) => !isClosed(task.status)).map((task) => item(task, t('Open tasks'))),
    ...rest.filter((task) => isClosed(task.status)).map((task) => item(task, t('Closed tasks'))),
  ];
}

// What the editor says when its save met a newer version (conflict: {message, newer}): who saved which version, when
// and why, which fields that version changed against base (the version the draft was read at), and which fields
// saving over it writes, the ones the draft changed; the rest of the newer version stays. Without the newer page
// (it could not be read) only the server's message.
export function ConflictPanel({ conflict, base, draft, members, creating, showNewer, onToggle, onSaveOver, disabled }) {
  const { newer } = conflict;
  const theirs = newer ? changedFields(draftFrom(newer), base) : [];
  const mine = changedFields(draft, base);
  return (
    <div className="kb-alert warn kb-conflict" role="alert">
      <p className="kb-conflict-title">
        <AlertTriangle size={14} aria-hidden="true" />
        {creating ? t('A page with this slug was saved meanwhile.') : t('Someone saved this page meanwhile.')}
      </p>
      {newer ? (
        <>
          <p className="kb-conflict-who">
            {t('Version {version}', { version: newer.version })} · <Who name={newer.updatedBy} members={members} /> <When time={newer.updatedAt} />
            {newer.revisions?.[0]?.note && <span className="kb-revision-note"> · {newer.revisions[0].note}</span>}
          </p>
          {theirs.length > 0 && <p>{t('The newer version changed: {fields}.', { fields: namesOf(theirs) })}</p>}
          {mine.length > 0 && <p>{t('Saving over it writes only your changes: {fields}.', { fields: namesOf(mine) })}</p>}
          <p>{t('Your text is kept here. Look at the newer version beside it and merge what you need, or save yours over it.')}</p>
          <p className="kb-confirm-actions">
            <button type="button" className="btn small" aria-pressed={showNewer} onClick={onToggle}>
              {showNewer ? t('Hide the newer version') : t('Show the newer version')}
            </button>
            <button type="button" className="btn small danger" onClick={onSaveOver} disabled={disabled}>
              {t('Save over it')}
            </button>
          </p>
        </>
      ) : (
        <p>{conflict.message}</p>
      )}
    </div>
  );
}

// What saving over the newer version does to its title and text: the draft's where the draft changed them against
// base, else they stay the newer version's (so the diff is then empty). body: the draft's text as the preview has it.
export function SaveOverPreview({ newer, draft, base, body }) {
  const mine = changedFields(draft, base);
  const title = mine.includes('title') ? draft.title.trim() : newer.title;
  return (
    <>
      <span className="kb-pane-label">{t('What saving over version {version} changes', { version: newer.version })}</span>
      {title !== newer.title && <p className="kb-version-change">{t('Its title is “{title}”.', { title: newer.title })}</p>}
      <p className="kb-muted">{t('Lines marked − are in the newer version and not in your text; lines marked + are yours.')}</p>
      <PageDiff before={newer.body} after={mine.includes('body') ? body : newer.body} label={t('The newer version against your text')} />
    </>
  );
}

// The editor of a page, or of a new one (page null): title, slug (for a new page: from the title until it is edited),
// kind, summary, tags, related paths, linked task, the Markdown text with its preview beside it (under it on a narrow
// window), and a note on the change. A save sends the version the text was read at, so a save never writes over
// someone else's: when the page moved on meanwhile (409) the text stays, the editor says who saved it and what changed,
// and offers the newer version beside the draft and "Save over it", which writes only the fields the draft changed.
// Ctrl/Cmd+Enter saves. The draft waits in the tab's storage until it is saved or given up.
//
// initial: {slug, title} of a new page (a link to a missing page names its slug); onSaved(slug, revived) after a save
// (revived: the new page's slug belonged to an archived page, which the save brought back);
// onCancel() to leave; onDirty(dirty) tells the page whether leaving would lose text; leaving: the way out the user
// asked for while the text was not saved (the page asks first: onLeave goes, onStay stays, as Escape does).
export default function PageEditor(props) {
  const { pid, page, initial, pages, project, members, dark, onLink, onSaved, onCancel, onDirty, leaving, onLeave, onStay } = props;
  const creating = !page;
  const id = useId();
  const original = useMemo(
    () => (page ? draftFrom(page) : { ...draftFrom(), slug: initial?.slug || '', title: initial?.title || '' }),
    [page, initial],
  );
  const [draft, setDraft] = useState(original);
  // The fields of the version the draft was read at: the page's, or a kept draft's.
  const [base, setBase] = useState(original);
  const [slugEdited, setSlugEdited] = useState(Boolean(initial?.slug));
  const [tried, setTried] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  // conflict: {message, newer} after a 409; newer is the page as it is now, or null when it could not be read.
  const [conflict, setConflict] = useState(null);
  const [showNewer, setShowNewer] = useState(false);
  const [taskMenu, setTaskMenu] = useState(null);
  const fields = useRef({});
  const taskButton = useRef(null);
  // Where the focus was in the editor before a question took it, to give it back.
  const lastFocus = useRef(null);
  const storageKey = `tenetmap.wiki.draft.${pid}.${page ? page.slug : 'new:' + (initial?.slug || '')}`;
  const [kept, setKept] = useState(() => {
    const storage = tabStorage();
    const value = storage ? loadStored(storageKey, null, storage) : null;
    return value?.draft && draftChanged({ ...original, ...value.draft }, original) ? value : null;
  });
  const dirty = draftChanged(draft, original);

  const taken = useMemo(() => new Set((pages || []).map((item) => item.slug)), [pages]);
  const size = byteLength(draft.body);
  const slugIssue = creating ? slugProblem(draft.slug, taken) : '';
  const checks = {
    title: !draft.title.trim()
      ? t('Give the page a title.')
      : runes(draft.title) > TITLE_MAX
        ? t('A title has at most {count} characters.', { count: TITLE_MAX })
        : '',
    slug: {
      empty: t('Give the page a slug: the path it has in the tree.'),
      long: t('A slug has at most {count} characters.', { count: SLUG_MAX }),
      form: t('A slug is a lower-case path such as payments/retries: letters, digits, - and _, parts separated by /.'),
      taken: t('A page with this slug exists already.'),
    }[slugIssue] ?? '',
    summary: runes(draft.summary) > SUMMARY_MAX ? t('A summary has at most {count} characters.', { count: SUMMARY_MAX }) : '',
    body: !draft.body.trim()
      ? t('Write the text of the page.')
      : size > BODY_MAX
        ? t('The text has {size}; a page holds at most 512 KiB. Split it into pages linked with [[slug]].', { size: kib(size) })
        : '',
  };
  // Before the first save only what is wrong shows, not what is still empty.
  const empty = { title: !draft.title.trim(), slug: slugIssue === 'empty', body: !draft.body.trim() };
  const problems = Object.fromEntries(Object.entries(checks).map(([field, text]) => [field, tried || !empty[field] ? text : '']));
  const firstProblem = Object.keys(checks).find((field) => checks[field]);

  // The page learns whether leaving would lose text; the browser asks before a reload or Back loses it.
  useEffect(() => {
    onDirty(dirty);
    if (!dirty) return undefined;
    const ask = (event) => {
      event.preventDefault();
      event.returnValue = '';
    };
    window.addEventListener('beforeunload', ask);
    return () => window.removeEventListener('beforeunload', ask);
  }, [dirty, onDirty]);
  useEffect(() => () => onDirty(false), [onDirty]);

  // The draft waits in the tab's storage: written once typing pauses, and at once when the editor goes away, so the
  // app's menu or Back loses nothing. A draft kept from before stays until the user restores it, discards it, or types.
  const keeper = useMemo(() => draftKeeper({ key: storageKey, original, storage: tabStorage() }), [storageKey, original]);
  useEffect(() => () => keeper.flush(), [keeper]);
  useEffect(() => {
    if (!kept) keeper.update(draft, base);
  }, [keeper, draft, base, kept]);

  const preview = useSettled(draft.body, draft.body.length > 100_000 ? 700 : draft.body.length > 20_000 ? 250 : 0);
  const previewBody = useMemo(() => withoutLeadingTitle(preview, draft.title), [preview, draft.title]);

  // Back to editing: the focus returns to where it was in the editor (the text when that is gone).
  function stay() {
    onStay();
    (lastFocus.current?.isConnected ? lastFocus.current : fields.current.body)?.focus();
  }
  useEscape(Boolean(leaving), stay);

  function change(field, value) {
    // Typing over a kept draft gives it up: the new text is the one kept from now on.
    if (kept) setKept(null);
    setDraft((current) => {
      const next = { ...current, [field]: value };
      if (field === 'title' && creating && !slugEdited) next.slug = slugFromTitle(value);
      return next;
    });
  }
  function input(field, extra = {}) {
    const problem = problems[field];
    return {
      id: id + field,
      ref: (element) => {
        fields.current[field] = element;
      },
      value: draft[field],
      onChange: (event) => change(field, event.target.value),
      'aria-invalid': problem ? true : undefined,
      'aria-describedby': problem ? id + field + '-problem' : undefined,
      ...extra,
    };
  }
  const problemOf = (field) =>
    problems[field] ? (
      <span className="kb-field-problem" id={id + field + '-problem'}>
        {problems[field]}
      </span>
    ) : null;

  // over: the newer page the user chose to save over; without it the save is from the version the text was read at.
  async function save(over = null) {
    setTried(true);
    if (firstProblem) {
      fields.current[firstProblem]?.focus();
      return;
    }
    setSaving(true);
    setError('');
    try {
      // A new page sends every field: when its slug belonged to an archived page, the server brings that page back,
      // and a field left out would keep the archived page's value unseen.
      const result = await saveDraft(pagesApi, pid, draft, { base: creating ? null : base, over });
      if (result.saved) {
        keeper.close();
        onDirty(false);
        onSaved(result.saved.slug, Boolean(result.revived));
        return;
      }
      setConflict(result.conflict);
      setShowNewer(false);
    } catch (failure) {
      setError(failure.message);
    } finally {
      setSaving(false);
    }
  }

  const tasks = project?.tasks || [];
  const taskId = draft.taskId.trim();
  const chosenTask = taskId ? tasks.find((task) => task.id === taskId) : null;
  const items = useMemo(() => (taskMenu ? taskItems(tasks, taskId) : []), [taskMenu, tasks, taskId]);
  // The kinds to choose from: wiki and doc, and a kind of a newer server the page has.
  const kinds = KINDS.includes(original.kind) ? KINDS : [...KINDS, original.kind];
  return (
    <form
      className="kb-editor"
      aria-labelledby={id + 'title-head'}
      onSubmit={(event) => {
        event.preventDefault();
        save();
      }}
      onKeyDown={(event) => {
        if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
          event.preventDefault();
          if (!saving) save();
        }
      }}
      onFocus={(event) => {
        if (!event.target.closest('.kb-confirm')) lastFocus.current = event.target;
      }}
    >
      <header className="kb-view-head">
        <h2 id={id + 'title-head'} className="kb-view-title">
          {creating ? t('New page') : t('Edit “{title}”', { title: page.title })}
        </h2>
      </header>

      {leaving && (
        <div className="kb-alert warn kb-confirm" role="alert">
          <span>{t('The changes to this page are not saved. Leave without saving them?')}</span>
          <span className="kb-confirm-actions">
            <button
              type="button"
              className="btn small danger"
              onClick={() => {
                keeper.close();
                onLeave();
              }}
            >
              {t('Leave without saving')}
            </button>
            <button type="button" className="btn small" onClick={stay} autoFocus>
              {t('Continue editing')}
            </button>
          </span>
        </div>
      )}

      {kept && (
        <div className="kb-alert kb-confirm">
          <span>
            {t('This tab kept a draft of this page that was not saved')} (<When time={kept.savedAt} />
            ).
          </span>
          <span className="kb-confirm-actions">
            <button
              type="button"
              className="btn small"
              autoFocus
              onClick={() => {
                setDraft({ ...original, ...kept.draft });
                setBase(kept.base ?? original);
                setSlugEdited(true);
                setKept(null);
                fields.current.body?.focus();
              }}
            >
              {t('Restore the draft')}
            </button>
            <button
              type="button"
              className="btn small"
              onClick={() => {
                setKept(null);
                fields.current[creating ? 'title' : 'body']?.focus();
              }}
            >
              {t('Discard it')}
            </button>
          </span>
        </div>
      )}

      {conflict && (
        <ConflictPanel
          conflict={conflict}
          base={base}
          draft={draft}
          members={members}
          creating={creating}
          showNewer={showNewer}
          onToggle={() => setShowNewer((shown) => !shown)}
          onSaveOver={() => save(conflict.newer)}
          disabled={saving || Boolean(firstProblem)}
        />
      )}

      {error && (
        <p className="kb-alert danger" role="alert">
          {error}
        </p>
      )}
      {page?.protected && (
        <p className="kb-note">
          <Lock size={13} aria-hidden="true" /> {t('This page is protected: agents cannot change it. You can, as its owner.')}
        </p>
      )}

      <div className="kb-editor-fields">
        <label className="kb-field kb-field-title" htmlFor={id + 'title'}>
          <span className="kb-field-label">{t('Title')}</span>
          <input {...input('title', { autoFocus: creating && !kept })} />
          {problemOf('title')}
        </label>
        {creating ? (
          <label className="kb-field" htmlFor={id + 'slug'}>
            <span className="kb-field-label">{t('Slug')}</span>
            <input
              {...input('slug', { spellCheck: false, autoCapitalize: 'off', placeholder: 'payments/retries' })}
              onChange={(event) => {
                setSlugEdited(true);
                change('slug', event.target.value);
              }}
            />
            {problemOf('slug') || <span className="kb-field-hint">{t('The path of the page in the tree; it does not change later.')}</span>}
          </label>
        ) : (
          <div className="kb-field">
            <span className="kb-field-label">{t('Slug')}</span>
            <code className="kb-slug">{page.slug}</code>
          </div>
        )}
        <div className="kb-field">
          <span className="kb-field-label" id={id + 'kind-label'}>
            {t('Kind')}
          </span>
          <div className="kb-kinds kb-field-kinds" role="group" aria-labelledby={id + 'kind-label'}>
            {kinds.map((kind) => (
              <button key={kind} type="button" className="kb-kind" aria-pressed={draft.kind === kind} onClick={() => change('kind', kind)}>
                {kindLabel(kind)}
              </button>
            ))}
          </div>
        </div>
        <label className="kb-field kb-field-wide" htmlFor={id + 'summary'}>
          <span className="kb-field-label">{t('Summary')}</span>
          <input {...input('summary', { placeholder: t('One sentence: what the page is for') })} />
          {problemOf('summary')}
        </label>
        <label className="kb-field" htmlFor={id + 'tags'}>
          <span className="kb-field-label">{t('Tags')}</span>
          <input {...input('tags', { placeholder: t('Separated by commas') })} />
        </label>
        <label className="kb-field" htmlFor={id + 'relatedPaths'}>
          <span className="kb-field-label">{t('Related code')}</span>
          <input {...input('relatedPaths', { spellCheck: false, placeholder: t('Paths in the repository, separated by commas') })} />
        </label>
        <div className="kb-field">
          <span className="kb-field-label" id={id + 'task-label'}>
            {t('Linked task')}
          </span>
          <button
            type="button"
            className="kb-picker"
            aria-haspopup="menu"
            aria-expanded={Boolean(taskMenu)}
            aria-labelledby={`${id}task-label ${id}task-value`}
            ref={taskButton}
            onClick={() => setTaskMenu(taskMenu ? null : taskButton.current)}
          >
            <span className="kb-picker-value" id={id + 'task-value'}>
              {taskId ? (
                <>
                  <span className="kb-linked-id">{taskId}</span>
                  {chosenTask?.label && <span className="kb-linked-name">{chosenTask.label}</span>}
                </>
              ) : (
                <span className="kb-picker-empty">{t('No linked task')}</span>
              )}
            </span>
            <ChevronDown size={13} aria-hidden="true" />
          </button>
          <Menu
            anchor={taskMenu}
            items={items}
            search
            limit={TASK_CHOICES}
            title={t('Linked task')}
            width={340}
            onClose={() => setTaskMenu(null)}
            onSelect={(item) => change('taskId', item.id)}
          />
        </div>
      </div>

      <div className="kb-editor-panes">
        <div className="kb-editor-pane">
          <label className="kb-pane-label" htmlFor={id + 'body'}>
            {t('Text in Markdown')}
          </label>
          <textarea
            {...input('body', {
              className: 'kb-body-input',
              autoFocus: !creating && !kept,
              placeholder: t('Write in Markdown. Link other pages with [[slug]].'),
            })}
          />
          <span className={'kb-size' + (size > BODY_MAX ? ' over' : '')}>{t('{size} of 512 KiB', { size: kib(size) })}</span>
          {problemOf('body')}
        </div>
        <div className="kb-editor-pane kb-editor-preview">
          {showNewer && conflict?.newer ? (
            <SaveOverPreview newer={conflict.newer} draft={draft} base={base} body={preview} />
          ) : (
            <>
              <span className="kb-pane-label">{t('Preview')}</span>
              {previewBody.trim() ? (
                <RichMarkdown body={previewBody} dark={dark} wikiLinks onLink={onLink} className="at-prose kb-prose" />
              ) : (
                <p className="kb-muted">{t('The text shows here as the page will show it.')}</p>
              )}
            </>
          )}
        </div>
      </div>

      <div className="kb-editor-foot">
        <label className="kb-field kb-field-note" htmlFor={id + 'note'}>
          <span className="kb-field-label">{t('What changed')}</span>
          <input {...input('note', { placeholder: t('Optional: a note for the history') })} />
        </label>
        <div className="kb-editor-buttons">
          <button type="submit" className="btn small primary" disabled={saving}>
            <Save size={13} /> {saving ? t('Saving…') : t('Save')}
          </button>
          <button type="button" className="btn small" onClick={onCancel} disabled={saving}>
            {t('Cancel')}
          </button>
          <span className="kb-keys">{t('Ctrl+Enter or ⌘+Enter saves')}</span>
        </div>
      </div>
    </form>
  );
}
