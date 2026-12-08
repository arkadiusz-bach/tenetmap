import React, { useId, useRef, useState } from 'react';
import { ArrowRight, CircleDashed, Palette, Pencil, UserRound } from 'lucide-react';
import { t } from '../i18n.mjs';
import Markdown from '../Markdown.jsx';
import MarkdownEditor from '../MarkdownEditor.jsx';
import { projectInitial } from '../ProjectSwitcher.jsx';
import Menu from '../shell/Menu.jsx';
import { Avatar } from '../TaskFields.jsx';
import InlineEditor from '../tasks/InlineEditor.jsx';
import DateField from './DateField.jsx';
import { HealthChip, ProjectIcon, StageIcon, busyProps, escapeCloses, leadChoices, stageName } from './parts.jsx';
import { ABOUT_STATUSES, MAX_ICON, MAX_SUMMARY, textLength } from './projects.mjs';
import './projects.css';

// The about card of a project on its overview, each part edited in place: the summary (one line), the properties
// (stage, lead, start and target dates, the icon and colour; the health of the latest update beside them) and the
// description (Markdown). Every part hands its change to onSave(values) with only the keys it changed, so two quick
// edits of different parts never undo one another (the page sends them one after the other). The card shows what the
// server has: a part whose save is on its way says it is busy (busy) and takes no edit until the page has reloaded.

// <Summary value editing busy onEdit onSave />: the one-line summary as a button; a click (or onEdit(true) from the
// page) turns it into a field that saves on Enter or when the focus leaves it, and gives up on Escape.
export function Summary({ value, editing, busy = false, onEdit, onSave }) {
  const back = useRef(false);
  // refocus: the field closed with Enter or Escape, so the focus comes back to the summary; when it closed because
  // the focus left for something else, the focus stays there.
  function close(save, text, refocus) {
    if (save && text !== (value || '')) onSave(text || null);
    back.current = refocus;
    onEdit(false);
  }
  if (editing) return <SummaryField initial={value || ''} onClose={close} />;
  return (
    <button ref={(node) => {
      if (node && back.current) {
        back.current = false;
        node.focus();
      }
    }} type="button" className={'pj-text-button pj-summary' + (value ? '' : ' empty')} data-focus="summary"
      aria-label={value ? t('Summary') + ': ' + value : t('Summary')} {...busyProps(busy)}
      onClick={() => {
        if (!busy) onEdit(true);
      }}>
      {value || t('Add a summary in one line…')}
    </button>
  );
}

function SummaryField({ initial, onClose }) {
  const [draft, setDraft] = useState(initial);
  const settled = useRef(false);
  const finish = (save, refocus) => {
    if (settled.current) return;
    settled.current = true;
    onClose(save, draft.trim(), refocus);
  };
  return (
    <input className="pj-input pj-summary-input" autoFocus aria-label={t('Summary')} maxLength={MAX_SUMMARY}
      placeholder={t('What is this project for, in one line?')} value={draft}
      onChange={(event) => setDraft(event.target.value)}
      onBlur={() => finish(true, false)}
      onKeyDown={(event) => {
        if (event.nativeEvent.isComposing) return; // Enter that ends the composition of a character
        if (event.key === 'Enter') {
          event.preventDefault();
          finish(true, true);
        } else if (event.key === 'Escape') {
          event.preventDefault();
          event.stopPropagation();
          finish(false, true);
        }
      }} />
  );
}

// <Properties about latest members me openDate busy problem onDates onDateOpen onSave onLook lookOpen />: the row
// under the summary. The stage and the lead are menus; the dates are DateFields whose changes go to onDates (the page
// checks their order first, problem being what it found; onDateOpen tells it a field has opened); the palette button
// opens the form of the icon and the colour. openDate: the date field that starts open ('start', 'target' or '');
// busy(key): whether the save of that key of the about card is on its way.
export function Properties({
  about, latest, members, me, openDate = '', busy = () => false, problem, onDates, onDateOpen, onSave, onLook, lookOpen,
}) {
  const looking = busy('icon') || busy('color');
  return (
    <>
      <div className="pj-props">
        <StageButton status={about.status} busy={busy('status')} onSave={onSave} />
        {latest && <HealthChip health={latest.health} title={t('Health of the latest update')} />}
        <span className="pj-props-gap" />
        <LeadButton lead={about.lead} members={members} me={me} busy={busy('lead')} onSave={onSave} />
        <span className="pj-props-gap" />
        <DateField value={about.start} label={t('Start date')} placeholder={t('Start')} open={openDate === 'start'}
          busy={busy('start')} onOpen={onDateOpen} onSave={(day) => onDates({ start: day })} />
        <ArrowRight size={12} className="pj-arrow" aria-hidden="true" />
        <DateField value={about.target} label={t('Target date')} placeholder={t('Target')}
          open={openDate === 'target'} busy={busy('target')} onOpen={onDateOpen}
          onSave={(day) => onDates({ target: day })} />
        <span className="pj-props-gap" />
        <button type="button" className="iconbtn" data-focus="look" aria-label={t('Icon and color')}
          title={t('Icon and color')} aria-expanded={lookOpen} {...busyProps(looking)}
          onClick={() => {
            if (!looking) onLook();
          }}>
          <Palette size={14} aria-hidden="true" />
        </button>
      </div>
      {problem && <p className="pj-problem" role="alert">{problem}</p>}
    </>
  );
}

