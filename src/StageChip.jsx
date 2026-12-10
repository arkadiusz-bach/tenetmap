import React from 'react';
import { taskStage } from './logicDiff.mjs';
import { t } from './i18n.mjs';

// Where a task's change of the scenario is (TEN-72): only planned in its task, or in the code of its branch.
export function StageChip({ task = null, stage = null }) {
  const st = stage || taskStage(task);
  if (!st) return null;
  if (st.kind === 'plan') {
    return st.approved === false
      ? <span className="stage-chip stage-plan" title={t('A plan of the task that waits for a decision')}>{t('Planned · to decide')}</span>
      : <span className="stage-chip stage-plan" title={t('Approved in the task, no code on its branch yet')}>{t('Planned')}</span>;
  }
  return (
    <span className="stage-chip stage-code" title={st.both ? t('In the code of its branch; the task has a plan too') : t('In the code of its branch')}>
      {st.branch ? t('In the code · {branch}', { branch: st.branch }) : t('In the code')}
    </span>
  );
}
