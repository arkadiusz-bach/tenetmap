import React, { useId, useRef, useState } from 'react';
import { ChevronDown, RotateCcw, X } from 'lucide-react';
import { language, t, tn } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import PriorityIcon from '../shell/icons/PriorityIcon.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { PRIORITIES, PRIORITY_NAMES } from '../taskBoard.mjs';
import { Avatar, activeMembers } from '../TaskFields.jsx';
import InlineEditor from './InlineEditor.jsx';
import { moveAllowed, statusName } from './status.mjs';
import TaskPicker from './TaskPicker.jsx';
import { cancelInfo, estimateChoices, planChoices, reopenTarget, statusChoices } from './taskWindow.mjs';
import './taskWindow.css';

// The parts of the task window (src/TaskPanel.jsx) built on the app's Menu: the status, the cancel form, the strip of
// a closed task, and the menus of the priority, the estimate, the cycle and the milestone.

const when = (time) => (time ? new Date(time).toLocaleString(language, { dateStyle: 'medium', timeStyle: 'short' }) : '');
// An icon in a menu item: hidden from screen readers, which read the item's label.
const menuIcon = (node) => (
  <span className="tw-menu-icon" aria-hidden="true">
    {node}
  </span>
);
const KIND_HINTS = { accept: () => t('Accept the result'), changes: () => t('Request changes') };

// <StatusMenu task tasks busy onChoose />: the status as a button with its icon. It opens a Menu of exactly the
// statuses the owner may move the task to (statusChoices: the mirror of team.MoveTask), each with its icon and the
// current one checked; onChoose({status, kind}) runs for another one. kind tells the window what to do: move or
// reopen at once, open the cancel form, accept the result, or ask for the changes. buttonRef (a ref) gets the button,
// for a form the menu opens to give the focus back to.
export function StatusMenu({ task, tasks, busy, onChoose, buttonRef }) {
  const [open, setOpen] = useState(false);
  const button = useRef(null);
  const keep = (node) => {
    button.current = node;
    if (buttonRef) buttonRef.current = node;
  };
  const items = open
    ? statusChoices(task, tasks).map((choice) => ({
        id: choice.status,
        label: statusName(choice.status),
        icon: menuIcon(<StatusIcon status={choice.status} />),
        hint: KIND_HINTS[choice.kind]?.(),
        checked: choice.current,
        choice,
      }))
    : [];
  return (
    <>
      <button ref={keep} type="button" className={'tw-status ' + task.status} aria-disabled={busy || undefined}
        aria-haspopup="menu" aria-expanded={open} title={t('Change the status')}
        onClick={() => setOpen((value) => !value && !busy)}>
        <StatusIcon status={task.status} />
        <span className="tw-status-name">{statusName(task.status)}</span>
        <ChevronDown size={12} aria-hidden="true" />
      </button>
      {open && (
        <Menu anchor={button.current} items={items} title={t('Move to')} width={230}
          onSelect={(item) => {
            if (!item.choice.current) onChoose(item.choice);
          }}
          onClose={() => setOpen(false)} />
      )}
    </>
  );
}

// One task named in a form or a strip: its status icon, ID and title; a task that is gone keeps its ID.
function TaskName({ id, task }) {
  return (
    <>
      {task ? <StatusIcon status={task.status} /> : null}
      <span className="tw-task-id">{id}</span>
      <span className="tw-task-title">{task ? task.label || task.id : t('(deleted)')}</span>
    </>
  );
}

