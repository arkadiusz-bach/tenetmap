// The code of a task (code_ref, assumption zs-zadanie-repo-galaz): the repository and branch of each repository the
// task changes, with the newest commit of its result. Plain functions for src/TaskCode.jsx, tested in
// tests/taskCode.test.mjs.

const REPO = /^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})\/[A-Za-z0-9._-]{1,100}$/;
const SHA = /^[0-9a-f]{7,40}$/;

// The addresses on GitHub of a branch and of a commit; none for what is not a repository or a commit.
export function codeLinks(ref) {
  const repo = String(ref?.repo || '');
  const branch = String(ref?.branch || '');
  const commit = String(ref?.commit || '');
  if (!REPO.test(repo)) return { branchUrl: '', commitUrl: '', shortCommit: '' };
  const base = 'https://github.com/' + repo;
  return {
    branchUrl: branch ? base + '/tree/' + branch.split('/').map(encodeURIComponent).join('/') : '',
    commitUrl: SHA.test(commit) ? base + '/commit/' + commit : '',
    shortCommit: SHA.test(commit) ? commit.slice(0, 7) : '',
  };
}

// The rows of the editor as code_ref: blank rows go, a repository named twice keeps its last row, and a row keeps
// its commit only while its repository and branch stay as they were.
export function codeRefValues(rows, before = []) {
  const kept = new Map();
  for (const row of rows) {
    const repo = String(row.repo || '').trim();
    const branch = String(row.branch || '').trim();
    if (!repo && !branch) continue;
    const old = before.find((r) => r.repo === repo && r.branch === branch);
    kept.set(repo.toLowerCase(), old?.commit ? { repo, branch, commit: old.commit } : { repo, branch });
  }
  return [...kept.values()];
}
