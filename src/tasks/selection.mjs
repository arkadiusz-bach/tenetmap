// The selected tasks of the Tasks page and the question the bar of selected tasks asks before an action that cannot
// be taken back at once: accepting results unread, deleting several tasks. A question belongs to the selection it
// was asked for. Any change of the selection drops it (ticking or unticking a task, Escape, a filter or a deletion
// that takes tasks away), so a question never comes back later to act on tasks that are no longer selected.
//
// The state is {ids, question}: ids is a Set of task IDs; question is null or the page's own record of what it asks
// ({kind, ids, from, ...}). selectionReducer is the page's reducer (useReducer); its actions:
//
//   {type: 'toggle', id, on?}   ticks a task (on: true), unticks it (on: false), or turns it over (no on)
//   {type: 'set', ids}          ticks exactly these
//   {type: 'clear'}             unticks every task
//   {type: 'keep', shown}       keeps the ticked tasks the page still shows (shown: a Set of IDs)
//   {type: 'extend', id, next}  Shift+↑ or Shift+↓ from task id to task next (null at the end of the list)
//   {type: 'ask', question}     the bar asks the question; there is nothing to ask about without a selection
//   {type: 'close'}             the question was answered or cancelled; the selection stays
//
// An action that changes nothing returns the state it was given, so React draws nothing.

export function emptySelection() {
  return { ids: new Set(), question: null };
}

const sameIds = (a, b) => a.size === b.size && [...a].every((id) => b.has(id));

// Another selection starts without a question; the same one keeps the state as it was.
function choose(state, ids) {
  return sameIds(state.ids, ids) ? state : { ids, question: null };
}

// Shift and an arrow from task id towards task next: the selection grows by both, and shrinks by id when it comes
// back over ticked tasks; at the end of the list (no next) the task alone is ticked.
function extended(ids, id, next) {
  const chosen = new Set(ids);
  if (!next) chosen.add(id);
  else if (chosen.has(id) && chosen.has(next)) chosen.delete(id);
  else {
    chosen.add(id);
    chosen.add(next);
  }
  return chosen;
}

export function selectionReducer(state, action) {
  switch (action.type) {
    case 'toggle': {
      const ids = new Set(state.ids);
      const on = typeof action.on === 'boolean' ? action.on : !ids.has(action.id);
      if (on) ids.add(action.id);
      else ids.delete(action.id);
      return choose(state, ids);
    }
    case 'set':
      return choose(state, new Set(action.ids));
    case 'clear':
      return state.ids.size || state.question ? emptySelection() : state;
    case 'keep':
      return choose(state, new Set([...state.ids].filter((id) => action.shown.has(id))));
    case 'extend':
      return choose(state, extended(state.ids, action.id, action.next));
    case 'ask':
      return state.ids.size ? { ...state, question: action.question } : state;
    case 'close':
      return state.question ? { ...state, question: null } : state;
    default:
      return state;
  }
}
