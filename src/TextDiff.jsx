import React, { useMemo, useState, useSyncExternalStore } from 'react';
import { t, tn } from './i18n.mjs';
import { loadStored, saveStored } from './stored.mjs';
import { blockStats, diffBlocks, fieldParts, isInline, moveNames, splitRows, textOf, unifiedRows, wordParts } from './textDiff.mjs';
import './textDiff.css';

// The difference between the old and the new value of a field (TEN-86), as editors of code show it: side by side by
// default or in one column, removed lines red, added lines green, the words changed in a line marked stronger,
// unchanged lines folded to three lines of context. Used by the review of a draft, the History and the history of an
// element, in place of the first characters of both values.

// The view every diff of the page uses, kept in the browser: 'split' (side by side) or 'unified' (one column).
const VIEW_KEY = 'tenetmap.diffView';
const viewListeners = new Set();
let view = loadStored(VIEW_KEY, 'split') === 'unified' ? 'unified' : 'split';
const subscribeView = (fn) => {
  viewListeners.add(fn);
  return () => viewListeners.delete(fn);
};
function setView(next) {
  view = next;
  saveStored(VIEW_KEY, next);
  viewListeners.forEach((fn) => fn());
}
const useView = () => useSyncExternalStore(subscribeView, () => view, () => 'split');

// The text of a line, with the changed words marked when the line has a pair.
function Line({ line, mark }) {
  if (!line) return null;
  if (!line.words) return line.text || ' ';
  return line.words.map((w, i) => (w.changed ? <span key={i} className={'td-word ' + mark}>{w.text}</span> : <React.Fragment key={i}>{w.text}</React.Fragment>));
}

function Fold({ row, onOpen }) {
  return (
    <tr className="td-fold">
      <td colSpan={4}>
        <button type="button" onClick={() => onOpen(row.block)}>
          {tn('Show {count} unchanged line', 'Show {count} unchanged lines', row.count)}
        </button>
      </td>
    </tr>
  );
}

