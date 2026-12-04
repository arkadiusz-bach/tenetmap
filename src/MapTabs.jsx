import React, { useEffect, useRef } from 'react';
import { Layers, X } from 'lucide-react';
import { t } from './i18n.mjs';
import './mapTabs.css';

export default function MapTabs({ tabs, activeId, onActivate, onClose }) {
  const buttons = useRef(new Map());
  const restoreFocus = useRef(false);

  useEffect(() => {
    const active = buttons.current.get(activeId);
    if (active) {
      active.parentElement.scrollIntoView({ block: 'nearest', inline: 'nearest' });
      if (restoreFocus.current) active.focus({ preventScroll: true });
    }
    restoreFocus.current = false;
  }, [activeId, tabs.length]);

  function close(id) {
    restoreFocus.current = true;
    onClose(id);
  }

  function handleKey(event, index) {
    const { id } = tabs[index];
    let target;
    switch (event.key) {
      case 'ArrowRight':
        target = (index + 1) % tabs.length;
        break;
      case 'ArrowLeft':
        target = (index - 1 + tabs.length) % tabs.length;
        break;
      case 'Home':
        target = 0;
        break;
      case 'End':
        target = tabs.length - 1;
        break;
      case 'Delete':
        if (id === null) return;
        event.preventDefault();
        event.stopPropagation();
        close(id);
        return;
      default:
        return;
    }
    event.preventDefault();
    event.stopPropagation();
    buttons.current.get(tabs[target].id)?.focus({ preventScroll: true });
    onActivate(tabs[target].id);
  }

  if (tabs.length < 2) return null;

  return (
    <div className="map-tabs" role="tablist" aria-label={t('Open maps')}>
      {tabs.map(({ id, label }, index) => {
        const active = id === activeId;
        return (
          <div
            key={id === null ? 'root' : 'node-' + id}
            className={'map-tabs__item' + (active ? ' is-active' : '')}
            role="presentation"
          >
            <button
              type="button"
              role="tab"
              className="map-tabs__tab"
              ref={(node) => {
                if (node) buttons.current.set(id, node);
                else buttons.current.delete(id);
              }}
              aria-selected={active}
              tabIndex={active ? 0 : -1}
              title={label}
              onClick={() => onActivate(id)}
              onKeyDown={(event) => handleKey(event, index)}
            >
              {id === null && <Layers size={13} aria-hidden="true" />}
              <span>{label}</span>
            </button>
            {id !== null && (
              <button
                type="button"
                className="map-tabs__close"
                aria-label={t('Close the tab · {label}', { label })}
                title={t('Close the tab · {label}', { label })}
                onClick={() => close(id)}
                tabIndex={active ? 0 : -1}
              >
                <X size={13} aria-hidden="true" />
              </button>
            )}
          </div>
        );
      })}
    </div>
  );
}
