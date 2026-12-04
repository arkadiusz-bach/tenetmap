import React from 'react';
import { UserRound } from 'lucide-react';
import { t } from './i18n.mjs';
import './nodeTags.css';

export default function NodeTags({ item, limit = Infinity }) {
  const chips = [];
  const seen = new Set();
  for (const [kind, labels] of [['actor', item.actors], ['topic', item.tags]]) {
    for (const label of labels || []) {
      const key = label.trim().toLocaleLowerCase('pl');
      if (!key || seen.has(key)) continue;
      seen.add(key);
      chips.push({ kind, label, name: kind === 'actor' ? t('Actor: {label}', { label }) : t('Tag: {label}', { label }) });
    }
  }
  if (!chips.length) return null;
  const hidden = chips.slice(limit);
  return (
    <span className="node-tags" role="list" aria-label={t('Actors and tags')} title={chips.map((chip) => chip.name).join(', ')}>
      {chips.slice(0, limit).map(({ kind, label, name }) => (
        <span className={'node-tag ' + kind} key={label} role="listitem" aria-label={name} title={name}>
          {kind === 'actor' && <UserRound size={12} aria-hidden="true" />}
          <span>{label}</span>
        </span>
      ))}
      {hidden.length > 0 && (
        <span className="node-tag-more" role="listitem" aria-label={hidden.map((chip) => chip.name).join(', ')}>
          +{hidden.length}
        </span>
      )}
    </span>
  );
}
