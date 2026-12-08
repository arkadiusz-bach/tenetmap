import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import { ArrowLeft, ArrowRight, ChartLine } from 'lucide-react';
import { language, t, tn } from '../i18n.mjs';
import { EmptyState, PageHeader, Section } from '../shell/Page.jsx';
import { useEscape } from '../shell/useEscape.js';
import { cycleTitle } from '../tasks/fields.mjs';
import { statusName } from '../tasks/status.mjs';
import TaskRow from '../tasks/TaskRow.jsx';
import { DEFAULT_SHOW } from '../tasks/taskRow.mjs';
import { carriedPlaces, completedText, iterationReport, velocity } from './iterations.mjs';
import { cycleWhen, formatDay, formatRange, useFocusLater } from './parts.jsx';
import { closedOf, localDay, moreRows } from './projects.mjs';
import './projects.css';

// How many rows of a list (or days of the numbers) show before "Show more", and how many more each press shows.
const ROWS_SHOWN = 100;
// The rows name everything but the iteration, which is this one.
const SHOW = DEFAULT_SHOW.filter((column) => column !== 'cycle');

const numbers = new Intl.NumberFormat(language, { maximumFractionDigits: 1 });

// <IterationReport cycle project members day openTask onBack />: the report of an iteration, in place of the list of
// the Iterations page (URL parameter report=<cycle id>). For a completed iteration it is what the iteration was at its
// close and never changes (iterationReport of src/projects/iterations.mjs), and its header says when it was completed
// and how (automatically, or by whom); for an open one that has begun it is a live preview. It shows the numbers
// (planned, added, removed, done, canceled, then carried over, counted by where the tasks went, or remaining), the
// burndown, the velocity of the last three completed iterations and the tasks done, carried over (each to where it
// went), added and removed. onBack returns to the list: the button at the top, or Escape when no layer is above the
// page; the button takes the focus when the report opens. The tasks done are "Tasks done", not the status's word,
// which in Polish („Zakończone”) would read as completed beside the completed iteration.
export default function IterationReport({ cycle, project, members, day, openTask, onBack }) {
  const tasks = project.tasks || [];
  const cycles = project.cycles || [];
  const closed = closedOf(cycle);
  const report = useMemo(
    () => iterationReport(cycle, tasks, project.history, localDay, { trash: project.trash, day }),
    [cycle, tasks, project.history, project.trash, day],
  );
  // The completed iterations up to this one: its own velocity among those before it.
  const speeds = useMemo(() => velocity(cycles.filter((other) => other.start <= cycle.start)), [cycles, cycle.start]);
  const back = useRef(null);
  useEscape(true, onBack);
  useEffect(() => {
    back.current?.focus({ preventScroll: true });
  }, []);

  const byId = useMemo(() => new Map(tasks.map((task) => [task.id, task])), [tasks]);
  const placeName = (id) => {
    if (!id) return t('No iteration');
    const found = cycles.find((other) => other.id === id);
    return found ? cycleTitle(found) : t('(deleted)');
  };
  const carriedTo = new Map(report.carried.map((item) => [item.task, item.to]));
  const last = report.days.at(-1);
  const empty = !report.planned && !report.added && !report.removed && !report.done && !report.canceled
    && !report.carried.length && !last?.scope;
  const header = (
    <PageHeader title={t('Report of {name}', { name: cycleTitle(cycle) })}
      subtitle={formatRange(cycle.start, cycle.end) + ' · ' + (closed
        ? completedText(closed, formatDay(localDay(closed.at)))
        : cycleWhen(cycle, day))}
      actions={(
        <button ref={back} type="button" className="btn small" onClick={onBack}>
          <ArrowLeft size={14} aria-hidden="true" /> {t('Back to iterations')}
        </button>
      )} />
  );
  if (empty) {
    return (
      <div className="pj-page pj-report">
        {header}
        <EmptyState icon={ChartLine} title={t('The report is empty')}
          text={closed
            ? t('No task was in this iteration when it was completed.')
            : t('No tasks in this iteration yet. A task joins it from its window or from the Tasks page.')}
          action={{ label: t('Back to iterations'), onClick: onBack }} />
      </div>
    );
  }
  // [name, number, more beside it, the lines under it]
  const stats = [
    [t('Planned'), report.planned],
    [t('Added'), report.added],
    [t('Taken out'), report.removed],
    [t('Tasks done'), report.done,
      report.donePoints > 0 ? tn('{count} point', '{count} points', report.donePoints) : ''],
    [statusName('canceled'), report.canceled],
    closed
      ? [t('Carried over'), report.carried.length, '', carriedPlaces(report.carried, cycles)]
      : [t('Remaining'), last?.remaining ?? 0],
  ];
  const lists = [
    ['done', t('Tasks done'), report.lists.done],
    ['carried', t('Carried over'), report.lists.carried],
    ['added', t('Added'), report.lists.added],
    ['removed', t('Taken out'), report.lists.removed],
  ].filter(([, , ids]) => ids.length);
  return (
    <div className="pj-page pj-report">
      {header}
      {!closed && <p className="pj-report-note">{t('The report is final once the iteration is completed.')}</p>}
      <dl className="pj-stats">
        {stats.map(([name, value, more, lines]) => (
          <div key={name} className="pj-stat">
            <dt>{name}</dt>
            <dd>{value}{more && <span className="pj-stat-more">{more}</span>}</dd>
            {lines?.length > 0 && (
              <dd className="pj-stat-split">
                {/* Two iterations deleted since read alike: the lines go by their place. */}
                <ul>{lines.map((line, index) => <li key={index}>{line}</li>)}</ul>
              </dd>
            )}
          </div>
        ))}
      </dl>
      {report.days.length > 0 && <Burndown report={report} />}
      {speeds.length > 0 && <Velocity speeds={speeds} />}
      {lists.map(([key, title, ids]) => (
        <TaskList key={key} title={title} tasks={ids.map((id) => byId.get(id)).filter(Boolean)} project={project}
          members={members} openTask={openTask}
          trailing={key === 'carried' && ((task) => (
            <span className="pj-dest">
              <ArrowRight size={12} aria-hidden="true" /> {placeName(carriedTo.get(task.id))}
            </span>
          ))} />
      ))}
    </div>
  );
}

