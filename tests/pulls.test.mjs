import test from 'node:test';
import assert from 'node:assert/strict';
import {
  boardMark,
  checksText,
  matchable,
  pinned,
  pullName,
  repoNotes,
  resultPullShown,
  reviewerLines,
  sameRef,
  unknownReason,
  unpinned,
} from '../src/pulls.mjs';

const pull = (number, state, checks = 'none', review = 'none') => ({
  repo: 'anna/shop',
  number,
  state,
  checks: { state: checks, passed: 0, failed: 0, pending: 0, items: [] },
  review: { state: review, reviews: [], requested: [] },
});

test('a pull request is named by its address, by owner/name#number or by its number alone', () => {
  assert.equal(pullName('https://github.com/anna/shop/pull/12'), 'anna/shop#12');
  assert.equal(pullName(' https://www.github.com/anna/shop/pull/12/files?w=1 '), 'anna/shop#12');
  assert.equal(pullName('anna/shop#7'), 'anna/shop#7');
  assert.equal(pullName('#7', ['anna/shop']), 'anna/shop#7');
  assert.equal(pullName('7', ['anna/shop']), 'anna/shop#7');
  // A bare number says nothing when the project has several repositories, or none.
  assert.equal(pullName('7', ['anna/shop', 'anna/vault']), null);
  assert.equal(pullName('7'), null);
  for (const wrong of ['', 'anna/shop', 'anna/shop#0', 'https://github.com/anna/shop/issues/12',
    'https://example.com/anna/shop/pull/12', 'https://github.com/anna/shop/pull/12 and more', null])
    assert.equal(pullName(wrong, ['anna/shop']), null, String(wrong));
});

test('pinning adds a pull request once and unpinning leaves the others', () => {
  const task = { pulls: ['anna/shop#7'] };
  assert.deepEqual(pinned(task, 'anna/shop#9'), ['anna/shop#7', 'anna/shop#9']);
  assert.deepEqual(pinned(task, 'Anna/Shop#7'), ['anna/shop#7']);
  assert.deepEqual(pinned({}, 'anna/shop#9'), ['anna/shop#9']);
  assert.equal(sameRef('Anna/Shop#7', { repo: 'anna/shop', number: 7 }), true);
  assert.equal(sameRef('anna/shop#70', { repo: 'anna/shop', number: 7 }), false);
  assert.deepEqual(unpinned({ pulls: ['anna/shop#7', 'anna/shop#9'] }, { repo: 'Anna/shop', number: 7 }), ['anna/shop#9']);
  assert.equal(unpinned(task, { repo: 'anna/shop', number: 7 }), null);
});

test('only an ID that cannot be an ordinary word is looked for in titles', () => {
  assert.deepEqual(['T-12', 't-retry', 'a.b', 'login', 'T1', 'ab'].map(matchable), [true, true, true, false, false, false]);
});

test('a board card shows the pull request that matters now', () => {
  assert.equal(boardMark(undefined), null);
  assert.equal(boardMark([{ repo: 'anna/shop', number: 3, state: 'unknown', unknown: 'waiting' }]), null);
  const mark = boardMark([pull(3, 'merged', 'success', 'approved'), pull(8, 'draft'), pull(5, 'open', 'failure', 'changes_requested'),
    pull(6, 'open', 'success')]);
  assert.deepEqual([mark.number, mark.state, mark.checks, mark.more], [5, 'open', 'failure', 3]);
  assert.equal(mark.title, 'anna/shop#5 · Open · CI failed · Review: changes requested · and 3 more pull requests');
  assert.equal(boardMark([pull(4, 'closed'), pull(3, 'merged', 'success')]).number, 3);
  assert.equal(boardMark([pull(4, 'closed')]).title, 'anna/shop#4 · Closed');
});

