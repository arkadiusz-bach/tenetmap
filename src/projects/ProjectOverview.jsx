import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowRight, IterationCcw, Plus } from 'lucide-react';
import { t, tn } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import { PageHeader, Section } from '../shell/Page.jsx';
import { pageTitle } from '../shell/pages.mjs';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { statusName } from '../tasks/status.mjs';
import { Description, LookForm, Properties, Summary } from './About.jsx';
import CycleForm from './CycleForm.jsx';
import Milestones, { MilestoneForm } from './Milestones.jsx';
import ProgressBar from './ProgressBar.jsx';
import Updates from './Updates.jsx';
import {
  CycleTitle, PageLoading, ProjectIcon, cycleWhen, focusKey, formatRange, useFocusLater, useWaiting,
} from './parts.jsx';
import {
  createQueue, currentCycle, cycleGroups, datesProblem, progressBy, progressOf, statusCounts, today,
} from './projects.mjs';
import { saveAbout, saveCycle, saveMilestone } from './projectsApi.mjs';
import './projects.css';

// The overview of a project (page key overview): what the project is (the about card, edited in place), how far its
// work is (progress by category, with links to the Tasks page), the current cycle in one line, the milestones and
// the status updates. A project with nothing planned yet shows the three steps that plan it instead of the empty
// parts. It receives the props of every page (pageProps in src/app.jsx); day fixes today for a test.
export default function ProjectOverview(props) {
  if (props.snapshot?.project?.id !== props.pid) return <PageLoading title={pageTitle('overview')} />;
  // Its own instance per project: forms, questions and the queue of saves never carry over to another project.
  return <Overview key={props.pid} {...props} />;
}

// The keys of the about card each part edited in a form saves: a part whose save is on its way opens again only
// once the page has the answer.
const PART_KEYS = { summary: ['summary'], description: ['description'], look: ['icon', 'color'] };

// The date field "Set dates" opens (the page parameter edit=dates, from the timeline of Projects): the start when
// the project has none, else the target when it has none; with both set, none.
const missingDate = (about) => (!about.start ? 'start' : !about.target ? 'target' : '');

function Overview({ project, members, me, pid, teamRequest, openPage, openSystem, params, day: fixedDay }) {
  const day = fixedDay || today();
  // Every save of the page waits for the one before it and for the reload after it (createQueue).
  const queue = useMemo(createQueue, []);
  // The keys of the about card whose save is on its way: their controls are busy until the reload brings the answer.
  const waiting = useWaiting();
  const about = project.about || {};
  const [editing, setEditing] = useState(''); // 'summary', 'description' or 'look'
  const [planning, setPlanning] = useState(''); // the form of a setup step or of the cycle line: 'milestone' or 'cycle'
  const [problem, setProblem] = useState(''); // what is wrong with the dates just chosen
  const root = useRef(null);
  const focusLater = useFocusLater();
  const tasks = project.tasks || [];
  const milestones = project.milestones || [];
  const cycles = project.cycles || [];
  const updates = project.updates || [];
  const planned = Boolean(about.summary || about.description) || milestones.length > 0 || cycles.length > 0;

  // When the last planned item disappears with focus in it, move focus to the planning section.
  const wasPlanned = useRef(planned);
  useEffect(() => {
    if (wasPlanned.current && !planned && document.activeElement === document.body) {
      focusKey(root.current, 'planning')?.focus();
    }
    wasPlanned.current = planned;
  }, [planned]);

  // Saves the keys of the about card that changed. The card shows what the server has: the new values come with the
  // reload after the save, and until then the controls of these keys are busy (a second edit of one is not sent).
  // When the server refuses, the app says why and the card keeps the old values.
  async function save(values) {
    const saved = await waiting.run(Object.keys(values), () => queue(() => saveAbout(teamRequest, pid, values)));
    if (saved) setProblem('');
    return Boolean(saved);
  }
  // A start after the target is refused before it is sent, in the server's words; the warning stays until a date
  // field opens again or a save goes through.
  function saveDates(values) {
    const start = 'start' in values ? values.start : about.start;
    const target = 'target' in values ? values.target : about.target;
    const found = datesProblem(start, target);
    setProblem(found);
    if (!found) save(values);
  }
  function edit(part, open) {
    if (open && PART_KEYS[part].some(waiting.has)) return;
    setEditing(open ? part : '');
    if (!open && part !== 'summary') focusLater(() => focusKey(root.current, part));
  }
  function closePlanning(key) {
    setPlanning('');
    if (key) focusLater(() => focusKey(root.current, key));
  }
  async function addMilestone(values) {
    const saved = await queue(() => saveMilestone(teamRequest, pid, values));
    if (saved) closePlanning('add');
    return Boolean(saved);
  }
  async function addCycle(values) {
    const saved = await queue(() => saveCycle(teamRequest, pid, values));
    if (saved) closePlanning('cycle');
    return Boolean(saved);
  }

  return (
    <div className="pj-page" ref={root}>
      <PageHeader title={(
        <span className="pj-title">
          <ProjectIcon about={about} name={project.name} />
          <span className="pj-title-text">{project.name}</span>
        </span>
      )} />
      <div className="pj-overview">
        <div className="pj-about">
          <Summary value={about.summary} editing={editing === 'summary'} busy={waiting.has('summary')}
            onEdit={(open) => edit('summary', open)} onSave={(summary) => save({ summary })} />
          <Properties about={about} latest={updates.at(-1)} members={members} me={me}
            openDate={params?.edit === 'dates' ? missingDate(about) : ''} busy={waiting.has} problem={problem}
            onDates={saveDates} onDateOpen={() => setProblem('')} onSave={save} lookOpen={editing === 'look'}
            onLook={() => edit('look', editing !== 'look')} />
          {editing === 'look' && (
            <LookForm about={about} name={project.name} onSave={save} onClose={() => edit('look', false)} />
          )}
          <Description value={about.description} editing={editing === 'description'}
            busy={waiting.has('description')} onEdit={(open) => edit('description', open)}
            onSave={(description) => save({ description: description || null })} />
          <div className="pj-scope-links">
            <button type="button" className="btn small" onClick={() => openSystem('overview')}>{t('Architecture')}</button>
            <button type="button" className="btn small" onClick={() => openSystem('scenarios')}>{t('Scenarios')}</button>
          </div>
        </div>
        {!planned && (
          <details className="pj-planning">
            <summary id="pj-setup-title" data-focus="planning">{t('Plan this project')}</summary>
            <Setup planning={planning} onStep={(step) => {
              if (step === 'describe') edit('summary', true);
              else setPlanning(step);
            }}>
              {planning === 'milestone' && (
                <MilestoneForm milestones={milestones} onSave={addMilestone}
                  onCancel={() => closePlanning('step:milestone')} />
              )}
              {planning === 'cycle' && (
                <CycleForm cycles={cycles} day={day} onSave={addCycle} onCancel={() => closePlanning('step:cycle')} />
              )}
            </Setup>
          </details>
        )}
        <Progress tasks={tasks} openPage={openPage} />
        {planned && (
          <CycleLine cycles={cycles} tasks={tasks} day={day} openPage={openPage} planning={planning === 'cycle'}
            onPlan={() => setPlanning('cycle')}>
            <CycleForm cycles={cycles} day={day} onSave={addCycle} onCancel={() => closePlanning('plan')} />
          </CycleLine>
        )}
        {planned && (
          <Milestones milestones={milestones} tasks={tasks} day={day} pid={pid} teamRequest={teamRequest} queue={queue}
            openPage={openPage} />
        )}
        <Updates updates={updates} members={members} me={me} pid={pid} teamRequest={teamRequest} queue={queue} />
      </div>
    </div>
  );
}

