import { t } from '../i18n.mjs';
import { BOARD_SHORTCUTS } from '../boardKeys.mjs';
import { groupCommands, rankCommands } from './commands.mjs';
import { PAGES, SYSTEM_PLACES, pageTitle } from './pages.mjs';

// The shortcuts of the shell: G and a letter go to a page (the shortcut of the page in the registry,
// src/shell/pages.mjs) or to a place of the System (SYSTEM_PLACES there: its Proposals and its History), the rest act.
// The Tasks and Triage pages keep their own keys (BOARD_SHORTCUTS in src/boardKeys.mjs, TRIAGE_SHORTCUTS below); none
// of them starts with G or is C.
export const GO_TO_KEYS = Object.fromEntries(PAGES.filter((page) => page.shortcut).map((page) => [page.key, page.shortcut]));
export const SYSTEM_KEYS = Object.fromEntries(SYSTEM_PLACES.filter((place) => place.shortcut).map((place) => [place.route, place.shortcut]));
export const ACTION_KEYS = {
  newTask: 'c',
  shortcuts: '?',
  commands: 'mod+k',
  sidebar: 'mod+\\',
  search: 'mod+shift+k',
};
// How many tasks the command menu offers for a query.
const TASK_RESULTS = 8;

// The key bindings of the whole window, for the shortcut registry and for the help that lists them. actions holds
// what App does: navigate(page), openSystem(route), newTask(), openCommands(), toggleShortcuts(), toggleSidebar() and
// searchKnowledge(text).
export function buildBindings(actions) {
  const goTo = t('Go to');
  const general = t('General');
  return [
    ...Object.entries(GO_TO_KEYS).map(([page, keys]) => ({
      id: 'go:' + page, keys, section: goTo, title: pageTitle(page), run: () => actions.navigate(page),
    })),
    ...SYSTEM_PLACES.filter((place) => place.shortcut).map(({ route, title, shortcut }) => ({
      id: 'system:' + route, keys: shortcut, section: goTo, title, run: () => actions.openSystem(route),
    })),
    { id: 'new-task', keys: ACTION_KEYS.newTask, section: general, title: t('New task'), run: () => actions.newTask() },
    // The command menu opens from the task window and the new-task window too (they name themselves so).
    {
      id: 'commands', keys: ACTION_KEYS.commands, dialog: ['task', 'new-task'], section: general, title: t('Open the command menu'),
      run: () => actions.openCommands(),
    },
    {
      id: 'shortcuts', keys: ACTION_KEYS.shortcuts, dialog: 'shortcuts', section: general, title: t('Show the keyboard shortcuts'),
      run: () => actions.toggleShortcuts(),
    },
    { id: 'sidebar', keys: ACTION_KEYS.sidebar, section: general, title: t('Collapse or expand the menu'), run: () => actions.toggleSidebar() },
    { id: 'search', keys: ACTION_KEYS.search, section: general, title: t('Search code and knowledge'), run: () => actions.searchKnowledge('') },
  ];
}

// The keys of the Triage page, for the help of the ? key: its handler is the onKeyDown of src/tasks/TriagePage.jsx.
// Keep this list in step with that handler.
export const TRIAGE_SHORTCUTS = [
  { id: 'triage:next', keys: ['j', 'k'], title: t('Next or previous task') },
  { id: 'triage:accept', keys: ['1'], title: t('Accept to To do') },
  { id: 'triage:duplicate', keys: ['2'], title: t('Mark as duplicate') },
  { id: 'triage:decline', keys: ['3'], title: t('Decline') },
  { id: 'triage:open', keys: ['Enter'], title: t('Open the focused task') },
];

// The keys of the System page, for the help of the ? key: the panel's handler in src/SystemPage.jsx reads both, and
// with the panel closed Escape goes one level up (src/SystemTree.jsx). Keep this list in step with them.
export const SYSTEM_SHORTCUTS = [
  { id: 'system-keys:panel', keys: ['\\'], title: t('Show or hide the panel') },
  { id: 'system-keys:escape', keys: ['Escape'], title: t('Close the panel, then go one level up') },
];

// The sections of the help of the ? key: the app's bindings under their sections, then the own keys of the Tasks,
// Triage and System pages, each under its page's name.
export function helpSections(bindings) {
  return [
    ...groupCommands(bindings),
    { section: pageTitle('board'), items: BOARD_SHORTCUTS },
    { section: pageTitle('triage'), items: TRIAGE_SHORTCUTS },
    { section: pageTitle('system'), items: SYSTEM_SHORTCUTS },
  ];
}

