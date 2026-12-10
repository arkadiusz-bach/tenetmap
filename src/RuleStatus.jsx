import React from 'react';
import { language, t, tn } from './i18n.mjs';
import './ruleStatus.css';

// An assumption binds agents while accepted. Proposed and superseded ones stay on the map, but agents get
// them only with that label (see docs/agents.md).
export const RULE_STATUS_LABELS = { accepted: t('Binding'), proposed: t('Proposal'), superseded: t('Superseded') };

export function ruleStatus(node) {
  return node?.status || 'accepted';
}

export function isBindingRule(node) {
  return ruleStatus(node) === 'accepted';
}

export function WarnIcon({ size = 14 }) {
  return (
    <svg
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
    >
      <path d="M10.3 3.9 1.8 18.4A2 2 0 0 0 3.5 21.4h17a2 2 0 0 0 1.7-3L13.7 3.9a2 2 0 0 0-3.4 0Z" />
      <path d="M12 9v4" />
      <path d="M12 17h.01" />
    </svg>
  );
}

export function projectRulesPhrase(n) {
  return tn('{count} project assumption is binding too.', '{count} project assumptions are binding too.', n);
}

// A day of a decision (YYYY-MM-DD) in the reader's language: 4.12.2026 in Polish, Dec 4, 2026 in English.
export function formatDecisionDate(value) {
  const [year, month, day] = (value || '').split('-').map(Number);
  if (!year || !month || !day) return value || '';
  const style = language === 'pl' ? {} : { dateStyle: 'medium' };
  return new Intl.DateTimeFormat(language, style).format(new Date(year, month - 1, day));
}

export function RuleBadge({ node }) {
  const status = ruleStatus(node);
  if (node?.type !== 'assumption' || status === 'accepted') return null;
  return <span className={'rule-status-badge ' + status}>{RULE_STATUS_LABELS[status]}</span>;
}

const NOTES = {
  accepted: t(
    'A binding assumption of the project. Agents get it at the start of a session, and changing it needs a confirmation when you approve the draft.',
  ),
  proposed: t(
    'A proposed assumption of the project. Agents see it with this label, but it is not binding until you change its status to “Binding”.',
  ),
  superseded: t(
    'A superseded assumption of the project. It stays in the project as the history of the decision, and agents do not get it in the list of binding assumptions.',
  ),
};

export default function RuleStatus({ item, nodes, projectRule, bindingCount, onFocus, onShowRules }) {
  const isRule = item?.type === 'assumption';
  const status = ruleStatus(item);
  const successor = isRule && item.superseded_by ? nodes.find((node) => node.id === item.superseded_by) : null;
  const predecessors = isRule ? nodes.filter((node) => node.superseded_by === item.id) : [];
  const decision = isRule && (status !== 'accepted' || item.decided || item.rationale || predecessors.length > 0);
  return (
    <>
      {decision && (
        <div className="rule-status">
          <h4>{t('Decision')}</h4>
          <p className="rule-status-line">
            <span className={'rule-status-badge ' + status}>{RULE_STATUS_LABELS[status]}</span>
            {item.decided && <span>{t('since {date}', { date: formatDecisionDate(item.decided) })}</span>}
          </p>
          {successor && (
            <p className="rule-status-line">
              {t('Superseded by')}
              <button className="textbtn" onClick={() => onFocus(successor.id)}>
                {successor.label}
              </button>
            </p>
          )}
          {predecessors.map((node) => (
            <p className="rule-status-line" key={node.id}>
              {t('Supersedes')}
              <button className="textbtn" onClick={() => onFocus(node.id)}>
                {node.label}
              </button>
            </p>
          ))}
          {item.rationale && (
            <>
              <h4>{t('Rationale')}</h4>
              <p className="element-description">{item.rationale}</p>
            </>
          )}
        </div>
      )}
      {projectRule ? (
        <p className={'project-rules-note rule-note-' + status}>
          {status === 'accepted' && <WarnIcon size={13} />} {NOTES[status]}
        </p>
      ) : (
        bindingCount > 0 && (
          <p className="project-rules-note">
            {projectRulesPhrase(bindingCount)}{' '}
            <button className="textbtn" onClick={onShowRules}>
              {t('Show the project assumptions')}
            </button>
          </p>
        )
      )}
    </>
  );
}
