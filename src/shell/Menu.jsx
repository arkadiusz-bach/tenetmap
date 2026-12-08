import React, { useEffect, useId, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Check } from 'lucide-react';
import { t, tn } from '../i18n.mjs';
import { filterItems, initialIndex, menuHost, menuName, nextIndex, placeMenu } from './menu.mjs';

// One anchored popover for every picker of the app:
//
//   <Menu anchor items onSelect onClose search? multiple? title? width? limit? />
//
// anchor: the element the menu opens from (it sits under it, or above it near the bottom edge), or a point {x, y}
// in viewport px (a context menu). items: [{id, label, icon?, hint?, checked?, disabled?, section?, danger?}];
// icon is a React element or a component (an icon of lucide-react), hint a short text on the right, section the
// heading of the group the item starts or continues, checked shows the check mark. onSelect(item) runs on Enter,
// Space or a click; the menu then closes (onClose) unless multiple. onClose runs on a press outside the menu and
// outside the anchor, on Escape, on Tab and when the focus moves out of the menu to another element; the focus goes
// back to the anchor (or to what had it before a menu at a point) unless it went elsewhere. search adds a field at the top that filters the items as one types (case and diacritics do not matter).
// multiple: items are check boxes and the menu stays open on select. title names the menu (and heads it); without
// it the menu takes the name of its anchor (the aria-label, else the text). width in px, 240 by default, never more
// than the viewport less 16 px; the menu scrolls inside past 360 px of height. With no anchor yet (null or undefined,
// a ref before its element mounts) the menu renders nothing. limit (with search, for a long list such as tasks): the
// menu draws only the first limit matches of the query, and a quiet last line says how many more match.
//
// The menu renders in a portal: in the open dialog that holds the anchor (a modal dialog lies above the body, so a
// menu outside it would get no clicks), else in the body. Its keys stay its own: the app's shortcuts take a press
// inside it for typing (data-shell-menu, inMenu in src/shell/shortcuts.mjs) and no handler of the page hears it.
// The search field is a combobox over the list (role="menu"), whose active item it names (aria-activedescendant).
export default function Menu(props) {
  return props.anchor ? <AnchoredMenu {...props} /> : null;
}

