import React, { useState } from 'react';
import { Bot, Check, Copy, Diamond, Plus, SquareKanban } from 'lucide-react';
import { t, tn } from './i18n.mjs';
import { ScenarioCatalog } from './ScenarioIntent.jsx';

// The start of a project without a model of services yet (task T-23, decision of the owner on 2026-12-07): three cards
// instead of an empty System. The assumptions bind agents from the first one, the board holds the work, and an agent
// connected over MCP writes the model with put_units. Once the first service is there, the System is the start.

function Copyable({ value, label }) {
  const [copied, setCopied] = useState(false);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
      setTimeout(() => setCopied(false), 1600);
    } catch {
      setCopied(false);
    }
  };
  return (
    <div className="sys-start-cmd">
      <code>{value}</code>
      <button type="button" className="btn small" aria-label={label} title={label} onClick={copy}>
        {copied ? <Check size={14} /> : <Copy size={14} />} {copied ? t('Copied') : t('Copy')}
      </button>
    </div>
  );
}

export default function SystemStart({ pid, name, assumptions, tasks, scenarios, openDrafts, onAddScenario, onAddAssumption, onNavigate, draftBar }) {
  const open = tasks.filter((task) => task.status !== 'done');
  const shown = assumptions.slice(0, 4);
  const mcp = location.origin + '/mcp';
  return (
    <section className="sys-start">
      {draftBar}
      <header>
        <h2>{t('Start of {name}', { name: name || pid })}</h2>
        <p>{t('Describe the first scenario and the assumptions that should guide its implementation. Services and their steps can be added as the design takes shape.')}</p>
      </header>
      <ScenarioCatalog scenarios={scenarios} onAdd={onAddScenario} />
      <div className="sys-start-cards">
        <article className="sys-start-card">
          <h3><Diamond size={16} /> {t('Assumptions')}</h3>
          {assumptions.length ? (
            <>
              <p>{tn('{count} assumption of the project binds every agent and task.', '{count} assumptions of the project bind every agent and task.', assumptions.length)}</p>
              <ul>
                {shown.map((a, i) => <li key={a.id || i}>{a.t}</li>)}
                {assumptions.length > shown.length && <li><a href="#assumptions">{t('All assumptions')}</a></li>}
              </ul>
            </>
          ) : (
            <p>{t('What holds for the whole project: the goal, the limits, the decisions taken. Agents read them before every change.')}</p>
          )}
          <div className="sys-start-actions">
            {onAddAssumption && (
              <button type="button" className="btn small primary" onClick={onAddAssumption}>
                <Plus size={14} /> {assumptions.length ? t('Add an assumption') : t('Add the first assumption')}
              </button>
            )}
            {assumptions.length > 0 && <a className="btn small" href="#assumptions">{t('Open the list')}</a>}
          </div>
        </article>
        <article className="sys-start-card">
          <h3><SquareKanban size={16} /> {t('Tasks')}</h3>
          <p>
            {open.length
              ? tn('{count} open task on the board.', '{count} open tasks on the board.', open.length)
              : t('No task yet. A task has a goal, a scope and an acceptance criterion; agents claim it and report the result.')}
          </p>
          <div className="sys-start-actions">
            <button type="button" className="btn small primary" onClick={() => onNavigate('board')}>
              <SquareKanban size={14} /> {t('Open the board')}
            </button>
          </div>
        </article>
        <article className="sys-start-card">
          <h3><Bot size={16} /> {t('Connect an agent')}</h3>
          <p>{t('In the repository of the code, run:')}</p>
          <Copyable value={`tenetmap connect --project ${pid} --server ${location.origin}`} label={t('Copy the command')} />
          <p className="sys-start-note">{t('It shows the changes first, then adds the MCP server and the session hooks for Claude Code and Codex, each with its own connection. The agent then writes the model of services with put_units.')}</p>
          <p>{t('Another MCP client connects to:')}</p>
          <Copyable value={mcp} label={t('Copy the address')} />
          <div className="sys-start-actions">
            <button type="button" className="btn small" onClick={() => onNavigate('agents')}>{t('Connections of agents')}</button>
          </div>
        </article>
      </div>
      <p className="sys-start-more">
        <a href="#proposals">{t('Proposals')}{openDrafts.length ? ' (' + openDrafts.length + ')' : ''}</a>
        {' · '}
        <a href="#history">{t('History')}</a>
      </p>
    </section>
  );
}
