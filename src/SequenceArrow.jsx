import React from 'react';
import { t } from './i18n.mjs';

export default function SequenceArrow({ message, x1, x2, y, hitX, hitWidth, rowHeight, selected, markerEnd, onSelect }) {
  if (x1 == null || x2 == null) return null;
  const inspect = onSelect ? {
    role: 'button', tabIndex: 0, 'aria-label': message.label, 'data-message': message.detail?.id, 'data-seq-number': message.number,
    'aria-pressed': selected,
    onClick: (event) => { event.stopPropagation(); onSelect(); },
    onDoubleClick: (event) => event.stopPropagation(),
    onKeyDown: (event) => {
      if (event.key === 'Enter' || event.key === ' ') { event.preventDefault(); event.stopPropagation(); onSelect(); }
    },
  } : null;
  const hit = inspect && <rect className="sys-message-hit" x={hitX} y={y - rowHeight / 2 + 1}
    width={hitWidth} height={rowHeight - 3} rx="5" />;
  const max = Math.abs(x2 - x1) / 6.6;
  return (
    <g {...inspect}>
      {hit}
      {x1 === x2 ? (
        <>
          <path className="arr" d={`M${x1},${y - 6}h34v14h-30`} markerEnd={markerEnd} />
          <text x={x1 + 40} y={y + 4} fontSize="11.5" className="mono">{message.label}</text>
        </>
      ) : (
        <>
          <path className={'arr' + (message.reply ? ' ret' : '')} d={`M${x1},${y}H${x2 + (x2 > x1 ? -3 : 3)}`} markerEnd={markerEnd} />
          <text x={(x1 + x2) / 2} y={y - 5} textAnchor="middle" fontSize="11.5" className={'mono' + (message.alt ? ' alt' : '')}>
            <title>{message.label}</title>
            {(message.alt ? t('[no]') + ' ' : '') + (message.label.length > max ? message.label.slice(0, Math.max(6, max - 1)) + '…' : message.label)}
          </text>
        </>
      )}
    </g>
  );
}
