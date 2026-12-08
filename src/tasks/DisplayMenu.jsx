import React, { useRef, useState } from 'react';
import { Columns3, List, SlidersHorizontal } from 'lucide-react';
import { t } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import {
  GROUPS,
  GROUP_NAMES,
  LAYOUTS,
  LAYOUT_NAMES,
  ORDERS,
  ORDER_NAMES,
  PROPERTIES,
  PROPERTY_NAMES,
} from './viewState.mjs';

// The Display button of the Tasks page and its menu: the layout, the grouping, the ordering, two options (sub-tasks
// nested under their parent, groups without tasks) and the properties a row or a card shows. The menu stays open
// while one changes several things; every change shows at once. onChange(patch) changes the state.
export default function DisplayMenu({ state, onChange }) {
  const button = useRef(null);
  const [open, setOpen] = useState(false);
  const items = [
    ...LAYOUTS.map((layout) => ({
      id: 'layout:' + layout,
      label: LAYOUT_NAMES[layout],
      icon: layout === 'list' ? List : Columns3,
      hint: 'V',
      checked: state.layout === layout,
      section: t('Layout'),
    })),
    ...GROUPS.map((group) => ({ id: 'group:' + group, label: GROUP_NAMES[group], checked: state.group === group, section: t('Grouping') })),
    ...ORDERS.map((order) => ({ id: 'order:' + order, label: ORDER_NAMES[order], checked: state.order === order, section: t('Ordering') })),
    { id: 'option:subtasks', label: t('Nest subtasks under their parent'), checked: state.display.subtasks, section: t('Options') },
    { id: 'option:empty', label: t('Show empty groups'), checked: state.display.empty, section: t('Options') },
    ...PROPERTIES.map((name) => ({
      id: 'show:' + name,
      label: PROPERTY_NAMES[name],
      checked: state.display.show.includes(name),
      section: t('Shown properties'),
    })),
  ];
  function select(item) {
    const [kind, value] = item.id.split(':');
    if (kind === 'layout') onChange({ layout: value });
    else if (kind === 'group') onChange({ group: value });
    else if (kind === 'order') onChange({ order: value });
    else if (kind === 'option') onChange({ display: { ...state.display, [value]: !state.display[value] } });
    else {
      const show = state.display.show.includes(value)
        ? state.display.show.filter((name) => name !== value)
        : PROPERTIES.filter((name) => name === value || state.display.show.includes(name));
      onChange({ display: { ...state.display, show } });
    }
  }
  return (
    <>
      <button ref={button} type="button" className="tv-tool" aria-haspopup="menu" aria-expanded={open}
        onClick={() => setOpen((value) => !value)}>
        <SlidersHorizontal size={14} aria-hidden="true" />
        <span>{t('Display')}</span>
      </button>
      {open && (
        <Menu anchor={button.current} items={items} multiple search title={t('Display')} width={260}
          onSelect={select} onClose={() => setOpen(false)} />
      )}
    </>
  );
}
