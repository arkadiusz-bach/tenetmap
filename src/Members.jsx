import React, { useState } from 'react';
import { Bot, Check, Copy, KeyRound, Plug, Plus, Power, UserCog, UserRound } from 'lucide-react';
import { LOCAL_REVIEWER, connectionSnippets, isLocalReviewer, sinceText } from './team.mjs';
import { statusName } from './tasks/status.mjs';
import Trans from './Trans.jsx';
import { language, t } from './i18n.mjs';
import './team.css';

export const MembersIcon = UserCog;
const ACTIVE_WORK = ['in_progress', 'review', 'blocked'];

function CopyField({ label, value, multiline }) {
  const [copied, setCopied] = useState(false);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      setCopied(false);
    }
  }
  return (
    <div className="copyfield">
      <span>{label}</span>
      <div>
        {multiline ? <pre>{value}</pre> : <input readOnly value={value} onFocus={(e) => e.target.select()} />}
        <button type="button" className="btn iconbtn" aria-label={t('Copy: {label}', { label })} onClick={copy}>
          {copied ? <Check size={15} /> : <Copy size={15} />}
        </button>
      </div>
    </div>
  );
}

function TokenReveal({ issued, origin, onDone }) {
  const { member, token } = issued;
  const snippets = connectionSnippets(origin, token);
  return (
    <section className="tokenbox" aria-live="polite">
      <h3>
        <KeyRound size={16} /> {t('Token for “{name}”', { name: member.name })}
      </h3>
      <p>{t('Copy it now. Tenetmap keeps only a hash of the token.')}</p>
      <CopyField label={t('Token')} value={token} />
      <h4>Claude Code</h4>
      <p>{t('Run it in the folder of the project where this agent works:')}</p>
      <CopyField label={t('Claude Code command')} value={snippets.claude} multiline />
      <h4>Codex</h4>
      <p>
        <Trans
          text={t('Add this to {file}, and set the token in an environment variable before you start Codex:')}
          values={{ file: <code>~/.codex/config.toml</code> }}
        />
      </p>
      <CopyField label={t('Codex configuration')} value={snippets.codex} multiline />
      <CopyField label={t('Environment variable')} value={snippets.env} multiline />
      {member.builtin && (
        <p>
          <Trans
            text={t('The server also saved this token in the file {file} in its data folder, which the script {script} reads.')}
            values={{ file: <code>{member.id}.token</code>, script: <code>mcp-headers</code> }}
          />
        </p>
      )}
      <div className="form-actions">
        <button type="button" className="btn primary" onClick={onDone}>
          {t('Done, the token is copied')}
        </button>
      </div>
    </section>
  );
}

function OwnerName({ me, busy, request }) {
  const named = me && !isLocalReviewer(me);
  const [name, setName] = useState(named ? me : '');
  return (
    <section className="membersection">
      <h2>{t('You')}</h2>
      <p>
        {t('Tenetmap signs the drafts you approve and the task results you accept with this name.')}
        {!named && ' ' + t('Until then the signature is “{name}”.', { name: me || LOCAL_REVIEWER })}
      </p>
      <form
        className="memberform"
        onSubmit={(e) => {
          e.preventDefault();
          request({ action: 'owner', name: name.trim() });
        }}
      >
        <label className="field">
          {t('Your name')}
          <input required maxLength={60} value={name} onChange={(e) => setName(e.target.value)} placeholder={t('e.g. Anna')} />
        </label>
        <button className="btn primary" disabled={busy || !name.trim() || name.trim() === me}>
          <Check size={16} /> {t('Save the name')}
        </button>
      </form>
    </section>
  );
}

function AddConnection({ projects, pid, me, busy, request, onIssued }) {
  const [open, setOpen] = useState(false);
  const [form, setForm] = useState({ name: '', environment: '', project_id: pid, guardian: '' });
  const set = (field) => (e) => setForm({ ...form, [field]: e.target.value });
  if (!open)
    return (
      <button type="button" className="btn small" onClick={() => setOpen(true)}>
        <Plus size={15} /> {t('Add an agent connection')}
      </button>
    );
  return (
    <form
      className="memberform connectionform"
      onSubmit={async (e) => {
        e.preventDefault();
        const res = await request({
          action: 'add',
          kind: 'agent',
          name: form.name.trim(),
          environment: form.environment.trim(),
          project_id: form.project_id || null,
          guardian: form.guardian.trim() || (!isLocalReviewer(me) ? me : null),
        });
        if (res) {
          setOpen(false);
          setForm({ name: '', environment: '', project_id: pid, guardian: '' });
          onIssued(res);
        }
      }}
    >
      <label className="field">
        {t('Name of the connection')}
        <input
          required
          autoFocus
          maxLength={60}
          value={form.name}
          onChange={set('name')}
          placeholder={t('e.g. Claude · Linux · Shop')}
        />
      </label>
      <label className="field">
        {t('Where the agent works')}
        <input
          maxLength={200}
          value={form.environment}
          onChange={set('environment')}
          placeholder={t('e.g. Claude Code in ~/shop on WSL')}
        />
      </label>
      <div className="form-row">
        <label className="field">
          {t('Project')}
          <select value={form.project_id || ''} onChange={set('project_id')}>
            {projects.map((p) => (
              <option key={p.id} value={p.id}>
                {p.name}
              </option>
            ))}
            <option value="">{t('All projects')}</option>
          </select>
        </label>
        <label className="field">
          {t('Guardian')}
          <input
            maxLength={200}
            value={form.guardian}
            onChange={set('guardian')}
            placeholder={!isLocalReviewer(me) ? me : t('Who answers for the agent')}
          />
        </label>
      </div>
      <div className="form-actions">
        <button type="button" className="btn" onClick={() => setOpen(false)}>
          {t('Cancel')}
        </button>
        <button className="btn primary" disabled={busy || !form.name.trim()}>
          <KeyRound size={15} /> {t('Create and show the token')}
        </button>
      </div>
    </form>
  );
}

