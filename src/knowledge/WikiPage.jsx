import { BookOpen, ChevronDown, ChevronRight, FileQuestion } from 'lucide-react';
import React, { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from 'react';
import { t } from '../i18n.mjs';
import { EmptyState, Tabs } from '../shell/Page.jsx';
import { pageTarget } from '../shell/pages.mjs';
import { listenForWake, nextCatalog } from './fresh.mjs';
import './knowledge.css';
import PageEditor from './PageEditor.jsx';
import PageHistory from './PageHistory.jsx';
import PageReader, { catalogOf, useWikiLinks } from './PageReader.jsx';
import PageTree from './PageTree.jsx';
import { isSlug, pageTree, titleFromSlug, visibleRows } from './pages.mjs';
import { pagesApi } from './pagesApi.mjs';
import RecentChanges from './RecentChanges.jsx';
import RichMarkdown from './RichMarkdown.jsx';
import { ReadError, useDarkTheme } from './WikiParts.jsx';

// The views of the wiki its address can name (view=): a page's editor, a new page, a page's history, the change log.
const VIEWS = ['edit', 'new', 'history', 'changes'];

// The call an agent makes to write a page, for the empty wiki: the tool wiki of the MCP server, action save.
export function firstPageCall(project) {
  const title = t('Architecture overview');
  return JSON.stringify(
    {
      name: 'wiki',
      arguments: {
        project_id: project,
        action: 'save',
        slug: 'architecture/overview',
        kind: 'wiki',
        title,
        content: '# ' + title + '\n\n' + t('How the parts of the system fit together, and why.'),
        base_version: 0,
        note: t('First version'),
      },
    },
    null,
    2,
  );
}

function WikiEmpty({ pid, onNew }) {
  return (
    <div className="kb-empty">
      <EmptyState
        icon={BookOpen}
        title={t('The wiki has no pages yet')}
        text={t('The wiki is the project\'s memory: agents keep it current and read it before they work, and people write in it too.')}
        action={{ label: t('New page'), onClick: onNew }}
      />
      <div className="kb-call">
        <p className="kb-call-text">{t('An agent writes a page with one call of the wiki tool:')}</p>
        <RichMarkdown body={'```json\n' + firstPageCall(pid) + '\n```'} className="at-prose kb-call-code" />
      </div>
    </div>
  );
}

// Wiki (page key kb): the stored pages of the project, which people and agents write, each with its history. The
// tree of the pages on the left, the page (its reader, editor or history) or the change log in the middle. The
// address names what shows, so Back and Forward work: ?page=kb&slug=…[&version=…|&view=edit|history][&heading=…],
// &view=new[&slug=…] for a new page, &view=changes for the change log; without a slug the first page of the tree.
// The catalog (the pages without their bodies) is read again on each move and when the tab comes back, so pages
// agents write meanwhile show in the tree and their links (fresh.mjs).
//
// It receives the props of every page (pageProps in src/app.jsx); it uses pid, project, members, openPage, openTask,
// openElement and params (texts).
export default function WikiPage({ pid, project, members, openPage, openTask, openElement, params = {} }) {
  const slugParam = params.slug || '';
  // An editor, a history and a version are of a page: an address without its slug shows the first page instead.
  const view = VIEWS.includes(params.view) && (slugParam || params.view === 'new' || params.view === 'changes') ? params.view : '';
  const version = slugParam && /^[1-9]\d*$/.test(params.version || '') ? Number(params.version) : 0;
  const dark = useDarkTheme();
  const [catalog, setCatalog] = useState({ pid: '', pages: null, error: '' });
  const [kind, setKind] = useState('all');
  const [query, setQuery] = useState('');
  const [treeOpen, setTreeOpen] = useState(false);
  // Each write counts here, and the catalog and the page shown are read again.
  const [writes, setWrites] = useState(0);
  const [detail, setDetail] = useState({ key: '', page: null, error: '', status: 0 });
  const [working, setWorking] = useState(false);
  const [actionError, setActionError] = useState('');
  // What a save has to say besides (a new page that brought an archived one back); a move or an action drops it.
  const [notice, setNotice] = useState('');
  // Each time the tab comes back into view or the window gets the focus (listenForWake).
  const [wakes, setWakes] = useState(0);
  // The way out the user asked for while the editor held text that was not saved. It belongs to the address it was
  // asked at: Back, Forward or any other move drops it, so it never comes back with an editor opened anew.
  const [leaving, setLeaving] = useState(null);
  const where = [pid, slugParam, view, version].join('|');
  const [leavingAt, setLeavingAt] = useState(where);
  if (leavingAt !== where) {
    setLeavingAt(where);
    setLeaving(null);
  }
  const dirty = useRef(false);
  const main = useRef(null);
  const treeToggle = useRef(null);
  // After a move within the wiki the focus goes to the heading of what opens, unless something holds it already (the
  // tree, the editor's field): 'lost' when it may stay where it is, 'always' when the drawer that held it closed.
  const focusNext = useRef('');
  const treeShown = useRef(false);
  useEffect(() => {
    treeShown.current = treeOpen;
  }, [treeOpen]);

  // The catalog, read again after each write, each move and each wake. A read that brings the same pages keeps the
  // catalog as it is (nextCatalog), so the links of the page shown keep their identity and the page is not parsed
  // again; a read that fails keeps the pages read before beside its error.
  useEffect(() => listenForWake(() => setWakes((count) => count + 1)), []);
  useEffect(() => {
    if (!pid) return undefined;
    let active = true;
    pagesApi.list(pid).then(
      (pages) => active && setCatalog((current) => nextCatalog(current, pid, { pages })),
      (error) => active && setCatalog((current) => nextCatalog(current, pid, { error: error.message })),
    );
    return () => {
      active = false;
    };
  }, [pid, writes, where, wakes]);
  const pages = catalog.pid === pid ? catalog.pages : null;
  const known = useMemo(() => catalogOf(pages), [pages]);
  const first = useMemo(() => (pages ? visibleRows(pageTree(pages)).find((row) => row.node.page)?.node.slug || '' : ''), [pages]);

  const slug = slugParam || (view ? '' : first);
  let mode = 'read';
  if (view === 'changes' || view === 'new') mode = view;
  else if (!slug) mode = pages ? 'empty' : 'loading';
  else if (view === 'edit') mode = 'edit';
  else if (view === 'history' || version) mode = 'history';

  const wantsPage = mode === 'read' || mode === 'edit' || mode === 'history';
  const all = mode === 'history';
  // What the page shown depends on: it is read again when any of these changes. Opening the editor reads it again
  // too, so the text edited is the newest one (a save from an older version would only meet a conflict).
  const detailKey = [pid, slug, all, mode === 'edit', writes].join('|');
  useEffect(() => {
    if (!wantsPage) return undefined;
    let active = true;
    pagesApi.get(pid, slug, { all }).then(
      (page) => active && setDetail({ key: detailKey, page, error: '', status: 0 }),
      (error) => active && setDetail({ key: detailKey, page: null, error: error.message, status: error.status }),
    );
    return () => {
      active = false;
    };
  }, [pid, slug, all, detailKey, wantsPage]);
  // While the page is read again after a write, the reader keeps the version it has.
  const ready = detail.key === detailKey;
  const page = ready ? detail.page : mode === 'read' && detail.page?.slug === slug ? detail.page : null;

  // A new page or view starts at the top, unless it names a heading.
  useEffect(() => {
    if (main.current && !params.heading) main.current.scrollTop = 0;
  }, [slug, mode, version, params.heading]);

  // The focus asked for by a move (focusNext), once the heading of what opened is there. The editor puts it in its
  // own field.
  useEffect(() => {
    if (!focusNext.current) return;
    const active = document.activeElement;
    const held = focusNext.current === 'lost' && active && active !== document.body && active.isConnected;
    if (held || main.current?.querySelector('.kb-editor')) {
      focusNext.current = '';
      return;
    }
    const heading = main.current?.querySelector('h2[tabindex="-1"]');
    if (heading) {
      focusNext.current = '';
      heading.focus({ preventScroll: true });
    }
  });

  const address = useCallback((target) => pageTarget('kb', pid, target).address, [pid]);
  // The app's openPage is new on each of its renders: go calls the newest one through this ref, so go keeps its
  // identity, and with it the links of a page and the memo of its Markdown (no parse, no remount on the app's renders).
  const latest = useRef({ openPage });
  useLayoutEffect(() => {
    latest.current = { openPage };
  });
  // Goes to another view of the wiki; with text not saved in the editor it asks first.
  const go = useCallback(
    (target) => {
      const run = () => {
        dirty.current = false;
        focusNext.current = treeShown.current ? 'always' : 'lost';
        setLeaving(null);
        setTreeOpen(false);
        setActionError('');
        setNotice('');
        latest.current.openPage('kb', target);
      };
      if (dirty.current) setLeaving(() => run);
      else run();
    },
    [],
  );
  const onDirty = useCallback((value) => {
    dirty.current = value;
  }, []);
  const onLink = useWikiLinks(known, address, go);
  const initial = useMemo(() => ({ slug: isSlug(slugParam) ? slugParam : '', title: titleFromSlug(slugParam) }), [slugParam]);

  // Reads the catalog and the page shown again (a failed read's "Try again").
  const retry = () => setWrites((count) => count + 1);

  async function act(action) {
    setWorking(true);
    setActionError('');
    setNotice('');
    try {
      if (action === 'archive') {
        await pagesApi.archive(pid, slug);
        setWrites((count) => count + 1);
        go({});
        return;
      }
      if (action === 'verify') await pagesApi.verify(pid, slug);
      else if (action === 'pin' || action === 'unpin') await pagesApi.setFlags(pid, slug, { pinned: action === 'pin' });
      else await pagesApi.setFlags(pid, slug, { protected: action === 'protect' });
      // Verify goes away with the drift it answered: the focus goes to the title. After the other actions the menu
      // gives it back to More, unless it was lost meanwhile.
      focusNext.current = action === 'verify' ? 'always' : 'lost';
      setWrites((count) => count + 1);
    } catch (error) {
      setActionError(error.message);
    } finally {
      setWorking(false);
    }
  }
  // After a save or a restore the page opens with the focus on its title. revived: a new page was saved under the
  // slug of an archived one, which the server brought back with its history (the editor cannot know such slugs).
  function saved(target, revived = false) {
    dirty.current = false;
    focusNext.current = 'always';
    // A question to leave that the save answered, and a refusal of an earlier try.
    setLeaving(null);
    setActionError('');
    setNotice(
      revived
        ? t('The slug {slug} belonged to an archived page: saving brought it back, and its earlier versions are in its history.', { slug: target })
        : '',
    );
    setWrites((count) => count + 1);
    openPage('kb', { slug: target });
  }

  let content;
  if (mode === 'changes') {
    content = <RecentChanges pid={pid} members={members} address={address} open={go} />;
  } else if (mode === 'empty') {
    content = <WikiEmpty pid={pid} onNew={() => go({ view: 'new' })} />;
  } else if (mode === 'loading') {
    content = catalog.error ? <ReadError error={catalog.error} onRetry={retry} /> : <p className="kb-muted">{t('Loading the pages…')}</p>;
  } else if (mode === 'new' || (mode === 'edit' && page)) {
    content = (
      <PageEditor
        key={mode + ':' + slug}
        pid={pid}
        page={mode === 'edit' ? page : null}
        initial={initial}
        pages={pages}
        project={project}
        members={members}
        dark={dark}
        onLink={onLink}
        onSaved={saved}
        onCancel={() => go(mode === 'edit' ? { slug } : {})}
        onDirty={onDirty}
        leaving={leaving}
        onLeave={() => leaving?.()}
        onStay={() => setLeaving(null)}
      />
    );
  } else if (!page && ready && detail.status === 404) {
    content = (
      <EmptyState
        icon={FileQuestion}
        title={t('No page {slug}', { slug })}
        text={t('Nobody has written this page yet.')}
        action={isSlug(slug) ? { label: t('Create this page'), onClick: () => go({ view: 'new', slug }) } : undefined}
      />
    );
  } else if (!page && ready) {
    content = <ReadError error={detail.error} onRetry={retry} />;
  } else if (!page) {
    content = <p className="kb-muted">{t('Loading the page…')}</p>;
  } else if (mode === 'history') {
    content = (
      <PageHistory
        key={page.slug}
        pid={pid}
        page={page}
        version={version}
        members={members}
        dark={dark}
        address={address}
        open={go}
        onLink={onLink}
        onRestored={() => saved(page.slug)}
        // A refused restore: its reason stays above the history, which is read again and takes the focus on its
        // title, so the person sees the newer version before restoring over it.
        onStale={(message) => {
          setActionError(message);
          focusNext.current = 'always';
          setWrites((count) => count + 1);
        }}
        working={working}
        setWorking={setWorking}
      />
    );
  } else {
    content = (
      <PageReader
        page={page}
        pages={pages}
        project={project}
        members={members}
        dark={dark}
        address={address}
        open={go}
        onEdit={() => go({ slug, view: 'edit' })}
        onHistory={() => go({ slug, view: 'history' })}
        act={act}
        working={working}
        heading={params.heading || ''}
        openTask={openTask}
        openElement={openElement}
      />
    );
  }

  const current = pages?.find((item) => item.slug === slug);
  return (
    <div className="kb">
      <div className="kb-top">
        <Tabs
          items={[
            { id: 'pages', label: t('Pages'), count: pages?.length },
            { id: 'changes', label: t('Recent changes') },
          ]}
          value={mode === 'changes' ? 'changes' : 'pages'}
          onChange={(id) => go(id === 'changes' ? { view: 'changes' } : {})}
          label={t('Wiki')}
        />
      </div>
      <div className="kb-body">
        <aside
          className={'kb-tree' + (treeOpen ? ' open' : '')}
          aria-label={t('Pages of the wiki')}
          onKeyDown={(event) => {
            // Escape folds the drawer of a narrow window (its button shows only there), and the focus goes back to
            // the button. In a search with text it clears the search first (PageTree).
            if (event.key !== 'Escape' || !treeOpen || event.defaultPrevented || !treeToggle.current?.offsetParent) return;
            event.preventDefault();
            setTreeOpen(false);
            treeToggle.current?.focus();
          }}
        >
          <button
            type="button"
            className="kb-tree-toggle"
            ref={treeToggle}
            aria-expanded={treeOpen}
            onClick={() => setTreeOpen((open) => !open)}
          >
            {treeOpen ? <ChevronDown size={14} aria-hidden="true" /> : <ChevronRight size={14} aria-hidden="true" />}
            <span>{t('Pages')}</span>
            {current && <span className="kb-tree-toggle-page">{current.title}</span>}
          </button>
          <div className="kb-tree-panel">
            <PageTree
              pages={pages}
              error={catalog.error}
              current={slug}
              kind={kind}
              onKind={setKind}
              query={query}
              onQuery={setQuery}
              address={address}
              open={go}
              onNew={() => go({ view: 'new' })}
              onRetry={retry}
            />
          </div>
        </aside>
        <div className="kb-main" ref={main}>
          {actionError && (
            <p className="kb-alert danger" role="alert">
              {actionError}
            </p>
          )}
          {notice && (
            <p className="kb-alert" role="status">
              {notice}
            </p>
          )}
          {content}
        </div>
      </div>
    </div>
  );
}
