import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import { IterationCcw, Pencil, Plus, Trash2 } from 'lucide-react';
import { t, tn } from '../i18n.mjs';
import { EmptyState, PageHeader, Section } from '../shell/Page.jsx';
import { pageTitle } from '../shell/pages.mjs';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { cycleTitle } from '../tasks/fields.mjs';
import { statusName } from '../tasks/status.mjs';
import TaskRow from '../tasks/TaskRow.jsx';
import { DEFAULT_SHOW } from '../tasks/taskRow.mjs';
import { columnsOf } from '../taskBoard.mjs';
import CompleteIteration from './CompleteIteration.jsx';
import CycleForm from './CycleForm.jsx';
import IterationReport from './IterationReport.jsx';
import { completedText } from './iterations.mjs';
import ProgressBar from './ProgressBar.jsx';
import {
  Confirm, CycleTitle, PageLoading, cycleWhen, focusKey, focusTarget, formatDay, formatRange, useFocusLater,
  useWaiting,
} from './parts.jsx';
import {
  burnUp, closedOf, createQueue, cycleGroups, cycleState, daysBetween, localDay, moreRows, progressBy, today,
} from './projects.mjs';
import { completeCycle, deleteCycle, saveCycle } from './projectsApi.mjs';
import './projects.css';

// Iterations (page key cycles; the data and the API call an iteration a cycle): the time boxes of the project's
// work, current, upcoming (the soonest first) and past (the latest first). An iteration shows its dates, the days left
// or to its start, the progress of its tasks in tasks and points and, once it has begun, a small burn-up; its title
// opens its tasks on the Tasks page. Under the current iteration its tasks are listed by status. Iterations are
// created, changed and deleted here; the server refuses one that overlaps another, and the form says so first. It
// receives the props of every page (pageProps in src/app.jsx), params.cycle naming an iteration to bring into view;
// day fixes today for a test.
//
// From its last day an open iteration can be completed ("Complete iteration": the dialog CompleteIteration.jsx; the
// server refuses before the last day of its own calendar, and the dialog shows its message). A completed iteration is
// past and frozen: it says when it was completed and how (automatically, or by whom), shows the numbers of its close,
// cannot be changed (it can be deleted), and its title opens its report. The report (IterationReport.jsx) shows in
// place of the list while params.report names an iteration that is completed or has begun ("Report" on an open one: a
// live preview); the way back is the list with the focus on that iteration's title.
export default function CyclesPage(props) {
  if (props.snapshot?.project?.id !== props.pid) return <PageLoading title={pageTitle('cycles')} />;
  return <Cycles key={props.pid} {...props} />;
}

// How many past iterations show before "Show older iterations".
const PAST_SHOWN = 6;

