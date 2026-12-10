import React, { useEffect, useMemo, useRef, useState } from 'react';
import { AlertCircle, MapPin, Plus } from 'lucide-react';
import { language, t } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import PriorityIcon from '../shell/icons/PriorityIcon.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { Avatar, LabelsInput, SearchPicker, activeMembers, elementOptions } from '../TaskFields.jsx';
import { PRIORITIES, PRIORITY_NAMES, parseQuick, projectLabels } from '../taskBoard.mjs';
import { boardOptions, optionValues } from './projectOptions.mjs';
import { statusName } from './status.mjs';
import { assignees } from './TaskMenus.jsx';
import { CREATE_STATUSES } from './viewState.mjs';
import './newTaskModal.css';

const NONE = '\u0000none';
const EMPTY = [];
const LAST_ANCHOR_PREFIX = 'tenetmap.lastAnchor.';

function readLastAnchor(pid) {
  try {
    return pid ? sessionStorage.getItem(LAST_ANCHOR_PREFIX + pid) || '' : '';
  } catch {
    return '';
  }
}

function saveLastAnchor(pid, anchor) {
  try {
    if (pid && anchor) sessionStorage.setItem(LAST_ANCHOR_PREFIX + pid, anchor);
  } catch {
    // ignore storage failures
  }
}

