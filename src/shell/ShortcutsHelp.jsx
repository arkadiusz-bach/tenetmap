import React, { useEffect, useId, useRef } from 'react';
import { X } from 'lucide-react';
import { t } from '../i18n.mjs';
import { helpSections } from './buildCommands.mjs';
import { giveFocusBack } from './focus.mjs';
import Keys from './Keys.jsx';
import './shell.css';

// The help with every keyboard shortcut (the ? key): the shell's own, generated from its bindings, and then those of
// the Tasks, Triage and System pages, which work while their page is open. A shortcut with alternatives (J or K) lists each as
// key caps.
export default function ShortcutsHelp({ bindings, onClose }) {
  const dialog = useRef(null);
  const id = useId();
  useEffect(() => {
    const element = dialog.current;
    const opener = document.activeElement;
    element.showModal();
    return () => {
      element.close();
      giveFocusBack(opener);
    };
  }, []);
  const sections = helpSections(bindings);
  return (
    <dialog
      ref={dialog}
      className="sh-help"
      data-shell-dialog="shortcuts"
      aria-labelledby={id + '-title'}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      // A dialog that closes some other way (the browser's close watcher, say) closes here too. When the help leaves
      // the page its ref is gone, and the close of the element it leaves behind is not one.
      onClose={() => dialog.current && onClose()}
      onClick={(event) => {
        if (event.target === dialog.current) onClose();
      }}
    >
      <header className="sh-help-head">
        <h2 id={id + '-title'}>{t('Keyboard shortcuts')}</h2>
        <button type="button" className="iconbtn" aria-label={t('Close')} title={t('Close')} onClick={onClose}>
          <X size={16} aria-hidden="true" />
        </button>
      </header>
      <div className="sh-help-body">
        {sections.map((section, index) => (
          <section key={section.section} aria-labelledby={id + '-section-' + index}>
            <h3 id={id + '-section-' + index}>{section.section}</h3>
            <dl>
              {section.items.map((item) => (
                <div key={item.id} className="sh-help-row">
                  <dt>{item.title}</dt>
                  <dd>
                    {[].concat(item.keys).map((keys, alternative) => (
                      <React.Fragment key={keys}>
                        {alternative > 0 && <span className="sh-keys-or">{t('or')}</span>}
                        <Keys keys={keys} />
                      </React.Fragment>
                    ))}
                  </dd>
                </div>
              ))}
            </dl>
          </section>
        ))}
      </div>
    </dialog>
  );
}
