import React, { useEffect, useRef, useState } from 'react';
import { Ellipsis, GitBranch, Settings, Trash2 } from 'lucide-react';
import { t } from './i18n.mjs';
import './projectMenu.css';

// The "⋯" menu next to the project name: rare actions on the whole project. github is the state of the mirror
// on GitHub (null while the project is not connected); a red dot says that the mirror needs attention.
// Deleting is offered only where onDelete is given; onSettings opens the settings page of the project.
export default function ProjectMenu({ name, disabled, github, onGitHub, onSettings, onDelete }) {
  const attention = github && (github.phase === 'error' || github.phase === 'paused' || github.warnings?.length > 0);
  const [open, setOpen] = useState(false);
  const root = useRef(null);
  useEffect(() => {
    if (!open) return undefined;
    const outside = (e) => { if (!root.current?.contains(e.target)) setOpen(false); };
    const escape = (e) => { if (e.key === 'Escape') setOpen(false); };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', escape);
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('keydown', escape);
    };
  }, [open]);
  return (
    <div className="project-menu" ref={root}>
      <button type="button" className="project-menu-trigger" aria-haspopup="menu" aria-expanded={open}
        title={t('Project options')} aria-label={t('Options of the project “{name}”', { name })} onClick={() => setOpen((v) => !v)}>
        <Ellipsis size={16} aria-hidden="true" />
        {attention && <i className="project-menu-dot attention" aria-hidden="true" />}
      </button>
      {open && (
        <div className="project-menu-list" role="menu">
          {onSettings && (
            <button type="button" role="menuitem" onClick={() => { setOpen(false); onSettings(); }}>
              <Settings size={15} aria-hidden="true" />
              {t('Project settings')}
            </button>
          )}
          <button type="button" role="menuitem" onClick={() => { setOpen(false); onGitHub(); }}>
            <GitBranch size={15} aria-hidden="true" />
            {t('GitHub integration…')}
            {github && <i className={'project-menu-dot' + (attention ? ' attention' : github.enabled ? ' on' : '')}
              title={attention ? t('The copy on GitHub needs attention') : github.enabled ? t('Connected') : t('Integration off')} />}
          </button>
          {onDelete && (
            <button type="button" role="menuitem" className="danger-item" disabled={disabled}
              onClick={() => { setOpen(false); onDelete(); }}>
              <Trash2 size={15} aria-hidden="true" />
              {t('Delete the project…')}
            </button>
          )}
        </div>
      )}
    </div>
  );
}
