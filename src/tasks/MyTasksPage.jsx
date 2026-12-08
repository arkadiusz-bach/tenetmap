import React, { useEffect, useMemo, useState } from 'react';
import { ArrowUpRight, ListTodo } from 'lucide-react';
import { t, tn } from '../i18n.mjs';
import { EmptyState, PageHeader, Tabs } from '../shell/Page.jsx';
import { pageTitle } from '../shell/pages.mjs';
import Switch from './Switch.jsx';
import TaskRow from './TaskRow.jsx';
import { groupWork, loadWork, workQuery } from './workApi.mjs';
import './myTasks.css';

// The rows a project's group draws at first; the rest come with a button.
const LIMIT = 100;
// The columns right of a row's title: the tasks of other projects have no cycle or milestone here, and the assignee
// of every task of the first tab is the owner.
const SHOW = {
  assigned: ['labels', 'estimate', 'due'],
  created: ['labels', 'estimate', 'due', 'assignee'],
};

// One project's tasks: a header that names the project (and its key) and opens its tasks, then the rows, each with
// its task's ID as it is. Exported for tests/myTasks.test.mjs, which draws the groups without the server's list.
export function WorkGroup({ group, members, show, onOpenTask, onOpenProject }) {
  const [all, setAll] = useState(false);
  const { project, tasks } = group;
  const rows = all ? tasks : tasks.slice(0, LIMIT);
  return (
    <section className="my-group" aria-label={project.name} data-project-id={project.id}>
      <header className="my-group-head">
        <button type="button" className="my-group-open" onClick={() => onOpenProject(project.id)}
          title={t('Open the tasks of {name}', { name: project.name })}>
          <span className="my-group-name">{project.name}</span>
          {project.key && <span className="my-group-key">{project.key}</span>}
          <ArrowUpRight size={12} aria-hidden="true" />
        </button>
        <span className="my-group-count">{tasks.length}</span>
      </header>
      <div role="grid" aria-label={project.name}>
        {rows.map((task) => (
          <TaskRow key={task.id} task={task} members={members} show={show} onOpen={() => onOpenTask(task, project)} />
        ))}
      </div>
      {rows.length < tasks.length && (
        <div className="my-more">
          <button type="button" className="btn small" onClick={() => setAll(true)}>
            {t('Show more tasks ({count})', { count: tasks.length - rows.length })}
          </button>
        </div>
      )}
    </section>
  );
}

// My tasks: the owner's tasks across every project of the workspace (GET /api/work), in two tabs: the ones assigned to
// the owner and the ones the owner created, open ones or all with the switch. Grouped by project; a group's header
// opens that project's tasks, and a row opens the task window in its project. The list is read again whenever
// anything in the workspace changes (snapshot.generation). The tab and the switch are in the address (tab=created,
// closed=1). It receives the props of every page (pageProps in src/app.jsx).
export default function MyTasksPage({ snapshot, members, me, params, openPage, openTask, openProject }) {
  const tab = params?.tab === 'created' ? 'created' : 'assigned';
  const showClosed = params?.closed === '1';
  const query = workQuery(tab, { me, showClosed });
  const generation = snapshot?.generation;
  const [state, setState] = useState({ query: null, items: null, error: '' });
  useEffect(() => {
    if (!query) return undefined;
    let current = true;
    loadWork(query).then(
      (items) => current && setState({ query, items, error: '' }),
      (error) => current && setState((old) => ({ query, items: old.query === query ? old.items : null, error: error.message })),
    );
    return () => {
      current = false;
    };
  }, [query, generation]);
  // What the server answered for this tab and switch; another one's answer or refusal is not shown meanwhile.
  const loaded = state.query === query;
  const error = loaded ? state.error : '';
  const groups = useMemo(() => (loaded && state.items ? groupWork(state.items) : []), [loaded, state.items]);
  const total = groups.reduce((sum, group) => sum + group.tasks.length, 0);

  const go = (next) => openPage('my', { tab: next.tab === 'created' ? 'created' : '', closed: next.closed ? '1' : '' });
  // A task of another project opens in its project: the app switches to it and keeps this page, as a new entry of the
  // browser's history, so Back returns to the list in the project it was opened from.
  function open(task, project) {
    openTask(task.id, project.id);
  }

  let body;
  if (!loaded) {
    body = <p className="my-status" role="status">{t('Loading the tasks…')}</p>;
  } else if (!groups.length && !error) {
    const empty = {
      assigned: showClosed
        ? [t('Nothing is assigned to you'), t('The tasks assigned to you in any project show up here.')]
        : [t('Nothing is assigned to you'), t('The open tasks assigned to you in any project show up here.')],
      created: showClosed
        ? [t('You have not created any tasks'), t('The tasks you create in any project show up here.')]
        : [t('No open tasks created by you'), t('The open tasks you create in any project show up here.')],
    }[tab];
    body = (
      <EmptyState icon={ListTodo} title={empty[0]} text={empty[1]}
        action={{ label: t('Projects'), onClick: () => openPage('projects') }} />
    );
  } else {
    body = groups.map((group) => (
      <WorkGroup key={group.project.id} group={group} members={members} show={SHOW[tab]} onOpenTask={open}
        onOpenProject={(projectId) => openProject(projectId, 'board')} />
    ));
  }

  return (
    <section className="my-page">
      <PageHeader title={pageTitle('my')} subtitle={loaded && total ? tn('{count} task', '{count} tasks', total) : ''} />
      <div className="my-bar">
        <Tabs label={t('Which tasks')} value={tab} onChange={(id) => go({ tab: id, closed: showClosed })}
          items={[
            { id: 'assigned', label: t('Assigned to me') },
            { id: 'created', label: t('Created by me') },
          ]} />
        <Switch checked={showClosed} label={t('Show closed tasks')} onChange={(closed) => go({ tab, closed })} />
      </div>
      {error && <p className="my-status problem" role="alert">{error}</p>}
      {body}
    </section>
  );
}
