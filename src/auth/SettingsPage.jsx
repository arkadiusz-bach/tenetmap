import React from 'react';
import {
  Bot,
  Building2,
  FileSearch,
  FolderCog,
  KeyRound,
  Lock,
  MailPlus,
  SlidersHorizontal,
  UserCog,
  Users,
} from 'lucide-react';
import { LANGUAGES, LANGUAGE_NAMES, chooseLanguage, language, t } from '../i18n.mjs';
import MembersPage from '../Members.jsx';
import AgentAccessPage from '../AgentAccess.jsx';
import ProjectSettings from '../ProjectSettings.jsx';
import TenantsPage from './TenantsPage.jsx';
import AdminPage from './AdminPage.jsx';
import './auth.css';

// Unified GitHub/GitLab-style Settings hub with a dedicated secondary sidebar on the left
// grouping Tenants, Users & Roles, Invitations, Agent API keys, Audit log, Members, Agent access,
// Project settings, Security & Sessions, and Preferences.
export default function SettingsPage({
  section,
  onSelectSection,
  authMe,
  authConfig,
  projects = [],
  project,
  pid,
  emptyWorkspace,
  members = [],
  me,
  snapshot,
  busy,
  theme,
  onTheme,
  api,
  teamRequest,
  onSwitchTenant,
  onRefreshAuth,
  onDeleteProject,
}) {
  const principal = authMe?.principal;
  const isSuperAdmin = Boolean(principal?.is_super_admin);
  const isAdmin = Boolean(principal?.can_admin);
  const canWrite = Boolean(principal?.can_write);
  const multitenant = Boolean(authConfig?.multitenant);

  const groups = [
    {
      id: 'workspace',
      title: t('Organization & access'),
      items: [
        (isSuperAdmin || multitenant) && { id: 'tenants', label: t('Tenants'), icon: Building2 },
        isAdmin && { id: 'users', label: t('Users & roles'), icon: Users },
        isAdmin && { id: 'invites', label: t('Invitations'), icon: MailPlus },
        canWrite && { id: 'keys', label: t('Agent API keys'), icon: KeyRound },
        { id: 'audit', label: t('Audit log'), icon: FileSearch },
        { id: 'members', label: t('Members'), icon: UserCog },
        { id: 'agents', label: t('Agent access'), icon: Bot },
      ].filter(Boolean),
    },
    !emptyWorkspace && project && {
      id: 'project',
      title: project.name || t('Project'),
      items: [
        { id: 'project', label: t('Project settings'), icon: FolderCog },
      ],
    },
    {
      id: 'account',
      title: t('Account'),
      items: [
        { id: 'security', label: t('Sessions & security'), icon: Lock },
        { id: 'preferences', label: t('Preferences'), icon: SlidersHorizontal },
      ],
    },
  ].filter(Boolean);

  const validIds = new Set(groups.flatMap((g) => g.items.map((item) => item.id)));
  const defaultSection =
    (isSuperAdmin || multitenant) && validIds.has('tenants')
      ? 'tenants'
      : !emptyWorkspace && validIds.has('project')
        ? 'project'
        : validIds.has('users')
          ? 'users'
          : 'members';
  const active = validIds.has(section) ? section : defaultSection;

  const adminSections = new Set(['users', 'invites', 'keys', 'audit', 'security']);

  return (
    <div className="settings-layout">
      <aside className="settings-sidebar" aria-label={t('Settings sections')}>
        <div className="settings-sidebar-head">
          <h2>{t('Settings')}</h2>
          {multitenant && principal?.tenant_name && (
            <span className="access-meta">{principal.tenant_name}</span>
          )}
        </div>
        {groups.map((group) => (
          <div key={group.id} className="settings-nav-group">
            <div className="settings-nav-title">{group.title}</div>
            <nav className="settings-nav-list">
              {group.items.map((item) => {
                const Icon = item.icon;
                const isCurrent = active === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    className={'settings-nav-item' + (isCurrent ? ' active' : '')}
                    aria-current={isCurrent ? 'page' : undefined}
                    onClick={() => onSelectSection(item.id)}
                  >
                    <Icon size={15} aria-hidden="true" />
                    <span>{item.label}</span>
                  </button>
                );
              })}
            </nav>
          </div>
        ))}
      </aside>

      <div className="settings-content">
        <div className="settings-content-inner">
        {active === 'tenants' && (
          <TenantsPage
            authMe={authMe}
            authConfig={authConfig}
            onSwitchTenant={onSwitchTenant}
            onRefreshAuth={onRefreshAuth}
            onOpenAccess={() => onSelectSection('users')}
          />
        )}

        {adminSections.has(active) && (
          <AdminPage
            key={active}
            section={active}
            embedded
            authMe={authMe}
            authConfig={authConfig}
            projects={projects}
            onSwitchTenant={onSwitchTenant}
            onRefreshAuth={onRefreshAuth}
          />
        )}

        {active === 'members' && snapshot && (
          <MembersPage
            members={members}
            me={me}
            projects={projects}
            pid={pid}
            tasks={project?.tasks || []}
            busy={busy}
            origin={location.origin}
            request={(body) => teamRequest('/api/members', body)}
          />
        )}

        {active === 'agents' && <AgentAccessPage />}

        {active === 'project' && snapshot && !emptyWorkspace && project && (
          <ProjectSettings
            key={pid}
            project={project}
            api={api}
            busy={busy}
            stamp={snapshot.generation}
            onDelete={project.revision > 0 ? onDeleteProject : null}
          />
        )}

        {active === 'preferences' && (
          <section className="access-page">
            <div className="access-head">
              <div>
                <h2><SlidersHorizontal size={20} /> {t('Preferences')}</h2>
                <p>{t('Personal interface preferences stored in this browser.')}</p>
              </div>
            </div>
            <div className="access-card">
              <div className="access-grid-form">
                <label className="field">
                  {t('Language')}
                  <select
                    value={language}
                    onChange={(e) => {
                      chooseLanguage(e.target.value);
                      location.reload();
                    }}
                  >
                    {LANGUAGES.map((code) => (
                      <option key={code} value={code}>
                        {LANGUAGE_NAMES[code]}
                      </option>
                    ))}
                  </select>
                </label>
                <label className="field">
                  {t('Theme')}
                  <select value={theme} onChange={(e) => onTheme(e.target.value)}>
                    <option value="system">{t('Same as the system')}</option>
                    <option value="light">{t('Light')}</option>
                    <option value="dark">{t('Dark')}</option>
                  </select>
                </label>
              </div>
            </div>
          </section>
        )}
        </div>
      </div>
    </div>
  );
}
