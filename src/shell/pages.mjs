import { t } from '../i18n.mjs';
import { anchorAddress, isUnitAnchor, routeOf } from '../system.mjs';

// The registry of the app's pages. A page's key is its ?page= value in the address; src/app.jsx renders each page,
// and the menu at the side, the command menu, the shortcuts and the top bar read their names, groups and keys from
// here. Tested in tests/pages.test.mjs.
//
// group: where the menu at the side lists the page: top (above the groups), workspace, project (the group under
// the project's name), system (the System's own menu, SystemNav of src/SystemPage.jsx, right after the project's
// group), knowledge, footer. scope: workspace for a page about the whole workspace (the top bar then names no
// project), project for a page of the current project. shortcut: G and a letter.
export const PAGES = [
  { key: 'inbox', group: 'top', scope: 'workspace', title: t('Inbox'), shortcut: 'g i' },
  { key: 'my', group: 'top', scope: 'workspace', title: t('My tasks'), shortcut: 'g y' },
  { key: 'projects', group: 'workspace', scope: 'workspace', title: t('Projects'), shortcut: 'g p' },
  { key: 'overview', group: 'project', scope: 'project', title: t('Overview'), shortcut: 'g o' },
  { key: 'board', group: 'project', scope: 'project', title: t('Tasks'), shortcut: 'g b' },
  { key: 'triage', group: 'project', scope: 'project', title: t('Triage'), shortcut: 'g t' },
  { key: 'cycles', group: 'project', scope: 'project', title: t('Iterations'), shortcut: 'g c' },
  { key: 'system', group: 'system', scope: 'project', title: t('System'), shortcut: 'g m' },
  { key: 'kb', group: 'knowledge', scope: 'project', title: t('Wiki'), shortcut: 'g w' },
  { key: 'atlas-wiki', group: 'knowledge', scope: 'project', title: t('Repository docs'), shortcut: 'g d' },
  { key: 'atlas-memory', group: 'knowledge', scope: 'project', title: t('Memory'), shortcut: 'g e' },
  { key: 'atlas-artifacts', group: 'knowledge', scope: 'project', title: t('Artifacts'), shortcut: 'g a' },
  { key: 'atlas-tree', group: 'knowledge', scope: 'project', title: t('Code') },
  { key: 'atlas-graphs', group: 'knowledge', scope: 'project', title: t('Code graphs') },
  { key: 'atlas-commits', group: 'knowledge', scope: 'project', title: t('Change log') },
  { key: 'settings', group: 'footer', scope: 'workspace', title: t('Settings') },
];

const BY_KEY = new Map(PAGES.map((page) => [page.key, page]));

// The places of the System (src/SystemPage.jsx) that were pages of the old project map, by the route of the System
// (the hash of its address): the shell opens them on the System page, two with G and a letter.
export const SYSTEM_PLACES = [
  { route: 'assumptions', title: t('Assumptions') },
  { route: 'proposals', title: t('Proposals'), shortcut: 'g r' },
  { route: 'history', title: t('History'), shortcut: 'g h' },
];

// The pages of the old project map and their places in the System: the map itself is the System's home, its
// assumptions, drafts and history are pages of the System.
const LEGACY_PAGES = { map: '', assumptions: 'assumptions', proposals: 'proposals', history: 'history' };

// Former standalone footer/admin pages now live as sections inside the unified Settings page.
const LEGACY_SETTINGS_SECTIONS = { people: 'members', agents: 'agents', access: 'users', tenants: 'tenants' };
// Former standalone task views (Team work and Dependencies) now live as tabs inside the Tasks page.
const LEGACY_TASK_TABS = { work: 'team', deps: 'deps' };
// Pages that became another page and keep their parameters there: the scenario map is the System now
// (src/SystemSection.jsx), so ?page=scenario-map&scenario=… opens the same scenario on the System.
const RENAMED_PAGES = { 'scenario-map': 'system' };

// The keys of the address that belong to the app on every page, never to a page: the project, the page, the open
// task window (?task=) and a link to a draft (?proposal=, which opens in the System's Proposals). A page names its own
// parameters otherwise: the memory page's filters are for_task and for_element, not task.
export const APP_KEYS = ['project', 'page', 'task', 'proposal'];

// The page of a key, or null.
export function pageOf(key) {
  return BY_KEY.get(key) ?? null;
}

// The title of a page, '' for an unknown key.
export function pageTitle(key) {
  return BY_KEY.get(key)?.title ?? '';
}

// The pages of a group of the menu, in order.
export function pagesOfGroup(group) {
  return PAGES.filter((page) => page.group === group);
}

// The query of an address, with the "amp;" that a link copied out of HTML carries before its keys taken off.
export function addressQuery(search) {
  return new URLSearchParams([...new URLSearchParams(search)].map(([key, value]) => [key.replace(/^(amp;)+/, ''), value]));
}

