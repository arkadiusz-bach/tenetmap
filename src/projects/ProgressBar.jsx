import React from 'react';
import { t } from '../i18n.mjs';
import './projects.css';

// <ProgressBar done total started? label size? />: a thin bar of the work done (in the colour of Done), followed by
// the work under way (in the colour of In progress), on the track of the rest. done, started and total are counts
// (tasks or points); a total of 0 draws an empty track. label names the bar for a screen reader, which also hears
// "3 of 8". size: 'normal' (6 px) or 'small' (4 px, in a table row).
export default function ProgressBar({ done, total, started = 0, label, size = 'normal' }) {
  const share = (part) => (total > 0 ? Math.max(0, Math.min(100, (part / total) * 100)) : 0);
  const percent = Math.round(share(done));
  return (
    <span className={'pj-bar' + (size === 'small' ? ' small' : '')} role="progressbar" aria-label={label}
      aria-valuemin={0} aria-valuemax={100} aria-valuenow={percent}
      aria-valuetext={t('{done} of {total}', { done, total })}>
      {done > 0 && <span className="pj-bar-done" style={{ width: share(done) + '%' }} />}
      {started > 0 && (
        <span className="pj-bar-started" style={{ width: Math.min(share(started), 100 - share(done)) + '%' }} />
      )}
    </span>
  );
}
