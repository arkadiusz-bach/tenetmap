import React, { useEffect, useRef, useState } from 'react';
import { Check, ChevronsUpDown, House, Plus, Settings } from 'lucide-react';
import { t } from './i18n.mjs';
import './projectSwitcher.css';

// The first letter of a project's name, for the square that stands for it in the collapsed menu.
export const projectInitial = (name) => (String(name || '').trim()[0] || '?').toLocaleUpperCase();

// The project choice at the top of the menu: the current project, a list of the others, a new project
// and the settings of the current one. In the collapsed menu only the square with the initial shows,
// and the list opens beside the menu.
// waiting: how many things wait for the owner in each project; a dot on the button tells about the others.
export default function ProjectSwitcher({ projects, current, waiting = {}, onSwitch, onNew, onSettings, onOverview }) {
  const [open, setOpen] = useState(false);
  const [place, setPlace] = useState(null);
  const root = useRef(null);
  const list = useRef(null);
  const active = projects.find((p) => p.id === current);
  useEffect(() => {
    if (!open) return undefined;
    const outside = (e) => { if (!root.current?.contains(e.target)) setOpen(false); };
    const keys = (e) => {
      if (e.key === 'Escape') {
        // Handled: the menu at the side around the switcher on a phone stays open (src/shell/useEscape.js).
        e.preventDefault();
        setOpen(false);
        root.current?.querySelector('.project-switcher-trigger')?.focus();
        return;
      }
      if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
      const items = [...(list.current?.querySelectorAll('[role="menuitem"], [role="menuitemradio"]') || [])];
      if (!items.length) return;
      e.preventDefault();
      const at = items.indexOf(document.activeElement);
      const next = e.key === 'ArrowDown' ? (at + 1) % items.length : (at - 1 + items.length) % items.length;
      items[next].focus();
    };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', keys);
    requestAnimationFrame(() => list.current?.querySelector('[aria-checked="true"], [role="menuitem"]')?.focus());
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('keydown', keys);
    };
  }, [open]);
  const choose = (action) => () => {
    setOpen(false);
    action();
  };
  const name = active?.name || t('No projects');
  return (
    <div className="project-switcher" ref={root}>
      <button type="button" className="project-switcher-trigger" aria-haspopup="menu" aria-expanded={open}
        title={t('Project: {name}', { name })} aria-label={t('Project: {name}. Change the project', { name })}
        onClick={(e) => {
          // The list is fixed to the window, so the scrolling menu does not cut it off. Below the button in the
          // open menu, and beside the narrow one when the menu is collapsed.
          const box = e.currentTarget.getBoundingClientRect();
          const narrow = box.width < 80;
          setPlace(narrow ? { left: box.right + 8, top: box.top } : { left: box.left, top: box.bottom + 4, width: Math.max(box.width, 220) });
          setOpen((v) => !v);
        }}>
        <span className="project-switcher-mark" aria-hidden="true">
          {active ? projectInitial(active.name) : '–'}
          {projects.some((p) => p.id !== current && waiting[p.id]) && <i className="project-switcher-alert" />}
        </span>
        <span className="project-switcher-text">
          <small>{t('Project')}</small>
          <b>{name}</b>
        </span>
        <ChevronsUpDown size={15} aria-hidden="true" className="project-switcher-chevron" />
      </button>
      {open && (
        <div className="project-switcher-list" role="menu" ref={list} aria-label={t('Projects')} style={place || undefined}>
          <small className="project-switcher-group">{t('Projects')}</small>
          <div className="project-switcher-projects">
            {projects.map((p) => (
              <button type="button" role="menuitemradio" aria-checked={p.id === current} key={p.id}
                className={p.id === current ? 'current' : ''} title={p.name} onClick={choose(() => onSwitch(p.id))}>
                <span className="project-switcher-mark" aria-hidden="true">{projectInitial(p.name)}</span>
                <span className="project-switcher-name">{p.name}</span>
                {waiting[p.id] > 0 && (
                  <span className="project-switcher-count" title={t('Waiting for you: {count}', { count: waiting[p.id] })}>
                    {waiting[p.id]}
                  </span>
                )}
                {p.id === current && <Check size={15} aria-hidden="true" />}
              </button>
            ))}
          </div>
          <hr />
          {active && (
            <>
              <button type="button" role="menuitem" onClick={choose(onOverview)}>
                <House size={15} aria-hidden="true" />
                {t('Purpose and scope')}
              </button>
              <button type="button" role="menuitem" onClick={choose(onSettings)}>
                <Settings size={15} aria-hidden="true" />
                {t('Project settings')}
              </button>
            </>
          )}
          <button type="button" role="menuitem" onClick={choose(onNew)}>
            <Plus size={15} aria-hidden="true" />
            {t('New project')}
          </button>
        </div>
      )}
    </div>
  );
}
