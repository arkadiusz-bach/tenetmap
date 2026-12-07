import React, { useEffect, useMemo, useState } from 'react';
import { ChevronDown, ChevronRight, TriangleAlert } from 'lucide-react';
import { t } from './i18n.mjs';
import { changeLines, describe } from './system.mjs';
import { filterHistory, historyPeople, isTaskEvent, readHistoryFilters, writeHistoryFilters } from './systemHistory.mjs';
import { TASK_EVENTS as TEAM_EVENTS } from './team.mjs';

// The history of the whole project in the System (task T-29): every approved draft from the newest, who proposed
// and approved it, why and what it changed; an open revision shows the differences of each element. Task events
// from the same history can be shown beside it. Filters: an element or a word, a person and a period. The filters
// and the open revisions stay in the address (#history?q=…), like the filters of the Assumptions, so a link opens them.

const CHANGE_NAMES = { added: t('Added'), changed: t('Changed'), removed: t('Removed') };
const TASK_EVENTS = {
  task_created: t('Task created'), task_claimed: t('Task claimed'), task_result: t('Result reported'),
  task_comment: t('Comment'), task_checked: t('Checklist item'), task_accepted: t('Task accepted'),
  task_updated: t('Task updated'), task_edited: t('Task edited'), task_changes_requested: t('Changes requested'),
  question_asked: t('Question asked'), question_answered: t('Question answered'),
};
const when = (iso) => (iso ? new Date(iso).toLocaleString() : '');
const short = (v) => {
  if (v === undefined || v === null || v === '') return '—';
  const text = typeof v === 'string' ? v : JSON.stringify(v);
  return text.length > 220 ? text.slice(0, 219) + '…' : text;
};

function Diff({ pid, revision, onPick, place }) {
  const [state, setState] = useState({ loading: true });
  useEffect(() => {
    let alive = true;
    fetch(`/api/projects/${encodeURIComponent(pid)}/history?revision=${revision}`)
      .then((res) => res.json().then((d) => (res.ok ? d : Promise.reject(Error(d.error)))))
      .then((d) => alive && setState({ changes: (d.revisions || []).find((r) => r.revision === revision)?.changes || [] }),
        (e) => alive && setState({ error: e.message }));
    return () => {
      alive = false;
    };
  }, [pid, revision]);
  if (state.loading) return <div className="sys-place">{t('Loading…')}</div>;
  if (state.error) return <div className="sys-err">{state.error}</div>;
  return (
    <ol className="sys-history">
      {state.changes.map((c, i) => {
        const lines = c.change === 'changed' ? changeLines(c) : [];
        const to = place(c);
        return (
          <li key={i} className={'sys-hist d-' + c.change}>
            <div className="sys-hist-head">
              <span className={'sys-chg d-' + c.change}>{CHANGE_NAMES[c.change]}</span>
              {to ? (
                <a href={'#' + to.page} onClick={(ev) => { ev.preventDefault(); onPick(to); }}>{c.label || c.address}</a>
              ) : (
                <span className="sys-hist-el">{c.label || c.address}</span>
              )}
              <span className="sys-draft-meta">{c.kind === 'edge' ? t('connection') : c.type}</span>
            </div>
            {lines.length > 0 && (
              <dl className="sys-diff">
                {lines.map((l) => (
                  <React.Fragment key={l.field}>
                    <dt>{l.field}</dt>
                    <dd><del>{short(l.before)}</del> <ins>{short(l.after)}</ins></dd>
                  </React.Fragment>
                ))}
              </dl>
            )}
            {c.change === 'changed' && !lines.length && (c.fields || []).length > 0 && (
              <div className="sys-draft-meta">{t('Changed fields: {fields}', { fields: c.fields.join(', ') })}</div>
            )}
          </li>
        );
      })}
    </ol>
  );
}

