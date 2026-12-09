import React, { useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import {
  Layers,
  GitBranch,
  ChevronRight,
  Plus,
  Trash2,
  X,
  Check,
  Sparkles,
  PanelLeft,
  LoaderCircle,
  RefreshCw,
  Search,
} from 'lucide-react';
import AgentPanel, { DEMO_AGENTS } from './AgentPanel.jsx';
import ProjectMenu from './ProjectMenu.jsx';
import ProjectSwitcher from './ProjectSwitcher.jsx';
import UserMenu from './UserMenu.jsx';
import InboxMenu from './InboxMenu.jsx';
import InboxPage from './InboxPage.jsx';
import { popstateAction, projectToOpen, stateQuery } from './address.mjs';
import TaskBoard from './TaskBoard.jsx';
import NewTaskModal from './tasks/NewTaskModal.jsx';
import './sidebarExplorer.css';
import { MembersIcon } from './Members.jsx';
import { TaskModal, WorkBoard } from './TaskPanel.jsx';
import { QuestionList } from './Questions.jsx';
import { TaskGraph } from './TaskGraph.jsx';
import { LOCAL_REVIEWER, initials, isLocalReviewer, openQuestions, waitingTotal } from './team.mjs';
import { LANGUAGES, LANGUAGE_NAMES, chooseLanguage, language, t } from './i18n.mjs';
import Trans from './Trans.jsx';
import { SystemNav, dropSystemDraft, showSystemDraft } from './SystemPage.jsx';
import { api } from './request.mjs';
import { onUnauthorized } from './request.mjs';
import LoginPage from './auth/LoginPage.jsx';
import SetupWizard from './auth/SetupWizard.jsx';
import SettingsPage from './auth/SettingsPage.jsx';
import { atlasApi } from './atlas/api.js';
import CodeSliceDrawer from './atlas/CodeSliceDrawer.jsx';
import { hitTarget } from './atlas/searchHits.mjs';
import WikiView from './atlas/WikiView.jsx';
import CodeTreeView from './atlas/CodeTreeView.jsx';
import {
  ArtifactsView,
  CommitsView,
  ElementCodeAnchors,
  GlobalSearchModal,
  GraphsSearchView,
  MemoryView,
  RepoBindBanner,
} from './atlas/AtlasViews.jsx';
import './atlas/theme.css';
import './atlas/atlasViews.css';
import ErrorBoundary from './shell/ErrorBoundary.jsx';
import CommandShell from './shell/CommandShell.jsx';
import Sidebar from './shell/Sidebar.jsx';
import Keys from './shell/Keys.jsx';
import { ACTION_KEYS } from './shell/buildCommands.mjs';
import { memoryNoteSaved } from './shell/requests.mjs';
import { windowEscape } from './shell/shortcuts.mjs';
import { useEscape } from './shell/useEscape.js';
import { chainVersion } from './tasks/taskChanges.mjs';
import { defaultState, tabCount } from './tasks/viewState.mjs';
import {
  PAGES,
  currentAddress,
  elementRoute,
  entryPage,
  pageIdentity,
  pageOf,
  pageTarget,
  pageTitle,
  readPageParams,
  systemAddress,
  systemStep,
  taskProjectTarget,
} from './shell/pages.mjs';
import { PageProvider } from './shell/PageContext.jsx';
import MyTasksPage from './tasks/MyTasksPage.jsx';
import TriagePage from './tasks/TriagePage.jsx';
import ProjectsPage from './projects/ProjectsPage.jsx';
import ProjectOverview from './projects/ProjectOverview.jsx';
import CyclesPage from './projects/CyclesPage.jsx';
import WikiPage from './knowledge/WikiPage.jsx';
import SystemSection from './SystemSection.jsx';
import ElementKnowledge from './knowledge/ElementKnowledge.jsx';

const ATLAS_PAGES = ['atlas-artifacts', 'atlas-wiki', 'atlas-tree', 'atlas-graphs', 'atlas-memory', 'atlas-commits'];
const PAGE_KEYS = PAGES.map((page) => page.key);
// Every page keeps its name in the address (?page=board) with its parameters, so a refresh, a link and the browser's
// back and forward buttons come back to the same view. The registry of the pages is src/shell/pages.mjs; the System is
// the home page of a project and the only view of its model, and keeps its own place in the hash (#proposals). An
// address of the old project map, a link to a draft and a link copied out of HTML with &amp; are written over first
// (currentAddress): a link to a draft opens it in the System's Proposals of the draft's project, found after the first
// read of the state when the link does not name the project.
const entryQuery = new URLSearchParams(location.search.replace(/([?&])(amp;)+/g, '$1'));
const entryDraft = entryQuery.get('proposal') || null;
const entryInvite = entryQuery.get('invite') || '';
const entryAuthError = entryQuery.get('auth_error') || '';
if (entryQuery.get('project') && entryDraft) showSystemDraft(entryQuery.get('project'), entryDraft);
const current = currentAddress(location.search, location.hash);
if (current) history.replaceState(null, '', current);
const query = new URLSearchParams(location.search);
const firstPage = entryPage(location.search);
// The query of the address the app shows. Every change of the address goes through setAddress, so a popstate can
// tell a move of the hash alone (the addresses of the System view) from a step back to another page.
let shownSearch = location.search;
function setAddress(method, href) {
  history[method](null, '', href);
  shownSearch = location.search;
}
const EMPTY_LIST = [];
const empty = (id, name) => ({ id, name, revision: 0, nodes: [], edges: [], tasks: [], history: [], questions: [] });
const uid = () => crypto.randomUUID().slice(0, 8);
// The address of a new project: its name in plain letters, or a random one.
const projectId = (name, taken) => {
  const base = name.normalize('NFKD').replace(/[̀-ͯ]/g, '').replace(/ł/g, 'l').replace(/Ł/g, 'L')
    .toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 60);
  const id = base.length >= 2 ? base : 'project-' + uid();
  return taken.has(id) ? id + '-' + uid() : id;
};
function Btn({ icon: Icon, children, className = '', ...rest }) {
  return (
    <button type="button" className={'btn ' + className} {...rest}>
      {Icon && <Icon size={16} />} {children}
    </button>
  );
}
// Pages where the agent panel opens beside the page instead of switching to the System.
const AGENT_PAGES = ['board', 'work', 'deps', 'system'];
// What an export would write into the project's repository: each file with its change and diff, before any save.
function ExportPreview({ plan, busy, onSave, onDownload, onCancel }) {
  const names = { added: t('New'), changed: t('Changed'), removed: t('Removed') };
  const changes = plan.changes || [];
  return (
    <div className="export-preview">
      {plan.refreshed && (
        <p className="export-refreshed" role="status">
          {t('The project changed after the preview, so nothing was written. This is the new preview: check it and save again.')}
        </p>
      )}
      <p>
        {changes.length
          ? t('Saving writes {count} files into {directory} ({total} in the export). Nothing is written until you confirm.',
            { count: changes.length, directory: plan.directory, total: plan.files })
          : t('{directory} already holds this export: nothing to write.', { directory: plan.directory })}
      </p>
      <ul className="export-files">
        {changes.map((c) => (
          <li key={c.path}>
            <details>
              <summary>
                <span className={'export-chg ' + c.change}>{names[c.change] || c.change}</span> <code>{c.path}</code>
              </summary>
              <pre className="export-diff">{c.diff}</pre>
            </details>
          </li>
        ))}
      </ul>
      <div className="row">
        <Btn className="primary" disabled={busy || !changes.length} onClick={onSave}>{t('Save in the repository')}</Btn>
        <Btn disabled={busy} onClick={onDownload}>{t('Download the zip instead')}</Btn>
        <Btn disabled={busy} onClick={onCancel}>{t('Cancel')}</Btn>
      </div>
    </div>
  );
}
// A docked window stays open beside the agent panel without blocking it; only the task window docks. dialog names the
// window for the app's shortcuts (data-shell-dialog, src/shell/shortcuts.mjs): the task window is 'task', and
// Ctrl/Cmd+K works over it. Escape closes the window. In the task window, docked or modal, Escape in a field with
// typed text (a comment, your decision) only leaves the field: the window takes the focus and the text stays, and the
// next Escape closes it.
function Modal({ title, header = null, children, onClose, docked = false, wide = false, actions = null, dialog }) {
  const ref = useRef(null);
  useEffect(() => {
    const el = ref.current;
    if (docked) el.show();
    else el.showModal();
    return () => el.close();
  }, []);
  const classes = [docked && 'docked', wide && 'wide'].filter(Boolean).join(' ') || undefined;
  return (
    <dialog
      ref={ref}
      aria-label={title}
      className={classes}
      data-shell-dialog={dialog}
      tabIndex={dialog === 'task' ? -1 : undefined}
      onKeyDown={(e) => {
        // The other windows close on Escape through their cancel below. In the task window, the one that docks, the
        // press a part of the window used, or one of a dialog inside it, is theirs (windowEscape). The default of the
        // others is prevented: a modal window then gets no cancel for them.
        if (dialog !== 'task') return;
        const step = windowEscape(e.nativeEvent, ref.current);
        if (step === 'ignore') return;
        e.preventDefault();
        if (step === 'leave') ref.current.focus();
        else if (step === 'close') onClose();
      }}
      onCancel={(e) => {
        if (e.target !== ref.current) return;
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === ref.current) onClose();
      }}
    >
      <div className="dialogbody">
        <header>
          {header || <h2>{title}</h2>}
          {actions ? (
            <div className="dialog-actions">
              {actions}
              <Btn className="iconbtn" icon={X} aria-label={t('Close')} onClick={onClose} />
            </div>
          ) : (
            <Btn className="iconbtn" icon={X} aria-label={t('Close')} onClick={onClose} />
          )}
        </header>
        {children}
      </div>
    </dialog>
  );
}
function App() {
  // The open project; null until the first read of the state when the address names none.
  const [pid, setPid] = useState(query.get('project') || null),
    [snapshot, setSnapshot] = useState(null);
  const [page, setPage] = useState(firstPage),
    // The parameters of the page from its address (readPageParams in src/shell/pages.mjs), the params of pageProps.
    [pageParams, setPageParams] = useState(() => readPageParams(location.search)),
    [modal, setModal] = useState(''),
    [newTaskOpts, setNewTaskOpts] = useState(null),
    [deleteTarget, setDeleteTarget] = useState(null),
    [deleteTyped, setDeleteTyped] = useState(''),
    [menu, setMenu] = useState(false),
    // Whether the System shows its map (src/SystemSection.jsx), which takes the whole area as the atlas pages do.
    [systemMap, setSystemMap] = useState(false);
  const [compact, setCompact] = useState(() => localStorage.getItem('sidebar-compact') === 'true');
  useEffect(() => {
    localStorage.setItem('sidebar-compact', String(compact));
  }, [compact]);
  // On a phone the menu slides in over the page, so its button stays in the page. On a wide screen the menu
  // collapses with a button at its own bottom edge (see the sidebar). Escape closes it and gives the focus back to
  // the button that opened it.
  const menuOpener = useRef(null);
  useEscape(menu, () => {
    setMenu(false);
    menuOpener.current?.focus();
  });
  // The menu is an overlay on a narrow window only (web/style.css): a window that grows past it ends the overlay, so
  // Escape no longer closes a menu that is not one.
  useEffect(() => {
    if (!menu) return undefined;
    const narrow = matchMedia('(max-width: 900px)');
    const leave = () => !narrow.matches && setMenu(false);
    narrow.addEventListener('change', leave);
    return () => narrow.removeEventListener('change', leave);
  }, [menu]);
  const toggleNav = (
    <Btn
      className="nav-toggle iconbtn mobile-nav"
      icon={PanelLeft}
      title={t('Open the navigation')}
      aria-label={t('Open the navigation')}
      aria-expanded={menu}
      aria-controls="navigation"
      onClick={(event) => {
        menuOpener.current = event.currentTarget;
        setMenu(true);
      }}
    />
  );
  // Authentication & multi-tenant state
  const [authConfig, setAuthConfig] = useState(null);
  const [authMe, setAuthMe] = useState(null);
  const [authReady, setAuthReady] = useState(false);
  const [tenantTree, setTenantTree] = useState(null);
  const [inviteToken, setInviteToken] = useState(entryInvite);
  const [authError, setAuthError] = useState(entryAuthError);

  async function refreshTenantTree() {
    try {
      const res = await api('/api/auth/switcher-tree');
      setTenantTree(res.tenants || []);
    } catch {
      // ignore when auth/multitenant is off
    }
  }

  async function loadAuth() {
    try {
      const cfg = await api('/api/auth/config');
      setAuthConfig(cfg);
      try {
        const meRes = await api('/api/auth/me');
        setAuthMe(meRes);
        if (cfg?.enabled && cfg?.multitenant) {
          void refreshTenantTree();
        }
      } catch (e) {
        if (e.status === 401) setAuthMe(null);
        else setAuthMe(null);
      }
    } catch {
      // Fallback when talking to a server without /api/auth/config
      setAuthConfig({ enabled: false, modes: ['none'], multitenant: false });
      setAuthMe(null);
    } finally {
      setAuthReady(true);
    }
  }

  useEffect(() => {
    onUnauthorized(() => {
      setAuthMe(null);
      setTenantTree(null);
    });
    void loadAuth();
  }, []);

  async function handleLogout() {
    try {
      await api('/api/auth/logout', {});
    } catch {
      // ignore logout transport error
    }
    received.current = null;
    setSnapshot(null);
    setAuthMe(null);
    setTenantTree(null);
  }

  async function handleSwitchTenant(tenantId, targetProjectId = null) {
    try {
      await api('/api/auth/switch-tenant', { tenant_id: tenantId });
      received.current = null;
      setSnapshot(null);
      latestPid.current = targetProjectId;
      setPid(targetProjectId);
      if (targetProjectId) {
        setPage('system');
        setPageParams({});
        setAddress('pushState', '/?' + new URLSearchParams({ project: targetProjectId, page: 'system' }));
      }
      await loadAuth();
      await reload(targetProjectId);
    } catch (e) {
      fail(e);
    }
  }

  const authRequired = authReady && Boolean(authConfig?.enabled) && !authMe;

  const [notice, setNotice] = useState(''),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false),
    [owner, setOwner] = useState('');
  const [theme, setTheme] = useState(localStorage.getItem('theme') || 'system');
  const [provider, setProvider] = useState(DEMO_AGENTS[0]),
    [prompt, setPrompt] = useState(''),
    [scope, setScope] = useState('project'),
    [taskDetail, setTaskDetail] = useState(null);
  const [exportPlan, setExportPlan] = useState(null);
  const [newName, setNewName] = useState('');
  const latestPid = useRef(pid);
  latestPid.current = pid;
  const projects = snapshot?.projects || [],
    publishedProject = snapshot?.project?.id === pid ? snapshot.project : empty(pid, t('New project'));
  // What the server read about the project's pull requests on GitHub, for the tasks they belong to.
  const pulls = snapshot?.project?.id === pid ? snapshot.pulls || null : null;
  const emptyWorkspace = Boolean(snapshot) && projects.length === 0;
  const names = [...new Set(publishedProject.tasks.map((e) => e.owner).filter(Boolean))];
  function msg(m) {
    setNotice(m);
    setError('');
  }
  // The Export item of the project menu: when the server has a checkout of the project's repository, first a preview
  // of the files docs/export would get, with their diffs, and the save only after a confirmation; otherwise, or by
  // choice, the same files as a zip download.
  function downloadExport(id) {
    const link = document.createElement('a');
    link.href = '/api/project/export/zip?project=' + encodeURIComponent(id);
    link.download = id + '-export.zip';
    document.body.append(link);
    link.click();
    link.remove();
  }
  async function exportProject(id) {
    setBusy(true);
    try {
      const res = await api('/api/project/export/repository', { project_id: id, preview: true });
      if (res.preview) {
        setExportPlan({ ...res, project: id });
        return;
      }
      downloadExport(id);
      msg(t('{reason} The zip unpacks into docs/export.', { reason: res.reason }));
    } catch (e) {
      setError(e.message || String(e));
      setNotice('');
    } finally {
      setBusy(false);
    }
  }
  async function saveExport() {
    const plan = exportPlan;
    setBusy(true);
    try {
      const res = await api('/api/project/export/repository', { project_id: plan.project, fingerprint: plan.fingerprint });
      setExportPlan(null);
      msg(t('Exported to {directory}: {changed} of {count} files changed. Keep the directory out of git and hand it over as files.',
        { directory: res.directory, changed: res.changed.length, count: res.files }));
    } catch (e) {
      // The project changed after the preview (409): the window stays and shows the new preview at once, with a word
      // on why, so nothing is written that the owner has not seen.
      if (e.status === 409) {
        try {
          const fresh = await api('/api/project/export/repository', { project_id: plan.project, preview: true });
          if (fresh.preview) {
            setExportPlan({ ...fresh, project: plan.project, refreshed: true });
            return;
          }
        } catch {
          // the error of the save says enough
        }
      }
      setExportPlan(null);
      setError(e.message || String(e));
      setNotice('');
    } finally {
      setBusy(false);
    }
  }
  function fail(e) {
    setError(e.message || String(e));
    setNotice('');
  }
  useEffect(() => {
    if (notice) {
      const id = setTimeout(() => setNotice(''), 4200);
      return () => clearTimeout(id);
    }
  }, [notice]);
  const received = useRef(null);
  const [atlasRepo, setAtlasRepo] = useState(null);
  const [atlasBranches, setAtlasBranches] = useState([]);
  const [atlasBranch, setAtlasBranch] = useState('');
  const [atlasFiles, setAtlasFiles] = useState([]);
  const [atlasArtifacts, setAtlasArtifacts] = useState([]);
  const [atlasMemories, setAtlasMemories] = useState([]);
  const [atlasAnchors, setAtlasAnchors] = useState([]);
  const [atlasCommits, setAtlasCommits] = useState([]);
  const [atlasIndexing, setAtlasIndexing] = useState(false);
  const [atlasSearchOpen, setAtlasSearchOpen] = useState(false);
  const [atlasCodeRef, setAtlasCodeRef] = useState(null);
  // The code drawer belongs to the page it opened over: a move to another page or project (a link, a shortcut, Back)
  // closes it.
  useEffect(() => setAtlasCodeRef(null), [page, pid]);
  const [atlasOpenSlug, setAtlasOpenSlug] = useState(null);
  const [atlasTreePath, setAtlasTreePath] = useState(null);
  const [atlasGraphReq, setAtlasGraphReq] = useState(null);

  const atlasReqSeq = useRef(0);

  async function refreshAtlas(projectId = latestPid.current, branchOverride = undefined) {
    if (!projectId) return;
    const reqId = ++atlasReqSeq.current;
    const targetBranch = branchOverride !== undefined ? branchOverride : atlasBranch;
    try {
      const [repo, branches, fls, arts, mems, ancs, cms] = await Promise.all([
        atlasApi.getRepo(projectId, targetBranch),
        atlasApi.listBranches(projectId).catch(() => []),
        atlasApi.listFiles(projectId, { branch: targetBranch }),
        atlasApi.listArtifacts(projectId),
        atlasApi.listMemories(projectId),
        atlasApi.listAnchors(projectId).catch(() => []),
        atlasApi.listCommits(projectId, 25, targetBranch),
      ]);
      if (latestPid.current !== projectId || atlasReqSeq.current !== reqId) return;
      setAtlasRepo(repo);
      setAtlasBranches(Array.isArray(branches) ? branches : []);
      if (!targetBranch && (repo?.activeBranch || repo?.defaultBranch)) {
        setAtlasBranch(repo.activeBranch || repo.defaultBranch);
      }
      setAtlasFiles(fls || []);
      setAtlasArtifacts(arts || []);
      setAtlasMemories(mems || []);
      setAtlasAnchors(Array.isArray(ancs) ? ancs : []);
      setAtlasCommits(cms || []);
    } catch {
      // Atlas endpoints are optional during fallback states
    }
  }

  useEffect(() => {
    setAtlasOpenSlug(null);
    setAtlasTreePath(null);
    setAtlasBranch('');
    setAtlasBranches([]);
    if (pid) void refreshAtlas(pid, '');
  }, [pid]);
  // A note saved in a knowledge card (the task window, the element panel): the notes are read again, so the count of
  // Memory in the menu at the side follows at once. The memory page asks through onChanged.
  useEffect(() => memoryNoteSaved.receive(() => {
    const projectId = latestPid.current;
    if (!projectId) return;
    atlasApi.listMemories(projectId).then(
      (notes) => latestPid.current === projectId && setAtlasMemories(notes || []),
      () => {},
    );
  }), []);

  async function triggerAtlasReindex(branchToIndex = atlasBranch) {
    if (!pid) return;
    setAtlasIndexing(true);
    try {
      const res = await atlasApi.reindex(pid, branchToIndex);
      const effectiveBranch = res.report?.branch || branchToIndex;
      if (effectiveBranch && effectiveBranch !== atlasBranch) {
        setAtlasBranch(effectiveBranch);
      }
      await refreshAtlas(pid, effectiveBranch);
      const reused = res.report?.reusedBlobs ? ', ' + t('from the blob cache: {count}', { count: res.report.reusedBlobs }) : '';
      const mode = res.report?.sourceMode === 'git-tree' ? ' ' + t('(without a checkout)') : '';
      setNotice(
        t('Indexed the branch {branch}{mode}. Files: {files}, symbols: {symbols}{reused}.', {
          branch: effectiveBranch || 'HEAD', mode, files: res.repo?.fileCount ?? 0, symbols: res.repo?.symbolCount ?? 0, reused,
        }),
      );
    } catch (e) {
      fail(e);
    } finally {
      setAtlasIndexing(false);
    }
  }

  async function switchAtlasBranch(nextBranch) {
    setAtlasBranch(nextBranch);
    const info = atlasBranches.find((b) => b.name === nextBranch);
    if (info && (!info.indexed || info.stale)) {
      await triggerAtlasReindex(nextBranch);
    } else {
      await refreshAtlas(pid, nextBranch);
    }
  }

  const atlasDark =
    theme === 'dark' || (theme === 'system' && window.matchMedia?.('(prefers-color-scheme: dark)').matches);
  const atlasWikiCount = atlasFiles.filter((f) => f.language === 'markdown').length;

  async function reload(id = latestPid.current) {
    const data = await api('/api/state?' + stateQuery(id, received.current));
    if (latestPid.current !== id) return;
    if (
      !data.unchanged &&
      (!received.current || data.generation >= received.current.generation)
    ) {
      received.current = data;
      setSnapshot(data);
      // An address without a project opens the first one, on the page it asked for. A project that is gone gives way
      // to the first one, unless a draft of a new project is open: its project exists only once the draft is approved.
      const next = projectToOpen(data, id, entryDraftRef.current);
      if (next !== undefined) {
        if (id) switchProject(next, false);
        else openFirstProject(next);
      }
    }
  }

  useEffect(() => {
    if (!authReady || authRequired) return undefined;
    let active = true;
    async function poll() {
      try {
        if (active) await reload(pid);
      } catch (e) {
        if (active && e.status !== 401) fail(e);
      }
    }
    poll();
    const timer = setInterval(poll, 2300);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [pid, authReady, authRequired]);
  useEffect(() => {
    if (location.hash.startsWith('#reviewer=')) setAddress('replaceState', location.pathname + location.search);
  }, []);
  useEffect(() => {
    localStorage.setItem('theme', theme);
    const media = matchMedia('(prefers-color-scheme: dark)');
    function apply() {
      document.documentElement.dataset.theme =
        theme === 'system' ? (media.matches ? 'dark' : 'light') : theme;
    }
    apply();
    media.addEventListener('change', apply);
    return () => media.removeEventListener('change', apply);
  }, [theme]);
  useEffect(() => {
    // Back and forward: a move of the hash alone stays in the page (the System view follows the hash itself), a step
    // between pages of the same project without parameters only changes the page, and anything else rehydrates the
    // deep link, which also works in a fresh tab.
    const restoreLocation = () => {
      const step = popstateAction(shownSearch, location.search, PAGE_KEYS);
      shownSearch = location.search;
      if (step.action === 'page') {
        setPage(step.page);
        setPageParams({});
      } else if (step.action === 'reload') location.reload();
    };
    window.addEventListener('popstate', restoreLocation);
    return () => window.removeEventListener('popstate', restoreLocation);
  }, []);
  // The agent panel sits beside the page and its windows.
  const [agentOpen, setAgentOpen] = useState(false);
  // Goes to a page with its parameters (params of pageProps), as a new entry of the browser's history when the
  // address changes. The address and the params come from pageTarget (src/shell/pages.mjs), so the page gets what a
  // reload of that address gives. The System keeps its place in the hash (goToSystem).
  function navigate(p, params = {}) {
    const target = pageTarget(p, pid, params);
    if (location.pathname + location.search !== target.address) setAddress('pushState', target.address);
    setPage(p);
    setPageParams(target.params);
    setMenu(false);
    setError('');
  }
  // address, when given, is the page of that project to open (openTask of a task there, openProject, a draft on its
  // System's Proposals); without it the project opens on its System. It is a new entry of the browser's history when
  // remember is true, so Back returns to the page left; remember false writes it over an address that named no project.
  function switchProject(id, remember = true, address = null) {
    latestPid.current = id;
    setPid(id);
    setMenu(false);
    setPage('system');
    setPageParams({});
    setScope('project');
    setOwner('');
    setModal('');
    setAddress(remember ? 'pushState' : 'replaceState', address || (id ? '/?' + new URLSearchParams({ project: id, page: 'system' }) : '/'));
  }
  // The address named no project: the first one opens on the page, with the parameters and the place of the System the
  // address asked for.
  function openFirstProject(id) {
    latestPid.current = id;
    setPid(id);
    const asked = [...new URLSearchParams(location.search)].filter(([key]) => key !== 'project' && key !== 'page');
    setAddress('replaceState', '/?' + new URLSearchParams([['project', id], ['page', page], ...asked]) + location.hash);
  }
  // A draft opens over the System, on its Proposals page, where it is decided, as one new entry of the browser's
  // history (goToSystem), in another project too: the System of that project with the place in its hash. remember
  // false: the address that led here named no project, so the project of the draft takes its place in the history of
  // the browser.
  function showDraftInSystem(projectId, id, remember = true) {
    setModal('');
    setMenu(false);
    showSystemDraft(projectId, id);
    if (projectId !== pid) {
      switchProject(projectId, remember, systemAddress(projectId, 'proposals'));
      window.dispatchEvent(new HashChangeEvent('hashchange'));
      return;
    }
    goToSystem('proposals');
  }
  // Goes to a place of the System by its route (systemStep, src/shell/pages.mjs). From another page it writes the
  // System's address with the place in its hash at once, as one new entry of the browser's history, so the first Back
  // returns to the page left; pushState moves no listener of the hash, so the System's menu at the side is told of
  // the move as the browser tells it of a move of the hash. On the System only the hash moves, a new entry as the
  // System's own menu makes.
  function goToSystem(route) {
    const step = systemStep(page, location.hash, pid, route);
    setError('');
    if (!step) return;
    if (step.hash !== undefined) {
      location.hash = step.hash;
      return;
    }
    setAddress('pushState', step.push);
    window.dispatchEvent(new HashChangeEvent('hashchange'));
    setPage('system');
    setPageParams({});
  }
  // People, agent connections and tasks are saved on the server; each request reloads the page state.
  const me = snapshot?.me || LOCAL_REVIEWER,
    members = snapshot?.members || EMPTY_LIST;
  function openTask(task) {
    setTaskDetail(task);
    setOpenModal('task');
  }
  // openTask of pageProps: the task window of a task by its ID, in another project when one is given. The app
  // switches to that project first, stays on the page (a workspace page keeps its parameters too) and opens the
  // window once the project's tasks arrive. The switch is a new entry of the browser's history: Back returns to the
  // page in the project left.
  function openTaskById(taskId, projectId = pid) {
    if (projectId && projectId !== pid) {
      const keep = page;
      const target = taskProjectTarget(keep, projectId, pageParams);
      switchProject(projectId, true, target.address);
      setPage(keep);
      setPageParams(target.params);
      entryTask.current = taskId;
      return;
    }
    const task = publishedProject.tasks.find((item) => item.id === taskId);
    if (task) openTask(task);
    else msg(t('The task shows up after the project refreshes.'));
  }
  // The open task is part of the address too (?task=), and goes from it when the window closes.
  useEffect(() => {
    const address = new URL(location.href);
    const open = modal === 'task' && taskDetail ? taskDetail.id : null;
    if ((address.searchParams.get('task') || null) === open) return;
    if (open) address.searchParams.set('task', open);
    else address.searchParams.delete('task');
    setAddress('replaceState', address);
  }, [modal, taskDetail?.id]);
  const entryTask = useRef(query.get('task'));
  useEffect(() => {
    if (!entryTask.current || snapshot?.project?.id !== pid) return;
    const id = entryTask.current;
    const task = snapshot.project.tasks.find((item) => item.id === id);
    entryTask.current = null;
    if (task) openTask(task);
    else setError(t('The task {id} is not in the project {name}. It may have been deleted, or the link names another project.', { id, name: snapshot.project.name }));
  }, [snapshot, pid]);
  // A link to a draft: the draft opens in the Proposals of its own project, also when it is decided already.
  const entryDraftRef = useRef(entryDraft);
  useEffect(() => {
    if (!entryDraftRef.current || !snapshot?.proposals) return;
    const id = entryDraftRef.current;
    entryDraftRef.current = null;
    const found = snapshot.proposals.find((p) => p.id === id);
    if (found) showDraftInSystem(found.project_id, id, Boolean(pid));
    else {
      // The preview the link started would show only "not found" on every page of the System, also after a reload.
      dropSystemDraft(id);
      setError(t('The draft {id} is in no project. It may belong to a deleted project, or the link is cut short.', { id }));
    }
  }, [snapshot]);
  // What waits for the owner in every project, read again whenever anything in the app changes.
  const [inbox, setInbox] = useState(null);
  useEffect(() => {
    if (!snapshot) return undefined;
    let current = true;
    api('/api/inbox').then((data) => current && setInbox(data), () => {});
    return () => {
      current = false;
    };
  }, [snapshot?.generation]);
  function openInboxItem(item) {
    if (item.kind === 'draft') {
      showDraftInSystem(item.project_id, item.id);
      return;
    }
    const target = item.kind === 'question' ? 'work' : 'board';
    if (item.project_id !== pid) {
      // Another project loads with the page; the address says where to go and which task to open.
      const q = new URLSearchParams({ project: item.project_id, page: target });
      if (item.task_id) q.set('task', item.task_id);
      setAddress('pushState', '/?' + q);
      location.reload();
      return;
    }
    navigate(target);
    const task = item.task_id && publishedProject.tasks.find((each) => each.id === item.task_id);
    if (task) openTask(task);
  }
  // The inbox page decides in place, in the project the item belongs to: the body names the project, and the
  // app refreshes itself and the inbox after the change.
  function inboxRequest(path, body) {
    return run(async () => {
      await api(path, body);
      await reload();
      return true;
    });
  }
  // A change of the team's data. onRefusal(error), when given, may show a refusal where the person is (a dialog's
  // own line: the alert would sit behind its backdrop) and answer true; else the alert shows it.
  function teamRequest(path, body, { onRefusal } = {}) {
    return run(async () => {
      const res = await api(path, body);
      await reload();
      return res;
    }, onRefusal);
  }
  // Several changes of tasks in order, as the Tasks page's bulk actions and its Undo send them. A change of the task
  // the change before changed that names no version of its own goes to the version that change made (chainVersion).
  // The first refusal stops the rest and shows as any refusal does. The answer is {answers, refused}: the answers of
  // the changes that went through, in order, and the refused one ({index, error}) or null, so the page can say what
  // was applied and undo it.
  function teamRequestAll(path, bodies) {
    return run(async () => {
      const answers = [];
      try {
        for (const [index, body] of bodies.entries()) {
          answers.push(await api(path, chainVersion(body, bodies[index - 1], answers[index - 1])));
        }
        return { answers, refused: null };
      } catch (error) {
        fail(error);
        return { answers, refused: { index: answers.length, error } };
      } finally {
        await reload();
      }
    });
  }
  // Agents' questions: the owner answers them here or turns an answer into a draft assumption.
  const questionProps = {
    project: publishedProject,
    members,
    busy,
    request: (body) => teamRequest('/api/question', { project_id: pid, ...body }),
    onFocusElement: openElement,
    onProposal: (id) => showDraftInSystem(pid, id),
  };
  const ownerQuestions = openQuestions(publishedProject.questions);
  async function run(fn, onRefusal) {
    setError('');
    setBusy(true);
    try {
      return await fn();
    } catch (e) {
      if (!onRefusal?.(e)) fail(e);
    } finally {
      setBusy(false);
    }
  }
  function confirmDeleteProject() {
    if (busy || !deleteTarget) return;
    const { id, name, revision } = deleteTarget;
    run(async () => {
      try {
        if (deleteTyped !== name) return;
        await api('/api/project/delete', { project_id: id, confirmed_name: deleteTyped, expected_revision: revision });
      } catch (e) {
        if (e.status !== 404 && e.status !== 409) throw e;
        setModal('');
        await reload();
        setError(e.status === 404 ? t('This project was already deleted.')
          : t('The project changed after the confirmation opened. Check the changes and delete the project again.'));
        return;
      }
      setModal('');
      msg(t('Deleted the project “{name}”.', { name }));
      await reload();
    });
  }
  // A new project starts with an empty System: the person who creates it approves its first revision at once.
  // Agents then write its model of services (put_units) as drafts.
  function createProject(e) {
    e.preventDefault();
    const name = newName.trim();
    if (!name || busy) return;
    const id = projectId(name, new Set(projects.map((p) => p.id)));
    run(async () => {
      const p = await api('/api/propose', {
        project_id: id,
        base_revision: 0,
        project_name: name,
        reason: t('New project “{name}”', { name }),
        operations: [{ op: 'add', kind: 'node', id: 'system', values: { label: 'System', type: 'group', x: 0, y: 0 } }],
      });
      await api('/api/decision', { id: p.id, version: p.version, action: 'approve', feedback: '' });
      setNewName('');
      setModal('');
      switchProject(id);
      await reload(id);
      msg(t('Created the project “{name}”.', { name }));
    });
  }
  // The demo agent without a chat writes a draft of the map; it opens on the System's Proposals.
  function plan(e) {
    e.preventDefault();
    run(async () => {
      const p = await api('/api/plan', {
        provider,
        project_id: pid,
        base_revision: publishedProject.revision,
        prompt,
        selected: null,
        parent_id: null,
      });
      setPrompt('');
      await reload(pid);
      showDraftInSystem(p.project_id, p.id);
    });
  }
  function openAgent() {
    setAgentOpen(true);
    if (!AGENT_PAGES.includes(page)) navigate('system');
  }
  const visibleTasks = publishedProject.tasks.filter((task) => !owner || task.owner === owner);
  const setOpenModal = (m) => {
    setMenu(false);
    setModal(m);
    setError('');
  };
  // The task window docks beside the agent panel (no modal: the page around it stays usable).
  const windowDocked = modal === 'task' && agentOpen;
  const activeDrafts = (snapshot?.proposals || []).filter((p) => ['pending', 'changes_requested'].includes(p.status));
  // The shell (src/shell): the command menu, the keyboard shortcuts and their help, and the menu at the side.
  const [shellDialog, setShellDialog] = useState('');
  const [atlasSearchQuery, setAtlasSearchQuery] = useState('');
  // openPage of pageProps and of the shell: goes to a page with its parameters. The task window closes first, so it
  // never stays open over another page (its ?task= leaves the address with it).
  function openPage(key, params = {}) {
    if (key === 'atlas-artifacts') setAtlasOpenSlug(null);
    if (modal === 'task') setModal('');
    navigate(key, params);
  }
  // A place of the System by its route (proposals, history, assumptions, the address of an element): the System page
  // with that hash, as the System's own menu and its shortcuts open it (goToSystem). The task window closes first.
  function openSystem(route) {
    if (modal === 'task') setModal('');
    setMenu(false);
    goToSystem(route);
  }
  // openElement of pageProps, of the task window and of the questions: the element a pin, a question or a note names,
  // at its place in the System (elementRoute, src/shell/pages.mjs): an element of the System, by its address or as
  // unit:<address>, on its own page, an assumption of the project on the Assumptions page, any other element of the
  // map with the product functions. An element the map does not hold leaves a message and nothing else. The task
  // window closes first; the page or the task window left keeps its entry in the browser's history, so the first Back
  // returns to it (goToSystem).
  function openElement(elementId) {
    if (!elementId) return;
    const route = elementRoute(publishedProject, elementId);
    if (route === null) {
      msg(t('This element is not on the current map.'));
      return;
    }
    setModal('');
    setMenu(false);
    goToSystem(route);
  }
  // What the panel of the System shows about an element or an assumption of the project beside its own fields, as
  // the panel of the old map did: its anchors in the code, once a repository is bound, and what the next agent will
  // get about it. Only an element of the published map has them (a model outside the map, or an element only a draft
  // adds, has none). kind is 'element' or 'rule'.
  function elementExtras(id, kind) {
    const onMap = publishedProject.nodes.some((node) => node.id === id) || publishedProject.edges.some((edge) => edge.id === id);
    if (!onMap) return null;
    return (
      <>
        {atlasRepo?.rootPath && (
          <ElementCodeAnchors projectId={pid} targetType={kind} targetId={id} anchors={atlasAnchors}
            onChanged={() => refreshAtlas(pid)} onOpenCode={(ref) => setAtlasCodeRef(ref)} />
        )}
        <ElementKnowledge project={publishedProject} element={{ id }} />
      </>
    );
  }
  // openProject of pageProps: that page of another project (its overview by default) with its parameters, as a new
  // entry of the browser's history, so Back returns to where the user was. The current project is openPage; a
  // project the workspace does not have is left alone.
  function openProject(projectId, key = 'overview', params = {}) {
    if (projectId === pid) {
      openPage(key, params);
      return;
    }
    if (!projectId || !projects.some((item) => item.id === projectId)) return;
    const target = pageTarget(key, projectId, params);
    if (key === 'atlas-artifacts') setAtlasOpenSlug(null);
    switchProject(projectId, true, target.address);
    setPage(key);
    setPageParams(target.params);
  }
  function openNewTask(opts = {}) {
    if (emptyWorkspace || !publishedProject) return;
    setNewTaskOpts({ status: opts.status || 'todo', values: opts.values || {} });
    setOpenModal('new-task');
  }
  // The props every page receives. The pages are built against this list: change it only together with them.
  const pageProps = {
    snapshot,
    project: publishedProject,
    projects,
    members,
    me,
    pid,
    request: (body) => teamRequest('/api/task', { project_id: pid, ...body }),
    teamRequest,
    navigate: openPage,
    openPage,
    openTask: openTaskById,
    openElement,
    openProject,
    // The app's own window for a new project; a page never builds a second one.
    newProject: () => setOpenModal('new'),
    busy,
    params: pageParams,
  };
  const shellActions = {
    navigate: openPage,
    openSystem,
    switchProject,
    openTask,
    newTask: () => openNewTask(),
    setTheme,
    openMcp: () => setOpenModal('mcp'),
    // Ctrl+\ and the menu's own button fold the menu to its icons. Below 900 px the menu is an overlay (web/style.css)
    // that never shows the folded rail, so there they open and close the overlay, as its button in the page does.
    toggleSidebar: () => {
      if (!matchMedia('(max-width: 900px)').matches) setCompact((value) => !value);
      else if (menu) {
        setMenu(false);
        menuOpener.current?.focus();
      } else {
        menuOpener.current = document.activeElement;
        setMenu(true);
      }
    },
    // The search lies over the page, not in the top layer: the task window closes so it does not cover it.
    searchKnowledge: (text) => {
      if (modal === 'task') setModal('');
      setAtlasSearchQuery(text);
      setAtlasSearchOpen(true);
    },
    // The command menu's Copy task ID and Copy link: the message line says so; a browser that does not let the app
    // write to the clipboard (an address without HTTPS) gets the text in the error line, to copy by hand.
    copy: async (text, message) => {
      try {
        await navigator.clipboard.writeText(text);
        msg(message);
      } catch {
        setError(t('The browser did not let the app copy it. Copy it from here: {text}', { text }));
      }
    },
  };
  // Everything the app renders reads pageProps with usePage() (src/shell/PageContext.jsx): the pages, the task
  // window and the other windows, the System's panel.
  if (!authReady) {
    return (
      <div className="auth-screen">
        <div className="loading">
          <LoaderCircle size={22} /> {t('Loading…')}
        </div>
      </div>
    );
  }
  if (authRequired && authConfig?.needs_setup) {
    return (
      <SetupWizard
        config={authConfig}
        initialError={authError}
        onComplete={async () => {
          setInviteToken('');
          setAuthError('');
          received.current = null;
          await loadAuth();
        }}
      />
    );
  }
  if (authRequired) {
    return (
      <LoginPage
        config={authConfig}
        inviteToken={inviteToken}
        initialError={authError}
        onAuthenticated={async () => {
          setInviteToken('');
          setAuthError('');
          received.current = null;
          await loadAuth();
        }}
      />
    );
  }
  const userRoleSubtitle = authConfig?.enabled && authMe?.principal
    ? [
        authMe.principal.global_role || authMe.principal.tenant_role,
        authConfig.multitenant ? authMe.principal.tenant_name : '',
      ].filter(Boolean).join(' · ')
    : (isLocalReviewer(me) ? t('Give your name') : t('Owner of the map'));
  return (
    <PageProvider value={pageProps}>
    <div className={'app ' + (compact ? 'rail-compact ' : '') + (agentOpen ? 'agent-open ' : '')}>
      <Sidebar
        page={page}
        compact={compact}
        mobileOpen={menu}
        emptyWorkspace={emptyWorkspace}
        projectName={publishedProject.name}
        showTriage={Boolean(publishedProject.board?.triage) || publishedProject.tasks.some((task) => task.status === 'triage')}
        counts={{
          inbox: inbox?.counts?.[pid],
          // The Tasks page opens on the Active tab, so the count is that tab's.
          board: tabCount(publishedProject.tasks, defaultState().tab),
          triage: publishedProject.tasks.filter((task) => task.status === 'triage').length,
          work: waitingTotal(publishedProject, me),
          'atlas-wiki': atlasWikiCount,
          'atlas-memory': atlasMemories.length,
          'atlas-artifacts': atlasArtifacts.length,
          'atlas-tree': atlasFiles.length,
        }}
        projectSwitcher={
          <ProjectSwitcher
            projects={projects}
            current={pid}
            waiting={inbox?.counts}
            onSwitch={switchProject}
            onNew={() => setOpenModal('new')}
            onSettings={() => navigate('settings', { section: 'project' })}
            multitenant={Boolean(authConfig?.enabled && authConfig?.multitenant)}
            tenants={authMe?.user?.tenants || []}
            tenantTree={tenantTree}
            currentTenantId={authMe?.principal?.tenant_id || ''}
            currentTenantName={authMe?.principal?.tenant_name || ''}
            isSuperAdmin={Boolean(authMe?.principal?.is_super_admin)}
            onSwitchTenant={(tid) => handleSwitchTenant(tid, null)}
            onSelectTenantProject={(tid, projId) => handleSwitchTenant(tid, projId)}
            onManageTenants={() => navigate('settings', { section: 'tenants' })}
            onOpenMenu={() => {
              if (authConfig?.enabled && authConfig?.multitenant) void refreshTenantTree();
            }}
          />
        }
        systemNav={!emptyWorkspace && pid && (
          <SystemNav pid={pid} tasks={publishedProject.tasks} questions={publishedProject.questions} members={members} me={me}
            active={page === 'system'} onOpen={openSystem} />
        )}
        userMenu={<UserMenu name={me} initials={initials(me)}
          role={userRoleSubtitle}
          authEnabled={Boolean(authConfig?.enabled)}
          multitenant={Boolean(authConfig?.multitenant)}
          tenants={authMe?.user?.tenants || []}
          currentTenantId={authMe?.principal?.tenant_id || ''}
          onSettings={() => navigate('settings', { section: 'preferences' })}
          onProfile={() => navigate('settings', { section: 'members' })}
          onAccess={() => navigate('settings', { section: authMe?.principal?.can_admin ? 'users' : 'audit' })}
          onSwitchTenant={handleSwitchTenant}
          onLogout={handleLogout} />}
        onNavigate={openPage}
        onToggleCompact={shellActions.toggleSidebar}
        onCommands={() => setShellDialog('commands')}
        onNewTask={shellActions.newTask}
        onMcp={shellActions.openMcp}
      />
      {menu && <button className="mobile-shade" onClick={() => setMenu(false)} aria-label={t('Close the menu')} />}
      <div className={'shell' + (ATLAS_PAGES.includes(page) || page === 'settings' || (page === 'system' && systemMap) ? ' atlas-fullbleed' : '')}>
        {/* An empty workspace on the System shows the way to the first project in place of the page and its bar. */}
        {!(emptyWorkspace && page === 'system') && (
          <div className="topbar">
            <div className="breadcrumbbar">
              {toggleNav}
              <nav className="crumb" aria-label={t('Where you are')}>
                <Layers size={15} aria-hidden="true" /> <span className="crumb-root">{t('Workspace')}</span>{' '}
                <ChevronRight size={13} aria-hidden="true" className="crumb-root" />
                {pageOf(page)?.scope !== 'workspace' && (
                  <>
                    <span className="crumb-project">{publishedProject.name}</span>
                    {publishedProject.revision > 0 && (
                      <ProjectMenu name={publishedProject.name} disabled={busy}
                        onSettings={() => navigate('settings', { section: 'project' })}
                        onExport={() => exportProject(publishedProject.id)}
                        onDelete={() => {
                          setDeleteTarget({ id: publishedProject.id, name: publishedProject.name, revision: publishedProject.revision });
                          setDeleteTyped('');
                          setOpenModal('delete-project');
                        }} />
                    )}
                    <ChevronRight size={13} aria-hidden="true" />
                  </>
                )}
                <h1 className="crumb-page">{pageTitle(page)}</h1>
              </nav>
            </div>
            <div className="topbar-search">
              <button
                type="button"
                className="sh-topbar-search"
                onClick={() => setShellDialog('commands')}
                title={t('Command menu')}
                aria-label={t('Search…')}
              >
                <span><Search size={14} aria-hidden="true" /> <span>{t('Search…')}</span></span>
                <Keys keys={ACTION_KEYS.commands} />
              </button>
            </div>
            <div className="boardtools">
              {ATLAS_PAGES.includes(page) && atlasRepo?.rootPath && (
                <>
                  {atlasBranches.length > 0 && (
                    <label
                      style={{ display: 'inline-flex', alignItems: 'center', gap: 5, fontSize: 12 }}
                      title={t('Switch the branch of the context (indexing leaves the working tree as it is)')}
                    >
                      <GitBranch size={13} style={{ color: 'var(--dim)' }} />
                      <select
                        className="at-input"
                        style={{ height: 28, fontFamily: 'IBM Plex Mono, monospace', fontSize: 11.5, maxWidth: 210 }}
                        value={atlasBranch || atlasRepo.activeBranch || atlasRepo.defaultBranch || ''}
                        disabled={atlasIndexing}
                        onChange={(e) => void switchAtlasBranch(e.target.value)}
                      >
                        {atlasBranches.map((b) => (
                          <option key={b.name} value={b.name}>
                            {b.name}
                            {b.isCurrent ? ' *' : ''}
                            {b.indexed ? (b.stale ? ' ↻' : ' ●') : ' ○'}
                          </option>
                        ))}
                      </select>
                    </label>
                  )}
                  <button
                    type="button"
                    className="at-btn"
                    disabled={atlasIndexing}
                    onClick={() => void triggerAtlasReindex()}
                    title={t('Index the branch {branch} ({path})', { branch: atlasBranch || 'HEAD', path: atlasRepo.rootPath })}
                  >
                    <RefreshCw size={12} className={atlasIndexing ? 'spin' : ''} />{' '}
                    {atlasIndexing
                      ? t('Indexing…')
                      : atlasRepo.lastIndexedSha
                        ? atlasRepo.lastIndexedSha.slice(0, 7)
                        : t('Index')}
                  </button>
                </>
              )}
              <InboxMenu inbox={inbox} current={pid} onOpen={openInboxItem} />
              {!agentOpen && (
                <Btn icon={Sparkles} className="primary small agentbutton" onClick={openAgent} aria-label={t('Assistant')} title={t('Assistant')}>
                  <span className="btn-label">{t('Assistant')}</span>
                </Btn>
              )}
            </div>
          </div>
        )}
        <main>
          {error && (
            <div className="alert" role="alert">
              {error}
              <button onClick={() => setError('')} aria-label={t('Close the message')}>
                <X size={15} />
              </button>
            </div>
          )}
          {/* Under a modal window the message shows in the window (its own line, below), which hides the page. */}
          {notice && (!modal || windowDocked) && (
            <div className="toast" role="status">
              <Check size={16} />
              {notice}
            </div>
          )}
          <ErrorBoundary resetKey={pid + ' ' + page}>
          {!snapshot || (!pid && !emptyWorkspace) ? (
            <div className="loading">
              <LoaderCircle size={22} /> {t('Loading the project…')}
            </div>
          ) : (
            <>
              {page === 'system' && emptyWorkspace && (
                <section className="projects-empty">
                  <div className="projects-empty-navigation">{toggleNav}</div>
                  <h1>{t('No projects')}</h1>
                  <Btn className="primary" icon={Plus} onClick={() => setOpenModal('new')}>{t('New project')}</Btn>
                </section>
              )}
              {/* Every page under a key of its project (pageIdentity): another project starts the page fresh, so its
                  open forms and pending saves do not carry over. */}
              <React.Fragment key={pageIdentity(page, pid)}>
              {page === 'system' && !emptyWorkspace && (
                <SystemSection onMode={setSystemMap} mapProps={pageProps} systemProps={{
                  pid, project: publishedProject, tasks: publishedProject.tasks, questions: publishedProject.questions,
                  members, me, busy, onOpenTask: (task) => openTask(task), onNavigate: openPage, elementExtras,
                  onCreateTask: async (body) =>
                    Boolean(await teamRequest('/api/task', { project_id: pid, action: 'create', ...body })) }} />
              )}
              {page === 'inbox' && (
                <InboxPage inbox={inbox} current={pid} busy={busy} request={inboxRequest} onOpen={openInboxItem} />
              )}
              {/* Pages with a module of their own: each gets pageProps. */}
              {page === 'my' && <MyTasksPage {...pageProps} />}
              {page === 'projects' && <ProjectsPage {...pageProps} />}
              {page === 'overview' && <ProjectOverview {...pageProps} />}
              {page === 'triage' && <TriagePage {...pageProps} />}
              {page === 'cycles' && <CyclesPage {...pageProps} />}
              {page === 'kb' && <WikiPage {...pageProps} />}
              {page === 'board' && (
                <section className="listboard">
                  <TaskBoard {...pageProps} tasks={publishedProject.tasks} project={publishedProject} members={members} me={me}
                    busy={busy} onOpen={(task) => openTask(task)} onNewTask={openNewTask} pulls={pulls}
                    request={(body) => teamRequest('/api/task', { project_id: pid, ...body })}
                    requestAll={(bodies) => teamRequestAll('/api/task', bodies.map((body) => ({ project_id: pid, ...body })))} />
                </section>
              )}
              {(page === 'work' || page === 'deps') && (
                <section className="listboard">
                  <div className="listbar">
                    <h2>{page === 'work' ? t('Team tasks') : t('Prerequisites')}</h2>
                    <select
                      aria-label={t('Filter by assignee')}
                      value={owner}
                      onChange={(e) => setOwner(e.target.value)}
                    >
                      <option value="">{t('All assignees')}</option>
                      {names.map((n) => (
                        <option key={n}>{n}</option>
                      ))}
                    </select>
                  </div>
                  {page === 'work' ? (
                    <WorkBoard
                      tasks={visibleTasks}
                      members={members}
                      me={me}
                      total={publishedProject.tasks.length}
                      drafts={
                        activeDrafts.filter(
                          (p) => p.project_id === pid && p.status === 'pending' && p.source !== 'ui' && !isLocalReviewer(p.author),
                        ).length
                      }
                      onDrafts={() => openSystem('proposals')}
                      inbox={<QuestionList questions={ownerQuestions} {...questionProps} />}
                      inboxCount={ownerQuestions.length}
                      onOpen={(task) => openTask(task)}
                    />
                  ) : (
                    <TaskGraph
                      tasks={visibleTasks}
                      allTasks={publishedProject.tasks}
                      members={members}
                      onOpen={(task) => openTask(task)}
                    />
                  )}
                  {!visibleTasks.length && <p className="muted">{t('No matching tasks.')}</p>}
                </section>
              )}
              {page === 'settings' && snapshot && (
                <SettingsPage
                  section={pageParams.section || ''}
                  onSelectSection={(sec) => navigate('settings', { section: sec })}
                  authMe={authMe}
                  authConfig={authConfig}
                  projects={projects}
                  project={publishedProject}
                  pid={pid}
                  emptyWorkspace={emptyWorkspace}
                  members={members}
                  me={me}
                  snapshot={snapshot}
                  busy={busy}
                  theme={theme}
                  onTheme={setTheme}
                  api={api}
                  teamRequest={teamRequest}
                  onSwitchTenant={handleSwitchTenant}
                  onRefreshAuth={loadAuth}
                  onDeleteProject={() => {
                    setDeleteTarget({ id: publishedProject.id, name: publishedProject.name, revision: publishedProject.revision });
                    setDeleteTyped('');
                    setOpenModal('delete-project');
                  }}
                />
              )}
              {page === 'atlas-artifacts' && (
                <ArtifactsView
                  projectId={pid}
                  artifacts={atlasArtifacts}
                  dark={atlasDark}
                  openSlug={atlasOpenSlug}
                  setOpenSlug={setAtlasOpenSlug}
                  onOpenCode={(ref) => setAtlasCodeRef(ref)}
                  onGenerateGraph={(mode) => {
                    setAtlasGraphReq({ mode, prefix: '', nonce: Date.now() });
                    navigate('atlas-graphs');
                  }}
                />
              )}
              {page === 'atlas-wiki' &&
                (!atlasRepo?.rootPath ? (
                  <RepoBindBanner projectId={pid} projectName={publishedProject.name} onBound={() => refreshAtlas(pid, '')} />
                ) : (
                  <WikiView
                    projectId={pid}
                    branch={atlasBranch}
                    files={atlasFiles}
                    dark={atlasDark}
                    onOpenCode={(ref) => setAtlasCodeRef(ref)}
                  />
                ))}
              {page === 'atlas-tree' &&
                (!atlasRepo?.rootPath ? (
                  <RepoBindBanner projectId={pid} projectName={publishedProject.name} onBound={() => refreshAtlas(pid, '')} />
                ) : (
                  <CodeTreeView
                    projectId={pid}
                    branch={atlasBranch}
                    files={atlasFiles}
                    initialPath={atlasTreePath}
                    onOpenGraphForDir={(dirPrefix, mode) => {
                      setAtlasGraphReq({ mode, prefix: dirPrefix, nonce: Date.now() });
                      navigate('atlas-graphs');
                    }}
                    onOpenCallGraph={(sym) => {
                      setAtlasGraphReq({ mode: 'calls', symbol: sym, prefix: '', nonce: Date.now() });
                      navigate('atlas-graphs');
                    }}
                  />
                ))}
              {page === 'atlas-graphs' &&
                (!atlasRepo?.rootPath ? (
                  <RepoBindBanner projectId={pid} projectName={publishedProject.name} onBound={() => refreshAtlas(pid, '')} />
                ) : (
                  <GraphsSearchView
                    projectId={pid}
                    branch={atlasBranch}
                    branches={atlasBranches}
                    mapElements={publishedProject.nodes || []}
                    anchors={atlasAnchors}
                    dark={atlasDark}
                    initialGraphReq={atlasGraphReq}
                    onOpenCode={(ref) => setAtlasCodeRef(ref)}
                    onAnchorsChanged={() => refreshAtlas(pid)}
                    onSavedArtifact={async (slug) => {
                      await refreshAtlas(pid);
                      setAtlasOpenSlug(slug);
                      navigate('atlas-artifacts');
                      setNotice(t('Saved the artifact “{slug}”.', { slug }));
                    }}
                  />
                ))}
              {page === 'atlas-memory' && (
                <MemoryView
                  params={pageParams}
                  projectId={pid}
                  memories={atlasMemories}
                  onChanged={() => refreshAtlas(pid)}
                  onOpenCode={(ref) => setAtlasCodeRef(ref)}
                />
              )}
              {page === 'atlas-commits' &&
                (!atlasRepo?.rootPath ? (
                  <RepoBindBanner projectId={pid} projectName={publishedProject.name} onBound={() => refreshAtlas(pid, '')} />
                ) : (
                  <CommitsView
                    commits={atlasCommits}
                    onOpenFileInTree={(fp) => {
                      setAtlasTreePath(fp);
                      navigate('atlas-tree');
                    }}
                  />
                ))}
              </React.Fragment>
            </>
          )}
          </ErrorBoundary>
        </main>
      </div>
      <CommandShell dialog={shellDialog} onDialog={setShellDialog} page={page} theme={theme} projects={projects} currentProject={pid}
        tasks={publishedProject.tasks} repositoryBound={Boolean(atlasRepo?.rootPath)} actions={shellActions}
        taskWindow={modal === 'task' && taskDetail ? taskDetail.id : null} />
      <GlobalSearchModal
        open={atlasSearchOpen}
        query={atlasSearchQuery}
        projectId={pid}
        branch={atlasBranch}
        onClose={() => setAtlasSearchOpen(false)}
        onSelectHit={(hit) => {
          // Where each kind of hit leads is hitTarget's (src/atlas/searchHits.mjs, tested for every kind the server
          // emits): a page of the app with its parameters, or the code drawer.
          const target = hitTarget(hit);
          if (!target) return;
          if (target.code) {
            setAtlasCodeRef(target.code);
            return;
          }
          if (target.artifact) setAtlasOpenSlug(target.artifact);
          if (target.path) setAtlasTreePath(target.path);
          navigate(target.page, target.params);
        }}
      />
      <CodeSliceDrawer
        projectId={pid}
        branch={atlasBranch}
        codeRef={atlasCodeRef}
        onClose={() => setAtlasCodeRef(null)}
        onSelectCodeRef={(ref) => setAtlasCodeRef(ref)}
        onOpenCallGraph={(sym) => {
          setAtlasGraphReq({ mode: 'calls', symbol: sym, prefix: '', nonce: Date.now() });
          navigate('atlas-graphs');
        }}
      />
      {AGENT_PAGES.includes(page) && agentOpen && (
        <AgentPanel
          provider={provider}
          setProvider={setProvider}
          providers={snapshot?.providers || [DEMO_AGENTS[0]]}
          scope={scope}
          setScope={setScope}
          project={publishedProject}
          item={null}
          task={modal === 'task' ? taskDetail : null}
          prompt={prompt}
          setPrompt={setPrompt}
          pending={busy}
          onSubmit={plan}
          onClose={() => setAgentOpen(false)}
          onSelectDefault={() => {}}
          review={null}
          onReview={() => {}}
          onConfigure={() => navigate('settings', { section: 'agents' })}
          onChanged={() => reload(pid).catch(() => {})}
          onOpenDraft={(id) => showDraftInSystem(pid, id)}
          onOpenTask={(id) => {
            const task = publishedProject.tasks.find((item) => item.id === id);
            if (task) openTask(task);
            else msg(t('The task shows up after the project refreshes.'));
          }}
        />
      )}
      {exportPlan && (
        <Modal title={t('Export to the repository')} onClose={() => setExportPlan(null)}>
          <ExportPreview plan={exportPlan} busy={busy} onSave={saveExport}
            onDownload={() => { downloadExport(exportPlan.project); setExportPlan(null); }} onCancel={() => setExportPlan(null)} />
        </Modal>
      )}
      {modal && (
        <Modal
          key={windowDocked ? 'docked' : 'modal'}
          docked={windowDocked}
          wide={modal === 'task'}
          dialog={modal === 'task' ? 'task' : modal === 'new-task' ? 'new-task' : undefined}
          header={
            modal === 'task' && taskDetail ? (() => {
              const liveTask = publishedProject.tasks.find((item) => item.id === taskDetail.id) || taskDetail;
              const parentTask = liveTask.parent ? publishedProject.tasks.find((item) => item.id === liveTask.parent) : null;
              return (
                <div className="taskmodal-crumb">
                  <span>{publishedProject.name}</span>
                  {parentTask && (
                    <>
                      <span className="sep">/</span>
                      <button type="button" className="textbtn" onClick={() => openTask(parentTask)}>
                        {parentTask.label || parentTask.id}
                      </button>
                    </>
                  )}
                  <span className="sep">/</span>
                  <code>{liveTask.id}</code>
                </div>
              );
            })() : null
          }
          actions={
            modal === 'task' &&
            !agentOpen && (
              <Btn
                className="iconbtn"
                icon={Sparkles}
                aria-label={t('Ask the assistant about this task')}
                title={t('Ask the assistant about this task')}
                onClick={openAgent}
              />
            )
          }
          title={
            {
              'user-settings': t('Your settings'),
              task: t('Task'),
              'new-task': t('New task'),
              new: t('New project'),
              'delete-project': t('Delete the project “{name}”?', { name: deleteTarget?.name }),
              mcp: t('MCP connection'),
            }[modal]
          }
          onClose={() => {
            if (modal !== 'delete-project' || !busy) setModal('');
          }}
        >
          {/* A window that throws shows what happened in its place, and the rest of the app keeps working. */}
          <ErrorBoundary
            resetKey={[pid, modal, modal === 'task' ? taskDetail?.id : ''].join(' ')}
            onClose={() => setModal('')}
          >
          {error && <p className="alert">{error}</p>}
          {notice && !windowDocked && (
            <div className="toast" role="status">
              <Check size={16} />
              {notice}
            </div>
          )}
          {modal === 'delete-project' && (
            <>
              <p>{t('This permanently deletes the map, tasks, drafts, history and the agent connections that belong only to this project. You cannot undo it.')}</p>
              <form className="delete-project-form" onSubmit={(e) => { e.preventDefault(); if (deleteTyped === deleteTarget?.name) confirmDeleteProject(); }}>
                <label className="field">
                  <span>{t('To confirm, type the name of the project:')} <b className="delete-confirm-name">{deleteTarget?.name}</b></span>
                  <input autoFocus value={deleteTyped} disabled={busy} autoComplete="off" spellCheck={false}
                    aria-label={t('Name of the project to confirm')} onChange={(e) => setDeleteTyped(e.target.value)} />
                </label>
                <div className="formactions">
                  <Btn disabled={busy} onClick={() => setModal('')}>{t('Cancel')}</Btn>
                  <Btn type="submit" className="danger" icon={Trash2}
                    disabled={busy || deleteTyped !== deleteTarget?.name}>{t('Delete the project')}</Btn>
                </div>
              </form>
            </>
          )}
          {modal === 'user-settings' && (
            <>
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
                <select value={theme} onChange={(e) => setTheme(e.target.value)}>
                  <option value="system">{t('Same as the system')}</option>
                  <option value="light">{t('Light')}</option>
                  <option value="dark">{t('Dark')}</option>
                </select>
              </label>
            </>
          )}
          {modal === 'new-task' && publishedProject && (
            <NewTaskModal
              key={pid + ' ' + (newTaskOpts?.status || 'todo')}
              project={publishedProject}
              members={members}
              me={me}
              busy={busy}
              status={newTaskOpts?.status || 'todo'}
              values={newTaskOpts?.values || {}}
              request={(body) => teamRequest('/api/task', { project_id: pid, ...body })}
              teamRequest={teamRequest}
              onClose={() => setModal('')}
              onCreated={(task) => msg(t('Task {id} created.', { id: task.id }))}
            />
          )}
          {modal === 'task' && taskDetail && (
            <TaskModal
              key={pid + ' ' + taskDetail.id}
              task={taskDetail}
              project={publishedProject}
              members={members}
              me={me}
              busy={busy}
              request={(body) => teamRequest('/api/task', { project_id: pid, ...body })}
              pulls={pulls}
              onQuestion={questionProps.request}
              onClose={() => setModal('')}
              onFocusElement={openElement}
              onOpenTask={openTask}
              onProposal={(id) => showDraftInSystem(pid, id)}
            />
          )}
          {modal === 'mcp' && (
            <>
              <span className="status approved">
                <i />
                Online
              </span>
              <p>{t('Agents can read the shared map and send a draft for review.')}</p>
              <label className="field">
                Streamable HTTP
                <input readOnly value={location.origin + '/mcp'} />
              </label>
              <h4>{t('Test client')}</h4>
              <pre>docker compose exec tenetmap mcp-client demo</pre>
              <p>
                <Trans
                  text={t('Each agent connects with its own token. You add a connection for Claude Code or Codex, with the command that sets it up, in the Members view. The test client uses the token from {file}.')}
                  values={{ file: <code>/data/agent.token</code> }}
                />
              </p>
              <Btn
                icon={MembersIcon}
                onClick={() => {
                  setModal('');
                  navigate('settings', { section: 'members' });
                }}
              >
                {t('Open Members')}
              </Btn>
            </>
          )}
          {modal === 'new' && (
            <form onSubmit={createProject}>
              <label className="field">
                {t('Name of the project')}
                <input
                  required
                  autoFocus
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  placeholder={t('e.g. Ticket handling')}
                />
              </label>
              <p className="muted">{t('The project starts with an empty System. An agent connected over MCP writes its model of services, and you approve it.')}</p>
              <button className="btn primary" disabled={busy || !newName.trim()}>
                {t('Create the project')}
              </button>
            </form>
          )}
          </ErrorBoundary>
        </Modal>
      )}
    </div>
    </PageProvider>
  );
}
document.documentElement.lang = language;
document.title = 'Tenetmap';
createRoot(document.getElementById('root')).render(<App />);