// The three steps that plan a project, each a button: describe it (the summary opens), add a milestone and plan an
// iteration (their forms open under the steps, as children).
function Setup({ planning, onStep, children }) {
  const steps = [
    ['describe', t('Describe it'),
      t('A summary in one line and a description: what the project is for and what it leaves out.')],
    ['milestone', t('Add a milestone'), t('A goal with a date; the tasks that carry it show how close it is.')],
    ['cycle', t('Plan an iteration'), t('A week or two of work to finish together; its tasks show how it goes.')],
  ];
  return (
    <section className="pj-setup" aria-labelledby="pj-setup-title">
      <p className="pj-setup-text">
        {t('Three steps give people and agents a picture of where the project is going.')}
      </p>
      <ol className="pj-steps">
        {steps.map(([id, title, hint], index) => (
          <li key={id}>
            <button type="button" className="pj-step" data-focus={'step:' + id}
              aria-expanded={id === 'describe' ? undefined : planning === id} onClick={() => onStep(id)}>
              <span className="pj-step-number" aria-hidden="true">{index + 1}</span>
              <span className="pj-step-text">
                <b>{title}</b>
                <span className="pj-step-hint">{hint}</span>
              </span>
            </button>
          </li>
        ))}
      </ol>
      {children}
    </section>
  );
}

// The categories of the work as links to the Tasks page filtered by their status; Started holds three statuses, so
// it opens a menu of them. Triage shows only when it has tasks (its own page lists them).
const CATEGORY_LINKS = [
  { category: 'triage', name: t('Triage'), icon: 'triage', status: 'triage' },
  { category: 'backlog', name: t('Backlog'), icon: 'backlog', status: 'backlog' },
  { category: 'unstarted', name: t('To do'), icon: 'todo', status: 'todo' },
  { category: 'started', name: t('Started'), icon: 'in_progress', statuses: ['in_progress', 'blocked', 'review'] },
  { category: 'completed', name: t('Done'), icon: 'done', status: 'done' },
  { category: 'canceled', name: t('Canceled'), icon: 'canceled', status: 'canceled' },
];

