import React, { useEffect, useRef, useState } from 'react';
import { t } from '../i18n.mjs';
import { giveFocusBack } from '../shell/focus.mjs';
import { escapeStep } from './taskWindow.mjs';
import './taskWindow.css';

// The field an editor focuses when it opens. MarkdownEditor puts its editable area on the page a moment after the
// editor itself, so the editor looks again for a few frames.
const FIELD = 'input:not([type="hidden"]):not([disabled]), textarea:not([disabled]), [contenteditable="true"]';
const TRIES = 30;
// A list open under a field of the Edit form (its task and map pickers, SearchPicker of src/TaskFields.jsx), which
// closes on Escape by itself.
const OPEN_LIST = '.tpicker [role="listbox"]';

// <InlineEditor onCancel returnTo? dirty? className? children />: a part of the task window edited in place (the
// title, the description, the acceptance criterion, a comment, the whole task in the Edit form) or a small form opened
// in it (the reason of a cancel or a decline).
// - It takes the focus when it opens: its first field, the end of the text selected for none.
// - Escape inside it closes it (onCancel) and nothing more: the window around it stays, and a second Escape closes
//   the window. With typed text that is not saved (dirty), the first Escape asks first, inline: "Continue editing"
//   (focused; Escape too) goes back to where the text was, "Discard changes" closes it. An open menu inside it keeps
//   its Escape (the menu stops the press), and so does a list open under one of its fields. escapeStep
//   (./taskWindow.mjs) decides.
// - When it closes the focus goes back to returnTo (a ref to what opened it: the Edit button, the title), unless the
//   focus has moved on by itself (a click elsewhere).
export default function InlineEditor({ onCancel, returnTo, dirty = false, className = '', children, ...rest }) {
  const root = useRef(null);
  const stayButton = useRef(null);
  const typing = useRef(null);
  const [asking, setAsking] = useState(false);
  const cancel = useRef(onCancel);
  cancel.current = onCancel;

  useEffect(() => {
    let frame = 0;
    let tries = 0;
    function focusField() {
      const field = root.current?.querySelector(FIELD);
      if (field) {
        field.focus();
        if (typeof field.setSelectionRange === 'function' && typeof field.value === 'string' && field.type !== 'number') {
          field.setSelectionRange(field.value.length, field.value.length);
        }
        return;
      }
      if (tries++ < TRIES) frame = requestAnimationFrame(focusField);
    }
    focusField();
    return () => cancelAnimationFrame(frame);
  }, []);

  // React takes the editor off the page before the focus can move; unless something else took it, it goes back.
  useEffect(() => () => giveFocusBack(returnTo?.current), []);

  useEffect(() => {
    if (asking) stayButton.current?.focus();
  }, [asking]);

  // Back to the text: the question goes, and the focus returns to where it was in the editor.
  function stay() {
    const back = typing.current;
    const field = back?.isConnected && root.current?.contains(back) ? back : root.current?.querySelector(FIELD);
    field?.focus();
    setAsking(false);
  }
  function discard() {
    setAsking(false);
    cancel.current?.();
  }

  return (
    <div ref={root} className={className} {...rest}
      onKeyDown={(event) => {
        if (event.key !== 'Escape' || event.nativeEvent.isComposing) return;
        const step = escapeStep({
          asking,
          dirty,
          prevented: event.defaultPrevented,
          fromText: Boolean(event.target.isContentEditable),
        });
        if (step === 'ignore') return;
        event.preventDefault();
        event.stopPropagation();
        if (root.current?.querySelector(OPEN_LIST)) return;
        if (step === 'stay') stay();
        else if (step === 'ask') {
          typing.current = document.activeElement;
          setAsking(true);
        } else cancel.current?.();
      }}>
      {children}
      {asking && (
        <div className="tw-leave" role="alert">
          <span>{t('The changes are not saved. Discard them?')}</span>
          <span className="tw-leave-actions">
            <button ref={stayButton} type="button" className="btn small" onClick={stay}>{t('Continue editing')}</button>
            <button type="button" className="btn small danger" onClick={discard}>{t('Discard changes')}</button>
          </span>
        </div>
      )}
    </div>
  );
}
