import React, { useRef, useState } from 'react';
import { Ellipsis, Plus } from 'lucide-react';
import { t } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import { Tabs } from '../shell/Page.jsx';
import { MAX_VIEWS, VIEW_NAME_LIMIT } from './viewState.mjs';

// The bar at the top of the Tasks page: the tabs (Active, Backlog, All and the project's saved views), the menu of
// the saved view that is open (rename it, update it with the current settings, drop the changes, delete it), the +
// that saves what the page shows as a new view, and on the right the page's tools (children: the search, Filter,
// Display, the layout switch and the menu of the page). A name or a question about a view opens in a short form
// under the bar, which Escape closes.
//
// tabs: [{id, label}]; view: the saved view open, or null; dirty: its settings changed since it was saved. onSave,
// onRename, onUpdate and onDelete send the change and resolve to the answer (undefined after an error, which the
// app shows).
export default function ViewBar({ tabs, tab, onTab, view, dirty, canAdd, busy, onSave, onRename, onUpdate, onReset, onDelete, children }) {
  const [form, setForm] = useState(null);
  const [menu, setMenu] = useState(false);
  const menuButton = useRef(null);
  const addButton = useRef(null);
  const bar = useRef(null);

  // The focus goes back to the button the form came from, or to the open tab when that button is gone.
  function closeForm(from) {
    setForm(null);
    requestAnimationFrame(() => {
      const back = from === 'save' ? addButton.current : menuButton.current;
      (back?.isConnected && !back.disabled ? back : bar.current?.querySelector('.pg-tab.selected'))?.focus();
    });
  }

  // A form about a saved view shows while that view is open; another tab hides it.
  const shown = form && (form.kind === 'save' || (view && form.view === view.id)) ? form : null;

  async function submit(event) {
    event.preventDefault();
    const name = shown.name.trim();
    if (shown.kind !== 'delete' && !name) return;
    let done;
    if (shown.kind === 'save') done = await onSave(name);
    else if (shown.kind === 'rename') done = await onRename(view, name);
    else done = await onDelete(view);
    if (done) closeForm(shown.kind);
  }

  const items = view
    ? [
      { id: 'rename', label: t('Rename…') },
      { id: 'update', label: t('Update the view with the current settings'), disabled: !dirty },
      { id: 'reset', label: t('Drop the changes'), disabled: !dirty },
      { id: 'delete', label: t('Delete the view…'), danger: true },
    ]
    : [];

  return (
    <div className="tv-head" ref={bar}>
      <div className="tv-bar">
        <Tabs items={tabs} value={tab} onChange={onTab} label={t('Views of the tasks')} />
        <div className="tv-bar-views">
          {view && (
            <button ref={menuButton} type="button" className={'tv-icon' + (dirty ? ' tv-dirty' : '')} aria-haspopup="menu" aria-expanded={menu}
              aria-label={t('Menu of the view {name}', { name: view.name })} title={t('Menu of the view {name}', { name: view.name })}
              onClick={() => setMenu((open) => !open)}>
              <Ellipsis size={15} aria-hidden="true" />
            </button>
          )}
          <button ref={addButton} type="button" className="tv-icon" disabled={!canAdd || busy}
            aria-label={t('Save as a view')}
            title={canAdd ? t('Save as a view') : t('A project keeps at most {count} views.', { count: MAX_VIEWS })}
            onClick={() => setForm({ kind: 'save', name: '' })}>
            <Plus size={15} aria-hidden="true" />
          </button>
        </div>
        <div className="tv-tools">{children}</div>
      </div>
      {menu && view && (
        <Menu anchor={menuButton.current} items={items} title={view.name} onClose={() => setMenu(false)}
          onSelect={(item) => {
            if (item.id === 'rename') setForm({ kind: 'rename', name: view.name, view: view.id });
            else if (item.id === 'delete') setForm({ kind: 'delete', name: '', view: view.id });
            else if (item.id === 'update') onUpdate(view);
            else if (item.id === 'reset') onReset();
          }} />
      )}
      {shown && (
        <form className="tv-form" onSubmit={submit}
          onKeyDown={(event) => {
            if (event.key !== 'Escape') return;
            event.preventDefault();
            event.stopPropagation();
            closeForm(shown.kind);
          }}>
          {shown.kind === 'delete' ? (
            <span className="tv-form-text">{t('Delete the view {name}? The tasks stay as they are.', { name: view.name })}</span>
          ) : (
            <input autoFocus value={shown.name} maxLength={VIEW_NAME_LIMIT} aria-label={t('Name of the view')}
              placeholder={t('Name of the view')} onChange={(event) => setForm({ ...shown, name: event.target.value })} />
          )}
          <button type="submit" className={'btn small ' + (shown.kind === 'delete' ? 'danger' : 'primary')}
            autoFocus={shown.kind === 'delete'} disabled={busy || (shown.kind !== 'delete' && !shown.name.trim())}>
            {shown.kind === 'delete' ? t('Delete') : t('Save')}
          </button>
          <button type="button" className="btn small" onClick={() => closeForm(shown.kind)}>{t('Cancel')}</button>
        </form>
      )}
    </div>
  );
}