function SplitTable({ rows, onOpen }) {
  return (
    <table className="td-table td-split">
      <colgroup>
        <col className="td-col-n" />
        <col />
        <col className="td-col-n" />
        <col />
      </colgroup>
      <tbody>
        {rows.map((row, i) => {
          if (row.kind === 'fold') return <Fold key={i} row={row} onOpen={onOpen} />;
          if (row.kind === 'same') {
            return (
              <tr key={i} className="td-same">
                <td className="td-n">{row.before}</td>
                <td className="td-text">{row.text || ' '}</td>
                <td className="td-n">{row.after}</td>
                <td className="td-text">{row.text || ' '}</td>
              </tr>
            );
          }
          return (
            <tr key={i} className="td-change">
              <td className={'td-n' + (row.left ? ' td-del' : ' td-none')}>{row.left?.n}</td>
              <td className={'td-text' + (row.left ? ' td-del' : ' td-none')}><Line line={row.left} mark="td-del-word" /></td>
              <td className={'td-n' + (row.right ? ' td-ins' : ' td-none')}>{row.right?.n}</td>
              <td className={'td-text' + (row.right ? ' td-ins' : ' td-none')}><Line line={row.right} mark="td-ins-word" /></td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

const SIGNS = { same: ' ', removed: '−', added: '+' };

export function UnifiedTable({ rows, onOpen }) {
  return (
    <table className="td-table td-unified">
      <colgroup>
        <col className="td-col-n" />
        <col className="td-col-n" />
        <col className="td-col-sign" />
        <col />
      </colgroup>
      <tbody>
        {rows.map((row, i) => {
          if (row.kind === 'fold') return <Fold key={i} row={row} onOpen={onOpen} />;
          const cls = row.kind === 'removed' ? ' td-del' : row.kind === 'added' ? ' td-ins' : '';
          return (
            <tr key={i} className={'td-' + row.kind}>
              <td className={'td-n' + cls}>{row.kind === 'same' ? row.before : row.kind === 'removed' ? row.n : ''}</td>
              <td className={'td-n' + cls}>{row.kind === 'same' ? row.after : row.kind === 'added' ? row.n : ''}</td>
              <td className={'td-sign' + cls} aria-hidden="true">{SIGNS[row.kind]}</td>
              <td className={'td-text' + cls}>
                {row.kind === 'same' ? row.text || ' ' : <Line line={row} mark={row.kind === 'removed' ? 'td-del-word' : 'td-ins-word'} />}
              </td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

/**
 * The line diff of two texts with its bar: the count of lines removed and added, the switch between side by side and
 * one column, and "Full text", which unfolds every unchanged line, so the whole old and new text is in view.
 */
export function TextDiff({ before, after }) {
  const shown = useView();
  const blocks = useMemo(() => diffBlocks(before, after), [before, after]);
  const [open, setOpen] = useState(() => new Set());
  const [all, setAll] = useState(false);
  const stats = blockStats(blocks);
  const folded = blocks.some((b) => b.kind === 'same' && b.lines.length > 3);
  const options = { open, all };
  const rows = shown === 'unified' ? unifiedRows(blocks, options) : splitRows(blocks, options);
  const onOpen = (block) => setOpen((o) => new Set(o).add(block));
  return (
    <div className="td">
      <div className="td-bar">
        <span className="td-stat td-stat-del">{tn('{count} line removed', '{count} lines removed', stats.removed)}</span>
        <span className="td-stat td-stat-ins">{tn('{count} line added', '{count} lines added', stats.added)}</span>
        <span className="td-tools">
          <span className="td-switch" role="group" aria-label={t('Diff view')}>
            <button type="button" aria-pressed={shown === 'split'} onClick={() => setView('split')}>{t('Side by side')}</button>
            <button type="button" aria-pressed={shown === 'unified'} onClick={() => setView('unified')}>{t('One column')}</button>
          </span>
          {(folded || all) && (
            <button type="button" className="td-all" aria-pressed={all} onClick={() => setAll(!all)}>
              {all ? t('Fold unchanged lines') : t('Full text')}
            </button>
          )}
        </span>
      </div>
      {!stats.removed && !stats.added
        ? <p className="td-same-note">{t('The text did not change.')}</p>
        : shown === 'unified' ? <UnifiedTable rows={rows} onOpen={onOpen} /> : <SplitTable rows={rows} onOpen={onOpen} />}
    </div>
  );
}

// A short value on each side: the old one and the new one next to each other, the changed words marked.
function InlineDiff({ before, after }) {
  const a = textOf(before);
  const b = textOf(after);
  const words = a && b ? wordParts(a, b) : null;
  return (
    <span className="td-inline">
      <span className={'td-inline-side td-del' + (a ? '' : ' td-none')}>{a ? <Line line={{ text: a, words: words?.left }} mark="td-del-word" /> : '—'}</span>
      <span className="td-arrow" aria-hidden="true">→</span>
      <span className={'td-inline-side td-ins' + (b ? '' : ' td-none')}>{b ? <Line line={{ text: b, words: words?.right }} mark="td-ins-word" /> : '—'}</span>
    </span>
  );
}

/** The diff of one part of a field: inline for short values, else lines. */
export function PartDiff({ before, after }) {
  return isInline(before, after) ? <InlineDiff before={before} after={after} /> : <TextDiff before={textOf(before)} after={textOf(after)} />;
}

/**
 * The diff of a field: a dictionary shows only the keys that changed, each by its path, a move (the field parent) the
 * names of the old and the new parent. nameOf names an element by its ID for a move.
 */
export function FieldDiff({ field, before, after, nameOf }) {
  if (field === 'parent') {
    const { from, to } = moveNames(before, after, nameOf);
    return (
      <span className="td-move">
        {t('Moved from {from} to {to}', { from: from || '—', to: to || '—' })}
      </span>
    );
  }
  const parts = fieldParts(before, after);
  if (parts.length === 1 && !parts[0].path.length) return <PartDiff before={before} after={after} />;
  return (
    <dl className="td-keys">
      {parts.map((p) => (
        <React.Fragment key={p.path.join('.')}>
          <dt>
            {p.path.join(' › ')}
            {p.before === undefined && <small className="td-key-note"> {t('new key')}</small>}
            {p.after === undefined && <small className="td-key-note"> {t('key removed')}</small>}
          </dt>
          <dd><PartDiff before={p.before} after={p.after} /></dd>
        </React.Fragment>
      ))}
    </dl>
  );
}

/**
 * The whole of a value that a draft adds or removes, by the same diff against nothing: its name, where it is and its
 * description, nothing cut.
 */
export function WholeValue({ title, place, text, side }) {
  return (
    <div className={'td-whole td-whole-' + side}>
      {title && <strong>{title}</strong>}
      {place && <small className="td-place">{place}</small>}
      {text && (
        <details className="td-whole-text">
          <summary>{t('Description')}</summary>
          <div className="td-whole-body">{text}</div>
        </details>
      )}
    </div>
  );
}
