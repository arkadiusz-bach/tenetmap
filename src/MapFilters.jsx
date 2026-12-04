import React from 'react';
import { UserRound } from 'lucide-react';
import { language, t } from './i18n.mjs';

export default function MapFilters({ index, active, onChange, onClose }) {
  const entries = [...index.labels].sort((a, b) => a[1].localeCompare(b[1], language));
  return (
    <div className="filter-dialog">
      <p>{t('Show the parts of the map with any of the selected tags.')}</p>
      {[true, false].map((actor) => {
        const group = entries.filter(([key]) => index.actorKeys.has(key) === actor);
        if (!group.length) return null;
        return (
          <fieldset key={String(actor)}>
            <legend>{actor ? t('Actors of the process') : t('Topic tags')}</legend>
            {group.map(([key, label]) => (
              <label key={key}>
                <input
                  type="checkbox"
                  checked={active.includes(key)}
                  aria-label={actor ? t('Actor: {label}', { label }) : label}
                  onChange={(e) =>
                    onChange(e.target.checked ? [...active, key] : active.filter((other) => other !== key))
                  }
                />
                {actor && <UserRound size={14} aria-hidden="true" />} {label}
              </label>
            ))}
          </fieldset>
        );
      })}
      <div className="form-actions">
        <button type="button" className="btn" disabled={!active.length} onClick={() => onChange([])}>
          {t('Clear')}
        </button>
        <button type="button" className="btn primary" onClick={onClose}>
          {t('Show the map')}
        </button>
      </div>
    </div>
  );
}
