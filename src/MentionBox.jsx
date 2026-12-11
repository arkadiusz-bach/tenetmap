import React, { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { t } from './i18n.mjs';
import { Avatar } from './TaskFields.jsx';
import { menuHost, nextIndex, placeMenu } from './shell/menu.mjs';
import { completeMention, matchMembers, mentionAt, mentionParts } from './mentions.mjs';

// The comment box of the task window with mentions as GitHub and Slack have them: "@" and a few letters open the
// list of the people to mention under the caret, each letter narrows it, ArrowUp/ArrowDown move, Enter or Tab puts
// the full name in, Escape closes the list and a click picks too. The mentions of members in the text are
// highlighted behind it (a layer under the transparent text area, with the same text, where only the mentions show).
//
// people: the members one may mention [{ name, kind }]; names: every member's name, for the highlight; members: for
// the avatars. textareaRef, value, onChange(text) and the rest go to the text area. onKeyDown hears the keys the
// list leaves alone.
export default function MentionBox({ textareaRef, value, onChange, onKeyDown, people, names, members, disabled, ...area }) {
  const own = useRef(null);
  const ref = textareaRef || own;
  const layer = useRef(null);
  const typing = useRef(null);
  const popup = useRef(null);
  const pending = useRef(null);
  const id = useId();
  const [caret, setCaret] = useState(null);
  const [focused, setFocused] = useState(false);
  const [active, setActive] = useState(0);
  const [dismissed, setDismissed] = useState(null);
  const [place, setPlace] = useState(null);

  const allNames = useMemo(() => names || people.map((p) => p.name), [names, people]);
  const open = focused && !disabled ? mentionAt(value, caret, people.map((p) => p.name)) : null;
  const shown = useMemo(() => (open ? matchMembers(people, open.query) : []), [open?.query, open?.start, people]);
  const listed = open && shown.length > 0 && dismissed !== open.start;
  const current = Math.min(active, shown.length - 1);

  // A new query starts on the first match.
  useEffect(() => setActive(0), [open?.query, open?.start]);
  // A mention typed elsewhere opens the list again after Escape.
  useEffect(() => {
    if (dismissed !== null && open?.start !== dismissed) setDismissed(null);
  }, [open?.start]);

  // The caret after a picked name, once the text is in.
  useLayoutEffect(() => {
    const box = ref.current;
    const next = pending.current;
    if (!box || !next || box.value !== next.text) return;
    pending.current = null;
    box.setSelectionRange(next.caret, next.caret);
    setCaret(next.caret);
  }, [value]);

  // The layer follows the scroll of the text area and its width without the scroll bar.
  function follow() {
    const box = ref.current;
    const back = layer.current;
    if (!box || !back) return;
    back.scrollTop = box.scrollTop;
    back.style.width = box.clientWidth + 'px';
    back.style.height = box.clientHeight + 'px';
  }
  useLayoutEffect(follow);

  // The list goes under the @ being typed (above it near the bottom of the window).
  useLayoutEffect(() => {
    if (!listed) {
      setPlace(null);
      return;
    }
    const mark = typing.current;
    if (!mark) return;
    const box = mark.getBoundingClientRect();
    // The list's own height, measured while it is hidden or where it stood, as the anchored menu does.
    const menu = popup.current;
    const items = menu?.firstChild;
    const height = menu && items ? menu.offsetHeight - items.clientHeight + items.scrollHeight : shown.length * 30 + 10;
    const viewport = { width: document.documentElement.clientWidth, height: window.innerHeight };
    setPlace(placeMenu(box, { width: 240, height }, viewport));
  }, [listed, open?.start, open?.query, shown.length, value]);

  useEffect(() => {
    if (listed) document.getElementById(id + 'o' + current)?.scrollIntoView({ block: 'nearest' });
  }, [listed, current]);

  function pick(member) {
    if (!open || !member) return;
    const next = completeMention(value, open.start, open.end, member.name);
    pending.current = next;
    onChange(next.text);
    ref.current?.focus();
  }

  function keyDown(event) {
    if (listed && !event.nativeEvent.isComposing) {
      const { key } = event;
      const plain = !event.ctrlKey && !event.metaKey && !event.altKey;
      if (key === 'ArrowDown' || key === 'ArrowUp') {
        event.preventDefault();
        event.stopPropagation();
        setActive(nextIndex(shown, current, key));
        return;
      }
      if ((key === 'Enter' || key === 'Tab') && plain && !event.shiftKey) {
        event.preventDefault();
        event.stopPropagation();
        pick(shown[current]);
        return;
      }
      if (key === 'Escape') {
        // The list closes and nothing more: the task window stays.
        event.preventDefault();
        event.stopPropagation();
        setDismissed(open.start);
        return;
      }
    }
    onKeyDown?.(event);
  }

  const caretOf = (event) => setCaret(event.target.selectionStart === event.target.selectionEnd ? event.target.selectionEnd : null);

  // The text of the layer: plain text is there only to take its room; the mentions are marked, and the mention
  // being typed carries the mark the list is placed by.
  const parts = mentionParts(value, allNames);
  const layerText = [];
  let at = 0;
  for (const part of parts) {
    const text = typeof part === 'string' ? part : part.text;
    const from = at;
    at += text.length;
    if (typeof part !== 'string') {
      layerText.push(<mark key={from} ref={open?.start === from ? typing : undefined} className="cu-mention-mark">{text}</mark>);
    } else if (open && open.start >= from && open.start < at) {
      const cut = open.start - from;
      layerText.push(text.slice(0, cut));
      layerText.push(<span key={from} ref={typing} className="cu-mention-typing">{text.slice(cut, cut + open.end - open.start)}</span>);
      layerText.push(text.slice(cut + open.end - open.start));
    } else {
      layerText.push(text);
    }
  }

  const listId = id + 'list';
  return (
    <div className="cu-mention-box">
      <div ref={layer} className="cu-mention-layer" aria-hidden="true">
        {layerText}
        {'​'}
      </div>
      <textarea
        {...area}
        ref={ref}
        value={value}
        disabled={disabled}
        aria-autocomplete="list"
        aria-controls={listed ? listId : undefined}
        aria-activedescendant={listed ? id + 'o' + current : undefined}
        onChange={(event) => {
          setCaret(event.target.selectionEnd);
          onChange(event.target.value);
        }}
        onSelect={caretOf}
        onKeyDown={keyDown}
        onScroll={follow}
        onFocus={(event) => {
          setFocused(true);
          caretOf(event);
        }}
        onBlur={() => setFocused(false)}
      />
      {listed && createPortal(
        <div ref={popup} className="sh-menu cu-mention-list" data-shell-menu="" data-placement={place?.placement}
          style={{
            left: place?.left ?? 0,
            top: place?.top ?? 0,
            width: place?.width ?? 240,
            maxHeight: place?.maxHeight,
            visibility: place ? undefined : 'hidden',
          }}>
          <div id={listId} className="sh-menu-list" role="listbox" aria-label={t('People to mention')}>
            {shown.map((member, index) => (
              <div key={member.name} id={id + 'o' + index} role="option" aria-selected={index === current}
                className={'sh-menu-item' + (index === current ? ' active' : '')}
                onMouseMove={() => index !== current && setActive(index)}
                onMouseDown={(event) => event.preventDefault()}
                onClick={() => pick(member)}>
                <span className="tw-menu-icon" aria-hidden="true"><Avatar name={member.name} members={members} size={14} /></span>
                <span className="sh-menu-label">{member.name}</span>
                {member.kind === 'agent' && <span className="sh-menu-hint">{t('agent')}</span>}
              </div>
            ))}
          </div>
        </div>,
        menuHost(ref.current, document.body),
      )}
    </div>
  );
}
