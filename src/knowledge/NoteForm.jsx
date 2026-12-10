import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ChevronDown, ListTodo, MapPin, Shapes } from 'lucide-react';
import Menu from '../shell/Menu.jsx';
import { t } from '../i18n.mjs';
import { NOTE_CATEGORIES, TASK_CHOICES, categoryName, elementIndex, linkedElement, parseTags, taskChoices } from './notes.mjs';
import './notes.css';

// A note written or changed in place: its category, title, content (Markdown), the task and the map element it is
// about (both optional) and its tags.
//
//   <NoteForm project initial onSubmit onCancel submitLabel label? compact? />
//
// project: the project document (its tasks and map elements fill the two pickers). initial: {category, title,
// content, taskId, elementId, tags: []}. onSubmit(values) gets {category, title, content, taskId, elementId, tags}
// and returns a promise; a refusal (the server's own words) shows in the form, which keeps what was typed and the
// focus. The parent closes the form when the promise resolves. compact: the smaller form of the task window and the
// element panel. A form that opens scrolls itself into view. Ctrl/Cmd+Enter saves; Escape cancels without closing the
// window around the form.
export default function NoteForm({ project, initial = {}, onSubmit, onCancel, submitLabel, label, compact = false }) {
  const [category, setCategory] = useState(initial.category || 'architecture');
  const [title, setTitle] = useState(initial.title || '');
  const [content, setContent] = useState(initial.content || '');
  const [taskId, setTaskId] = useState(initial.taskId || '');
  const [elementId, setElementId] = useState(initial.elementId || '');
  const [tags, setTags] = useState((initial.tags || []).join(', '));
  const [menu, setMenu] = useState('');
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const mounted = useRef(true);
  const form = useRef(null);
  const categoryButton = useRef(null);
  const taskButton = useRef(null);
  const elementButton = useRef(null);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  // Opened below the visible part of a window or a list, the form comes into view (the title field has the focus).
  useEffect(() => {
    form.current?.scrollIntoView?.({ block: 'nearest' });
  }, []);

  const elements = useMemo(() => elementIndex(project), [project]);
  const tasks = project?.tasks;
  const task = useMemo(() => (taskId ? (tasks || []).find((item) => item.id === taskId) : null), [tasks, taskId]);
  const element = linkedElement(elements, elementId);
  const filled = Boolean(title.trim() && content.trim());

  // The items of the open picker only, built again when what they show changes (not on every key of the title or the
  // content). A value the project no longer has (a task deleted since, a category of a newer server) stays in its
  // menu, chosen, so saving keeps it. The task picker holds every open task, newest first (taskChoices), and draws the
  // first TASK_CHOICES that match its search.
  const items = useMemo(() => {
    if (menu === 'category') {
      const categories = NOTE_CATEGORIES.includes(category) ? NOTE_CATEGORIES : [...NOTE_CATEGORIES, category];
      return categories.map((id) => ({ id, label: categoryName(id), checked: id === category }));
    }
    if (menu === 'task') {
      return [
        { id: '', label: t('No task'), checked: !taskId },
        ...(taskId && !task ? [{ id: taskId, label: taskId, checked: true }] : []),
        ...taskChoices(tasks, taskId).map((item) => ({ id: item.id, label: item.label || item.id, hint: item.id, checked: item.id === taskId })),
      ];
    }
    if (menu === 'element') {
      return [
        { id: '', label: t('No System element'), checked: !elementId },
        ...(elementId && !elements.has(elementId) ? [{ id: elementId, label: elementId, checked: true }] : []),
        ...[...elements.keys()].map((id) => ({ id, label: linkedElement(elements, id).name, checked: id === elementId })),
      ];
    }
    return [];
  }, [menu, category, taskId, task, tasks, elementId, elements]);
  const choose = { category: setCategory, task: setTaskId, element: setElementId };
  const anchor = { category: categoryButton, task: taskButton, element: elementButton }[menu];
  const menuTitle = { category: t('Category of the note'), task: t('Linked task'), element: t('Linked System element') }[menu];

  async function submit(event) {
    event?.preventDefault();
    if (!filled || saving) return;
    setSaving(true);
    setError('');
    try {
      await onSubmit({ category, title, content, taskId, elementId, tags: parseTags(tags) });
    } catch (failure) {
      if (mounted.current) setError(failure?.message || String(failure));
    } finally {
      if (mounted.current) setSaving(false);
    }
  }

  function onKeyDown(event) {
    if (event.key === 'Escape' && !event.defaultPrevented && !event.nativeEvent.isComposing) {
      // The form is the top-most thing: the task window around it stays open (its dialog and its Escape listeners
      // leave a press that was handled alone).
      event.preventDefault();
      event.stopPropagation();
      onCancel();
    } else if (event.key === 'Enter' && (event.ctrlKey || event.metaKey)) {
      event.preventDefault();
      submit();
    }
  }

  const toggle = (name) => setMenu((open) => (open === name ? '' : name));
  const categoryValue = categoryName(category);
  const taskValue = taskId ? (task?.label ? taskId + ' · ' + task.label : taskId) : t('No task');
  const elementValue = element?.name || t('No System element');
  return (
    <form ref={form} className={'nt-form' + (compact ? ' compact' : '')} onSubmit={submit} onKeyDown={onKeyDown}
      aria-label={label || undefined}>
      <div className="nt-form-row">
        <button ref={categoryButton} type="button" className="nt-pick" aria-haspopup="menu" aria-expanded={menu === 'category'}
          aria-label={t('Category of the note: {value}', { value: categoryValue })} onClick={() => toggle('category')}>
          <Shapes size={12} aria-hidden="true" />
          <span className="nt-pick-value">{categoryValue}</span>
          <ChevronDown size={12} aria-hidden="true" />
        </button>
        <button ref={taskButton} type="button" className="nt-pick" aria-haspopup="menu" aria-expanded={menu === 'task'}
          aria-label={t('Linked task: {value}', { value: taskId || t('No task') })} onClick={() => toggle('task')}>
          <ListTodo size={12} aria-hidden="true" />
          <span className="nt-pick-value">{taskValue}</span>
          <ChevronDown size={12} aria-hidden="true" />
        </button>
        <button ref={elementButton} type="button" className="nt-pick" aria-haspopup="menu" aria-expanded={menu === 'element'}
          aria-label={t('Linked System element: {value}', { value: elementValue })} onClick={() => toggle('element')}>
          <MapPin size={12} aria-hidden="true" />
          <span className="nt-pick-value">{elementValue}</span>
          <ChevronDown size={12} aria-hidden="true" />
        </button>
      </div>
      <input className="nt-input" value={title} autoFocus aria-label={t('Title')} placeholder={t('Title of the note')}
        onChange={(event) => setTitle(event.target.value)} />
      <textarea className="nt-input nt-textarea" value={content} rows={compact ? 3 : 6} aria-label={t('Content of the note')}
        placeholder={t('What the next person or agent should know (Markdown)')} onChange={(event) => setContent(event.target.value)} />
      <input className="nt-input" value={tags} aria-label={t('Tags')} placeholder={t('Tags separated by commas')}
        onChange={(event) => setTags(event.target.value)} />
      {error && <div className="nt-error" role="alert">{error}</div>}
      <div className="nt-form-actions">
        <button type="button" className="btn small" onClick={onCancel}>{t('Cancel')}</button>
        {/* Saving, the button stays focusable (a disabled one would drop the focus, and a refusal would leave it
            nowhere): it only waits. Without a title and content there is nothing to send. */}
        <button type="submit" className="btn small primary" disabled={!filled} aria-disabled={saving || undefined}>
          {saving ? t('Saving…') : submitLabel}
        </button>
      </div>
      {menu && (
        <Menu anchor={anchor.current} title={menuTitle} items={items} search={menu !== 'category'} width={menu === 'category' ? 220 : 320}
          limit={menu === 'task' ? TASK_CHOICES : 0} onSelect={(item) => choose[menu](item.id)} onClose={() => setMenu('')} />
      )}
    </form>
  );
}