function Cycles({ project, members, pid, teamRequest, openPage, openTask, params, day: fixedDay }) {
  const day = fixedDay || today();
  const queue = useMemo(createQueue, []);
  const cycles = project.cycles || [];
  const tasks = project.tasks || [];
  const groups = useMemo(() => cycleGroups(cycles, day), [cycles, day]);
  const progress = progressBy(tasks, 'cycle');
  const [form, setForm] = useState(''); // 'new', or the id of the cycle being changed
  const [asking, setAsking] = useState('');
  const [completing, setCompleting] = useState(''); // the id of the iteration whose close dialog is open
  const [refusal, setRefusal] = useState(''); // the server's answer to the close it refused, shown in the dialog
  const [leftReport, setLeftReport] = useState(''); // the id of the iteration whose report was left, for the focus
  const waiting = useWaiting(); // the deletes and closes on their way ('delete:' or 'complete:' and the id)
  // A link to a past cycle further back than the list shows opens the whole list.
  const [allPast, setAllPast] = useState(
    () => groups.past.slice(PAST_SHOWN).some((cycle) => cycle.id === params?.cycle),
  );
  const root = useRef(null);
  const focusLater = useFocusLater();

  // Opened from a link to one cycle (the overview's): that cycle comes into view with the focus on its title, once.
  useEffect(() => {
    const target = params?.cycle && focusKey(root.current, 'open:' + params.cycle);
    if (!target) return;
    target.scrollIntoView?.({ block: 'center' });
    target.focus({ preventScroll: true });
  }, []);

  // The report of an iteration that is completed or has begun; an upcoming or unknown one leaves the list.
  const reportId = typeof params?.report === 'string' ? params.report : '';
  const reported = (reportId && cycles.find((cycle) => cycle.id === reportId
    && (closedOf(cycle) || cycleState(cycle, day).state !== 'upcoming'))) || null;
  // Back from a report: the list, with the focus on the iteration's title.
  useEffect(() => {
    if (!leftReport || reported) return;
    setLeftReport('');
    focusTarget(root.current, 'open:' + leftReport)?.focus();
  }, [leftReport, reported]);
  function openReport(cycle) {
    openPage('cycles', { report: cycle.id });
  }
  function leaveReport(cycle) {
    if (groups.past.slice(PAST_SHOWN).some((other) => other.id === cycle.id)) setAllPast(true);
    setLeftReport(cycle.id);
    openPage('cycles', { cycle: cycle.id });
  }

  // The close dialog shows while its iteration is open; completed (here or elsewhere) or deleted meanwhile, it goes,
  // and the focus moves to the iteration.
  const closing = (completing && cycles.find((cycle) => cycle.id === completing && !closedOf(cycle))) || null;
  useEffect(() => {
    if (!completing || closing) return;
    setCompleting('');
    focusTarget(root.current, 'open:' + completing)?.focus();
  }, [completing, closing]);
  // The iteration whose close dialog is open, '' once it has gone (and the page with it), for a refusal on its way.
  const showing = useRef('');
  const closingId = closing ? closing.id : '';
  useEffect(() => {
    showing.current = closingId;
    return () => {
      showing.current = '';
    };
  }, [closingId]);
  function askToComplete(cycle) {
    setRefusal('');
    setCompleting(cycle.id);
  }
  // Sent once. A refusal (an iteration whose last day has not come where the server is, say) shows in the dialog,
  // which stays open with the destinations chosen and the focus in it; the app's alert, which would sit behind the
  // dialog's backdrop, says nothing. A refusal that comes once the dialog has gone shows in the app's alert.
  async function complete(cycle, to, moves) {
    const key = 'complete:' + cycle.id;
    if (waiting.has(key)) return;
    setRefusal('');
    const onRefusal = (error) => {
      if (showing.current !== cycle.id) return false;
      setRefusal(error.message || String(error));
      return true;
    };
    const request = (path, body) => teamRequest(path, body, { onRefusal });
    const answer = await waiting.run([key], () => queue(() => completeCycle(request, pid, cycle.id, to, moves)));
    if (!answer) return;
    setCompleting('');
    focusLater(() => focusTarget(root.current, 'open:' + cycle.id));
  }

  function close(key) {
    setForm('');
    focusLater(() => focusKey(root.current, key));
  }
  async function save(values) {
    const saved = await queue(() => saveCycle(teamRequest, pid, values));
    if (saved) close(values.id ? 'edit:' + values.id : 'open:' + saved.id);
    return Boolean(saved);
  }
  // Sent once: a second press while the delete is on its way does nothing.
  async function remove(cycle) {
    const key = 'delete:' + cycle.id;
    if (waiting.has(key)) return;
    const removed = await waiting.run([key], () => queue(() => deleteCycle(teamRequest, pid, cycle.id)));
    setAsking('');
    // New iteration is hidden while its form is open: then the page's first control (the form's first field).
    focusLater(() => focusTarget(root.current, removed ? 'new' : key));
  }
  // Every task that carries the iteration loses it, the canceled ones too. The questions are the iteration's own,
  // not the milestones' ones: their Polish speaks of a masculine milestone.
  function question(cycle) {
    const own = progress.get(cycle.id);
    const count = own ? own.total + own.counts.canceled : 0;
    const name = t('Iteration {number}', { number: cycle.number });
    return count
      ? tn('Delete “{name}”? {count} task loses this iteration.', 'Delete “{name}”? {count} tasks lose this iteration.',
        count, { name })
      : t('Delete “{name}”? No task carries this iteration.', { name });
  }

  const item = (cycle) => {
    if (form === cycle.id) {
      return (
        <CycleForm key={cycle.id} cycles={cycles} cycle={cycle} day={day} onSave={save}
          onCancel={() => close('edit:' + cycle.id)} />
      );
    }
    return (
      <CycleItem key={cycle.id} cycle={cycle} tasks={tasks} history={project.history} trash={project.trash} day={day}
        progress={progress.get(cycle.id)} openPage={openPage} onEdit={() => setForm(cycle.id)}
        onDelete={() => setAsking(cycle.id)} onReport={() => openReport(cycle)}
        onComplete={() => askToComplete(cycle)}>
        {asking === cycle.id && (
          <Confirm text={question(cycle)} confirm={t('Delete')} onConfirm={() => remove(cycle)}
            busy={waiting.has('delete:' + cycle.id)}
            onCancel={() => {
              setAsking('');
              focusLater(() => focusKey(root.current, 'delete:' + cycle.id));
            }} />
        )}
      </CycleItem>
    );
  };
  const past = allPast ? groups.past : groups.past.slice(0, PAST_SHOWN);

  if (reported) {
    return (
      <IterationReport key={reported.id} cycle={reported} project={project} members={members} day={day}
        openTask={openTask} onBack={() => leaveReport(reported)} />
    );
  }
  return (
    <div className="pj-page" ref={root}>
      <PageHeader title={pageTitle('cycles')}
        subtitle={cycles.length ? tn('{count} iteration', '{count} iterations', cycles.length) : ''}
        actions={form !== 'new' && (
          <button type="button" className="btn small primary" data-focus="new" onClick={() => setForm('new')}>
            <Plus size={14} aria-hidden="true" /> {t('New iteration')}
          </button>
        )} />
      {form === 'new' && <CycleForm cycles={cycles} day={day} onSave={save} onCancel={() => close('new')} />}
      {!cycles.length && form !== 'new' && (
        <EmptyState icon={IterationCcw} title={t('No iterations yet')}
          text={t('An iteration is a week or two of work to finish together; its tasks show how it goes, day by day.')}
          action={{ label: t('New iteration'), onClick: () => setForm('new') }} />
      )}
      {groups.current.length > 0 && (
        <Section title={t('Current iteration')}>
          {groups.current.map((cycle) => (
            <React.Fragment key={cycle.id}>
              {item(cycle)}
              <CycleTasks cycle={cycle} tasks={tasks} project={project} members={members} openTask={openTask} />
            </React.Fragment>
          ))}
        </Section>
      )}
      {groups.upcoming.length > 0 && (
        <Section title={t('Upcoming')} count={groups.upcoming.length}>{groups.upcoming.map(item)}</Section>
      )}
      {groups.past.length > 0 && (
        <Section title={t('Past')} count={groups.past.length}>
          {past.map(item)}
          {past.length < groups.past.length && (
            <button type="button" className="pj-more"
              onClick={() => {
                // The button goes with the press: the focus moves to the first iteration it showed.
                setAllPast(true);
                focusLater(() => focusTarget(root.current, 'open:' + groups.past[PAST_SHOWN].id));
              }}>
              {t('Show older iterations ({count})', { count: groups.past.length - past.length })}
            </button>
          )}
        </Section>
      )}
      {closing && (
        <CompleteIteration cycle={closing} cycles={cycles} tasks={tasks} busy={waiting.has('complete:' + closing.id)}
          refusal={refusal} onComplete={(to, moves) => complete(closing, to, moves)}
          onClose={() => setCompleting('')} />
      )}
    </div>
  );
}

