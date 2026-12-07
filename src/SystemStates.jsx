import React from 'react';
import { t } from './i18n.mjs';

// The two states of an element of the System as the views name them; src/system.mjs works them out (unitStates).
// The life state says whether the thing exists and is shown unless the thing simply works; the verification state
// says how far its description was checked against the code. An assumption has only its state v (StateBadge).

export const LIFE_LABELS = {
  idea: t('idea'),
  planned: t('planned'),
  building: t('being built'),
  live: t('live'),
  retired: t('retired'),
};
const LIFE_HINTS = {
  idea: t('An idea: nobody decided to build it.'),
  planned: t('Planned: decided, not in the code yet.'),
  building: t('Being built: partly in the code.'),
  live: t('Live: it works in the code.'),
  retired: t('Retired: it left the code or is leaving it.'),
};
export const CHECK_LABELS = {
  confirmed: t('confirmed'),
  anchored: t('to confirm'),
  unanchored: t('no reference'),
  not_in_code: t('not found in the code'),
};
const CHECK_HINTS = {
  confirmed: t('Confirmed in the code, with its own file and symbol.'),
  anchored: t('Names a place in the code that nobody confirmed yet.'),
  unanchored: t('Described without its own place in the code.'),
  not_in_code: t('Said to work, but looked for in the code and not found.'),
};

export function LifeBadge({ life }) {
  if (!LIFE_LABELS[life]) return null;
  return <span className={'sys-badge l-' + life} title={LIFE_HINTS[life]}>{LIFE_LABELS[life]}</span>;
}

export function CheckBadge({ state }) {
  if (!CHECK_LABELS[state]) return null;
  return <span className={'sys-badge c-' + state} title={CHECK_HINTS[state]}>{CHECK_LABELS[state]}</span>;
}

/** The states of an element as describe gives them: its life state unless it is live, then its verification state. */
export function ElementState({ e }) {
  if (!e?.life) return null;
  const quiet = e.life === 'live';
  return (
    <>
      {!quiet && <LifeBadge life={e.life} />}
      {!quiet && e.verification ? ' ' : null}
      <CheckBadge state={e.verification} />
    </>
  );
}

/** The same in words, for a line of small text; empty when there is nothing to say. */
export const stateText = (e) =>
  [e?.life && e.life !== 'live' ? LIFE_LABELS[e.life] : '', CHECK_LABELS[e?.verification] || ''].filter(Boolean).join(', ');

/** The look of a block of a diagram: not built yet (an idea, planned, retired), looked for and not found, assumed. */
export const boxClass = (e) =>
  !e ? '' : ['idea', 'planned', 'retired'].includes(e.life) ? ' unbuilt' : e.verification === 'not_in_code' ? ' brak' : e.v === 'zal' ? ' zal' : '';
