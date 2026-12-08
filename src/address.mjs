// What a step back or forward in the browser does, from the query the app showed and the query it lands on.
// stay: only the hash moved (the System view follows the hash itself); page: another page of the same project;
// reload: anything else, which rehydrates the deep link as in a fresh tab. Tested in tests/address.test.mjs.
export function popstateAction(shown, landed, pages) {
  if (shown === landed) return { action: 'stay' };
  const before = new URLSearchParams(shown),
    after = new URLSearchParams(landed);
  // The execution style changes the presentation, not the current System page or its navigation history.
  if (before.get('page') === 'system' && after.get('page') === 'system') {
    before.delete('flowStyle');
    after.delete('flowStyle');
    if (before.toString() === after.toString()) return { action: 'stay' };
  }
  const plain = (q) => [...q.keys()].every((key) => key === 'project' || key === 'page');
  if (plain(before) && plain(after) && before.get('project') === after.get('project') && pages.includes(after.get('page')))
    return { action: 'page', page: after.get('page') };
  return { action: 'reload' };
}

// The query of a read of the state. id is the open project, or null while the address names none: the server then
// answers with the list of projects and no project. received is the last answer; its generation goes back when it
// answered the same question, so an unchanged state comes back short.
export function stateQuery(id, received) {
  const params = new URLSearchParams(id ? { project: id } : {});
  if (received && received.requested_id === (id ?? '')) params.set('since', received.generation);
  return params.toString();
}

// The project to open after a read of the state that holds no project for id (none was asked, or it is gone): the
// first of the list, null when the list is empty. undefined: nothing changes. The project stays when a draft of a new
// project is open under id (the project exists once the draft is approved), and when the address is a link to a draft
// the state knows: the draft's own project opens next.
export function projectToOpen(data, id, linkedDraft) {
  if (id && data.project) return undefined;
  const drafts = data.proposals || [];
  if (id && drafts.some((p) => p.project_id === id && ['pending', 'changes_requested'].includes(p.status))) return undefined;
  if (!id && linkedDraft && drafts.some((p) => p.id === linkedDraft)) return undefined;
  const next = data.projects?.[0]?.id ?? null;
  return next === id ? undefined : next;
}