// The page an address opens: its ?page= when the registry knows it; else the Tasks page for a link to a task, and the
// System, the home page of a project, for anything else (no page, a page of the old map, an unknown key).
export function entryPage(search) {
  const query = addressQuery(search);
  const key = query.get('page');
  if (BY_KEY.has(key)) return key;
  if (Object.hasOwn(LEGACY_SETTINGS_SECTIONS, key)) return 'settings';
  if (Object.hasOwn(LEGACY_TASK_TABS, key)) return 'board';
  if (Object.hasOwn(RENAMED_PAGES, key)) return RENAMED_PAGES[key];
  return query.get('task') ? 'board' : 'system';
}

// The address the app writes over the one it opened with ('/?…#…'), or null when that one is current. An address of
// the old project map (no page, one of its pages, its keys element, inside, view and detail) keeps the project and
// the task and goes to the place of the System its page was; a link to a draft (?proposal=) goes to the System's
// Proposals, where the app opens the draft; a link copied out of HTML with &amp; loses the "amp;". A page of the
// registry keeps all of its parameters (the Tasks page's ?view= is a saved view). A hash the address has stays.
export function currentAddress(search, hash = '') {
  const query = addressQuery(search);
  const asked = query.get('page');
  const kept = new URLSearchParams();
  if (BY_KEY.has(asked)) {
    for (const [key, value] of query) if (key !== 'proposal') kept.append(key, value);
  } else if (Object.hasOwn(LEGACY_SETTINGS_SECTIONS, asked)) {
    if (query.get('project')) kept.set('project', query.get('project'));
    kept.set('page', 'settings');
    kept.set('section', LEGACY_SETTINGS_SECTIONS[asked]);
  } else if (Object.hasOwn(LEGACY_TASK_TABS, asked)) {
    if (query.get('project')) kept.set('project', query.get('project'));
    kept.set('page', 'board');
    kept.set('tab', LEGACY_TASK_TABS[asked]);
    if (query.get('task')) kept.set('task', query.get('task'));
  } else if (Object.hasOwn(RENAMED_PAGES, asked)) {
    for (const [key, value] of query) if (key !== 'proposal') kept.append(key, key === 'page' ? RENAMED_PAGES[asked] : value);
  } else {
    const page = entryPage(search);
    if (query.get('project')) kept.set('project', query.get('project'));
    if (page !== 'system') kept.set('page', page);
    if (query.get('task')) kept.set('task', query.get('task'));
  }
  const place = query.has('proposal') ? 'proposals' : Object.hasOwn(LEGACY_PAGES, asked) ? LEGACY_PAGES[asked] : '';
  const text = kept.toString();
  const address = (text ? '?' + text : '') + (place && !hash ? '#' + place : hash);
  return address === search + hash ? null : '/' + address;
}

// The address of a page: '/?project=…&page=…&…'. params may carry project (it goes first), task (the task window to
// open over the page) and any parameter of the page, in their order; empty values are left out. Values are written
// as text. The app opens a page through pageTarget below, which keeps what a page asks for off the app's keys.
export function pageUrl(key, params = {}) {
  const query = new URLSearchParams();
  const filled = (value) => value !== undefined && value !== null && value !== '';
  if (filled(params.project)) query.set('project', params.project);
  query.set('page', key);
  for (const [name, value] of Object.entries(params)) {
    if (name !== 'project' && name !== 'page' && filled(value)) query.set(name, value);
  }
  return '/?' + query;
}

// Where the app goes when a page is opened (openPage, openProject): {address, params}. address is the page key of
// project with the page's parameters; params are what the page then gets, exactly what readPageParams gives for that
// address after a reload, so a click and a reload agree: every value a text, empty ones left out. The names of
// APP_KEYS are dropped from what a page asks for: a page cannot move the address to another project (project is
// the given one), change the page, or open a task window (that is openTask). The System keeps its places in the hash
// of its address, which the app writes itself (openSystem).
export function pageTarget(key, project, params = {}) {
  const own = Object.entries(params ?? {}).filter(([name]) => !APP_KEYS.includes(name));
  const address = pageUrl(key, { project, ...Object.fromEntries(own) });
  return { address, params: readPageParams(address.slice(1)) };
}

// The address that opens a task's window: the Tasks page of its project with ?task=, which the app opens once the
// project's tasks arrive (Copy link to the task in the command menu).
export function taskLink(project, taskId) {
  return pageUrl('board', { project, task: taskId });
}

// Where openTask goes for a task of another project: the page that is open, in that project. A page of the
// workspace (My tasks) keeps its parameters; a page of a project drops them, as they were the other project's (a
// cycle, a saved view). The app opens the address as a new entry of the browser's history, so Back returns to the
// page of the project left.
export function taskProjectTarget(key, project, params = {}) {
  return pageTarget(key, project, pageOf(key)?.scope === 'workspace' ? params : {});
}