// The bindings that act on a page. A binding with a page acts only there; the help lists every binding.
export function bindingsFor(bindings, page) {
  return bindings.filter((item) => !item.page || item.page === page);
}

// The commands of the command menu for a query. Pages, projects and actions are always there; the tasks of the
// current project and the search of code and knowledge need a query. actions holds what App does: navigate(page),
// openSystem(route), switchProject(id), openTask(task), newTask(), setTheme(value), showShortcuts(), openMcp(),
// toggleSidebar() and searchKnowledge(text).
export function buildCommands({ query = '', projects = [], currentProject = null, tasks = [], theme = 'system', repositoryBound = false, actions }) {
  const text = String(query).trim();
  const goTo = t('Go to');
  const actionsSection = t('Actions');
  const themeSection = t('Theme');
  const commands = PAGES.map((page) => page.key)
    .filter((page) => page !== 'settings' || projects.length > 0)
    .map((page) => ({
      id: 'go:' + page,
      title: pageTitle(page),
      section: goTo,
      keywords: [goTo + ' ' + pageTitle(page)],
      shortcut: GO_TO_KEYS[page],
      icon: page,
      run: () => actions.navigate(page),
    }));
  // The places of the System that were pages of the old map: a project has them, a workspace without one has none.
  if (projects.length) {
    for (const { route, title, shortcut } of SYSTEM_PLACES) {
      commands.push({
        id: 'system:' + route,
        title,
        section: goTo,
        keywords: [goTo + ' ' + title, pageTitle('system')],
        ...(shortcut ? { shortcut } : {}),
        icon: route,
        run: () => actions.openSystem(route),
      });
    }
  }
  // A task belongs to a project, so a workspace without projects has none to make.
  if (projects.length) {
    commands.push({
      id: 'new-task', title: t('New task'), section: actionsSection, shortcut: ACTION_KEYS.newTask, icon: 'new-task',
      run: () => actions.newTask(),
    });
  }
  commands.push(
    {
      id: 'shortcuts', title: t('Show the keyboard shortcuts'), section: actionsSection, shortcut: ACTION_KEYS.shortcuts, icon: 'shortcuts',
      run: () => actions.showShortcuts(),
    },
    {
      id: 'sidebar', title: t('Collapse or expand the menu'), section: actionsSection, shortcut: ACTION_KEYS.sidebar, icon: 'sidebar',
      run: () => actions.toggleSidebar(),
    },
    {
      id: 'mcp', title: t('Connect an agent over MCP'), section: actionsSection, keywords: [t('MCP connection')], icon: 'mcp',
      run: () => actions.openMcp(),
    },
  );
  for (const [value, title] of [['light', t('Light')], ['dark', t('Dark')], ['system', t('Same as the system')]]) {
    commands.push({
      id: 'theme:' + value,
      title,
      section: themeSection,
      keywords: [themeSection + ' ' + title],
      icon: 'theme-' + value,
      ...(theme === value ? { hint: t('Current') } : {}),
      run: () => actions.setTheme(value),
    });
  }
  for (const project of projects) {
    if (project.id === currentProject) continue;
    commands.push({
      id: 'project:' + project.id,
      title: project.name || project.id,
      section: t('Projects'),
      keywords: [project.id],
      icon: 'project',
      run: () => actions.switchProject(project.id),
    });
  }
  if (!text) return commands;
  // The results of a query: the empty menu never lists them, so Recent does not keep them either.
  const taskSection = t('Tasks');
  const found = rankCommands(
    tasks.map((task) => ({
      id: 'task:' + task.id,
      title: task.label || task.id,
      section: taskSection,
      keywords: [task.id],
      hint: task.id,
      icon: 'task',
      remember: false,
      run: () => actions.openTask(task),
    })),
    text,
  );
  commands.push(...found.slice(0, TASK_RESULTS));
  if (repositoryBound) {
    commands.push({
      id: 'search',
      title: t('Search code and knowledge for “{query}”', { query: text }),
      section: t('Search'),
      shortcut: ACTION_KEYS.search,
      icon: 'search',
      remember: false,
      run: () => actions.searchKnowledge(text),
    });
  }
  return commands;
}
