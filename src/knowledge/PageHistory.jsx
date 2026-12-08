import { ArrowLeft, RotateCcw } from 'lucide-react';
import React, { useEffect, useMemo, useRef, useState } from 'react';
import { t, tn } from '../i18n.mjs';
import { diffLines, diffStats, foldDiff } from './diff.mjs';
import { pagesApi } from './pagesApi.mjs';
import RichMarkdown from './RichMarkdown.jsx';
import { When, Who, WikiLink } from './WikiParts.jsx';

// How many versions the list shows at first and adds on each request.
const STEP = 100;
// How many lines of one run of removed (or added) lines the diff shows before "Show N more lines".
const RUN_CAP = 300;

const SIGNS = { same: ' ', removed: '−', added: '+' };

// The line diff of two texts: the lines removed and added, with three lines of context; each longer run of unchanged
// lines folds into a row that opens it, and a run of more than RUN_CAP removed or added lines shows its first lines
// and a row for the rest. label names the region for a screen reader.
export function PageDiff({ before, after, label }) {
  const ops = useMemo(() => diffLines(before, after), [before, after]);
  const [open, setOpen] = useState(() => new Set());
  const rows = useMemo(() => foldDiff(ops, { open, cap: RUN_CAP }), [ops, open]);
  const stats = diffStats(ops);
  const show = (start) => setOpen((shown) => new Set(shown).add(start));
  return (
    <div className="kb-diff" role="region" aria-label={label}>
      <p className="kb-diff-stats">
        <span className="kb-diff-added">{tn('{count} line added', '{count} lines added', stats.added)}</span>
        <span className="kb-diff-removed">{tn('{count} line removed', '{count} lines removed', stats.removed)}</span>
      </p>
      {!stats.added && !stats.removed && <p className="kb-muted">{t('The text did not change.')}</p>}
      {rows.length > 0 && (
        <table className="kb-diff-table">
          {/* The widths of the columns hold whatever row comes first, a folded one too. */}
          <colgroup>
            <col className="kb-diff-col-number" />
            <col className="kb-diff-col-number" />
            <col className="kb-diff-col-sign" />
            <col />
          </colgroup>
          <tbody>
            {rows.map((row) =>
              row.kind === 'fold' || row.kind === 'more' ? (
                <tr key={row.kind + row.start} className="kb-diff-fold">
                  <td colSpan={4}>
                    <button type="button" onClick={() => show(row.start)}>
                      {row.kind === 'fold'
                        ? tn('Show {count} unchanged line', 'Show {count} unchanged lines', row.count)
                        : tn('Show {count} more line', 'Show {count} more lines', row.count)}
                    </button>
                  </td>
                </tr>
              ) : (
                <tr key={row.kind + row.before + ':' + row.after} className={'kb-diff-' + row.kind}>
                  <td className="kb-diff-number">{row.before ?? ''}</td>
                  <td className="kb-diff-number">{row.after ?? ''}</td>
                  <td className="kb-diff-sign" aria-hidden="true">
                    {SIGNS[row.kind]}
                  </td>
                  <td className="kb-diff-text">
                    {row.kind !== 'same' && <span className="kb-sr">{row.kind === 'added' ? t('Added:') : t('Removed:')} </span>}
                    {row.text}
                  </td>
                </tr>
              ),
            )}
          </tbody>
        </table>
      )}
    </div>
  );
}