// The address of a place of the System: the System page of project with the route of the place in its hash.
export function systemAddress(project, route) {
  return pageTarget('system', project).address + (route ? '#' + route : '');
}

// How the app opens a place of the System by its route (openSystem and openElement of src/app.jsx). From another
// page: {push}, the System's address with the place in its hash (systemAddress), written at once as one new entry of
// the browser's history, so the first Back returns to the page left. On the System: {hash}, the route alone, a new
// entry as the System's own menu makes. null at the place the System shows already.
export function systemStep(page, hash, project, route) {
  if (page !== 'system') return { push: systemAddress(project, route) };
  return String(hash ?? '').replace(/^#/, '') === route ? null : { hash: route };
}

// The root group of the System on the map and the relations of its edges (store.SystemRoot, store.SystemRelations).
const SYSTEM_ROOT = 'system';
const SYSTEM_RELATIONS = ['exchange', 'sync'];

// Where the System shows the element of the map that a pin, a question or a note names (openElement of src/app.jsx),
// as the route of its hash. An element of the System, named by its address or as unit:<address>, has a page of its
// own (the root group's is the overview, a process's that of its service); an assumption of the project is selected
// on the Assumptions page; any other element of the map, a product function of the old map, at its scenario of the System map. null when the map holds no
// such element: nothing opens. Only an anchor unit:<address> of a project whose model is not on the map yet opens
// its address, which the System reads from the model. An element of the System is a node below the root group or an
// edge of a System relation, as inSystem of internal/store/anchors.go tells it.
export function elementRoute(project, anchor) {
  const id = anchorAddress(anchor);
  if (!id || typeof id !== 'string') return null;
  const nodes = new Map((project?.nodes ?? []).map((node) => [node.id, node]));
  const node = nodes.get(id);
  const edge = node ? null : (project?.edges ?? []).find((item) => item.id === id);
  if (!node && !edge) return isUnitAnchor(anchor) && !nodes.has(SYSTEM_ROOT) ? id : null;
  if (id === SYSTEM_ROOT) return 'overview';
  if (edge && SYSTEM_RELATIONS.includes(edge.relation)) return id;
  if (node && belowSystemRoot(nodes, node)) return systemPlace(nodes, node);
  if (isUnitAnchor(anchor)) return id;
  if (node?.type === 'assumption') return 'assumptions?sel=' + encodeURIComponent('as:' + id);
  // an edge of the old map, at the scenario of its end that is no assumption
  const from = node ?? [edge?.source, edge?.target].map((end) => nodes.get(end)).find((n) => n && n.type !== 'assumption');
  return from ? featureScenario(nodes, from) : null;
}

// A product function of the old map lives on as a step of the scenario fp-<its top group> of the System map (TEN-77,
// FeatureScenarios of internal/store/featurescenarios.go names it the same way).
function featureScenario(nodes, node) {
  let top = node;
  for (let p = nodes.get(top.parent); p; p = nodes.get(p.parent)) top = p;
  return 'w-fp-' + String(top.id).replace(/[^A-Za-z0-9_.-]+/g, '-').replace(/^-+|-+$/g, '');
}

// The page of a node of the System: its address, or the address of the nearest node above it with one, as the
// System's hash reads them (routeOf).
function systemPlace(nodes, node) {
  for (let item = node, depth = 0; item && depth < 64; item = nodes.get(item.parent), depth++) {
    if (routeOf('#' + item.id) === item.id) return item.id;
  }
  return 'overview';
}

function belowSystemRoot(nodes, node) {
  let parent = nodes.get(node.parent);
  for (let depth = 0; parent && depth < 64; depth++) {
    if (parent.id === SYSTEM_ROOT) return true;
    parent = nodes.get(parent.parent);
  }
  return false;
}

// The identity of the open page, the key App renders it with: a page of a project is another page in another
// project, so a project switch starts it fresh (its open forms and pending saves stay behind with their project); a
// page of the workspace is the same page whichever project is current, so My tasks stays as it is when one of its
// rows opens a task of another project.
export function pageIdentity(key, project) {
  return pageOf(key)?.scope === 'workspace' ? 'workspace' : 'project:' + (project ?? '');
}

// The parameters of the page an address opens: every key of the address except APP_KEYS. The first value of a key
// counts; empty values are left out. A page ignores the ones it does not know.
export function readPageParams(search) {
  const query = new URLSearchParams(search);
  const params = new Map();
  for (const [name, value] of query) {
    if (!APP_KEYS.includes(name) && value !== '' && !params.has(name)) params.set(name, value);
  }
  return Object.fromEntries(params);
}
