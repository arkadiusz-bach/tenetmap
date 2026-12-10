import React from 'react';
import { t } from './i18n.mjs';
import './assumptionFrom.css';

/** An assumption from the answer to a question, said in words (TEN-72): the assumption, its group, the question and answer. */
export default function AssumptionFromAnswer({ from }) {
  if (!from?.text && !from?.assumption) return null;
  return (
    <dl className="assumption-from">
      <dt>{t('Assumption')}</dt><dd className="assumption-text">{from.text || from.assumption}</dd>
      {from.group && <><dt>{t('Group')}</dt><dd>{from.group}</dd></>}
      {from.question && <><dt>{t('From the question')}</dt><dd>{from.question}</dd></>}
      {from.answer && <><dt>{t('The answer')}</dt><dd>{from.answer}</dd></>}
    </dl>
  );
}