const WIDTH = 640;
const HEIGHT = 200;
const PAD = 8; // room above the top line and under the axis, for the round ends of the lines

// The step of the value axis: 1, 2 or 5 times a power of ten, at least 1, so about four lines span the top value.
function stepOf(max) {
  const rough = Math.max(1, max / 4);
  const power = 10 ** Math.floor(Math.log10(rough));
  const unit = rough / power;
  return (unit <= 1 ? 1 : unit <= 2 ? 2 : unit <= 5 ? 5 : 10) * power;
}

// The burndown: what is left to do day by day (in points, or tasks when nothing has an estimate), the ideal line from
// what was planned to nothing at the end (dashed), and a dot where work joined the iteration. Drawn in a viewBox
// stretched to the width (the strokes keep their width); the labels of the axes are text beside it. The chart is one
// image to a screen reader, named by its last day; "Show the numbers" shows the days as a table.
function Burndown({ report }) {
  const [table, setTable] = useState(false);
  const [rows, setRows] = useState(ROWS_SHOWN);
  const tableId = useId();
  const points = report.unit === 'points';
  const left = (point) => (points ? point.remainingPoints : point.remaining);
  const scope = (point) => (points ? point.scopePoints : point.scope);
  const length = report.ideal.length || report.days.length;
  const max = Math.max(1, report.ideal[0]?.value ?? 0, ...report.days.map(left));
  const step = stepOf(max);
  const top = Math.ceil(max / step) * step;
  const ticks = Array.from({ length: Math.round(top / step) + 1 }, (_, i) => i * step);
  const x = (index) => (length > 1 ? (index / (length - 1)) * WIDTH : WIDTH / 2);
  const y = (value) => PAD + (1 - value / top) * (HEIGHT - 2 * PAD);
  const xy = (index, value) => x(index).toFixed(1) + ',' + y(value).toFixed(1);
  const last = report.days.at(-1);
  const params = { date: formatDay(last.day), remaining: left(last) };
  const label = points
    ? tn('Burndown, {date}: {remaining} of {count} point remaining',
      'Burndown, {date}: {remaining} of {count} points remaining', scope(last), params)
    : tn('Burndown, {date}: {remaining} of {count} task remaining',
      'Burndown, {date}: {remaining} of {count} tasks remaining', scope(last), params);
  const dot = (index, value, className, key) => {
    const at = xy(index, value);
    return <polyline key={key} className={className} points={at + ' ' + at} />;
  };
  const shown = report.days.slice(0, rows);
  return (
    <Section title={t('Burndown')}
      actions={(
        <button type="button" className="btn small" aria-expanded={table} aria-controls={tableId}
          onClick={() => setTable(!table)}>{table ? t('Hide the numbers') : t('Show the numbers')}</button>
      )}>
      <figure className="pj-chart">
        <div className="pj-chart-unit" aria-hidden="true">{points ? t('Points') : t('Tasks')}</div>
        <div className="pj-chart-plot">
          <div className="pj-chart-values" aria-hidden="true">
            {ticks.slice().reverse().map((tick) => <span key={tick}>{numbers.format(tick)}</span>)}
          </div>
          <svg className="pj-burndown" viewBox={`0 0 ${WIDTH} ${HEIGHT}`} preserveAspectRatio="none" role="img"
            aria-label={label}>
            {ticks.map((tick) => (
              <line key={tick} className={tick ? 'pj-bd-grid' : 'pj-bd-axis'}
                x1="0" y1={y(tick)} x2={WIDTH} y2={y(tick)} />
            ))}
            <polyline className="pj-bd-ideal"
              points={report.ideal.map((point, index) => xy(index, point.value)).join(' ')} />
            {report.days.length > 1 ? (
              <polyline className="pj-bd-remaining"
                points={report.days.map((point, index) => xy(index, left(point))).join(' ')} />
            ) : dot(0, left(last), 'pj-bd-remaining')}
            {report.days.map((point, index) => (
              point.added ? dot(index, left(point), 'pj-bd-added', point.day) : null
            ))}
          </svg>
          <span aria-hidden="true" />
          <div className="pj-chart-days" aria-hidden="true">
            <span>{formatDay(report.ideal[0]?.day ?? report.days[0].day)}</span>
            <span>{formatDay(report.ideal.at(-1)?.day ?? last.day)}</span>
          </div>
        </div>
        <figcaption className="pj-chart-legend" aria-hidden="true">
          <span className="pj-legend-remaining">{t('Remaining')}</span>
          <span className="pj-legend-ideal">{t('Ideal')}</span>
          {report.days.some((point) => point.added) && <span className="pj-legend-added">{t('Scope added')}</span>}
        </figcaption>
      </figure>
      <div id={tableId} hidden={!table}>
        {table && (
          <>
            <table className="pj-days">
              <caption>{points ? t('Burndown in points, day by day') : t('Burndown in tasks, day by day')}</caption>
              <thead>
                <tr>
                  <th scope="col">{t('Day')}</th>
                  <th scope="col">{t('Remaining')}</th>
                  <th scope="col">{t('Ideal')}</th>
                  <th scope="col">{t('Scope')}</th>
                  <th scope="col">{t('Added')}</th>
                </tr>
              </thead>
              <tbody>
                {shown.map((point, index) => (
                  <tr key={point.day}>
                    <th scope="row">{formatDay(point.day)}</th>
                    <td>{numbers.format(left(point))}</td>
                    <td>{numbers.format(report.ideal[index]?.value ?? 0)}</td>
                    <td>{numbers.format(scope(point))}</td>
                    <td>{point.added}</td>
                  </tr>
                ))}
              </tbody>
            </table>
            {shown.length < report.days.length && (
              <button type="button" className="pj-more"
                onClick={() => setRows(moreRows(shown.length, report.days.length, ROWS_SHOWN))}>
                {t('Show more')}
              </button>
            )}
          </>
        )}
      </div>
    </Section>
  );
}

