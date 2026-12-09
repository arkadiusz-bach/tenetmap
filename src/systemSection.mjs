// The section System of a project (src/SystemSection.jsx): the System map (src/ScenarioMapPage.jsx) in place of the
// old Architecture, for a project whose model draws it (hasScenarioMap), with the pages of the old System view that
// are not Architecture: the assumptions, the verification, the drafts and their history. A project without the
// new model keeps the old System view whole until it is described anew.
//
// Everything here is pure, so tests/systemSection.test.mjs checks it without a browser.

// The routes of the old System view (src/system.mjs, routeOf) that stay pages of their own in the section: the
// pages of Knowledge and changes in the menu (src/SystemPage.jsx, SystemNav). The product functions are scenarios of
// the map now (TEN-77, internal/store/featurescenarios.go).
export const KEPT_ROUTES = ['assumptions', 'verification', 'proposals', 'history'];

// Where an address of the old System view goes on the map: null when it stays a page of the old view, otherwise the
// state of the map it opens ({} the map as it is; scenario, the scenario; el, an element shown in the panel, with the
// level that shows it). The old addresses of threads, functions and steps go to the service they ran in.
export function mapTarget(route, units = {}) {
  if (KEPT_ROUTES.includes(route)) return null;
  const services = (units.services || []).map((s) => s?.id).filter(Boolean);
  const service = (id) => (services.includes(id) ? { el: id, level: 'containers' } : {});
  // the longest service id the rest of an address starts with: t-<service>-<thread>, p-<service>-<process>
  const prefix = (rest) => services.filter((id) => rest.startsWith(id + '-')).sort((a, b) => b.length - a.length)[0];
  const kind = route.slice(0, 2);
  const id = route.slice(2);
  if (kind === 'w-') {
    const sc = (units.scenarios || []).find((s) => s?.id === id);
    return sc && (sc.steps || []).length ? { scenario: id } : {};
  }
  if (kind === 'u-') return service(id.split('/')[0]);
  if (kind === 't-' || kind === 'p-') return service(prefix(id) || '');
  if (kind === 'f-') return service((units.functions || []).find((f) => f?.id === id)?.svc || '');
  if (kind === 'k-') {
    const owner = (units.functions || []).find((f) => (f?.steps || []).some((s) => s?.id === route))
      || (units.functions || []).find((f) => route.startsWith('k-' + f?.id + '-'));
    return service(owner?.svc || '');
  }
  return {};
}

// The address of the map for a target: the project and the page with the target's state, no hash.
export function mapAddress(search, target) {
  const q = new URLSearchParams(search);
  const kept = new URLSearchParams();
  for (const key of ['project', 'page', 'task']) if (q.get(key)) kept.set(key, q.get(key));
  kept.set('page', 'system');
  for (const [key, value] of Object.entries(target)) if (value) kept.set(key, value);
  return '?' + kept.toString();
}
