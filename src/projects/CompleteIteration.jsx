import React, { useEffect, useId, useMemo, useRef, useState } from 'react';
import { t } from '../i18n.mjs';
import Menu from '../shell/Menu.jsx';
import { giveFocusBack } from '../shell/focus.mjs';
import StatusIcon from '../shell/icons/StatusIcon.jsx';
import { cycleTitle } from '../tasks/fields.mjs';
import { columnsOf } from '../taskBoard.mjs';
import { closeMoves, defaultDestination, destinationChoices } from './iterations.mjs';
import { busyProps } from './parts.jsx';
import { moreRows } from './projects.mjs';
import './projects.css';

// How many unfinished tasks show before "Show more tasks", and how many more each press shows.
const ROWS_SHOWN = 100;

const pointsOf = (tasks) => tasks.reduce(
  (sum, task) => sum + (Number.isFinite(task.estimate) && task.estimate > 0 ? task.estimate : 0), 0);

// <CompleteIteration cycle cycles tasks busy refusal onComplete onClose />: the dialog that completes an iteration. It
// counts the iteration's done tasks, their points and its unfinished tasks (neither done nor canceled), asks where the
// unfinished ones go (the next iteration first, then no iteration, then the other open ones; the next one, else none,
// is chosen) and lists them, at most ROWS_SHOWN at a time, each with a destination of its own that starts at the one
// for all. onComplete(to, moves) sends the close: to the destination of all (an iteration's ID or null), moves the
// tasks sent elsewhere. A modal of its own, as the app's other questions: the focus starts on Cancel, so a second
// Enter completes nothing, and a held Enter presses nothing; Escape closes the top-most layer only (an open menu
// first, then the dialog), and the focus goes back to what opened it. busy: the close is on its way. refusal: the
// server's answer to a close it refused, read out by its buttons; the destinations chosen and the focus stay.
export default function CompleteIteration({ cycle, cycles, tasks, busy = false, refusal = '', onComplete, onClose }) {
  const ref = useRef(null);
  const cancelButton = useRef(null);
  const list = useRef(null);
  const titleId = useId();
  const toId = useId();
  const choices = useMemo(() => destinationChoices(cycles, cycle), [cycles, cycle]);
  const [to, setTo] = useState(() => defaultDestination(cycles, cycle)?.id ?? null);
  const [own, setOwn] = useState({}); // the destinations chosen per task, by its ID
  const [limit, setLimit] = useState(ROWS_SHOWN);
  const [focusRow, setFocusRow] = useState('');
  const mine = useMemo(() => (tasks || []).filter((task) => task && task.cycle === cycle.id)
    // A task from before statuses is to do, as everywhere else.
    .map((task) => (task.status ? task : { ...task, status: 'todo' })), [tasks, cycle.id]);
  // In the order of the work (columnsOf of src/taskBoard.mjs), as the Iterations page lists them.
  const unfinished = useMemo(() => Object.entries(columnsOf(mine))
    .filter(([status]) => status !== 'done' && status !== 'canceled')
    .flatMap(([, group]) => group), [mine]);
  const done = mine.filter((task) => task.status === 'done');
  const totalPoints = pointsOf(mine.filter((task) => task.status !== 'canceled'));

  useEffect(() => {
    // The element itself: React lets go of the ref before this cleanup runs.
    const dialog = ref.current;
    const opener = document.activeElement;
    dialog?.showModal();
    cancelButton.current?.focus();
    return () => {
      dialog?.close();
      giveFocusBack(opener);
    };
  }, []);
  // "Show more tasks" goes with the press: the focus moves to the first task it showed.
  useEffect(() => {
    if (!focusRow) return;
    setFocusRow('');
    list.current?.querySelector(`[data-task-id="${CSS.escape(focusRow)}"] button`)?.focus();
  }, [focusRow]);

  const nameOf = (id) => {
    if (id === null) return t('No iteration');
    const found = (cycles || []).find((other) => other?.id === id);
    return found ? cycleTitle(found) : t('(deleted)');
  };
  const shown = unfinished.slice(0, limit);
  return (
    <dialog ref={ref} className="pj-complete" aria-labelledby={titleId}
      onCancel={(event) => {
        event.preventDefault();
        onClose();
      }}
      onKeyDown={(event) => {
        if (event.key === 'Enter' && event.repeat) event.preventDefault();
      }}>
      <form method="dialog" onSubmit={(event) => {
        event.preventDefault();
        if (!busy) onComplete(to, closeMoves(to, own, unfinished.map((task) => task.id)));
      }}>
        <h3 id={titleId} className="pj-complete-title">{t('Complete {name}', { name: cycleTitle(cycle) })}</h3>
        <dl className="pj-complete-stats">
          <div><dt>{t('Tasks done')}</dt><dd>{done.length}</dd></div>
          {totalPoints > 0 && (
            <div>
              <dt>{t('Points')}</dt>
              <dd>{t('{done} of {total}', { done: pointsOf(done), total: totalPoints })}</dd>
            </div>
          )}
          <div><dt>{t('Unfinished')}</dt><dd>{unfinished.length}</dd></div>
        </dl>
        {unfinished.length ? (
          <>
            <div className="pj-complete-to">
              <span id={toId}>{t('Move the unfinished tasks to')}</span>
              <Destination choices={choices} value={to} nameOf={nameOf} labelledBy={toId} className="pj-prop"
                title={t('Move the unfinished tasks to')} onChange={setTo} />
            </div>
            <ul className="pj-complete-tasks" aria-label={t('Unfinished')} ref={list}>
              {shown.map((task) => {
                const place = task.id in own ? own[task.id] : to;
                return (
                  <li key={task.id} className="pj-complete-task" data-task-id={task.id}>
                    <span className="pj-stage-icon" aria-hidden="true">
                      <StatusIcon status={task.status} size={13} />
                    </span>
                    <code className="pj-complete-id">{task.id}</code>
                    <span className="pj-complete-label">{task.label}</span>
                    <Destination choices={choices} value={place} nameOf={nameOf} className="pj-prop pj-complete-place"
                      label={t('Where {id} goes: {place}', { id: task.id, place: nameOf(place) })}
                      onChange={(chosen) => setOwn((old) => ({ ...old, [task.id]: chosen }))} />
                  </li>
                );
              })}
            </ul>
            {shown.length < unfinished.length && (
              <button type="button" className="pj-more"
                onClick={() => {
                  setLimit(moreRows(shown.length, unfinished.length, ROWS_SHOWN));
                  setFocusRow(unfinished[shown.length].id);
                }}>
                {t('Show more tasks ({count})', { count: unfinished.length - shown.length })}
              </button>
            )}
          </>
        ) : (
          <p className="pj-muted">{t('Every task of this iteration is finished.')}</p>
        )}
        {refusal && <p className="pj-problem" role="alert">{refusal}</p>}
        <div className="form-actions">
          <button type="submit" className="btn primary" {...busyProps(busy)}>{t('Complete iteration')}</button>
          <button ref={cancelButton} type="button" className="btn" onClick={onClose}>{t('Cancel')}</button>
        </div>
      </form>
    </dialog>
  );
}

// A destination: the button that shows it and opens the menu of the destinations (Menu of src/shell/Menu.jsx, which
// sits in this dialog, keeps its keys and gives the focus back to the button). value is an iteration's ID or null for
// no iteration. Named by labelledBy (the IDs of its label, then its own text) or by label.
function Destination({ choices, value, nameOf, labelledBy, label, title, className, onChange }) {
  const [anchor, setAnchor] = useState(null);
  const textId = useId();
  const items = choices.map((choice) => ({
    id: choice ? choice.id : '',
    label: choice ? cycleTitle(choice) : t('No iteration'),
    checked: (choice ? choice.id : null) === value,
  }));
  const name = labelledBy ? { 'aria-labelledby': labelledBy + ' ' + textId } : { 'aria-label': label };
  return (
    <>
      <button type="button" className={className} aria-haspopup="menu" aria-expanded={Boolean(anchor)} {...name}
        onClick={(event) => setAnchor(anchor ? null : event.currentTarget)}>
        <span className="pj-prop-text" id={textId}>{nameOf(value)}</span>
      </button>
      <Menu anchor={anchor} items={items} title={title} onClose={() => setAnchor(null)}
        onSelect={(item) => onChange(item.id || null)} />
    </>
  );
}
