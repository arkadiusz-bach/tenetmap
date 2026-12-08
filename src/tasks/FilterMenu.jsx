import React, { useMemo, useRef, useState } from 'react';
import { CalendarDays, CircleDashed, IterationCcw, ListFilter, MapPin, Milestone, Network, PenLine, SignalHigh, Tag, UserRound, UsersRound, Zap } from 'lucide-react';
import { t } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import { Chip } from '../shell/Page.jsx';
import PriorityIcon from '../shell/icons/PriorityIcon.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { Avatar } from '../TaskFields.jsx';
import { LabelDot } from './TaskMenus.jsx';
import { FILTER_KEYS, FILTER_NAMES, QUICK, QUICK_NAMES, filterOptions, toggleFilter, valueName } from './viewState.mjs';

// The filters of the Tasks page: the Filter button, whose menu lists the properties and the quick filters; the menu
// of one property's values, ticked and searchable, several at once (a task matches any of them); and the row of
// chips of the filters in force, each opening its values again or removing itself. Filters of different properties
// all apply.

const PROPERTIES = FILTER_KEYS.filter((key) => key !== 'quick');
const ICONS = {
  status: CircleDashed,
  assignee: UserRound,
  assigneeType: UsersRound,
  prerequisites: Network,
  priority: SignalHigh,
  label: Tag,
  cycle: IterationCcw,
  milestone: Milestone,
  creator: PenLine,
  element: MapPin,
  due: CalendarDays,
};
// The id of the "none" value in a menu: a menu item needs an id, and '' is the filter's word for none.
const NONE = '\u0000none';

function valueIcon(key, id, members) {
  if (key === 'status') return <StatusIcon status={id} />;
  if (key === 'priority') return <PriorityIcon priority={id} />;
  if (key === 'assignee' || key === 'creator') return <Avatar name={id} members={members} size={16} />;
  if (key === 'label' && id) return <LabelDot name={id} />;
  return null;
}

// The values of one property, ticked when the filter holds them; a value the filter holds that the project no
// longer has (a deleted cycle, a name from the address) stays in the list so it can be unticked.
function FilterValues({ anchor, filterKey, filters, onChange, onClose, tasks, ctx }) {
  const options = useMemo(() => filterOptions(filterKey, tasks, ctx), [filterKey, tasks, ctx]);
  const chosen = filters[filterKey] || [];
  const extra = chosen.filter((value) => !options.some((option) => option.id === value))
    .map((value) => ({ id: value, label: valueName(filterKey, value, { ...ctx, tasks }) }));
  const items = [...options, ...extra].map(({ id, label }) => ({
    id: id === '' ? NONE : id,
    label,
    icon: valueIcon(filterKey, id, ctx.members),
    checked: chosen.includes(id),
  }));
  return (
    <Menu anchor={anchor} items={items} multiple search title={FILTER_NAMES[filterKey]} width={260} onClose={onClose}
      onSelect={(item) => onChange(toggleFilter(filters, filterKey, item.id === NONE ? '' : item.id))} />
  );
}

// The Filter button. Its menu adds a filter of a property (the menu of its values follows at the same place) or
// turns a quick filter on or off.
export function FilterButton({ filters, onChange, tasks, ctx }) {
  const button = useRef(null);
  // null, 'properties', or the property whose values are open.
  const [menu, setMenu] = useState(null);
  const active = Object.keys(filters).length > 0;
  const items = [
    ...PROPERTIES.map((key) => ({
      id: key,
      label: FILTER_NAMES[key],
      icon: ICONS[key],
      hint: filters[key]?.length ? String(filters[key].length) : undefined,
      section: t('Filter by'),
    })),
    ...QUICK.map((quick) => ({
      id: 'quick:' + quick,
      label: QUICK_NAMES[quick],
      icon: Zap,
      checked: Boolean(filters.quick?.includes(quick)),
      section: FILTER_NAMES.quick,
    })),
  ];
  return (
    <>
      <button ref={button} type="button" className={'tv-tool' + (active ? ' on' : '')} data-tv-filter=""
        aria-haspopup="menu" aria-expanded={menu !== null} onClick={() => setMenu((open) => (open ? null : 'properties'))}>
        <ListFilter size={14} aria-hidden="true" />
        <span>{t('Filter')}</span>
      </button>
      {menu === 'properties' && (
        <Menu anchor={button.current} items={items} search title={t('Add filter')} width={250}
          onClose={() => setMenu((open) => (open === 'properties' ? null : open))}
          onSelect={(item) => {
            if (item.id.startsWith('quick:')) onChange(toggleFilter(filters, 'quick', item.id.slice(6)));
            else setMenu(item.id);
          }} />
      )}
      {menu && menu !== 'properties' && (
        <FilterValues anchor={button.current} filterKey={menu} filters={filters} onChange={onChange}
          onClose={() => setMenu(null)} tasks={tasks} ctx={ctx} />
      )}
    </>
  );
}

// Back to the Filter button when the chip that had the focus goes away.
function focusFilterButton() {
  requestAnimationFrame(() => document.querySelector('[data-tv-filter]')?.focus());
}

// The filters in force as chips: "Assignee: Codex, Alex". The text opens the menu of the values again; the cross
// removes the filter; Clear removes them all. summary is a short text at the end (how many tasks show).
export function FilterChips({ filters, onChange, tasks, ctx, summary }) {
  // The chip whose values are open: {key, anchor}. It stays while its menu is open, even without values.
  const [open, setOpen] = useState(null);
  const keys = FILTER_KEYS.filter((key) => filters[key]?.length || open?.key === key);
  if (!keys.length) return null;
  const remove = (key) => {
    const next = { ...filters };
    delete next[key];
    onChange(next);
    focusFilterButton();
  };
  return (
    <div className="tv-chips" role="group" aria-label={t('Filters')}>
      {keys.map((key) => {
        const names = (filters[key] || []).map((value) => valueName(key, value, { ...ctx, tasks })).join(', ');
        const title = names ? FILTER_NAMES[key] + ': ' + names : FILTER_NAMES[key];
        return (
          <Chip key={key} tone="accent" title={title} onRemove={() => remove(key)}>
            <button type="button" className="tv-chip-open" aria-haspopup="menu" aria-expanded={open?.key === key}
              aria-label={t('Change the filter {name}', { name: title })}
              onClick={(event) => setOpen(open?.key === key ? null : { key, anchor: event.currentTarget })}>
              <span className="tv-chip-key">{FILTER_NAMES[key]}</span>
              {names && <span>{names}</span>}
            </button>
          </Chip>
        );
      })}
      <button type="button" className="textbtn tv-clear" onClick={() => { onChange({}); focusFilterButton(); }}>
        {t('Clear')}
      </button>
      {summary && <span className="tv-summary">{summary}</span>}
      {open && (
        <FilterValues anchor={open.anchor} filterKey={open.key} filters={filters} onChange={onChange} tasks={tasks} ctx={ctx}
          onClose={() => {
            // A chip left without values goes away with its menu.
            if (!filters[open.key]?.length) focusFilterButton();
            setOpen(null);
          }} />
      )}
    </div>
  );
}
