import React, { useEffect, useId, useLayoutEffect, useMemo, useReducer, useRef } from 'react';
import { Search } from 'lucide-react';
import { t } from '../i18n.mjs';
import { Avatar } from '../TaskFields.jsx';
import { MENU_START, activeIndex, backspaceStep, levelCommands, menuLevels, menuSections } from './commands.mjs';
import { giveFocusBack } from './focus.mjs';
import { ICONS } from './icons.js';
import PriorityIcon from './icons/PriorityIcon.jsx';
import StatusIcon from './icons/StatusIcon.jsx';
import { nextIndex } from './menu.mjs';
import { usePage } from './PageContext.jsx';
import Keys from './Keys.jsx';
import './shell.css';

// The picture before a command: its mark (the status, priority or person a row of a list stands for) or its icon. The
// row names it in words already, so the picture is hidden from screen readers.
function Picture({ item }) {
  const { members } = usePage();
  const { mark } = item;
  if (mark && 'status' in mark) return <span className="sh-palette-mark" aria-hidden="true"><StatusIcon status={mark.status} size={16} /></span>;
  if (mark && 'priority' in mark) return <span className="sh-palette-mark" aria-hidden="true"><PriorityIcon priority={mark.priority} size={16} /></span>;
  if (mark && 'avatar' in mark) return <span className="sh-palette-mark" aria-hidden="true"><Avatar name={mark.avatar} members={members} size={18} /></span>;
  const Icon = ICONS[item.icon];
  return Icon ? <Icon size={16} className="sh-palette-icon" aria-hidden="true" /> : null;
}

