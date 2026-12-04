import React, { useEffect, useId, useRef, useState } from 'react';
import { Check, ChevronUp, Columns2, FolderTree, X } from 'lucide-react';
import { t } from './i18n.mjs';
import '../web/folder-views.css';

const views = [
  {
    id: 'pencil',
    name: t('Thin outline'),
    shortName: t('Outline'),
    hint: t('A grey outline surrounds the cards of the folder. On hover it takes the color of its label. Click a name in the tree to open the description.'),
  },
  {
    id: 'tree',
    name: t('Tree on the card'),
    shortName: t('Tree'),
    hint: t('Click a name in the tree under the card to open the details of the folder.'),
  },
  {
    id: 'focus',
    name: t('Group on demand'),
    shortName: t('On demand'),
    hint: t('Point at or click the name of a folder to see the outline of its group.'),
  },
];

function DiagramPreview({ view }) {
  return (
    <svg className="folder-view-preview" viewBox="0 0 64 36" aria-hidden="true">
      {view === 'tree' ? (
        <>
          <rect className="fv-card" x="8" y="3" width="48" height="30" rx="3" />
          <path className="fv-title" d="M14 9h6m4 0h19" />
          <path className="fv-stroke" d="M15 14v10h5m-5-8h5" />
          <path className="fv-folder" d="M21 13h3l1 1h5v5h-9zM22 22h3l1 1h5v5h-9z" />
          <path className="fv-stroke" d="M33 16.5h11m-10 9h9" />
        </>
      ) : (
        <>
          <path
            className={view === 'focus' ? 'fv-focus-outline' : 'fv-outline'}
            d={view === 'focus'
              ? 'M6 4h31q4 0 4 4v8q0 4-4 4H6q-4 0-4-4V8q0-4 4-4z'
              : 'M6 4h31q3 0 6 3l16 13q3 2 3 6v3q0 4-4 4H44q-3 0-6-2L5 20q-3-1-3-5V8q0-4 4-4z'}
          />
          <path className="fv-stroke" d="M19 11h6m11 2 9 10" />
          <g className="fv-card">
            <rect x="6" y="8" width="13" height="8" rx="1.5" />
            <rect x="24" y="8" width="13" height="8" rx="1.5" />
            <rect x="43" y="21" width="14" height="8" rx="1.5" />
          </g>
          <path className="fv-stroke" d="M9 13h7m11 0h7m12 13h8" />
          {view === 'focus' && <path className="fv-pointer" d="m23 15 1 11 3-3 3 5 2-1-3-5 5-1z" />}
        </>
      )}
    </svg>
  );
}

export default function FolderViewPicker({ mode, onChange }) {
  const [open, setOpen] = useState(false);
  const root = useRef(null);
  const trigger = useRef(null);
  const panel = useRef(null);
  const id = useId();
  const active = views.find((view) => view.id === mode);
  const label = t('Choose the view of folders');

  useEffect(() => {
    if (!open) return;
    const first = panel.current.querySelector('input:checked') ?? panel.current.querySelector('input');
    first.focus({ preventScroll: true });
    const outside = (event) => {
      if (!root.current?.contains(event.target)) setOpen(false);
    };
    document.addEventListener('pointerdown', outside);
    return () => document.removeEventListener('pointerdown', outside);
  }, [open]);

  function close() {
    setOpen(false);
    trigger.current?.focus({ preventScroll: true });
  }

  return (
    <div
      className="folder-view-picker"
      ref={root}
      onBlur={(event) => {
        if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) setOpen(false);
      }}
      onKeyDown={(event) => {
        if (open && event.key === 'Escape') {
          event.stopPropagation();
          close();
        }
      }}
    >
      <button
        ref={trigger}
        type="button"
        className="folder-view-trigger"
        data-active={Boolean(active)}
        title={active ? label + ' · ' + active.name : label}
        aria-label={label}
        aria-haspopup="dialog"
        aria-expanded={open}
        aria-controls={open ? id : undefined}
        onClick={() => setOpen(!open)}
      >
        <Columns2 size={15} aria-hidden="true" />
        <span className="fv-trigger-name">{active?.name ?? t('Collapsible folders')}</span>
        <span className="fv-trigger-short">{active?.shortName ?? t('Folders')}</span>
        <ChevronUp size={12} aria-hidden="true" />
      </button>
      {open && (
        <div
          ref={panel}
          id={id}
          className="folder-view-panel"
          role="dialog"
          aria-labelledby={id + '-title'}
        >
          <div className="fv-heading">
            <strong id={id + '-title'}>{t('Folder views')}</strong>
            <button type="button" className="fv-close" onClick={close} aria-label={t('Close the choice of view')}>
              <X size={15} aria-hidden="true" />
            </button>
          </div>
          <div className="fv-choices" role="radiogroup" aria-labelledby={id + '-title'}>
            {views.map((view) => (
              <label className="fv-choice" key={view.id} title={view.hint}>
                <input
                  type="radio"
                  name={id}
                  value={view.id}
                  checked={mode === view.id}
                  onChange={() => onChange(view.id)}
                />
                <DiagramPreview view={view.id} />
                <span>{view.name}</span>
                {mode === view.id && <Check size={12} className="fv-check" aria-hidden="true" />}
              </label>
            ))}
          </div>
          <p className="fv-hint" aria-live="polite">
            {active?.hint ?? t('The arrow at the heading of a folder collapses or expands its content.')}
          </p>
          <button
            type="button"
            className="folder-view-reset"
            disabled={mode === 'contour'}
            onClick={() => {
              onChange('contour');
              close();
            }}
          >
            <FolderTree size={13} aria-hidden="true" /> {t('Show collapsible folders')}
          </button>
        </div>
      )}
    </div>
  );
}
