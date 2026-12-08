import React from 'react';
import { t } from './i18n.mjs';
import './scenarioOutcomePicker.css';

// Outcome IDs belong to one message. Two messages may both have an outcome named "timeout".
export default function ScenarioOutcomePicker({ messages, activeMessage, outcome, onChange }) {
  const exchanges = new Map();
  for (const message of messages) {
    if (message.detail?.outcomes.length) exchanges.set(message.detail.id, message);
  }
  if (!exchanges.size) return null;
  const value = activeMessage && outcome ? JSON.stringify([activeMessage.detail.id, outcome]) : '';
  return (
    <select className="sys-outcome-picker" aria-label={t('Scenario outcome')} value={value}
      onChange={(event) => {
        const [messageId, outcomeId] = event.target.value ? JSON.parse(event.target.value) : [];
        onChange(messageId, outcomeId);
      }}>
      <option value="">{t('Full scenario')}</option>
      {Array.from(exchanges.values(), ({ detail, label }) => (
        <optgroup key={detail.id} label={label}>
          {detail.outcomes.map((item) => (
            <option key={item.id} value={JSON.stringify([detail.id, item.id])}>{item.label}</option>
          ))}
        </optgroup>
      ))}
    </select>
  );
}
