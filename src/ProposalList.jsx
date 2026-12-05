import React, { useMemo, useState } from 'react';
import { ChevronRight, GitPullRequest, Search, TriangleAlert } from 'lucide-react';
import { t } from './i18n.mjs';
import { WarnIcon } from './RuleStatus.jsx';
import './proposalList.css';

// Which drafts each quick filter keeps. "Needs you" is what waits for the owner's decision.
const GROUPS = {
  attention: (p) => p.status === 'pending',
  author: (p) => p.status === 'changes_requested',
  decided: (p) => p.status === 'approved' || p.status === 'rejected',
  all: () => true,
};

function remembered(key, fallback) {
  try {
    return localStorage.getItem(key) || fallback;
  } catch {
    return fallback;
  }
}
function remember(key, value) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // Without storage the choice lasts until the page reloads.
  }
}

// The drafts of map changes: by default those of the current project, with quick filters for what needs
// a decision, what waits for its author and what is decided, and a search over the reason and the author.
export default function ProposalList({ proposals, pid, projectName, renderStatus, onOpen }) {
  const [scope, setScopeState] = useState(() => remembered('proposals.scope', 'project'));
  const inScope = useMemo(
    () => (scope === 'all' ? proposals : proposals.filter((p) => p.project_id === pid)),
    [proposals, pid, scope],
  );
  const counts = useMemo(
    () => Object.fromEntries(Object.entries(GROUPS).map(([key, keep]) => [key, inScope.filter(keep).length])),
    [inScope],
  );
  const [group, setGroupState] = useState(() => remembered('proposals.group', ''));
  // Until the owner picks a filter, the page opens on what needs them, if anything does.
  const shown = group || (counts.attention ? 'attention' : 'all');
  const [author, setAuthor] = useState('');
  const [rules, setRules] = useState(false);
  const [search, setSearch] = useState('');
  const authors = useMemo(() => [...new Set(inScope.map((p) => p.author).filter(Boolean))].sort(), [inScope]);
  const needle = search.trim().toLowerCase();
  const visible = inScope.filter(
    (p) =>
      GROUPS[shown](p) &&
      (!author || p.author === author) &&
      (!rules || p.rule_changes > 0) &&
      (!needle || [p.reason, p.author, p.project_name, p.id].join(' ').toLowerCase().includes(needle)),
  );
  const filtered = shown !== 'all' || author || rules || needle;
  const setScope = (value) => {
    setScopeState(value);
    remember('proposals.scope', value);
  };
  const setGroup = (value) => {
    setGroupState(value);
    remember('proposals.group', value);
  };
  const chips = [
    ['attention', t('Needs your decision')],
    ['author', t('Waiting for the author')],
    ['decided', t('Decided')],
    ['all', t('All')],
  ];
  return (
    <section className="listboard proposal-list">
      <div className="proposal-filters">
        <div className="proposal-scope" role="group" aria-label={t('Which projects')}>
          <button type="button" aria-pressed={scope !== 'all'} onClick={() => setScope('project')} title={projectName}>
            {t('This project')}
          </button>
          <button type="button" aria-pressed={scope === 'all'} onClick={() => setScope('all')}>
            {t('All projects')}
          </button>
        </div>
        <div className="proposal-chips" role="group" aria-label={t('State of the draft')}>
          {chips.map(([key, label]) => (
            <button type="button" key={key} aria-pressed={shown === key}
              className={'proposal-chip' + (key === 'attention' && counts.attention ? ' attention' : '')}
              onClick={() => setGroup(key)}>
              {label}
              <b>{counts[key]}</b>
            </button>
          ))}
          <button type="button" aria-pressed={rules} className="proposal-chip" onClick={() => setRules((v) => !v)}
            title={t('Only drafts that change binding assumptions')}>
            <TriangleAlert size={13} aria-hidden="true" /> {t('Changes assumptions')}
          </button>
        </div>
        <div className="proposal-search">
          <label className="proposal-searchbox">
            <Search size={15} aria-hidden="true" />
            <input type="search" value={search} onChange={(e) => setSearch(e.target.value)}
              placeholder={t('Search the drafts')} aria-label={t('Search the drafts')} />
          </label>
          {authors.length > 1 && (
            <select value={author} onChange={(e) => setAuthor(e.target.value)} aria-label={t('Author')}>
              <option value="">{t('All authors')}</option>
              {authors.map((name) => (
                <option key={name} value={name}>{name}</option>
              ))}
            </select>
          )}
        </div>
      </div>
      {visible.length ? (
        visible.map((p) => (
          <button className="listitem" key={p.id} onClick={() => onOpen(p)}>
            <span className="listicon">
              <GitPullRequest size={20} />
            </span>
            <span className="stretch">
              <strong>{p.reason}</strong>
              <small>
                {scope === 'all' && <>{p.project_name} · </>}
                {p.author} · v{p.version}
              </small>
            </span>
            {p.rule_changes > 0 && (
              <span className="rule-badge" title={t('The draft changes binding assumptions')}>
                <WarnIcon size={12} /> {t('Assumptions: {count}', { count: p.rule_changes })}
              </span>
            )}
            {renderStatus(p.status)}
            <ChevronRight size={16} />
          </button>
        ))
      ) : (
        <div className="empty">
          <GitPullRequest />
          {inScope.length === 0 ? (
            <>
              <h3>{t('No proposals')}</h3>
              <p>{t('Open the assistant and describe the first change.')}</p>
            </>
          ) : (
            <>
              <h3>{shown === 'attention' && !author && !rules && !needle ? t('Nothing waits for your decision') : t('No drafts match the filters')}</h3>
              {filtered && (
                <button type="button" className="btn small" onClick={() => { setGroup('all'); setAuthor(''); setRules(false); setSearch(''); }}>
                  {t('Show all drafts')}
                </button>
              )}
            </>
          )}
        </div>
      )}
    </section>
  );
}