// <CancelForm task tasks busy onSubmit onClose returnTo />: the small form a move to Canceled opens under the status:
// an optional reason and an optional original the task duplicates, picked with a TaskPicker over the project's
// other tasks (the task itself is never offered; an original that is gone by the time of sending is refused here,
// with moveAllowed's reason). onSubmit({reason, duplicateOf}) resolves to the server's answer, nothing after a
// refusal (the window shows the server's message and the form keeps what was typed). Escape closes the form only,
// after a question when a reason or an original is chosen.
export function CancelForm({ task, tasks, busy, onSubmit, onClose, returnTo }) {
  const [reason, setReason] = useState('');
  const [original, setOriginal] = useState('');
  const [picking, setPicking] = useState(false);
  const [problem, setProblem] = useState('');
  const pickButton = useRef(null);
  const id = useId();
  const picked = original ? tasks.find((item) => item.id === original) || null : null;

  async function submit(event) {
    event?.preventDefault();
    if (busy) return;
    const check = moveAllowed(task, 'canceled', { tasks, duplicateOf: original || undefined });
    if (!check.ok) {
      setProblem(check.reason);
      return;
    }
    setProblem('');
    const saved = await onSubmit({ reason: reason.trim(), duplicateOf: original });
    if (saved) onClose();
  }

  return (
    <InlineEditor className="tw-cancel" onCancel={onClose} returnTo={returnTo} dirty={reason.trim() !== '' || original !== ''}>
      <form onSubmit={submit} aria-label={t('Cancel the task')}>
        <textarea className="tw-cancel-reason" rows={2} value={reason}
          aria-label={t('Reason (optional)')} placeholder={t('Why it will not be done (optional)')}
          onChange={(event) => setReason(event.target.value)}
          onKeyDown={(event) => {
            if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') submit(event);
          }} />
        <div className="tw-cancel-row">
          <span className="tw-cancel-label" id={id + 'label'}>{t('Duplicate of')}</span>
          <button ref={pickButton} type="button" className={'tw-pick' + (original ? '' : ' empty')}
            aria-haspopup="menu" aria-expanded={picking} aria-labelledby={id + 'label ' + id + 'value'}
            onClick={() => setPicking((open) => !open)}>
            <span id={id + 'value'} className="tw-pick-value">
              {original ? <TaskName id={original} task={picked} /> : t('Not a duplicate')}
            </span>
            <ChevronDown size={12} aria-hidden="true" />
          </button>
          {original && (
            <button type="button" className="tw-icon-btn" aria-label={t('Not a duplicate')} title={t('Not a duplicate')}
              onClick={() => {
                setOriginal('');
                setProblem('');
                pickButton.current?.focus();
              }}>
              <X size={13} aria-hidden="true" />
            </button>
          )}
        </div>
        {picking && (
          <TaskPicker anchor={pickButton.current} tasks={tasks} exclude={[task.id]} title={t('Duplicate of')}
            onPick={(other) => {
              setOriginal(other.id);
              setProblem('');
            }}
            onClose={() => setPicking(false)} />
        )}
        {problem && <p className="tw-problem" role="alert">{problem}</p>}
        <div className="tw-form-actions">
          <button type="submit" className="btn small danger" aria-disabled={busy || undefined}>{t('Cancel the task')}</button>
          <button type="button" className="btn small" onClick={onClose}>{t('Keep the task')}</button>
        </div>
      </form>
    </InlineEditor>
  );
}

// <CloseForm busy onSubmit onClose returnTo />: the owner closes an open task with a result of their own (work done
// outside MCP, or by an agent that no longer runs): the result is required and goes to the task's result
// (team.CloseTask). onSubmit gets the result and answers whether the server took it.
export function CloseForm({ busy, onSubmit, onClose, returnTo }) {
  const [result, setResult] = useState('');
  const [problem, setProblem] = useState('');

  async function submit(event) {
    event?.preventDefault();
    if (busy) return;
    const text = result.trim();
    if (!text) {
      setProblem(t('Write the result the task closes with.'));
      return;
    }
    setProblem('');
    const saved = await onSubmit(text);
    if (saved) onClose();
  }

  return (
    <InlineEditor className="tw-cancel tw-close" onCancel={onClose} returnTo={returnTo} dirty={result.trim() !== ''}>
      <form onSubmit={submit} aria-label={t('Close with a result')}>
        <textarea className="tw-cancel-reason" rows={3} value={result} autoFocus
          aria-label={t('Result')} placeholder={t('What was done, and where (commits, links)')}
          onChange={(event) => setResult(event.target.value)}
          onKeyDown={(event) => {
            if ((event.ctrlKey || event.metaKey) && event.key === 'Enter') submit(event);
          }} />
        {problem && <p className="tw-problem" role="alert">{problem}</p>}
        <div className="tw-form-actions">
          <button type="submit" className="btn small primary" aria-disabled={busy || undefined}>{t('Close with a result')}</button>
          <button type="button" className="btn small" onClick={onClose}>{t('Keep the task open')}</button>
        </div>
      </form>
    </InlineEditor>
  );
}

