import React, { useState } from 'react';
import {
  ArrowDownToLine,
  ArrowUpToLine,
  CircleDashed,
  Gauge,
  IterationCcw,
  PanelRightOpen,
  SignalHigh,
  SquareCheck,
  Tag,
  Trash2,
  UserRound,
  X,
} from 'lucide-react';
import { language, t, tn } from '../i18n.mjs';
import { firstFocus } from '../shell/confirmDialog.mjs';
import Menu from '../shell/Menu.jsx';
import PriorityIcon from '../shell/icons/PriorityIcon.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { Avatar } from '../TaskFields.jsx';
import { PRIORITIES, PRIORITY_NAMES, labelColor, projectLabels } from '../taskBoard.mjs';
import { estimateChoices } from './fields.mjs';
import { STATUSES, isClosed, statusName } from './status.mjs';
import { hasLabel, labelsAfter } from './taskChanges.mjs';
import { iterationChoices } from './taskWindow.mjs';
import { statusChoices } from './viewState.mjs';

// The menus of tasks on the Tasks page and the bar of changes to the selected tasks. A menu opens from the keys
// (S, A, P, L, E, I and the dot), from the menu button of a card, from the context menu of a row or a card, and from
// the bar; it acts on one task or on all the selected ones. All of them are the shared Menu (src/shell/Menu.jsx),
// whose focus goes back to where it came from when it closes.

// The id of the "none" item of a menu (no assignee, no priority, no estimate, no iteration): a menu item needs an id.
const NONE = '\u0000none';

// The kinds of menus that change a field, by the field's name; cycle is the iteration of a task.
export const MENU_NAMES = {
  status: t('Status'),
  assignee: t('Assignee'),
  priority: t('Priority'),
  labels: t('Labels'),
  estimate: t('Estimate'),
  cycle: t('Iteration'),
};

const lower = (text) => String(text).toLocaleLowerCase(language);

// A dot in the colour of a label, as its chip has.
export function LabelDot({ name }) {
  return <span className={'tlabel tv-dot c' + labelColor(name)} aria-hidden="true" />;
}

// The people a task can be assigned to: the viewer first, then the others by name.
export function assignees(members, me) {
  const names = (members || []).filter((m) => !m.revoked && !m.internal).map((m) => m.name);
  return names.sort((a, b) => (b === me) - (a === me) || a.localeCompare(b, language));
}

// The value of a field the tasks share (null when none of them has one), or undefined when their values differ.
function sharedValue(targets, field) {
  const values = new Set(targets.map((task) => task[field] || null));
  return values.size === 1 ? [...values][0] : undefined;
}