function Connection({ m, projects, tasks, busy, request, onIssued }) {
  const [confirm, setConfirm] = useState('');
  const project = m.project_id ? projects.find((p) => p.id === m.project_id)?.name || m.project_id : t('all projects');
  const work = tasks.filter((task) => task.owner === m.name && ACTIVE_WORK.includes(task.status));
  async function act(action) {
    if (confirm !== action) return setConfirm(action);
    setConfirm('');
    const res = await request({ action, id: m.id });
    if (res?.token) onIssued(res);
  }
  return (
    <li className={'memberrow' + (m.revoked ? ' revoked' : '')}>
      <span className="membericon">
        <Bot size={17} />
      </span>
      <div className="stretch">
        <strong>
          {m.name}
          {m.builtin && <small className="membertag">{t('built-in')}</small>}
          {m.revoked && <small className="membertag off">{t('turned off')}</small>}
        </strong>
        <small>
          {[m.environment, t('project: {project}', { project }), m.guardian && t('guardian: {name}', { name: m.guardian })]
            .filter(Boolean)
            .join(' · ')}
        </small>
        <small>
          {m.revoked
            ? t('The token has not worked since {time}', { time: new Date(m.revoked).toLocaleString(language) })
            : t('Last seen: {when}', { when: sinceText(m.last_seen) })}
        </small>
        {work.length > 0 && (
          <small className="memberwork">
            {t('Now: {tasks}', {
              tasks: work.map((task) => task.label + ' (' + statusName(task.status).toLocaleLowerCase(language) + ')').join(', '),
            })}
          </small>
        )}
      </div>
      <div className="memberactions">
        <button type="button" className="btn small" disabled={busy} onClick={() => act('token')}>
          <KeyRound size={14} />
          {confirm === 'token' ? t('Confirm: the old token stops working') : m.revoked ? t('Turn on with a new token') : t('New token')}
        </button>
        {!m.revoked && (
          <button type="button" className="btn small danger" disabled={busy} onClick={() => act('revoke')}>
            <Power size={14} />
            {confirm === 'revoke' ? t('Confirm turning it off') : t('Turn off')}
          </button>
        )}
      </div>
    </li>
  );
}

function People({ people, busy, request }) {
  const [name, setName] = useState('');
  return (
    <section className="membersection">
      <h2>{t('People')}</h2>
      <p>
        <Trans
          text={t('People an agent can give a task or the acceptance of a result to, by their name in {tool}. In local mode, you make the decisions in the browser.')}
          values={{ tool: <code>create_task</code> }}
        />
      </p>
      {people.length > 0 && (
        <ul className="memberlist">
          {people.map((m) => (
            <li key={m.id} className={'memberrow' + (m.revoked ? ' revoked' : '')}>
              <span className="membericon">
                <UserRound size={17} />
              </span>
              <div className="stretch">
                <strong>
                  {m.name}
                  {m.revoked && <small className="membertag off">{t('inactive')}</small>}
                </strong>
              </div>
              <div className="memberactions">
                <button
                  type="button"
                  className="btn small"
                  disabled={busy}
                  onClick={() => request({ action: m.revoked ? 'restore' : 'revoke', id: m.id })}
                >
                  {m.revoked ? t('Restore') : t('Remove from the lists')}
                </button>
              </div>
            </li>
          ))}
        </ul>
      )}
      <form
        className="memberform inline"
        onSubmit={async (e) => {
          e.preventDefault();
          if (await request({ action: 'add', kind: 'human', name: name.trim() })) setName('');
        }}
      >
        <label className="field">
          {t('New person')}
          <input maxLength={60} value={name} onChange={(e) => setName(e.target.value)} placeholder={t('Name of a person or a team')} />
        </label>
        <button className="btn" disabled={busy || !name.trim()}>
          <Plus size={15} /> {t('Add a person')}
        </button>
      </form>
    </section>
  );
}

// People and agent connections. A connection is one agent setup with its own token, e.g. Claude Code in
// one repository on Linux; revoking it closes MCP for that token at once.
export default function MembersPage({ members, me, projects, pid, tasks, busy, request, origin, onConnect }) {
  const [issued, setIssued] = useState(null);
  const agents = members.filter((m) => m.kind === 'agent' && !m.internal);
  const people = members.filter((m) => m.kind === 'human' && m.id !== 'owner');
  return (
    <div className="memberspage">
      <OwnerName key={me} me={me} busy={busy} request={request} />
      <section className="membersection">
        <h2>{t('Agent connections')}</h2>
        <p>
          {t('Each connection has its own MCP token. The agent signs drafts, tasks and results with it. A connection limited to one project does not see other maps.')}
        </p>
        <button type="button" className="btn small" onClick={onConnect}>
          <Plug size={14} aria-hidden="true" /> {t('Connect an agent over MCP')}
        </button>
        {issued && <TokenReveal issued={issued} origin={origin} onDone={() => setIssued(null)} />}
        <ul className="memberlist">
          {agents.map((m) => (
            <Connection
              key={m.id}
              m={m}
              projects={projects}
              tasks={tasks}
              busy={busy}
              request={request}
              onIssued={setIssued}
            />
          ))}
        </ul>
        <AddConnection projects={projects} pid={pid} me={me} busy={busy} request={request} onIssued={setIssued} />
      </section>
      <People people={people} busy={busy} request={request} />
    </div>
  );
}
