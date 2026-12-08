import React, { useState } from 'react';
import { ArrowUpRight, ChevronRight, PanelLeftClose, PanelLeftOpen, Search } from 'lucide-react';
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

// The groups of the menu, from the registry of the pages (src/shell/pages.mjs): the workspace, the current project
// under its name, and what agents and people know about it. The System's own menu comes between the project and the
// knowledge.
const GROUPS = [
  { id: 'workspace', title: () => t('Workspace') },
  { id: 'project', title: (projectName) => projectName || t('Project') },
  { id: 'knowledge', title: () => t('Knowledge') },
];

// The menu at the side, in this order: the search and a new task, the inbox and My tasks, the groups of pages,
// and the pages of the workspace with the MCP connection and the user at the foot. App passes everything in; the
// menu only remembers which groups are folded (sidebar.groups in localStorage). The project switcher, the System's
// menu (SystemNav of src/SystemPage.jsx, which stands for the System page: its architecture, structure, assumptions,
// proposals and history) and the user menu come in ready-made, as they need much of App's state. The Triage row
// shows while showTriage is true (the project's option triage is on, or tasks wait in triage).
export default function Sidebar({
  page,
  compact,
  mobileOpen,
  emptyWorkspace,
  projectName = '',
  showTriage = false,
  counts = {},
  projectSwitcher,
  systemNav = null,
  userMenu,
  onNavigate,
  onToggleCompact,
  onCommands,
  onNewTask,
  onMcp,
}) {
  const [folded, setFolded] = useState(() => loadStored('sidebar.groups', {}));
  function toggleGroup(id) {
    const next = { ...folded, [id]: folded[id] !== true };
    setFolded(next);
    saveStored('sidebar.groups', next);
  }
  const link = (key) => (
    <Nav key={key} icon={ICONS[key]} active={page === key} count={counts[key]} onClick={() => onNavigate(key)}>
      {pageTitle(key)}
    </Nav>
  );
  const collapseLabel = compact ? t('Expand the menu') : t('Collapse the menu to icons');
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
        {GROUPS.map((group) => {
          const open = folded[group.id] !== true;
          const keys = pagesOfGroup(group.id)
            .map(({ key }) => key)
            .filter((key) => key !== 'triage' || showTriage);
          // The project's name can be longer than its line, which cuts it: its title holds all of it.
          return (
            <React.Fragment key={group.id}>
              <div className="navgroup">
                <button type="button" className="sh-side-group" aria-expanded={open} aria-controls={'sidebar-group-' + group.id}
                  title={group.id === 'project' ? group.title(projectName) : undefined} onClick={() => toggleGroup(group.id)}>
                  <ChevronRight size={12} aria-hidden="true" />
                  <span>{group.title(projectName)}</span>
                </button>
                <div id={'sidebar-group-' + group.id} className="sh-side-pages" hidden={!open}>
                  {keys.map(link)}
                </div>
              </div>
              {group.id === 'project' && systemNav}
            </React.Fragment>
          );
        })}
      </div>
      <div className="sidefoot">
        {pagesOfGroup('footer').map(({ key }) => key).filter((key) => key !== 'settings' || !emptyWorkspace).map(link)}
        <button className="connection" title={t('MCP server')} aria-label={t('MCP server')} onClick={onMcp}>
          <span className="online" />
          <span>{t('MCP server')}</span>
          <ArrowUpRight size={14} />
        </button>
        {userMenu}
      </div>
    </aside>
  );
}
