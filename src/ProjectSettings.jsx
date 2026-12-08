import React, { useEffect, useId, useMemo, useState } from 'react';
import { ArrowDown, ArrowUp, ArrowUpRight, FolderGit2, Plus, RefreshCw, Trash2 } from 'lucide-react';
import GitHubAccess from './GitHubAccess.jsx';
import { t, tn } from './i18n.mjs';
import { usePage } from './shell/PageContext.jsx';
import Switch from './tasks/Switch.jsx';
import { boardOptions, nextTaskId, optionValues, taskKey, validKey } from './tasks/projectOptions.mjs';
import './projectSettings.css';

const blank = () => ({ repo: '', purpose: '', branch: '' });
// owner/name from a name or from the address in the browser; the server checks the same way.
export const repoName = (value) =>
  String(value || '').trim().replace(/^(https?:\/\/)?(www\.)?github\.com\//, '').replace(/(\.git)?\/*$/, '');
const same = (a, b) => JSON.stringify(a) === JSON.stringify(b);

// The Tasks section: the key of the task IDs with the ID the next new task gets, whether a task needs a place on the
// map, whether new tasks from agents wait in Triage, and whether an ended iteration closes by itself (the option
// keep_iterations_open, shown the other way round). Saved together (POST /api/project/meta, action options)
// through the app's teamRequest, so the app reloads the project after it and shows a refusal of the server, while
// the form keeps what was typed. A form nobody is editing follows the project.
function TaskOptions({ project, disabled }) {
  const { teamRequest } = usePage();
  const fromProject = boardOptions(project);
  const known = JSON.stringify(fromProject);
  const [base, setBase] = useState(fromProject);
  const [form, setForm] = useState(fromProject);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [note, setNote] = useState('');
  const hintId = useId();
  useEffect(() => {
    setForm((typed) => (same(typed, base) ? fromProject : typed));
    setBase(fromProject);
  }, [known]);

  const key = form.key.trim();
  const keyOk = key === '' || validKey(key);
  const fallbackKey = useMemo(() => taskKey({ id: project.id }), [project.id]);
  const example = useMemo(
    () => (keyOk ? nextTaskId(project, key || fallbackKey) : ''),
    [project, key, keyOk, fallbackKey],
  );
  const dirty = !same(form, base);
  const set = (field, value) => {
    setNote('');
    setForm({ ...form, [field]: value });
  };

  async function save(event) {
    event.preventDefault();
    if (saving || disabled || !dirty) return;
    if (!keyOk) {
      setError(t('A project key has 1 to 7 capital letters or digits and starts with a letter.'));
      return;
    }
    setSaving(true);
    setError('');
    setNote('');
    const values = optionValues(form);
    const board = await teamRequest('/api/project/meta', { action: 'options', project_id: project.id, values });
    setSaving(false);
    if (!board) return;
    const saved = boardOptions({ board });
    setBase(saved);
    setForm(saved);
    setNote(t('Saved.'));
  }

  return (
    <section className="settings-section" aria-labelledby="settings-tasks">
      <h2 id="settings-tasks">{t('Tasks')}</h2>
      <form className="settings-tasks" onSubmit={save}>
        <label className="field settings-key">
          <span>{t('Key of the task IDs')}</span>
          <input value={form.key} onChange={(event) => set('key', event.target.value.toUpperCase())} maxLength={7}
            placeholder={fallbackKey} autoComplete="off" spellCheck={false} aria-invalid={!keyOk}
            aria-describedby={hintId} />
        </label>
        <p id={hintId} className={'settings-hint' + (keyOk ? '' : ' problem')}>
          {keyOk
            ? t('The next new task gets the ID {id}; the tasks the project has keep theirs.', { id: example })
            : t('A project key has 1 to 7 capital letters or digits and starts with a letter.')}
        </p>
        <Switch checked={!form.free_tasks} onChange={(on) => set('free_tasks', !on)}
          label={t('Tasks need a place on the map')}
          hint={t('When this is off, a task can be created without an element of the map.')} />
        <Switch checked={form.triage} onChange={(on) => set('triage', on)}
          label={t('New tasks from agents wait in Triage')}
          hint={t('You accept or decline each one before it joins the plan.')} />
        <Switch checked={!form.keep_iterations_open} onChange={(on) => set('keep_iterations_open', !on)}
          label={t('Close ended iterations automatically')}
          hint={t('An ended iteration is completed when the next one begins; its unfinished tasks move into it.')} />
        {error && <p className="alert" role="alert">{error}</p>}
        {note && !error && !dirty && <p className="settings-saved" role="status">{note}</p>}
        <div className="settings-actions">
          {dirty && (
            <button type="button" className="btn" onClick={() => { setForm(base); setError(''); }}>
              <RefreshCw size={15} aria-hidden="true" /> {t('Undo the changes')}
            </button>
          )}
          <button type="submit" className="btn primary" aria-disabled={saving || disabled || !dirty || undefined}>
            {saving ? t('Saving…') : t('Save the task options')}
          </button>
        </div>
      </form>
    </section>
  );
}

// The settings of one project: what it is, the GitHub repositories it works in, how their pull requests are
// read, and deleting it. More settings of a project come here as sections. stamp changes when the project does.
export default function ProjectSettings({ project, api, busy: appBusy, onDelete, stamp = null, localRepository }) {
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

      <TaskOptions project={project} disabled={appBusy} />
      <section className="settings-section" aria-labelledby="settings-local-repository">
        <h2 id="settings-local-repository">{t('Local repository')}</h2>
        {localRepository}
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

      {saved && <GitHubAccess projectId={project.id} api={api} disabled={disabled} repos={saved} stamp={stamp} />}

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