// The command menu (Ctrl/Cmd+K): one field that finds pages, projects, tasks and actions. The focus stays in the
// field; the arrow keys, Home and End move the choice, Enter runs it, Escape closes the menu, and the mouse chooses
// the row under it. A command with items (Change status…) opens a level of its own in the same menu: the field is
// cleared, a breadcrumb stands before it, and Backspace in the empty field goes back, once even when held down, to
// what was typed there, selected. A row that cannot be run (the current value) is shown but never chosen.
// build(query) returns the commands of the first level, recentIds come first in an empty menu, onRun(command) runs
// one, and start holds the levels it opens at (MENU_START: the first).
export default function CommandPalette({ build, recentIds, onRun, onClose, start = MENU_START }) {
  const dialog = useRef(null);
  const field = useRef(null);
  // Whether a Backspace that went back is still held down (backspaceStep).
  const held = useRef(false);
  // The levels, each with its query and its chosen command by ID: the rows can change while the menu is open (a live
  // update of the project).
  const [levels, dispatch] = useReducer(menuLevels, start);
  const top = levels.at(-1);
  const nested = levels.length > 1;
  const id = useId();
  const sections = useMemo(
    () => menuSections(levelCommands(levels, build), top.query, nested ? [] : recentIds),
    [build, levels, recentIds],
  );
  const rows = sections.flatMap((section) => section.items);
  // The rows before each section, so every row knows its place in the whole list.
  const offsets = sections.map((_, index) => sections.slice(0, index).reduce((sum, section) => sum + section.items.length, 0));
  const current = activeIndex(rows, top.activeId);
  const optionId = (index) => id + '-option-' + index;

  useEffect(() => {
    const element = dialog.current;
    const opener = document.activeElement;
    element.showModal();
    field.current?.focus();
    return () => {
      element.close();
      giveFocusBack(opener);
    };
  }, []);
  useEffect(() => {
    if (current >= 0) document.getElementById(optionId(current))?.scrollIntoView({ block: 'nearest' });
  }, [current, top.query, levels.length]);
  // Back on a level, its query shows selected, before the next key: typing replaces it.
  useLayoutEffect(() => {
    if (top.selected) field.current?.select();
  }, [levels.length, top.selected]);

  // A row with items opens its level; a row that cannot be run does nothing.
  function choose(item) {
    if (!item || item.disabled) return;
    if (typeof item.items === 'function') dispatch({ type: 'open', command: item });
    else onRun(item);
  }
  function onKeyDown(event) {
    if (event.nativeEvent.isComposing) return;
    const { key, repeat, ctrlKey, metaKey, altKey } = event;
    const backspace = backspaceStep(levels, { type: 'keydown', key, repeat, ctrlKey, metaKey, altKey, isComposing: false }, held.current);
    held.current = backspace.held;
    if (backspace.step) {
      // Back to the level below, and nothing deleted: the field is empty. The repeats of that Backspace, held down,
      // delete nothing either.
      event.preventDefault();
      if (backspace.step === 'back') dispatch({ type: 'back' });
    } else if (['ArrowDown', 'ArrowUp', 'Home', 'End'].includes(key)) {
      event.preventDefault();
      const next = nextIndex(rows, current, key);
      if (next >= 0) dispatch({ type: 'choose', id: rows[next].id });
    } else if (key === 'Enter') {
      event.preventDefault();
      choose(rows[current]);
    } else if ((ctrlKey || metaKey) && key.toLowerCase() === 'k') {
      // The key that opened the menu closes it again.
      event.preventDefault();
      onClose();
    }
  }

  return (
    <dialog
      ref={dialog}
      className="sh-palette"
      data-shell-dialog="commands"
      aria-label={t('Command menu')}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      // A dialog that closes some other way (the browser's close watcher, say) closes here too. When the menu leaves
      // the page its ref is gone, and the close of the element it leaves behind is not one.
      onClose={() => dialog.current && onClose()}
      onClick={(event) => {
        if (event.target === dialog.current) onClose();
      }}
    >
      <div className="sh-palette-field">
        <Search size={16} aria-hidden="true" />
        {nested && (
          <span className="sh-palette-crumb" id={id + '-crumb'} title={top.crumbs.join(' › ')}>
            {top.crumbs.map((part, index) => (
              <React.Fragment key={index}>
                {index > 0 && <span className="sh-palette-crumb-sep" aria-hidden="true">›</span>}
                <span>{part}</span>
              </React.Fragment>
            ))}
          </span>
        )}
        <input
          ref={field}
          value={top.query}
          onChange={(event) => dispatch({ type: 'type', query: event.target.value })}
          onKeyDown={onKeyDown}
          onKeyUp={(event) => {
            held.current = backspaceStep(levels, { type: 'keyup', key: event.key }, held.current).held;
          }}
          placeholder={nested ? top.title : t('Type a command, a page or a task…')}
          aria-label={nested ? top.title : t('Search for a command')}
          aria-describedby={nested ? id + '-crumb' : undefined}
          role="combobox"
          aria-expanded="true"
          aria-autocomplete="list"
          aria-controls={id + '-list'}
          aria-activedescendant={current >= 0 ? optionId(current) : undefined}
          autoComplete="off"
          spellCheck={false}
        />
      </div>
      {/* A press on a row must not take the focus from the field. */}
      <div className="sh-palette-list" id={id + '-list'} role="listbox" aria-label={nested ? top.title : t('Commands')}
        onMouseDown={(event) => event.preventDefault()}>
        {sections.map((section, sectionIndex) => (
          <div key={section.section || '-'} role="group"
            aria-labelledby={section.section ? id + '-section-' + sectionIndex : undefined}>
            {/* A level of a list has no heading of its own: the breadcrumb names it. The name of a task is cut to
                one line; its title holds all of it. */}
            {section.section && (
              <div className="sh-palette-section" id={id + '-section-' + sectionIndex} title={section.section}>
                {section.section}
              </div>
            )}
            {section.items.map((item, itemIndex) => {
              const index = offsets[sectionIndex] + itemIndex;
              return (
                <div
                  key={item.id}
                  id={optionId(index)}
                  role="option"
                  aria-selected={index === current}
                  aria-disabled={item.disabled || undefined}
                  className="sh-palette-row"
                  onMouseMove={() => !item.disabled && index !== current && dispatch({ type: 'choose', id: item.id })}
                  onClick={() => choose(item)}
                >
                  <Picture item={item} />
                  <span className="sh-palette-title">{item.title}</span>
                  {item.hint && <span className={'sh-palette-hint' + (item.mark ? ' sh-palette-note' : '')}>{item.hint}</span>}
                  {item.shortcut && <Keys keys={item.shortcut} />}
                </div>
              );
            })}
          </div>
        ))}
      </div>
      {!rows.length && <p className="sh-palette-empty">{t('No results')}</p>}
      <footer className="sh-palette-foot">
        <span><span className="sh-keys"><kbd>↑</kbd><kbd>↓</kbd></span> {t('Choose')}</span>
        <span><span className="sh-keys"><kbd>Enter</kbd></span> {t('Run')}</span>
        {nested && <span><span className="sh-keys"><kbd>⌫</kbd></span> {t('Back')}</span>}
        <span><span className="sh-keys"><kbd>Esc</kbd></span> {t('Close')}</span>
      </footer>
    </dialog>
  );
}
