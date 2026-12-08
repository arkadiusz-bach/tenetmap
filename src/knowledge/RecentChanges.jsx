import { History } from 'lucide-react';
import React, { useEffect, useState } from 'react';
import { t } from '../i18n.mjs';
import { EmptyState } from '../shell/Page.jsx';
import { pagesApi } from './pagesApi.mjs';
import { When, Who, WikiLink } from './WikiParts.jsx';

// How many changes the log reads at first, and at most (the server's limit).
const FIRST = 100;
const MOST = 200;

// The change log of the project's pages: each saved version, newest first, with who saved it (agents marked), the
// page, the note and when. The page's title opens the page, the version opens its change in the history.
// address(params) is the address of a view of the wiki; open(params) goes there.
export default function RecentChanges({ pid, members, address, open, initial = null }) {
  const [limit, setLimit] = useState(FIRST);
  const [state, setState] = useState({ changes: initial, error: '' });
  useEffect(() => {
    let active = true;
    pagesApi.log(pid, limit).then(
      (changes) => active && setState({ changes, error: '' }),
      (error) => active && setState({ changes: null, error: error.message }),
    );
    return () => {
      active = false;
    };
  }, [pid, limit]);
  const { changes, error } = state;
  return (
    <section className="kb-changes" aria-labelledby="kb-changes-title">
      <header className="kb-view-head">
        <h2 id="kb-changes-title" className="kb-view-title" tabIndex={-1}>
          {t('Recent changes')}
        </h2>
        <p className="kb-view-text">{t('Every version people and agents saved of the project\'s pages, the newest first.')}</p>
      </header>
      {error && (
        <p className="kb-alert danger" role="alert">
          {error}
        </p>
      )}
      {!error && !changes && <p className="kb-muted">{t('Loading the changes…')}</p>}
      {changes?.length === 0 && (
        <EmptyState icon={History} title={t('No changes yet')} text={t('Each save of a page shows here, with who made it and why.')} />
      )}
      {changes?.length > 0 && (
        <ol className="kb-change-list">
          {changes.map((change) => (
            <li key={change.slug + '@' + change.version} className="kb-change">
              <Who name={change.author} members={members} />
              <div className="kb-change-main">
                <WikiLink className="kb-change-title" href={address({ slug: change.slug })} onOpen={() => open({ slug: change.slug })}>
                  {change.title || change.slug}
                </WikiLink>
                <span className="kb-change-slug">{change.slug}</span>
                {change.note && <p className="kb-change-note">{change.note}</p>}
              </div>
              <WikiLink
                className="kb-change-version"
                href={address({ slug: change.slug, version: String(change.version) })}
                onOpen={() => open({ slug: change.slug, version: String(change.version) })}
                title={t('Show what this version changed')}
              >
                {change.version === 1 ? t('Created') : t('Version {version}', { version: change.version })}
              </WikiLink>
              <When time={change.createdAt} />
            </li>
          ))}
        </ol>
      )}
      {changes?.length === limit && limit < MOST && (
        <button type="button" className="btn small kb-more" onClick={() => setLimit(MOST)}>
          {t('Show older changes')}
        </button>
      )}
    </section>
  );
}
