import React, { useEffect, useMemo, useRef } from 'react';
import { CalendarPlus } from 'lucide-react';
import { language, t } from '../i18n.mjs';
import { ProjectIcon, formatDay, formatRange, projectColor } from './parts.jsx';
import { hasDates, isDay, pointOf, projectProgress, spanOf, timelineScale } from './projects.mjs';
import './projects.css';

const share = (fraction) => (fraction * 100).toFixed(4) + '%';

// The milestones of a project drawn on its row: every dated one of the project open in the app (its document is at
// hand), the next one of any other (the workspace list names only that).
function milestonesOf(item, current) {
  const own = current && item.id === current.id ? current.milestones || [] : [item.next_milestone].filter(Boolean);
  return own
    .map((milestone) => ({ id: milestone.id, name: milestone.name, day: milestone.target }))
    .filter((milestone) => isDay(milestone.day));
}

// The name of a month on the scale: its short name, with the year for January and for the first month.
function monthName({ year, month }, first) {
  const options = { month: 'short', timeZone: 'UTC' };
  if (first || month === 1) options.year = 'numeric';
  return new Date(Date.UTC(year, month - 1, 1)).toLocaleDateString(language, options);
}

// <Timeline items day current openProject />: the projects of the workspace list (items, in the order given) on a
// month scale: a bar from each one's start to its target date, filled as far as its tasks are done, its milestones as
// marks, and a line for today. The scale is as wide as its months need (a few years around today at most: a bar that
// runs past an edge is cut there and drawn open on that side), and scrolls sideways inside its own area with the
// names staying in view; it opens scrolled to today. A project without both dates is listed under it with a button
// that opens its overview at the date it lacks. current is the project document the app has open (for its
// milestones).
export default function Timeline({ items, day, current, openProject }) {
  const rows = useMemo(() => items.filter(hasDates).map((item) => {
    const milestones = milestonesOf(item, current);
    const marks = milestones.map((milestone) => milestone.day);
    return { item, start: item.about.start, target: item.about.target, milestones, marks };
  }), [items, current]);
  const undated = items.filter((item) => !hasDates(item));
  const scale = useMemo(() => timelineScale(rows, day), [rows, day]);
  const scroller = useRef(null);

  // Today a third of the way into the visible part of the scale, whenever the scale changes its months.
  useEffect(() => {
    const box = scroller.current;
    if (!box) return;
    const label = box.querySelector('.pj-tl-label')?.offsetWidth || 0;
    const track = box.scrollWidth - label;
    const visible = box.clientWidth - label;
    box.scrollLeft = Math.max(0, scale.today * track - visible / 3);
  }, [scale.start, scale.end]);

  return (
    <div className="pj-tl">
      {/* In the tab order, so the arrow keys scroll it sideways too. */}
      <div className="pj-tl-scroll" ref={scroller} tabIndex={0} role="region" aria-label={t('Timeline')}>
        <div className="pj-tl-inner" style={{ '--pj-months': scale.months.length }}>
          <div className="pj-tl-row pj-tl-head" aria-hidden="true">
            <div className="pj-tl-label" />
            <div className="pj-tl-track">
              {scale.months.map((month, index) => (
                <span key={month.year * 12 + month.month} className="pj-tl-month"
                  style={{ left: share(month.offset), width: share(month.width) }}>
                  {monthName(month, index === 0)}
                </span>
              ))}
            </div>
          </div>
          <div className="pj-tl-lines" aria-hidden="true">
            {scale.months.slice(1).map((month) => (
              <span key={month.year * 12 + month.month} className="pj-tl-line" style={{ left: share(month.offset) }} />
            ))}
            <span className="pj-tl-today" style={{ left: share(scale.today) }} />
          </div>
          {rows.map((row) => <TimelineRow key={row.item.id} row={row} scale={scale} openProject={openProject} />)}
          {!rows.length && (
            <p className="pj-empty-line">{t('No project has both a start and a target date yet.')}</p>
          )}
        </div>
      </div>
      {undated.length > 0 && (
        <div className="pj-tl-undated">
          <span>{t('Without dates:')}</span>
          {undated.map((item) => (
            <span key={item.id} className="pj-tl-undated-item">
              <ProjectIcon about={item.about} name={item.name} size="small" />
              <span>{item.name}</span>
              <button type="button" className="btn small" aria-label={t('Set the dates of {name}', { name: item.name })}
                onClick={() => openProject(item.id, 'overview', { edit: 'dates' })}>
                <CalendarPlus size={13} aria-hidden="true" /> {t('Set dates')}
              </button>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}

// One project on the scale. Its name is the button (named with its dates for a screen reader); the bar opens the same
// overview for a mouse, and the marks name their milestone in a tooltip. A milestone off the scale has no mark.
function TimelineRow({ row, scale, openProject }) {
  const { item } = row;
  const bar = spanOf(scale, row.start, row.target);
  const progress = projectProgress(item);
  const color = projectColor(item.about) || undefined;
  const dates = formatRange(row.start, row.target);
  const marks = row.milestones.filter((milestone) => milestone.day >= scale.start && milestone.day <= scale.end);
  return (
    <div className="pj-tl-row">
      <div className="pj-tl-label">
        <ProjectIcon about={item.about} name={item.name} size="small" />
        <button type="button" className="pj-link" aria-label={item.name + ', ' + dates} title={dates}
          onClick={() => openProject(item.id)}>
          {item.name}
        </button>
      </div>
      <div className="pj-tl-track">
        <button type="button" data-bar-id={item.id} tabIndex={-1} aria-hidden="true" title={item.name + ' · ' + dates}
          className={'pj-tl-bar' + (bar.cutStart ? ' cut-start' : '') + (bar.cutEnd ? ' cut-end' : '')}
          style={{ left: share(bar.left), width: share(bar.width), '--pj-color': color }}
          onClick={() => openProject(item.id)}>
          {progress !== null && <span className="pj-tl-fill" style={{ width: share(progress) }} />}
        </button>
        {marks.map((milestone) => (
          <span key={milestone.id} className="pj-tl-mark" aria-hidden="true"
            title={milestone.name + ' · ' + formatDay(milestone.day)}
            style={{ left: share(pointOf(scale, milestone.day)) }} />
        ))}
      </div>
    </div>
  );
}
