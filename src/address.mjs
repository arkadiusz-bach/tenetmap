// What a step back or forward in the browser does, from the query the app showed and the query it lands on.
// stay: only the hash moved (the System view follows the hash itself); page: another page of the same project;
// reload: anything else, which rehydrates the deep link as in a fresh tab. Tested in tests/address.test.mjs.
export function popstateAction(shown, landed, pages) {
  if (shown === landed) return { action: 'stay' };
  const before = new URLSearchParams(shown),
    after = new URLSearchParams(landed);
  const plain = (q) => [...q.keys()].every((key) => key === 'project' || key === 'page');
  if (plain(before) && plain(after) && before.get('project') === after.get('project') && pages.includes(after.get('page')))
    return { action: 'page', page: after.get('page') };
  return { action: 'reload' };
}
