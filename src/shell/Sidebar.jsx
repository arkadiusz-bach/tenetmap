import React, { useState } from 'react';
import { ChevronRight, FolderGit2, PanelLeftClose, PanelLeftOpen, Search, Users } from 'lucide-react';
import { t } from '../i18n.mjs';
import { loadStored, saveStored } from '../stored.mjs';
import { ACTION_KEYS } from './buildCommands.mjs';
import { ICONS } from './icons.js';
import { pageTitle, pagesOfGroup } from './pages.mjs';
import Keys, { keyLabel } from './Keys.jsx';
import './shell.css';

const NewTaskIcon = ICONS['new-task'];

// A row of the menu. Its label replaces the row's content for a screen reader, so it says the count too.
function Nav({ icon: Icon, active, children, count, onClick }) {
  return (
    <button
      title={children}
      aria-label={count > 0 ? t('{page}: {count}', { page: children, count }) : children}
      aria-current={active ? 'page' : undefined}
      onClick={onClick}
      className={'nav ' + (active ? 'active' : '')}
    >
      <Icon size={18} />
      <span>{children}</span>
      {count > 0 && <b>{count}</b>}
    </button>
  );
}

// The menu at the side keeps the user menu at the foot. It remembers which groups are folded.
// The project switcher identifies the current
// project and its links are always available. Triage shows when the project uses it or tasks wait there.
export default function Sidebar({
  page,
  pageParams,
  compact,
  mobileOpen,
  emptyWorkspace,
  showTriage = false,
  repositoryBound = false,
  counts = {},
  projectSwitcher,
  renderProjectNav,
  userMenu,
  onNavigate,
  onToggleCompact,
  onCommands,
  onNewTask,
}) {
  const [folded, setFolded] = useState(() => loadStored('sidebar.groups', {}));
  const [tasksExpanded, setTasksExpanded] = useState(null);
  function toggleGroup(id) {
    const next = { ...folded, [id]: folded[id] !== true };
    setFolded(next);
    saveStored('sidebar.groups', next);
  }
  const link = (key, active = page === key) => (
    <Nav key={key} icon={ICONS[key]} active={active} count={counts[key]} onClick={() => onNavigate(key)}>
      {pageTitle(key)}
    </Nav>
  );
  const collapseLabel = compact ? t('Expand the menu') : t('Collapse the menu to icons');
  const agentWork = page === 'board' && pageParams?.view === 'agents';
  const taskSubview = pagesOfGroup('task-views').some(({ key }) => page === key) || agentWork;
  const showTaskViews = tasksExpanded ?? taskSubview;
  const taskNav = (
    <>
      <div className="sh-nav-branch">
        {link('board', page === 'board' || taskSubview)}
        <button type="button" className="sidebar-tree-toggle sh-nav-branch-toggle"
          aria-expanded={showTaskViews} aria-controls="sidebar-task-views" aria-label={t('Task views')}
          onClick={() => setTasksExpanded(!showTaskViews)}>
          <ChevronRight size={14} aria-hidden="true" />
        </button>
      </div>
      <div id="sidebar-task-views" className="sh-nav-children" hidden={!showTaskViews}>
        <Nav icon={Users} active={agentWork} onClick={() => onNavigate('board', { view: 'agents' })}>
          {t('Agent work')}
        </Nav>
        {showTriage && link('triage')}
        {link('cycles')}
      </div>
    </>
  );
  const wikiLink = link('kb', pagesOfGroup('knowledge').some(({ key }) => page === key));
  const repositoryLink = repositoryBound && (
    <Nav icon={FolderGit2} active={pagesOfGroup('repository').some(({ key }) => page === key)}
      onClick={() => onNavigate('atlas-wiki')}>
      {t('Repository')}
    </Nav>
  );
  const renderGroup = (id, title, children) => (
    <div className="navgroup">
      <button type="button" className="sh-side-group" aria-expanded={folded[id] !== true}
        aria-controls={'sidebar-group-' + id} onClick={() => toggleGroup(id)}>
        <ChevronRight size={12} aria-hidden="true" />
        <span>{title}</span>
      </button>
      <div id={'sidebar-group-' + id} className="sh-side-pages" hidden={folded[id] === true}>
        {children}
      </div>
    </div>
  );
  return (
    <aside id="navigation" aria-label={t('Navigation of the project')} className={'sidebar ' + (mobileOpen ? 'mobile-open' : '')}>
      <div className="sidebar-top">
        <div className="brand" title="Tenetmap">
          {!compact && <img src="/mark.svg" alt="Tenetmap" />}
          <span aria-hidden="true">Tenetmap</span>
          <button type="button" className="sidebar-hide-btn" onClick={onToggleCompact}
            title={collapseLabel + ' (' + keyLabel(ACTION_KEYS.sidebar) + ')'} aria-label={collapseLabel} aria-expanded={!compact}>
            {compact ? <PanelLeftOpen size={15} /> : <PanelLeftClose size={15} />}
          </button>
        </div>
        {projectSwitcher}
        <div className="sh-side-actions">
          <button type="button" className="atlas-sidebar-search" onClick={onCommands} title={t('Command menu')}>
            <span><Search size={13} aria-hidden="true" /> <span>{t('Search…')}</span></span>
            <Keys keys={ACTION_KEYS.commands} />
          </button>
          {!emptyWorkspace && (
            <button type="button" className="sh-side-new" onClick={onNewTask}
              title={t('New task') + ' (' + keyLabel(ACTION_KEYS.newTask) + ')'} aria-label={t('New task')}>
              <NewTaskIcon size={14} aria-hidden="true" />
            </button>
          )}
        </div>
      </div>
      <div className="sidebar-scroll">
        <div className="navgroup">{pagesOfGroup('top').map(({ key }) => link(key))}</div>
        {!emptyWorkspace && renderProjectNav?.(taskNav, wikiLink, repositoryLink, renderGroup)}
        {renderGroup('workspace', t('Workspace'), pagesOfGroup('workspace').map(({ key }) => link(key)))}
      </div>
      <div className="sidefoot">{userMenu}</div>
    </aside>
  );
}
