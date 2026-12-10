import React, { useMemo, useRef, useState } from 'react';
import { MapPin } from 'lucide-react';
import { language, t } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import PriorityIcon from '../shell/icons/PriorityIcon.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { Avatar, activeMembers, elementOptions } from '../TaskFields.jsx';
import { PRIORITIES, PRIORITY_NAMES, parseQuick } from '../taskBoard.mjs';
import { statusName } from './status.mjs';
import { assignees } from './TaskMenus.jsx';
import { CREATE_STATUSES } from './viewState.mjs';

const NONE = '\u0000none';
const EMPTY = [];

// The short form for a new task, in a group of the list, under a column of the board, or at the top of the page: a
// title (words like #label, @person and !high set the labels, the assignee and the priority), the status it starts
// in (triage, backlog or to do), the map element it belongs to, the assignee and the priority. Enter adds the task
// and leaves the form open for the next one; Escape closes it. A project with free tasks (board.free_tasks) takes a
// task without a map element; otherwise the server asks for one, and the app shows its answer.
//
// status: the status the form starts with; values: fields a new task takes on (createValues of the filters, the
// value of a lane); ctx: {members, me, project, busy, lastAnchor, setLastAnchor}; request(body) creates the task.
export default function QuickAdd({ status = 'todo', values = {}, ctx, request, onClose, label: name }) {
  const [label, setLabel] = useState('');
  const [state, setState] = useState(CREATE_STATUSES.includes(status) ? status : 'todo');
  const [anchor, setAnchor] = useState(ctx.lastAnchor || '');
  // The assignee of a filter can be anyone who owns a task, a revoked or an internal member too: the form starts with
  // one only when the server would take them.
  const [owner, setOwner] = useState(() => (values.owner && assignees(ctx.members, ctx.me).includes(values.owner) ? values.owner : ''));
  const [priority, setPriority] = useState(values.priority || '');
  const [menu, setMenu] = useState(null);
  const input = useRef(null);
  const elementButton = useRef(null);
  const nodes = ctx.project?.nodes || EMPTY;
  const edges = ctx.project?.edges || EMPTY;
  const elements = useMemo(() => elementOptions(nodes, edges), [nodes, edges]);
  const free = ctx.project?.board?.free_tasks === true;
  const element = elements.find((item) => item.id === anchor);

  async function submit(event) {
    event.preventDefault();
    if (ctx.busy) return;
    const typed = parseQuick(label, activeMembers(ctx.members));
    if (!typed.label) return;
    if (!free && !anchor && elementButton.current) {
      setMenu({ kind: 'element', anchor: elementButton.current });
      return;
    }
    const body = { action: 'create', label: typed.label, status: state };
    if (anchor) body.anchors = [anchor];
    if (typed.owner || owner) body.owner = typed.owner || owner;
    if (typed.priority || priority) body.priority = typed.priority || priority;
    const labels = [...(values.labels || [])];
    for (const name of typed.labels) {
      if (!labels.some((item) => item.toLocaleLowerCase(language) === name.toLocaleLowerCase(language))) labels.push(name);
    }
    if (labels.length) body.labels = labels;
    if (values.cycle) body.cycle = values.cycle;
    if (values.milestone) body.milestone = values.milestone;
    const created = await request(body);
    if (!created) return;
    if (anchor) ctx.setLastAnchor(anchor);
    setLabel('');
    input.current?.focus();
  }

  const open = (kind) => (event) => setMenu({ kind, anchor: event.currentTarget });
  let items = [];
  let choose = () => {};
  if (menu?.kind === 'status') {
    items = CREATE_STATUSES.map((value) => ({ id: value, label: statusName(value), icon: <StatusIcon status={value} />, checked: state === value }));
    choose = (item) => setState(item.id);
  } else if (menu?.kind === 'element') {
    items = [
      ...(free || anchor ? [{ id: NONE, label: t('No System element'), checked: !anchor }] : []),
      ...elements.map((item) => ({ ...item, checked: item.id === anchor })),
    ];
    choose = (item) => setAnchor(item.id === NONE ? '' : item.id);
  } else if (menu?.kind === 'assignee') {
    items = [...assignees(ctx.members, ctx.me), ''].map((value) => ({
      id: value || NONE,
      label: value || t('Unassigned'),
      icon: <Avatar name={value} members={ctx.members} size={16} />,
      checked: owner === value,
    }));
    choose = (item) => setOwner(item.id === NONE ? '' : item.id);
  } else if (menu?.kind === 'priority') {
    items = [...PRIORITIES, ''].map((value) => ({
      id: value || NONE,
      label: value ? PRIORITY_NAMES[value] : t('No priority'),
      icon: <PriorityIcon priority={value} />,
      checked: priority === value,
    }));
    choose = (item) => setPriority(item.id === NONE ? '' : item.id);
  }

  return (
    <form className="tv-add" aria-label={name || t('New task')} onSubmit={submit}
      onKeyDown={(event) => {
        if (event.key !== 'Escape') return;
        event.preventDefault();
        event.stopPropagation();
        onClose();
      }}>
      <input ref={input} autoFocus className="tv-add-title" value={label} maxLength={300}
        aria-label={t('Title of the task')} placeholder={t('What needs to be done?')}
        title={t('Words like #label, @person and !high set the labels, the assignee and the priority.')}
        onChange={(event) => setLabel(event.target.value)} />
      <div className="tv-add-row">
        <button type="button" className="tv-tool" aria-haspopup="menu" aria-label={t('Status: {name}', { name: statusName(state) })}
          onClick={open('status')}>
          <StatusIcon status={state} />
          <span>{statusName(state)}</span>
        </button>
        <button ref={elementButton} type="button" className={'tv-tool' + (anchor || free ? '' : ' wanted')} aria-haspopup="menu"
          title={free ? t('System element') : t('Choose the System element the task belongs to')}
          onClick={open('element')}>
          <MapPin size={14} aria-hidden="true" />
          <span>{element ? element.label : free ? t('No System element') : t('System element (required)')}</span>
        </button>
        <button type="button" className="tv-tool" aria-haspopup="menu" aria-label={t('Assignee: {name}', { name: owner || t('Unassigned') })}
          onClick={open('assignee')}>
          <Avatar name={owner} members={ctx.members} size={16} />
          <span>{owner || t('Unassigned')}</span>
        </button>
        <button type="button" className="tv-tool" aria-haspopup="menu"
          aria-label={t('Priority: {name}', { name: priority ? PRIORITY_NAMES[priority] : t('No priority') })}
          onClick={open('priority')}>
          <PriorityIcon priority={priority} />
          <span>{priority ? PRIORITY_NAMES[priority] : t('No priority')}</span>
        </button>
        <span className="tv-fill" />
        <button type="button" className="btn small" onClick={onClose}>{t('Close')}</button>
        <button type="submit" className="btn small primary" disabled={ctx.busy || !label.trim()}>{t('Add')}</button>
      </div>
      {menu && (
        <Menu anchor={menu.anchor} items={items} onSelect={choose} onClose={() => setMenu(null)}
          search={menu.kind === 'element' || menu.kind === 'assignee'} width={menu.kind === 'element' ? 300 : 240} />
      )}
    </form>
  );
}
