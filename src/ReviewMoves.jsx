import React, { memo, useEffect, useId, useRef } from 'react';
import { t } from './i18n.mjs';
import './reviewMoves.css';

function arrowPath(before, after) {
  const sx = before.x + before.width / 2, sy = before.y + before.height / 2;
  const tx = after.x + after.width / 2, ty = after.y + after.height / 2;
  const dx = tx - sx, dy = ty - sy;
  const distance = Math.hypot(dx, dy);
  if (distance) {
    // Intersect the center line with each rectangle. Keep the arrowhead off the card border.
    const exit = Math.min(before.width / (2 * Math.abs(dx)), before.height / (2 * Math.abs(dy)));
    const enter = Math.min(after.width / (2 * Math.abs(dx)), after.height / (2 * Math.abs(dy)));
    if ((1 - exit - enter) * distance >= 22) {
      const gap = 3 / distance;
      return `M ${sx + dx * (exit + gap)} ${sy + dy * (exit + gap)} L ${tx - dx * (enter + gap)} ${ty - dy * (enter + gap)}`;
    }
  }
  // Overlapping cards need a route outside their footprints, even for a one-pixel move.
  if (Math.abs(after.x - before.x) >= Math.abs(after.y - before.y)) {
    const direction = Math.sign(after.x - before.x) || 1;
    return `M ${sx - direction * before.width / 6} ${before.y - 2} V ${Math.min(before.y, after.y) - 27} H ${tx + direction * after.width / 6} V ${after.y - 3}`;
  }
  const direction = Math.sign(after.y - before.y) || 1;
  return `M ${before.x - 2} ${sy - direction * before.height / 5} H ${Math.min(before.x, after.x) - 27} V ${ty + direction * after.height / 5} H ${after.x - 3}`;
}

export default memo(function ReviewMoves({ change, replay }) {
  const { id, label, before, after } = change;
  const ghost = useRef(null);
  const markerId = useId();
  const replaySerial = replay?.id === id ? replay.serial : null;
  useEffect(() => {
    if (replaySerial == null) return;
    for (const animation of ghost.current.getAnimations()) {
      animation.currentTime = 0;
      animation.play();
    }
  }, [replaySerial]);

  const path = arrowPath(before, after);
  const description = t('{label}. Position before the change: {x}, {y}. After the change: {newX}, {newY}.', {
    label, x: before.x, y: before.y, newX: after.x, newY: after.y,
  });
  return (
    <svg className="sf-review-moves" role="group" aria-label={t('Moves of cards')}>
      <defs>
        <marker id={markerId} viewBox="0 0 10 10" markerWidth="10" markerHeight="10"
          markerUnits="userSpaceOnUse" refX="9" refY="5" orient="auto" aria-hidden="true">
          <path d="M 1 1 L 9 5 L 1 9 Z" fill="currentColor" />
        </marker>
      </defs>
      <g data-move-id={id} role="img" aria-label={description}>
        <rect className="sf-review-move-before" {...before} rx="8" />
        <path className="sf-review-move-halo" d={path} />
        <path className="sf-review-move-arrow" d={path} markerEnd={`url(#${markerId})`} />
        <g className="sf-review-move-label" transform={`translate(${before.x + 5} ${before.y - 22})`} aria-hidden="true">
          <rect width="43" height="19" rx="5" />
          <text x="21.5" y="13">{t('Before')}</text>
        </g>
        <g className="sf-review-move-ghost" ref={ghost} aria-hidden="true"
          style={{ '--move-x': `${after.x - before.x}px`, '--move-y': `${after.y - before.y}px` }}>
          <rect {...before} rx="8" />
        </g>
      </g>
    </svg>
  );
});