// One iteration: the title (to its tasks on the Tasks page, or to its report once completed), the dates, where it
// stands, its report and its completion while it is open (completion from its last day), edit (while open) and
// delete, the question before a delete (children), then the progress and, once begun, the burn-up. A completed
// iteration shows the numbers of its close (done, and done or carried over in all) and its burn-up cut at the close.
function CycleItem({
  cycle, tasks, history, trash, day, progress, openPage, onEdit, onDelete, onReport, onComplete, children,
}) {
  const name = t('Iteration {number}', { number: cycle.number });
  const closed = closedOf(cycle);
  const count = (value) => (Number.isFinite(value) && value > 0 ? value : 0);
  const carried = Array.isArray(closed?.carried) ? closed.carried.length : 0;
  const done = closed ? count(closed.done) : progress?.done || 0;
  const total = closed ? done + carried : progress?.total || 0;
  const donePoints = count(closed?.done_points);
  const begun = cycleState(cycle, day).state !== 'upcoming';
  return (
    <article className="pj-cycle" data-cycle-id={cycle.id} aria-label={name}>
      <div className="pj-cycle-head">
        <button type="button" className="pj-link pj-cycle-open" data-focus={'open:' + cycle.id}
          title={closed
            ? t('{name}: open the report of this iteration', { name: cycleTitle(cycle) })
            : t('{name}: open the tasks of this iteration', { name: cycleTitle(cycle) })}
          onClick={closed ? onReport : () => openPage('board', { cycle: cycle.id })}>
          <CycleTitle cycle={cycle} />
        </button>
        <span className="pj-cycle-dates">{formatRange(cycle.start, cycle.end)}</span>
        <span className="pj-muted">
          {closed ? completedText(closed, formatDay(localDay(closed.at))) : cycleWhen(cycle, day)}
        </span>
        <span className="pj-cycle-tools">
          {!closed && begun && (
            <button type="button" className="btn small" data-focus={'report:' + cycle.id}
              aria-label={t('Report of {name}', { name })} onClick={onReport}>
              {t('Report')}
            </button>
          )}
          {!closed && day >= cycle.end && (
            <button type="button" className="btn small primary" data-focus={'complete:' + cycle.id}
              aria-label={t('Complete iteration: {name}', { name })} onClick={onComplete}>
              {t('Complete iteration')}
            </button>
          )}
          {!closed && (
            <button type="button" className="iconbtn" data-focus={'edit:' + cycle.id}
              aria-label={t('Edit {name}', { name })} title={t('Edit')} onClick={onEdit}>
              <Pencil size={14} aria-hidden="true" />
            </button>
          )}
          <button type="button" className="iconbtn" data-focus={'delete:' + cycle.id}
            aria-label={t('Delete {name}', { name })} title={t('Delete')} onClick={onDelete}>
            <Trash2 size={14} aria-hidden="true" />
          </button>
        </span>
      </div>
      {children}
      <div className="pj-cycle-body">
        <div className="pj-cycle-progress">
          <ProgressBar done={done} started={closed ? 0 : progress?.counts.started || 0} total={total}
            label={t('Progress of {name}', { name })} />
          <span className="pj-cycle-numbers">
            {total
              ? tn('{done} of {count} task done', '{done} of {count} tasks done', total, { done })
              : t('No tasks yet.')}
            {closed
              ? donePoints > 0 && ' · ' + tn('{count} point', '{count} points', donePoints)
              : progress?.pointsTotal > 0 && (
                ' · ' + tn('{done} of {count} point', '{done} of {count} points', progress.pointsTotal,
                  { done: progress.pointsDone })
              )}
          </span>
        </div>
        {begun && <BurnUp cycle={cycle} tasks={tasks} history={history} trash={trash} day={day} />}
      </div>
    </article>
  );
}

