import React, { useEffect, useState } from 'react';
import { ArrowDown, ArrowUp, ArrowUpRight, FolderGit2, Plus, RefreshCw, Trash2 } from 'lucide-react';
import { t, tn } from './i18n.mjs';
import GitHubSync from './GitHubSync.jsx';
import './projectSettings.css';

const blank = () => ({ repo: '', purpose: '', branch: '' });
// owner/name from a name or from the address in the browser; the server checks the same way.
export const repoName = (value) =>
  String(value || '').trim().replace(/^(https?:\/\/)?(www\.)?github\.com\//, '').replace(/(\.git)?\/*$/, '');
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

// The settings of one project: what it is, the GitHub repositories it works in, the connection that keeps
// its tasks and map on GitHub, and deleting it. More settings of a project come here as sections.
export default function ProjectSettings({ project, github, api, busy: appBusy, onDelete }) {
  const [saved, setSaved] = useState(null);
  const [repos, setRepos] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [note, setNote] = useState('');

  useEffect(() => {
    let current = true;
    setSaved(null);
    setRepos(null);
    setError('');
    setNote('');
    api('/api/project/settings?project=' + encodeURIComponent(project.id)).then(
      (data) => {
        if (!current) return;
        setSaved(data.repos);
        setRepos(data.repos);
      },
      (e) => current && setError(e.message),
    );
    return () => {
      current = false;
    };
  }, [project.id]);

  async function save(e) {
    e.preventDefault();
    setBusy(true);
    setError('');
    setNote('');
    try {
      const filled = repos.filter((r) => r.repo.trim() || r.purpose.trim() || r.branch.trim());
      const data = await api('/api/project/settings', { project_id: project.id, repos: filled });
      setSaved(data.repos);
      setRepos(data.repos);
      setNote(t('Saved.'));
    } catch (err) {
      setError(err.message);
    } finally {
      setBusy(false);
    }
  }
  const change = (i, key) => (e) => setRepos(repos.map((r, at) => (at === i ? { ...r, [key]: e.target.value } : r)));
  const move = (i, by) => {
    const next = [...repos];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    setRepos(next);
  };
  const dirty = repos && saved && !same(repos, saved);
  // The mirror keeps its one repository in its own connection; here it is only found on the list by name.
  const mirror = github?.repo ? github.repo.toLowerCase() : '';
  const mirrorMissing = repos && mirror && !repos.some((r) => repoName(r.repo).toLowerCase() === mirror);
  const disabled = busy || appBusy;

  return (
    <div className="project-settings">
      <section className="settings-section" aria-labelledby="settings-general">
        <h2 id="settings-general">{t('General')}</h2>
        <dl className="settings-facts">
          <div><dt>{t('Name')}</dt><dd>{project.name}</dd></div>
          <div><dt>{t('Identifier')}</dt><dd><code>{project.id}</code></dd></div>
          <div><dt>{t('Version of the map')}</dt><dd>{project.revision}</dd></div>
          <div>
            <dt>{t('Contents')}</dt>
            <dd>
              {tn('{count} element', '{count} elements', project.nodes.length)}
              {' · '}
              {tn('{count} task', '{count} tasks', project.tasks.length)}
            </dd>
          </div>
        </dl>
      </section>

      <section className="settings-section" aria-labelledby="settings-repos">
        <h2 id="settings-repos">{t('GitHub repositories')}</h2>
        <p className="settings-intro">
          {t('The repositories this project works in, for example the service, the web app and the infrastructure. The list shows where the code of the project lives.')}
        </p>
        {!repos ? (
          error ? <p className="alert" role="alert">{error}</p> : <p className="muted">{t('Loading the settings…')}</p>
        ) : (
          <form className="settings-repos" onSubmit={save}>
            {repos.length === 0 && <p className="settings-empty">{t('No repositories yet.')}</p>}
            {mirrorMissing && (
              <p className="settings-hint">
                {t('Tasks and the map are synced to {repo}, which is not on this list.', { repo: github.repo })}{' '}
                <button type="button" className="textbtn" disabled={disabled}
                  onClick={() => { setNote(''); setRepos([...repos, { ...blank(), repo: github.repo }]); }}>
                  {t('Add it to the list')}
                </button>
              </p>
            )}
            {repos.map((r, i) => {
              const name = repoName(r.repo);
              const url = /^[\w.-]+\/[\w.-]+$/.test(name) ? 'https://github.com/' + name : null;
              return (
                <fieldset className="settings-repo" key={i}>
                  <legend className="sr-only">{t('Repository {number}', { number: i + 1 })}</legend>
                  <FolderGit2 size={18} aria-hidden="true" className="settings-repo-icon" />
                  <div className="settings-repo-fields">
                    <label className="field">
                      <span>{t('Repository')}</span>
                      <input value={r.repo} onChange={change(i, 'repo')} disabled={disabled} placeholder={t('owner/name')}
                        autoComplete="off" spellCheck={false} required />
                    </label>
                    <label className="field">
                      <span>{t('What it holds')} <em>{t('(optional)')}</em></span>
                      <input value={r.purpose} onChange={change(i, 'purpose')} disabled={disabled} maxLength={200}
                        placeholder={t('e.g. the back end of the orders service')} />
                    </label>
                    <label className="field settings-branch">
                      <span>{t('Code branch')} <em>{t('(optional)')}</em></span>
                      <input value={r.branch} onChange={change(i, 'branch')} disabled={disabled} placeholder="main"
                        autoComplete="off" spellCheck={false} />
                    </label>
                    <p className="settings-repo-meta">
                      {mirror && name.toLowerCase() === mirror && (
                        <span className="settings-badge">{t('Tasks and the map are synced here')}</span>
                      )}
                      {url && (
                        <a href={url} target="_blank" rel="noreferrer">
                          {t('Open on GitHub')}<ArrowUpRight size={12} aria-hidden="true" />
                        </a>
                      )}
                    </p>
                  </div>
                  <div className="settings-repo-actions">
                    <button type="button" className="iconbtn" disabled={disabled || i === 0} onClick={() => move(i, -1)}
                      title={t('Move up')} aria-label={t('Move up')}><ArrowUp size={15} /></button>
                    <button type="button" className="iconbtn" disabled={disabled || i === repos.length - 1}
                      onClick={() => move(i, 1)} title={t('Move down')} aria-label={t('Move down')}><ArrowDown size={15} /></button>
                    <button type="button" className="iconbtn danger-icon" disabled={disabled}
                      onClick={() => setRepos(repos.filter((_, at) => at !== i))}
                      title={t('Remove from the list')} aria-label={t('Remove {repo} from the list', { repo: name || t('the repository') })}>
                      <Trash2 size={15} />
                    </button>
                  </div>
                </fieldset>
              );
            })}
            {error && <p className="alert" role="alert">{error}</p>}
            {note && !error && !dirty && <p className="settings-saved" role="status">{note}</p>}
            <div className="settings-actions">
              <button type="button" className="btn" disabled={disabled || repos.length >= 20}
                onClick={() => { setNote(''); setRepos([...repos, blank()]); }}>
                <Plus size={15} aria-hidden="true" /> {t('Add a repository')}
              </button>
              {dirty && (
                <button type="button" className="btn" disabled={disabled} onClick={() => { setRepos(saved); setError(''); }}>
                  <RefreshCw size={15} aria-hidden="true" /> {t('Undo the changes')}
                </button>
              )}
              <button type="submit" className="btn primary" disabled={disabled || !dirty}>
                {busy ? t('Saving…') : t('Save the repositories')}
              </button>
            </div>
          </form>
        )}
      </section>

      <section className="settings-section" aria-labelledby="settings-github">
        <h2 id="settings-github">{t('Connection to GitHub')}</h2>
        <p className="settings-intro">
          {t('One repository of the project can also hold its tasks as issues and a copy of the map. The connection and its access token belong to this project only.')}
        </p>
        <GitHubSync project={project} summary={github} api={api} />
      </section>

      {onDelete && (
        <section className="settings-section settings-danger" aria-labelledby="settings-delete">
          <h2 id="settings-delete">{t('Delete the project')}</h2>
          <p className="settings-intro">
            {t('This permanently deletes the map, tasks, drafts, history and the agent connections that belong only to this project. You cannot undo it.')}
          </p>
          <div className="settings-actions">
            <button type="button" className="btn danger" disabled={disabled} onClick={onDelete}>
              <Trash2 size={15} aria-hidden="true" /> {t('Delete the project…')}
            </button>
          </div>
        </section>
      )}
    </div>
  );
}