// <ClosedBanner task tasks history busy onReopen onOpenTask />: the strip above the title of a closed task. A canceled
// one says who canceled it and when, the original it duplicates (it opens) and the reason; a done one who accepted
// it and when. Reopen moves the task back: a canceled one to where it was before the cancel when it may go there,
// else To do (reopenTarget). Nothing for an open task; without onReopen the strip only shows.
export function ClosedBanner({ task, tasks, history, busy, onReopen, onOpenTask }) {
  const target = reopenTarget(task, history, tasks);
  if (!target) return null;
  const info = cancelInfo(task, history);
  const by = info ? info.by : task.accepted_by;
  const at = info ? info.at : task.accepted_at;
  const original = info?.duplicateOf ? tasks.find((item) => item.id === info.duplicateOf) || null : null;
  return (
    <div className={'tw-closed ' + task.status}>
      <StatusIcon status={task.status} size={16} />
      <div className="tw-closed-text">
        <p>
          {by
            ? info ? t('Canceled by {name}', { name: by })
              : task.closed_by_owner ? t('Closed with a result by {name}', { name: by }) : t('Accepted by {name}', { name: by })
            : statusName(task.status)}
          {at && <span className="tw-closed-when"> · {when(at)}</span>}
        </p>
        {info?.duplicateOf && (
          <p>
            {t('Duplicate of')}{' '}
            <button type="button" className="tw-task-link" disabled={!original} onClick={() => original && onOpenTask?.(original)}>
              <TaskName id={info.duplicateOf} task={original} />
            </button>
          </p>
        )}
        {info?.reason && <p className="tw-closed-reason">{info.reason}</p>}
      </div>
      {onReopen && (
        <button type="button" className="btn small" aria-disabled={busy || undefined}
          title={t('Moves the task to {status}.', { status: statusName(target) })} onClick={() => !busy && onReopen(target)}>
          <RotateCcw size={13} aria-hidden="true" /> {t('Reopen')}
        </button>
      )}
    </div>
  );
}

// <PropertyMenu label icon text empty? choices onSelect? busy />: one property of the window as a button that shows
// its value and opens a Menu of its choices (choices() gives the items, built only while the menu is open; a long
// list gets a search). Without onSelect only the value shows.
export function PropertyMenu({ label, icon, text, empty = false, choices, onSelect, busy }) {
  const [open, setOpen] = useState(false);
  const button = useRef(null);
  if (!onSelect) {
    return (
      <span className={'tw-prop-text' + (empty ? ' empty' : '')}>
        {icon}
        <span className="tw-prop-value">{text}</span>
      </span>
    );
  }
  const items = open ? choices() : [];
  return (
    <>
      <button ref={button} type="button" className={'tw-prop-btn' + (empty ? ' empty' : '')} aria-disabled={busy || undefined}
        aria-haspopup="menu" aria-expanded={open} aria-label={label + ': ' + text}
        onClick={() => setOpen((value) => !value && !busy)}>
        {icon}
        <span className="tw-prop-value">{text}</span>
      </button>
      {open && (
        <Menu anchor={button.current} items={items} title={label} search={items.length > 8}
          onSelect={(item) => {
            if (!item.checked) onSelect(item.value);
          }}
          onClose={() => setOpen(false)} />
      )}
    </>
  );
}

