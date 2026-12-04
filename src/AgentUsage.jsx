import React, { useCallback, useEffect, useState } from 'react';
import { Check, ChevronDown, ChevronRight, GitPullRequest, ListTodo, RefreshCw, X } from 'lucide-react';
import { toolLabel } from './assistantEvents.mjs';
import { formatCost, formatDuration, formatTokens, runState, whenText } from './agentUsage.mjs';
import { t, tn } from './i18n.mjs';

function Totals({ title, totals }) {
  return (
    <div className="usage-tile">
      <h3>{title}</h3>
      <strong>{totals.runs}</strong>
      <span>{tn('run', 'runs', totals.runs)}</span>
      <dl>
        <dt>{t('Tokens')}</dt>
        <dd>
          {t('{input} in · {output} out', {
            input: formatTokens(totals.input_tokens),
            output: formatTokens(totals.output_tokens),
          })}
        </dd>
        <dt>{t('From the cache')}</dt>
        <dd>{formatTokens(totals.cached_tokens)}</dd>
        <dt>{t('Working time')}</dt>
        <dd>{formatDuration(totals.duration_s)}</dd>
        <dt>{t('Drafts and tasks')}</dt>
        <dd>
          {totals.drafts} · {totals.tasks}
        </dd>
        {totals.failed > 0 && (
          <>
            <dt>{t('Failed')}</dt>
            <dd className="bad">{totals.failed}</dd>
          </>
        )}
        {totals.cost_usd !== null && (
          <>
            <dt title={t('Claude Code gives the cost by the API price list, also with a subscription.')}>{t('API equivalent')}</dt>
            <dd>{formatCost(totals.cost_usd)}</dd>
          </>
        )}
      </dl>
    </div>
  );
}

function RunRow({ run }) {
  const [open, setOpen] = useState(false);
  const state = runState(run.state);
  const tokens = run.input_tokens + run.output_tokens;
  return (
    <>
      <tr className={open ? 'open' : ''} onClick={() => setOpen((v) => !v)}>
        <td>
          <button type="button" className="usage-toggle" aria-expanded={open} aria-label={t('Details of the run')}>
            {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
          </button>
          <time dateTime={new Date(run.started_at * 1000).toISOString()}>{whenText(run.started_at)}</time>
        </td>
        <td>
          {run.provider}
          {run.model && <small> · {run.model}</small>}
        </td>
        <td className="usage-message" title={run.message}>
          {run.message}
        </td>
        <td>{formatDuration(run.duration_s)}</td>
        <td>{run.steps.length}</td>
        <td>
          {run.drafts.length > 0 && (
            <span className="usage-chip">
              <GitPullRequest size={12} /> {run.drafts.length}
            </span>
          )}
          {run.tasks.length > 0 && (
            <span className="usage-chip">
              <ListTodo size={12} /> {run.tasks.length}
            </span>
          )}
        </td>
        <td>{tokens ? formatTokens(tokens) : '–'}</td>
        <td>
          <span className={'access-pill ' + state.tone}>{state.label}</span>
        </td>
      </tr>
      {open && (
        <tr className="usage-detail">
          <td colSpan={8}>
            <p>
              <strong>{t('Project:')}</strong> {run.project_id} · <strong>{t('Command:')}</strong> {run.message}
            </p>
            {run.steps.length > 0 ? (
              <ol>
                {run.steps.map((step, i) => (
                  <li key={i} className={step.ok === false ? 'bad' : ''}>
                    {step.ok === false ? <X size={12} /> : <Check size={12} />} {toolLabel(step.tool)}
                  </li>
                ))}
              </ol>
            ) : (
              <p>{t('The agent did not use the tools of the app.')}</p>
            )}
            {run.tasks.map((task) => (
              <p key={task.id}>
                {t('Task: {title} ({id})', { title: task.title || task.id, id: task.id })}
              </p>
            ))}
            {run.drafts.map((draft) => (
              <p key={draft.id}>
                {t('Draft v{version}: {id}', { version: draft.version, id: draft.id })}
              </p>
            ))}
            <p>
              {t('Tokens: {input} in · {output} out · {cached} from the cache', {
                input: formatTokens(run.input_tokens),
                output: formatTokens(run.output_tokens),
                cached: formatTokens(run.cached_tokens),
              })}
              {run.cost_usd !== null && ' · ' + t('API equivalent {cost}', { cost: formatCost(run.cost_usd) })}
            </p>
            {run.error && <p className="bad">{run.error}</p>}
          </td>
        </tr>
      )}
    </>
  );
}

export default function AgentUsage() {
  const [data, setData] = useState(null);
  const [error, setError] = useState('');
  const load = useCallback(async () => {
    try {
      const res = await fetch('/api/assistant/history?limit=50');
      const body = await res.json();
      if (!res.ok) throw new Error(body.error || t('Could not load the history.'));
      setData(body);
      setError('');
    } catch (e) {
      setError(e.message);
    }
  }, []);
  useEffect(() => {
    load();
    const timer = setInterval(load, 30000);
    return () => clearInterval(timer);
  }, [load]);

  return (
    <section className="usage" aria-label={t('Assistant usage')}>
      <header>
        <h2>{t('Assistant usage')}</h2>
        <button type="button" className="btn small" onClick={load}>
          <RefreshCw size={14} /> {t('Refresh')}
        </button>
      </header>
      {error && <p className="access-error">{error}</p>}
      {data && (
        <>
          <div className="usage-tiles">
            <Totals title={t('Last 24 hours')} totals={data.day} />
            <Totals title={t('Last 7 days')} totals={data.week} />
            {Object.entries(data.by_provider).map(([name, totals]) => (
              <Totals key={name} title={t('{name} · 7 days', { name })} totals={totals} />
            ))}
          </div>
          {data.runs.length ? (
            <div className="usage-table">
              <table>
                <thead>
                  <tr>
                    <th>{t('When')}</th>
                    <th>{t('Agent')}</th>
                    <th>{t('Command')}</th>
                    <th>{t('Time')}</th>
                    <th>{t('Steps')}</th>
                    <th>{t('Result')}</th>
                    <th>{t('Tokens')}</th>
                    <th>{t('State')}</th>
                  </tr>
                </thead>
                <tbody>
                  {data.runs.map((run) => (
                    <RunRow key={run.id} run={run} />
                  ))}
                </tbody>
              </table>
            </div>
          ) : (
            <p className="usage-empty">
              {t('The assistant has not run yet. The history appears after the first conversation.')}
            </p>
          )}
        </>
      )}
    </section>
  );
}