// menu: {kind, ids, anchor}; kind is status, assignee, priority, labels, estimate, cycle (the iteration) or actions
// (the dot). ctx: {tasks, byId, members, me, project, order, selected}. actions: {open, setStatus, edit, reorder,
// select, remove}; chain(kind) opens another menu at the same place (the actions menu leads to the others).
export function TaskMenu({ menu, ctx, actions, chain, onClose }) {
  const targets = menu.ids.map((id) => ctx.byId.get(id)).filter(Boolean);
  if (!targets.length) return null;
  if (menu.kind === 'labels') return <LabelsMenu anchor={menu.anchor} targets={targets} ctx={ctx} actions={actions} onClose={onClose} />;
  const one = targets.length === 1 ? targets[0] : null;
  const edit = (values) => actions.edit(targets, () => values);
  let items = [];
  let select = () => {};
  let search = false;
  let title = MENU_NAMES[menu.kind] || '';
  if (menu.kind === 'status') {
    const statuses = one ? statusChoices(one, ctx.tasks) : STATUSES.filter((status) => status !== 'review');
    items = statuses.map((status) => ({
      id: status,
      label: statusName(status),
      icon: <StatusIcon status={status} />,
      checked: one ? one.status === status : undefined,
    }));
    select = (item) => actions.setStatus(targets, item.id);
  } else if (menu.kind === 'assignee') {
    search = true;
    items = [...assignees(ctx.members, ctx.me), ''].map((name) => ({
      id: name || NONE,
      label: name || t('No assignee'),
      icon: <Avatar name={name} members={ctx.members} size={16} />,
      hint: name && name === ctx.me ? t('You') : undefined,
      checked: one ? (one.owner || '') === name : undefined,
    }));
    select = (item) => edit({ owner: item.id === NONE ? null : item.id });
  } else if (menu.kind === 'priority') {
    items = [...PRIORITIES, ''].map((priority) => ({
      id: priority || NONE,
      label: priority ? PRIORITY_NAMES[priority] : t('No priority'),
      icon: <PriorityIcon priority={priority} />,
      checked: one ? (one.priority || '') === priority : undefined,
    }));
    select = (item) => edit({ priority: item.id === NONE ? null : item.id });
  } else if (menu.kind === 'estimate') {
    // The task window's menu (estimateChoices): none first, and a value outside the usual points offered and checked.
    items = estimateChoices(one ? one.estimate : undefined).map((choice) => ({
      id: choice.value === null ? NONE : String(choice.value),
      label: choice.label,
      checked: one ? choice.checked : undefined,
    }));
    select = (item) => edit({ estimate: item.id === NONE ? null : Number(item.id) });
  } else if (menu.kind === 'cycle') {
    // The iterations the tasks can be given, as the task window offers them (iterationChoices), then none: the one
    // every task of the menu has is checked, and a completed one they keep shows checked but cannot be chosen.
    const shared = sharedValue(targets, 'cycle');
    items = [...iterationChoices(ctx.project, shared), { id: NONE, value: null, label: t('No iteration'), checked: shared === null }];
    search = items.length > 8;
    select = (item) => edit({ cycle: item.value });
  } else {
    title = one ? one.id : tn('{count} task', '{count} tasks', targets.length);
    const queued = one && ctx.order === 'rank' && !isClosed(one.status);
    items = [
      ...(one ? [{ id: 'open', label: t('Open the task'), icon: PanelRightOpen, hint: '↵' }] : []),
      { id: 'status', label: t('Status…'), icon: CircleDashed, hint: 'S' },
      { id: 'assignee', label: t('Assignee…'), icon: UserRound, hint: 'A' },
      { id: 'priority', label: t('Priority…'), icon: SignalHigh, hint: 'P' },
      { id: 'labels', label: t('Labels…'), icon: Tag, hint: 'L' },
      { id: 'estimate', label: t('Estimate…'), icon: Gauge, hint: 'E' },
      { id: 'cycle', label: t('Iteration…'), icon: IterationCcw, hint: 'I' },
      ...(targets.some((task) => task.owner !== ctx.me) && assignees(ctx.members, ctx.me).includes(ctx.me)
        ? [{ id: 'me', label: t('Assign to me'), icon: UserRound }]
        : []),
      ...(queued
        ? [
          { id: 'top', label: one.status === 'todo' ? t('First in the queue') : t('To the top'), icon: ArrowUpToLine },
          { id: 'bottom', label: t('To the bottom'), icon: ArrowDownToLine },
        ]
        : []),
      ...(one
        ? [{ id: 'select', label: ctx.selected.has(one.id) ? t('Deselect') : t('Select'), icon: SquareCheck, hint: 'X' }]
        : []),
      {
        id: 'delete',
        label: one ? t('Delete the task…') : tn('Delete {count} task…', 'Delete {count} tasks…', targets.length),
        icon: Trash2,
        danger: true,
      },
    ];
    select = (item) => {
      if (Object.hasOwn(MENU_NAMES, item.id)) chain(item.id);
      else if (item.id === 'open') actions.open(one);
      else if (item.id === 'me') edit({ owner: ctx.me });
      else if (item.id === 'top' || item.id === 'bottom') actions.reorder(one, item.id);
      else if (item.id === 'select') actions.select(one);
      else if (item.id === 'delete') actions.remove(targets);
    };
  }
  if (one && menu.kind !== 'actions') title = title + ' · ' + one.id;
  return <Menu anchor={menu.anchor} items={items} onSelect={select} onClose={onClose} search={search} title={title} />;
}

