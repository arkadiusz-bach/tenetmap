import React from 'react';
import { ArrowDown, ArrowUp, ChevronRight, ListTree, Plus, Trash2 } from 'lucide-react';
import { t } from './i18n.mjs';
import '../web/sequence-editor.css';

function participant(name = '') {
  return { id: crypto.randomUUID(), name };
}

function message(from, to, label = '') {
  return { id: crypto.randomUUID(), from, to, label };
}

// References use stable local IDs while the user is renaming participants.
export function editSequence(sequence) {
  if (!sequence) return null;
  const participants = sequence.participants.map(participant);
  const byName = new Map(participants.map((p) => [p.name, p.id]));
  const messages = sequence.messages.map((m) => message(byName.get(m.from), byName.get(m.to), m.label));
  return { participants, messages };
}

export function readSequence(draft) {
  if (!draft) return null;
  const names = new Map(draft.participants.map((p) => [p.id, p.name.trim()]));
  const participants = [...names.values()];
  if (participants.some((name) => !name)) throw new Error(t('Enter a name for each participant of the sequence.'));
  if (new Set(participants).size !== participants.length) {
    throw new Error(t('Each participant of the sequence needs a name of its own.'));
  }
  const messages = draft.messages.map((m, index) => {
    const label = m.label.trim();
    if (!label) throw new Error(t('Enter the text of message {number}.', { number: index + 1 }));
    return { from: names.get(m.from), to: names.get(m.to), label };
  });
  return { participants, messages };
}

function IconButton({ icon: Icon, label, ...props }) {
  return (
    <button type="button" className="seq-edit-icon" title={label} aria-label={label} {...props}>
      <Icon size={15} />
    </button>
  );
}

export default function SequenceEditor({ draft, onChange }) {
  if (!draft) {
    return (
      <button
        type="button"
        className="seq-edit-add btn"
        onClick={() => {
          const first = participant(),
            second = participant();
          onChange({ participants: [first, second], messages: [message(first.id, second.id)] });
        }}
      >
        <ListTree size={15} /> {t('Add a sequence diagram')}
      </button>
    );
  }

  const { participants, messages } = draft;
  const used = new Set(messages.flatMap((m) => [m.from, m.to]));
  function updateMessage(id, patch) {
    onChange({ ...draft, messages: messages.map((m) => (m.id === id ? { ...m, ...patch } : m)) });
  }
  function moveMessage(index, direction) {
    const reordered = [...messages];
    const other = index + direction;
    [reordered[index], reordered[other]] = [reordered[other], reordered[index]];
    onChange({ ...draft, messages: reordered });
  }
  const options = participants.map((p, index) => (
    <option key={p.id} value={p.id}>
      {p.name.trim() || t('Participant {number}', { number: index + 1 })}
    </option>
  ));

  return (
    <details className="seq-edit" open>
      <summary>
        <ChevronRight size={14} />
        <ListTree size={15} /> {t('Sequence diagram')}
      </summary>
      <div className="seq-edit-body">
        <h4>{t('Participants')}</h4>
        {participants.map((p, index) => {
          const label = t('Participant {number}', { number: index + 1 });
          return (
            <div key={p.id} className="seq-edit-person">
              <label className="field">
                {label}
                <input
                  maxLength={60}
                  required
                  placeholder={index === 0 ? t('e.g. Customer') : t('e.g. Operator')}
                  value={p.name}
                  onChange={(e) =>
                    onChange({
                      ...draft,
                      participants: participants.map((item) =>
                        item.id === p.id ? { ...p, name: e.target.value } : item,
                      ),
                    })
                  }
                />
              </label>
              <IconButton
                icon={Trash2}
                label={t('Remove participant {number}', { number: index + 1 })}
                disabled={participants.length <= 2 || used.has(p.id)}
                onClick={() =>
                  onChange({ ...draft, participants: participants.filter((item) => item.id !== p.id) })
                }
              />
            </div>
          );
        })}
        <button
          type="button"
          className="btn small"
          disabled={participants.length >= 8}
          onClick={() => onChange({ ...draft, participants: [...participants, participant()] })}
        >
          <Plus size={14} /> {t('Add a participant')}
        </button>
        {participants.length > 2 && (
          <p className="seq-edit-note">{t('To remove a participant, first change the messages they take part in.')}</p>
        )}
        <h4>{t('Course of the conversation')}</h4>
        <ol className="seq-edit-messages">
          {messages.map((m, index) => {
            const number = index + 1;
            return (
              <li key={m.id}>
                <div className="seq-edit-msghead">
                  <strong>{t('Message {number}', { number })}</strong>
                  <IconButton
                    icon={ArrowUp}
                    label={t('Move message {number} up', { number })}
                    disabled={index === 0}
                    onClick={() => moveMessage(index, -1)}
                  />
                  <IconButton
                    icon={ArrowDown}
                    label={t('Move message {number} down', { number })}
                    disabled={index === messages.length - 1}
                    onClick={() => moveMessage(index, 1)}
                  />
                  <IconButton
                    icon={Trash2}
                    label={t('Remove message {number}', { number })}
                    disabled={messages.length <= 1}
                    onClick={() =>
                      onChange({ ...draft, messages: messages.filter((row) => row.id !== m.id) })
                    }
                  />
                </div>
                <div className="form-row">
                  <label className="field">
                    {t('From')}
                    <select
                      aria-label={t('Sender of message {number}', { number })}
                      value={m.from}
                      onChange={(e) => updateMessage(m.id, { from: e.target.value })}
                    >
                      {options}
                    </select>
                  </label>
                  <label className="field">
                    {t('To')}
                    <select
                      aria-label={t('Recipient of message {number}', { number })}
                      value={m.to}
                      onChange={(e) => updateMessage(m.id, { to: e.target.value })}
                    >
                      {options}
                    </select>
                  </label>
                </div>
                <label className="field">
                  {t('Text')}
                  <input
                    aria-label={t('Text of message {number}', { number })}
                    maxLength={160}
                    required
                    placeholder={t('e.g. Send an authorization request')}
                    value={m.label}
                    onChange={(e) => updateMessage(m.id, { label: e.target.value })}
                  />
                </label>
              </li>
            );
          })}
        </ol>
        <div className="seq-edit-actions">
          <button
            type="button"
            className="btn small"
            disabled={messages.length >= 40}
            onClick={() =>
              onChange({ ...draft, messages: [...messages, message(participants[0].id, participants[1].id)] })
            }
          >
            <Plus size={14} /> {t('Add a message')}
          </button>
          <button type="button" className="btn small danger" onClick={() => onChange(null)}>
            {t('Remove the sequence')}
          </button>
        </div>
      </div>
    </details>
  );
}