// The history of a page: its versions, newest first (version, author, note, time), and the chosen one (version, else
// the newest) with what it changed against the one before, or its text. "Restore this version" saves an older one as
// the newest, with a note. page: the page with all its revisions; onRestored() after a restore; onStale(message) when
// the page moved on meanwhile: the wiki keeps the message above the history it reads again (this one goes while it
// loads), with the focus on the history's title; onLink as the reader's.
export default function PageHistory({ pid, page, version, members, dark, address, open, onLink, onRestored, onStale, working, setWorking }) {
  const selected = version || page.version;
  const [view, setView] = useState('changes');
  const [shown, setShown] = useState(() => Math.max(STEP, page.revisions.findIndex((item) => item.version === selected) + 1));
  const [texts, setTexts] = useState({ key: '', current: null, previous: null, error: '' });
  const [error, setError] = useState('');
  // Versions do not change once saved: each is read once.
  const cache = useRef(new Map());
  const key = page.slug + '@' + selected;
  const exists = page.revisions.some((item) => item.version === selected);

  useEffect(() => {
    if (!exists) return undefined;
    let active = true;
    const read = (number) => {
      if (number < 1) return Promise.resolve(null);
      if (number === page.version) {
        return Promise.resolve({ version: page.version, title: page.title, summary: page.summary, body: page.body });
      }
      const id = page.slug + '@' + number;
      if (!cache.current.has(id)) {
        const request = pagesApi.version(pid, page.slug, number);
        cache.current.set(id, request);
        request.catch(() => cache.current.delete(id));
      }
      return cache.current.get(id);
    };
    Promise.all([read(selected), read(selected - 1)]).then(
      ([current, previous]) => active && setTexts({ key, current, previous, error: '' }),
      (failure) => active && setTexts({ key, current: null, previous: null, error: failure.message }),
    );
    return () => {
      active = false;
    };
  }, [pid, page, selected, key, exists]);

  async function restore() {
    setError('');
    setWorking(true);
    try {
      await pagesApi.restore(pid, page, texts.current, t('Restored version {version}', { version: selected }));
      onRestored();
    } catch (failure) {
      if (failure.status === 409) onStale(t('Someone saved this page meanwhile. Here is its newest history: restore again if you still want to.'));
      else setError(failure.message);
    } finally {
      setWorking(false);
    }
  }

  const ready = texts.key === key && texts.current;
  const revision = page.revisions.find((item) => item.version === selected);
  return (
    <section className="kb-history" aria-labelledby="kb-history-title">
      <header className="kb-view-head">
        <WikiLink className="kb-back" href={address({ slug: page.slug })} onOpen={() => open({ slug: page.slug })}>
          <ArrowLeft size={13} aria-hidden="true" /> {t('Back to the page')}
        </WikiLink>
        <h2 id="kb-history-title" className="kb-view-title" tabIndex={-1}>
          {t('History of {title}', { title: page.title })}
        </h2>
        <p className="kb-view-text">{tn('{count} version', '{count} versions', page.revisionCount)}</p>
      </header>
      {error && (
        <p className="kb-alert danger" role="alert">
          {error}
        </p>
      )}
      <div className="kb-history-body">
        <nav className="kb-revisions" aria-label={t('Versions')}>
          <ol>
            {page.revisions.slice(0, shown).map((item) => (
              <li key={item.version}>
                <WikiLink
                  className={'kb-revision' + (item.version === selected ? ' selected' : '')}
                  href={address({ slug: page.slug, version: String(item.version) })}
                  onOpen={() => open({ slug: page.slug, version: String(item.version) })}
                  aria-current={item.version === selected ? 'true' : undefined}
                >
                  <span className="kb-revision-top">
                    <span className="kb-revision-version">{t('Version {version}', { version: item.version })}</span>
                    <When time={item.createdAt} />
                  </span>
                  <Who name={item.author} members={members} />
                  {item.note && <span className="kb-revision-note">{item.note}</span>}
                </WikiLink>
              </li>
            ))}
          </ol>
          {page.revisions.length > shown && (
            <button type="button" className="btn small kb-more" onClick={() => setShown((count) => count + STEP)}>
              {t('Show older versions')}
            </button>
          )}
        </nav>
        <div className="kb-version">
          {!exists && <p className="kb-alert danger">{t('This page has no version {version}.', { version: selected })}</p>}
          {exists && (
            <>
              <div className="kb-version-head">
                <div>
                  <h3 className="kb-version-title">
                    {selected === page.version ? t('Version {version}, the newest', { version: selected }) : t('Version {version}', { version: selected })}
                  </h3>
                  {revision && (
                    <p className="kb-version-meta">
                      <Who name={revision.author} members={members} /> <When time={revision.createdAt} />
                      {revision.note && <span className="kb-revision-note"> · {revision.note}</span>}
                    </p>
                  )}
                </div>
                <div className="kb-version-actions">
                  <div className="kb-switch" role="group" aria-label={t('Show')}>
                    <button type="button" aria-pressed={view === 'changes'} onClick={() => setView('changes')}>
                      {t('What changed')}
                    </button>
                    <button type="button" aria-pressed={view === 'text'} onClick={() => setView('text')}>
                      {t('The text')}
                    </button>
                  </div>
                  {selected !== page.version && (
                    <button type="button" className="btn small" onClick={restore} disabled={!ready || working}>
                      <RotateCcw size={13} /> {t('Restore this version')}
                    </button>
                  )}
                </div>
              </div>
              {texts.key === key && texts.error && <p className="kb-alert danger">{texts.error}</p>}
              {!ready && !(texts.key === key && texts.error) && <p className="kb-muted">{t('Loading the version…')}</p>}
              {ready && view === 'changes' && (
                <>
                  {texts.previous && texts.previous.title !== texts.current.title && (
                    <p className="kb-version-change">{t('Title: “{before}” became “{after}”.', { before: texts.previous.title, after: texts.current.title })}</p>
                  )}
                  {texts.previous && (texts.previous.summary || '') !== (texts.current.summary || '') && (
                    <p className="kb-version-change">{t('The summary changed.')}</p>
                  )}
                  {!texts.previous && <p className="kb-version-change">{t('The first version: every line is new.')}</p>}
                  <PageDiff
                    key={key}
                    before={texts.previous?.body ?? ''}
                    after={texts.current.body}
                    label={t('What version {version} changed', { version: selected })}
                  />
                </>
              )}
              {ready && view === 'text' && <RichMarkdown body={texts.current.body} dark={dark} wikiLinks onLink={onLink} className="at-prose kb-prose" />}
            </>
          )}
        </div>
      </div>
    </section>
  );
}
