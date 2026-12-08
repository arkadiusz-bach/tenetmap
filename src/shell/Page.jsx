import React, { isValidElement, useId, useRef } from 'react';
import { X } from 'lucide-react';
import { t } from '../i18n.mjs';
import { chipTone, nextTab } from './pageParts.mjs';

// The parts every page is built of, so the pages look like one app. Styled under pg- in src/shell/shell.css, from
// the theme's variables only; the pure parts are in src/shell/pageParts.mjs. A part holds no state of its own beyond
// the keyboard handling of the tabs: the page owns every value. The texts a page passes in are translated by the
// page; the parts translate their own (the label of a chip's remove button).

const shown = (value) => value !== undefined && value !== null && value !== false && value !== '';

// An icon given as an element (<Inbox size={20} />) is drawn as it is; one given as a component (Inbox) is drawn at
// size.
function iconNode(icon, size) {
  if (isValidElement(icon)) return icon;
  const Icon = icon;
  return <Icon size={size} aria-hidden="true" />;
}

// <PageHeader title subtitle? actions? />: the 44 px row at the top of a page: the title in 15 px semibold, the
// subtitle (a count, a scope) in 12 px muted beside it, the actions (buttons, a menu) on the right.
export function PageHeader({ title, subtitle, actions }) {
  return (
    <header className="pg-header">
      <h2 className="pg-title">{title}</h2>
      {shown(subtitle) && <span className="pg-subtitle">{subtitle}</span>}
      {shown(actions) && <div className="pg-actions">{actions}</div>}
    </header>
  );
}

// <Tabs items value onChange label />: a row of tabs, items [{id, label, count?}], value the id of the selected one,
// onChange(id) when another is chosen, label the name of the row for a screen reader. Only the selected tab (the
// first when none is) is in the tab order; ← → move to the next tab and wrap, Home and End go to the ends, and the
// tab moved to is selected at once (onChange) and takes the focus. The panel under the tabs is the page's.
export function Tabs({ items, value, onChange, label }) {
  const buttons = useRef([]);
  const selected = items.findIndex((item) => item.id === value);
  const move = (event, index) => {
    const next = nextTab(items, index, event.key);
    if (next < 0 || event.altKey || event.ctrlKey || event.metaKey) return;
    event.preventDefault();
    if (next !== selected) onChange(items[next].id);
    buttons.current[next]?.focus();
  };
  return (
    <div className="pg-tabs" role="tablist" aria-label={label}>
      {items.map((item, index) => {
        const on = index === selected;
        return (
          <button key={item.id} type="button" role="tab" className={'pg-tab' + (on ? ' selected' : '')}
            aria-selected={on} tabIndex={on || (selected < 0 && index === 0) ? 0 : -1}
            ref={(node) => { buttons.current[index] = node; }}
            onClick={() => { if (!on) onChange(item.id); }}
            onKeyDown={(event) => move(event, index)}>
            {item.label}
            {shown(item.count) && <span className="pg-tab-count">{item.count}</span>}
          </button>
        );
      })}
    </div>
  );
}

// <EmptyState title text action? icon? />: what an empty page or list says, centred and at most 420 px wide: an
// icon, the title (an h3, under the page's one h2 of PageHeader), one sentence and at most one action. action is {label, onClick} (a small primary button) or a
// node of the page's own (a link); icon is a lucide component or an element.
export function EmptyState({ title, text, action, icon }) {
  let button = null;
  if (isValidElement(action)) button = action;
  else if (action && action.label) {
    button = <button type="button" className="btn primary small" onClick={action.onClick}>{action.label}</button>;
  }
  return (
    <section className="pg-empty">
      {icon && <div className="pg-empty-icon" aria-hidden="true">{iconNode(icon, 20)}</div>}
      <h3 className="pg-empty-title">{title}</h3>
      <p className="pg-empty-text">{text}</p>
      {button && <div className="pg-empty-action">{button}</div>}
    </section>
  );
}

// <Chip tone? icon? onRemove? title? children />: an 11 px pill: a filter, a cycle, a state. tone is neutral (the
// default), accent, ok, warn or danger; icon a lucide component or an element; title the tooltip. With onRemove
// the chip ends in a remove button named "Remove <title>", or "Remove <children>" when those are text.
export function Chip({ tone, icon, onRemove, title, children }) {
  const name = shown(title) ? title : typeof children === 'string' || typeof children === 'number' ? children : '';
  return (
    <span className={'pg-chip ' + chipTone(tone)} title={title}>
      {icon && <span className="pg-chip-icon" aria-hidden="true">{iconNode(icon, 11)}</span>}
      <span className="pg-chip-text">{children}</span>
      {onRemove && (
        <button type="button" className="pg-chip-remove" onClick={onRemove}
          aria-label={shown(name) ? t('Remove {name}', { name }) : t('Remove')}>
          <X size={10} aria-hidden="true" />
        </button>
      )}
    </span>
  );
}

// <Section title count? actions? children />: a part of a page: a 32 px header on --soft (the title in 12 px
// semibold, the count beside it, the actions on the right) over a line, then children. No border round it and no
// shadow: a section is not a box.
export function Section({ title, count, actions, children }) {
  const id = useId();
  return (
    <section className="pg-section" aria-labelledby={id}>
      <header className="pg-section-head">
        <h3 id={id} className="pg-section-title">{title}</h3>
        {shown(count) && <span className="pg-section-count">{count}</span>}
        {shown(actions) && <div className="pg-section-actions">{actions}</div>}
      </header>
      <div className="pg-section-body">{children}</div>
    </section>
  );
}

// <Field label children />: one row of a grid of properties: the label in 12 px muted in a 120 px column, the value
// (children) beside it.
export function Field({ label, children }) {
  return (
    <div className="pg-field">
      <div className="pg-field-label">{label}</div>
      <div className="pg-field-value">{children}</div>
    </div>
  );
}
