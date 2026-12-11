import React from 'react';
import { TriangleAlert, Workflow } from 'lucide-react';
import { t } from './i18n.mjs';
import { logicHref } from './logicDiff.mjs';
import { conflictSteps, useLogicChanges } from './logicSignals.mjs';

const taskHref = (pid, id) => '/?' + new URLSearchParams({ project: pid, page: 'board', task: String(id) });

/**
 * What a task changes in the logic and where it meets other work, in its window (TEN-103): every scenario its plan
 * or the code of its branch changes, each opening the view Code with the task, and each conflict: another open task
 * that changes the same step (a link to it), or main whose code changed a step of the plan since it was made, which
 * holds the task's drafts until the plan is built again. Nothing when the task changes no logic.
 */
export default function TaskWork({ task, projectId }) {
  const work = useLogicChanges(projectId).work.get(String(task.id));
  if (!work || (!work.scenarios.length && !work.conflicts.length)) return null;
  const src = { kind: 'tasks', tasks: [String(task.id)] };
  return (
    <div className="cu-prop cu-prop-wide taskwork-row">
      <span className="cu-prop-label"><Workflow size={13} aria-hidden="true" /> {t('Scenarios')}</span>
      <div className="cu-prop-val taskwork">
        {work.scenarios.length > 0 && (
          <div className="taskwork-scenarios">
            <span className="muted">{t('Changes the logic of:')}</span>
            {work.scenarios.map((s) => (
              <a key={s.id} className="taskwork-sc" href={logicHref(projectId, s.id, src)}
                title={s.plan && s.code ? t('By its plan and the code of its branch') : s.plan ? t('By its plan') : t('By the code of its branch')}>
                {s.label}
                <small>{[s.plan && t('plan'), s.code && t('code')].filter(Boolean).join(' + ')}</small>
              </a>
            ))}
          </div>
        )}
        {work.conflicts.map((c, i) => (
          <p key={i} className={'taskwork-conflict' + (c.main ? ' main' : '')} role="status">
            <TriangleAlert size={13} aria-hidden="true" />{' '}
            {c.main ? (
              <span>
                {t('Conflict with main in {scenario}: {steps}.', { scenario: c.scenario_label, steps: conflictSteps(c) })}{' '}
                {t('Main changed the same steps since the plan was made. The drafts of this task wait until the plan is built again on main.')}
              </span>
            ) : (
              <span>
                {t('Conflict with')}{' '}
                <a href={taskHref(projectId, c.other)}>{c.other}{c.other_label ? ' ' + c.other_label : ''}</a>
                {' '}{t('in {scenario}: {steps}.', { scenario: c.scenario_label, steps: conflictSteps(c) })}{' '}
                {t('Both change the same step: whichever is merged second is built again on main.')}
              </span>
            )}
          </p>
        ))}
      </div>
    </div>
  );
}
