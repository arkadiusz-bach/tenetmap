import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { ChevronDown, ListTodo, MapPin, NotebookPen, Plus } from 'lucide-react';
import Menu from '../shell/Menu.jsx';
import { Chip, EmptyState, PageHeader, Section } from '../shell/Page.jsx';
import { usePage } from '../shell/PageContext.jsx';
import { t, tn } from '../i18n.mjs';
import { NOTES_REFRESH_MS, listenForWake, wokenList } from './fresh.mjs';
import NoteCard from './NoteCard.jsx';
import NoteForm from './NoteForm.jsx';
import NoteSearch from './NoteSearch.jsx';
import {
  DEFAULT_FILTER,
  NOTE_CATEGORIES,
  SCOPE_FILTERS,
  STATUS_FILTERS,
  categoryFilterName,
  elementIndex,
  filterChanged,
  groupNotes,
  groupTitle,
  linkedElement,
  linksKey,
  noteQuery,
  scopeFilterName,
  statusFilterName,
  taskIndex,
} from './notes.mjs';
import { createNote, listNotes } from './notesApi.mjs';
import './notes.css';

// How many notes of a group show at once; "Show more" adds as many again.
const CHUNK = 100;

// The focus went nowhere: the button or the form it was on left the page.
function focusLost() {
  const active = document.activeElement;
  return !active || active === document.body || !active.isConnected;
}

// The focus to the card of a note (its actions button), or to the list itself when that card is not on the page.
function focusNote(list, id) {
  const card = id ? [...(list?.querySelectorAll('[data-note]') || [])].find((node) => node.dataset.note === id) : null;
  if (card) card.querySelector('.nt-more')?.focus();
  else list?.focus({ preventScroll: true });
}

