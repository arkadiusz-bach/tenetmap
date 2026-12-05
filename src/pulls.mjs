// Pure helpers for the pull requests of tasks, as the server reads them from GitHub (github_pulls.py) and gives
// them in /api/state under `pulls`. Tested in tests/pulls.test.mjs.
import { language, t, tn } from './i18n.mjs';

const REPO = '[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}';
const PULL_URL = new RegExp(`^https?://(?:www\\.)?github\\.com/(${REPO})/pull/([1-9]\\d{0,8})(?:[/?#]\\S*)?$`);
const PULL_REF = new RegExp(`^(${REPO})#([1-9]\\d{0,8})$`);
const NUMBER = /^#?([1-9]\d{0,8})$/;

// What someone typed to pin a pull request, as owner/name#number: its address on GitHub, owner/name#number, or
// just the number when the project has one repository. null for anything else; the server checks the same way.
export function pullName(value, repos = []) {
  const text = String(value || '').trim();
  const match = PULL_URL.exec(text) || PULL_REF.exec(text);
  if (match) return match[1] + '#' + Number(match[2]);
  const number = NUMBER.exec(text);
  return number && repos.length === 1 ? repos[0] + '#' + Number(number[1]) : null;
}

const fold = (name) => String(name).toLowerCase();
// Whether a pinned name (owner/name#number) is this pull request. GitHub ignores letter case in names.
export const sameRef = (name, pull) => fold(name) === fold(pull.repo + '#' + pull.number);

// The pinned list of a task with one more pull request, and without one (null when none is left).
const pinnedList = (task) => (Array.isArray(task.pulls) ? task.pulls : []);
export function pinned(task, name) {
  const list = pinnedList(task);
  return list.some((item) => fold(item) === fold(name)) ? list : [...list, name];
}
export function unpinned(task, pull) {
  const left = pinnedList(task).filter((item) => !sameRef(item, pull));
  return left.length ? left : null;
}

// The server looks for a task ID in titles and branch names only when it cannot be an ordinary word.
export const matchable = (taskId) => taskId.length >= 3 && /[0-9_.:-]/.test(taskId);

export const PULL_STATES = {
  open: t('Open'),
  draft: t('Draft'),
  merged: t('Merged'),
  closed: t('Closed'),
};
export const CHECK_STATES = {
  success: t('CI passed'),
  failure: t('CI failed'),
  pending: t('CI is running'),
  none: t('No CI results'),
};
export const REVIEW_STATES = {
  approved: t('Review: approved'),
  changes_requested: t('Review: changes requested'),
  review_requested: t('Review: waits for the reviewer'),
  commented: t('Review: comments only'),
  none: t('No review yet'),
};
export const REVIEW_VERDICTS = {
  approved: t('approved'),
  changes_requested: t('requested changes'),
  commented: t('commented'),
  dismissed: t('review dismissed'),
};
// Why a pull request shows at a task.
export const LINK_REASONS = {
  manual: t('Pinned by hand'),
  result: t('Named in the result of the task'),
  title: t('Its title holds the task ID'),
  branch: t('The name of its branch holds the task ID'),
  body: t('Its description names the task'),
  commit: t('Its newest commit is a commit of the result'),
};

// Why a pull request that a task names shows without its state.
export function unknownReason(pull) {
  if (pull.unknown === 'unlisted')
    return t('The repository {repo} is not on the list of this project. Add it in the project settings to see the state here.', {
      repo: pull.repo,
    });
  if (pull.unknown === 'missing')
    return t('GitHub does not show this pull request. Check its number and whether the project may read the repository.');
  return t('Not read yet. Its state comes with the next look at GitHub.');
}

// The checks of a pull request in numbers, the ones that need attention first.
export function checksText(checks) {
  const parts = [];
  if (checks.failed) parts.push(t('failed: {count}', { count: checks.failed }));
  if (checks.pending) parts.push(t('running: {count}', { count: checks.pending }));
  if (checks.passed) parts.push(t('passed: {count}', { count: checks.passed }));
  return parts.join(' · ');
}

// The last word of every reviewer whose review counts: a verdict stays when a comment follows it.
export function reviewerLines(review) {
  const last = new Map();
  for (const item of review?.reviews || []) {
    if (!item.counts) continue;
    const known = last.get(item.reviewer);
    if (!known || item.state !== 'commented' || known.state === 'commented') last.set(item.reviewer, item);
  }
  return [...last.values()];
}

const RANK = { open: 0, draft: 1, merged: 2, closed: 3 };
// What a card on the board says about the pull requests of its task: the one that matters most now (an open one
// before a merged one before a closed one), the state of its CI, and how many more there are.
export function boardMark(pulls) {
  const known = (pulls || []).filter((pull) => pull.state in RANK);
  if (!known.length) return null;
  const first = known.reduce((best, pull) => (RANK[pull.state] < RANK[best.state] ? pull : best));
  const more = known.length - 1;
  const title = [
    first.repo + '#' + first.number,
    PULL_STATES[first.state],
    first.checks.state === 'none' ? null : CHECK_STATES[first.checks.state],
    first.review.state === 'none' ? null : REVIEW_STATES[first.review.state],
    more ? tn('and {count} more pull request', 'and {count} more pull requests', more) : null,
  ];
  return {
    number: first.number,
    state: first.state,
    checks: first.checks.state,
    review: first.review.state,
    more,
    title: title.filter(Boolean).join(' · '),
  };
}

// Whether the pull request that the result of a task names is among the ones shown for it.
export function resultPullShown(task, pulls) {
  const name = pullName(task.code?.pull_request);
  return Boolean(name && (pulls || []).some((pull) => sameRef(name, pull)));
}

const clock = (time) => new Date(time).toLocaleTimeString(language, { hour: '2-digit', minute: '2-digit' });

// What keeps the state of a repository from being current: GitHub's refusal, or a wait for its request limit.
export function repoNote(repo) {
  if (repo.error) return repo.error;
  if (!repo.paused_until) return null;
  if (repo.paused_reason === 'budget')
    return t('Reading waits until {time}: without a token GitHub allows an address few requests an hour. A read-only token in the project settings lifts this limit.', {
      time: clock(repo.paused_until),
    });
  return t('GitHub asked for a break until {time}: the request limit is used up.', { time: clock(repo.paused_until) });
}

// What a task should say about repositories that are not current. stale: the repositories of the pull requests
// it shows, with the reason ([{repo, text}]). unread: other repositories that GitHub refuses, whose pull requests
// may be missing here (names).
export function repoNotes(summary, pulls = []) {
  const shown = new Set(pulls.map((pull) => fold(pull.repo)));
  const stale = [];
  const unread = [];
  for (const repo of summary?.repos || []) {
    const text = repoNote(repo);
    if (!text) continue;
    if (shown.has(fold(repo.repo))) stale.push({ repo: repo.repo, text });
    else if (repo.error) unread.push(repo.repo);
  }
  return { stale, unread };
}