test('checks in numbers start with what needs attention', () => {
  assert.equal(checksText({ passed: 5, failed: 1, pending: 2 }), 'failed: 1 · running: 2 · passed: 5');
  assert.equal(checksText({ passed: 3, failed: 0, pending: 0 }), 'passed: 3');
  assert.equal(checksText({ passed: 0, failed: 0, pending: 0 }), '');
});

test('every reviewer shows with their last verdict', () => {
  const review = {
    reviews: [
      { reviewer: 'ola', state: 'changes_requested', at: '2026-01-01T10:00:00Z', counts: true },
      { reviewer: 'bartek', state: 'commented', at: '2026-01-01T11:00:00Z', counts: true },
      { reviewer: 'stranger', state: 'approved', at: '2026-01-01T11:30:00Z', counts: false },
      { reviewer: 'ola', state: 'approved', at: '2026-01-01T12:00:00Z', counts: true },
      { reviewer: 'ola', state: 'commented', at: '2026-01-01T13:00:00Z', counts: true },
      { reviewer: 'bartek', state: 'commented', at: '2026-01-01T14:00:00Z', counts: true },
    ],
  };
  assert.deepEqual(reviewerLines(review).map((item) => [item.reviewer, item.state, item.at.slice(11, 13)]),
    [['ola', 'approved', '12'], ['bartek', 'commented', '14']]);
  assert.deepEqual(reviewerLines(undefined), []);
});

test('the link of a result is hidden only when its pull request shows', () => {
  const task = { code: { pull_request: 'https://github.com/Anna/Shop/pull/5' } };
  assert.equal(resultPullShown(task, [pull(5, 'open')]), true);
  assert.equal(resultPullShown(task, [pull(6, 'open')]), false);
  assert.equal(resultPullShown(task, undefined), false);
  assert.equal(resultPullShown({ code: { pull_request: 'https://gitlab.com/anna/shop/-/merge_requests/5' } }, [pull(5, 'open')]), false);
  assert.equal(resultPullShown({}, [pull(5, 'open')]), false);
});

test('a pull request without a state says why', () => {
  assert.match(unknownReason({ repo: 'anna/other', unknown: 'unlisted' }), /anna\/other is not on the list/);
  assert.match(unknownReason({ repo: 'anna/shop', unknown: 'missing' }), /does not show this pull request/);
  assert.match(unknownReason({ repo: 'anna/shop', unknown: 'waiting' }), /Not read yet/);
});

test('repositories that are not current say why', () => {
  const summary = {
    repos: [
      { repo: 'anna/shop', waiting: false },
      { repo: 'anna/vault', waiting: false, error: 'GitHub does not show the repository anna/vault.' },
      { repo: 'anna/docs', waiting: false, paused_until: '2026-01-01T10:30:00Z', paused_reason: 'budget' },
      { repo: 'anna/site', waiting: false, paused_until: '2026-01-01T10:30:00Z', paused_reason: 'limit' },
    ],
  };
  const of = (repo) => ({ ...pull(1, 'open'), repo });
  // A task says why the repositories of its own pull requests are not current.
  const all = repoNotes(summary, ['anna/shop', 'Anna/Vault', 'anna/docs', 'anna/site'].map(of));
  assert.deepEqual(all.stale.map((note) => note.repo), ['anna/vault', 'anna/docs', 'anna/site']);
  assert.equal(all.stale[0].text, 'GitHub does not show the repository anna/vault.');
  assert.match(all.stale[1].text, /^Reading waits until .*read-only token/);
  assert.match(all.stale[2].text, /^GitHub asked for a break until /);
  assert.deepEqual(all.unread, []);
  // Of the others it only names those GitHub refuses: a pull request of the task may be missing from there.
  assert.deepEqual(repoNotes(summary, [of('anna/shop')]), { stale: [], unread: ['anna/vault'] });
  assert.deepEqual(repoNotes(summary), { stale: [], unread: ['anna/vault'] });
  assert.deepEqual(repoNotes(null, [of('anna/shop')]), { stale: [], unread: [] });
});
