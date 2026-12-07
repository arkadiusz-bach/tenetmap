import React, { useEffect, useMemo, useRef, useState } from 'react';
import { createRoot } from 'react-dom/client';
import {
  Layers,
  Workflow,
  GitBranch,
  History,
  Network,
  UsersRound,
  ChevronDown,
  ChevronRight,
  Plus,
  ChevronsDownUp,
  ChevronsUpDown,
  Trash2,
  Minus,
  Scan,
  Search,
  X,
  Check,
  Link2,
  ArrowUpRight,
  ArrowLeft,
  PanelRightOpen,
  Sparkles,
  Bot,
  SlidersHorizontal,
  Pencil,
  CheckCheck,
  PanelLeft,
  PanelLeftClose,
  PanelLeftOpen,
  GitPullRequest,
  LoaderCircle,
  Undo2,
  Activity,
  ListFilter,
  ListChecks,
  Maximize2,
  Minimize2,
  PanelBottom,
  Move,
  SquareKanban,
  RotateCcw,
  Settings,
} from 'lucide-react';
import { Graph } from './FlowGraph.jsx';
import { nodeTypes, nodeAppearances } from './nodeTypes.js';
import { projectLevel, pathTo, containingLevel, movedNode, visibleNodeTypes } from './submaps.mjs';
import { makeGroupIndex, makeGroupTrails } from './groupMembership.mjs';
import MapEditor from './MapEditor.jsx';
import AgentPanel, { DEMO_AGENTS, DRAFT_AGENTS, agentLabel, draftAgent } from './AgentPanel.jsx';
import ProjectMenu from './ProjectMenu.jsx';
import ProjectSwitcher from './ProjectSwitcher.jsx';
import ProjectSettings from './ProjectSettings.jsx';
import UserMenu from './UserMenu.jsx';
import ProposalList from './ProposalList.jsx';
import InboxMenu from './InboxMenu.jsx';
import { useManualDraft } from './useManualDraft.js';
import MapTabs from './MapTabs.jsx';
import { searchMap } from './mapSearch.mjs';
import { DiagramForm, DiagramActivity, SequenceDiagram } from './ProjectDiagrams.jsx';
import { isAssumptionHub, nodeAppearanceKey, projectAssumptions, assumptionsForHub } from './assumptions.mjs';
import { mapTagIndex, filterMapTags } from './tagFilter.mjs';
import { Sequence } from './NodeDetails.jsx';
import NodeTags from './NodeTags.jsx';
import MapFilters from './MapFilters.jsx';
import SidebarMapTree from './SidebarMapTree.jsx';
import { popstateAction } from './address.mjs';
import TaskBoard from './TaskBoard.jsx';
import TaskTimeline, { timelineEvents } from './TaskTimeline.jsx';
import './sidebarExplorer.css';
import RuleStatus, { RuleBadge, WarnIcon, isBindingRule, RULE_STATUS_LABELS, formatDecisionDate } from './RuleStatus.jsx';
import MembersPage, { MembersIcon } from './Members.jsx';
import AgentAccessPage, { AgentAccessIcon } from './AgentAccess.jsx';
import { TaskCard, TaskModal, WorkBoard } from './TaskPanel.jsx';
import { QuestionList } from './Questions.jsx';
import { TaskGraph } from './TaskGraph.jsx';
import { WorkLens } from './WorkMarks.jsx';
import { WORK_LENSES, agentDrafts, workIndex, workLens } from './workMarks.mjs';
import { LOCAL_REVIEWER, TASK_EVENTS, initials, isLocalReviewer, openQuestions, questionsFor, waitingTotal } from './team.mjs';
import { LANGUAGES, LANGUAGE_NAMES, chooseLanguage, language, t, tn } from './i18n.mjs';
import Trans from './Trans.jsx';
import { opensInPlace } from './containers.mjs';
import SystemPage, { SystemNav, showSystemDraft } from './SystemPage.jsx';

const AssumptionIcon = nodeTypes.assumption.icon;
const query = new URLSearchParams(location.search);
// Pages other than the map keep their name in the address (?page=board), so a refresh, a link and the
// browser's back and forward buttons come back to the same view.
const PAGES = ['proposals', 'history', 'board', 'work', 'deps', 'people', 'agents', 'settings', 'assumptions', 'system'];
// The System replaces the project map, its proposals and its history. The map stays only for a project that has
// no System yet (no element "system" on its map); every address of the map in a project with a System opens the
// System. Until the project is read the app takes it for one with a System.
let mapOnlyProject = false;
const readLegacyMap = () => mapOnlyProject;
const homePage = () => (readLegacyMap() ? 'map' : 'system');
// The pages of the old map. Without the setting an address of one of them opens its counterpart in the System:
// the map and its history the System itself, a proposal or the list of proposals the System's Proposals.
const LEGACY_PAGES = ['map', 'proposals', 'history'];
const pageFor = (p) => (LEGACY_PAGES.includes(p) && !readLegacyMap() ? 'system' : p);
const askedPage = PAGES.includes(query.get('page')) ? query.get('page') : query.has('proposal') ? 'map' : homePage();
const entryPage = pageFor(askedPage);
if (entryPage !== askedPage) {
  if (query.get('project') && query.get('proposal')) showSystemDraft(query.get('project'), query.get('proposal'));
  if (query.has('proposal') || askedPage === 'proposals') location.hash = 'proposals';
  else if (askedPage === 'history') location.hash = 'history';
}
// The query of the address the app shows. Every change of the address goes through setAddress, so a popstate can
// tell a move of the hash alone (the addresses of the System view) from a step back to another page.
let shownSearch = location.search;
function setAddress(method, href) {
  history[method](null, '', href);
  shownSearch = location.search;
}
const EMPTY_LIST = [];
function readView(key, fallback) {
  try {
    return JSON.parse(sessionStorage.getItem('tenetmap.view.' + key)) ?? fallback;
  } catch {
    return fallback;
  }
}
function saveView(key, value) {
  try {
    sessionStorage.setItem('tenetmap.view.' + key, JSON.stringify(value));
  } catch {}
}
const statuses = {
  todo: t('To do'),
  in_progress: t('In progress'),
  blocked: t('Blocked'),
  review: t('To review'),
  done: t('Done'),
};
const states = {
  pending: t('To review'),
  changes_requested: t('To change'),
  approved: t('Approved'),
  rejected: t('Rejected'),
};
const fieldNames = {
  diagram_kind: t('Kind of diagram'),
  tags: t('Tags'),
  actors: t('Actors of the process'),
  relation: t('Kind of connection'),
  label: t('Name'),
  sequence: t('Sequence diagram'),
  description: t('Description'),
  type: t('Type'),
  x: t('Position X'),
  y: t('Position Y'),
  source: t('Start'),
  target: t('End'),
  condition: t('Condition'),
  owner: t('Owner'),
  parent: t('Parent node'),
  assumptions: t('Assumptions'),
  anchors: t('Pins'),
  status: t('Status of the assumption'),
  superseded_by: t('Superseded by'),
  rationale: t('Rationale'),
  decided: t('Date of the decision'),
};
const empty = (id, name) => ({ id, name, revision: 0, nodes: [], edges: [], tasks: [], history: [] });
const stamp = (time) =>
  time ? new Date(time).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' }) : '';
