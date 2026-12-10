import {
  AlertTriangle,
  Anchor,
  ArrowLeft,
  Boxes,
  Check,
  CheckCircle2,
  ChevronDown,
  Copy,
  FileText,
  FolderGit2,
  GitCompare,
  GitFork,
  Globe,
  Info,
  Map as MapIcon,
  Network,
  Plus,
  RefreshCw,
  Search,
  Trash2,
} from 'lucide-react';
import React, { useEffect, useRef, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { atlasApi } from './api.js';
import { t, tn } from '../i18n.mjs';
import { giveFocusBack } from '../shell/focus.mjs';
import Menu from '../shell/Menu.jsx';
import { usePage } from '../shell/PageContext.jsx';
import { useEscape } from '../shell/useEscape.js';
import Trans from '../Trans.jsx';
import HtmlArtifactViewer from './HtmlArtifactViewer.jsx';
import MermaidViewer from './MermaidViewer.jsx';
import ReactFlowViewer from './ReactFlowViewer.jsx';
import { anchorMatchName, hitKindName, hitSubtitle } from './searchHits.mjs';

const KIND_META = {
  html: { label: t('HTML page'), color: '#db2777' },
  reactflow: { label: 'React Flow', color: '#0f766e' },
  class_diagram: { label: t('Class diagram'), color: '#2563eb' },
  mermaid: { label: 'Mermaid', color: '#7c3aed' },
  markdown: { label: t('Report'), color: '#b45309' },
  code_report: { label: t('Code analysis'), color: '#be123c' },
};

// What a code anchor is pinned for (the targetType of an anchor), as the anchor form offers it.
const ANCHOR_TARGETS = [
  { id: 'rule', label: t('Rule') },
  { id: 'element', label: t('System element') },
  { id: 'task', label: t('Task') },
];
const anchorTargetName = (type) => ANCHOR_TARGETS.find((target) => target.id === type)?.label || type;

// A choice from a short list through the shared Menu, in place of a native <select>: the button shows the value
// (text, or else the chosen item's label) and opens the list under it, the chosen item checked. title heads the
// menu and names the button together with the chosen item ("Base branch: main").
function ChoiceButton({ title, items, value, text, onChange, className = '' }) {
  const [open, setOpen] = useState(false);
  const button = useRef(null);
  const chosen = items.find((item) => item.id === value)?.label ?? value;
  return (
    <>
      <button ref={button} type="button" className={'at-btn at-choice' + (className ? ' ' + className : '')}
        aria-haspopup="menu" aria-expanded={open} aria-label={title + ': ' + chosen} onClick={() => setOpen((was) => !was)}>
        <span className="at-choice-value">{text ?? chosen}</span>
        <ChevronDown size={12} aria-hidden="true" />
      </button>
      {open && (
        <Menu anchor={button.current} title={title} search={items.length > 8}
          items={items.map((item) => ({ ...item, checked: item.id === value }))}
          onSelect={(item) => onChange(item.id)} onClose={() => setOpen(false)} />
      )}
    </>
  );
}

function ArtifactIcon({ kind }) {
  const color = KIND_META[kind]?.color || '#52525b';
  if (kind === 'html') return <Globe size={16} style={{ color }} />;
  if (kind === 'reactflow') return <GitFork size={16} style={{ color }} />;
  if (kind === 'class_diagram') return <Boxes size={16} style={{ color }} />;
  if (kind === 'mermaid') return <Network size={16} style={{ color }} />;
  return <FileText size={16} style={{ color }} />;
}

export function DriftBadge({ drift }) {
  if (!drift || drift.status === 'unknown') return null;
  if (drift.status === 'fresh') {
    return (
      <span className="at-badge ok">
        <CheckCircle2 size={11} /> {t('up to date')}
      </span>
    );
  }
  return (
    <span className="at-badge warn">
      <AlertTriangle size={11} /> {tn('+{count} commit', '+{count} commits', drift.commitsBehind)}
    </span>
  );
}

export function RepoBindBanner({ projectId, projectName, onBound }) {
  const [pathVal, setPathVal] = useState('');
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState('');

  async function submit(e) {
    e.preventDefault();
    if (!pathVal.trim()) return;
    setBusy(true);
    setErr('');
    try {
      await atlasApi.bindRepo(projectId, pathVal.trim(), true);
      onBound?.();
    } catch (ex) {
      setErr(ex.message);
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="at-scroll">
      <div className="at-bind-box">
        <FolderGit2 size={24} className="at-bind-icon" />
        <h3 className="at-bind-title">{t('Connect a local git repository to “{project}”', { project: projectName })}</h3>
        <p className="at-bind-text">
          <Trans
            text={t('Indexing only reads the repository ({command} + full-text search + AST of Go/TS/Python). It feeds the repository docs, the code tree, the dependency graphs, the class diagrams and the MCP tools.')}
            values={{ command: <code>git ls-files</code> }}
          />
        </p>
        <form onSubmit={submit} className="at-bind-form">
          <input
            className="at-input mono"
            value={pathVal}
            onChange={(e) => setPathVal(e.target.value)}
            placeholder={t('/path/to/your/repository')}
            aria-label={t('Path to the repository')}
          />
          <button type="submit" className="at-btn primary" disabled={busy}>
            <RefreshCw size={12} className={busy ? 'spin' : ''} /> {busy ? t('Indexing…') : t('Connect and index')}
          </button>
        </form>
        {err && <div className="at-bind-error" role="alert">{err}</div>}
      </div>
    </div>
  );
}

export function ArtifactsView({ projectId, artifacts, dark, openSlug, setOpenSlug, onOpenCode, onGenerateGraph }) {
  const { params, openPage } = usePage();
  const [kindFilter, setKindFilter] = useState('all');
  const [textFilter, setTextFilter] = useState('');
  const [versions, setVersions] = useState([]);
  const [activeArt, setActiveArt] = useState(null);
  const [showMeta, setShowMeta] = useState(false);
  // The slug a link or a hit asked for that the project does not have (a typo in a note, a removed artifact): the
  // list says so over itself instead of showing as if nothing was asked.
  const [missing, setMissing] = useState('');

  useEffect(() => {
    setMissing('');
    if (!openSlug) {
      setActiveArt(null);
      setVersions([]);
      return undefined;
    }
    let active = true;
    const found = (artifacts || []).find((a) => a.slug === openSlug) || null;
    setActiveArt(found);
    atlasApi
      .getArtifact(projectId, openSlug)
      .then((res) => {
        if (!active) return;
        setVersions(res.versions || []);
        if (res.latest) setActiveArt(res.latest);
      })
      .catch(() => {
        if (active && !found) setMissing(openSlug);
      });
    return () => {
      active = false;
    };
  }, [projectId, openSlug, artifacts]);

  // openPage('atlas-artifacts', {slug}) opens that artifact, after a click and after a reload alike (a new params
  // object each time, so the same link opens it again after it was closed).
  useEffect(() => {
    if (params?.slug) setOpenSlug(params.slug);
  }, [params]);

  if (activeArt) {
    const versionName = (v) => `v${v.version} · ${String(v.createdAt || '').slice(0, 10)}`;
    return (
      <div className="at-root">
        <div className="at-subbar">
          <div className="at-file-name">
            {/* Back to the list. An artifact the address opened leaves the address too, so a reload shows the list. */}
            <button type="button" className="at-btn" onClick={() => (params?.slug ? openPage('atlas-artifacts') : setOpenSlug(null))}>
              <ArrowLeft size={13} /> {t('Artifacts')}
            </button>
            <strong className="at-art-title">{activeArt.title}</strong>
            <span className="at-badge">v{activeArt.version}</span>
            <DriftBadge drift={activeArt.drift} />
          </div>
          <div className="at-row wide">
            {versions.length > 1 && (
              <ChoiceButton
                className="mono"
                title={t('Version')}
                items={versions.map((v) => ({ id: v.id, label: versionName(v) }))}
                value={activeArt.id}
                onChange={(id) => {
                  const v = versions.find((x) => x.id === id);
                  if (v) setActiveArt(v);
                }}
              />
            )}
            <button type="button" className="at-btn" aria-expanded={showMeta} onClick={() => setShowMeta((v) => !v)}>
              <Info size={13} /> {t('Context ({count})', { count: activeArt.relatedPaths?.length || 0 })}
            </button>
          </div>
        </div>

        {showMeta && (
          <div className="at-art-meta">
            <p>{activeArt.summary}</p>
            <div className="at-chip-row">
              {(activeArt.relatedPaths || []).map((rp) => (
                <button key={rp} type="button" className="at-chip-link" onClick={() => onOpenCode({ path: rp, startLine: 1 })}>
                  {rp}
                </button>
              ))}
            </div>
          </div>
        )}

        {(activeArt.kind === 'reactflow' || activeArt.kind === 'class_diagram') && (
          <div className="at-fill">
            <ReactFlowViewer
              key={activeArt.id}
              content={activeArt.content}
              defaultDetailed={activeArt.kind === 'class_diagram'}
              dark={dark}
              onOpenCode={onOpenCode}
            />
          </div>
        )}

        {activeArt.kind === 'mermaid' && (
          <div className="at-scroll at-canvas at-art-diagram">
            <div className="at-art-diagram-body">
              <MermaidViewer code={activeArt.content.code} caption={activeArt.content.caption} dark={dark} />
            </div>
          </div>
        )}

        {activeArt.kind === 'html' && (
          <HtmlArtifactViewer projectId={projectId} artifact={activeArt} onOpenCode={onOpenCode} />
        )}

        {(activeArt.kind === 'markdown' || activeArt.kind === 'code_report') && (
          <div className="at-scroll at-art-report">
            <article className="at-prose at-art-prose">
              <ReactMarkdown remarkPlugins={[remarkGfm]}>{activeArt.content.markdown}</ReactMarkdown>
            </article>
          </div>
        )}
      </div>
    );
  }

  const list = (artifacts || [])
    .filter((a) => kindFilter === 'all' || a.kind === kindFilter)
    .filter((a) => !textFilter.trim() || `${a.title} ${a.summary} ${a.slug}`.toLowerCase().includes(textFilter.trim().toLowerCase()));

  return (
    <div className="at-root">
      <div className="at-subbar">
        <div className="at-pills">
          {['all', 'html', 'reactflow', 'class_diagram', 'mermaid', 'markdown', 'code_report'].map((k) => (
            <button key={k} type="button" className={`at-pill${kindFilter === k ? ' active' : ''}`} onClick={() => setKindFilter(k)}>
              {k === 'all' ? t('All') : KIND_META[k].label}
            </button>
          ))}
        </div>
        <div className="at-row wide">
          <div className="at-input-wrap at-art-filter">
            <Search size={13} />
            <input
              className="at-input"
              value={textFilter}
              onChange={(e) => setTextFilter(e.target.value)}
              placeholder={t('Filter the artifacts…')}
              aria-label={t('Filter the artifacts')}
            />
          </div>
          <button type="button" className="at-btn" onClick={() => onGenerateGraph('deps')}>
            <Plus size={13} /> {t('Generate a graph')}
          </button>
        </div>
      </div>

      <div className="at-scroll">
        <div className="at-center">
          {missing && (
            <p className="at-art-missing" role="alert">
              {t('No artifact {slug} in this project.', { slug: missing })}
            </p>
          )}
          <div className="at-art-intro">
            <h2>{t('Artifacts and diagrams')}</h2>
            <p>
              {t('Interactive React Flow schemes, UML class diagrams, Mermaid sequences and reports generated from the code or saved by the UI.')}
            </p>
          </div>

          {list.length === 0 ? (
            <div className="at-bind-box at-art-empty">
              <div className="at-art-empty-title">{t('No artifacts')}</div>
              <p>
                <Trans
                  text={t('Generate a graph on the Code graphs page and save it as an artifact, and agents will read it over MCP with {tool}.')}
                  values={{ tool: <code>get_artifact</code> }}
                />
              </p>
            </div>
          ) : (
            <div className="at-grid-2">
              {list.map((art) => (
                <button key={art.id} type="button" className="at-card" onClick={() => setOpenSlug(art.slug)}>
                  <div>
                    <div className="at-card-head">
                      <ArtifactIcon kind={art.kind} />
                      <DriftBadge drift={art.drift} />
                    </div>
                    <div className="at-card-title">{art.title}</div>
                    <div className="at-card-desc">{art.summary}</div>
                  </div>
                  <div className="at-card-foot">
                    <span>
                      {KIND_META[art.kind]?.label || art.kind} · v{art.version}
                    </span>
                    <span>
                      {art.sourceSha?.slice(0, 7) || '—'} · {art.createdBy}
                    </span>
                  </div>
                </button>
              ))}
            </div>
          )}
        </div>
      </div>
    </div>
  );
}

export function ElementCodeAnchors({ projectId, targetType = 'element', targetId, anchors = [], onChanged, onOpenCode }) {
  const [adding, setAdding] = useState(false);
  const [pathVal, setPathVal] = useState('');
  const [symVal, setSymVal] = useState('');
  const [saving, setSaving] = useState(false);

  const items = (anchors || []).filter((a) => a.targetId === targetId);
  const drifted = items.filter((a) => a.drift?.status === 'drifted').length;

  async function saveAnchor(e) {
    e.preventDefault();
    if (!pathVal.trim() || !projectId || !targetId) return;
    setSaving(true);
    try {
      await atlasApi.upsertAnchor({
        projectId,
        targetType,
        targetId,
        path: pathVal.trim(),
        symbol: symVal.trim(),
      });
      setPathVal('');
      setSymVal('');
      setAdding(false);
      await onChanged?.();
    } finally {
      setSaving(false);
    }
  }

  async function removeAnchor(id) {
    await atlasApi.deleteAnchor(projectId, id);
    await onChanged?.();
  }

  return (
    <div className="at-anchors">
      <div className="at-anchors-head">
        <h4>
          <Anchor size={12} /> {t('Anchors in the code')} <b>{items.length}</b>
          {drifted > 0 && <span className="at-badge warn small">{t('Code drift ({count})', { count: drifted })}</span>}
        </h4>
        <button type="button" className="at-btn compact" aria-expanded={adding} onClick={() => setAdding((v) => !v)}>
          <Plus size={11} /> {adding ? t('Cancel') : t('Pin a path')}
        </button>
      </div>

      {adding && (
        <form onSubmit={saveAnchor} className="at-anchor-form">
          <input
            className="at-input code"
            value={pathVal}
            onChange={(e) => setPathVal(e.target.value)}
            placeholder={t('Path of a file or a folder (e.g. internal/store/check.go)')}
            aria-label={t('Path of a file or a folder')}
            required
          />
          <div className="at-anchor-form-row">
            <input
              className="at-input code at-grow"
              value={symVal}
              onChange={(e) => setSymVal(e.target.value)}
              placeholder={t('Optional symbol (e.g. CheckChange)')}
              aria-label={t('Symbol (optional)')}
            />
            <button type="submit" className="at-btn primary small" disabled={saving}>
              {saving ? t('Saving…') : t('Save')}
            </button>
          </div>
        </form>
      )}

      {items.length === 0 ? (
        <p className="at-anchors-empty">{t('No pinned code: pin a path to catch the drift of the rule on changes.')}</p>
      ) : (
        <div className="at-anchor-list">
          {items.map((a) => (
            <div key={a.id} className="at-anchor-row">
              <button
                type="button"
                className="at-anchor-path"
                onClick={() => onOpenCode?.({ path: a.path, startLine: 1, symbol: a.symbol || undefined })}
                title={`${a.path}${a.symbol ? ` · ${a.symbol}` : ''}`}
              >
                {a.path}
                {a.symbol ? ` :: ${a.symbol}` : ''}
              </button>
              <DriftBadge drift={a.drift} />
              <button type="button" className="at-mini-btn" onClick={() => void removeAnchor(a.id)}
                title={t('Unpin the anchor')} aria-label={t('Unpin the anchor')}>
                <Trash2 size={11} />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export function GraphsSearchView({
  projectId,
  branch = '',
  branches = [],
  mapElements = [],
  anchors = [],
  dark,
  initialGraphReq,
  onOpenCode,
  onSavedArtifact,
  onAnchorsChanged,
}) {
  const [q, setQ] = useState('');
  const [regex, setRegex] = useState(false);
  const [prefix, setPrefix] = useState(initialGraphReq?.prefix || '');
  const [matches, setMatches] = useState([]);
  const [symbols, setSymbols] = useState([]);
  const [graphMode, setGraphMode] = useState('none'); // 'none' | 'deps' | 'classes' | 'calls' | 'repomap' | 'diff'
  const [graph, setGraph] = useState(null);
  const [mmd, setMmd] = useState('');
  const [callSymbol, setCallSymbol] = useState('');
  const [refsData, setRefsData] = useState(null);
  const [repoMap, setRepoMap] = useState(null);
  const [showRawMap, setShowRawMap] = useState(false);
  const [copiedMap, setCopiedMap] = useState(false);
  const [loading, setLoading] = useState(false);

  // Code-Aware Governance: Diff & Anchors state
  const [baseBranch, setBaseBranch] = useState('main');
  const [targetBranch, setTargetBranch] = useState(branch || '');
  const [diffData, setDiffData] = useState(null);
  const [diffErr, setDiffErr] = useState('');
  const [ancType, setAncType] = useState('rule');
  const [ancTargetId, setAncTargetId] = useState('');
  const [ancPath, setAncPath] = useState('');
  const [ancSymbol, setAncSymbol] = useState('');
  const [ancNote, setAncNote] = useState('');

  useEffect(() => {
    if (branch) setTargetBranch(branch);
    if (branches?.length) {
      const hasMain = branches.some((b) => b.name === 'main');
      const fallbackBase = hasMain ? 'main' : branches[branches.length - 1]?.name || '';
      if (!branches.some((b) => b.name === baseBranch) && fallbackBase) {
        setBaseBranch(fallbackBase);
      }
      if (!branch && !targetBranch && branches[0]?.name) {
        setTargetBranch(branches[0].name);
      }
    }
  }, [branch, branches]);

  async function runDiff(baseOverride, targetOverride) {
    const base = (baseOverride ?? baseBranch).trim();
    const target = (targetOverride ?? targetBranch).trim();
    if (!base || !target) return;
    setGraphMode('diff');
    setLoading(true);
    setDiffErr('');
    try {
      const d = await atlasApi.getDiff(projectId, base, target);
      setDiffData(d);
    } catch (err) {
      setDiffData(null);
      setDiffErr(err.message || t('Could not compute the diff of the branches.'));
    } finally {
      setLoading(false);
    }
  }

  async function handleAddAnchor(e) {
    e.preventDefault();
    if (!ancTargetId.trim() || !ancPath.trim()) return;
    await atlasApi.upsertAnchor({
      projectId,
      targetType: ancType,
      targetId: ancTargetId.trim(),
      path: ancPath.trim(),
      symbol: ancSymbol.trim(),
      note: ancNote.trim(),
    });
    setAncPath('');
    setAncSymbol('');
    setAncNote('');
    await onAnchorsChanged?.();
    if (graphMode === 'diff' && baseBranch && targetBranch && baseBranch !== targetBranch) {
      void runDiff(baseBranch, targetBranch);
    }
  }

  async function handleDeleteAnchor(id) {
    await atlasApi.deleteAnchor(projectId, id);
    await onAnchorsChanged?.();
    if (graphMode === 'diff' && baseBranch && targetBranch && baseBranch !== targetBranch) {
      void runDiff(baseBranch, targetBranch);
    }
  }

  async function runGraph(mode, overridePrefix, overrideSymbol) {
    const p = overridePrefix !== undefined ? overridePrefix : prefix.trim();
    if (overridePrefix !== undefined) setPrefix(overridePrefix);
    setGraphMode(mode);
    setLoading(true);
    try {
      if (mode === 'deps') {
        const g = await atlasApi.getDependencyGraph(projectId, p, 36, branch);
        setGraph(g);
        setMmd('');
        setRefsData(null);
        setRepoMap(null);
      } else if (mode === 'classes') {
        const res = await atlasApi.getClassDiagram(projectId, p, 26, branch);
        setGraph(res.graph);
        setMmd(res.mermaid || '');
        setRefsData(null);
        setRepoMap(null);
      } else if (mode === 'calls') {
        const sym = (overrideSymbol !== undefined ? overrideSymbol : callSymbol || q).trim();
        setCallSymbol(sym);
        const [g, refs] = await Promise.all([
          atlasApi.getCallGraph(projectId, sym, { branch, depth: 2, maxNodes: 40 }),
          sym ? atlasApi.findReferences(projectId, sym, { branch, pathPrefix: p, limit: 60 }).catch(() => null) : Promise.resolve(null),
        ]);
        setGraph(g);
        setMmd('');
        setRefsData(refs);
        setRepoMap(null);
      } else if (mode === 'repomap') {
        const focusPaths = p ? [p] : [];
        const rm = await atlasApi.getRepoMap(projectId, { branch, pathPrefix: p, focusPaths, maxTokens: 2800 });
        setRepoMap(rm);
        setGraph(null);
        setMmd('');
        setRefsData(null);
      }
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    if (initialGraphReq?.mode) {
      void runGraph(initialGraphReq.mode, initialGraphReq.prefix ?? '', initialGraphReq.symbol);
    }
  }, [initialGraphReq, branch]);

  async function doSearch(e) {
    e.preventDefault();
    if (!q.trim()) return;
    const [m, s] = await Promise.all([
      atlasApi.searchCode(projectId, q.trim(), { regex, pathPrefix: prefix.trim(), branch }),
      atlasApi.findSymbols(projectId, { q: q.trim(), pathPrefix: prefix.trim(), branch }),
    ]);
    setMatches(m);
    setSymbols(s);
    setGraphMode('none');
  }

  async function saveAsArtifact() {
    if (!graph || graphMode === 'none' || graphMode === 'repomap') return;
    const scope = graphMode === 'calls' ? callSymbol || 'symbol' : prefix.trim() || 'repo';
    const prefixSlug = graphMode === 'deps' ? 'deps' : graphMode === 'classes' ? 'classes' : 'calls';
    const slug = `${prefixSlug}-${scope.replace(/[^a-z0-9]+/gi, '-').toLowerCase().replace(/^-|-$/g, '') || 'repo'}`;
    const titleLabel =
      graphMode === 'classes'
        ? t('Class diagram')
        : graphMode === 'calls'
          ? t('Call graph')
          : t('Dependency graph');
    await atlasApi.publishArtifact({
      projectId,
      slug,
      kind: graphMode === 'classes' ? 'class_diagram' : 'reactflow',
      title: `${titleLabel}: ${scope}${branch ? ` (${branch})` : ''}`,
      summary: branch
        ? t("Generated from the AST index for the scope '{scope}' on the branch '{branch}'.", { scope, branch })
        : t("Generated from the AST index for the scope '{scope}'.", { scope }),
      content: graph,
      relatedPaths: prefix.trim() ? [prefix.trim()] : [],
      tags: ['auto-generated', graphMode, ...(branch ? [branch] : [])],
    });
    onSavedArtifact?.(slug);
  }

  return (
    <div className="at-root">
      <form onSubmit={doSearch} className="at-subbar at-search-bar">
        <input
          className="at-input at-search-q"
          value={q}
          onChange={(e) => setQ(e.target.value)}
          placeholder={t('Search the code or the symbols (e.g. OrderService, handlePayment)…')}
          aria-label={t('Search the code or the symbols')}
        />
        <input
          className="at-input mono at-search-prefix"
          value={prefix}
          onChange={(e) => setPrefix(e.target.value)}
          placeholder={t('Folder / focus (e.g. internal/)')}
          aria-label={t('Folder or focus')}
        />
        <label className="at-check">
          <input type="checkbox" checked={regex} onChange={(e) => setRegex(e.target.checked)} /> Regex
        </label>
        <button type="submit" className="at-btn primary">{t('Search')}</button>
        <button type="button" className={`at-btn${graphMode === 'diff' ? ' primary' : ''}`} onClick={() => void runDiff()}>
          <GitCompare size={12} /> {t('Diff and anchors')}
        </button>
        <button type="button" className={`at-btn${graphMode === 'repomap' ? ' primary' : ''}`} onClick={() => runGraph('repomap')}>
          <MapIcon size={12} /> {t('Repository map')}
        </button>
        <button type="button" className={`at-btn${graphMode === 'deps' ? ' primary' : ''}`} onClick={() => runGraph('deps')}>
          <Network size={12} /> {t('Dependencies')}
        </button>
        <button type="button" className={`at-btn${graphMode === 'classes' ? ' primary' : ''}`} onClick={() => runGraph('classes')}>
          <Boxes size={12} /> {t('Class diagram')}
        </button>
        <button
          type="button"
          className={`at-btn${graphMode === 'calls' ? ' primary' : ''}`}
          onClick={() => runGraph('calls', undefined, q.trim() || callSymbol)}
          title={t('Build the call graph of the given symbol')}
        >
          <GitFork size={12} /> {t('Calls')}
        </button>
        {graphMode !== 'none' && graphMode !== 'repomap' && graphMode !== 'diff' && graph && (
          <button type="button" className="at-btn primary" onClick={saveAsArtifact}>
            {t('Save as an artifact')}
          </button>
        )}
      </form>

      {graphMode === 'diff' ? (
        <div className="at-scroll at-pad">
          <div className="at-diff-grid">
            <div className="at-stack">
              <div className="at-diff-bar">
                <strong className="at-diff-title">{t('Diff of the branches')}</strong>
                <ChoiceButton
                  title={t('Base branch')}
                  items={(branches || []).map((b) => ({ id: b.name, label: b.name }))}
                  value={baseBranch}
                  text={t('base: {branch}', { branch: baseBranch })}
                  onChange={setBaseBranch}
                />
                <span className="at-arrow" aria-hidden="true">→</span>
                <ChoiceButton
                  title={t('Target branch')}
                  items={(branches || []).map((b) => ({ id: b.name, label: b.name }))}
                  value={targetBranch}
                  text={t('target: {branch}', { branch: targetBranch })}
                  onChange={setTargetBranch}
                />
                <button type="button" className="at-btn primary" disabled={loading || !baseBranch || !targetBranch} onClick={() => void runDiff()}>
                  {loading ? t('Analyzing…') : t('Compare')}
                </button>
              </div>

              {diffErr && <div className="at-badge warn">{diffErr}</div>}

              {diffData && (
                <>
                  <div className="at-diff-summary">
                    <span className="at-badge">{diffData.baseBranch}@{diffData.baseSha?.slice(0, 7)}</span>
                    <span>→</span>
                    <span className="at-badge">{diffData.targetBranch}@{diffData.targetSha?.slice(0, 7)}</span>
                    <span>{tn('{count} file', '{count} files', diffData.changedFiles?.length || 0)}</span>
                    <span>
                      {t('+{added} / ~{modified} / -{removed} symbols', {
                        added: diffData.addedSymbols?.length || 0,
                        modified: diffData.modifiedSymbols?.length || 0,
                        removed: diffData.removedSymbols?.length || 0,
                      })}
                    </span>
                    <span>{tn('{count} affected anchor', '{count} affected anchors', diffData.impactedAnchors?.length || 0)}</span>
                  </div>

                  {diffData.impactedAnchors?.length > 0 && (
                    <div className="at-table">
                      <div className="at-table-head caps warn">
                        <span>{t('Affected anchors of rules and elements ({count})', { count: diffData.impactedAnchors.length })}</span>
                      </div>
                      {diffData.impactedAnchors.map((a) => (
                        <div key={`${a.id}-${a.matchedPath}`} className="at-table-row at-row-split">
                          <div className="at-shrink">
                            <div className="at-anchor-target">
                              <span className="at-badge">{anchorTargetName(a.targetType)}</span>
                              {a.targetId}
                              <span className="at-badge warn">{anchorMatchName(a.match)}</span>
                            </div>
                            <button
                              type="button"
                              className="at-anchor-link"
                              onClick={() => onOpenCode?.({ path: a.path, startLine: 1, symbol: a.symbol || undefined })}
                            >
                              {a.path}{a.symbol ? ` :: ${a.symbol}` : ''} {t('(changed: {path})', { path: a.matchedPath })}
                            </button>
                          </div>
                          <DriftBadge drift={a.drift} />
                        </div>
                      ))}
                    </div>
                  )}

                  {(diffData.addedSymbols?.length > 0 || diffData.modifiedSymbols?.length > 0 || diffData.removedSymbols?.length > 0) && (
                    <div className="at-table">
                      <div className="at-table-head caps">
                        <span>
                          {t('Changes of the symbols ({count})', {
                            count: (diffData.addedSymbols?.length || 0) + (diffData.modifiedSymbols?.length || 0) + (diffData.removedSymbols?.length || 0),
                          })}
                        </span>
                      </div>
                      {[...(diffData.modifiedSymbols || []), ...(diffData.addedSymbols || []), ...(diffData.removedSymbols || [])].slice(0, 60).map((s, idx) => (
                        <button
                          key={`${s.filePath}-${s.name}-${idx}`}
                          type="button"
                          className="at-table-row at-row-btn"
                          onClick={() => {
                            const cit = s.citation || s.baseCitation || '';
                            const ln = Number(cit.split(':')[1]?.split('@')[0]) || 1;
                            onOpenCode?.({ path: s.filePath, startLine: ln, symbol: s.name });
                          }}
                        >
                          <span className="at-change-name">
                            <strong className={'at-change-mark' + (s.change === 'added' || s.change === 'removed' ? ' ' + s.change : '')}>
                              {s.change === 'added' ? '+' : s.change === 'removed' ? '-' : '~'}
                            </strong>
                            {s.parentName ? `${s.parentName}.` : ''}{s.name}
                            <span className="at-change-kind">{s.kind}</span>
                          </span>
                          <span className="at-change-place">{s.citation || s.baseCitation || s.filePath}</span>
                        </button>
                      ))}
                    </div>
                  )}

                  <div className="at-table">
                    <div className="at-table-head caps">
                      <span>{t('Changed files ({count})', { count: diffData.changedFiles?.length || 0 })}</span>
                    </div>
                    {(diffData.changedFiles || []).slice(0, 80).map((f, i) => (
                      <button
                        key={`${f.path}-${i}`}
                        type="button"
                        className="at-table-row at-file-row"
                        onClick={() => onOpenCode?.({ path: f.path, startLine: 1 })}
                      >
                        <span className="at-badge">{f.status}</span>
                        <span>{f.oldPath ? `${f.oldPath} → ${f.path}` : f.path}</span>
                      </button>
                    ))}
                  </div>
                </>
              )}
            </div>

            <div className="at-stack">
              <form onSubmit={handleAddAnchor} className="at-anchor-box">
                <div className="at-anchor-box-title">
                  <Anchor size={13} /> {t('Pin a code anchor')}
                </div>
                <div className="at-anchor-form-row">
                  <ChoiceButton
                    className="at-choice-kind"
                    title={t('Kind of the target')}
                    items={ANCHOR_TARGETS}
                    value={ancType}
                    onChange={setAncType}
                  />
                  <input
                    className="at-input at-grow"
                    list="atlas-map-elements"
                    value={ancTargetId}
                    onChange={(e) => setAncTargetId(e.target.value)}
                    placeholder={t('ID of the rule / element / task')}
                    aria-label={t('ID of the rule / element / task')}
                    required
                  />
                  <datalist id="atlas-map-elements">
                    {(mapElements || []).map((el) => (
                      <option key={el.id} value={el.id}>
                        {el.label} ({el.type})
                      </option>
                    ))}
                  </datalist>
                </div>
                <input
                  className="at-input mono"
                  value={ancPath}
                  onChange={(e) => setAncPath(e.target.value)}
                  placeholder={t('Path in the repository (e.g. internal/store/check.go)')}
                  aria-label={t('Path in the repository')}
                  required
                />
                <input
                  className="at-input mono"
                  value={ancSymbol}
                  onChange={(e) => setAncSymbol(e.target.value)}
                  placeholder={t('Optional symbol (e.g. CheckChange)')}
                  aria-label={t('Symbol (optional)')}
                />
                <input
                  className="at-input"
                  value={ancNote}
                  onChange={(e) => setAncNote(e.target.value)}
                  placeholder={t('A short note (optional)')}
                  aria-label={t('A short note (optional)')}
                />
                <button type="submit" className="at-btn primary">{t('Save the anchor')}</button>
              </form>

              <div className="at-table">
                <div className="at-table-head caps">
                  <span>{t('Code anchors of the project ({count})', { count: anchors?.length || 0 })}</span>
                </div>
                {!anchors?.length ? (
                  <div className="at-table-note">
                    <Trans
                      text={t('No anchors. Pin a rule or a System element to a file or a symbol to feed {check} and {brief}.')}
                      values={{ check: <code>check_change</code>, brief: <code>get_review_brief</code> }}
                    />
                  </div>
                ) : (
                  anchors.map((a) => (
                    <div key={a.id} className="at-table-row at-row-split">
                      <div className="at-cell">
                        <div className="at-anchor-target small">
                          <span className="at-badge">{anchorTargetName(a.targetType)}</span>
                          {a.targetId}
                        </div>
                        <button
                          type="button"
                          className="at-anchor-link small"
                          onClick={() => onOpenCode?.({ path: a.path, startLine: 1, symbol: a.symbol || undefined })}
                        >
                          {a.path}{a.symbol ? ` :: ${a.symbol}` : ''}
                        </button>
                        {a.note && <div className="at-anchor-note">{a.note}</div>}
                      </div>
                      <DriftBadge drift={a.drift} />
                      <button type="button" className="at-icon-btn" onClick={() => void handleDeleteAnchor(a.id)}
                        title={t('Delete the anchor')} aria-label={t('Delete the anchor')}>
                        <Trash2 size={12} />
                      </button>
                    </div>
                  ))
                )}
              </div>
            </div>
          </div>
        </div>
      ) : graphMode === 'repomap' ? (
        <div className="at-scroll at-pad">
          {loading ? (
            <div className="at-empty-note">{t('Computing the PageRank of the repository map…')}</div>
          ) : !repoMap ? (
            <div className="at-empty-note">{t('No data of the repository map.')}</div>
          ) : (
            <div className="at-stack at-repomap">
              <div className="at-repomap-head">
                <div className="at-repomap-title-row">
                  <strong className="at-repomap-title">{t('Repository map (PageRank)')}</strong>
                  <span className="at-badge">{repoMap.branch || 'HEAD'}</span>
                  {repoMap.sha && <span className="at-badge">{repoMap.sha.slice(0, 7)}</span>}
                  <span className="at-repomap-stats">
                    {t('{included}/{total} files · ~{tokens} tokens', {
                      included: repoMap.includedFiles,
                      total: repoMap.totalFiles,
                      tokens: repoMap.estimatedTokens,
                    })}
                  </span>
                </div>
                <div className="at-row">
                  <button type="button" className="at-btn" onClick={() => setShowRawMap((v) => !v)}>
                    {showRawMap ? t('Card view') : t('MCP text view')}
                  </button>
                  <button
                    type="button"
                    className="at-btn"
                    onClick={() => {
                      navigator.clipboard?.writeText(repoMap.mapText || '');
                      setCopiedMap(true);
                      setTimeout(() => setCopiedMap(false), 1200);
                    }}
                  >
                    {copiedMap ? <Check size={12} /> : <Copy size={12} />}
                    {copiedMap ? t('Copied') : t('Copy the map')}
                  </button>
                </div>
              </div>

              {showRawMap ? (
                <pre className="at-repomap-text">{repoMap.mapText}</pre>
              ) : (
                <div className="at-repomap-files">
                  {(repoMap.files || []).map((rf) => (
                    <div key={rf.path} className="at-repomap-file">
                      <div className="at-repomap-file-head">
                        <button type="button" className="at-repomap-path" onClick={() => onOpenCode({ path: rf.path, startLine: 1 })}>
                          {rf.path}
                        </button>
                        {/* The notation of the map's MCP text (rank=…, in=…, out=…, …L), which agents read. */}
                        <div className="at-repomap-metrics">
                          <span className="at-badge">rank {rf.rank}</span>
                          <span>in:{rf.inDegree}</span>
                          <span>out:{rf.outDegree}</span>
                          <span>{rf.lineCount}L</span>
                        </div>
                      </div>
                      {rf.symbols?.length > 0 && (
                        <div className="at-repomap-symbols">
                          {rf.symbols.map((sig, i) => (
                            <span key={i} className="at-repomap-symbol">{sig}</span>
                          ))}
                        </div>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>
      ) : graphMode !== 'none' ? (
        <div className="at-fill-column">
          {loading ? (
            <div className="at-empty-note">{t('Generating the AST graph…')}</div>
          ) : (
            graph && (
              <div className="at-fill">
                <ReactFlowViewer content={graph} defaultDetailed={graphMode === 'classes'} dark={dark} onOpenCode={onOpenCode} />
              </div>
            )
          )}
          {graphMode === 'calls' && refsData && !loading && (
            <div className="at-refs-panel">
              <div className="at-refs-title">
                {t('References of the symbol “{symbol}” ({uses} · {definitions} · {importers})', {
                  symbol: refsData.symbol,
                  uses: tn('{count} use', '{count} uses', refsData.references?.length || 0),
                  definitions: tn('{count} definition', '{count} definitions', refsData.definitions?.length || 0),
                  importers: tn('{count} importing file', '{count} importing files', refsData.importers?.length || 0),
                })}
              </div>
              {!refsData.references?.length ? (
                <div className="at-refs-empty">
                  {refsData.branch
                    ? t('No calls or references found on the branch {branch}.', { branch: refsData.branch })
                    : t('No calls or references found on the default branch.')}
                </div>
              ) : (
                <div className="at-refs-list">
                  {refsData.references.map((r, i) => (
                    <button
                      key={`${r.filePath}-${r.line}-${i}`}
                      type="button"
                      className="at-doc-row at-ref-row"
                      onClick={() => onOpenCode({ path: r.filePath, startLine: r.line, symbol: r.enclosingSymbol || refsData.symbol })}
                    >
                      <span className="at-ref-place">{r.citation}</span>
                      <span className="at-ref-text">{r.text}</span>
                      <span className="at-badge at-no-shrink">{r.enclosingSymbol || r.kind}</span>
                    </button>
                  ))}
                </div>
              )}
            </div>
          )}
          {mmd && !loading && (
            <div className="at-mmd-panel">
              <MermaidViewer code={mmd} caption={t('Mermaid source (classDiagram)')} dark={dark} />
            </div>
          )}
        </div>
      ) : (
        <div className="at-split">
          <div className="at-search-column first">
            <div className="at-table-head soft caps">
              <span>{t('Symbols ({count})', { count: symbols.length })}</span>
            </div>
            <div className="at-scroll">
              {symbols.length === 0 ? (
                <div className="at-search-note">
                  {t('Type a phrase or press “{map}”, “{dependencies}”, “{classes}” or “{calls}”.', {
                    map: t('Repository map'),
                    dependencies: t('Dependencies'),
                    classes: t('Class diagram'),
                    calls: t('Calls'),
                  })}
                </div>
              ) : (
                symbols.map((s, idx) => {
                  const fullSym = s.parentName ? `${s.parentName}.${s.name}` : s.name;
                  return (
                    <div
                      key={idx}
                      className="at-doc-row at-hit-row symbol"
                      onClick={() => onOpenCode({ path: s.filePath, startLine: s.startLine, endLine: s.endLine, symbol: fullSym })}
                    >
                      <div className="at-hit-head">
                        {/* The symbol's own button opens it from the keyboard: its click reaches the row's. */}
                        <button type="button" className="at-hit-open">{fullSym}</button>
                        <div className="at-hit-tools">
                          <span className="at-badge">{s.kind}</span>
                          <button
                            type="button"
                            className="at-btn tiny"
                            onClick={(e) => {
                              e.stopPropagation();
                              void runGraph('calls', undefined, fullSym);
                            }}
                          >
                            <GitFork size={11} /> {t('Calls')}
                          </button>
                        </div>
                      </div>
                      <div className="at-hit-signature">{s.signature}</div>
                      <div className="at-hit-place">{s.citation}</div>
                    </div>
                  );
                })
              )}
            </div>
          </div>

          <div className="at-search-column">
            <div className="at-table-head soft caps">
              <span>{t('Matches in the code ({count})', { count: matches.length })}</span>
            </div>
            <div className="at-scroll">
              {matches.length === 0 ? (
                <div className="at-search-note">{t('No text matches.')}</div>
              ) : (
                matches.map((m, idx) => (
                  <button
                    key={idx}
                    type="button"
                    className="at-doc-row at-hit-row"
                    onClick={() => onOpenCode({ path: m.path, startLine: m.line })}
                  >
                    <div className="at-hit-place">{m.citation}</div>
                    <div className="at-hit-code">{m.text}</div>
                  </button>
                ))
              )}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

// The memory page lives in src/knowledge/MemoryPage.jsx.
export { default as MemoryView } from '../knowledge/MemoryPage.jsx';

export function CommitsView({ commits, onOpenFileInTree }) {
  return (
    <div className="at-root">
      <div className="at-table-head soft">
        <span>{t('Commit · Changed files')}</span>
        <span>{t('Author · Date')}</span>
      </div>
      <div className="at-scroll">
        {!commits?.length ? (
          <div className="at-empty-note roomy">{t('No commit history.')}</div>
        ) : (
          commits.map((c) => (
            <div key={c.sha} className="at-commit">
              <div className="at-cell">
                <div className="at-commit-head">
                  <span className="at-commit-sha">{c.sha}</span>
                  <span className="at-commit-subject">{c.subject}</span>
                </div>
                {c.files?.length > 0 && (
                  <div className="at-commit-files">
                    {c.files.slice(0, 6).map((f) => (
                      <button key={f} type="button" className="at-chip-link" onClick={() => onOpenFileInTree(f)}>
                        {f}
                      </button>
                    ))}
                    {c.files.length > 6 && <span className="at-mono-note">+{c.files.length - 6}</span>}
                  </div>
                )}
              </div>
              <span className="at-mono-note at-no-shrink">
                {c.author} · {c.date?.slice(0, 10)}
              </span>
            </div>
          ))
        )}
      </div>
    </div>
  );
}

function HighlightedSnippet({ text }) {
  const parts = String(text || '').split(/(\[\[HL\]\].*?\[\[\/HL\]\])/g);
  return (
    <div className="at-hit-snippet">
      {parts.map((part, i) =>
        part.startsWith('[[HL]]') && part.endsWith('[[/HL]]') ? (
          <mark key={i} className="at-hit-mark">
            {part.slice(6, -7)}
          </mark>
        ) : (
          <span key={i}>{part}</span>
        ),
      )}
    </div>
  );
}

export function GlobalSearchModal({ open, query = '', projectId, branch = '', onClose, onSelectHit }) {
  const [q, setQ] = useState(query);
  const [hits, setHits] = useState([]);
  const field = useRef(null);

  // Escape closes the search wherever the focus is (src/shell/useEscape.js), and the focus goes back to where it
  // was before the search opened.
  useEscape(open, onClose, 'search');
  useEffect(() => {
    if (!open) return undefined;
    const opener = document.activeElement;
    field.current?.focus();
    return () => giveFocusBack(opener);
  }, [open]);

  // Each opening starts from the text it was opened with (the command menu passes what was typed there).
  useEffect(() => {
    if (open) setQ(query);
  }, [open, query]);

  useEffect(() => {
    if (!open || q.trim().length < 2) {
      setHits([]);
      return;
    }
    const timer = setTimeout(() => {
      atlasApi.searchAll(projectId, q.trim(), branch).then(setHits).catch(() => setHits([]));
    }, 150);
    return () => clearTimeout(timer);
  }, [open, projectId, branch, q]);

  if (!open) return null;

  return (
    <div className="at-backdrop" onClick={onClose}>
      {/* Modal for the app's shortcuts too (src/shell/shortcuts.mjs, MODAL_SELECTOR): they stay quiet while it is open. */}
      <div className="at-cmdk" role="dialog" aria-modal="true" aria-label={t('Search code and knowledge')} data-shell-dialog="search"
        onClick={(e) => e.stopPropagation()}>
        <div className="at-cmdk-head">
          <Search size={15} className="at-dim" />
          <input
            ref={field}
            className="at-cmdk-input"
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t('Search artifacts, the wiki, memory, symbols and code…')}
            aria-label={t('Search code and knowledge')}
          />
        </div>
        <div className="at-cmdk-results">
          {q.trim().length < 2 ? (
            <div className="at-cmdk-note">{t('Type at least 2 characters to search the project.')}</div>
          ) : hits.length === 0 ? (
            <div className="at-cmdk-note">{t('No results for “{query}”.', { query: q })}</div>
          ) : (
            hits.map((h, i) => (
              <button
                key={`${h.entityType}-${h.entityId}-${i}`}
                type="button"
                className="at-doc-row at-hit-row result"
                onClick={() => {
                  onClose();
                  onSelectHit(h);
                }}
              >
                <div className="at-row wide">
                  <span className="at-badge">{hitKindName(h)}</span>
                  <strong className="at-hit-title">{h.title}</strong>
                </div>
                <div className="at-mono-note">{hitSubtitle(h)}</div>
                {h.snippet && <HighlightedSnippet text={h.snippet} />}
              </button>
            ))
          )}
        </div>
      </div>
    </div>
  );
}