export default function SystemHistory({ pid, ix, revision, events, onPick, query, setQuery }) {
  const [state, setState] = useState({ loading: true });
  const f = useMemo(() => readHistoryFilters(query), [query]);
  const open = useMemo(() => new Set(f.open), [f]);
  const setF = (next) => setQuery(writeHistoryFilters(next));
  useEffect(() => {
    let alive = true;
    fetch(`/api/projects/${encodeURIComponent(pid)}/history`)
      .then((res) => res.json().then((d) => (res.ok ? d : Promise.reject(Error(d.error)))))
      .then((d) => alive && setState({ revisions: d.revisions || [] }), (e) => alive && setState({ error: e.message }));
    return () => {
      alive = false;
    };
  }, [pid, revision]);
  const taskEvents = useMemo(
    () => (events || []).filter(isTaskEvent).map((h) => ({ ...h, task: true })),
    [events],
  );
  const people = useMemo(() => historyPeople([...(state.revisions || []), ...taskEvents]), [state.revisions, taskEvents]);
  if (state.loading) return <div className="sys-place">{t('Loading…')}</div>;
  if (state.error) return <div className="sys-err">{state.error}</div>;
  const all = f.tasks
    ? [...state.revisions, ...taskEvents].sort((a, b) => String(b.time).localeCompare(String(a.time)))
    : state.revisions;
  const list = filterHistory(all, f);
  // Where a changed element is shown now: a System page, the assumptions or the product functions.
  const place = (c) => {
    const d = describe(ix, c.address);
    if (d) return { page: d.open || 'overview', address: c.address };
    if ((ix.project.assumptions || []).some((a) => a.id === c.address)) return { page: 'assumptions', address: 'as:' + c.address };
    if ((ix.units.features || []).some((x) => x.id === c.address)) return { page: 'features' };
    return null;
  };
  const toggle = (r) => {
    const next = new Set(open);
    if (next.has(r)) next.delete(r);
    else next.add(r);
    setF({ ...f, open: [...next] });
  };
  const set = (key) => (ev) => setF({ ...f, [key]: ev.target.type === 'checkbox' ? ev.target.checked : ev.target.value });
  return (
    <>
      <div className="sys-filters sys-histfilters">
        <input type="search" value={f.q} onChange={set('q')} placeholder={t('Element, address or word of the reason')} aria-label={t('Find in the history')} />
        <select value={f.who} onChange={set('who')} aria-label={t('Person')}>
          <option value="">{t('Everyone')}</option>
          {people.map((p) => <option key={p} value={p}>{p}</option>)}
        </select>
        <label>{t('From')} <input type="date" value={f.from} onChange={set('from')} /></label>
        <label>{t('To')} <input type="date" value={f.to} onChange={set('to')} /></label>
        <label className="sys-histtasks"><input type="checkbox" checked={f.tasks} onChange={set('tasks')} /> {t('Also task events')}</label>
        <span className="sys-draft-meta">{t('{shown} of {total}', { shown: list.length, total: all.length })}</span>
      </div>
      <ol className="sys-revs">
        {list.map((r) => {
          if (r.task) {
            return (
              <li key={'e' + r.time + r.event} className="sys-rev task">
                <div className="sys-rev-head static">
                  <span className="sys-rev-n">{TASK_EVENTS[r.event] || TEAM_EVENTS[r.event] || r.event}</span>
                  <span className="sys-rev-reason">{r.task_id ? r.task_id + ': ' : ''}{r.label || r.result || r.comment?.split('\n')[0] || r.note || ''}</span>
                  <span className="sys-draft-meta">{r.actor} · {when(r.time)}</span>
                </div>
              </li>
            );
          }
          const on = open.has(r.revision);
          return (
            <li key={'r' + r.revision} className={'sys-rev' + (on ? ' on' : '')}>
              <button type="button" className="sys-rev-head" aria-expanded={on} onClick={() => toggle(r.revision)}>
                {on ? <ChevronDown size={15} /> : <ChevronRight size={15} />}
                <span className="sys-rev-n">{t('revision {revision}', { revision: r.revision })}</span>
                <span className="sys-rev-reason">{r.reason}</span>
                {r.rule_changes > 0 && (
                  <span className="rule-badge"><TriangleAlert size={12} /> {t('Changed assumptions: {count}', { count: r.rule_changes })}</span>
                )}
                <span className="sys-draft-meta">
                  {r.reviewer && r.reviewer !== r.author
                    ? t('{author} proposed, {reviewer} approved', { author: r.author, reviewer: r.reviewer })
                    : r.author}
                  {' · '}{when(r.time)}{' · '}{t('{count} changes', { count: r.changes.length })}
                </span>
              </button>
              {on && <div className="sys-rev-body"><Diff pid={pid} revision={r.revision} onPick={onPick} place={place} /></div>}
            </li>
          );
        })}
        {!list.length && <li className="sys-none">{t('No entry of the history matches the filters.')}</li>}
      </ol>
    </>
  );
}
