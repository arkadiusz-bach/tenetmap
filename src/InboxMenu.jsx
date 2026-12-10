import React, { useEffect, useRef, useState } from 'react';
import { Bell, CircleHelp, FilePen, GitPullRequest, ListChecks } from 'lucide-react';
import { t, tn } from './i18n.mjs';
import { draftKindText } from './inbox.mjs';
import './inboxMenu.css';

const KINDS = {
  draft: { icon: GitPullRequest, text: () => t('Draft to decide') },
  result: { icon: ListChecks, text: () => t('Result to accept') },
  task_change: { icon: FilePen, text: () => t('Proposed change of a task') },
  question: { icon: CircleHelp, text: () => t('Question from an agent') },
};

// A bell beside the assistant button in the top right corner: everything that waits for the owner's decision in every project,
// with its number, so nobody has to look through the proposals and the task board to find it.
// The list opens beside the menu; a click goes straight to the draft, the task or the question.
export default function InboxMenu({ inbox, current, onOpen }) {
  const [open, setOpen] = useState(false);
  const [place, setPlace] = useState(null);
  const root = useRef(null);
  const list = useRef(null);
  // The bell counts the current project; the list can widen to every project, and remembers the choice.
  const [everywhere, setEverywhereState] = useState(() => {
    try {
      return localStorage.getItem('inbox.scope') === 'all';
    } catch {
      return false;
    }
  });
  const setEverywhere = (value) => {
    setEverywhereState(value);
    try {
      localStorage.setItem('inbox.scope', value ? 'all' : 'project');
    } catch {
      // Without storage the choice lasts until the page reloads.
    }
  };
  const here = inbox?.counts?.[current] || 0;
  const all = inbox?.total || 0;
  const total = everywhere ? all : here;
  const elsewhere = all - here;
  useEffect(() => {
    if (!open) return undefined;
    const outside = (e) => { if (!root.current?.contains(e.target)) setOpen(false); };
    const escape = (e) => {
      if (e.key !== 'Escape') return;
      setOpen(false);
      root.current?.querySelector('.inbox-trigger')?.focus();
    };
    document.addEventListener('pointerdown', outside);
    document.addEventListener('keydown', escape);
    requestAnimationFrame(() => list.current?.querySelector('button')?.focus());
    return () => {
      document.removeEventListener('pointerdown', outside);
      document.removeEventListener('keydown', escape);
    };
  }, [open]);
  const items = (inbox?.items || []).filter((item) => everywhere || item.project_id === current);
  // The current project first, then the others in the order of their newest item.
  const projects = [...new Set([current, ...items.map((item) => item.project_id)])].filter((id) =>
    items.some((item) => item.project_id === id));
  const label = tn('{count} thing waits for you', '{count} things wait for you', total);
  const bellLabel = here ? tn('{count} thing waits for you in this project', '{count} things wait for you in this project', here)
    : t('Nothing waits for you in this project');
  return (
    <div className="inbox-menu" ref={root}>
      <button type="button" className={'inbox-trigger' + (total ? ' has-items' : '')} aria-haspopup="menu"
        aria-expanded={open} title={bellLabel} aria-label={bellLabel}
        onClick={(e) => {
          // Under the bell, aligned to its right edge, fixed to the window so no toolbar cuts it off.
          const box = e.currentTarget.getBoundingClientRect();
          setPlace({ right: Math.max(8, window.innerWidth - box.right), top: box.bottom + 6 });
          setOpen((v) => !v);
        }}>
        <Bell size={18} aria-hidden="true" />
        {here > 0 && <b className="inbox-count">{here > 99 ? '99+' : here}</b>}
      </button>
      {open && (
        <div className="inbox-list" role="menu" ref={list} aria-label={t('Waiting for you')} style={place || undefined}>
          <div className="inbox-head">
            <strong>{t('Waiting for you')}</strong>
            <small>{total ? label : t('Nothing waits for you')}</small>
            <div className="inbox-scope" role="group" aria-label={t('Which projects')}>
              <button type="button" aria-pressed={!everywhere} onClick={() => setEverywhere(false)}>
                {t('This project')} <b>{here}</b>
              </button>
              <button type="button" aria-pressed={everywhere} onClick={() => setEverywhere(true)}>
                {t('All projects')} <b>{all}</b>
              </button>
            </div>
          </div>
          {total === 0 && !everywhere && elsewhere > 0 && (
            <p className="inbox-empty">{tn('{count} thing waits in other projects.', '{count} things wait in other projects.', elsewhere)}</p>
          )}
          {total === 0 && (everywhere || !elsewhere) && <p className="inbox-empty">{t('Drafts, results, proposed changes of tasks, questions from agents and new tasks in Triage show up here.')}</p>}
          <div className="inbox-scroll">
            {projects.map((pid) => {
              const own = items.filter((item) => item.project_id === pid);
              return (
                <section key={pid}>
                  <h3>
                    {own[0].project_name}
                    {pid === current && everywhere && <em>{t('current')}</em>}
                    <b>{inbox.counts[pid]}</b>
                  </h3>
                  {own.map((item) => {
                    const kind = KINDS[item.kind] || KINDS.question;
                    const Icon = kind.icon;
                    return (
                      <button type="button" role="menuitem" key={item.kind + item.id} className={'inbox-item ' + item.kind}
                        onClick={() => { setOpen(false); onOpen(item); }}>
                        <Icon size={15} aria-hidden="true" />
                        <span>
                          <strong>{item.label}</strong>
                          <small>{item.kind === 'draft' ? draftKindText(item) : kind.text()}{item.actor ? ' · ' + item.actor : ''}</small>
                        </span>
                      </button>
                    );
                  })}
                </section>
              );
            })}
          </div>
        </div>
      )}
    </div>
  );
}