// Modal form for creating a new task from anywhere in the app (sidebar New task button, C shortcut, command menu,
// or any + button on the Tasks page). Supports quick tokens (#label, @person, !high) in the title as well as full
// fields, and explains / lets the user resolve the project's "Tasks need a place on the map" requirement inline.
export default function NewTaskModal({
  project,
  members = EMPTY,
  me = '',
  busy = false,
  status: initialStatus = 'todo',
  values = {},
  request,
  teamRequest,
  onClose,
  onCreated,
}) {
  const nodes = project?.nodes || EMPTY;
  const edges = project?.edges || EMPTY;
  const elements = useMemo(() => elementOptions(nodes, edges), [nodes, edges]);
  const elementIds = useMemo(() => new Set(elements.map((item) => item.id)), [elements]);
  const labelSuggestions = useMemo(() => projectLabels(project?.tasks || EMPTY), [project?.tasks]);
  const free = project?.board?.free_tasks === true;

  const [label, setLabel] = useState('');
  const [description, setDescription] = useState('');
  const [state, setState] = useState(CREATE_STATUSES.includes(initialStatus) ? initialStatus : 'todo');
  const [anchors, setAnchors] = useState(() => {
    const remembered = readLastAnchor(project?.id);
    return remembered && elementIds.has(remembered) ? [remembered] : [];
  });
  const [owner, setOwner] = useState(() =>
    values.owner && assignees(members, me).includes(values.owner) ? values.owner : '',
  );
  const [priority, setPriority] = useState(values.priority || '');
  const [labels, setLabels] = useState(() => [...(values.labels || [])]);
  const [createMore, setCreateMore] = useState(false);
  const [needAnchor, setNeedAnchor] = useState(false);
  const [allowingFree, setAllowingFree] = useState(false);
  const [menu, setMenu] = useState(null);

  const titleRef = useRef(null);
  const anchorsRef = useRef(null);

  useEffect(() => {
    if (free || anchors.length > 0) setNeedAnchor(false);
  }, [free, anchors.length]);

  async function allowFreeTasks() {
    if (!teamRequest || !project?.id || allowingFree || busy) return;
    setAllowingFree(true);
    try {
      const next = optionValues({ ...boardOptions(project), free_tasks: true });
      await teamRequest('/api/project/meta', { action: 'options', project_id: project.id, values: next });
      setNeedAnchor(false);
    } finally {
      setAllowingFree(false);
    }
  }

  async function submit(event) {
    event?.preventDefault?.();
    if (busy || allowingFree) return;
    const typed = parseQuick(label, activeMembers(members));
    if (!typed.label) {
      titleRef.current?.focus();
      return;
    }
    if (!free && anchors.length === 0) {
      setNeedAnchor(true);
      anchorsRef.current?.querySelector('input')?.focus();
      return;
    }
    const body = { action: 'create', label: typed.label, status: state };
    if (description.trim()) body.description = description.trim();
    if (anchors.length) body.anchors = anchors;
    if (typed.owner || owner) body.owner = typed.owner || owner;
    if (typed.priority || priority) body.priority = typed.priority || priority;
    const mergedLabels = [...labels];
    for (const item of typed.labels) {
      if (!mergedLabels.some((existing) => existing.toLocaleLowerCase(language) === item.toLocaleLowerCase(language))) {
        mergedLabels.push(item);
      }
    }
    if (mergedLabels.length) body.labels = mergedLabels;
    if (values.cycle) body.cycle = values.cycle;
    if (values.milestone) body.milestone = values.milestone;

    const created = await request(body);
    if (!created) return;
    if (anchors[0]) saveLastAnchor(project?.id, anchors[0]);
    onCreated?.(created);
    if (createMore) {
      setLabel('');
      setDescription('');
      setNeedAnchor(false);
      titleRef.current?.focus();
    } else {
      onClose?.();
    }
  }

  const openMenu = (kind) => (event) => setMenu({ kind, anchor: event.currentTarget });
  let menuItems = [];
  let chooseMenu = () => {};
  if (menu?.kind === 'status') {
    menuItems = CREATE_STATUSES.map((value) => ({
      id: value,
      label: statusName(value),
      icon: <StatusIcon status={value} />,
      checked: state === value,
    }));
    chooseMenu = (item) => setState(item.id);
  } else if (menu?.kind === 'assignee') {
    menuItems = [...assignees(members, me), ''].map((value) => ({
      id: value || NONE,
      label: value || t('Unassigned'),
      icon: <Avatar name={value} members={members} size={16} />,
      checked: owner === value,
    }));
    chooseMenu = (item) => setOwner(item.id === NONE ? '' : item.id);
  } else if (menu?.kind === 'priority') {
    menuItems = [...PRIORITIES, ''].map((value) => ({
      id: value || NONE,
      label: value ? PRIORITY_NAMES[value] : t('No priority'),
      icon: <PriorityIcon priority={value} />,
      checked: priority === value,
    }));
    chooseMenu = (item) => setPriority(item.id === NONE ? '' : item.id);
  }

  const missingRequiredAnchor = !free && anchors.length === 0;

  return (
    <form
      className="nt-form"
      aria-label={t('New task')}
      onSubmit={submit}
      onKeyDown={(event) => {
        if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') {
          event.preventDefault();
          submit();
        }
      }}
    >
      <div className="nt-main">
        <input
          ref={titleRef}
          autoFocus
          className="nt-title"
          value={label}
          maxLength={300}
          aria-label={t('Title of the task')}
          placeholder={t('What needs to be done?')}
          title={t('Words like #label, @person and !high set the labels, the assignee and the priority.')}
          onChange={(event) => setLabel(event.target.value)}
        />
        <textarea
          className="nt-desc"
          rows={3}
          value={description}
          aria-label={t('Description')}
          placeholder={t('What to do. Agents read it before they start.')}
          onChange={(event) => setDescription(event.target.value)}
        />
      </div>

      <div className="nt-props">
        <button
          type="button"
          className="nt-tool"
          aria-haspopup="menu"
          aria-label={t('Status: {name}', { name: statusName(state) })}
          onClick={openMenu('status')}
        >
          <StatusIcon status={state} />
          <span>{statusName(state)}</span>
        </button>
        <button
          type="button"
          className="nt-tool"
          aria-haspopup="menu"
          aria-label={t('Assignee: {name}', { name: owner || t('Unassigned') })}
          onClick={openMenu('assignee')}
        >
          <Avatar name={owner} members={members} size={16} />
          <span>{owner || t('Unassigned')}</span>
        </button>
        <button
          type="button"
          className="nt-tool"
          aria-haspopup="menu"
          aria-label={t('Priority: {name}', { name: priority ? PRIORITY_NAMES[priority] : t('No priority') })}
          onClick={openMenu('priority')}
        >
          <PriorityIcon priority={priority} />
          <span>{priority ? PRIORITY_NAMES[priority] : t('No priority')}</span>
        </button>
      </div>

      <div ref={anchorsRef} className={'nt-field' + (needAnchor ? ' nt-field-problem' : '')}>
        <div className="nt-field-head">
          <span className="nt-field-label">
            <MapPin size={13} aria-hidden="true" />
            <span>{t('System elements')}</span>
          </span>
          {!free && <span className="nt-required">{t('Required')}</span>}
        </div>
        {elements.length > 0 && (
          <SearchPicker
            options={elements}
            value={anchors}
            onChange={(next) => {
              setAnchors(next);
              if (next.length) setNeedAnchor(false);
            }}
            label={t('System elements')}
            placeholder={t('Find a step or an arrow')}
          />
        )}
        {missingRequiredAnchor && (
          <div className={'nt-anchor-note' + (needAnchor ? ' problem' : '')} role={needAnchor ? 'alert' : undefined}>
            <AlertCircle size={14} aria-hidden="true" />
            <div className="nt-anchor-note-body">
              <span>
                {elements.length > 0
                  ? t('This project requires a System element for each task. Choose one above, or allow tasks without a System element.')
                  : t('This project has no System elements yet, and tasks require one. Allow tasks without a System element to create this task.')}
              </span>
              {teamRequest && (
                <button
                  type="button"
                  className="textbtn nt-allow-free"
                  disabled={allowingFree || busy}
                  onClick={allowFreeTasks}
                >
                  {allowingFree ? t('Saving…') : t('Allow tasks without a System element')}
                </button>
              )}
            </div>
          </div>
        )}
      </div>

      <div className="nt-field">
        <span className="nt-field-label">{t('Labels')}</span>
        <LabelsInput value={labels} onChange={setLabels} suggestions={labelSuggestions} disabled={busy} />
      </div>

      <footer className="nt-footer">
        <label className="nt-more">
          <input type="checkbox" checked={createMore} onChange={(event) => setCreateMore(event.target.checked)} />
          <span>{t('Create another')}</span>
        </label>
        <div className="nt-actions">
          <button type="button" className="btn" onClick={onClose}>{t('Cancel')}</button>
          <button type="submit" className="btn primary" disabled={busy || allowingFree || !label.trim()}>
            <Plus size={15} aria-hidden="true" /> {t('Create task')}
          </button>
        </div>
      </footer>

      {menu && (
        <Menu
          anchor={menu.anchor}
          items={menuItems}
          onSelect={chooseMenu}
          onClose={() => setMenu(null)}
          search={menu.kind === 'assignee'}
          width={240}
        />
      )}
    </form>
  );
}