// The labels of the project, ticked when every task of the menu has them; the changes go out together when the menu
// closes, as one edit per task whose labels change (labelsAfter), each for the version of the task it was read on.
function LabelsMenu({ anchor, targets, ctx, actions, onClose }) {
  const [draft, setDraft] = useState(() => new Map());
  const names = projectLabels(ctx.tasks);
  const on = (name) => (draft.has(lower(name)) ? draft.get(lower(name)) : targets.every((task) => hasLabel(task, name)));
  const items = names.map((name) => ({ id: name, label: name, icon: <LabelDot name={name} />, checked: on(name) }));
  function close() {
    onClose();
    if (draft.size) actions.edit(targets, (task) => labelsAfter(task, draft, names));
  }
  const title = MENU_NAMES.labels + (targets.length === 1 ? ' · ' + targets[0].id : '');
  return (
    <Menu anchor={anchor} items={items} multiple search title={title} onClose={close}
      onSelect={(item) => setDraft((old) => new Map(old).set(lower(item.id), !on(item.id)))} />
  );
}

// The bar over the list or the board while tasks are selected: what to change in all of them, and a question before
// an action that cannot be taken back at once (accepting results unread, deleting): confirm is {text, label, danger,
// run, cancel}, and Escape in the bar cancels it, nothing more. The question starts on Cancel when it is a danger one
// (deleting), so a stray Enter deletes nothing, and on its button otherwise, as the app's confirmation does
// (src/shell/confirmDialog.mjs). onSelectAll, when given, ticks every task the page shows. Each button that opens a
// menu or asks a question carries data-bulk, for the focus to come back to it.
export function BulkBar({ count, busy, onMenu, onDelete, onClear, onSelectAll, confirm }) {
  const start = confirm ? firstFocus(confirm) : null;
  return (
    <div className="tv-bulk" role="toolbar" aria-label={t('Change the selected tasks')}
      onKeyDown={(event) => {
        if (!confirm || event.key !== 'Escape') return;
        event.preventDefault();
        event.stopPropagation();
        confirm.cancel();
      }}>
      <span className="tv-bulk-count">{tn('{count} selected', '{count} selected', count)}</span>
      {confirm ? (
        <>
          <span className="tv-bulk-question">{confirm.text}</span>
          <button type="button" className={'btn small ' + (confirm.danger ? 'danger' : 'primary')} disabled={busy}
            autoFocus={start === 'confirm'} onClick={confirm.run}>
            {confirm.label}
          </button>
          <button type="button" className="btn small" autoFocus={start === 'cancel'} onClick={confirm.cancel}>
            {t('Cancel')}
          </button>
        </>
      ) : (
        <>
          {Object.keys(MENU_NAMES).map((kind) => (
            <button key={kind} type="button" className="tv-tool" aria-haspopup="menu" disabled={busy}
              data-bulk={kind} onClick={(event) => onMenu(kind, event.currentTarget)}>
              {MENU_NAMES[kind]}
            </button>
          ))}
          <button type="button" className="tv-tool danger" disabled={busy} data-bulk="delete" onClick={onDelete}>
            <Trash2 size={14} aria-hidden="true" /> {t('Delete')}
          </button>
          <span className="tv-fill" />
          {onSelectAll && (
            <button type="button" className="textbtn" onClick={onSelectAll}>{t('Select all')}</button>
          )}
          <button type="button" className="tv-icon" aria-label={t('Clear the selection')} title={t('Clear the selection')}
            onClick={onClear}>
            <X size={15} aria-hidden="true" />
          </button>
        </>
      )}
    </div>
  );
}