const WIDTH = 140;
const HEIGHT = 36;
const TOP = 3;
const xy = (x, y) => x.toFixed(1) + ',' + y.toFixed(1);

// The burn-up of a cycle, drawn small: the work in the cycle (dashed) and the work done (with the area under it),
// day by day from its start, over the whole length of the cycle, so the lines of the current one stop at today. In
// points when its tasks have estimates, else in tasks. The history is read once per reload (burnUp is pure); a
// completed iteration's is cut at its close, and the tasks deleted since keep their days (from the trash, then from
// the history), as in its report.
function BurnUp({ cycle, tasks, history, trash, day }) {
  const until = closedOf(cycle)?.at;
  const series = useMemo(
    () => burnUp(cycle, tasks, history, day, localDay, { until, trash }),
    [cycle, tasks, history, day, until, trash],
  );
  if (!series.length) return null;
  const points = series.some((point) => point.scopePoints > 0);
  const scope = (point) => (points ? point.scopePoints : point.scope);
  const done = (point) => (points ? point.donePoints : point.done);
  const length = daysBetween(cycle.start, cycle.end) + 1;
  const max = Math.max(1, ...series.map(scope));
  const x = (index) => (length > 1 ? (index / (length - 1)) * WIDTH : WIDTH / 2);
  const y = (value) => HEIGHT - 1 - (value / max) * (HEIGHT - 1 - TOP);
  const line = (value) => series.map((point, index) => xy(x(index), y(value(point)))).join(' ');
  const last = series.at(-1);
  const params = { date: formatDay(last.day), done: done(last) };
  const label = points
    ? tn('Burn-up, {date}: {done} of {count} point done', 'Burn-up, {date}: {done} of {count} points done',
      scope(last), params)
    : tn('Burn-up, {date}: {done} of {count} task done', 'Burn-up, {date}: {done} of {count} tasks done',
      scope(last), params);
  const end = x(series.length - 1);
  return (
    <svg className="pj-burnup" viewBox={`0 0 ${WIDTH} ${HEIGHT}`} role="img">
      <title>{label}</title>
      <line className="pj-burnup-axis" x1="0" y1={HEIGHT - 0.5} x2={WIDTH} y2={HEIGHT - 0.5} />
      <polygon className="pj-burnup-area"
        points={xy(x(0), HEIGHT - 1) + ' ' + line(done) + ' ' + xy(end, HEIGHT - 1)} />
      {series.length > 1 ? (
        <>
          <polyline className="pj-burnup-scope" points={line(scope)} />
          <polyline className="pj-burnup-done" points={line(done)} />
        </>
      ) : (
        <>
          <circle className="pj-burnup-scope" cx={end} cy={y(scope(last))} r="1.5" />
          <circle className="pj-burnup-done" cx={end} cy={y(done(last))} r="1.5" />
        </>
      )}
    </svg>
  );
}

