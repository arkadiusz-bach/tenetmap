import React, { useEffect, useRef, useState } from 'react';
import { Calendar, X } from 'lucide-react';
import { t } from '../i18n.mjs';
import { busyProps, formatDay } from './parts.jsx';
import './projects.css';

// <DateField value label placeholder onSave open? busy? onOpen? />: a day edited in place. It shows as a button with
// the day (or the placeholder); a click or Enter turns it into the browser's date field, which saves on Enter or when
// the focus leaves it (only a changed day is saved), and gives up the change on Escape; the focus then comes back to
// the button. onSave(day) gets the new day, or null when the field was emptied or cleared with the cross. open: start
// in the field (a link that asks to set the dates). busy: the save of this day is on its way, so the button takes no
// edit until the page has the answer. onOpen: called when a click opens the field.
export default function DateField({ value, label, placeholder, onSave, open = false, busy = false, onOpen }) {
  const [editing, setEditing] = useState(open);
  const [draft, setDraft] = useState(value || '');
  const input = useRef(null);
  const button = useRef(null);
  const settled = useRef(false);
  const back = useRef(false);

  useEffect(() => {
    if (editing) {
      settled.current = false;
      input.current?.focus();
    } else if (back.current) {
      back.current = false;
      button.current?.focus();
    }
  }, [editing]);

  function start() {
    if (busy) return;
    setDraft(value || '');
    setEditing(true);
    onOpen?.();
  }

  // Ends the editing once: Enter, Escape, the cross and the focus leaving all come here, and the first one decides.
  // The focus comes back to the button, unless it left for something else (then it stays where the person put it).
  function finish(save, day = draft, refocus = true) {
    if (settled.current) return;
    settled.current = true;
    if (save && (day || '') !== (value || '')) onSave(day || null);
    back.current = refocus;
    setEditing(false);
  }

  if (editing) {
    return (
      <span className="pj-date-edit">
        <input ref={input} type="date" className="pj-date-input" aria-label={label} value={draft}
          onChange={(event) => setDraft(event.target.value)}
          onBlur={() => finish(true, draft, false)}
          onKeyDown={(event) => {
            if (event.key === 'Enter') {
              event.preventDefault();
              finish(true);
            } else if (event.key === 'Escape') {
              // Handled here: nothing around the field closes as well.
              event.preventDefault();
              event.stopPropagation();
              finish(false);
            }
          }} />
        {value && (
          // A press keeps the focus in the field, so the field does not save on its way out first. Out of the tab
          // order: Tab leaves the field for the next control, which stays when the field closes (the cross goes with
          // it, and the focus with it to the page).
          <button type="button" className="iconbtn pj-date-clear" tabIndex={-1}
            aria-label={t('Clear {name}', { name: label })} onMouseDown={(event) => event.preventDefault()}
            onClick={() => finish(true, '')}>
            <X size={13} aria-hidden="true" />
          </button>
        )}
      </span>
    );
  }
  return (
    <button ref={button} type="button" className={'pj-prop' + (value ? '' : ' empty')}
      aria-label={value ? label + ': ' + formatDay(value) : label} title={label} {...busyProps(busy)} onClick={start}>
      <Calendar size={13} aria-hidden="true" />
      <span className="pj-prop-text">{value ? formatDay(value) : placeholder}</span>
    </button>
  );
}
