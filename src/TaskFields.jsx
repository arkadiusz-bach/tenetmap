import React, { useId, useMemo, useState } from 'react';
import { ArrowDown, ArrowUp, Bot, CalendarDays, ChevronDown, ChevronUp, ChevronsUp, Equal, Minus, X } from 'lucide-react';
import { LABEL_COLORS, PRIORITIES, PRIORITY_NAMES, dueState, labelColor, today } from './taskBoard.mjs';
import { elementName, initials, memberByName } from './team.mjs';
import { language, t } from './i18n.mjs';
import './taskBoard.css';

// Fields of a task as the owner fills them in on the board and in the task window.

export const activeMembers = (members) => (members || []).filter((m) => !m.revoked && !m.internal);

const PRIORITY_ICONS = { urgent: ChevronsUp, high: ChevronUp, medium: Equal, low: ChevronDown };

export function PriorityIcon({ value, size = 13 }) {
  if (!value) return null;
  const Icon = PRIORITY_ICONS[value] || Minus;
  return (
    <span className={'prio prio-' + value} title={t('Priority: {name}', { name: PRIORITY_NAMES[value] || value })}>
      <Icon size={size} aria-hidden="true" />
      <span className="sr-only">{PRIORITY_NAMES[value] || value}</span>
    </span>
  );
}

const DUE_NAMES = { overdue: t('Overdue'), today: t('Due today'), soon: t('Due soon') };

// The due day of a task, red when it has passed and the task is not done.
export function DueChip({ task, day = today() }) {
  if (!task.due) return null;
  const state = dueState(task, day);
  const date = new Date(task.due + 'T12:00:00');
  const text = date.toLocaleDateString(language, { day: 'numeric', month: 'short' });
  return (
    <span className={'board-chip due' + (state ? ' ' + state : '')}
      title={(DUE_NAMES[state] ? DUE_NAMES[state] + ' · ' : '') + t('Due {date}', { date: task.due })}>
      <CalendarDays size={11} aria-hidden="true" /> {text}
    </span>
  );
}

export function LabelChip({ name, onRemove }) {
  return (
    <span className={'tlabel c' + (labelColor(name) % LABEL_COLORS)}>
      {name}
      {onRemove && (
        <button type="button" aria-label={t('Remove the label {name}', { name })} onClick={onRemove}>
          <X size={11} />
        </button>
      )}
    </span>
  );
}

// A round mark with the initials of a person, or a robot for an agent connection.
export function Avatar({ name, members, size = 20 }) {
  if (!name) return <span className="tavatar none" style={{ width: size, height: size }} aria-hidden="true" />;
  const agent = memberByName(members, name)?.kind === 'agent';
  return (
    <span className={'tavatar' + (agent ? ' agent' : ' c' + labelColor(name))} style={{ width: size, height: size }}
      title={name} aria-hidden="true">
      {agent ? <Bot size={Math.round(size * 0.62)} /> : initials(name)}
    </span>
  );
}

export function MemberSelect({ value, members, onChange, kind = null, empty = t('Unassigned'), label, disabled }) {
  const list = activeMembers(members).filter((m) => !kind || m.kind === kind);
  const known = !value || list.some((m) => m.name === value);
  return (
    <select aria-label={label} value={value || ''} disabled={disabled} onChange={(e) => onChange(e.target.value || null)}>
      <option value="">{empty}</option>
      {!known && <option value={value}>{value}</option>}
      {list.map((m) => (
        <option key={m.id || m.name} value={m.name}>
          {m.name}
          {m.kind === 'agent' ? ' · ' + t('agent') : ''}
        </option>
      ))}
    </select>
  );
}

export function PrioritySelect({ value, onChange, label = t('Priority'), disabled }) {
  return (
    <select aria-label={label} value={value || ''} disabled={disabled} onChange={(e) => onChange(e.target.value || null)}>
      <option value="">{t('No priority')}</option>
      {PRIORITIES.map((p) => (
        <option key={p} value={p}>
          {PRIORITY_NAMES[p]}
        </option>
      ))}
    </select>
  );
}

// Labels as chips with a field that adds a new one on Enter or a comma, suggesting the project's labels.
export function LabelsInput({ value = [], onChange, suggestions = [], disabled }) {
  const [text, setText] = useState('');
  const list = useId();
  const add = (raw) => {
    const name = raw.trim().replace(/\s+/g, ' ');
    if (!name) return;
    const lower = name.toLocaleLowerCase(language);
    if (!value.some((v) => v.toLocaleLowerCase(language) === lower)) onChange([...value, name.slice(0, 40)]);
    setText('');
  };
  return (
    <div className="tlabels-input">
      {value.map((name) => (
        <LabelChip key={name} name={name} onRemove={disabled ? null : () => onChange(value.filter((v) => v !== name))} />
      ))}
      <input
        value={text}
        list={list}
        disabled={disabled}
        aria-label={t('Add a label')}
        placeholder={value.length ? '' : t('Add a label')}
        onChange={(e) => (e.target.value.endsWith(',') ? add(e.target.value.slice(0, -1)) : setText(e.target.value))}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            add(text);
          } else if (e.key === 'Backspace' && !text && value.length) onChange(value.slice(0, -1));
        }}
        onBlur={() => add(text)}
      />
      <datalist id={list}>
        {suggestions.filter((s) => !value.includes(s)).map((s) => <option key={s} value={s} />)}
      </datalist>
    </div>
  );
}

