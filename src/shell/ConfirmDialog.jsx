import React, { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { t } from '../i18n.mjs';
import { createConfirm, firstFocus } from './confirmDialog.mjs';
import './confirmDialog.css';

// The app's confirmation, in place of the browser's own:
//
//   const [confirmDialog, askToConfirm] = useConfirm();
//   …the component renders {confirmDialog}…
//   if (await askToConfirm({ title, body?, confirmLabel, danger? })) …
//
// The question resolves true when the person confirms and false when they cancel (or when the component goes away
// first). The dialog is modal and names itself (data-shell-dialog="confirm"), so the app's shortcuts stay quiet under
// it; its title is its accessible name and the body, when given, its description. It offers Cancel and the confirm
// label, danger-styled for a danger question.
// - The focus starts on Cancel for a danger question, so a stray Enter deletes nothing, and on the confirm button
//   otherwise (firstFocus in ./confirmDialog.mjs). Enter presses the focused button; a held Enter does not repeat into
//   the dialog.
// - Escape and a press on the backdrop cancel.
// - When it closes, the focus goes back to what had it before it opened.
// - Keys and presses inside it stay its own: no handler of the page around it hears them (the task window closes on
//   Escape, a form sends on Enter).
export default function ConfirmDialog({ title, body = '', confirmLabel, danger = false, onAnswer }) {
  const id = useId();
  const ref = useRef(null);
  const cancelButton = useRef(null);
  const confirmButton = useRef(null);
  // A press that starts on the backdrop and ends there cancels; one that only ends there (a drag out of the text)
  // does not.
  const pressedOutside = useRef(false);
  const [opener] = useState(() => (typeof document === 'undefined' ? null : document.activeElement));

  // Opened before the first paint, so the focus moves at once; closed before React takes the element off the page,
  // so the focus can still go back.
  useLayoutEffect(() => {
    const dialog = ref.current;
    dialog.showModal();
    (firstFocus({ danger }) === 'cancel' ? cancelButton : confirmButton).current?.focus();
    return () => {
      if (dialog.open) dialog.close();
      const now = document.activeElement;
      const lost = !now || now === document.body || dialog.contains(now);
      if (lost && opener?.isConnected) opener.focus();
    };
  }, []);

  const dialog = (
    <dialog ref={ref} className="sh-confirm" data-shell-dialog="confirm" aria-labelledby={id + 'title'}
      aria-describedby={body ? id + 'body' : undefined}
      onCancel={(event) => {
        event.preventDefault();
        event.stopPropagation();
        onAnswer(false);
      }}
      onKeyDown={(event) => {
        event.stopPropagation();
        if (event.key === 'Escape' && !event.nativeEvent.isComposing) {
          event.preventDefault();
          onAnswer(false);
        } else if (event.key === 'Enter' && event.repeat) event.preventDefault();
      }}
      onPointerDown={(event) => {
        pressedOutside.current = event.target === ref.current;
      }}
      onClick={(event) => {
        event.stopPropagation();
        if (event.target === ref.current && pressedOutside.current) onAnswer(false);
        pressedOutside.current = false;
      }}>
      <div className="sh-confirm-body">
        <h2 id={id + 'title'} className="sh-confirm-title">{title}</h2>
        {body && <p id={id + 'body'} className="sh-confirm-text">{body}</p>}
        <div className="sh-confirm-actions">
          <button ref={cancelButton} type="button" className="btn" onClick={() => onAnswer(false)}>{t('Cancel')}</button>
          <button ref={confirmButton} type="button" className={danger ? 'btn danger sh-confirm-danger' : 'btn primary'}
            onClick={() => onAnswer(true)}>{confirmLabel}</button>
        </div>
      </div>
    </dialog>
  );
  // In the body, so no style of the part that asked reaches it; on the server (a test) there is no body.
  return typeof document === 'undefined' ? dialog : createPortal(dialog, document.body);
}

// [dialog, confirm]: the dialog to render (null while nothing is asked) and the function that asks. A question
// still open when the component goes away is answered with no.
export function useConfirm() {
  const [shown, setShown] = useState(null);
  const [asker] = useState(() => createConfirm(setShown));
  useEffect(() => () => asker.answer(false), [asker]);
  const dialog = shown ? <ConfirmDialog key={shown.id} {...shown.question} onAnswer={asker.answer} /> : null;
  return [dialog, asker.ask];
}
