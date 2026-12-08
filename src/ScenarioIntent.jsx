import React from 'react';
import { Plus } from 'lucide-react';
import { t } from './i18n.mjs';
import { unitStates } from './system.mjs';
import { scenarioIntentFields } from './systemEdit.mjs';
import { ElementState, LifeBadge } from './SystemStates.jsx';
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
  return <ul>{scenarios.map((scenario) => {
    const state = unitStates('scenario', scenario);
    const hasIntent = scenarioIntentFields().some(({ key }) => typeof scenario[key] === 'string' && scenario[key].trim());
    return (
      <li key={scenario.id}>
        <a href={'#w-' + scenario.id}>{scenario.n}</a>{' '}
        {scenario.life === 'live' && <><LifeBadge life="live" />{' '}</>}
        <ElementState e={state} />
        {hasIntent ? <ScenarioIntent scenario={scenario} />
          : typeof scenario.d === 'string' && scenario.d.trim() && <p className="sys-scenario-summary">{scenario.d}</p>}
      </li>
    );
  })}</ul>;
}
