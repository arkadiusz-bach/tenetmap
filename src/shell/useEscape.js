import { useEffect, useRef } from 'react';
import { closesOverlay, openDialogName } from './shortcuts.mjs';

// While active is true, Escape runs onEscape wherever the focus is, so an overlay closes even when the focus has
// left its field. own is the overlay's data-shell-dialog when it is a modal itself; a modal on top of the overlay
// keeps Escape for its own. The listener sits on the window in the bubbling phase, so a field inside the overlay
// that handles Escape itself (and marks it with preventDefault) comes first.
export function useEscape(active, onEscape, own) {
  const latest = useRef(onEscape);
  latest.current = onEscape;
  useEffect(() => {
    if (!active) return undefined;
    function onKeyDown(event) {
      if (!closesOverlay(event, { dialog: openDialogName(document), own })) return;
      event.preventDefault();
      latest.current();
    }
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [active, own]);
}
