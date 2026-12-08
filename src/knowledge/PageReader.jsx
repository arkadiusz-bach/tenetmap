import { AlertTriangle, Archive, Boxes, History, ListTree, Lock, MoreHorizontal, Pencil, Pin, SquareCheck } from 'lucide-react';
import React, { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { t, tn } from '../i18n.mjs';
import { Chip } from '../shell/Page.jsx';
import Menu from '../shell/Menu.jsx';
import { useEscape } from '../shell/useEscape.js';
import { elementIndex, linkedElement, linkedTask, taskIndex } from './notes.mjs';
import { ancestorsOf, linkTarget, outline, wikiLinks, withoutLeadingTitle } from './pages.mjs';
import RichMarkdown, { scrollToHeading } from './RichMarkdown.jsx';
import { When, Who, WikiLink } from './WikiParts.jsx';

// The name of a kind of page; a kind of a newer server as it is.
export const kindLabel = (kind) => (kind === 'doc' ? t('Document') : !kind || kind === 'wiki' ? t('Wiki page') : kind);

// The catalog as the links read it: each page's title by its slug, or null while it loads.
export const catalogOf = (pages) => (pages ? new Map(pages.map((item) => [item.slug, item.title])) : null);

// The words of a link to a page: the page's title (and the heading it names) when the link has no words of its own,
// as [[slug]] has, else its words.
function wordsOf(target, children, known) {
  const title = known?.get(target.slug);
  if (!title || typeof children !== 'string') return children;
  const own = target.slug + (target.heading ? '#' + target.heading : '');
  if (children.trim().toLowerCase() !== own.toLowerCase()) return children;
  return target.heading ? `${title} › ${target.heading}` : title;
}

// The way the wiki shows a link of a body (onLink of RichMarkdown): [[slug]], wiki:slug and a relative path that is
// a slug open that page in place (and its #heading), named by its title; a link to a page that does not exist is
// marked and creates it. A root query links to an app view; a repository file path stays text. known: catalogOf(pages);
// address(params) and open(params) as in RecentChanges.
export function useWikiLinks(known, address, open) {
  return useCallback(
    ({ href, title, children }) => {
      if (href.startsWith('/?')) return undefined;
      const target = linkTarget(href);
      if (!target) {
        return (
          <span className="kb-link-off" title={href}>
            {children}
          </span>
        );
      }
      if (known && !known.has(target.slug)) {
        const create = { view: 'new', slug: target.slug };
        return (
          <WikiLink
            className="kb-missing"
            href={address(create)}
            onOpen={() => open(create)}
            title={t('No page {slug} yet. Create this page.', { slug: target.slug })}
          >
            {children}
          </WikiLink>
        );
      }
      const params = { slug: target.slug, heading: target.heading };
      return (
        <WikiLink href={address(params)} onOpen={() => open(params)} title={title}>
          {wordsOf(target, children, known)}
        </WikiLink>
      );
    },
    [known, address, open],
  );
}

// A page as the reader shows it: the title and what is known of it (kind, version, who changed it last and when,
// pinned and protected, drift, the linked task and map element, tags), the body, and beside it the outline and the
// links. page: the page as the server reads it (PageDetail); pages: the catalog; act(action) runs pin, unpin,
// protect, unprotect, archive or verify; heading: a heading to scroll to once the page shows; openTask and
// openElement are the app's. A linked task or element opens only while the project has it (an arrow is named by its
// ends, as the notes name it); one that is gone stays as text.
export default function PageReader(props) {
  const { page, pages, project, members, dark, address, open, onEdit, onHistory, act, working, heading, openTask, openElement } = props;
  const [menu, setMenu] = useState(null);
  const [archiving, setArchiving] = useState(false);
  const more = useRef(null);
  const known = useMemo(() => catalogOf(pages), [pages]);
  const body = useMemo(() => withoutLeadingTitle(page.body, page.title), [page.body, page.title]);
  const headings = useMemo(() => outline(body, { wikiLinks: true }), [body]);
  const linksTo = useMemo(() => wikiLinks(page.body, page.slug), [page.body, page.slug]);
  const onLink = useWikiLinks(known, address, open);
  const task = useMemo(() => linkedTask(taskIndex(project), page.taskId), [project, page.taskId]);
  const element = useMemo(() => linkedElement(elementIndex(project), page.elementId), [project, page.elementId]);
  const drifted = page.drift?.status === 'drifted' && page.drift.commitsBehind > 0;

  useEffect(() => {
    if (!heading) return undefined;
    const timer = setTimeout(() => scrollToHeading(heading), 40);
    return () => clearTimeout(timer);
  }, [heading, page.slug]);

  // The archive question goes as it came: the focus back on More.
  function keepPage() {
    setArchiving(false);
    more.current?.focus();
  }
  useEscape(archiving, keepPage);

  const items = [
    { id: page.pinned ? 'unpin' : 'pin', label: page.pinned ? t('Unpin') : t('Pin the page'), icon: Pin, hint: page.pinned ? '' : t('every agent reads it') },
    {
      id: page.protected ? 'unprotect' : 'protect',
      label: page.protected ? t('Unprotect') : t('Protect'),
      icon: Lock,
      hint: page.protected ? '' : t('only you change it'),
    },
    { id: 'archive', label: t('Archive'), icon: Archive, danger: true },
  ];
  const pageLink = (slug) =>
    known && !known.has(slug) ? (
      <WikiLink className="kb-missing" href={address({ view: 'new', slug })} onOpen={() => open({ view: 'new', slug })}>
        {slug}
        <span className="kb-rail-hint">{t('Create this page')}</span>
      </WikiLink>
    ) : (
      <WikiLink href={address({ slug })} onOpen={() => open({ slug })} title={slug}>
        {known?.get(slug) || slug}
      </WikiLink>
    );

  return (
    <div className="kb-read">
      <article className="kb-page" aria-labelledby="kb-page-title">
        {page.slug.includes('/') && (
          <nav className="kb-crumbs" aria-label={t('Pages above this one')}>
            {ancestorsOf(page.slug).map((slug) => (
              <React.Fragment key={slug}>
                <span className="kb-crumb">
                  {known?.has(slug) ? (
                    <WikiLink href={address({ slug })} onOpen={() => open({ slug })}>
                      {known.get(slug)}
                    </WikiLink>
                  ) : (
                    slug.split('/').pop()
                  )}
                </span>
                <span className="kb-crumb-sep" aria-hidden="true">
                  /
                </span>
              </React.Fragment>
            ))}
          </nav>
        )}
        <header className="kb-page-head">
          <div className="kb-page-titlerow">
            <h2 id="kb-page-title" className="kb-page-title" tabIndex={-1}>
              {page.title}
            </h2>
            <div className="kb-page-actions">
              <button type="button" className="btn small primary" onClick={onEdit} disabled={working}>
                <Pencil size={13} /> {t('Edit')}
              </button>
              <button type="button" className="btn small" onClick={onHistory}>
                <History size={13} /> {t('History')}
              </button>
              <button
                type="button"
                className="btn small kb-more-button"
                ref={more}
                aria-label={t('More actions')}
                aria-haspopup="menu"
                aria-expanded={Boolean(menu)}
                disabled={working}
                onClick={() => setMenu(menu ? null : more.current)}
              >
                <MoreHorizontal size={15} />
              </button>
              <Menu
                anchor={menu}
                items={items}
                title={t('More actions')}
                onClose={() => setMenu(null)}
                onSelect={(item) => (item.id === 'archive' ? setArchiving(true) : act(item.id))}
              />
            </div>
          </div>
          <div className="kb-page-meta">
            <Chip>{kindLabel(page.kind)}</Chip>
            <span>{t('Version {version}', { version: page.version })}</span>
            <span className="kb-meta-who">
              {t('Changed by')} <Who name={page.updatedBy} members={members} /> <When time={page.updatedAt} />
            </span>
            {page.pinned && (
              <Chip tone="accent" icon={Pin} title={t('Pinned: every agent reads it')}>
                {t('Pinned page')}
              </Chip>
            )}
            {page.protected && (
              <Chip tone="warn" icon={Lock} title={t('Protected: agents cannot change it')}>
                {t('Protected')}
              </Chip>
            )}
          </div>
          {archiving && (
            <div className="kb-alert warn kb-confirm" role="alert">
              <span>{t('Archive this page? It leaves the tree, the search and the change log; saving its slug again brings it back.')}</span>
              <span className="kb-confirm-actions">
                <button
                  type="button"
                  className="btn small danger"
                  onClick={() => {
                    setArchiving(false);
                    act('archive');
                  }}
                >
                  {t('Archive')}
                </button>
                <button type="button" className="btn small" onClick={keepPage} autoFocus>
                  {t('Cancel')}
                </button>
              </span>
            </div>
          )}
          {page.archivedAt && <p className="kb-alert">{t('This page is archived: saving it again brings it back.')}</p>}
          {drifted && (
            <div className="kb-alert warn kb-drift">
              <AlertTriangle size={14} aria-hidden="true" />
              <span title={t('The code changed after this page was last checked against it.')}>
                {tn('{count} commit since it was checked against the code', '{count} commits since it was checked against the code', page.drift.commitsBehind)}
              </span>
              <button type="button" className="btn small" onClick={() => act('verify')} disabled={working} title={t('Mark the page as checked against the code as it is now')}>
                {t('Verify')}
              </button>
            </div>
          )}
          {page.protected && <p className="kb-note">{t('Agents cannot change this page; you can. They leave what they know as memories instead.')}</p>}
          {page.summary && <p className="kb-page-summary">{page.summary}</p>}
          {(task || element || page.tags?.length > 0) && (
            <div className="kb-page-links">
              {task &&
                (task.found ? (
                  <button type="button" className="kb-linked" onClick={() => openTask(task.id)} title={t('Open the task')}>
                    <SquareCheck size={13} aria-hidden="true" />
                    <span className="kb-linked-id">{task.id}</span>
                    {task.label && <span className="kb-linked-name">{task.label}</span>}
                  </button>
                ) : (
                  <span className="kb-linked gone" title={t('This task no longer exists.')}>
                    <SquareCheck size={13} aria-hidden="true" />
                    <span className="kb-linked-id">{task.id}</span>
                  </span>
                ))}
              {element &&
                (element.found ? (
                  <button type="button" className="kb-linked" onClick={() => openElement(element.id)} title={t('Show in the System')}>
                    <Boxes size={13} aria-hidden="true" />
                    <span className="kb-linked-name">{element.name}</span>
                  </button>
                ) : (
                  <span className="kb-linked gone" title={t('This element is not on the current map.')}>
                    <Boxes size={13} aria-hidden="true" />
                    <span className="kb-linked-name">{element.name}</span>
                  </span>
                ))}
              {(page.tags || []).map((tag) => (
                <Chip key={tag}>{tag}</Chip>
              ))}
            </div>
          )}
        </header>
        <RichMarkdown body={body} dark={dark} wikiLinks onLink={onLink} className="at-prose kb-prose" />
      </article>
      <aside className="kb-rail" aria-label={t('About this page')}>
        {headings.length > 0 && (
          <section className="kb-rail-part">
            <h3 className="kb-rail-title">
              <ListTree size={12} aria-hidden="true" /> {t('On this page')}
            </h3>
            <ul className="kb-outline">
              {headings.map((item) => (
                <li key={item.id} className={item.level === 3 ? 'sub' : undefined}>
                  <button type="button" onClick={() => scrollToHeading(item.id)} title={item.text}>
                    {item.text}
                  </button>
                </li>
              ))}
            </ul>
          </section>
        )}
        <section className="kb-rail-part">
          <h3 className="kb-rail-title">{t('Linked from')}</h3>
          {page.linkedBy?.length ? (
            <ul className="kb-rail-list">
              {page.linkedBy.map((slug) => (
                <li key={slug}>{pageLink(slug)}</li>
              ))}
            </ul>
          ) : (
            <p className="kb-muted">{t('No page links here yet.')}</p>
          )}
        </section>
        <section className="kb-rail-part">
          <h3 className="kb-rail-title">{t('Links to')}</h3>
          {linksTo.length ? (
            <ul className="kb-rail-list">
              {linksTo.map((slug) => (
                <li key={slug}>{pageLink(slug)}</li>
              ))}
            </ul>
          ) : (
            <p className="kb-muted">{t('This page links to no other page.')}</p>
          )}
        </section>
        {page.relatedPaths?.length > 0 && (
          <section className="kb-rail-part">
            <h3 className="kb-rail-title">{t('Related code')}</h3>
            <ul className="kb-rail-list">
              {page.relatedPaths.map((path) => (
                <li key={path}>
                  <code className="kb-path">{path}</code>
                </li>
              ))}
            </ul>
          </section>
        )}
      </aside>
    </div>
  );
}