// Choosing items from a long list by typing: map elements for anchors, tasks for prerequisites.
// options are [{id, label, hint}]; value is a list of ids, or one id with single.
export function SearchPicker({ options, value, onChange, single = false, label, placeholder, disabled }) {
  const [query, setQuery] = useState('');
  const [open, setOpen] = useState(false);
  const chosen = single ? (value ? [value] : []) : value || [];
  const byId = useMemo(() => new Map(options.map((o) => [o.id, o])), [options]);
  const found = useMemo(() => {
    const q = query.trim().toLocaleLowerCase(language);
    return options
      .filter((o) => !chosen.includes(o.id))
      .filter((o) => !q || [o.label, o.id, o.hint].some((v) => String(v || '').toLocaleLowerCase(language).includes(q)))
      .slice(0, 40);
  }, [options, query, chosen]);
  const pick = (id) => {
    onChange(single ? id : [...chosen, id]);
    setQuery('');
    setOpen(single ? false : open);
  };
  return (
    <div className="tpicker" onBlur={(e) => !e.currentTarget.contains(e.relatedTarget) && setOpen(false)}>
      {chosen.length > 0 && (
        <div className="tpicker-chosen">
          {chosen.map((id) => (
            <span key={id} className="tpicker-item" title={byId.get(id)?.hint || id}>
              {byId.get(id)?.label || id}
              {!disabled && (
                <button type="button" aria-label={t('Remove {name}', { name: byId.get(id)?.label || id })}
                  onClick={() => onChange(single ? null : chosen.filter((v) => v !== id))}>
                  <X size={11} />
                </button>
              )}
            </span>
          ))}
        </div>
      )}
      {(!single || !chosen.length) && (
        <input
          value={query}
          disabled={disabled}
          aria-label={label}
          placeholder={placeholder}
          onFocus={() => setOpen(true)}
          onChange={(e) => {
            setQuery(e.target.value);
            setOpen(true);
          }}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              if (found[0]) pick(found[0].id);
            } else if (e.key === 'Escape') setOpen(false);
          }}
        />
      )}
      {open && found.length > 0 && (
        <ul className="tpicker-list" role="listbox" aria-label={label}>
          {found.map((o) => (
            <li key={o.id}>
              <button type="button" role="option" aria-selected="false" onMouseDown={(e) => e.preventDefault()}
                onClick={() => pick(o.id)}>
                <span>{o.label}</span>
                {o.hint && <small>{o.hint}</small>}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

// Map elements as options: steps and arrows with the path of groups above them as a hint.
export function elementOptions(nodes, edges) {
  const byId = new Map([...nodes, ...edges].map((e) => [e.id, e]));
  const labelOf = (id) => byId.get(id)?.label || id;
  const path = (node) => {
    const names = [];
    const seen = new Set();
    let parent = node.parent && byId.get(node.parent);
    while (parent && !seen.has(parent.id)) {
      seen.add(parent.id);
      names.unshift(parent.label || parent.id);
      parent = parent.parent && byId.get(parent.parent);
    }
    return names.join(' › ');
  };
  return [
    ...nodes.map((n) => ({ id: n.id, label: n.label || n.id, hint: path(n) })),
    ...edges.map((e) => ({ id: e.id, label: elementName(e, labelOf), hint: t('arrow') })),
  ];
}

// The owner's list of steps: rename, reorder, remove, add; ticks stay with their items.
export function ChecklistEditor({ value = [], onChange, disabled }) {
  const [text, setText] = useState('');
  const update = (index, change) => onChange(value.map((item, i) => (i === index ? { ...item, ...change } : item)));
  const move = (index, by) => {
    const next = [...value];
    const [item] = next.splice(index, 1);
    next.splice(index + by, 0, item);
    onChange(next);
  };
  const add = () => {
    const name = text.trim();
    if (!name) return;
    onChange([...value, { text: name.slice(0, 300), done: false }]);
    setText('');
  };
  return (
    <div className="tchecklist-edit">
      {value.map((item, index) => (
        <div key={item.id || 'new' + index} className="tchecklist-row">
          <input type="checkbox" checked={!!item.done} disabled={disabled} aria-label={t('Done')}
            onChange={(e) => update(index, { done: e.target.checked })} />
          <input value={item.text} disabled={disabled} maxLength={300} aria-label={t('Checklist item')}
            onChange={(e) => update(index, { text: e.target.value })} />
          <button type="button" aria-label={t('Up')} disabled={disabled || index === 0} onClick={() => move(index, -1)}>
            <ArrowUp size={13} />
          </button>
          <button type="button" aria-label={t('Down')} disabled={disabled || index === value.length - 1}
            onClick={() => move(index, 1)}>
            <ArrowDown size={13} />
          </button>
          <button type="button" aria-label={t('Remove {name}', { name: item.text })} disabled={disabled}
            onClick={() => onChange(value.filter((_, i) => i !== index))}>
            <X size={13} />
          </button>
        </div>
      ))}
      <input value={text} disabled={disabled} maxLength={300} aria-label={t('Add a step')} placeholder={t('Add a step')}
        onChange={(e) => setText(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            add();
          }
        }}
        onBlur={add} />
    </div>
  );
}

// A day of a task as a date field; an empty field clears it.
export function DateInput({ value, onChange, label, min, max, disabled }) {
  return (
    <input type="date" aria-label={label} value={value || ''} min={min || undefined} max={max || undefined}
      disabled={disabled} onChange={(e) => onChange(e.target.value || null)} />
  );
}