const uid = () => crypto.randomUUID().slice(0, 8);
const isActive = (p) => ['pending', 'changes_requested'].includes(p.status);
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
function Status({ value }) {
  return (
    <span className={'status ' + value}>
      <i />
      {statuses[value] || states[value] || value}
    </span>
  );
}
// Pages where the agent panel opens beside the page instead of switching to the map.
const AGENT_PAGES = ['board', 'work', 'deps', 'system'];
// What an export would write into the project's repository: each file with its change and diff, before any save.
function ExportPreview({ plan, busy, onSave, onDownload, onCancel }) {
  const names = { added: t('New'), changed: t('Changed'), removed: t('Removed') };
  const changes = plan.changes || [];
  return (
    <div className="export-preview">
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
function MapSearchResults({ results, onSelect }) {
  const [limit, setLimit] = useState(30);
  return (
    <div className="results" role="region" aria-label={t('Search results')}>
      {results.length ? (
        <>
          <small>{t('Elements found ({count})', { count: results.length })}</small>
          {results.slice(0, limit).map((result) => (
            <button
              type="button"
              className="map-search-result"
              key={result.id}
              onClick={() => onSelect(result.id)}
            >
              <strong>{result.label}</strong>
              <span className="result-path">{result.path}</span>
              <span>
                {result.field} · {result.before}
                <mark>{result.hit}</mark>
                {result.after}
              </span>
            </button>
          ))}
          {results.length > limit && (
            <button type="button" onClick={() => setLimit((value) => value + 30)}>
              {t('Show more results ({count})', { count: results.length - limit })}
            </button>
          )}
        </>
      ) : (
        <small>{t('No results')}</small>
      )}
    </div>
  );
}

function AttachAssumptions({ project, hub, onSubmit }) {
  const [picked, setPicked] = useState('');
  const [search, setSearch] = useState('');
  const existing = new Set(assumptionsForHub(project, hub.id).map((n) => n.id));
  const options = project.nodes.filter(
    (n) =>
      n.id !== hub.id &&
      !existing.has(n.id) &&
      n.label.toLocaleLowerCase('pl').includes(search.toLocaleLowerCase('pl')),
  );
  const choice = options.find((n) => n.id === picked);
  return (
    <form
      className="map-editor"
      onSubmit={(event) => {
        event.preventDefault();
        if (!choice) return;
        onSubmit(
          [
            {
              op: 'add',
              kind: 'edge',
              id: crypto.randomUUID(),
              values: { source: choice.id, target: hub.id, label: '', relation: 'assumption' },
            },
          ],
          t('Link “{node}” as an assumption in “{collection}”', { node: choice.label, collection: hub.label }),
        );
      }}
    >
      <p>{t('The node stays on its map. The link adds it to the collection “{collection}”.', { collection: hub.label })}</p>
      <label className="field">
        {t('Search for a node')}
        <input value={search} onChange={(e) => setSearch(e.target.value)} />
      </label>
      <label className="field">
        {t('Node to link')}
        <select required value={choice?.id || ''} onChange={(e) => setPicked(e.target.value)}>
          <option value="">{options.length ? t('Choose a node') : t('No matching nodes')}</option>
          {options.map((n) => (
            <option key={n.id} value={n.id}>
              {n.label}
            </option>
          ))}
        </select>
      </label>
      <button className="btn primary" disabled={!choice}>
        {t('Add the link to the draft')}
      </button>
    </form>
  );
}
function App() {
  const [pid, setPid] = useState(query.get('project') || 'orders'),
    [snapshot, setSnapshot] = useState(null),
    [selected, setSelected] = useState(query.get('element')),
    [insideId, setInsideId] = useState(
      query.get('inside') ?? (query.get('view') === 'root' ? null : undefined),
    );
  const legacyMap = Boolean(
    snapshot?.project?.id === pid && !(snapshot.project.nodes || []).some((n) => n.id === 'system'),
  );
  mapOnlyProject = legacyMap;
  const [page, setPage] = useState(entryPage),
    [drawer, setDrawer] = useState(query.get('element') && query.get('detail') !== '0' ? 'details' : ''),
    [wideDetails, setWideDetails] = useState(false),
    [detailsAtBottom, setDetailsAtBottom] = useState(() => localStorage.getItem('details-bottom') === 'true'),
    [modal, setModal] = useState(''),
    [deleteTarget, setDeleteTarget] = useState(null),
    [deleteTyped, setDeleteTyped] = useState(''),
    [editable, setEditable] = useState(null),
    [editProject, setEditProject] = useState(null),
    [editorPreset, setEditorPreset] = useState({}),
    [mapFilters, setMapFilters] = useState(() => readView('tag-filters', {})),
    [menu, setMenu] = useState(false);
  const [compact, setCompact] = useState(() => localStorage.getItem('nav-collapsed') !== 'false');
  const [sidebarMapOpen, setSidebarMapOpen] = useState(true);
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
  const [conflict, setConflict] = useState(false),
    [review, setReview] = useState(null),
    [moveReplay, setMoveReplay] = useState(null),
    [visibleMoves, setVisibleMoves] = useState(() => new Set()),
    [notice, setNotice] = useState(''),
    [error, setError] = useState(''),
    [busy, setBusy] = useState(false),
    [search, setSearch] = useState(''),
    [owner, setOwner] = useState(''),
    [workFilter, setWorkFilter] = useState(''),
    [folds, setFolds] = useState(() => new Map(readView('groups', []))),
    [mapTabs, setMapTabs] = useState(() => readView('open-maps', {})),
    [zoom, setZoom] = useState(100);
  const [theme, setTheme] = useState(localStorage.getItem('theme') || 'system'),
    [style, setStyle] = useState(localStorage.getItem('style') || 'cards');
  const [tab, setTab] = useState('desc'),
    [provider, setProvider] = useState(DEMO_AGENTS[0]),
    [prompt, setPrompt] = useState(''),
    [scope, setScope] = useState('selected'),
    [feedback, setFeedback] = useState(''),
    [confirmRules, setConfirmRules] = useState(false),
    [taskDetail, setTaskDetail] = useState(null);
  const [exportPlan, setExportPlan] = useState(null);
  const [newName, setNewName] = useState(''),
    [newSteps, setNewSteps] = useState(t('Start → Fulfilment → Completion'));
  const graph = useRef(null),
    host = useRef(null),
    hooks = useRef({}),
    latestPid = useRef(pid),
    searchBox = useRef(null),
    fitNext = useRef(true),
    fitAfterFold = useRef(false);
  const initialFocus = useRef(query.get('element'));
  const [treeCamera, setTreeCamera] = useState(null);
  const restoreReloadCamera = useRef(performance.getEntriesByType('navigation')[0]?.type === 'reload');
  latestPid.current = pid;
  const list = snapshot?.proposals || [],
    projects = snapshot?.projects || [],
    publishedProject =
      snapshot?.project?.id === pid ? snapshot.project : empty(pid, review?.project_name || t('New diagram'));
  // What the server read about the project's pull requests on GitHub, for the tasks they belong to.
  const pulls = snapshot?.project?.id === pid ? snapshot.pulls || null : null;
  const draft = useManualDraft(pid, publishedProject);
  const project = review ? (review.diagram_base ?? publishedProject) : draft.project;
  const emptyWorkspace = Boolean(snapshot) && projects.length === 0 && !review;
  const editing = editProject === pid && !review && !!publishedProject.revision;
  const editLabel = editing ? t('Finish editing') : t('Turn on editing');
  const editButton = !review && (
    <Btn
      className="iconbtn edit-toggle"
      icon={Pencil}
      title={editLabel}
      aria-label={editLabel}
      aria-pressed={editing}
      disabled={!publishedProject.revision || busy}
      onClick={() => setEditProject(editing ? null : pid)}
    />
  );
  const assumptions = useMemo(() => projectAssumptions(project), [project.nodes, project.edges]);
  const tagIndex = useMemo(() => mapTagIndex(project, assumptions), [project.nodes, assumptions]);
  const activeTags = useMemo(
    () => (mapFilters[pid] || []).filter((tag) => tagIndex.labels.has(tag)),
    [mapFilters, pid, tagIndex],
  );
  function setTags(tags) {
    setMapFilters((all) => ({ ...all, [pid]: tags }));
  }
  useEffect(() => {
    saveView('tag-filters', mapFilters);
  }, [mapFilters]);
  const linkedProposal = draft.record?.proposalId && list.find((p) => p.id === draft.record.proposalId);
  const forkRequired =
    linkedProposal && (!isActive(linkedProposal) || linkedProposal.version !== draft.record.expectedVersion);
  const staleDraft = draft.record && draft.record.base.revision !== publishedProject.revision;
  const changes = review && (isActive(review) || review.diagram_base) ? review.changes : EMPTY_LIST,
    elements = [...project.nodes, ...project.edges],
    activeList = list.filter(isActive);
  const multipleMoves = useMemo(() => (review?.changes.filter(movedNode).length ?? 0) > 1, [review?.changes]);
  const modelNodes = useMemo(() => {
    const byId = new Map(project.nodes.map((n) => [n.id, n]));
    for (const change of changes)
      if (change.kind === 'node') byId.set(change.id, change.after || change.before);
    return [...byId.values()];
  }, [project.nodes, changes]);
  const groupIndex = useMemo(() => makeGroupIndex(modelNodes), [modelNodes]);
  const groupTrails = useMemo(() => makeGroupTrails(modelNodes, groupIndex), [modelNodes, groupIndex]);
  function levelFor(id) {
    const el = elementBy(id);
    if (!el) return null;
    if (!el.source) return containingLevel(modelNodes, id);
    const targets = new Set(pathTo(modelNodes, el.target).map((n) => n.id));
    const common = pathTo(modelNodes, el.source).filter(
      (n) => n.type !== 'group' && targets.has(n.id) && n.id !== el.source && n.id !== el.target,
    );
    return common.at(-1)?.id || null;
  }
  const inside =
    insideId === undefined ? levelFor(selected) : modelNodes.some((n) => n.id === insideId) ? insideId : null;
  const parentNode = modelNodes.find((n) => n.id === inside);
  const currentDiagram = parentNode?.type === 'diagram' ? parentNode : null;
  const sequenceView = currentDiagram?.diagram_kind === 'sequence';
  const graphVisible = Boolean(snapshot) && !emptyWorkspace && page === 'map' && !sequenceView;
  const rulesView = isAssumptionHub(parentNode);
  useEffect(() => {
    if (
      insideId === undefined &&
      (snapshot?.project?.id === pid || review) &&
      (!query.has('proposal') || review)
    )
      setInsideId(inside);
  }, [insideId, inside, pid, snapshot?.project?.id, review]);
  const trail = useMemo(() => pathTo(modelNodes, inside), [modelNodes, inside]);
  const collectionContext = trail.findLast((node) => isAssumptionHub(node) || node.type !== 'group');
  const compactAssumptions = isAssumptionHub(collectionContext);
  const graphProject = useMemo(
    () => (inside || review ? project : filterMapTags(project, tagIndex, activeTags)),
    [project, review, inside, tagIndex, activeTags],
  );
  const level = useMemo(() => projectLevel(graphProject, changes, inside), [graphProject, changes, inside]);
  const viewKey = JSON.stringify([pid, review?.id || null, inside]);
  const cameraKey = (compactAssumptions ? 'camera.compact-assumptions.' : 'camera.') + viewKey;
  const projectTabs = mapTabs[pid] || { ids: [], recent: [] };
  const openIds = new Set([null, ...projectTabs.ids, inside]);
  const nodeNames = useMemo(() => new Map(modelNodes.map((n) => [n.id, n.label])), [modelNodes]);
  const searchElements = useMemo(() => {
    const edges = new Map(project.edges.map((e) => [e.id, e]));
    for (const change of changes)
      if (change.kind === 'edge') edges.set(change.id, change.after || change.before);
    return [...modelNodes, ...edges.values()];
  }, [modelNodes, project.edges, changes]);
  const searchNodes = useMemo(() => new Map(modelNodes.map((n) => [n.id, n])), [modelNodes]);
  const { results: searchResults, matchingIds } = useMemo(
    () => searchMap(searchElements, searchNodes, project.name, search),
    [searchElements, searchNodes, project.name, search],
  );
  const tabs = [...openIds]
    .filter((id) => !id || nodeNames.has(id))
    .map((id) => ({
      id,
      label: id ? nodeNames.get(id) : t('Main map'),
    }));
  // Searches, shared URLs and new nodes can also enter a subdiagram.
  useEffect(() => {
    if (inside && !projectTabs.ids.includes(inside)) markTabActive(inside);
  }, [pid, inside, projectTabs.ids]);
  useEffect(() => {
    saveView('open-maps', mapTabs);
  }, [mapTabs]);
  // A large map opens with its groups collapsed, as an overview of its areas.
  const initialGroups = useMemo(() => {
    const values = new Map(project.nodes.map((n) => [n.id, n]));
    for (const c of changes) if (c.kind === 'node') values.set(c.id, c.after || c.before);
    return values.size > 100
      ? [...values.values()].filter(opensInPlace).map((n) => n.id)
      : EMPTY_LIST;
  }, [project.nodes, changes]);
  // A draft under review opens the groups around what it changes, so every change is in view at once.
  // The other groups stay as the reader left them on the map itself.
  const changedGroups = useMemo(() => {
    const open = new Set();
    if (!changes.length) return open;
    const byId = new Map(modelNodes.map((n) => [n.id, n]));
    function reveal(id) {
      for (let n = byId.get(byId.get(id)?.parent); n && !open.has(n.id); n = byId.get(n.parent)) open.add(n.id);
    }
    for (const change of changes) {
      const item = change.after || change.before;
      if (change.kind === 'node') reveal(change.id);
      else if (change.kind === 'edge' && item) {
        reveal(item.source);
        reveal(item.target);
      }
    }
    return open;
  }, [modelNodes, changes]);
  const mapKey = review ? JSON.stringify([pid, null, inside]) : viewKey;
  const collapsed = useMemo(() => {
    const own = folds.get(viewKey);
    if (own) return own;
    const base = folds.get(mapKey) ?? folds.get(pid) ?? initialGroups;
    const closed = changedGroups.size ? base.filter((id) => !changedGroups.has(id)) : base;
    return closed.length === base.length ? base : closed;
  }, [folds, viewKey, mapKey, pid, initialGroups, changedGroups]);
  const legendTypes = useMemo(() => visibleNodeTypes(level, collapsed), [level, collapsed]);
  // The groups of this map that have something inside, however deep they are nested.
  const foldable = useMemo(
    () => level.nodes
      .filter((n) => opensInPlace(n) && !n.externalReference && level.submapCounts[n.id])
      .map((n) => n.id),
    [level],
  );
  const canCollapseAll = foldable.some((id) => !collapsed.includes(id));
  const canExpandAll = foldable.some((id) => collapsed.includes(id));
  function toggleGroup(id) {
    setFolds((previous) => {
      const current = previous.get(viewKey) ?? collapsed;
      return new Map(previous).set(viewKey, current.includes(id) ? current.filter((x) => x !== id) : [...current, id]);
    });
    if (!collapsed.includes(id) && selected !== id && pathTo(modelNodes, selected).some((n) => n.id === id)) {
      setSelected(id);
      url(pid, id, review?.id, inside);
    }
  }
  // Collapsing everything gives the overview of the areas, expanding everything the whole map.
  // Either way the map changes its size, so the camera shows all of it again.
  function foldAll(closed) {
    setFolds((previous) => new Map(previous).set(viewKey, closed ? foldable : EMPTY_LIST));
    const hidden = closed && pathTo(modelNodes, selected).find((n) => n.id !== selected && foldable.includes(n.id));
    if (hidden) {
      setSelected(hidden.id);
      url(pid, hidden.id, review?.id, inside);
    }
    fitAfterFold.current = true;
  }
  useEffect(() => {
    saveView('groups', [...folds]);
  }, [folds]);
  function elementBy(id) {
    const c = changes.find((c) => c.id === id);
    return c?.after || c?.before || elements.find((e) => e.id === id);
  }
  const item = elementBy(selected),
    related = project.tasks.filter((task) => item && task.anchors?.includes(selected));
  const itemQuestions = questionsFor(publishedProject.questions, { elementId: item?.id });
  const inspectedType = nodeAppearanceKey(item);
  const inspectedAppearance = nodeAppearances[inspectedType];
  const hasSubmap =
    !!item?.type &&
    (item.type === 'diagram' || isAssumptionHub(item) || modelNodes.some((n) => n.parent === item.id));
  const names = [...new Set([...project.nodes, ...project.tasks].map((e) => e.owner).filter(Boolean))];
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
      // For example the project changed after the preview: the message says so and Export shows the new one.
      setExportPlan(null);
      setError(e.message || String(e));
      setNotice('');
    } finally {
      setBusy(false);
    }
  }
  function fail(e) {
    if (e.status === 409) setConflict(true);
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
    const requested = id ?? 'orders';
    const params = new URLSearchParams({ project: requested });
    if (received.current?.requested_id === requested) params.set('since', received.current.generation);
    const data = await api('/api/state?' + params);
    if (latestPid.current !== id) return;
    if (
      !data.unchanged &&
      (!received.current || data.generation >= received.current.generation)
    ) {
      const currentIds = new Set(data.projects.map((p) => p.id));
      for (const previous of received.current?.projects || []) {
        if (!currentIds.has(previous.id)) draft.clear(previous.id);
      }
      received.current = data;
      setSnapshot(data);
      if (!id || !data.project) {
        const proposalId = new URLSearchParams(location.search).get('proposal');
        const preview = proposalId && data.proposals.some((p) => p.id === proposalId && p.project_id === id);
        const nextId = data.projects[0]?.id ?? null;
        if (!preview && nextId !== id) switchProject(nextId, false);
      }
    }
  }
  function fetchReview(p) {
    return run(async () => showReview(await api('/api/proposal?id=' + encodeURIComponent(p.id))));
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
  // Once the project is read: a project without a System shows its map (and a draft asked for by the address opens
  // there), a project with a System never shows the pages of the map.
  useEffect(() => {
    if (snapshot?.project?.id !== pid) return;
    if (legacyMap && page === 'system') {
      const asked = query.get('proposal');
      setPage('map');
      if (asked && query.get('project') === pid) fetchReview({ id: asked });
    } else if (!legacyMap && LEGACY_PAGES.includes(page)) {
      // The old Activity page lives on as the History of the System.
      if (page === 'history') location.hash = 'history';
      setPage('system');
    }
  }, [legacyMap, snapshot?.project?.id, pid]);
  useEffect(() => {
    (async () => {
      try {
        if (location.hash.startsWith('#reviewer='))
          setAddress('replaceState', location.pathname + location.search);
        if (query.has('proposal'))
          showReview(await api('/api/proposal?id=' + encodeURIComponent(query.get('proposal'))), query);
      } catch (e) {
        fail(e);
      }
    })();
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
    localStorage.setItem('style', style);
  }, [style]);
  useEffect(() => {
    function key(e) {
      if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') {
        // The search of the map; without the old map the shortcut is left to the page.
        if (!readLegacyMap()) return;
        e.preventDefault();
        setPage('map');
        setTimeout(() => searchBox.current?.focus(), 20);
      }
    }
    window.addEventListener('keydown', key);
    return () => window.removeEventListener('keydown', key);
  }, []);
  function url(id, element = null, proposal = null, parent = inside, detail = null, push = false) {
    const q = new URLSearchParams({ project: id });
    if (parent) q.set('inside', parent);
    else if (!element && !proposal && parent === null) q.set('view', 'root');
    if (element) q.set('element', element);
    if (proposal) q.set('proposal', proposal);
    if (detail && element === detail) q.set('detail', '1');
    else if (element && detail === false) q.set('detail', '0');
    setAddress(push ? 'pushState' : 'replaceState', '/?' + q);
  }
  useEffect(() => {
    // Back and forward: a move of the hash alone stays in the page (the System view follows the hash itself), a step
    // between pages of the same project only changes the page, and anything else rehydrates the deep link, which
    // also works in a fresh tab.
    const restoreLocation = () => {
      const step = popstateAction(shownSearch, location.search, PAGES);
      shownSearch = location.search;
      if (step.action === 'page') setPage(pageFor(step.page));
      else if (step.action === 'reload') location.reload();
    };
    window.addEventListener('popstate', restoreLocation);
    return () => window.removeEventListener('popstate', restoreLocation);
  }, []);
  // The agent panel sits beside the map and its windows; it no longer replaces the element details.
  const [agentOpen, setAgentOpen] = useState(false);
  function select(id, inspectInReview = false) {
    setSelected(id);
    if (!id || agentOpen) setScope(id || inside ? 'selected' : 'project');
    setTab('desc');
    const showDetails = drawer !== 'review' || inspectInReview;
    if (showDetails) setDrawer(id ? 'details' : review ? 'review' : '');
    url(pid, id, review?.id, inside, showDetails && review ? id : null);
  }
  function showMapSelection(id, nextDrawer) {
    initialFocus.current = null;
    setSelected(id);
    setTab('desc');
    setDrawer(nextDrawer);
    if (!id || agentOpen) setScope(id || inside ? 'selected' : 'project');
    url(pid, id, review?.id, inside, nextDrawer === 'details' ? id : false);
  }
  useEffect(() => {
    if (drawer !== 'details' || modal) return;
    function dismiss(event) {
      if (event.key !== 'Escape') return;
      event.preventDefault();
      event.stopPropagation();
      setDrawer(review ? 'review' : '');
      graph.current?.host.focus({ preventScroll: true });
    }
    window.addEventListener('keydown', dismiss, true);
    return () => window.removeEventListener('keydown', dismiss, true);
  }, [drawer, modal, review]);
  function markTabActive(id, closedId) {
    setMapTabs((all) => {
      const current = all[pid] || { ids: [], recent: [] };
      const ids = current.ids.filter((key) => key !== closedId);
      if (id && !ids.includes(id)) ids.push(id);
      const recent = current.recent.filter((key) => key !== closedId && key !== id);
      return { ...all, [pid]: { ids, recent: [...recent, id] } };
    });
  }
  function rememberTab() {
    saveView('tab.' + viewKey, { selected, drawer, tab, search, owner, scope });
  }
  function openSubmap(id, closedId, requestedSelection, requestedDrawer = drawer) {
    setPage('map');
    const explicitSelection = requestedSelection !== undefined;
    if (inside === id) {
      if (explicitSelection) showMapSelection(requestedSelection, requestedDrawer);
      return;
    }
    rememberTab();
    markTabActive(id, closedId);
    const saved = readView('tab.' + JSON.stringify([pid, review?.id || null, id]), {});
    const selection = explicitSelection ? requestedSelection : (elementBy(saved.selected) ? saved.selected : null);
    const nextDrawer = explicitSelection ? requestedDrawer : (saved.drawer ?? '');
    initialFocus.current = null;
    setInsideId(id);
    setSelected(selection);
    const defaultScope = id || (explicitSelection && selection) ? 'selected' : 'project';
    setScope(explicitSelection ? defaultScope : saved.scope || defaultScope);
    setTab((!explicitSelection && saved.tab) || 'desc');
    setDrawer(nextDrawer);
    setSearch(saved.search || '');
    setOwner(saved.owner || '');
    url(
      pid,
      selection,
      review?.id,
      id,
      nextDrawer === 'details' ? selection : false,
      closedId === undefined,
    );
  }
  function positionTreeCamera(level, id = null) {
    // On small screens the agent panel covers the canvas instead of sitting beside it.
    if (matchMedia('(max-width: 900px)').matches) {
      setAgentOpen(false);
    }
    setTreeCamera({ level, id });
  }
  function chooseHierarchyGroup(id, nextDrawer = drawer) {
    // The current tab can also display cards linked from another group, or a label
    // for an ancestor outside this tab. Select those groups in place.
    const inCurrentMap = level.nodeParents.has(id) || trail.some((node) => node.id === id) ||
      [...level.nodeParents.values()].some((parent) => groupTrails.get(parent)?.some((group) => group.id === id));
    const targetLevel = inCurrentMap ? inside : (searchNodes.get(id)?.parent ?? null);
    if (inCurrentMap) showMapSelection(id, nextDrawer);
    else {
      if (!targetLevel && activeTags.length) setTags([]);
      openSubmap(targetLevel, undefined, id, nextDrawer);
    }
    positionTreeCamera(targetLevel, id);
  }
  // The counter of tasks in the tree leads to its element on the map: the groups around it open,
  // the camera goes to it, and the panel beside the map lists the tasks pinned to it.
  function showTreeTasks(id) {
    if (searchNodes.get(id)?.type === 'group') {
      navigate('map');
      chooseHierarchyGroup(id, 'details');
    } else focus(id, { fromHierarchy: true });
    setTab('tasks');
  }
  function openTreeDiagram(id) {
    navigate('map');
    openSubmap(id);
    positionTreeCamera(id);
  }
  function closeMapTab(id) {
    if (!id) return;
    if (inside === id) {
      const next = [...projectTabs.recent]
        .reverse()
        .find((key) => key !== id && openIds.has(key) && (!key || nodeNames.has(key)));
      openSubmap(next ?? null, id);
    } else markTabActive(inside, id);
  }
  function focus(id, { fromHierarchy = false, openDetails = false } = {}) {
    setPage('map');
    setMenu(false);
    const inLevel = level.nodeParents.has(id) || level.edges.some((el) => el.id === id) ||
      level.changes.some((c) => c.id === id);
    const targetLevel = inLevel ? inside : fromHierarchy ? (searchNodes.get(id)?.parent ?? null) : levelFor(id);
    if (
      !targetLevel &&
      !review &&
      activeTags.length &&
      !graphProject.nodes.some((n) => n.id === id) &&
      !graphProject.edges.some((e) => e.id === id)
    )
      setTags([]);
    const changedSequence = changes.some(
      (c) =>
        c.id === id &&
        c.after?.sequence &&
        JSON.stringify(c.before?.sequence) !== JSON.stringify(c.after.sequence),
    );
    if (targetLevel !== inside) rememberTab();
    select(id);
    const inspect = fromHierarchy || openDetails || changedSequence;
    if (inspect) setDrawer('details');
    if (targetLevel !== inside) {
      markTabActive(targetLevel);
      setInsideId(targetLevel);
    }
    if (fromHierarchy) {
      initialFocus.current = null;
      positionTreeCamera(targetLevel, id);
    } else if (targetLevel !== inside || page !== 'map') initialFocus.current = id;
    else requestAnimationFrame(() => graph.current?.focus(id, { onlyIfOutside: inspect }));
    url(pid, id, review?.id, targetLevel, inspect ? id : null);
  }
  // The address of a page other than the map; the map keeps its own address (see url()).
  function pageUrl(p, extra = {}, push = true) {
    const q = new URLSearchParams({ project: pid, ...(p === 'map' ? {} : { page: p }), ...extra });
    setAddress(push ? 'pushState' : 'replaceState', '/?' + q);
  }
  function navigate(p) {
    if (p !== page || new URLSearchParams(location.search).get('page') !== (p === 'map' ? null : p)) {
      if (p === 'map') url(pid, selected, null, inside, null, true);
      else pageUrl(p);
    }
    setPage(p);
    setMenu(false);
    setError('');
    if (p !== 'map' && review) {
      setReview(null);
      setDrawer('');
      url(pid, selected);
    }
  }
  function switchProject(id, remember = true) {
    setEditProject(null);
    if (remember && pid && page === 'map') rememberTab();
    setInsideId(undefined);
    latestPid.current = id;
    setPid(id);
    setReview(null);
    setSelected(null);
    setDrawer('');
    setMenu(false);
    const home = homePage();
    setPage(home);
    setScope('project');
    setOwner('');
    setSearch('');
    setModal('');
    fitNext.current = true;
    setAddress('replaceState', id ? '/?' + new URLSearchParams({ project: id, ...(home === 'map' ? {} : { page: home }) }) : '/');
  }
  function showReview(p, params = null) {
    if (!readLegacyMap()) return showDraftInSystem(p.project_id, p.id);
    setMoveReplay(null);
    setEditProject(null);
    const nodeId = params?.get('element') || null;
    const parentId = params ? (params.get('inside') ?? undefined) : p.project_id === pid ? inside : null;
    const detail = params?.get('detail') === '1' ? nodeId : null;
    setInsideId(parentId);
    initialFocus.current = nodeId;
    setConflict(false);
    latestPid.current = p.project_id;
    setPid(p.project_id);
    setReview(p);
    setSelected(nodeId);
    setScope('project');
    setDrawer(detail ? 'details' : 'review');
    setPage('map');
    setFeedback('');
    setModal('');
    setMenu(false);
    setError('');
    fitNext.current = true;
    url(p.project_id, nodeId, p.id, parentId, detail);
  }
  // Without the old map a draft opens over the System, on its Proposals page, where it is decided.
  function showDraftInSystem(projectId, id) {
    setModal('');
    setMenu(false);
    showSystemDraft(projectId, id);
    if (projectId !== pid) {
      switchProject(projectId);
      setPage('system');
      setTimeout(() => (location.hash = 'proposals'), 0);
      return;
    }
    navigate('system');
    location.hash = 'proposals';
  }
  // Without the old map an element of the map shows in the System: an assumption on the Assumptions page, any
  // other element (a product function) on the page of product functions.
  function showInSystem(id) {
    setModal('');
    navigate('system');
    const node = elementBy(id);
    location.hash = node?.type === 'assumption' ? 'assumptions?sel=' + encodeURIComponent('as:' + id) : 'features';
  }
  function closeReview() {
    setMoveReplay(null);
    setSelected(null);
    setReview(null);
    setDrawer('');
    setPage('map');
    if (!projects.some((p) => p.id === pid)) {
      switchProject(projects[0]?.id ?? null);
    } else url(pid);
  }
  // People, agent connections and tasks are saved on the server; each request reloads the page state.
  const me = snapshot?.me || LOCAL_REVIEWER,
    members = snapshot?.members || EMPTY_LIST;
  // Work on the current map level: marks on cards and arrows, and the filters that highlight it.
  const work = useMemo(
    () =>
      workIndex({
        tasks: level.tasks,
        questions: publishedProject.questions,
        drafts: agentDrafts(snapshot?.proposals, pid),
        anchors: level.anchors,
        members,
      }),
    [level, publishedProject.questions, snapshot?.proposals, pid, members],
  );
  const lenses = useMemo(
    () => Object.fromEntries(WORK_LENSES.map(([key]) => [key, workLens(work, key, { me })])),
    [work, me],
  );
  const highlight = !review && workFilter ? lenses[workFilter].ids : null;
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
    const task = snapshot.project.tasks.find((item) => item.id === entryTask.current);
    entryTask.current = null;
    if (task) openTask(task);
  }, [snapshot, pid]);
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
      fetchReview(item);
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
  function showTaskAnchor(id) {
    if (id.startsWith('unit:')) return showUnit(id.slice(5));
    if (!readLegacyMap()) return showInSystem(id);
    if (!elementBy(id)) {
      msg(t('This element is not on the current map.'));
      return;
    }
    setModal('');
    focus(id, { openDetails: true });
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
  function showElement(id) {
    if (id.startsWith('unit:')) return showUnit(id.slice(5));
    if (!readLegacyMap()) return showInSystem(id);
    setPage('map');
    setModal('');
    setDrawer('details');
    setTimeout(() => focus(id), 20);
  }
  function openDraft(id) {
    setModal('');
    fetchReview({ id });
  }
  const questionProps = {
    project: publishedProject,
    members,
    busy,
    request: (body) => teamRequest('/api/question', { project_id: pid, ...body }),
    onFocusElement: showElement,
    onProposal: openDraft,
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
  function submitOps(operations, reason) {
    if (!editing || busy) return;
    try {
      if (snapshot?.project?.id !== pid) throw Error(t('Wait until the project has loaded.'));
      draft.stage(operations, reason);
      setModal('');
      setError('');
      const added = operations.find((op) => op.kind === 'node' && op.op === 'add');
      if (added && page === 'map') {
        const parent = added.values.parent;
        const target =
          parent === inside || level.nodes.some((n) => n.id === parent && opensInPlace(n))
            ? inside
            : containingLevel([...project.nodes, { id: added.id, ...added.values }], added.id);
        if (target !== inside) {
          rememberTab();
          markTabActive(target);
        }
        initialFocus.current = added.id;
        setSelected(added.id);
        setInsideId(target);
        url(pid, added.id, null, target);
      } else if (operations.some((op) => op.op === 'remove' && op.id === selected)) {
        select(null);
      }
    } catch (e) {
      fail(e);
    }
  }
  function reviewManual() {
    if (busy || !draft.operations.length || snapshot?.project?.id !== pid) return;
    run(async () => {
      const p = await api('/api/propose', {
        project_id: pid,
        base_revision: publishedProject.revision,
        operations: draft.operations,
        reason: draft.reason,
        ...(draft.record.proposalId &&
          !forkRequired && {
            proposal_id: draft.record.proposalId,
            expected_version: draft.record.expectedVersion,
          }),
      });
      draft.clear();
      if (latestPid.current === pid) showReview(p);
      await reload(pid);
    });
  }
  function continueManual() {
    try {
      draft.resume(review);
      closeReview();
      setEditProject(pid);
    } catch (e) {
      fail(e);
    }
  }
  useEffect(() => setConfirmRules(false), [review?.id, review?.version]);
  async function decide(action) {
    run(async () => {
      const p = await api('/api/decision', {
        id: review.id,
        version: review.version,
        action,
        feedback,
        confirm_rules: action === 'approve' && confirmRules,
      });
      if (action === 'approve') {
        closeReview();
        const deleted = new Set(p.changes.filter((c) => c.kind === 'node' && !c.after).map((c) => c.id));
        const returnLevel = trail.filter((n) => !deleted.has(n.id)).at(-1)?.id || null;
        switchProject(p.project_id);
        setInsideId(returnLevel);
        url(p.project_id, null, null, returnLevel);
        msg(t('Saved the approved version of the map.'));
      } else if (action === 'reject') {
        closeReview();
        setPage('proposals');
        msg(t('Rejected the draft.'));
      } else showReview(p);
      await reload(p.project_id);
    });
  }
  function plan(e, creating = false) {
    e.preventDefault();
    const revise = review && DRAFT_AGENTS.includes(review.author) && isActive(review);
    const id = creating ? 'map-' + uid() : pid;
    const data = {
      provider,
      project_id: id,
      base_revision: creating ? 0 : publishedProject.revision,
      prompt: creating ? newSteps : prompt,
      selected: !creating && page === 'map' && scope === 'selected' ? agentItem?.id || null : null,
      parent_id: creating || page !== 'map' || !publishedProject.nodes.some((n) => n.id === inside) ? null : inside,
    };
    if (creating) data.project_name = newName.trim();
    else if (revise) {
      Object.assign(data, {
        proposal_id: review.id,
        expected_version: review.version,
        provider: draftAgent(review.author),
      });
      if (project.revision === 0) data.project_name = review.project_name;
    }
    run(async () => {
      const p = await api('/api/plan', data);
      showReview(p);
      setPrompt('');
      await reload(id);
    });
  }
  function openAgent() {
    setAgentOpen(true);
    if (AGENT_PAGES.includes(page)) return;
    setPage('map');
    setScope(selected || inside ? 'selected' : 'project');
  }
  function replayPositionChange(id) {
    if (selected !== id) {
      select(id);
      graph.current?.focus(id, { onlyIfOutside: true });
    }
    setMoveReplay((previous) => ({ id, serial: (previous?.serial ?? 0) + 1 }));
  }
  hooks.current = {
    onSelect: (id) => select(id, true),
    onOpenSubmap: openSubmap,
    onInspect: (id) => showMapSelection(id, 'details'),
    onCollapse: toggleGroup,
    onMove: (id, x, y) => {
      submitOps([{ op: 'update', kind: 'node', id, values: { x, y } }], t('Move the element'));
    },
    onZoom: setZoom,
  };
  useEffect(() => {
    if (!graphVisible || !host.current) return;
    const g = new Graph(
      host.current,
      Object.fromEntries(Object.keys(hooks.current).map((k) => [k, (...v) => hooks.current[k](...v)])),
    );
    graph.current = g;
    fitNext.current = true;
    function remember() {
      const viewport = g.viewport();
      if (viewport) saveView(cameraKey, viewport);
    }
    window.addEventListener('pagehide', remember);
    return () => {
      remember();
      window.removeEventListener('pagehide', remember);
      g.destroy();
      graph.current = null;
    };
  }, [graphVisible, cameraKey]);
  useEffect(() => {
    const g = graph.current;
    if (!g) return;
    g.render({
      ...level,
      groupIndex,
      editable: editing && !busy,
      compactAssumptions,
      selected,
      moveReplay,
      collapsed,
      compactGroups: project.nodes.length > 100,
      style,
      query: search || owner,
      matchingIds,
      work,
      highlight,
    });
    const moves = g.model.positionChanges;
    setVisibleMoves((previous) => previous.size === moves.length && moves.every(({ id }) => previous.has(id))
      ? previous : new Set(moves.map(({ id }) => id)));
    if (fitNext.current && (project.nodes.length || changes.length)) {
      const viewport = readView(cameraKey, null);
      const loadedLocation =
        pid === (query.get('project') || 'orders') && (review?.id ?? null) === query.get('proposal');
      if (viewport && [viewport.x, viewport.y, viewport.zoom].every(Number.isFinite)) {
        g.restore(viewport);
        if (restoreReloadCamera.current && loadedLocation) initialFocus.current = null;
      } else g.fit(review ? 'changes' : 'all');
      if (loadedLocation) restoreReloadCamera.current = false;
      fitNext.current = false;
    }
    if (fitAfterFold.current) {
      fitAfterFold.current = false;
      g.fit();
    }
    if (
      initialFocus.current &&
      initialFocus.current === selected &&
      (level.nodes.some((node) => node.id === selected) ||
        level.edges.some((edge) => edge.id === selected) ||
        level.changes.some((change) => change.id === selected))
    ) {
      g.focus(selected);
      initialFocus.current = null;
    }
  }, [
    level,
    groupIndex,
    compactAssumptions,
    editing,
    busy,
    project,
    changes,
    selected,
    moveReplay,
    collapsed,
    style,
    search,
    matchingIds,
    owner,
    work,
    highlight,
    graphVisible,
    drawer,
    cameraKey,
  ]);
  // Apply a tree selection after the destination graph and its inspector have rendered.
  // A fresh request also recentres a row selected again after manually panning away.
  useEffect(() => {
    if (!treeCamera) return;
    const g = graph.current;
    if (g && graphVisible && inside === treeCamera.level) {
      if (treeCamera.id === null) g.fit('tree');
      else g.focus(treeCamera.id, { fromTree: true });
    }
    setTreeCamera(null);
  }, [treeCamera, graphVisible, inside]);
  async function copyLink() {
    try {
      await navigator.clipboard.writeText(
        location.origin +
          '/?' +
          new URLSearchParams({
            project: pid,
            ...(inside ? { inside } : {}),
            ...(selected ? { element: selected } : {}),
            ...(review && drawer === 'details' ? { detail: '1' } : {}),
            ...(review ? { proposal: review.id } : {}),
          }),
      );
      msg(t('Copied the link.'));
    } catch {
      setModal('share');
    }
  }
  function openEditor(element, preset = {}) {
    if (!editing || busy) return;
    setError('');
    setEditable(element);
    setEditorPreset({ parentId: inside, ...preset });
    setModal('editor');
  }
  const visibleTasks = project.tasks.filter(
    (task) =>
      (!owner || task.owner === owner) &&
      (!search || [task.label, task.id, task.owner].join(' ').toLowerCase().includes(search.toLowerCase())),
  );
  const setOpenModal = (m) => {
    setMenu(false);
    setModal(m);
    setError('');
  };
  const latest = list.find((p) => p.id === review?.id);
  const agentItem = review
    ? item || trail.at(-1)
    : [...publishedProject.nodes, ...publishedProject.edges].find((el) => el.id === (selected || inside));
  const outdated =
    review &&
    (conflict || review.base_revision !== publishedProject.revision || (latest && latest.version !== review.version));
  return (
    <div className={'app ' + (compact ? 'rail-compact ' : '') + (agentOpen ? 'agent-open ' : '') + (page === 'map' ? 'map-workspace' : '')}>
      <aside
        id="navigation"
        aria-label={t('Navigation of the project')}
        className={'sidebar ' + (menu ? 'mobile-open' : '')}
      >
        <div className="brand" title="Tenetmap">
          <img src="/mark.svg" alt="Tenetmap" />
          <span aria-hidden="true">Tenetmap</span>
        </div>
        <ProjectSwitcher projects={projects} current={pid} waiting={inbox?.counts} onSwitch={switchProject}
          onNew={() => setOpenModal('new')} onSettings={() => navigate('settings')} />
        {legacyMap && (
        <div className="navgroup">
          <section className="sidebar-explorer" aria-label={t('Menu of the project map')}>
            <div className="sidebar-map-heading">
              <Nav
                icon={Workflow}
                active={page === 'map'}
                onClick={() => {
                  if (!menu) setCompact(false);
                  setSidebarMapOpen(true);
                  navigate('map');
                  if (!emptyWorkspace) openSubmap(null);
                }}
              >
                {t('Project map')}
              </Nav>
              <button type="button" className="sidebar-map-toggle"
                aria-label={sidebarMapOpen ? t('Collapse the map menu') : t('Expand the map menu')}
                aria-controls="sidebar-map-children" aria-expanded={sidebarMapOpen}
                onClick={() => setSidebarMapOpen((open) => !open)}>
                {sidebarMapOpen ? <ChevronDown size={15} /> : <ChevronRight size={15} />}
              </button>
            </div>
            <div id="sidebar-map-children" hidden={!sidebarMapOpen}>
              <SidebarMapTree key={pid} nodes={modelNodes} inside={inside} selected={selected} active={page === 'map'}
                tasks={publishedProject.tasks} onTasks={showTreeTasks}
                visible={sidebarMapOpen && (!compact || menu)}
                onOpen={openTreeDiagram}
                onGroup={(id) => { navigate('map'); chooseHierarchyGroup(id); }}
                onNode={(id) => focus(id, { fromHierarchy: true })} />
            </div>
          </section>
          <Nav
            icon={GitPullRequest}
            active={page === 'proposals'}
            count={list.filter((p) => p.project_id === pid && p.status === 'pending').length}
            onClick={() => navigate('proposals')}
          >
            {t('Proposals')}
          </Nav>
          <Nav icon={History} active={page === 'history'} onClick={() => navigate('history')}>
            {t('History')}
          </Nav>
        </div>
        )}
        {!emptyWorkspace && (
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
        {page !== 'map' && (
          <div className="topbar">
            <div className="breadcrumbbar">
              {toggleNav}
              <nav className="crumb" aria-label={t('Where you are')}>
                <Layers size={15} aria-hidden="true" /> {t('Workshop')} <ChevronRight size={13} aria-hidden="true" />
                <span className="crumb-project">{project.name}</span> <ChevronRight size={13} aria-hidden="true" />
                <h1 className="crumb-page">
                  {
                    {
                      work: t('Team work'),
                      board: t('Task board'),
                      deps: t('Task dependencies'),
                      history: t('History of the project'),
                      proposals: t('Proposed changes'),
                      assumptions: t('Assumptions of the project'),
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
              {page === 'assumptions' && editButton}
              {page === 'assumptions' && editing && (
                <Btn
                  icon={Plus}
                  className="primary small"
                  disabled={!publishedProject.revision || busy}
                  onClick={() => openEditor(null, { parentId: null, initialType: 'assumption' })}
                >
                  {t('Add an assumption')}
                </Btn>
              )}
              <InboxMenu inbox={inbox} current={pid} onOpen={openInboxItem} />
              {page !== 'assumptions' && !agentOpen && (
                <Btn icon={Sparkles} className="primary small agentbutton" onClick={openAgent}>
                  {t('Assistant')}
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
          {!draft.record && draft.storageWarning && (
            <p className="alert" role="alert">
              {draft.storageWarning}
            </p>
          )}
          {draft.record && !review && ['map', 'assumptions'].includes(page) && (
            <section className="draftbar" aria-label={t('Working draft')}>
              <span className="draftlabel" role="status">
                <Pencil size={14} /> {t('Draft')} <b>{draft.operations.length}</b>
              </span>
              <div className="drafttools">
                <Btn
                  className="small"
                  icon={Undo2}
                  disabled={!editing || busy || !draft.record.batches.length}
                  onClick={draft.undo}
                  title={t('Undo the last edit')}
                  aria-label={t('Undo the last edit')}
                >
                  {t('Undo')}
                </Btn>
                <Btn className="small" disabled={!editing || busy} onClick={() => setOpenModal('discard')}>
                  {t('Discard the draft')}
                </Btn>
                <Btn
                  className="small primary"
                  disabled={busy || !draft.operations.length || !publishedProject.revision}
                  onClick={reviewManual}
                >
                  {forkRequired
                    ? t('Review as a new proposal')
                    : staleDraft
                      ? t('Compare with the current map')
                      : t('Review the changes')}
                </Btn>
              </div>
              {forkRequired && (
                <small>{t('The earlier proposal has another version now or was decided.')}</small>
              )}
              {staleDraft && (
                <small>
                  {t('The map is at revision r{revision} now. Check the differences before publishing.', {
                    revision: publishedProject.revision,
                  })}
                </small>
              )}
              {draft.storageWarning && <small role="alert">{draft.storageWarning}</small>}
            </section>
          )}
          {!snapshot ? (
            <div className="loading">
              <LoaderCircle size={22} /> {t('Loading the map…')}
            </div>
          ) : (
            <>
              {page === 'map' && emptyWorkspace && (
                <section className="projects-empty">
                  <div className="projects-empty-navigation">{toggleNav}</div>
                  <h1>{t('No projects')}</h1>
                  <Btn className="primary" icon={Plus} onClick={() => setOpenModal('new')}>{t('New project')}</Btn>
                </section>
              )}
              {page === 'map' && !emptyWorkspace && (
                <>
                  <section className="board">
                    <div className="boardbar">
                      <div className="boardtitle">
                        {toggleNav}
                        <div className="titlemark">
                          <Workflow size={17} />
                        </div>
                        {inside ? (
                          <nav className="submap-path" aria-label={t('Level of the map')}>
                            <button
                              aria-label={t('Back to the main map')}
                              title={project.name}
                              onClick={() => openSubmap(null)}
                            >
                              {project.name}
                            </button>
                            {trail.map((n, i) => (
                              <React.Fragment key={n.id}>
                                <ChevronRight size={13} />
                                {i === trail.length - 1 ? (
                                  <h1 title={n.label}>{n.label}</h1>
                                ) : (
                                  <button title={n.label} onClick={() => openSubmap(n.id)}>
                                    {n.label}
                                  </button>
                                )}
                              </React.Fragment>
                            ))}
                          </nav>
                        ) : (
                          <h1>{project.name}</h1>
                        )}
                        {!review && publishedProject.revision > 0 && (
                          <ProjectMenu name={publishedProject.name} disabled={busy}
                            onSettings={() => navigate('settings')}
                            onExport={() => exportProject(publishedProject.id)}
                            onDelete={() => {
                              setDeleteTarget({ id: publishedProject.id, name: publishedProject.name, revision: publishedProject.revision });
                              setDeleteTyped('');
                              setOpenModal('delete-project');
                            }} />
                        )}
                      </div>
                      <div className="boardtools">
                        {editButton}
                        {!review && !inside && (
                          <Btn
                            icon={Activity}
                            className="small"
                            title={t('Activity of the project')}
                            aria-label={t('Activity of the project')}
                            aria-expanded={drawer === 'activity'}
                            onClick={() => setDrawer(drawer === 'activity' ? '' : 'activity')}
                          >
                            <span>{t('Activity')}</span>
                          </Btn>
                        )}
                        {!review && !inside && tagIndex.labels.size > 0 && (
                          <Btn
                            className={'small' + (activeTags.length ? ' filter-on' : '')}
                            icon={ListFilter}
                            aria-label={t('Filter by tags')}
                            title={t('Filter by tags')}
                            onClick={() => setOpenModal('tags')}
                          >
                            <span>{t('Tags')}{activeTags.length ? ' · ' + activeTags.length : ''}</span>
                          </Btn>
                        )}
                        {editing && !sequenceView && (
                          <Btn
                            icon={Layers}
                            className="small"
                            title={t('Add a subdiagram')}
                            aria-label={t('Add a subdiagram')}
                            disabled={busy || !publishedProject.revision}
                            onClick={() => setOpenModal('diagram')}
                          >
                            <span>{t('Subdiagram')}</span>
                          </Btn>
                        )}
                        {editing && rulesView && (
                          <Btn
                            icon={Link2}
                            className="small"
                            title={t('Link an existing node')}
                            aria-label={t('Link an existing node')}
                            disabled={busy}
                            onClick={() => setOpenModal('attach-rule')}
                          >
                            <span>{t('Link a node')}</span>
                          </Btn>
                        )}
                        <div className="searchbox">
                          <Search size={15} />
                          <input
                            ref={searchBox}
                            placeholder={t('Find an element…')}
                            aria-label={t('Find an element')}
                            value={search}
                            onChange={(e) => setSearch(e.target.value)}
                            onKeyDown={(e) => {
                              if (e.key === 'Escape') setSearch('');
                              if (e.key === 'Enter' && searchResults[0]) {
                                focus(searchResults[0].id);
                                setSearch('');
                              }
                            }}
                          />
                          {!search && <kbd>⌘ K</kbd>}
                          {search.trim() && (
                            <MapSearchResults
                              key={search}
                              results={searchResults}
                              onSelect={(id) => {
                                focus(id);
                                setSearch('');
                              }}
                            />
                          )}
                        </div>
                        {editing && !sequenceView && (
                          <Btn
                            className="small"
                            icon={Plus}
                            disabled={!!review || busy || !publishedProject.revision}
                            onClick={() => openEditor(null, rulesView ? { initialType: 'assumption' } : {})}
                            aria-label={rulesView ? t('Add an assumption') : t('Add a node')}
                            title={rulesView ? t('Add an assumption') : t('Add a node or a transition')}
                          >
                            <span>{rulesView ? t('Assumption') : t('Node')}</span>
                          </Btn>
                        )}
                        <InboxMenu inbox={inbox} current={pid} onOpen={openInboxItem} />
                        {!agentOpen && (
                          <Btn
                            icon={Sparkles}
                            className="primary agentbutton"
                            aria-label={t('Assistant')}
                            onClick={openAgent}
                          >
                            <span>{t('Assistant')}</span>
                          </Btn>
                        )}
                      </div>
                    </div>
                    <div className={'boardbody ' + (drawer ? 'with-panel' : '')}>
                      <div className="mapcol">
                        <MapTabs
                          tabs={tabs}
                          activeId={inside}
                          onActivate={openSubmap}
                          onClose={closeMapTab}
                        />
                        {sequenceView ? (
                          <SequenceDiagram
                            diagram={currentDiagram}
                            onEdit={openEditor}
                            editable={editing && !busy}
                          />
                        ) : (
                          <>
                            <div className="mapwrap">
                              <div className="mapgraph" ref={host} />
                              <div className="viewbadge">
                                <span className={review ? 'preview-dot' : 'online'} />
                                {review
                                  ? t('Draft · v{version}', { version: review.version })
                                  : !inside
                                    ? t('Main map')
                                    : rulesView
                                      ? t('Map of assumptions')
                                      : currentDiagram
                                        ? t('Flow diagram')
                                        : t('Subdiagram')}
                              </div>
                              {!review && (work.size > 0 || workFilter) && (
                                <WorkLens value={workFilter} lenses={lenses} onChange={setWorkFilter} />
                              )}
                              {inside &&
                                !level.nodes.length &&
                                !level.changes.some((c) => c.kind === 'node') && (
                                  <div className="empty-submap">
                                    <Network size={25} />
                                    <h3>
                                      {rulesView
                                        ? t('No assumptions in this diagram')
                                        : currentDiagram
                                          ? t('The diagram is empty')
                                          : t('The subdiagram is empty')}
                                    </h3>
                                    {editing && (
                                      <Btn
                                        icon={Plus}
                                        onClick={() =>
                                          openEditor(null, rulesView ? { initialType: 'assumption' } : {})
                                        }
                                      >
                                        {rulesView ? t('Add the first assumption') : t('Add the first node')}
                                      </Btn>
                                    )}
                                  </div>
                                )}
                              <div className="map-tools-row">
                                <div className="mapcontrols">
                                  <button
                                    aria-label={t('Zoom out')}
                                    title={t('Zoom out')}
                                    onClick={() => graph.current?.zoom(0.83)}
                                  >
                                    <Minus size={15} />
                                  </button>
                                  <span>{zoom}%</span>
                                  <button
                                    aria-label={t('Zoom in')}
                                    title={t('Zoom in')}
                                    onClick={() => graph.current?.zoom(1.2)}
                                  >
                                    <Plus size={15} />
                                  </button>
                                  <i />
                                  <button
                                    aria-label={t('Fit the map')}
                                    title={t('Fit the map')}
                                    onClick={() => graph.current?.fit()}
                                  >
                                    <Scan size={16} />
                                  </button>
                                  {foldable.length > 0 && (
                                    <>
                                      <i />
                                      <button
                                        aria-label={t('Collapse all groups')}
                                        title={t('Collapse all groups')}
                                        disabled={!canCollapseAll}
                                        onClick={() => foldAll(true)}
                                      >
                                        <ChevronsDownUp size={16} />
                                      </button>
                                      <button
                                        aria-label={t('Expand all groups')}
                                        title={t('Expand all groups')}
                                        disabled={!canExpandAll}
                                        onClick={() => foldAll(false)}
                                      >
                                        <ChevronsUpDown size={16} />
                                      </button>
                                    </>
                                  )}
                                </div>
                              </div>
                              {!drawer && (
                                <Btn
                                  className="floatright iconbtn"
                                  icon={PanelRightOpen}
                                  title={review ? t('Show the review of the draft') : t('Open the inspector')}
                                  aria-label={review ? t('Show the review of the draft') : t('Open the inspector')}
                                  onClick={() => setDrawer(review ? 'review' : 'details')}
                                />
                              )}
                            </div>
                            <div className="legend">
                              {editing && !rulesView && (
                                <Btn
                                  className="small connect-action"
                                  icon={GitBranch}
                                  disabled={busy || project.nodes.length < 1}
                                  aria-label={t('Connect nodes')}
                                  title={t('Connect nodes or subdiagrams')}
                                  onClick={() => openEditor(null, { initialKind: 'edge' })}
                                >
                                  {t('Connect')}
                                </Btn>
                              )}
                              <ul className="legend-types" aria-label={t('Legend of node types')}>
                                {Object.entries(nodeAppearances)
                                  .filter(([type]) => legendTypes.has(type))
                                  .map(([type, { label, icon: Icon }]) => (
                                    <li key={type} className={'legend-type kind-' + type}>
                                      <Icon size={13} aria-hidden="true" />
                                      {label}
                                    </li>
                                  ))}
                              </ul>
                              <button title={t('Map style and filters')} onClick={() => setOpenModal('prefs')}>
                                <SlidersHorizontal size={14} />
                              </button>
                            </div>
                          </>
                        )}
                      </div>
                      {drawer === 'activity' && (
                        <aside className="inspector" aria-label={t('Activity of the project')}>
                          <div className="panelhead">
                            <span>
                              <Activity size={16} /> {t('Activity of the project')}
                            </span>
                            <Btn
                              className="iconbtn"
                              aria-label={t('Close the panel')}
                              icon={X}
                              onClick={() => setDrawer('')}
                            />
                          </div>
                          <DiagramActivity
                            project={{ ...project, tasks: publishedProject.tasks }}
                            onTask={(task) => {
                              setTaskDetail(task);
                              setModal('task');
                            }}
                          />
                        </aside>
                      )}
                      {(drawer === 'review' || drawer === 'details') && (
                        <aside
                          key={drawer}
                          aria-label={drawer === 'details' ? t('Details of the element') : t('Review of the draft')}
                          className={
                            'inspector floating-inspector' +
                            (wideDetails && drawer === 'details' ? ' is-wide' : '') +
                            (drawer === 'details' && detailsAtBottom ? ' at-bottom' : '')
                          }
                        >
                          <div className={drawer === 'details' ? 'panelhead details-head' : 'panelhead'}>
                            {drawer === 'review' && (
                              <span><GitPullRequest size={16} aria-hidden="true" /> {t('Review of the draft')}</span>
                            )}
                            {drawer === 'details' && item && (
                              <span className={'kind ' + (inspectedType || 'edge')}>
                                {React.createElement(inspectedAppearance?.icon || GitBranch, {
                                  size: 12, 'aria-hidden': true,
                                })}
                                {inspectedAppearance?.label || t('Transition')}
                              </span>
                            )}
                            {drawer === 'details' && (
                              <Btn
                                className="iconbtn ask-agent"
                                icon={Sparkles}
                                aria-pressed={agentOpen}
                                aria-label={agentOpen ? t('Close the assistant') : t('Ask the assistant about this element')}
                                title={agentOpen ? t('Close the assistant') : t('Ask the assistant about this element')}
                                onClick={() => (agentOpen ? setAgentOpen(false) : openAgent())}
                              />
                            )}
                            {drawer === 'details' && (
                              <Btn
                                className="iconbtn place-details"
                                icon={detailsAtBottom ? PanelRightOpen : PanelBottom}
                                aria-label={detailsAtBottom ? t('Move the panel to the side') : t('Move the panel to the bottom')}
                                title={detailsAtBottom ? t('Move the panel to the side') : t('Move the panel to the bottom')}
                                onClick={() => {
                                  localStorage.setItem('details-bottom', String(!detailsAtBottom));
                                  setDetailsAtBottom(!detailsAtBottom);
                                }}
                              />
                            )}
                            {drawer === 'details' && (
                              <Btn
                                className="iconbtn size-details"
                                icon={wideDetails ? Minimize2 : Maximize2}
                                aria-label={wideDetails ? t('Make the panel smaller') : t('Make the panel larger')}
                                title={wideDetails ? t('Make the panel smaller') : t('Make the panel larger')}
                                onClick={() => setWideDetails(!wideDetails)}
                              />
                            )}
                            <button
                              className="iconbtn"
                              aria-label={t('Close the panel')}
                              onClick={() => {
                                if (drawer === 'review') closeReview();
                                else {
                                  setDrawer(review ? 'review' : '');
                                  graph.current?.host.focus({ preventScroll: true });
                                }
                              }}
                            >
                              <X size={15} />
                            </button>
                          </div>
                          {drawer === 'details' &&
                            (item ? (
                              <>
                                <div className="inspecttitle">
                                  <h2>{item.label || (item.source
                                    ? (nodeNames.get(item.source) || item.source) + ' → ' + (nodeNames.get(item.target) || item.target)
                                    : item.id)}</h2>
                                  <NodeTags item={item} />
                                  <code>{item.id}</code>
                                </div>
                                <div className="tabs">
                                  <button
                                    className={tab === 'desc' ? 'sel' : ''}
                                    onClick={() => setTab('desc')}
                                  >
                                    {t('Details')}
                                  </button>
                                  <button
                                    className={tab === 'tasks' ? 'sel' : ''}
                                    onClick={() => setTab('tasks')}
                                  >
                                    {t('Tasks')} <b>{related.length}</b>
                                    {itemQuestions.some((q) => q.status === 'open') && (
                                      <i className="tabdot" title={t('A question from an agent waits for an answer')} />
                                    )}
                                  </button>
                                </div>
                                <div className="inside">
                                  {tab === 'desc' ? (
                                    <>
                                      {item.sequence && (
                                        <Sequence sequence={item.sequence} title={item.label} />
                                      )}
                                      <h4>{t('Description')}</h4>
                                      <p className="element-description">
                                        {item.description || t('No description.')}
                                      </p>
                                      {item.source && (
                                        <>
                                          <h4>{t('Transition')}</h4>
                                          <p>
                                            {elementBy(item.source)?.label} → {elementBy(item.target)?.label}
                                          </p>
                                          <h4>{t('Condition')}</h4>
                                          <p>{item.condition || t('No condition')}</p>
                                        </>
                                      )}
                                      {item.owner && (
                                        <>
                                          <h4>{t('Owner')}</h4>
                                          <span className="person">
                                            {['Codex', 'Claude'].includes(item.owner) ? (
                                              <Bot size={15} />
                                            ) : (
                                              <UsersRound size={15} />
                                            )}{' '}
                                            {item.owner}
                                          </span>
                                        </>
                                      )}
                                      <h4>
                                        {t('Assumptions')} <b>{item.assumptions?.length || 0}</b>
                                      </h4>
                                      {item.assumptions?.length ? (
                                        item.assumptions.map((a, i) => (
                                          <div className="assumption" key={i}>
                                            <CheckCheck size={14} />
                                            {a}
                                          </div>
                                        ))
                                      ) : (
                                        <p>{t('No saved assumptions.')}</p>
                                      )}
                                      <RuleStatus
                                        item={item}
                                        nodes={project.nodes}
                                        projectRule={assumptions.some((n) => n.id === item.id)}
                                        bindingCount={assumptions.filter(isBindingRule).length}
                                        onFocus={(id) => focus(id)}
                                        onShowRules={() => navigate('assumptions')}
                                      />
                                    </>
                                  ) : (
                                    <>
                                      {related.map((task) => (
                                        <TaskCard
                                          key={task.id}
                                          task={task}
                                          me={me}
                                          members={members}
                                          open={() => openTask(task)}
                                        />
                                      ))}
                                      {!related.length && <p>{t('No pinned tasks.')}</p>}
                                      {related.length > 0 && (
                                        <>
                                          <h4>{t('History of the tasks')}</h4>
                                          <TaskTimeline
                                            events={timelineEvents(publishedProject.history, related.map((task) => task.id))}
                                            taskLabel={related.length > 1 ? (id) => related.find((task) => task.id === id)?.label || id : null}
                                            onTask={(id) => { const task = related.find((x) => x.id === id); if (task) openTask(task); }}
                                            limit={15}
                                          />
                                        </>
                                      )}
                                      {itemQuestions.length > 0 && (
                                        <>
                                          <h4>{t('Questions from agents')}</h4>
                                          <QuestionList questions={itemQuestions} {...questionProps} showElement={false} />
                                        </>
                                      )}
                                    </>
                                  )}
                                </div>
                                {item.type && (editing || hasSubmap) && (
                                  <Btn
                                    className="submap-action small"
                                    icon={Network}
                                    onClick={() => openSubmap(item.id, undefined, null)}
                                  >
                                    {hasSubmap ? t('Open the subdiagram') : t('Create the subdiagram')}
                                  </Btn>
                                )}
                                <div className="panelfoot">
                                  {editing && (
                                    <Btn
                                      className="small"
                                      icon={Pencil}
                                      disabled={!!review || busy}
                                      onClick={() => openEditor(item)}
                                    >
                                      {t('Edit')}
                                    </Btn>
                                  )}
                                  <Btn className="small" icon={Link2} onClick={copyLink}>
                                    {t('Copy the link')}
                                  </Btn>
                                </div>
                              </>
                            ) : (
                              <div className="inside">
                                <p>{t('Choose a node or an arrow on the map.')}</p>
                              </div>
                            ))}
                          {drawer === 'review' && review && (
                            <div className="inside reviewpanel">
                              <div className="reviewmeta">
                                <Status value={review.status} />
                                <code>v{review.version}</code>
                              </div>
                              <h3>{review.reason}</h3>
                              <p>
                                {review.author} · {t('base revision r{revision}', { revision: review.base_revision })}
                              </p>
                              <div className="diffcounts">
                                {['add', 'update', 'remove'].map((k, i) => (
                                  <span key={k} className={k}>
                                    {['+', '~', '−'][i]}{' '}
                                    {
                                      review.changes.filter(
                                        (c) => (!c.before ? 'add' : !c.after ? 'remove' : 'update') === k,
                                      ).length
                                    }
                                  </span>
                                ))}
                              </div>
                              {review.rule_changes?.length > 0 && (
                                <RuleChanges changes={review.rule_changes} onFocus={focus} />
                              )}
                              {review.changes.map((c) => (
                                <Diff
                                  key={c.kind + c.id}
                                  change={c}
                                  selected={c.id === selected}
                                  compactMove={multipleMoves}
                                  onFocus={() => focus(c.id)}
                                  onReplay={!sequenceView && visibleMoves.has(c.id) ? () => replayPositionChange(c.id) : null}
                                  parentLabel={(id) => nodeNames.get(id) ?? id ?? t('Main map')}
                                />
                              ))}
                              {review.feedback && <div className="assumption">{t('Feedback: {text}', { text: review.feedback })}</div>}
                              {isActive(review) && (
                                <div className="reviewactions">
                                  {latest &&
                                  (latest.status !== review.status || latest.version !== review.version) ? (
                                    <Btn onClick={() => fetchReview(latest)}>{t('Open the current version')}</Btn>
                                  ) : outdated ? (
                                    <Btn disabled={busy} onClick={() => decide('rebase')}>
                                      {t('Compare with the current map')}
                                    </Btn>
                                  ) : (
                                    review.status === 'pending' && (
                                      <>
                                        {review.rule_changes?.length > 0 && (
                                          <label className="rule-confirm">
                                            <input
                                              type="checkbox"
                                              checked={confirmRules}
                                              onChange={(e) => setConfirmRules(e.target.checked)}
                                            />
                                            <span>
                                              {t(
                                                'I understand that approval changes the binding assumptions ({count}). Agents will get the new version.',
                                                { count: review.rule_changes.length },
                                              )}
                                            </span>
                                          </label>
                                        )}
                                        <Btn
                                          disabled={busy || (review.rule_changes?.length > 0 && !confirmRules)}
                                          className="primary"
                                          icon={Check}
                                          onClick={() => decide('approve')}
                                        >
                                          {t('Approve version {version}', { version: review.version })}
                                        </Btn>
                                      </>
                                    )
                                  )}
                                  {(review.source === 'ui' || isLocalReviewer(review.author)) &&
                                    !outdated &&
                                    !draft.record &&
                                    publishedProject.revision > 0 &&
                                    (!latest || isActive(latest)) && (
                                      <Btn disabled={busy} icon={Pencil} onClick={continueManual}>
                                        {t('Continue editing')}
                                      </Btn>
                                    )}
                                  {review.status === 'pending' && (
                                    <>
                                      <textarea
                                        aria-label={t('Feedback for the author')}
                                        placeholder={t('Feedback for the author…')}
                                        value={feedback}
                                        onChange={(e) => setFeedback(e.target.value)}
                                      />
                                      <Btn
                                        disabled={busy || !feedback.trim()}
                                        onClick={() => decide('request_changes')}
                                      >
                                        {t('Request changes')}
                                      </Btn>
                                    </>
                                  )}
                                  {DRAFT_AGENTS.includes(review.author) && (
                                    <Btn
                                      disabled={busy}
                                      onClick={() => {
                                        setProvider(draftAgent(review.author));
                                        setPrompt(review.feedback || review.reason);
                                        openAgent();
                                      }}
                                    >
                                      {t('Revise with the agent')}
                                    </Btn>
                                  )}
                                  <Btn disabled={busy} className="danger" onClick={() => decide('reject')}>
                                    {t('Reject the draft')}
                                  </Btn>
                                </div>
                              )}
                            </div>
                          )}
                        </aside>
                      )}
                    </div>
                  </section>
                </>
              )}
              {page === 'assumptions' && (
                <section className="listboard" aria-label={t('Assumptions on the main map')}>
                  {assumptions.length ? (
                    assumptions.map((node) => (
                      <article key={node.id} className="assumption-row">
                        <AssumptionIcon size={18} />
                        <div>
                          <h2>{node.label}</h2>
                          <RuleBadge node={node} />
                          {node.description && <p>{node.description}</p>}
                        </div>
                        {editing && (
                          <Btn className="small" icon={Pencil} onClick={() => openEditor(node)}>
                            {t('Edit')}
                          </Btn>
                        )}
                        <Btn
                          className="small"
                          icon={ArrowUpRight}
                          onClick={() => {
                            if (!readLegacyMap()) return showInSystem(node.id);
                            initialFocus.current = node.id;
                            setPage('map');
                            const parent = levelFor(node.id);
                            setInsideId(parent);
                            if (!parent) setTags([]);
                            setSelected(node.id);
                            setDrawer('details');
                            url(pid, node.id, null, parent);
                          }}
                        >
                          {t('Show on the map')}
                        </Btn>
                      </article>
                    ))
                  ) : (
                    <div className="empty">
                      <AssumptionIcon />
                      <h3>{t('The project has no assumptions')}</h3>
                      <p>{t('Add a rule that applies to the whole project. It also shows as a node on the main map.')}</p>
                    </div>
                  )}
                </section>
              )}
              {page === 'system' && snapshot && (
                <SystemPage pid={pid} project={publishedProject} tasks={publishedProject.tasks} questions={publishedProject.questions} members={members} me={me} busy={busy} onOpenTask={(task) => openTask(task)}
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
                        activeList.filter(
                          (p) => p.status === 'pending' && p.source !== 'ui' && !isLocalReviewer(p.author),
                        ).length
                      }
                      onDrafts={() => {
                        if (readLegacyMap()) return navigate('proposals');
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
                  {item && (
                    <Btn className="returnlink" icon={ArrowLeft} onClick={() => (readLegacyMap() ? setPage('map') : showInSystem(item.id))}>
                      {t('Back to the element “{label}”', { label: item.label || item.id })}
                    </Btn>
                  )}
                </section>
              )}
              {page === 'agents' && <AgentAccessPage />}
              {page === 'settings' && snapshot && !emptyWorkspace && (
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
              {page === 'people' && snapshot && (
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
              {page === 'proposals' && (
                <ProposalList proposals={list} pid={pid} projectName={project.name}
                  renderStatus={(value) => <Status value={value} />} onOpen={fetchReview} />
              )}
              {page === 'history' && (
                <section className="listboard">
                  <div className="listbar">
                    <h2>{t('Activity of the project')}</h2>
                  </div>
                  {[...project.history].reverse().map((h, i) => (
                    <div className="hist" key={i}>
                      <span className="listicon">
                        <History size={17} />
                      </span>
                      <div>
                        <strong>
                          {h.reason ||
                            h.note ||
                            h.result ||
                            (TASK_EVENTS[h.event] ? TASK_EVENTS[h.event] + (h.label ? ': ' + h.label : '') : h.event)}
                        </strong>
                        <small>
                          {h.author || h.actor} {h.reviewer ? ' · ' + t('approved by {name}', { name: h.reviewer }) : ''} ·{' '}
                          {stamp(h.time)}
                        </small>
                        {h.rule_changes?.length > 0 && (
                          <span className="rule-badge" title={h.rule_changes.map((c) => c.label).join('\n')}>
                            <WarnIcon size={12} /> {t('Changed assumptions: {count}', { count: h.rule_changes.length })}
                          </span>
                        )}
                        {h.proposal_id && (
                          <button
                            className="textbtn"
                            onClick={() =>
                              run(async () =>
                                showReview(
                                  await api('/api/proposal?id=' + encodeURIComponent(h.proposal_id)),
                                ),
                              )
                            }
                          >
                            {t('See the changes')} <ArrowUpRight size={12} />
                          </button>
                        )}
                      </div>
                    </div>
                  ))}
                  {!project.history.length && (
                    <div className="empty">
                      <History />
                      <h3>{t('The history is empty')}</h3>
                      <p>{t('The first decision to accept a draft shows up here.')}</p>
                    </div>
                  )}
                </section>
              )}
            </>
          )}
        </main>
      </div>
      {(page === 'map' || AGENT_PAGES.includes(page)) && agentOpen && (
        <AgentPanel
          provider={provider}
          setProvider={setProvider}
          providers={snapshot?.providers || [DEMO_AGENTS[0]]}
          scope={scope}
          setScope={setScope}
          project={publishedProject}
          // On the task pages nothing on the map is chosen, so the assistant asks about the whole project there.
          item={page === 'map' ? agentItem : null}
          task={modal === 'task' ? taskDetail : null}
          hasManualDraft={!!draft.record && !review}
          prompt={prompt}
          setPrompt={setPrompt}
          pending={busy}
          onSubmit={plan}
          onClose={() => setAgentOpen(false)}
          onSelectDefault={() => {
            if (publishedProject.nodes.length) {
              setSelected(publishedProject.nodes[0].id);
              setScope('selected');
            }
          }}
          review={review}
          onReview={() => setDrawer('review')}
          onConfigure={() => navigate('agents')}
          parentId={page === 'map' && publishedProject.nodes.some((n) => n.id === inside) ? inside : null}
          onChanged={() => reload(pid).catch(() => {})}
          onOpenDraft={(id) => run(async () => showReview(await api('/api/proposal?id=' + encodeURIComponent(id))))}
          onOpenTask={(id) => {
            const task = publishedProject.tasks.find((item) => item.id === id);
            if (task) openTask(task);
            else msg(t('The task shows up after the map refreshes.'));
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
              prefs: t('View settings'),
              'user-settings': t('Your settings'),
              editor: t('Map editor'),
              discard: t('Discard the local changes?'),
              task: t('Task'),
              share: t('Link to the element'),
              new: t('New project'),
              'delete-project': t('Delete the project “{name}”?', { name: deleteTarget?.name }),
              diagram: t('New subdiagram'),
              tags: t('Filter by tags'),
              'attach-rule': t('Link an existing node'),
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
          {modal === 'diagram' && (
            <DiagramForm
              project={project}
              parentId={inside}
              onSubmit={submitOps}
              onClose={() => setModal('')}
              busy={busy}
            />
          )}
          {modal === 'tags' && (
            <MapFilters
              index={tagIndex}
              active={activeTags}
              onChange={setTags}
              onClose={() => setModal('')}
            />
          )}
          {modal === 'attach-rule' && rulesView && (
            <AttachAssumptions project={project} hub={parentNode} onSubmit={submitOps} />
          )}
          {modal === 'discard' && (
            <>
              <p>{t('The changes made in this tab since the last preview will be removed.')}</p>
              <div className="formactions">
                <Btn onClick={() => setModal('')}>{t('Back to editing')}</Btn>
                <Btn
                  className="danger"
                  onClick={() => {
                    draft.clear();
                    setModal('');
                    setSelected(null);
                    const parent =
                      trail.filter((n) => publishedProject.nodes.some((p) => p.id === n.id)).at(-1)?.id ||
                      null;
                    setInsideId(parent);
                    url(pid, null, null, parent);
                  }}
                >
                  {t('Discard the changes')}
                </Btn>
              </div>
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
          {modal === 'prefs' && (
            <>
              <label className="field">
                {t('Diagram style')}
                <select value={style} onChange={(e) => setStyle(e.target.value)}>
                  <option value="cards">{t('Cards')}</option>
                  <option value="scheme">{t('Schematic')}</option>
                </select>
              </label>
              <label className="field">
                {t('Highlight an assignee')}
                <select value={owner} onChange={(e) => setOwner(e.target.value)}>
                  <option value="">{t('Everyone')}</option>
                  {names.map((n) => (
                    <option key={n}>{n}</option>
                  ))}
                </select>
              </label>
            </>
          )}
          {modal === 'editor' && (
            <MapEditor
              project={project}
              element={editable}
              {...editorPreset}
              busy={busy}
              onSubmit={submitOps}
              onClose={() => setModal('')}
            />
          )}
          {modal === 'share' && (
            <input
              aria-label={t('Address of the element')}
              readOnly
              value={location.href}
              onFocus={(e) => e.target.select()}
            />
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
              onFocusElement={showTaskAnchor}
              onProposal={(id) => {
                setModal('');
                fetchReview({ id });
              }}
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
            <form onSubmit={(e) => plan(e, true)}>
              <label className="field">
                {t('Name of the project')}
                <input
                  required
                  value={newName}
                  onChange={(e) => setNewName(e.target.value)}
                  placeholder={t('e.g. Ticket handling')}
                />
              </label>
              <label className="field">
                {t('Agent')}
                <select value={provider} onChange={(e) => setProvider(e.target.value)}>
                  {[DEMO_AGENTS[0], 'Codex', 'Claude'].map((p) => (
                    <option key={p} value={p} disabled={!snapshot.providers?.includes(p)}>
                      {agentLabel(p)}
                      {snapshot.providers?.includes(p) ? '' : ' · ' + t('needs the agents image')}
                    </option>
                  ))}
                </select>
              </label>
              <label className="field">
                {DEMO_AGENTS.includes(provider) ? t('Steps separated by arrows →') : t('Describe the flow')}
                <textarea required rows="3" value={newSteps} onChange={(e) => setNewSteps(e.target.value)} />
              </label>
              <button className="btn primary" disabled={busy}>
                {t('Prepare a draft of the diagram')}
              </button>
            </form>
          )}
        </Modal>
      )}
    </div>
  );
}
const RULE_ACTIONS = { added: ['+', t('new')], updated: ['~', t('changed')], removed: ['−', t('removed')] };
const RULE_FIELDS = {
  label: t('name'),
  type: t('type'),
  description: t('description'),
  assumptions: t('text of the assumptions'),
  status: t('status'),
  superseded_by: t('successor'),
  rationale: t('rationale'),
  decided: t('date of the decision'),
};

function RuleChanges({ changes, onFocus }) {
  return (
    <div className="rule-alert" role="alert">
      <strong>
        <WarnIcon size={15} /> {t('This draft changes assumptions ({count})', { count: changes.length })}
      </strong>
      <p>{t('Agents follow these rules. Check each item before you approve.')}</p>
      <ul>
        {changes.map((c) => {
          const [sign, word] = RULE_ACTIONS[c.action] || ['•', c.action];
          const fields =
            c.action === 'updated' && c.fields?.length
              ? ' · ' + c.fields.map((f) => RULE_FIELDS[f] || f).join(', ')
              : '';
          return (
            <li key={c.scope + c.id}>
              <button className="textbtn" onClick={() => onFocus(c.id)}>
                <span className={'rule-sign ' + c.action}>{sign}</span> {c.label || c.id}
              </button>
              <small>
                {c.scope === 'project' ? t('assumption of the project') : t('assumptions of the step')} · {word}
                {fields}
              </small>
            </li>
          );
        })}
      </ul>
    </div>
  );
}

function Diff({ change: c, selected, compactMove, onFocus, onReplay, parentLabel }) {
  const [expanded, setExpanded] = useState(false);
  const mode = !c.before ? 'add' : !c.after ? 'remove' : 'update',
    obj = c.after || c.before;
  // The server drops empty fields, so a cleared value (e.g. a rule that binds again) exists only in `before`.
  const fields = [...new Set([...Object.keys(c.before || {}), ...Object.keys(obj)])].filter(
    (k) => k !== 'id' && JSON.stringify(c.before?.[k] ?? null) !== JSON.stringify(c.after?.[k] ?? null),
  );
  const positionChanged = c.kind === 'node' && mode === 'update' &&
    (c.before.x !== c.after.x || c.before.y !== c.after.y);
  const parentChanged = c.kind === 'node' && mode === 'update' && (c.before.parent ?? null) !== (c.after.parent ?? null);
  const details = fields.filter((k) => !(positionChanged && (k === 'x' || k === 'y')) && !(parentChanged && k === 'parent'));
  const moved = positionChanged || parentChanged;
  const moveOnly = moved && !details.length;
  function fmt(x, key) {
    if (key === 'type' && nodeTypes[x]) return nodeTypes[x].label;
    if (key === 'status') return RULE_STATUS_LABELS[x || 'accepted'];
    if (key === 'superseded_by' && x) return parentLabel(x);
    if (key === 'decided' && x) return formatDecisionDate(x);
    if (key === 'sequence' && x) {
      return (
        <span className="diff-sequence">
          {[
            t('Participants: {names}', { names: x.participants.join(', ') }),
            ...x.messages.map((m, i) => i + 1 + '. ' + m.from + ' → ' + m.to + ' · ' + m.label),
          ].join('\n')}
        </span>
      );
    }
    return Array.isArray(x) ? x.join(' • ') || '∅' : x == null || x === '' ? '∅' : String(x);
  }
  return (
    <div className={'diff ' + (selected ? 'chosen' : '')}>
      <button
        type="button"
        aria-current={selected || undefined}
        aria-label={moveOnly ? t('Show the move · {label}', { label: obj.label || c.id }) : undefined}
        title={moveOnly ? t('Show the move on the diagram') : undefined}
        onClick={() => {
          onFocus();
          if (details.length) setExpanded(!expanded);
        }}
        aria-expanded={details.length ? expanded : undefined}
      >
        {moveOnly ? <Move className="diff-move-icon" size={15} aria-hidden="true" /> :
          <span className={mode}>{mode === 'add' ? '+' : mode === 'remove' ? '−' : '~'}</span>}
        <strong>{obj.label || c.id}</strong>
        {details.length > 0 && <ChevronDown size={14} />}
      </button>
      {moved && (!compactMove || selected) && (
        <div className="diff-position">
          {parentChanged && <p>{t('Level of the map')} · {parentLabel(c.before.parent)} → {parentLabel(c.after.parent)}</p>}
          {positionChanged && <p>{t('Position')} · ({c.before.x}, {c.before.y}) → ({c.after.x}, {c.after.y})</p>}
          {onReplay && (
            <button type="button" className="diff-replay" onClick={onReplay}
              aria-label={t('Replay the move · {label}', { label: obj.label || c.id })}>
              <RotateCcw size={13} aria-hidden="true" /> {t('Replay the move')}
            </button>
          )}
        </div>
      )}
      {expanded && details.length > 0 && (
        <div className="diffbody">
          {details.map((k) => (
            <div key={k}>
              <b>{fieldNames[k] || k}</b>
              {c.before && <del>{fmt(c.before[k], k)}</del>}
              {c.after && <ins>{fmt(c.after[k], k)}</ins>}
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
document.documentElement.lang = language;
document.title = 'Tenetmap · ' + t('Project map');
createRoot(document.getElementById('root')).render(<App />);
