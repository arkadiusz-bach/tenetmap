// The pure parts of the anchored menu (src/shell/Menu.jsx): the filter, the keys that move through the items and
// where the menu goes on the screen. Tested in tests/menu.test.mjs.
import { fold } from './commands.mjs';

// The gap between the menu and the screen's edge, and between the menu and its anchor, in px.
export const MENU_MARGIN = 8;
export const MENU_GAP = 4;
// The tallest a menu grows before it scrolls inside.
export const MENU_MAX_HEIGHT = 360;

// The items whose label or hint holds every word of the query; case and diacritics do not matter (fold of the
// command menu). An empty query keeps them all. The order stays.
export function filterItems(items, query) {
  const words = fold(String(query || '')).split(/\s+/).filter(Boolean);
  if (!words.length) return items;
  return items.filter((item) => {
    const text = fold(String(item.label ?? '') + ' ' + String(item.hint ?? ''));
    return words.every((word) => text.includes(word));
  });
}

const enabled = (item) => item && !item.disabled;

// The item a key moves to from the item at index (-1: none yet): ArrowDown and ArrowUp step over disabled items and
// wrap, Home and End go to the first and the last enabled item, other keys stay. -1 when no item is enabled.
export function nextIndex(items, index, key) {
  const indexes = items.map((item, at) => (enabled(item) ? at : -1)).filter((at) => at >= 0);
  if (!indexes.length) return -1;
  if (key === 'Home') return indexes[0];
  if (key === 'End') return indexes.at(-1);
  if (key === 'ArrowDown') return indexes.find((at) => at > index) ?? indexes[0];
  if (key === 'ArrowUp') return (index < 0 ? undefined : indexes.findLast((at) => at < index)) ?? indexes.at(-1);
  return index;
}

// The item a menu starts on: the checked one, else the first enabled one; -1 when none is enabled.
export function initialIndex(items) {
  const checked = items.findIndex((item) => item.checked && enabled(item));
  return checked >= 0 ? checked : items.findIndex(enabled);
}

// Where the menu goes: under the anchor's box ({left, top, right, bottom}; a point has right = left and
// bottom = top), or above it when it does not fit under it and there is more room above; shifted sideways to stay
// inside the viewport ({width, height}). menuSize is the menu's own {width, height}. The answer is
// {left, top, placement: 'bottom' | 'top', width, maxHeight}: width is never more than the viewport less 16 px,
// and maxHeight is the room the menu has on its side (at most MENU_MAX_HEIGHT), past which it scrolls inside.
export function placeMenu(anchorRect, menuSize, viewport) {
  const width = Math.min(menuSize.width, viewport.width - 2 * MENU_MARGIN);
  const below = viewport.height - anchorRect.bottom - MENU_GAP - MENU_MARGIN;
  const above = anchorRect.top - MENU_GAP - MENU_MARGIN;
  const wanted = Math.min(menuSize.height, MENU_MAX_HEIGHT);
  const placement = wanted <= below || below >= above ? 'bottom' : 'top';
  const room = Math.max(0, placement === 'bottom' ? below : above);
  const maxHeight = Math.min(MENU_MAX_HEIGHT, room);
  const height = Math.min(wanted, maxHeight);
  const top = placement === 'bottom' ? anchorRect.bottom + MENU_GAP : anchorRect.top - MENU_GAP - height;
  const right = viewport.width - MENU_MARGIN;
  const left = Math.max(MENU_MARGIN, Math.min(anchorRect.left, right - width));
  return { left, top: Math.max(MENU_MARGIN, top), placement, width, maxHeight };
}

// The name a screen reader gives the menu: its title, else what names the element it opens from (its aria-label,
// else its text); '' for a menu at a point without a title.
export function menuName(title, anchor) {
  if (title) return String(title);
  const label = anchor?.getAttribute?.('aria-label')?.trim();
  if (label) return label;
  return String(anchor?.textContent ?? '').replace(/\s+/g, ' ').trim();
}

// Where the menu is rendered: in the open dialog that holds the element it opens from, else in the body. A modal
// dialog lies in the top layer, above everything in the body, so a menu outside it would sit under it and get no
// clicks.
export function menuHost(opener, body) {
  return opener?.closest?.('dialog[open]') || body;
}