// What the last three completed iterations did, the oldest first: a bar each, in points, or in tasks when none of
// them did any points, and the average.
function Velocity({ speeds }) {
  const points = speeds.some((item) => item.donePoints > 0);
  const value = (item) => (points ? item.donePoints : item.done);
  const most = Math.max(1, ...speeds.map(value));
  const average = Math.round(speeds.reduce((sum, item) => sum + value(item), 0) / speeds.length);
  return (
    <Section title={t('Velocity')}>
      <ul className="pj-velocity">
        {speeds.map((item) => (
          <li key={item.id} className="pj-velocity-row">
            <span className="pj-velocity-name">{t('Iteration {number}', { number: item.number })}</span>
            <span className="pj-velocity-track" aria-hidden="true">
              <span className="pj-velocity-bar" style={{ width: (value(item) / most) * 100 + '%' }} />
            </span>
            <span className="pj-velocity-value">
              {points
                ? tn('{count} point', '{count} points', value(item))
                : tn('{count} task', '{count} tasks', value(item))}
            </span>
          </li>
        ))}
      </ul>
      <p className="pj-velocity-average">
        {points
          ? tn('{count} point per iteration on average', '{count} points per iteration on average', average)
          : tn('{count} task per iteration on average', '{count} tasks per iteration on average', average)}
      </p>
    </Section>
  );
}

// A list of the report's tasks under its heading, ROWS_SHOWN at a time; trailing(task) adds a part after a row.
function TaskList({ title, tasks, project, members, openTask, trailing }) {
  const [limit, setLimit] = useState(ROWS_SHOWN);
  const box = useRef(null);
  const focusLater = useFocusLater();
  const shown = tasks.slice(0, limit);
  if (!tasks.length) return null;
  return (
    <Section title={title} count={tasks.length}>
      <div className="pj-report-tasks" ref={box}>
        <div role="grid" aria-label={title}>
          {shown.map((task) => (
            <TaskRow key={task.id} task={task} members={members} project={project} show={SHOW}
              onOpen={(row) => openTask(row.id)} trailing={trailing ? trailing(task) : undefined} />
          ))}
        </div>
        {shown.length < tasks.length && (
          <button type="button" className="pj-more"
            onClick={() => {
              // The next rows, and the focus on the first of them (the button goes with the last).
              setLimit(moreRows(shown.length, tasks.length, ROWS_SHOWN));
              focusLater(() => box.current?.querySelector(
                `[data-task-id="${CSS.escape(tasks[shown.length].id)}"] .tk-open`));
            }}>
            {t('Show more tasks ({count})', { count: tasks.length - shown.length })}
          </button>
        )}
      </div>
    </Section>
  );
}
