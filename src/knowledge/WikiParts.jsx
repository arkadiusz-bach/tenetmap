import React, { useEffect, useState } from 'react';
import { language, t } from '../i18n.mjs';
import { memberByName, sinceText } from '../team.mjs';
import { Avatar } from '../TaskFields.jsx';

// The small parts the views of the wiki share.

// Who did something: the avatar and the name, with the agent mark when an agent did it.
export function Who({ name, members }) {
  const agent = memberByName(members, name)?.kind === 'agent';
  return (
    <span className="kb-who">
      <Avatar name={name} members={members} size={18} />
      <span className="kb-who-name">{name || t('Unknown')}</span>
      {agent && <span className="kb-agent">{t('agent')}</span>}
    </span>
  );
}

// When: how long ago, with the date and the time in the tooltip.
export function When({ time }) {
  if (!time) return null;
  return (
    <time className="kb-when" dateTime={time} title={new Date(time).toLocaleString(language)}>
      {sinceText(time)}
    </time>
  );
}

// A click that opens a link in place: the main button without a key that asks for a new tab or window.
export function plainClick(event) {
  return event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey;
}

// A link within the wiki: a real address, so it opens in a new tab on request, and onOpen for a plain click.
export function WikiLink({ href, onOpen, className, title, children, ...rest }) {
  return (
    <a
      href={href}
      className={className}
      title={title}
      onClick={(event) => {
        if (!plainClick(event)) return;
        event.preventDefault();
        onOpen();
      }}
      {...rest}
    >
      {children}
    </a>
  );
}

// A read of the wiki that failed: what went wrong, and "Try again" (onRetry reads again).
export function ReadError({ error, onRetry }) {
  return (
    <div className="kb-alert danger" role="alert">
      <span>{error}</span>
      <button type="button" className="btn small" onClick={onRetry}>
        {t('Try again')}
      </button>
    </div>
  );
}

// Whether the app shows the dark theme (data-theme on <html>, which the app keeps resolved), for the diagrams.
export function useDarkTheme() {
  const read = () => typeof document !== 'undefined' && document.documentElement.dataset.theme === 'dark';
  const [dark, setDark] = useState(read);
  useEffect(() => {
    const observer = new MutationObserver(() => setDark(read()));
    observer.observe(document.documentElement, { attributes: true, attributeFilter: ['data-theme'] });
    return () => observer.disconnect();
  }, []);
  return dark;
}
