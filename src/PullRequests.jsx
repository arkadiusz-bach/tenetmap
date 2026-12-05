import React, { useState } from 'react';
import {
  ArrowUpRight,
  ChevronDown,
  ChevronRight,
  GitMerge,
  GitPullRequest,
  GitPullRequestClosed,
  GitPullRequestDraft,
  Plus,
  X,
} from 'lucide-react';
import {
  CHECK_STATES,
  LINK_REASONS,
  PULL_STATES,
  REVIEW_STATES,
  REVIEW_VERDICTS,
  boardMark,
  checksText,
  matchable,
  pinned,
  pullName,
  repoNotes,
  reviewerLines,
  unknownReason,
  unpinned,
} from './pulls.mjs';
import { safeUrl, sinceText } from './team.mjs';
import { t, tn } from './i18n.mjs';
import './pullRequests.css';

const ICONS = { open: GitPullRequest, draft: GitPullRequestDraft, merged: GitMerge, closed: GitPullRequestClosed };

function PullIcon({ state, size = 14 }) {
  const Icon = ICONS[state] || GitPullRequest;
  return <Icon size={size} aria-hidden="true" className={'pull-icon ' + state} />;
}

// The pull requests of a task on its board card: the icon and number of the one that matters now, how many more
// there are, and a dot for the state of its CI. The whole state is in the title.
export function PullChip({ pulls }) {
  const mark = boardMark(pulls);
  if (!mark) return null;
  return (
    <span className={'board-chip pull ' + mark.state} title={mark.title}>
      <PullIcon state={mark.state} size={11} /> #{mark.number}
      {mark.more > 0 && <small>+{mark.more}</small>}
      {mark.checks !== 'none' && <i className={'pull-ci ' + mark.checks} aria-hidden="true" />}
    </span>
  );
}

function External({ href, children, className }) {
  const url = safeUrl(href);
  if (!url) return <span className={className}>{children}</span>;
  return (
    <a className={className} href={url} target="_blank" rel="noreferrer">
      {children}
    </a>
  );
}

function Commits({ pull }) {
  const [open, setOpen] = useState(false);
  if (!pull.commit_count) return null;
  const Arrow = open ? ChevronDown : ChevronRight;
  return (
    <>
      <button type="button" className="textbtn pull-toggle" aria-expanded={open} onClick={() => setOpen(!open)}>
        <Arrow size={13} aria-hidden="true" /> {tn('{count} commit', '{count} commits', pull.commit_count)}
      </button>
      {open && (
        <ul className="pull-commits">
          {pull.commits.map((commit) => (
            <li key={commit.sha}>
              <code>{commit.sha}</code> {commit.subject}
              {commit.author && <small className="muted"> · {commit.author}</small>}
            </li>
          ))}
          {pull.commit_count > pull.commits.length && (
            <li className="muted">{t('Only the newest {shown} of {count} commits show here.', { shown: pull.commits.length, count: pull.commit_count })}</li>
          )}
        </ul>
      )}
    </>
  );
}

function PullCard({ pull, onUnpin, busy }) {
  const name = pull.repo + '#' + pull.number;
  const unpin = onUnpin && (
    <button type="button" className="textbtn pull-unpin" disabled={busy} onClick={onUnpin}
      title={t('Unpin {name} from this task', { name })} aria-label={t('Unpin {name} from this task', { name })}>
      <X size={13} aria-hidden="true" /> {t('Unpin')}
    </button>
  );
  if (pull.state === 'unknown')
    return (
      <li className="pull-card unknown">
        <div className="pull-head">
          <External className="pull-name" href={pull.url}>
            <PullIcon state="unknown" /> {name} <ArrowUpRight size={12} aria-hidden="true" />
          </External>
          {unpin}
        </div>
        <p className="pull-note">{unknownReason(pull)}</p>
      </li>
    );
  const { checks, review } = pull;
  const attention = checks.items.filter((item) => item.state === 'failure' || item.state === 'pending');
  const reviewers = reviewerLines(review);
  const moment = pull.state === 'merged' ? t('merged {when}', { when: sinceText(pull.merged_at) })
    : pull.state === 'closed' ? t('closed {when}', { when: sinceText(pull.closed_at) })
      : t('changed {when}', { when: sinceText(pull.updated_at) });
  return (
    <li className={'pull-card ' + pull.state}>
      <div className="pull-head">
        <span className={'pull-state ' + pull.state}>
          <PullIcon state={pull.state} size={13} /> {PULL_STATES[pull.state]}
        </span>
        <External className="pull-name" href={pull.url}>
          {name} <ArrowUpRight size={12} aria-hidden="true" />
        </External>
        {unpin}
      </div>
      <strong className="pull-title">{pull.title}</strong>
      <p className="pull-facts">
        {pull.author && pull.author + ' · '}
        <code>{pull.branch}</code> → <code>{pull.base}</code>
        {' · ' + moment}
      </p>
      <p className={'pull-line ' + checks.state}>
        <i className={'pull-ci ' + checks.state} aria-hidden="true" />
        <b>{CHECK_STATES[checks.state]}</b>
        {checks.state !== 'none' && <span className="muted">{checksText(checks)}</span>}
      </p>
      {attention.length > 0 && (
        <ul className="pull-checks">
          {attention.map((item, index) => (
            <li key={item.name + index}>
              <i className={'pull-ci ' + item.state} aria-hidden="true" />
              <External href={item.url}>{item.name}</External>
            </li>
          ))}
        </ul>
      )}
      <p className={'pull-line review-' + review.state}>
        <i className={'pull-review ' + review.state} aria-hidden="true" />
        <b>{REVIEW_STATES[review.state]}</b>
        {review.requested.length > 0 && (
          <span className="muted">{t('asked for a review: {names}', { names: review.requested.join(', ') })}</span>
        )}
      </p>
      {reviewers.length > 0 && (
        <ul className="pull-reviews">
          {reviewers.map((item) => (
            <li key={item.reviewer} className={item.state}>
              <External href={item.url}>{item.reviewer}: {REVIEW_VERDICTS[item.state] || item.state}</External>
              <small className="muted">
                {' · '}{sinceText(item.at)}
                {item.stale && ' · ' + t('before the newest commit')}
              </small>
            </li>
          ))}
        </ul>
      )}
      <Commits pull={pull} />
      <small className="pull-why muted">{LINK_REASONS[pull.link] || pull.link}</small>
    </li>
  );
}