// The stage of the project: a menu of the six the server knows. There is no "none" to go back to: a stage once set
// only moves on (the server would take an empty one, but nothing in the plan reads it).
function StageButton({ status, busy, onSave }) {
  const [anchor, setAnchor] = useState(null);
  const known = ABOUT_STATUSES.includes(status);
  const items = ABOUT_STATUSES.map((value) => ({
    id: value,
    label: stageName(value),
    icon: <StageIcon status={value} />,
    checked: value === status,
  }));
  return (
    <>
      <button type="button" className={'pj-prop' + (status ? '' : ' empty')} aria-haspopup="menu"
        aria-expanded={Boolean(anchor)} aria-label={status ? t('Status') + ': ' + stageName(status) : t('Status')}
        title={t('Status')} {...busyProps(busy)}
        onClick={(event) => {
          if (!busy) setAnchor(anchor ? null : event.currentTarget);
        }}>
        {known ? <StageIcon status={status} /> : <CircleDashed size={13} aria-hidden="true" />}
        <span className="pj-prop-text">{status ? stageName(status) : t('Set status')}</span>
      </button>
      <Menu anchor={anchor} items={items} title={t('Status')} onClose={() => setAnchor(null)}
        onSelect={(item) => {
          if (item.id !== status) onSave({ status: item.id });
        }} />
    </>
  );
}

// The lead: the owner or a member who is neither revoked nor one of the panel's own agents (the only names the
// server takes), or nobody.
function LeadButton({ lead, members, me, busy, onSave }) {
  const [anchor, setAnchor] = useState(null);
  const items = [
    { id: '', label: t('No lead'), icon: UserRound, checked: !lead },
    ...leadChoices(members, me).map((member) => ({
      id: member.name,
      label: member.name,
      icon: <Avatar name={member.name} members={members} size={16} />,
      hint: member.kind === 'agent' ? t('agent') : undefined,
      checked: member.name === lead,
    })),
  ];
  return (
    <>
      <button type="button" className={'pj-prop' + (lead ? '' : ' empty')} aria-haspopup="menu"
        aria-expanded={Boolean(anchor)} aria-label={lead ? t('Lead') + ': ' + lead : t('Lead')} title={t('Lead')}
        {...busyProps(busy)}
        onClick={(event) => {
          if (!busy) setAnchor(anchor ? null : event.currentTarget);
        }}>
        {lead ? <Avatar name={lead} members={members} size={16} /> : <UserRound size={13} aria-hidden="true" />}
        <span className="pj-prop-text">{lead || t('Add lead')}</span>
      </button>
      <Menu anchor={anchor} items={items} title={t('Lead')} search onClose={() => setAnchor(null)}
        onSelect={(item) => {
          if ((item.id || '') !== (lead || '')) onSave({ lead: item.id || null });
        }} />
    </>
  );
}

// The colours offered for a project; a colour set otherwise (through the API) is offered too while it is the one.
const COLORS = [
  ['#2563eb', t('Blue')],
  ['#7c3aed', t('Violet')],
  ['#db2777', t('Pink')],
  ['#dc2626', t('Red')],
  ['#ea580c', t('Orange')],
  ['#ca8a04', t('Yellow')],
  ['#16a34a', t('Green')],
  ['#0d9488', t('Teal')],
  ['#64748b', t('Gray')],
];

