import React, { useEffect, useRef, useState } from 'react';
import { ArrowUpRight, KeyRound, RefreshCw, Trash2 } from 'lucide-react';
import Trans from './Trans.jsx';
import { repoNote } from './pulls.mjs';
import { language, t, tn } from './i18n.mjs';
import { useConfirm } from './shell/ConfirmDialog.jsx';
import './pullRequests.css';

const NEW_TOKEN = 'https://github.com/settings/personal-access-tokens/new';
const clock = (time) => new Date(time).toLocaleTimeString(language, { hour: '2-digit', minute: '2-digit' });

function repoState(repo) {
  const note = repoNote(repo);
  if (note) return [repo.error ? 'failure' : 'pending', note];
  if (repo.waiting) return ['pending', t('Waits for the first read.')];
  const facts = [
    t('Read at {time}', { time: clock(repo.synced_at) }),
    tn('{count} pull request', '{count} pull requests', repo.pulls),
    repo.private === true ? t('private') : repo.private === false ? t('public') : null,
  ];
  return ['success', facts.filter(Boolean).join(' · ')];
}

// How a project reads its repositories on GitHub: what each one last answered, and the read-only token for
// private ones. repos is the saved list of the project and stamp changes when the project does; both make the
// section read its state again. The token goes to the server once and never comes back.
export default function GitHubAccess({ projectId, api, disabled, repos, stamp }) {
  const [view, setView] = useState(null);
  const [loadError, setLoadError] = useState('');
  const [token, setToken] = useState('');
  const [replacing, setReplacing] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [note, setNote] = useState('');
  const [confirmDialog, askToConfirm] = useConfirm();
  const read = useRef(() => {});
  const listed = JSON.stringify(repos || []);

  useEffect(() => {
    let current = true;
    read.current = () =>
      api('/api/github?project=' + encodeURIComponent(projectId)).then(
        (data) => {
          if (!current) return;
          setView(data);
          setLoadError('');
        },
        (e) => current && setLoadError(e.message),
      );
    read.current();
    // The worker reads GitHub every minute without telling the page when nothing people see changed.
    const timer = setInterval(() => read.current(), 20000);
    return () => {
      current = false;
      clearInterval(timer);
    };
  }, [projectId, stamp, listed]);

  async function act(body, done) {
    setBusy(true);
    setError('');
    setNote('');
    try {
      setView(await api('/api/github', { project_id: projectId, ...body }));
      done();
      setTimeout(() => read.current(), 3000);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  function save(e) {
    e.preventDefault();
    if (!token.trim()) return;
    act({ action: 'token', token: token.trim() }, () => {
      setToken('');
      setReplacing(false);
      setNote(t('GitHub accepted the token. It is saved.'));
    });
  }
  async function remove() {
    const yes = await askToConfirm({
      title: t('Remove the token? Tenetmap will then read only public repositories.'),
      confirmLabel: t('Remove the token'),
      danger: true,
    });
    if (yes) act({ action: 'token', token: '' }, () => setNote(t('The token is removed.')));
  }
  const off = busy || disabled;
  const minutes = view ? Math.round(view.interval / 60) : 0;

  return (
    <section className="settings-section github-access" aria-labelledby="settings-github">
      <h2 id="settings-github">{t('Pull requests from GitHub')}</h2>
      <p className="settings-intro">
        {t('Tenetmap reads the pull requests of the repositories above and shows them at the tasks they belong to, with the state of CI and reviews. It only reads: it never writes anything to GitHub.')}
      </p>
      {!view ? (
        loadError ? <p className="alert" role="alert">{loadError}</p> : <p className="muted">{t('Loading the settings…')}</p>
      ) : (
        <>
          {view.repos.length === 0 ? (
            <p className="settings-empty">{t('Add a repository above and save the list. Its pull requests then show at the tasks.')}</p>
          ) : (
            <>
              <ul className="github-repos">
                {view.repos.map((repo) => {
                  const [state, text] = repoState(repo);
                  return (
                    <li key={repo.repo}>
                      <i className={'pull-ci ' + state} aria-hidden="true" />
                      <b>{repo.repo}</b>
                      <span className={state === 'failure' ? 'github-problem' : 'muted'}>{text}</span>
                      {repo.checks === 'denied' && (
                        <span className="github-problem">
                          {t('The token may not read the results of CI. Give it the read-only permission “Actions”, then read again.')}
                        </span>
                      )}
                      {repo.statuses === 'denied' && (
                        <span className="github-problem">
                          {t('The token may not read commit statuses. Give it the read-only permission “Commit statuses”, then read again.')}
                        </span>
                      )}
                    </li>
                  );
                })}
              </ul>
              <div className="settings-actions github-read">
                <button type="button" className="btn" disabled={off}
                  onClick={() => act({ action: 'refresh' }, () => setNote(t('Reading GitHub now. The state shows in a moment.')))}>
                  <RefreshCw size={15} aria-hidden="true" /> {t('Read now')}
                </button>
                <span className="muted">{t('Tenetmap reads by itself every {minutes} min.', { minutes })}</span>
              </div>
            </>
          )}

          <h3>{t('Access')}</h3>
          {view.connected ? (
            <>
              <p className="github-connected">
                <KeyRound size={15} aria-hidden="true" />
                {view.login ? t('A token of the GitHub account {login} is saved.', { login: view.login }) : t('A token is saved.')}
              </p>
              {view.can_write && (
                <p className="pulls-stale">
                  {t('This is a classic token that can also write to GitHub. Tenetmap only reads, but a token that can only read is safer: replace it with a fine-grained token with the permissions below.')}
                </p>
              )}
            </>
          ) : (
            <p className="settings-intro">
              {t('No token is set, so Tenetmap reads only public repositories, and less often: without a token GitHub allows an address 60 requests an hour. With a read-only token private repositories work too and a change shows within a minute.')}
            </p>
          )}
          {view.connected && !replacing ? (
            <div className="settings-actions">
              <button type="button" className="btn" disabled={off} onClick={() => { setReplacing(true); setNote(''); }}>
                <KeyRound size={15} aria-hidden="true" /> {t('Replace the token')}
              </button>
              <button type="button" className="btn" disabled={off} onClick={remove}>
                <Trash2 size={15} aria-hidden="true" /> {t('Remove the token')}
              </button>
            </div>
          ) : (
            <form className="github-token" onSubmit={save}>
              <label className="field">
                <span>{t('Read-only token of GitHub')}</span>
                <input type="password" value={token} onChange={(e) => setToken(e.target.value)} disabled={off}
                  autoComplete="off" spellCheck={false} placeholder="github_pat_…" />
              </label>
              <button type="submit" className="btn primary" disabled={off || !token.trim()}>
                {busy ? t('Checking…') : t('Check and save the token')}
              </button>
              {replacing && (
                <button type="button" className="btn" disabled={busy} onClick={() => { setReplacing(false); setToken(''); setError(''); }}>
                  {t('Cancel')}
                </button>
              )}
            </form>
          )}
          {error && <p className="alert" role="alert">{error}</p>}
          {note && !error && <p className="settings-saved" role="status">{note}</p>}
          <details className="github-help">
            <summary>{t('How to create a token that can only read')}</summary>
            <ol>
              <li>
                <Trans
                  text={t('On GitHub open {link} (Settings, Developer settings, Personal access tokens, Fine-grained tokens).')}
                  values={{
                    link: (
                      <a href={NEW_TOKEN} target="_blank" rel="noreferrer">
                        {t('the form of a new fine-grained token')}<ArrowUpRight size={12} aria-hidden="true" />
                      </a>
                    ),
                  }}
                />
              </li>
              <li>{t('Under “Repository access” choose “Only select repositories” and pick the repositories of this project.')}</li>
              <li>{t('Under “Repository permissions” set these three to “Read-only”: Pull requests, Commit statuses and Actions. Leave the rest at “No access”.')}</li>
              <li>{t('Generate the token and paste it above.')}</li>
            </ol>
            <p>{t('The token stays in the database of Tenetmap on this computer. The app never shows it again and sends it only to api.github.com.')}</p>
          </details>
          <details className="github-help">
            <summary>{t('How a pull request finds its task')}</summary>
            <ul>
              <li>{t('Its title or the name of its branch holds the task ID, for example “ORD-12: retry the payment” or the branch ord-12-retry.')}</li>
              <li>{t('Its description has a line that names the task: “Task: ORD-12”.')}</li>
              <li>{t('Someone pins it in the task, or the assignee gives its address with the result.')}</li>
            </ul>
            <p>{t('In a public repository the first two count only for pull requests of people who may push to it, because anyone can open a pull request there. A merged pull request closes no task: you still accept the result.')}</p>
          </details>
        </>
      )}
      {confirmDialog}
    </section>
  );
}
