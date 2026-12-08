import React, { useEffect, useMemo, useReducer, useRef } from 'react';
import { language, t, tn } from '../i18n.mjs';
import { projectInitial } from '../ProjectSwitcher.jsx';
import { firstFocus } from '../shell/confirmDialog.mjs';
import { Chip, PageHeader } from '../shell/Page.jsx';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { activeMembers } from '../TaskFields.jsx';
import { createWaiting, cycleState, dayNumber } from './projects.mjs';
import './projects.css';

// Small parts the three project pages share: the project's square, the health of an update, the stage of a project,
// dates as a person reads them, the people who can lead a project, the one-line question before a delete, and the
// helpers of their forms (Escape, the focus, the requests on their way).

// The name of a project's stage on its about card; a stage of a newer server keeps its own word.
const STAGE_NAMES = {
  backlog: t('Backlog'),
  planned: t('Planned'),
  started: t('In progress'),
  paused: t('Paused'),
  completed: t('Completed'),
  canceled: t('Canceled'),
};
export const stageName = (status) => STAGE_NAMES[status] ?? String(status ?? '');

// The stages drawn with the task status icons of the same meaning, so one set of shapes and colours serves both.
const STAGE_ICONS = {
  backlog: 'backlog',
  planned: 'todo',
  started: 'in_progress',
  paused: 'blocked',
  completed: 'done',
  canceled: 'canceled',
};

// <StageIcon status />: decoration beside the stage's name, so it says nothing itself.
export function StageIcon({ status, size = 14 }) {
  return (
    <span className="pj-stage-icon" aria-hidden="true">
      <StatusIcon status={STAGE_ICONS[status] || 'todo'} size={size} />
    </span>
  );
}

const HEALTH_NAMES = { on_track: t('On track'), at_risk: t('At risk'), off_track: t('Off track') };
// The tone of each health: its chip and its dot (pj-health-dot) in the update form.
export const HEALTH_TONES = { on_track: 'ok', at_risk: 'warn', off_track: 'danger' };
export const healthName = (health) => HEALTH_NAMES[health] ?? String(health ?? '');

// <HealthChip health title? />: the health of a status update as a coloured pill, its dot as the chip's icon (set
// apart from the word).
export function HealthChip({ health, title }) {
  const tone = HEALTH_TONES[health] || 'neutral';
  return (
    <Chip tone={tone} title={title} icon={<span className={'pj-health-dot ' + tone} />}>
      {healthName(health)}
    </Chip>
  );
}

// A project's own colour as the server keeps it (#rrggbb), or '' when it has none (or one this page cannot use).
const COLOR = /^#[0-9a-fA-F]{6}$/;
export const projectColor = (about) => (COLOR.test(about?.color || '') ? about.color : '');

// <ProjectIcon about name size? />: the project's square: its icon (an emoji or a few letters) or the first letter
// of its name, on a tint of its colour. Decoration: the name is always written beside it.
export function ProjectIcon({ about, name, size = 'normal' }) {
  const color = projectColor(about);
  const text = about?.icon || projectInitial(name);
  // Three letters or more get a smaller type, so they fit the square.
  const long = [...text].length > 2;
  return (
    <span className={'pj-icon ' + size + (color ? ' colored' : '') + (long ? ' long' : '')}
      style={color ? { '--pj-color': color } : undefined} aria-hidden="true">
      {text}
    </span>
  );
}

const thisYear = () => new Date().getFullYear();

// A day (YYYY-MM-DD) as a person reads it: "15 Dec", with the year when it is not this year. Drawn in UTC from the
// day's own numbers, so no time zone moves it.
export function formatDay(day, { year } = {}) {
  if (!Number.isFinite(dayNumber(day))) return '';
  const [y, m, d] = day.split('-').map(Number);
  const options = { day: 'numeric', month: 'short', timeZone: 'UTC' };
  if (year ?? y !== thisYear()) options.year = 'numeric';
  return new Date(Date.UTC(y, m - 1, d)).toLocaleDateString(language, options);
}

// From one day to another: "30 Nov – 13 Dec", the year on both when either is not this year.
export function formatRange(start, end) {
  const year = Number(start?.slice(0, 4)) !== thisYear() || Number(end?.slice(0, 4)) !== thisYear();
  return formatDay(start, { year }) + ' – ' + formatDay(end, { year });
}

// <CycleTitle cycle />: "Iteration 2" and the iteration's name beside it, when it has one.
export function CycleTitle({ cycle }) {
  return (
    <>
      <b className="pj-cycle-number">{t('Iteration {number}', { number: cycle.number })}</b>
      {cycle.name && <span className="pj-cycle-name">{cycle.name}</span>}
    </>
  );
}

// Where an iteration stands on the day, in words: the days left of the current one ("Ends today" on its last day), the
// days to the start of an upcoming one, the end of a past one.
export function cycleWhen(cycle, day) {
  const state = cycleState(cycle, day);
  if (state.state === 'upcoming') return tn('Starts in {count} day', 'Starts in {count} days', state.daysUntil);
  if (state.state === 'past') return t('Ended {date}', { date: formatDay(cycle.end) });
  return state.daysLeft ? tn('{count} day left', '{count} days left', state.daysLeft) : t('Ends today');
}

