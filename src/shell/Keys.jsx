import React from 'react';
import { t } from '../i18n.mjs';
import { isApplePlatform, keyCaps } from './shortcuts.mjs';
import './shell.css';

// Cmd on a Mac, iPhone or iPad, Ctrl elsewhere. navigator.userAgentData is newer and not in every browser.
export const APPLE = typeof navigator !== 'undefined' && isApplePlatform(navigator.userAgentData?.platform || navigator.platform);

// The keys of a binding as text for a tooltip: Ctrl+\ elsewhere, ⌘\ on a Mac.
export function keyLabel(keys) {
  return keyCaps(keys, APPLE).map((step) => step.join(APPLE ? '' : '+')).join(' ');
}

// The key caps of a binding, such as Ctrl K, or G then I for a sequence.
export default function Keys({ keys, className = '' }) {
  return (
    <span className={'sh-keys ' + className}>
      {keyCaps(keys, APPLE).map((step, index) => (
        <React.Fragment key={index}>
          {index > 0 && <span className="sh-keys-then">{t('then')}</span>}
          {step.map((cap) => <kbd key={cap}>{cap}</kbd>)}
        </React.Fragment>
      ))}
    </span>
  );
}
