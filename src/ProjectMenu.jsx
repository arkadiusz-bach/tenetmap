import React, { useEffect, useRef, useState } from 'react';
import { Download, Ellipsis, Settings, Trash2 } from 'lucide-react';
import { t } from './i18n.mjs';
import './projectMenu.css';

// The "⋯" menu next to the project name: rare actions on the whole project.
// Deleting is offered only where onDelete is given; onSettings opens the settings page of the project.
// onExport writes the export (Markdown and project.json) to docs/export of the project's repository, or downloads it.
export default function ProjectMenu({ name, disabled, onSettings, onExport, onDelete }) {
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
      </button>
      {open && (
        <div className="project-menu-list" role="menu">
          {onSettings && (
            <button type="button" role="menuitem" onClick={() => { setOpen(false); onSettings(); }}>
              <Settings size={15} aria-hidden="true" />
              {t('Project settings')}
            </button>
          )}
          {onExport && (
            <button type="button" role="menuitem" disabled={disabled} title={t('Write the assumptions, the System and the tasks to docs/export of the project repository, or download them as a zip')}
              onClick={() => { setOpen(false); onExport(); }}>
              <Download size={15} aria-hidden="true" />
              {t('Export')}
            </button>
          )}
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
