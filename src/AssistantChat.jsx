import React, { useEffect, useRef } from 'react';
import { ArrowUpRight, Check, GitPullRequest, ListTodo, LoaderCircle, Minus, X } from 'lucide-react';
import { summarizeRun } from './assistantEvents.mjs';
import { t } from './i18n.mjs';

// **bold** and `code` are the only formatting the agents use in short answers.
function Inline({ text }) {
  const parts = text.split(/(\*\*[^*]+\*\*|`[^`]+`)/g);
  return parts.map((part, i) => {
    if (part.startsWith('**') && part.endsWith('**')) return <strong key={i}>{part.slice(2, -2)}</strong>;
    if (part.startsWith('`') && part.endsWith('`')) return <code key={i}>{part.slice(1, -1)}</code>;
    return <React.Fragment key={i}>{part}</React.Fragment>;
  });
}

const STEP_ICON = {
  running: <LoaderCircle size={13} className="agentrail-spin" aria-label={t('in progress')} />,
  ok: <Check size={13} aria-label={t('done')} />,
  error: <X size={13} aria-label={t('error')} />,
  stopped: <Minus size={13} aria-label={t('stopped')} />,
};

function AssistantTurn({ turn, onOpenDraft, onOpenTask }) {
  const run = summarizeRun(turn.events, turn.state);
  return (
    <li className="chat-turn assistant">
      <span className="chat-who">{turn.provider}</span>
      {run.steps.length > 0 && (
        <ol className="chat-steps" aria-label={t('Steps of the agent')}>
          {run.steps.map((step, i) => (
            <li key={i} className={step.state} title={step.error || ''}>
              {STEP_ICON[step.state]} {step.label}
            </li>
          ))}
        </ol>
      )}
      {run.answer && (
        <p className="chat-text">
          <Inline text={run.answer} />
        </p>
      )}
      {run.running && !run.answer && (
        <p className="chat-working">
          <LoaderCircle size={14} className="agentrail-spin" aria-hidden="true" /> {t('Working…')}
        </p>
      )}
      {(run.drafts.length > 0 || run.tasks.length > 0) && (
        <div className="chat-results">
          {run.drafts.map((draft) => (
            <button key={draft.id} type="button" onClick={() => onOpenDraft(draft.id)}>
              <GitPullRequest size={14} aria-hidden="true" />
              <span>{t('Draft v{version} waits for your decision', { version: draft.version })}</span>
              <ArrowUpRight size={14} aria-hidden="true" />
            </button>
          ))}
          {run.tasks.map((task) => (
            <button key={task.id} type="button" onClick={() => onOpenTask(task.id)}>
              <ListTodo size={14} aria-hidden="true" />
              <span>{task.title ? t('Task “{title}”', { title: task.title }) : t('Task {id}', { id: task.id })}</span>
              <ArrowUpRight size={14} aria-hidden="true" />
            </button>
          ))}
        </div>
      )}
      {(run.error || turn.lost) && <p className="chat-error">{turn.lost || run.error}</p>}
    </li>
  );
}

export default function AssistantChat({ turns, onOpenDraft, onOpenTask }) {
  const end = useRef(null);
  const last = turns.at(-1);
  useEffect(() => {
    end.current?.scrollIntoView?.({ block: 'end' });
  }, [turns.length, last?.events?.length]);

  if (!turns.length) return null;
  return (
    <ol className="chat" aria-label={t('Conversation with the assistant')} aria-live="polite">
      {turns.map((turn, i) =>
        turn.role === 'user' ? (
          <li key={i} className="chat-turn user">
            <p className="chat-text">{turn.text}</p>
          </li>
        ) : (
          <AssistantTurn key={turn.run || i} turn={turn} onOpenDraft={onOpenDraft} onOpenTask={onOpenTask} />
        ),
      )}
      <li ref={end} aria-hidden="true" className="chat-end" />
    </ol>
  );
}