// How many rows of one status show before "Show more tasks", and how many more each press shows.
const ROWS_SHOWN = 100;
// The rows name everything but the cycle, which is this one.
const SHOW = DEFAULT_SHOW.filter((column) => column !== 'cycle');

// The tasks of the current cycle by status, in the order of the work (columnsOf of src/taskBoard.mjs: the queue order,
// Done and Canceled the most recently closed first), each status a list of its own under its heading.
function CycleTasks({ cycle, tasks, project, members, openTask }) {
  const columns = useMemo(() => {
    const own = [];
    // A task from before statuses is to do, as everywhere else.
    for (const task of tasks) if (task.cycle === cycle.id) own.push(task.status ? task : { ...task, status: 'todo' });
    return Object.entries(columnsOf(own)).filter(([, list]) => list.length);
  }, [tasks, cycle.id]);
  const [limits, setLimits] = useState({}); // the rows shown of each status, past the first ROWS_SHOWN
  const id = useId();
  const box = useRef(null);
  const focusLater = useFocusLater();
  if (!columns.length) {
    return (
      <p className="pj-empty-line">
        {t('No tasks in this iteration yet. A task joins it from its window or from the Tasks page.')}
      </p>
    );
  }
  return (
    <div className="pj-cycle-tasks" ref={box}>
      {columns.map(([status, list]) => {
        const shown = list.slice(0, limits[status] || ROWS_SHOWN);
        return (
          <div key={status} className="pj-group">
            <h4 className="pj-group-head" id={id + status}>
              <span className="pj-stage-icon" aria-hidden="true"><StatusIcon status={status} size={13} /></span>
              {statusName(status)} <span className="pj-group-count">{list.length}</span>
            </h4>
            <div role="grid" aria-labelledby={id + status}>
              {shown.map((task) => (
                <TaskRow key={task.id} task={task} members={members} project={project} show={SHOW}
                  onOpen={(row) => openTask(row.id)} />
              ))}
            </div>
            {shown.length < list.length && (
              <button type="button" className="pj-more"
                onClick={() => {
                  // The next ROWS_SHOWN rows, and the focus on the first of them (the button goes with the last).
                  setLimits((old) => ({ ...old, [status]: moreRows(shown.length, list.length, ROWS_SHOWN) }));
                  focusLater(() => box.current?.querySelector(
                    `[data-task-id="${CSS.escape(list[shown.length].id)}"] .tk-open`));
                }}>
                {t('Show more tasks ({count})', { count: list.length - shown.length })}
              </button>
            )}
          </div>
        );
      })}
    </div>
  );
}