// The progress of the whole project: the bar (done, then started), the tasks and points done, and the categories.
function Progress({ tasks, openPage }) {
  const progress = progressOf(tasks);
  const counts = statusCounts(tasks);
  const [anchor, setAnchor] = useState(null);
  const any = progress.total + progress.counts.canceled > 0;
  const percent = Math.round(progress.ratio * 100);
  const open = (link) => {
    if (link.status === 'triage') openPage('triage');
    else openPage('board', { status: link.status });
  };
  const started = CATEGORY_LINKS.find((link) => link.statuses);
  return (
    <Section title={t('Progress')} actions={(
      <button type="button" className="btn small" onClick={() => openPage('board')}>
        {t('All tasks')} <ArrowRight size={13} aria-hidden="true" />
      </button>
    )}>
      <div className="pj-body">
        {!any && <p className="pj-progress-text">{t('No tasks yet.')}</p>}
        {any && (
          <>
            <div className="pj-progress">
              <ProgressBar done={progress.done} started={progress.counts.started} total={progress.total}
                label={t('Progress of the project')} />
              <span className="pj-percent">{percent}%</span>
            </div>
            <p className="pj-progress-text">
              {tn('{done} of {count} task done', '{done} of {count} tasks done', progress.total,
                { done: progress.done })}
              {progress.pointsTotal > 0 && (
                ' · ' + tn('{done} of {count} point', '{done} of {count} points', progress.pointsTotal,
                  { done: progress.pointsDone })
              )}
            </p>
            <div className="pj-cats">
              {CATEGORY_LINKS.map((link) => {
                // What the link opens: the Tasks page filtered by this status (by these three for Started). A status
                // of a newer server counts in the total above, but no filter here shows it.
                const count = link.statuses
                  ? link.statuses.reduce((sum, status) => sum + (counts[status] || 0), 0)
                  : counts[link.status] || 0;
                if (link.category === 'triage' && !count) return null;
                return (
                  <button key={link.category} type="button" className="pj-cat" disabled={!count}
                    aria-haspopup={link.statuses ? 'menu' : undefined}
                    aria-expanded={link.statuses ? Boolean(anchor) : undefined}
                    title={link.statuses ? undefined : t('Open these tasks')}
                    onClick={(event) => {
                      if (!link.statuses) open(link);
                      else setAnchor(anchor ? null : event.currentTarget);
                    }}>
                    <span className="pj-stage-icon" aria-hidden="true">
                      <StatusIcon status={link.icon} size={12} />
                    </span>
                    <span>{link.name}</span>
                    <span className="pj-cat-count">{count}</span>
                  </button>
                );
              })}
            </div>
            <Menu anchor={anchor} title={started.name} onClose={() => setAnchor(null)}
              items={started.statuses.map((status) => ({
                id: status,
                label: statusName(status),
                icon: (
                  <span className="pj-stage-icon" aria-hidden="true"><StatusIcon status={status} size={14} /></span>
                ),
                hint: String(counts[status] || 0),
                disabled: !counts[status],
              }))}
              onSelect={(item) => openPage('board', { status: item.id })} />
          </>
        )}
      </div>
    </Section>
  );
}

// The current iteration in one line: its title (to Iterations), dates, days left and progress. Without one, the next
// iteration and when it starts; without any, a button that plans one (the form comes as children).
function CycleLine({ cycles, tasks, day, openPage, planning, onPlan, children }) {
  const current = currentCycle(cycles, day);
  const progress = useMemo(() => progressBy(tasks, 'cycle'), [tasks]);
  const next = current ? null : cycleGroups(cycles, day).upcoming[0];
  const own = current && progress.get(current.id);
  return (
    <>
      <div className="pj-cycle-line">
        <IterationCcw size={14} aria-hidden="true" />
        <span className="pj-cycle-label">{t('Current iteration')}</span>
        {current && (
          <>
            <button type="button" className="pj-link" data-focus="cycle" title={t('Open in Iterations')}
              onClick={() => openPage('cycles', { cycle: current.id })}>
              <CycleTitle cycle={current} />
            </button>
            <span className="pj-muted">{formatRange(current.start, current.end)}</span>
            <span className="pj-muted">{cycleWhen(current, day)}</span>
            <span className="pj-fill" />
            <ProgressBar size="small" done={own?.done || 0} started={own?.counts.started || 0} total={own?.total || 0}
              label={t('Progress of {name}', { name: t('Iteration {number}', { number: current.number }) })} />
            <span className="pj-count">{own?.done || 0}/{own?.total || 0}</span>
          </>
        )}
        {!current && next && (
          <>
            <span className="pj-muted">{t('None')}</span>
            <button type="button" className="pj-link" data-focus="cycle" title={t('Open in Iterations')}
              onClick={() => openPage('cycles', { cycle: next.id })}>
              <CycleTitle cycle={next} />
            </button>
            <span className="pj-muted">{cycleWhen(next, day)}</span>
          </>
        )}
        {!current && !next && (
          <>
            <span className="pj-muted">{t('None')}</span>
            <span className="pj-fill" />
            {!planning && (
              <button type="button" className="btn small" data-focus="plan" onClick={onPlan}>
                <Plus size={14} aria-hidden="true" /> {t('Plan an iteration')}
              </button>
            )}
          </>
        )}
      </div>
      {!current && !next && planning && children}
    </>
  );
}
