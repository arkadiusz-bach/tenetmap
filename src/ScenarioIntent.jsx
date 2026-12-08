import React from 'react';
import { Plus } from 'lucide-react';
import { t } from './i18n.mjs';
import { unitStates } from './system.mjs';
import { scenarioIntentFields } from './systemEdit.mjs';
import { ElementState } from './SystemStates.jsx';
import './scenarioIntent.css';

export function ScenarioIntent({ scenario }) {
  const fields = scenarioIntentFields().filter(({ key }) => typeof scenario?.[key] === 'string' && scenario[key].trim());
  if (!fields.length) return null;
  return (
    <dl className="sys-scenario-intent">
      {fields.map(({ key, label }) => <div key={key}><dt>{label}</dt><dd>{scenario[key]}</dd></div>)}
    </dl>
  );
}

export function ScenarioCatalog({ scenarios, onAdd }) {
  if (!scenarios.length && !onAdd) return null;
  return (
    <section className="sys-scenario-catalog" aria-label={t('Scenarios')}>
      <header>
        <h3>{t('Scenarios')}</h3>
        {onAdd && <button type="button" className="btn small" onClick={onAdd}><Plus size={14} /> {t('New scenario')}</button>}
      </header>
      <ScenarioList scenarios={scenarios} />
    </section>
  );
}

export function ScenarioList({ scenarios }) {
  if (!scenarios.length) return null;
  return (
    <ul>{scenarios.map((scenario) => (
      <li key={scenario.id}>
        <a href={'#w-' + scenario.id}>{scenario.n}</a> <ElementState e={unitStates('scenario', scenario)} />
        {typeof scenario.goal === 'string' && scenario.goal && <span>{scenario.goal}</span>}
      </li>
    ))}</ul>
  );
}