// <PriorityMenu value busy onChange? />: No priority, then Urgent to Low, each with its icon.
export function PriorityMenu({ value, busy, onChange }) {
  const choices = () => [
    { id: 'none', value: null, label: t('No priority'), icon: menuIcon(<PriorityIcon priority="" />), checked: !value },
    ...PRIORITIES.map((priority) => ({
      id: priority,
      value: priority,
      label: PRIORITY_NAMES[priority],
      icon: menuIcon(<PriorityIcon priority={priority} />),
      checked: value === priority,
    })),
  ];
  return (
    <PropertyMenu label={t('Priority')} icon={menuIcon(<PriorityIcon priority={value || ''} />)}
      text={value ? PRIORITY_NAMES[value] || value : t('No priority')} empty={!value} choices={choices}
      onSelect={onChange} busy={busy} />
  );
}

// <MemberMenu label value members kind? none noneAvatar? busy onChange? />: a person of the task as a menu with
// avatars. none (its text) comes first, with the avatar of noneAvatar when no one set means someone (else it shows
// muted); then the members who may take the part (not revoked, not internal: activeMembers; kind 'human' leaves the
// agents out), an agent marked as one; a person the list no longer has stays checked under their name.
function MemberMenu({ label, value, members, kind = null, none, noneAvatar = '', busy, onChange }) {
  const choices = () => {
    const list = activeMembers(members).filter((member) => !kind || member.kind === kind);
    const items = [
      { id: '', value: null, label: none, icon: menuIcon(<Avatar name={noneAvatar} members={members} size={14} />), checked: !value },
      ...list.map((member) => ({
        id: 'm:' + member.name,
        value: member.name,
        label: member.name,
        hint: member.kind === 'agent' ? t('agent') : undefined,
        icon: menuIcon(<Avatar name={member.name} members={members} size={14} />),
        checked: member.name === value,
      })),
    ];
    if (value && !list.some((member) => member.name === value)) {
      items.push({ id: 'm:' + value, value, label: value, checked: true, icon: menuIcon(<Avatar name={value} members={members} size={14} />) });
    }
    return items;
  };
  return (
    <PropertyMenu label={label} icon={<Avatar name={value || noneAvatar} members={members} size={18} />}
      text={value || none} empty={!value && !noneAvatar} choices={choices} onSelect={onChange} busy={busy} />
  );
}

// <AssigneeMenu value members busy onChange? />: Unassigned, then the members who may own a task.
export function AssigneeMenu({ value, members, busy, onChange }) {
  return (
    <MemberMenu label={t('Assignee')} value={value} members={members} none={t('Unassigned')} busy={busy}
      onChange={onChange} />
  );
}

// <ReviewerMenu value members me busy onChange? />: who accepts the result: the owner of the project (me, with their
// avatar) when no one is set, else a person; agents do not accept results.
export function ReviewerMenu({ value, members, me, busy, onChange }) {
  return (
    <MemberMenu label={t('Accepts the result')} value={value} members={members} kind="human"
      none={t('The owner of the project')} noneAvatar={me || ''} busy={busy} onChange={onChange} />
  );
}

// <EstimateMenu value busy onChange? />: none, then 1, 2, 3, 5, 8, 13 and 21 points; another stored number shows as it is.
export function EstimateMenu({ value, busy, onChange }) {
  const has = typeof value === 'number';
  return (
    <PropertyMenu label={t('Estimate')} text={has ? tn('{count} point', '{count} points', value) : t('No estimate')}
      empty={!has} choices={() => estimateChoices(value)} onSelect={onChange} busy={busy} />
  );
}

// <PlanMenu project field value busy onChange? />: the project's iterations (field 'cycle') or milestones
// ('milestone'), with none first; a value the project no longer has shows as "(deleted)".
export function PlanMenu({ project, field, value, busy, onChange }) {
  const cycle = field === 'cycle';
  const current = planChoices(project, field, value).find((choice) => choice.checked);
  return (
    <PropertyMenu label={cycle ? t('Iteration') : t('Milestone')} text={current.label} empty={!value}
      choices={() => planChoices(project, field, value)} onSelect={onChange} busy={busy} />
  );
}