function AnchoredMenu({ anchor, items, onSelect, onClose, search = false, multiple = false, title = '', width = 240, limit = 0 }) {
  const element = typeof anchor?.getBoundingClientRect === 'function' ? anchor : null;
  const [opener] = useState(() => element || document.activeElement);
  const [host] = useState(() => menuHost(opener, document.body));
  const [query, setQuery] = useState('');
  const matches = useMemo(() => (search ? filterItems(items, query) : items), [items, query, search]);
  const capped = (list) => (limit > 0 ? list.slice(0, limit) : list);
  const shown = useMemo(() => capped(matches), [matches, limit]);
  const more = matches.length - shown.length;
  const [active, setActive] = useState(() => initialIndex(shown));
  const [place, setPlace] = useState(null);
  const root = useRef(null);
  const list = useRef(null);
  const field = useRef(null);
  const id = useId();
  const latest = useRef(null);
  latest.current = { onClose, element };
  const current = shown[active] && !shown[active].disabled ? active : -1;
  const checks = multiple || items.some((item) => item.checked !== undefined);
  const name = menuName(title, element);
  const itemId = (index) => id + 'item' + index;

  // Placed before the first paint: measured while hidden, then put under (or above) the anchor; again when the
  // window changes or a list around the anchor scrolls.
  useLayoutEffect(() => {
    function update() {
      const menu = root.current;
      if (!menu) return;
      const box = element
        ? element.getBoundingClientRect()
        : { left: anchor.x, right: anchor.x, top: anchor.y, bottom: anchor.y };
      const height = menu.offsetHeight - list.current.clientHeight + list.current.scrollHeight;
      const viewport = { width: document.documentElement.clientWidth, height: window.innerHeight };
      const next = placeMenu(box, { width, height }, viewport);
      // The same place keeps the same object, so a scroll that does not move the anchor renders nothing.
      setPlace((old) => (old && Object.keys(next).every((key) => old[key] === next[key]) ? old : next));
    }
    update();
    window.addEventListener('resize', update);
    window.addEventListener('scroll', update, true);
    return () => {
      window.removeEventListener('resize', update);
      window.removeEventListener('scroll', update, true);
    };
  }, [anchor, width, shown.length, more > 0]);

  const placed = place !== null;
  useEffect(() => {
    if (placed) (search ? field.current : list.current)?.focus({ preventScroll: true });
  }, [placed]);

  // A press outside the menu closes it; a press on the anchor is left to the anchor, which toggles the menu.
  useEffect(() => {
    function outside(event) {
      const { element: at, onClose: close } = latest.current;
      if (root.current?.contains(event.target) || at?.contains(event.target)) return;
      close();
    }
    document.addEventListener('pointerdown', outside, true);
    return () => document.removeEventListener('pointerdown', outside, true);
  }, []);

  // React takes the menu off the page before the focus can follow; unless something else took it, the anchor gets
  // it back.
  useEffect(() => () => {
    const lost = !document.activeElement || document.activeElement === document.body;
    if (lost && opener?.isConnected) opener.focus({ preventScroll: true });
  }, []);

  useEffect(() => {
    if (current >= 0) document.getElementById(itemId(current))?.scrollIntoView({ block: 'nearest' });
  }, [current]);

  function choose(index) {
    const item = shown[index];
    if (!item || item.disabled) return;
    onSelect(item);
    if (!multiple) onClose();
  }

  function onKeyDown(event) {
    // Keys pressed in the menu are the menu's: no handler of the page around it hears them.
    event.stopPropagation();
    const { key } = event;
    if (event.nativeEvent.isComposing) return;
    if (key === 'Escape' || key === 'Tab') {
      event.preventDefault();
      onClose();
    } else if (key === 'ArrowDown' || key === 'ArrowUp' || key === 'Home' || key === 'End') {
      event.preventDefault();
      setActive(nextIndex(shown, current, key));
    } else if (key === 'Enter' || (key === ' ' && !search)) {
      event.preventDefault();
      choose(current);
    }
  }

  const role = (item) => (multiple ? 'menuitemcheckbox' : item.checked !== undefined ? 'menuitemradio' : 'menuitem');
  const groups = [];
  shown.forEach((item, index) => {
    const last = groups.at(-1);
    if (last && last.section === (item.section || '')) last.items.push([item, index]);
    else groups.push({ section: item.section || '', items: [[item, index]] });
  });

  const style = {
    left: place?.left ?? 0,
    top: place?.top ?? 0,
    width: place?.width ?? width,
    maxHeight: place?.maxHeight,
    visibility: placed ? undefined : 'hidden',
  };
  return createPortal(
    <div ref={root} className={'sh-menu' + (checks ? ' checks' : '')} data-shell-menu="" data-placement={place?.placement}
      style={style} onKeyDown={onKeyDown}
      // The focus gone to something else (the command menu opened over it, say) closes the menu too; the anchor is
      // left to toggle the menu itself, as with a press.
      onBlur={(event) => {
        const to = event.relatedTarget;
        if (to && !root.current?.contains(to) && !element?.contains(to)) onClose();
      }}>
      {title && <div className="sh-menu-title" aria-hidden="true">{title}</div>}
      {search && (
        <input ref={field} className="sh-menu-search" value={query} placeholder={t('Filter…')}
          role="combobox" aria-expanded="true" aria-controls={id + 'list'} aria-autocomplete="list"
          aria-label={name ? t('Filter: {title}', { title: name }) : t('Filter…')}
          aria-activedescendant={current >= 0 ? itemId(current) : undefined} autoComplete="off" spellCheck={false}
          aria-describedby={more > 0 ? id + 'more' : undefined}
          onChange={(event) => {
            setQuery(event.target.value);
            setActive(initialIndex(capped(filterItems(items, event.target.value))));
          }} />
      )}
      <div ref={list} id={id + 'list'} className="sh-menu-list" role="menu" tabIndex={-1} aria-label={name || undefined}
        aria-activedescendant={!search && current >= 0 ? itemId(current) : undefined}>
        {groups.map(({ section, items: group }, at) => (
          <div key={at} role="group" aria-label={section || undefined}>
            {section && <div className="sh-menu-section" aria-hidden="true">{section}</div>}
            {group.map(([item, index]) => {
              const Icon = item.icon && !React.isValidElement(item.icon) ? item.icon : null;
              return (
                <div key={item.id} id={itemId(index)} role={role(item)}
                  className={'sh-menu-item' + (index === current ? ' active' : '') + (item.danger ? ' danger' : '')}
                  aria-checked={role(item) === 'menuitem' ? undefined : Boolean(item.checked)}
                  aria-disabled={item.disabled || undefined}
                  onMouseMove={() => !item.disabled && index !== current && setActive(index)}
                  onMouseDown={(event) => event.preventDefault()}
                  onClick={() => choose(index)}>
                  {checks && (
                    <span className="sh-menu-check" aria-hidden="true">{item.checked && <Check size={14} />}</span>
                  )}
                  {Icon ? <Icon size={14} aria-hidden="true" /> : item.icon || null}
                  <span className="sh-menu-label">{item.label}</span>
                  {item.hint && <span className="sh-menu-hint">{item.hint}</span>}
                </div>
              );
            })}
          </div>
        ))}
        {!shown.length && <div className="sh-menu-empty">{t('No results')}</div>}
      </div>
      {more > 0 && (
        <div id={id + 'more'} className="sh-menu-empty sh-menu-more">
          {tn('{count} more — type to narrow', '{count} more — type to narrow', more)}
        </div>
      )}
    </div>,
    host,
  );
}
