import { ChevronDown, ChevronRight, FilePlus2, FileText, Folder, Lock, Pin, Search, X } from 'lucide-react';
import React, { useMemo, useRef, useState } from 'react';
import { t } from '../i18n.mjs';
import { ancestorsOf, pageTree, searchPages, visibleRows } from './pages.mjs';
import { ReadError, plainClick } from './WikiParts.jsx';

const NONE = new Set();

const KINDS = [
  { id: 'all', label: () => t('All') },
  { id: 'wiki', label: () => t('Wiki') },
  { id: 'doc', label: () => t('Docs') },
];

// The left column of the wiki: the search, the switch of kinds, the tree of the pages built from their slugs (a path
// without a page of its own is a folder), pinned pages first, and "New page". The tree is one tab stop: the arrows
// move through it (→ opens a folder or goes into it, ← closes it or goes up), Enter opens the page.
//
// pages: the catalog (null while it loads); error: why the catalog could not be read, with "Try again" (onRetry);
// current: the slug shown; kind and query are the page's, changed with onKind and onQuery; address(params) and
// open(params) as in RecentChanges; onNew starts a new page.
export default function PageTree({ pages, error, current, kind, onKind, query, onQuery, address, open, onNew, onRetry }) {
  const [collapsed, setCollapsed] = useState(() => new Set());
  const [focused, setFocused] = useState('');
  const [shown, setShown] = useState('');
  const list = useRef(null);
  const searching = query.trim() !== '';
  const found = useMemo(() => searchPages(pages || [], query, kind), [pages, query, kind]);
  const tree = useMemo(() => pageTree(found.pages), [found]);
  // A page that comes into view opens the folders above it; a search shows every match.
  if (shown !== current) {
    setShown(current);
    const above = ancestorsOf(current);
    if (above.some((slug) => collapsed.has(slug))) setCollapsed(new Set([...collapsed].filter((slug) => !above.includes(slug))));
  }
  const folded = searching ? NONE : collapsed;
  const rows = useMemo(() => visibleRows(tree, folded), [tree, folded]);
  const index = new Map(rows.map((row, at) => [row.node.slug, at]));
  // The row that takes the focus from Tab: the one moved to last, else the page shown, else the first.
  const stop = index.has(focused) ? focused : index.has(current) ? current : rows[0]?.node.slug;

  function toggle(slug) {
    if (searching) return;
    setCollapsed((shut) => {
      const next = new Set(shut);
      if (shut.has(slug)) {
        next.delete(slug);
      } else {
        next.add(slug);
      }
      return next;
    });
  }
  function focusRow(slug) {
    setFocused(slug);
    list.current?.querySelector(`[data-slug="${CSS.escape(slug)}"]`)?.focus();
  }
  function activate(row) {
    if (row.node.page) {
      open({ slug: row.node.slug });
    } else if (row.expanded !== null) {
      toggle(row.node.slug);
    }
  }
  function onKeyDown(event, row) {
    const at = index.get(row.node.slug);
    const move = {
      ArrowDown: () => rows[at + 1] && focusRow(rows[at + 1].node.slug),
      ArrowUp: () => rows[at - 1] && focusRow(rows[at - 1].node.slug),
      Home: () => rows.length && focusRow(rows[0].node.slug),
      End: () => rows.length && focusRow(rows.at(-1).node.slug),
      ArrowRight: () => {
        if (row.expanded === false) toggle(row.node.slug);
        else if (row.expanded) focusRow(rows[at + 1].node.slug);
      },
      ArrowLeft: () => {
        if (row.expanded) toggle(row.node.slug);
        else if (row.depth > 0) focusRow(ancestorsOf(row.node.slug).at(-1));
      },
      Enter: () => activate(row),
      ' ': () => activate(row),
    }[event.key];
    if (!move || event.altKey || event.ctrlKey || event.metaKey) return;
    event.preventDefault();
    move();
  }

  return (
    <div className="kb-tree-body">
      <div className="kb-search">
        <Search size={13} aria-hidden="true" />
        <input
          type="search"
          value={query}
          onChange={(event) => onQuery(event.target.value)}
          onKeyDown={(event) => {
            // Escape clears a search in every browser; with nothing to clear it is the drawer's (WikiPage).
            if (event.key !== 'Escape' || !query) return;
            event.preventDefault();
            onQuery('');
          }}
          placeholder={t('Search the pages')}
          aria-label={t('Search the pages')}
        />
        {searching && (
          <button type="button" className="kb-search-clear" onClick={() => onQuery('')} aria-label={t('Clear the search')}>
            <X size={13} />
          </button>
        )}
      </div>
      <div className="kb-kinds" role="group" aria-label={t('Kind of pages')}>
        {KINDS.map((item) => (
          <button key={item.id} type="button" className="kb-kind" aria-pressed={kind === item.id} onClick={() => onKind(item.id)}>
            {item.label()}
          </button>
        ))}
      </div>
      <button type="button" className="btn small kb-new" onClick={onNew}>
        <FilePlus2 size={14} /> {t('New page')}
      </button>
      {error && <ReadError error={error} onRetry={onRetry} />}
      {!error && !pages && <p className="kb-muted">{t('Loading the pages…')}</p>}
      {pages && !rows.length && (
        <p className="kb-muted">{searching ? t('No page matches “{query}”.', { query: query.trim() }) : t('No pages of this kind.')}</p>
      )}
      {rows.length > 0 && (
        <div className="kb-tree-list" role="tree" aria-label={t('Pages')} ref={list}>
          {rows.map((row) => {
            const { node, depth, expanded } = row;
            const selected = node.slug === current;
            const dim = searching && !found.matches.has(node.slug);
            const label = node.page?.title || node.name;
            // The item is named by its title, with its marks.
            const name = [label, node.page?.pinned && t('pinned'), node.page?.protected && t('protected')].filter(Boolean).join(', ');
            return (
              <div
                key={node.slug}
                role="treeitem"
                data-slug={node.slug}
                aria-level={depth + 1}
                aria-expanded={expanded === null ? undefined : expanded}
                aria-selected={selected}
                tabIndex={node.slug === stop ? 0 : -1}
                aria-label={name}
                className={'kb-tree-row' + (selected ? ' selected' : '') + (node.page ? '' : ' folder') + (dim ? ' dim' : '')}
                style={{ paddingLeft: 6 + depth * 14 }}
                onClick={() => {
                  setFocused(node.slug);
                  activate(row);
                }}
                onKeyDown={(event) => onKeyDown(event, row)}
              >
                <span
                  className="kb-tree-twisty"
                  aria-hidden="true"
                  onClick={(event) => {
                    if (expanded === null) return;
                    event.stopPropagation();
                    toggle(node.slug);
                  }}
                >
                  {expanded === null ? null : expanded ? <ChevronDown size={13} /> : <ChevronRight size={13} />}
                </span>
                {node.page ? <FileText size={13} aria-hidden="true" /> : <Folder size={13} aria-hidden="true" />}
                <a
                  className="kb-tree-label"
                  href={node.page ? address({ slug: node.slug }) : undefined}
                  tabIndex={-1}
                  title={node.slug}
                  onClick={(event) => {
                    // A plain click is the row's; one that asks for a new tab is the browser's.
                    if (plainClick(event)) event.preventDefault();
                    else event.stopPropagation();
                  }}
                >
                  {label}
                </a>
                {node.page?.pinned && (
                  <span className="kb-tree-mark" title={t('Pinned: every agent reads it')}>
                    <Pin size={11} aria-hidden="true" />
                  </span>
                )}
                {node.page?.protected && (
                  <span className="kb-tree-mark" title={t('Protected: agents cannot change it')}>
                    <Lock size={11} aria-hidden="true" />
                  </span>
                )}
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}
