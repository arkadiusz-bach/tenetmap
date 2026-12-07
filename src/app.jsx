import React, { useEffect, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import {
  Layers,
  Network,
  UsersRound,
  ChevronRight,
  Plus,
  Trash2,
  X,
  Check,
  ArrowUpRight,
  Sparkles,
  PanelLeft,
  PanelLeftClose,
  PanelLeftOpen,
  LoaderCircle,
  SquareKanban,
  Settings,
} from 'lucide-react';
import AgentPanel, { DEMO_AGENTS } from './AgentPanel.jsx';
import ProjectMenu from './ProjectMenu.jsx';
import ProjectSwitcher from './ProjectSwitcher.jsx';
import ProjectSettings from './ProjectSettings.jsx';
import UserMenu from './UserMenu.jsx';
import InboxMenu from './InboxMenu.jsx';
import { popstateAction, projectToOpen, stateQuery } from './address.mjs';
import TaskBoard from './TaskBoard.jsx';
import './sidebarExplorer.css';
import MembersPage, { MembersIcon } from './Members.jsx';
import AgentAccessPage, { AgentAccessIcon } from './AgentAccess.jsx';
import { TaskModal, WorkBoard } from './TaskPanel.jsx';
import { QuestionList } from './Questions.jsx';
import { TaskGraph } from './TaskGraph.jsx';
import { LOCAL_REVIEWER, initials, isLocalReviewer, openQuestions, waitingTotal } from './team.mjs';
import { LANGUAGES, LANGUAGE_NAMES, chooseLanguage, language, t } from './i18n.mjs';
import Trans from './Trans.jsx';
import SystemPage, { SystemNav, dropSystemDraft, showSystemDraft } from './SystemPage.jsx';

// A link copied out of HTML can carry &amp; instead of &; its keys are read without the "amp;".
const query = new URLSearchParams([...new URLSearchParams(location.search)].map(([key, value]) => [key.replace(/^(amp;)+/, ''), value]));
// Every page keeps its name in the address (?page=board), so a refresh, a link and the browser's back and forward
// buttons come back to the same view. The System is the home page of a project and the only view of its model.
const PAGES = ['system', 'board', 'work', 'deps', 'people', 'agents', 'settings'];
// The pages of the old project map (task T-27) open their counterparts in the System: the map the System itself,
// a draft or the list of drafts the System's Proposals, the history and the assumptions their System pages.
const LEGACY_PAGES = { map: '', proposals: 'proposals', history: 'history', assumptions: 'assumptions' };
const LEGACY_KEYS = ['element', 'inside', 'view', 'proposal', 'detail'];
const askedPage = query.get('page');
// A link to a task opens the board with the task; a link to a draft the System's Proposals of the draft's project,
// found after the first read of the state when the link does not name the project.
const entryPage = PAGES.includes(askedPage) ? askedPage : query.get('task') ? 'board' : 'system';
const entryDraft = query.get('proposal') || null;
if (query.get('project') && entryDraft) showSystemDraft(query.get('project'), entryDraft);
if (!PAGES.includes(askedPage) || LEGACY_KEYS.some((key) => query.has(key)) || location.search.includes('amp;')) {
  const hash = query.has('proposal') ? 'proposals' : LEGACY_PAGES[askedPage] || '';
  const kept = new URLSearchParams();
  for (const key of ['project', 'task']) if (query.get(key)) kept.set(key, query.get(key));
  if (entryPage !== 'system') kept.set('page', entryPage);
  history.replaceState(null, '', '/?' + kept + (hash && !location.hash ? '#' + hash : location.hash));
}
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
async function api(url, body) {
  const res = await fetch(
    url,
    body === undefined
      ? {}
      : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
  );
  const data = await res.json();
  if (!res.ok) throw Object.assign(Error(data.error || t('Connection error.')), { status: res.status });
  return data;
}
function Btn({ icon: Icon, children, className = '', ...rest }) {
  return (
    <button type="button" className={'btn ' + className} {...rest}>
      {Icon && <Icon size={16} />} {children}
    </button>
  );
}
function Nav({ icon: Icon, active, children, count, onClick }) {
  return (
    <button
      title={children}
      aria-label={children}
      onClick={onClick}
      className={'nav ' + (active ? 'active' : '')}
    >
      <Icon size={18} />
      <span>{children}</span>
      {count > 0 && <b>{count}</b>}
    </button>
  );
}
// Pages where the agent panel opens beside the page.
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
// A docked window stays open beside the agent panel without blocking it.
function Modal({ title, children, onClose, docked = false, actions = null }) {
  const ref = useRef(null);
  useEffect(() => {
    const el = ref.current;
    if (docked) el.show();
    else el.showModal();
    return () => el.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      className={docked ? 'docked' : undefined}
      onKeyDown={(e) => {
        if (docked && e.key === 'Escape') onClose();
      }}
      onCancel={(e) => {
        e.preventDefault();
        onClose();
      }}
      onClick={(e) => {
        if (e.target === ref.current) onClose();
      }}
    >
      <div className="dialogbody">
        <header>
          <h2>{title}</h2>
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
    [snapshot, setSnapshot] = useState(null),
    [page, setPage] = useState(entryPage),
    [modal, setModal] = useState(''),
    [deleteTarget, setDeleteTarget] = useState(null),
    [deleteTyped, setDeleteTyped] = useState(''),
    [menu, setMenu] = useState(false);
  const [compact, setCompact] = useState(() => localStorage.getItem('nav-collapsed') !== 'false');
  useEffect(() => {
    localStorage.setItem('nav-collapsed', String(compact));
  }, [compact]);
  // On a phone the menu slides in over the page, so its button stays in the page. On a wide screen the menu
  // collapses with a button at its own bottom edge (see the sidebar).
  const toggleNav = (
    <Btn
      className="nav-toggle iconbtn mobile-nav"
      icon={PanelLeft}
      title={t('Open the navigation')}
      aria-label={t('Open the navigation')}
      aria-expanded={menu}
      aria-controls="navigation"
      onClick={() => setMenu(true)}
    />
  );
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
    let active = true;
    async function poll() {
      try {
        if (active) await reload(pid);
      } catch (e) {
        if (active) fail(e);
      }
    }
    poll();
    const timer = setInterval(poll, 2300);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [pid]);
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
    // between pages of the same project only changes the page, and anything else rehydrates the deep link, which
    // also works in a fresh tab.
    const restoreLocation = () => {
      const step = popstateAction(shownSearch, location.search, PAGES);
      shownSearch = location.search;
      if (step.action === 'page') setPage(step.page);
      else if (step.action === 'reload') location.reload();
    };
    window.addEventListener('popstate', restoreLocation);
    return () => window.removeEventListener('popstate', restoreLocation);
  }, []);
  const [agentOpen, setAgentOpen] = useState(false);
  function navigate(p) {
    if (p !== page || new URLSearchParams(location.search).get('page') !== p)
      setAddress('pushState', '/?' + new URLSearchParams(pid ? { project: pid, page: p } : { page: p }));
    setPage(p);
    setMenu(false);
    setError('');
  }
  function switchProject(id, remember = true) {
    latestPid.current = id;
    setPid(id);
    setMenu(false);
    setPage('system');
    setScope('project');
    setOwner('');
    setModal('');
    setAddress(remember ? 'pushState' : 'replaceState', id ? '/?' + new URLSearchParams({ project: id, page: 'system' }) : '/');
  }
  // The address named no project: the first one opens on the page and the place of the System the address asked for.
  function openFirstProject(id) {
    latestPid.current = id;
    setPid(id);
    const asked = new URLSearchParams(location.search);
    asked.set('project', id);
    asked.set('page', page);
    setAddress('replaceState', '/?' + asked + location.hash);
  }
  // A draft opens over the System, on its Proposals page, where it is decided. remember false: the address that led
  // here named no project, so the project of the draft takes its place in the history of the browser.
  function showDraftInSystem(projectId, id, remember = true) {
    setModal('');
    setMenu(false);
    showSystemDraft(projectId, id);
    if (projectId !== pid) {
      switchProject(projectId, remember);
      setTimeout(() => (location.hash = 'proposals'), 0);
      return;
    }
    navigate('system');
    location.hash = 'proposals';
  }
  // An element of the map outside the System shows on its System page: an assumption on the Assumptions page, any
  // other element (a product function) on the page of product functions.
  function showInSystem(id) {
    setModal('');
    navigate('system');
    const node = publishedProject.nodes.find((n) => n.id === id);
    location.hash = node?.type === 'assumption' ? 'assumptions?sel=' + encodeURIComponent('as:' + id) : 'features';
  }
  // People, agent connections and tasks are saved on the server; each request reloads the page state.
  const me = snapshot?.me || LOCAL_REVIEWER,
    members = snapshot?.members || EMPTY_LIST;
  function openTask(task) {
    setTaskDetail(task);
    setOpenModal('task');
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
  // An anchor unit:<address> names an element of the model by services: the System view shows it.
  function showUnit(address) {
    setModal('');
    navigate('system');
    location.hash = address;
  }
  // A pin of a task or a question: an element of the System, or another element of the map.
  function showElement(id) {
    if (id.startsWith('unit:')) return showUnit(id.slice(5));
    return showInSystem(id);
  }
  function teamRequest(path, body) {
    return run(async () => {
      const res = await api(path, body);
      await reload();
      return res;
    });
  }
  // Several changes in order, as the board's bulk actions send them; the first refusal stops the rest.
  function teamRequestAll(path, bodies) {
    return run(async () => {
      try {
        for (const body of bodies) await api(path, body);
        return true;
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
    onFocusElement: showElement,
    onProposal: (id) => showDraftInSystem(pid, id),
  };
  const ownerQuestions = openQuestions(publishedProject.questions);
  async function run(fn) {
    setError('');
    setBusy(true);
    try {
      return await fn();
    } catch (e) {
      fail(e);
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
  const activeDrafts = (snapshot?.proposals || []).filter((p) => ['pending', 'changes_requested'].includes(p.status));
  return (
    <div className={'app ' + (compact ? 'rail-compact ' : '') + (agentOpen ? 'agent-open ' : '')}>
      <aside
        id="navigation"
        aria-label={t('Navigation of the project')}
        className={'sidebar ' + (menu ? 'mobile-open' : '')}
      >
        <a className="brand" href={(pid ? '/?' + new URLSearchParams({ project: pid }) : '/') + '#overview'} title={t('Architecture')}
          onClick={(ev) => {
            if (ev.ctrlKey || ev.metaKey || ev.shiftKey || emptyWorkspace) return;
            ev.preventDefault();
            if (page !== 'system') navigate('system');
            setMenu(false);
            if (location.hash.slice(1) !== 'overview') location.hash = 'overview';
          }}>
          <img src="/mark.svg" alt="Tenetmap" />
          <span aria-hidden="true">Tenetmap</span>
        </a>
        <ProjectSwitcher projects={projects} current={pid} waiting={inbox?.counts} onSwitch={switchProject}
          onNew={() => setOpenModal('new')} onSettings={() => navigate('settings')} />
        {!emptyWorkspace && pid && (
          <SystemNav pid={pid} tasks={publishedProject.tasks} questions={publishedProject.questions} members={members} me={me}
            active={page === 'system'}
            onOpen={(route) => {
              if (page !== 'system') navigate('system');
              setMenu(false);
              if (location.hash.slice(1) !== route) location.hash = route;
            }} />
        )}
        <div className="navgroup">
          <small>{t('Work views').toLocaleUpperCase(language)}</small>
          <Nav icon={SquareKanban} active={page === 'board'} count={publishedProject.tasks.filter((task) => task.status !== 'done').length}
            onClick={() => navigate('board')}>
            {t('Task board')}
          </Nav>
          <Nav
            icon={UsersRound}
            active={page === 'work'}
            count={waitingTotal(publishedProject, me)}
            onClick={() => navigate('work')}
          >
            {t('Team work')}
          </Nav>
          <Nav icon={Network} active={page === 'deps'} onClick={() => navigate('deps')}>
            {t('Task dependencies')}
          </Nav>
          <Nav icon={MembersIcon} active={page === 'people'} onClick={() => navigate('people')}>
            {t('Members')}
          </Nav>
          <Nav icon={AgentAccessIcon} active={page === 'agents'} onClick={() => navigate('agents')}>
            {t('Agent access')}
          </Nav>
          {!emptyWorkspace && (
            <Nav icon={Settings} active={page === 'settings'} onClick={() => navigate('settings')}>
              {t('Project settings')}
            </Nav>
          )}
        </div>
        <div className="sidefoot">
          <button
            type="button"
            className="nav collapse-nav desktop-nav"
            title={compact ? t('Expand the menu') : t('Collapse the menu')}
            aria-label={compact ? t('Expand the menu') : t('Collapse the menu')}
            aria-expanded={!compact}
            aria-controls="navigation"
            onClick={() => setCompact(!compact)}
          >
            {compact ? <PanelLeftOpen size={18} /> : <PanelLeftClose size={18} />}
            <span>{compact ? t('Expand the menu') : t('Collapse the menu')}</span>
          </button>
          <button
            className="connection"
            title={t('MCP server')}
            aria-label={t('MCP server')}
            onClick={() => setOpenModal('mcp')}
          >
            <span className="online" />
            <span>{t('MCP server')}</span>
            <ArrowUpRight size={14} />
          </button>
          <UserMenu name={me} initials={initials(me)}
            role={isLocalReviewer(me) ? t('Give your name') : t('Owner of the map')}
            onSettings={() => setOpenModal('user-settings')} onProfile={() => navigate('people')} />
        </div>
      </aside>
      {menu && <button className="mobile-shade" onClick={() => setMenu(false)} aria-label={t('Close the menu')} />}
      <div className="shell">
        {!emptyWorkspace && (
          <div className="topbar">
            <div className="breadcrumbbar">
              {toggleNav}
              <nav className="crumb" aria-label={t('Where you are')}>
                <Layers size={15} aria-hidden="true" /> <span className="crumb-root">{t('Workshop')}</span> <ChevronRight size={13} aria-hidden="true" className="crumb-root" />
                <span className="crumb-project">{publishedProject.name}</span>
                {publishedProject.revision > 0 && (
                  <ProjectMenu name={publishedProject.name} disabled={busy}
                    onSettings={() => navigate('settings')}
                    onExport={() => exportProject(publishedProject.id)}
                    onDelete={() => {
                      setDeleteTarget({ id: publishedProject.id, name: publishedProject.name, revision: publishedProject.revision });
                      setDeleteTyped('');
                      setOpenModal('delete-project');
                    }} />
                )}
                <ChevronRight size={13} aria-hidden="true" />
                <h1 className="crumb-page">
                  {
                    {
                      work: t('Team work'),
                      board: t('Task board'),
                      deps: t('Task dependencies'),
                      people: t('Members'),
                      agents: t('Agent access'),
                      settings: t('Project settings'),
                      system: t('System'),
                    }[page]
                  }
                </h1>
              </nav>
            </div>
            <div className="boardtools">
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
          {notice && (
            <div className="toast" role="status">
              <Check size={16} />
              {notice}
            </div>
          )}
          {!snapshot || (!pid && !emptyWorkspace) ? (
            <div className="loading">
              <LoaderCircle size={22} /> {t('Loading the project…')}
            </div>
          ) : emptyWorkspace ? (
            <section className="projects-empty">
              <div className="projects-empty-navigation">{toggleNav}</div>
              <h1>{t('No projects')}</h1>
              <Btn className="primary" icon={Plus} onClick={() => setOpenModal('new')}>{t('New project')}</Btn>
            </section>
          ) : (
            <>
              {page === 'system' && (
                <SystemPage pid={pid} project={publishedProject} tasks={publishedProject.tasks} questions={publishedProject.questions} members={members} me={me} busy={busy} onOpenTask={(task) => openTask(task)} onNavigate={navigate}
                  onCreateTask={async (body) =>
                    Boolean(await teamRequest('/api/task', { project_id: pid, action: 'create', ...body }))} />
              )}
              {page === 'board' && (
                <section className="listboard">
                  <TaskBoard tasks={publishedProject.tasks} project={publishedProject} members={members} me={me}
                    busy={busy} onOpen={(task) => openTask(task)} pulls={pulls}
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
                      onDrafts={() => {
                        navigate('system');
                        location.hash = 'proposals';
                      }}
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
              {page === 'agents' && <AgentAccessPage />}
              {page === 'settings' && (
                <ProjectSettings
                  key={pid}
                  project={publishedProject}
                  api={api}
                  busy={busy}
                  stamp={snapshot.generation}
                  onDelete={publishedProject.revision > 0 ? () => {
                    setDeleteTarget({ id: publishedProject.id, name: publishedProject.name, revision: publishedProject.revision });
                    setDeleteTyped('');
                    setOpenModal('delete-project');
                  } : null}
                />
              )}
              {page === 'people' && (
                <MembersPage
                  members={members}
                  me={me}
                  projects={projects}
                  pid={pid}
                  tasks={publishedProject.tasks}
                  busy={busy}
                  origin={location.origin}
                  request={(body) => teamRequest('/api/members', body)}
                />
              )}
            </>
          )}
        </main>
      </div>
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
          onConfigure={() => navigate('agents')}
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
          key={modal === 'task' && agentOpen ? 'docked' : 'modal'}
          docked={modal === 'task' && agentOpen}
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
              new: t('New project'),
              'delete-project': t('Delete the project “{name}”?', { name: deleteTarget?.name }),
              mcp: t('MCP connection'),
            }[modal]
          }
          onClose={() => {
            if (modal !== 'delete-project' || !busy) setModal('');
          }}
        >
          {error && <p className="alert">{error}</p>}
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
          {modal === 'task' && taskDetail && (
            <TaskModal
              task={taskDetail}
              project={publishedProject}
              members={members}
              me={me}
              busy={busy}
              request={(body) => teamRequest('/api/task', { project_id: pid, ...body })}
              pulls={pulls}
              onQuestion={questionProps.request}
              onClose={() => setModal('')}
              onFocusElement={showElement}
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
                  navigate('people');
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
        </Modal>
      )}
    </div>
  );
}
document.documentElement.lang = language;
document.title = 'Tenetmap';
createRoot(document.getElementById('root')).render(<App />);