// The pull requests of one task with their state on GitHub: CI, reviews and commits. summary is `pulls` of
// /api/state (null while the project lists no repository and no task names a pull request). The owner pins a pull
// request by its address and unpins one; both are edits of the task field `pulls`, sent through request.
export default function PullRequests({ task, summary, busy, request }) {
  const [adding, setAdding] = useState(false);
  const [value, setValue] = useState('');
  if (!summary) return null;
  const pulls = summary.tasks?.[task.id] || [];
  const repos = (summary.repos || []).map((repo) => repo.repo);
  const name = pullName(value, repos);
  const notes = repoNotes(summary, pulls);
  const edit = (list) => request({ action: 'edit', task_id: task.id, values: { pulls: list }, expected_updated_at: task.updated_at });
  async function pin(e) {
    e.preventDefault();
    if (!name || busy) return;
    if (await edit(pinned(task, name))) {
      setValue('');
      setAdding(false);
    }
  }
  return (
    <section className="pulls" aria-label={t('Pull requests')}>
      <h4 className="pulls-head">
        <GitPullRequest size={15} aria-hidden="true" /> {t('Pull requests')}
        {pulls.length > 0 && <span className="muted">{pulls.length}</span>}
        {request && !adding && (
          <button type="button" className="textbtn" disabled={busy} onClick={() => setAdding(true)}>
            <Plus size={13} aria-hidden="true" /> {t('Pin a pull request')}
          </button>
        )}
      </h4>
      {notes.stale.map((note) => (
        <p key={note.repo} className="pulls-stale" role="status">
          <b>{note.repo}</b> {note.text} {t('What shows here is the last state that was read.')}
        </p>
      ))}
      {pulls.length > 0 ? (
        <ul className="pull-list">
          {pulls.map((pull) => (
            <PullCard key={pull.repo + '#' + pull.number} pull={pull} busy={busy}
              onUnpin={request && pull.link === 'manual' ? () => edit(unpinned(task, pull)) : null} />
          ))}
        </ul>
      ) : (
        <p className="muted pulls-empty">
          {matchable(task.id)
            ? t('None yet. A pull request shows here by itself when its title or the name of its branch holds {id}, or when its description has the line “Task: {id}”.', { id: task.id })
            : t('None yet. The ID {id} is an ordinary word, so no pull request is matched to it by itself: pin one here.', { id: task.id })}
        </p>
      )}
      {notes.unread.length > 0 && (
        <p className="muted pulls-unread" role="status">
          {t('GitHub cannot be read for {repos} now, so pull requests from there do not show. The project settings say why.', {
            repos: notes.unread.join(', '),
          })}
        </p>
      )}
      {adding && (
        <form className="pulls-pin" onSubmit={pin}>
          <input value={value} onChange={(e) => setValue(e.target.value)} autoFocus autoComplete="off" spellCheck={false}
            aria-label={t('Pull request to pin')}
            placeholder={repos.length === 1 ? t('Address on GitHub, owner/name#number or just the number')
              : t('Address on GitHub or owner/name#number')} />
          <button type="submit" className="btn small primary" disabled={busy || !name}>{t('Pin')}</button>
          <button type="button" className="btn small" onClick={() => { setAdding(false); setValue(''); }}>{t('Cancel')}</button>
          {value.trim() && !name && (
            <small className="pulls-hint" role="status">
              {t('Paste the address of the pull request from the browser, e.g. https://github.com/owner/name/pull/12.')}
            </small>
          )}
        </form>
      )}
    </section>
  );
}