// <LookForm about name onSave onClose />: the icon (an emoji or a few letters; the first letter of the name when
// empty) and the colour of the project, with the square as it will look.
export function LookForm({ about, name, onSave, onClose }) {
  const [icon, setIcon] = useState(about.icon || '');
  const [color, setColor] = useState((about.color || '').toLowerCase());
  const [problem, setProblem] = useState('');
  const group = useId();
  const swatches = !color || COLORS.some(([value]) => value === color) ? COLORS : [...COLORS, [color, color]];
  function submit(event) {
    event.preventDefault();
    const text = icon.trim();
    if (textLength(text) > MAX_ICON) {
      setProblem(t('An icon has at most {count} characters.', { count: MAX_ICON }));
      return;
    }
    const values = {};
    if (text !== (about.icon || '')) values.icon = text || null;
    if (color !== (about.color || '').toLowerCase()) values.color = color || null;
    if (Object.keys(values).length) onSave(values);
    onClose();
  }
  return (
    <form className="pj-form pj-look" aria-label={t('Icon and color')} onSubmit={submit}
      onKeyDown={escapeCloses(onClose)}>
      <div className="pj-form-row">
        <ProjectIcon about={{ icon: icon.trim(), color }} name={name} />
        <label className="pj-date-label">
          <span>{t('Icon')}</span>
          <input className="pj-input pj-icon-input" autoFocus value={icon} placeholder={projectInitial(name)}
            maxLength={MAX_ICON * 2} onChange={(event) => setIcon(event.target.value)} />
        </label>
        <fieldset className="pj-swatches">
          <legend className="pj-sr">{t('Color')}</legend>
          <label className={'pj-swatch none' + (color ? '' : ' on')} title={t('No color')}>
            <input type="radio" name={group} checked={!color} onChange={() => setColor('')} />
            <span className="pj-sr">{t('No color')}</span>
          </label>
          {swatches.map(([value, label]) => (
            <label key={value} className={'pj-swatch' + (value === color ? ' on' : '')} style={{ '--pj-color': value }}
              title={label}>
              <input type="radio" name={group} checked={value === color} onChange={() => setColor(value)} />
              <span className="pj-sr">{label}</span>
            </label>
          ))}
        </fieldset>
      </div>
      {problem && <p className="pj-problem" role="alert">{problem}</p>}
      <div className="pj-form-actions">
        <button type="submit" className="btn small primary">{t('Save')}</button>
        <button type="button" className="btn small" onClick={onClose}>{t('Cancel')}</button>
      </div>
    </form>
  );
}

// <Description value editing busy onEdit onSave />: the description in Markdown with a pencil to edit it, or a line
// that invites one. The editor keeps the text until the server has taken it: onSave(text) answers whether it did.
export function Description({ value, editing, busy = false, onEdit, onSave }) {
  if (editing) return <DescriptionForm initial={value || ''} onSave={onSave} onClose={() => onEdit(false)} />;
  if (!value) {
    return (
      <button type="button" className="pj-text-button empty" data-focus="description" {...busyProps(busy)}
        onClick={() => {
          if (!busy) onEdit(true);
        }}>
        {t('Add a project description…')}
      </button>
    );
  }
  return (
    <div className="pj-description">
      <Markdown>{value}</Markdown>
      <button type="button" className="iconbtn pj-description-edit" data-focus="description"
        aria-label={t('Edit the description')} {...busyProps(busy)} title={t('Edit the description')}
        onClick={() => {
          if (!busy) onEdit(true);
        }}>
        <Pencil size={14} aria-hidden="true" />
      </button>
    </div>
  );
}

// The description's editor is an inline editor (src/tasks/InlineEditor.jsx): it takes the focus when it opens, and
// Escape closes it, but with text that is not saved the first Escape asks before the text is thrown away.
function DescriptionForm({ initial, onSave, onClose }) {
  const [draft, setDraft] = useState(initial);
  const [saving, setSaving] = useState(false);
  async function save() {
    if (saving) return;
    const text = draft.trim();
    if (text === initial.trim()) {
      onClose();
      return;
    }
    setSaving(true);
    const saved = await onSave(text);
    setSaving(false);
    if (saved) onClose(); // when not, the app says why and the text stays here
  }
  return (
    <InlineEditor onCancel={onClose} dirty={draft.trim() !== initial.trim()}>
      <form className="pj-description-form" aria-label={t('Description')}
        onSubmit={(event) => {
          event.preventDefault();
          save();
        }}>
        <MarkdownEditor value={draft} onChange={setDraft} onSubmit={save} label={t('Description')}
          placeholder={t('What the project is for, what is in it and what is not')} />
        <div className="pj-form-actions">
          <button type="submit" className="btn small primary" disabled={saving}>{t('Save')}</button>
          <button type="button" className="btn small" onClick={onClose}>{t('Cancel')}</button>
        </div>
      </form>
    </InlineEditor>
  );
}