// A time of the server as a person reads it, for a tooltip.
export const formatTime = (time) => {
  const date = new Date(time);
  return Number.isNaN(date.getTime()) ? '' : date.toLocaleString(language, { dateStyle: 'medium', timeStyle: 'short' });
};

// The people a project's lead is chosen from: the owner, then the members who are neither revoked nor the panel's
// own agents (the server accepts no other name).
export function leadChoices(members, me) {
  const active = activeMembers(members);
  const owner = me && !active.some((member) => member.name === me) ? [{ name: me, kind: 'human' }] : [];
  return [...owner, ...active];
}

// Focus that moves after the next render, for a part that replaces itself (an inline form, a question): later(find)
// asks for it, find() names the element once React has drawn the new state. So the focus comes back to the button
// that opened a form when the form closes.
export function useFocusLater() {
  const pending = useRef(null);
  useEffect(() => {
    const find = pending.current;
    if (!find) return;
    pending.current = null;
    find()?.focus();
  });
  return (find) => {
    pending.current = find;
  };
}

// The element under root with this data-focus key, for useFocusLater.
export const focusKey = (root, key) => root?.querySelector(`[data-focus="${CSS.escape(key)}"]`) ?? null;

// The controls the focus can fall back on.
const CONTROL = 'button:not([disabled]), input:not([disabled]):not([type="hidden"]), textarea:not([disabled]), '
  + 'select:not([disabled]), a[href], [contenteditable="true"], [tabindex]:not([tabindex="-1"])';

// Where the focus goes after a change, for useFocusLater: the first of the data-focus keys found under root, else
// root's first control, so the focus never drops to the page's body when the control it was meant for is not on the
// page (New cycle, Add milestone and Post update are hidden while their form is open). root is the section.
export function focusTarget(root, ...keys) {
  for (const key of keys) {
    const found = focusKey(root, key);
    if (found) return found;
  }
  return root?.querySelector(CONTROL) ?? null;
}

// A keydown handler for a form or a question: Escape closes that one only (onClose), unless something inside it (an
// editor's own popover) has already taken the key.
export function escapeCloses(onClose) {
  return (event) => {
    if (event.key !== 'Escape' || event.defaultPrevented) return;
    event.preventDefault();
    event.stopPropagation();
    onClose();
  };
}

// The requests of a page on their way, by key (createWaiting of src/projects/projects.mjs), redrawn as they start and
// end: waiting.has(key) makes a control busy, waiting.run(keys, request) sends a request once.
export function useWaiting() {
  const [, redraw] = useReducer((count) => count + 1, 0);
  return useMemo(() => createWaiting(redraw), []);
}

// The attributes of a control whose request is on its way: it says so, and takes no edit until the page has the
// answer. Not disabled: the focus stays on it.
export const busyProps = (busy) => (busy ? { 'aria-busy': true, 'aria-disabled': true } : {});

// The text field of a form that has just opened takes the focus: the Markdown editor appears a frame or two after
// its form (its editor is made after the first render), so this tries for a few frames. ref is the form.
export function useFocusInside(ref) {
  useEffect(() => {
    let tries = 0;
    let frame = 0;
    const attempt = () => {
      const field = ref.current?.querySelector('[contenteditable="true"], textarea, input:not([type="radio"])');
      if (field) field.focus();
      else if (tries++ < 10) frame = requestAnimationFrame(attempt);
    };
    frame = requestAnimationFrame(attempt);
    return () => cancelAnimationFrame(frame);
  }, []);
}

// <PageLoading title />: a project page before its project has arrived (or while the app switches to another).
export function PageLoading({ title }) {
  return (
    <div className="pj-page">
      <PageHeader title={title} />
      <p className="pj-loading" role="status">{t('Loading…')}</p>
    </div>
  );
}

// The keys of the question before a delete (Confirm): a held Enter (a repeated keydown, as the key that opened the
// question goes on) presses none of its buttons; Escape cancels (escapeCloses).
export function questionKeys(onCancel) {
  const escape = escapeCloses(onCancel);
  return (event) => {
    if (event.key === 'Enter' && event.repeat) {
      event.preventDefault();
      return;
    }
    escape(event);
  };
}

// <Confirm text confirm onConfirm onCancel busy? />: the question before a delete, in one line in place of the
// thing it deletes: the text, the dangerous button and Cancel. It starts on Cancel, as the app's dialog does with a
// danger question (firstFocus of src/shell/confirmDialog.mjs), so a second Enter deletes nothing, and a held one
// presses nothing (questionKeys); Enter on the dangerous button deletes. Escape cancels. busy: the delete is on its
// way, so the button says so and takes no second press (it keeps the focus it has).
export function Confirm({ text, confirm, onConfirm, onCancel, busy = false }) {
  const start = firstFocus({ danger: true });
  return (
    <div className="pj-confirm" role="group" aria-label={text} onKeyDown={questionKeys(onCancel)}>
      <span className="pj-confirm-text">{text}</span>
      <button type="button" className="btn small pj-danger" autoFocus={start === 'confirm'} {...busyProps(busy)}
        onClick={() => {
          if (!busy) onConfirm();
        }}>
        {confirm}
      </button>
      <button type="button" className="btn small" autoFocus={start === 'cancel'} onClick={onCancel}>
        {t('Cancel')}
      </button>
    </div>
  );
}
