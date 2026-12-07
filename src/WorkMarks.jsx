import React from 'react';
import { Bot, ClipboardCheck, GitPullRequest, MessageCircleQuestion, OctagonAlert, UserRound } from 'lucide-react';
import { WORK_LENSES, workMarks, workText } from './workMarks.mjs';
import { t } from './i18n.mjs';
import './team.css';

const ICONS = {
  agent: Bot,
  human: UserRound,
  review: ClipboardCheck,
  blocked: OctagonAlert,
  question: MessageCircleQuestion,
  draft: GitPullRequest,
};

// Small badges on a card or an arrow. The element's accessible name carries the same text.
export function WorkMarks({ entry, className = '', style }) {
  const marks = workMarks(entry);
  if (!marks.length) return null;
  return (
    <span className={'sf-work ' + className} style={style} title={workText(entry)} aria-hidden="true">
      {marks.map(({ key, count }) => {
        const Icon = ICONS[key];
        return (
          <span key={key} className={'sf-workmark mark-' + key}>
            <Icon size={12} strokeWidth={2.3} />
            {count > 1 && count}
          </span>
        );
      })}
    </span>
  );
}

// Work filters on the map. They highlight elements with matching work and the groups around them.
export function WorkLens({ value, lenses, onChange }) {
  const current = value && lenses[value];
  return (
    <div className="worklens" role="group" aria-label={t('Highlight work on the map')}>
      {WORK_LENSES.map(([key, label]) => (
        <button
          type="button"
          key={key}
          className={'workchip' + (value === key ? ' sel' : '')}
          aria-pressed={value === key}
          title={value === key ? t('Show the whole map') : t('Highlight on the map: {label}', { label })}
          onClick={() => onChange(value === key ? '' : key)}
        >
          {label}
          {lenses[key].count > 0 && <b>{lenses[key].count}</b>}
        </button>
      ))}
      {current && !current.ids.size && <small role="status">{t('Nothing on this level of the map')}</small>}
    </div>
  );
}

// The same filters as one menu, for a narrow bar (task T-34): the stylesheet shows it instead of the chips there.
export function WorkLensMenu({ value, lenses, onChange }) {
  const total = WORK_LENSES.reduce((n, [key]) => n + (lenses[key].count || 0), 0);
  return (
    <label className={'worklens-menu' + (value ? ' sel' : '')} title={t('Highlight work on the map')}>
      <span className="worklens-menu-name">{value ? WORK_LENSES.find(([key]) => key === value)?.[1] : t('Work')}</span>
      {!value && total > 0 && <b>{total}</b>}
      <select value={value || ''} aria-label={t('Highlight work on the map')} onChange={(ev) => onChange(ev.target.value)}>
        <option value="">{t('Show the whole map')}</option>
        {WORK_LENSES.map(([key, label]) => (
          <option key={key} value={key}>{label}{lenses[key].count > 0 ? ' (' + lenses[key].count + ')' : ''}</option>
        ))}
      </select>
    </label>
  );
}
