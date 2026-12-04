import React, { useEffect, useState } from 'react';
import { ArrowUpRight, Check, LoaderCircle, OctagonAlert, Power, RefreshCw } from 'lucide-react';
import { language, t, tn } from './i18n.mjs';
import './githubSync.css';

const TOKEN_PAGE = 'https://github.com/settings/personal-access-tokens/new';
const clock = (time) => (time ? new Date(time).toLocaleTimeString(language, { hour: '2-digit', minute: '2-digit' }) : '');
// An address from server data becomes an href only when it is a plain http(s) address.
export const safeUrl = (url) => (/^https?:\/\//.test(String(url || '')) ? url : undefined);

// The state of the project's mirror on GitHub in one sentence, for the settings window and the badge on the task board.
export function syncStatus(summary, taskCount, linked = Object.keys(summary?.issues || {}).length) {
  if (!summary) return { phase: 'none', text: t('Not connected') };
  const progress = taskCount
    ? tn('{linked} of {count} task has an issue', '{linked} of {count} tasks have an issue', taskCount, {
        linked: Math.min(linked, taskCount),
      })
    : '';
  if (summary.phase === 'off') return { phase: 'off', text: t('Sync is off') };
  if (summary.phase === 'syncing')
    return { phase: 'syncing', text: t('The first sync is running') + (progress ? ' · ' + progress : '') };
  if (summary.phase === 'paused') return { phase: 'paused', text: t('Sync paused'), detail: summary.message };
  if (summary.phase === 'error') return { phase: 'error', text: t('Sync stopped'), detail: summary.message };
  const at = clock(summary.synced_at);
  return {
    phase: summary.warnings?.length ? 'warning' : 'ok',
    text: (at ? t('Synced at {time}', { time: at }) : t('Synced')) + (progress ? ' · ' + progress : ''),
  };
}

function StatusIcon({ phase }) {
  if (phase === 'syncing') return <LoaderCircle size={15} className="spin" aria-hidden="true" />;
  if (phase === 'ok') return <Check size={15} aria-hidden="true" />;
  if (phase === 'error' || phase === 'paused' || phase === 'warning') return <OctagonAlert size={15} aria-hidden="true" />;
  return <Power size={15} aria-hidden="true" />;
}

// A small badge of that state on the task board. A click opens the settings.
export function GitHubBadge({ summary, taskCount, onOpen }) {
  if (!summary) return null;
  const status = syncStatus(summary, taskCount);
  return (
    <button type="button" className={'github-badge ' + status.phase} onClick={onOpen}
      title={[status.text, status.detail, ...(summary.warnings || [])].filter(Boolean).join('\n')}>
      <StatusIcon phase={status.phase} />
      GitHub
    </button>
  );
}

// The connection of a project to a GitHub repository. Once it is saved the app keeps issues, labels, comments
// and the copy of the map there by itself; the owner only sets the connection up here and sees its state.
export default function GitHubSync({ project, summary, api }) {
  const [view, setView] = useState(null);
  const [form, setForm] = useState(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState('');
  const [saved, setSaved] = useState('');
  const [leaving, setLeaving] = useState(false);

  const fill = (data) => ({
    repo: data.repo || '',
    token: '',
    assignee: data.assignee || '',
    backup: data.backup,
    branch: data.branch,
    language: data.language,
    allow_public: data.allow_public,
    enabled: data.configured ? data.enabled : true,
  });
  useEffect(() => {
    let current = true;
    api('/api/github?project=' + encodeURIComponent(project.id)).then(
      (data) => {
        if (!current) return;
        setView(data);
        setForm((old) => old || fill(data));
      },
      (e) => current && setError(e.message),
    );
    return () => {
      current = false;
    };
    // The state of the mirror arrives with the project; when it changes, the details in the window are read again.
  }, [project.id, summary?.phase, summary?.message, summary?.synced_at]);

  async function send(body, done) {
    setBusy(true);
    setError('');
    setSaved('');
    try {
      const data = await api('/api/github', { project_id: project.id, ...body });
      setView(data);
      setForm(fill(data));
      setLeaving(false);
      setSaved(done);
    } catch (e) {
      setError(e.message);
    } finally {
      setBusy(false);
    }
  }
  if (!form) return error ? <p className="alert">{error}</p> : <p className="muted">{t('Loading the settings…')}</p>;

  const set = (key) => (e) =>
    setForm({ ...form, [key]: e.target.type === 'checkbox' ? e.target.checked : e.target.value });
  // The project brings the live state. Right after connecting it is not there yet, so the answer to the save stands in.
  const live = summary || view.status;
  const status = view.configured
    ? syncStatus(live, project.tasks.length, summary ? undefined : view.status.issues || 0)
    : null;
  const warnings = live.warnings || [];
  const waiting = status && (status.phase === 'paused' || status.phase === 'error');
  return (
    <div className="github-sync">
      {status && (
        <div className={'github-status ' + status.phase} role="status">
          <StatusIcon phase={status.phase} />
          <div>
            <strong>{status.text}</strong>
            {status.detail && <p>{status.detail}</p>}
            {warnings.map((text) => <p key={text} className="github-warning">{text}</p>)}
            <p className="github-links">
              {safeUrl(summary?.issues_url || view.repo_url) && (
                <a href={safeUrl(summary?.issues_url || view.repo_url)} target="_blank" rel="noreferrer">
                  {t('Issues of the project in {repo}', { repo: view.repo })}<ArrowUpRight size={12} aria-hidden="true" />
                </a>
              )}
              {view.backup && view.status.files_commit && safeUrl(view.repo_url) && (
                <a href={safeUrl(view.repo_url) + '/tree/' + encodeURIComponent(view.branch) + '/' + encodeURIComponent(project.id)}
                  target="_blank" rel="noreferrer">
                  {t('Copy of the map in the branch {branch}', { branch: view.branch })}<ArrowUpRight size={12} aria-hidden="true" />
                </a>
              )}
            </p>
          </div>
          {waiting && (
            <button type="button" className="btn small" disabled={busy}
              onClick={() => send({ action: 'retry' }, t('Retrying the sync.'))}>
              <RefreshCw size={14} aria-hidden="true" /> {t('Retry now')}
            </button>
          )}
        </div>
      )}
      {!view.configured && (
        <p className="github-intro">
          {t(
            'After you connect, the app moves the project to GitHub by itself and keeps it up to date. Each task becomes an issue: its state, assignee and place on the map are labels, the work log is comments, and required tasks are “blocked by” links. Accepting a result closes the issue. Comments added on GitHub come back to the history of the task. The map, the assumptions and a full copy of the project go to a separate branch.',
          )}
        </p>
      )}
      <form
        className="github-form"
        onSubmit={(e) => {
          e.preventDefault();
          send({ action: 'save', ...form }, form.enabled ? t('Saved. The sync has started.') : t('Saved.'));
        }}
      >
        <label className="field">
          <span>{t('Repository')}</span>
          <input value={form.repo} onChange={set('repo')} disabled={busy} placeholder={t('owner/name')} required
            autoComplete="off" spellCheck={false} />
          <small>
            {t('A name or the address from the browser. Preferably a private repository; it can be the one with the code.')}
          </small>
        </label>
        <label className="field">
          <span>{t('Access token')}</span>
          <input type="password" value={form.token} onChange={set('token')} disabled={busy} autoComplete="off"
            required={!view.token_set} spellCheck={false}
            placeholder={view.token_set ? t('Saved. Paste a new one to replace it.') : 'github_pat_…'} />
          <small>
            {t('Create a fine-grained token for this repository only, with these permissions:')}{' '}
            <b>Issues: Read and write</b>, <b>Contents: Read and write</b>.{' '}
            <a href={TOKEN_PAGE} target="_blank" rel="noreferrer">
              {t('Create the token on GitHub')}<ArrowUpRight size={11} aria-hidden="true" />
            </a>
            <br />
            {t("The token stays in the app's database on this computer. The app never shows it or passes it to agents.")}
          </small>
        </label>
        <label className="field">
          <span>{t('Your GitHub login')} <em>{t('(optional)')}</em></span>
          <input value={form.assignee} onChange={set('assignee')} disabled={busy} placeholder={t('e.g. anna')}
            autoComplete="off" spellCheck={false} />
          <small>{t('Issues that wait for your decision are assigned to you, so you find them under “Assigned to me”.')}</small>
        </label>
        <label className="github-check">
          <input type="checkbox" checked={form.backup} onChange={set('backup')} disabled={busy} />
          <span>
            {t('Save the map, the assumptions and a full copy of the project in the branch')}
            <input className="github-branch" value={form.branch} onChange={set('branch')} disabled={busy || !form.backup}
              aria-label={t('Branch of the copy')} spellCheck={false} />
          </span>
        </label>
        <label className="field github-language">
          <span>{t('Language of the labels and comments on GitHub')}</span>
          <select value={form.language} onChange={set('language')} disabled={busy}>
            <option value="pl">Polski</option>
            <option value="en">English</option>
          </select>
        </label>
        <label className="github-check">
          <input type="checkbox" checked={form.allow_public} onChange={set('allow_public')} disabled={busy} />
          <span>
            {t('The repository is public, and I agree that the tasks, comments and the map will be visible to everyone')}
          </span>
        </label>
        <label className="github-check">
          <input type="checkbox" checked={form.enabled} onChange={set('enabled')} disabled={busy} />
          <span>{t('Sync on')}</span>
        </label>
        {error && <p className="alert" role="alert">{error}</p>}
        {saved && !error && <p className="github-saved" role="status">{saved}</p>}
        <div className="github-actions">
          {view.configured &&
            (leaving ? (
              <span className="github-leave">
                {t('The token disappears from the app, and the issues stay on GitHub.')}
                <button type="button" className="btn small danger" disabled={busy}
                  onClick={() => send({ action: 'disconnect' }, t('Disconnected. Nothing was deleted on GitHub.'))}>
                  {t('Disconnect')}
                </button>
                <button type="button" className="btn small" disabled={busy} onClick={() => setLeaving(false)}>
                  {t('Cancel')}
                </button>
              </span>
            ) : (
              <button type="button" className="btn small" disabled={busy} onClick={() => setLeaving(true)}>
                <Power size={14} aria-hidden="true" /> {t('Disconnect…')}
              </button>
            ))}
          <button type="submit" className="btn primary" disabled={busy}>
            {busy ? t('Checking the connection…') : view.configured ? t('Save') : t('Connect and sync')}
          </button>
        </div>
      </form>
    </div>
  );
}
