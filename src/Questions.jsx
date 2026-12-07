import React, { useState } from 'react';
import { ArrowUpRight, Bot, Lightbulb, MessageCircleQuestion, Reply, UserRound } from 'lucide-react';
import { elementName, memberByName } from './team.mjs';
import { language, t } from './i18n.mjs';
import './team.css';

const when = (time) => (time ? new Date(time).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' }) : '');

function Asker({ name, members }) {
  const Icon = memberByName(members, name)?.kind === 'agent' ? Bot : UserRound;
  return (
    <span className="taskperson">
      <Icon size={13} aria-hidden="true" />
      {name}
    </span>
  );
}

// After an answer: the owner can turn it into an assumption of the element, or of the project when the question has
// no element (task T-22). It becomes an ordinary draft, so it binds agents only after the owner approves it in review.
function RuleFromAnswer({ q, element, busy, request, onProposal }) {
  const [text, setText] = useState(null);
  if (q.draft_id)
    return (
      <button type="button" className="btn small" onClick={() => onProposal(q.draft_id)}>
        <ArrowUpRight size={14} /> {t('See the draft of the assumption')}
      </button>
    );
  if (text === null)
    return (
      <button type="button" className="btn small" disabled={busy} onClick={() => setText(q.answer || '')}>
        <Lightbulb size={14} /> {t('Save as an assumption')}
      </button>
    );
  return (
    <form
      className="questionrule"
      onSubmit={async (e) => {
        e.preventDefault();
        const res = await request({ action: 'draft_rule', question_id: q.id, text: text.trim() });
        if (res?.id) onProposal(res.id);
      }}
    >
      <label className="field">
        {t('Text of the assumption')}
        <textarea rows="2" autoFocus maxLength={4000} value={text} onChange={(e) => setText(e.target.value)} />
      </label>
      <p className="muted">
        {element
          ? t('The assumption goes to the element the question is about. A draft is made, and the assumption binds once it is approved.')
          : t('The question has no element, so the assumption goes to the assumptions of the project. A draft is made, and the assumption binds once it is approved.')}
      </p>
      <div className="form-actions">
        <button type="button" className="btn" onClick={() => setText(null)}>
          {t('Cancel')}
        </button>
        <button className="btn primary" disabled={busy || !text.trim()}>
          {t('Prepare a draft')}
        </button>
      </div>
    </form>
  );
}

// showElement and showTask hide the link to the element or task the card is already shown in.
export function QuestionCard({
  q,
  project,
  members,
  busy,
  request,
  onFocusElement,
  onProposal,
  showElement = true,
  showTask = true,
}) {
  const [answer, setAnswer] = useState('');
  const element = q.element_id && [...project.nodes, ...project.edges].find((e) => e.id === q.element_id);
  const task = showTask && q.task_id && project.tasks.find((item) => item.id === q.task_id);
  const send = (action) => request({ action, question_id: q.id, text: answer.trim() });
  return (
    <article className={'question ' + q.status}>
      <header>
        <MessageCircleQuestion size={16} aria-hidden="true" />
        <Asker name={q.asked_by} members={members} />
        <small>{when(q.asked_at)}</small>
      </header>
      <p className="questiontext">{q.question}</p>
      {q.context && (
        <details className="questioncontext">
          <summary>{t('What the agent already knows')}</summary>
          <p>{q.context}</p>
        </details>
      )}
      {((showElement && element) || task) && (
        <div className="questiontarget">
          {showElement && element && (
            <button type="button" className="textbtn" onClick={() => onFocusElement(element.id)}>
              {elementName(element, (id) => project.nodes.find((n) => n.id === id)?.label || id)}{' '}
              <ArrowUpRight size={12} />
            </button>
          )}
          {task && <small>{t('Task:')} {task.label}</small>}
        </div>
      )}
      {q.status === 'open' ? (
        <div className="questionanswer">
          {q.options?.length > 0 && (
            <div className="questionoptions" role="group" aria-label={t('Answers the agent suggests')}>
              {q.options.map((option) => (
                <button
                  type="button"
                  key={option}
                  className={'workchip' + (answer === option ? ' sel' : '')}
                  aria-pressed={answer === option}
                  onClick={() => setAnswer(option)}
                >
                  {option}
                </button>
              ))}
            </div>
          )}
          <textarea
            aria-label={t('Answer for the agent')}
            rows="2"
            maxLength={4000}
            value={answer}
            onChange={(e) => setAnswer(e.target.value)}
            placeholder={t('Your answer. The agent reads it over MCP.')}
          />
          <div className="form-actions">
            <button type="button" className="btn" disabled={busy} onClick={() => send('dismiss')}>
              {t('Close without an answer')}
            </button>
            <button type="button" className="btn primary" disabled={busy || !answer.trim()} onClick={() => send('answer')}>
              <Reply size={16} /> {t('Answer')}
            </button>
          </div>
        </div>
      ) : (
        <div className="questionreply">
          <small>
            {q.status === 'answered' ? t('Answered') : t('Closed without an answer')} · {q.answered_by} ·{' '}
            {when(q.answered_at)}
          </small>
          {q.answer && <p>{q.answer}</p>}
          {q.status === 'answered' && (
            <RuleFromAnswer q={q} element={element} busy={busy} request={request} onProposal={onProposal} />
          )}
        </div>
      )}
    </article>
  );
}

export function QuestionList({ questions, ...props }) {
  if (!questions.length) return null;
  return (
    <div className="questionlist">
      {questions.map((q) => (
        <QuestionCard key={q.id} q={q} {...props} />
      ))}
    </div>
  );
}