// The agents' memory: the notes agents and people leave for whoever works next, grouped pinned, handoffs, other
// notes and resolved, each group newest first. Filters (status, category, scope, a search) are asked of the server.
// The page's address may narrow it to a task (params.for_task) or a map element (params.for_element): a chip that
// removes itself from the address. Another task or element in the address starts the page's own filters again. A new
// note is written in place, and every card edits, pins, resolves and deletes its note in place. What agents write
// meanwhile shows: the list is read again when the tab comes back and every half minute while it is in view.
//
//   <MemoryPage params projectId onChanged? onOpenCode? />
//
// onChanged() after every change the server took (the app reads its own list of notes again); onOpenCode({path,
// startLine}) opens a note's related path in the code. The project, its members and the links to tasks and map
// elements come from usePage().
export default function MemoryPage({ params, projectId, onChanged, onOpenCode }) {
  const { project, members, openPage, openTask, openElement } = usePage();
  const forTask = typeof params?.for_task === 'string' ? params.for_task.trim() : '';
  const forElement = typeof params?.for_element === 'string' ? params.for_element.trim() : '';
  const address = forTask + '\n' + forElement;
  const [status, setStatus] = useState(DEFAULT_FILTER.status);
  const [category, setCategory] = useState(DEFAULT_FILTER.category);
  const [scope, setScope] = useState(DEFAULT_FILTER.scope);
  // The search as the server is asked it: the field (NoteSearch) hands it on once typing pauses, and a new round
  // starts the field again, empty.
  const [q, setQ] = useState(DEFAULT_FILTER.q);
  const [searchRound, setSearchRound] = useState(0);
  // The task and map element of the address the filters above were chosen under.
  const [filtersOf, setFiltersOf] = useState(address);
  const [menu, setMenu] = useState('');
  const [creating, setCreating] = useState(false);
  const [focusNew, setFocusNew] = useState(false);
  const [list, setList] = useState({ key: '', notes: null, error: '' });
  const [reload, setReload] = useState(0);
  // Each time the tab comes back into view, and every half minute while it is in view (listenForWake).
  const [wakes, setWakes] = useState(0);
  const [limits, setLimits] = useState({ key: '', groups: {} });
  const statusButton = useRef(null);
  const categoryButton = useRef(null);
  const scopeButton = useRef(null);
  const newButton = useRef(null);
  const body = useRef(null);
  // After a change that can take a card off the page (it moved to another group, was deleted or no longer matches),
  // the focus goes to that note's card again, or to the list: the note's id, '' for the list, null for nothing.
  const recover = useRef(null);
  // "Show more" pressed: the first note it shows, the same way. The last "Show more" leaves the page with the focus.
  const reveal = useRef(null);

  function resetFilters() {
    setStatus(DEFAULT_FILTER.status);
    setCategory(DEFAULT_FILTER.category);
    setScope(DEFAULT_FILTER.scope);
    setQ(DEFAULT_FILTER.q);
    setSearchRound((n) => n + 1);
  }
  // The page stays mounted when its address changes (a card's "All notes" link, a chip removed): another task or
  // element starts from the default filters, adjusted during this render, before anything is shown.
  if (filtersOf !== address) {
    setFiltersOf(address);
    resetFilters();
  }

  // The cards are memoized: they get callbacks that stay the same from render to render, which call the latest
  // props and links (the app makes those anew on each of its renders), and the project for an edit form the same way.
  const latest = useRef({ onChanged, onOpenCode, openTask, openElement, project });
  useLayoutEffect(() => {
    latest.current = { onChanged, onOpenCode, openTask, openElement, project };
  });
  const changed = useCallback((id) => {
    recover.current = id || '';
    setReload((n) => n + 1);
    return latest.current.onChanged?.();
  }, []);
  const openNoteTask = useCallback((id) => latest.current.openTask(id), []);
  const openNoteElement = useCallback((id) => latest.current.openElement(id), []);
  const openNoteCode = useCallback((ref) => latest.current.onOpenCode?.(ref), []);
  const projectOf = useCallback(() => latest.current.project, []);

  const filter = { status, category, scope, q, task: forTask, element: forElement };
  const key = projectId ? noteQuery(projectId, filter) : '';

  useEffect(() => {
    if (!key) return undefined;
    let current = true;
    listNotes(projectId, filter).then(
      (notes) => current && setList({ key, notes, error: '' }),
      (failure) => current && setList({ key, notes: null, error: failure?.message || String(failure) }),
    );
    return () => {
      current = false;
    };
  }, [key, reload]);

  // Read again on a wake: the notes the same as before stay the same objects (so the cards are left alone), and a read
  // that fails keeps the list shown; the next wake tries again.
  useEffect(() => listenForWake(() => setWakes((count) => count + 1), { every: NOTES_REFRESH_MS }), []);
  useEffect(() => {
    if (!wakes || !key) return undefined;
    let current = true;
    listNotes(projectId, filter).then(
      (notes) => current && setList((shown) => wokenList(shown, key, notes)),
      () => {},
    );
    return () => {
      current = false;
    };
  }, [wakes]);

  useEffect(() => {
    const want = recover.current;
    if (want === null || list.key !== key) return;
    recover.current = null;
    if (focusLost()) focusNote(body.current, want);
  }, [list]);

  useEffect(() => {
    const want = reveal.current;
    if (want === null) return;
    reveal.current = null;
    if (focusLost()) focusNote(body.current, want);
  }, [limits]);

  // A closed form gives the focus back to the button that opened it.
  useEffect(() => {
    if (!focusNew || creating) return;
    setFocusNew(false);
    newButton.current?.focus();
  }, [focusNew, creating]);

  // The project and its members are new on every poll: the cards get indexes and members that change only when what
  // they show does (the names of tasks and map elements, the members), so a poll that changed nothing of it leaves
  // them alone. The revision is no key: it moves only with a published map, not when a task is added or renamed.
  const links = useMemo(() => linksKey(project), [project]);
  const tasks = useMemo(() => taskIndex(project), [links]);
  const elements = useMemo(() => elementIndex(project), [links]);
  const cardMembers = useMemo(() => members, [JSON.stringify(members)]);
  const groups = useMemo(() => groupNotes(list.notes), [list.notes]);
  const loading = list.key !== key;
  const failed = !loading && Boolean(list.error);
  const count = list.notes?.length ?? 0;
  const elementLabel = forElement ? linkedElement(elements, forElement).name : '';
  const shownLimits = limits.key === key ? limits.groups : {};

  // The memory page without one of the address's filters (the others stay).
  function withoutParam(name) {
    recover.current = '';
    const rest = { for_task: forTask, for_element: forElement };
    delete rest[name];
    openPage('atlas-memory', Object.fromEntries(Object.entries(rest).filter(([, value]) => value)));
  }

  function clearFilter() {
    recover.current = '';
    resetFilters();
    if (forTask || forElement) openPage('atlas-memory');
  }

  const menus = {
    status: {
      anchor: statusButton,
      items: STATUS_FILTERS.map((id) => ({ id, label: statusFilterName(id), checked: id === status })),
      choose: setStatus,
    },
    category: {
      anchor: categoryButton,
      items: ['', ...NOTE_CATEGORIES].map((id) => ({ id, label: categoryFilterName(id), checked: id === category })),
      choose: setCategory,
    },
    scope: {
      anchor: scopeButton,
      items: SCOPE_FILTERS.map((id) => ({ id, label: scopeFilterName(id), checked: id === scope })),
      choose: setScope,
    },
  };
  const toggle = (name) => setMenu((open) => (open === name ? '' : name));
  const filterButton = (name, ref, label, on) => (
    <button ref={ref} type="button" className={'nt-filter' + (on ? ' on' : '')} aria-haspopup="menu" aria-expanded={menu === name}
      onClick={() => toggle(name)}>
      <span className="nt-filter-value">{label}</span>
      <ChevronDown size={12} aria-hidden="true" />
    </button>
  );

  let content;
  if (failed) {
    content = (
      <EmptyState icon={NotebookPen} title={t('The notes cannot be read')} text={list.error}
        action={{ label: t('Retry'), onClick: () => setReload((n) => n + 1) }} />
    );
  } else if (list.notes === null) {
    content = <p className="nt-muted">{t('Loading the notes…')}</p>;
  } else if (!count && filterChanged(filter)) {
    content = (
      <EmptyState icon={NotebookPen} title={t('No notes match the filter')}
        text={t('Change the filter or the search to see other notes.')} action={{ label: t('Clear the filter'), onClick: clearFilter }} />
    );
  } else if (!count) {
    // While the form of a new note is open, the empty memory says nothing more (it would offer a second "New note").
    content = creating ? null : (
      <EmptyState icon={NotebookPen} title={t('The memory is empty')}
        text={(
          <>
            {t('Agents and people leave notes here for whoever works next: what they learned, decided or hand over. An agent saves one with the memory tool:')}{' '}
            <code>memory(action: "save", title, content)</code>
          </>
        )}
        action={{ label: t('New note'), onClick: () => setCreating(true) }} />
    );
  } else {
    content = groups.map((group) => {
      const limit = shownLimits[group.key] || CHUNK;
      const rest = group.notes.length - limit;
      return (
        <Section key={group.key} title={groupTitle(group.key)} count={group.notes.length}>
          <ul className="nt-notes">
            {group.notes.slice(0, limit).map((note) => (
              <li key={note.id}>
                <NoteCard note={note} projectId={projectId} projectOf={projectOf} tasks={tasks} elements={elements} members={cardMembers}
                  onChanged={changed} onOpenTask={openNoteTask} onOpenElement={openNoteElement}
                  onOpenCode={onOpenCode ? openNoteCode : undefined} />
              </li>
            ))}
          </ul>
          {rest > 0 && (
            <button type="button" className="btn small nt-show-more"
              onClick={() => {
                reveal.current = group.notes[limit].id || '';
                setLimits({ key, groups: { ...shownLimits, [group.key]: limit + CHUNK } });
              }}>
              {t('Show more notes ({count})', { count: rest })}
            </button>
          )}
        </Section>
      );
    });
  }

  return (
    <div className="at-root nt-page">
      <PageHeader title={t('Agent notes')} subtitle={list.notes ? tn('{count} note', '{count} notes', count) : ''}
        actions={(
          <button ref={newButton} type="button" className="btn small primary"
            onClick={() => (creating ? body.current?.querySelector('.nt-new .nt-input')?.focus() : setCreating(true))}>
            <Plus size={13} aria-hidden="true" />
            {t('New note')}
          </button>
        )} />
      <div className="nt-toolbar" role="group" aria-label={t('Filter the notes')}>
        {filterButton('status', statusButton, t('Status: {value}', { value: statusFilterName(status) }), status !== DEFAULT_FILTER.status)}
        {filterButton('category', categoryButton, t('Category: {value}', { value: categoryFilterName(category) }), Boolean(category))}
        {filterButton('scope', scopeButton, t('Scope: {value}', { value: scopeFilterName(scope) }), Boolean(scope))}
        {forTask && (
          <Chip tone="accent" icon={ListTodo} title={t('Task {id}', { id: forTask })} onRemove={() => withoutParam('for_task')}>
            {forTask}
          </Chip>
        )}
        {forElement && (
          <Chip tone="accent" icon={MapPin} title={t('Map element {name}', { name: elementLabel })} onRemove={() => withoutParam('for_element')}>
            {elementLabel}
          </Chip>
        )}
        {/* The field keeps what is typed itself: a key press renders the field, not this page and its cards. */}
        <NoteSearch key={searchRound} onSearch={setQ} />
      </div>
      <div className="at-scroll">
        <div ref={body} className="nt-body" tabIndex={-1} aria-busy={loading || undefined}>
          {creating && (
            <section className="nt-new" aria-label={t('New note')}>
              <NoteForm project={project} label={t('New note')} submitLabel={t('Add the note')}
                initial={{ category: category || (forTask ? 'handoff' : 'architecture'), taskId: forTask, elementId: forElement }}
                onSubmit={async (values) => {
                  await createNote(projectId, values);
                  setCreating(false);
                  setFocusNew(true);
                  await changed('');
                }}
                onCancel={() => {
                  setCreating(false);
                  setFocusNew(true);
                }} />
            </section>
          )}
          {content}
        </div>
      </div>
      {menu && (
        <Menu anchor={menus[menu].anchor.current} items={menus[menu].items} width={menu === 'category' ? 220 : 200}
          onSelect={(item) => menus[menu].choose(item.id)} onClose={() => setMenu('')} />
      )}
    </div>
  );
}
