import React, { useEffect, useMemo, useRef, useState } from 'react';
import { ArrowDown, ArrowUp, FolderKanban, Plus } from 'lucide-react';
import { t, tn } from '../i18n.mjs';
import { EmptyState, PageHeader, Section } from '../shell/Page.jsx';
import { pageTitle } from '../shell/pages.mjs';
import { loadStored, saveStored } from '../stored.mjs';
import { Avatar } from '../TaskFields.jsx';
import ProgressBar from './ProgressBar.jsx';
import Timeline from './Timeline.jsx';
import { HealthChip, ProjectIcon, StageIcon, focusTarget, formatDay, healthName, stageName } from './parts.jsx';
import { progressOfCounts, sortProjects, today } from './projects.mjs';
import { fetchProjects } from './projectsApi.mjs';
import './projects.css';

// The order of the table, kept in the browser: {key: name, target or progress, direction: asc or desc}.
const SORT_STORE = 'projects.sort';
const SORT_KEYS = ['name', 'target', 'progress'];
const DEFAULT_SORT = { key: 'name', direction: 'asc' };

function readSort() {
  const stored = loadStored(SORT_STORE, DEFAULT_SORT);
  return SORT_KEYS.includes(stored?.key) && ['asc', 'desc'].includes(stored?.direction) ? stored : DEFAULT_SORT;
}

// Projects (page key projects, of the workspace): every project with its stage, the health of its latest update, its
// lead, target date, progress, open tasks and the items waiting for the owner, as a table sorted by name, target or
// progress; under it the timeline of the projects that have dates. The list is the server's (GET /api/projects, the
// owner's only), read again whenever anything in the app changes. A row opens the project's overview (openProject);
// New project opens the app's own window (newProject). It receives the props of every page (pageProps in
// src/app.jsx); day fixes today for a test.
export default function ProjectsPage({ snapshot, members, openProject, newProject, day: fixedDay }) {
  const day = fixedDay || today();
  const [state, setState] = useState({ items: null, error: '' });
  const [attempt, setAttempt] = useState(0);
  const [sort, setSort] = useState(readSort);
  const generation = snapshot?.generation;

  useEffect(() => {
    let live = true;
    fetchProjects().then(
      (items) => live && setState({ items, error: '' }),
      // A refresh that fails keeps the list it had; the message says why.
      (error) => live && setState((old) => ({ items: old.items, error: error.message || String(error) })),
    );
    return () => {
      live = false;
    };
  }, [generation, attempt]);

  // A Retry that worked takes the error and its button off the page: the focus moves to the list (its first
  // project), or to the page's first control when there is no project, instead of dropping to the page's body.
  const root = useRef(null);
  const retried = useRef(false);
  const { items, error } = state;
  useEffect(() => {
    if (!retried.current || error || !items) return;
    retried.current = false;
    if (document.activeElement !== document.body) return;
    (root.current?.querySelector('.pj-table tbody .pj-name') ?? focusTarget(root.current))?.focus();
  }, [items, error]);

  function chooseSort(key) {
    const next = sort.key === key
      ? { key, direction: sort.direction === 'asc' ? 'desc' : 'asc' }
      : { key, direction: 'asc' };
    setSort(next);
    saveStored(SORT_STORE, next);
  }

  return (
    <div className="pj-page" ref={root}>
      <PageHeader title={pageTitle('projects')}
        subtitle={items?.length ? tn('{count} project', '{count} projects', items.length) : ''}
        actions={(
          <button type="button" className="btn small primary" onClick={newProject}>
            <Plus size={14} aria-hidden="true" /> {t('New project')}
          </button>
        )} />
      {!items && !error && <p className="pj-loading" role="status">{t('Loading…')}</p>}
      {error && (
        <div className="pj-body pj-form-row">
          <p className="pj-problem" role="alert">{error}</p>
          <button type="button" className="btn small"
            onClick={() => {
              retried.current = true;
              setAttempt((count) => count + 1);
            }}>
            {t('Retry')}
          </button>
        </div>
      )}
      {items && !items.length && (
        <EmptyState icon={FolderKanban} title={t('No projects yet')}
          text={t('A project holds a map of the system, the tasks of its work and their plan.')}
          action={{ label: t('New project'), onClick: newProject }} />
      )}
      {items?.length > 0 && (
        <ProjectsView items={items} day={day} current={snapshot?.project} members={members} sort={sort}
          onSort={chooseSort} openProject={openProject} />
      )}
    </div>
  );
}

