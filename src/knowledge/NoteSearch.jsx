import React, { useEffect, useMemo, useState } from 'react';
import { t } from '../i18n.mjs';
import { debounced } from './notes.mjs';
import './notes.css';

// How long typing pauses before the memory page asks the server, in ms.
export const SEARCH_PAUSE = 250;

// The search field of the memory page. It keeps what is typed itself, so a key press renders this field only; the
// page hears the text (trimmed) once typing pauses, and only then reads its list again.
//
//   <NoteSearch onSearch />
//
// onSearch(text) should keep its identity (a state setter). The page starts the field again (a new key) to empty it.
export default function NoteSearch({ onSearch }) {
  const [text, setText] = useState('');
  const wait = useMemo(() => debounced((value) => onSearch(value.trim()), SEARCH_PAUSE), [onSearch]);
  // A field taken off the page (emptied, or the page left) drops the text that waits.
  useEffect(() => wait.cancel, [wait]);
  return (
    <input type="search" className="nt-search" placeholder={t('Search the notes')} aria-label={t('Search the notes')} value={text}
      onChange={(event) => {
        setText(event.target.value);
        wait.push(event.target.value);
      }} />
  );
}