// <ProjectsView items day current? members? sort onSort openProject />: the table of the projects and their timeline,
// for a list already read. sort is {key, direction}; onSort(key) asks for another order. The name has the room it
// needs first; the two number columns are narrow, with a short header whose whole name is its title and what a screen
// reader hears.
export function ProjectsView({ items, day, current = null, members = [], sort, onSort, openProject }) {
  const sorted = useMemo(() => sortProjects(items, sort.key, sort.direction), [items, sort.key, sort.direction]);
  return (
    <>
      <div className="pj-table-wrap">
        <table className="pj-table">
          <thead>
            <tr>
              <SortHeader id="name" label={t('Name')} sort={sort} onSort={onSort} className="pj-col-name" />
              <th scope="col" className="pj-col-status">{t('Status')}</th>
              <th scope="col" className="pj-col-health">{t('Health')}</th>
              <th scope="col" className="pj-col-lead">{t('Lead')}</th>
              <SortHeader id="target" label={t('Target date')} sort={sort} onSort={onSort} className="pj-col-target" />
              <SortHeader id="progress" label={t('Progress')} sort={sort} onSort={onSort} className="pj-col-progress" />
              <NumberHeader className="pj-col-open" short={t('Tasks')} name={t('Open tasks')} />
              <NumberHeader className="pj-col-waiting" short={t('Inbox')} name={t('Waiting for you')} />
            </tr>
          </thead>
          <tbody>
            {sorted.map((item) => (
              <ProjectRow key={item.id} item={item} day={day} members={members} openProject={openProject} />
            ))}
          </tbody>
        </table>
      </div>
      <Section title={t('Timeline')}>
        <Timeline items={sorted} day={day} current={current} openProject={openProject} />
      </Section>
    </>
  );
}

function SortHeader({ id, label, sort, onSort, className }) {
  const on = sort.key === id;
  const Arrow = sort.direction === 'desc' ? ArrowDown : ArrowUp;
  return (
    <th scope="col" className={className}
      aria-sort={on ? (sort.direction === 'desc' ? 'descending' : 'ascending') : undefined}>
      <button type="button" className={'pj-sort' + (on ? ' on' : '')} title={t('Sort by {name}', { name: label })}
        onClick={() => onSort(id)}>
        <span>{label}</span>
        {on && <Arrow size={12} aria-hidden="true" />}
      </button>
    </th>
  );
}

// The header of a narrow number column: the short word shows, the whole name is its tooltip and what a screen reader
// reads.
function NumberHeader({ className, short, name }) {
  return (
    <th scope="col" className={className + ' pj-num'} title={name}>
      <span aria-hidden="true">{short}</span>
      <span className="pj-sr">{name}</span>
    </th>
  );
}

const CLOSED_STAGES = ['completed', 'canceled'];

// One project. Its name is the button; a click anywhere else on the row opens it too.
function ProjectRow({ item, day, members, openProject }) {
  const about = item.about || {};
  const progress = progressOfCounts(item.counts);
  const late = Boolean(about.target) && about.target < day && !CLOSED_STAGES.includes(about.status);
  return (
    <tr data-project-id={item.id}
      onClick={(event) => {
        if (!event.target.closest('button')) openProject(item.id);
      }}>
      <td>
        <span className="pj-cell">
          <ProjectIcon about={about} name={item.name} size="small" />
          <button type="button" className="pj-link pj-name" onClick={() => openProject(item.id)}>{item.name}</button>
          {item.key && <span className="pj-key">{item.key}</span>}
        </span>
      </td>
      <td>
        {about.status && (
          <span className="pj-cell" title={stageName(about.status)}>
            <StageIcon status={about.status} />
            <span>{stageName(about.status)}</span>
          </span>
        )}
      </td>
      <td>
        {/* Named in its tooltip too: the column may cut the word short. */}
        {item.latest_update && (
          <HealthChip health={item.latest_update.health} title={healthName(item.latest_update.health)} />
        )}
      </td>
      <td>
        {about.lead && (
          <span className="pj-cell" title={about.lead}>
            <Avatar name={about.lead} members={members} size={18} />
            <span>{about.lead}</span>
          </span>
        )}
      </td>
      <td className={late ? 'pj-late' : undefined}>{about.target ? formatDay(about.target) : ''}</td>
      <td>
        {progress.total > 0 ? (
          <span className="pj-cell">
            <ProgressBar size="small" done={progress.done} started={progress.counts.started} total={progress.total}
              label={t('Progress of {name}', { name: item.name })} />
            <span className="pj-muted">{Math.round(progress.ratio * 100)}%</span>
          </span>
        ) : (
          <span className="pj-muted">{t('No tasks')}</span>
        )}
      </td>
      <td className="pj-num">{item.open ?? 0}</td>
      <td className="pj-num">
        <span className={'pj-waiting' + (item.waiting ? ' some' : '')}>{item.waiting ?? 0}</span>
      </td>
    </tr>
  );
}
