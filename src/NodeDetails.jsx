import React from 'react';
import { Waypoints } from 'lucide-react';
import { t } from './i18n.mjs';

export function hasDetails(item) {
  return Boolean(item?.description || item?.sequence?.messages?.length || item?.assumptions?.length);
}

export function Sequence({ sequence, title }) {
  const { participants, messages } = sequence;
  const lane = 100 / participants.length;
  return (
    <section className="sf-sequence" aria-label={t('Sequence diagram') + ' · ' + title}>
      <h4>
        <Waypoints size={14} /> {t('Sequence diagram')}
      </h4>
      <div
        className="sf-sequence-scroll nowheel"
        tabIndex={0}
        role="region"
        aria-label={t('Participants and messages')}
      >
        <div className="sf-sequence-sheet" style={{ minWidth: participants.length * 100 }}>
          <div className="sf-lifelines" aria-hidden="true">
            {participants.map((participant, i) => (
              <i key={participant} style={{ left: (i + 0.5) * lane + '%' }} />
            ))}
          </div>
          <div
            className="sf-participants"
            style={{ gridTemplateColumns: 'repeat(' + participants.length + ', minmax(0, 1fr))' }}
          >
            {participants.map((participant) => (
              <span key={participant}>{participant}</span>
            ))}
          </div>
          <ol className="sf-messages">
            {messages.map((message, index) => {
              const from = participants.indexOf(message.from),
                to = participants.indexOf(message.to);
              const self = from === to;
              const reverse = self ? from === participants.length - 1 : from > to;
              const laneSpan = self ? 0.42 : Math.abs(from - to);
              const left = Math.min(from, to) + 0.5 - (self && reverse ? laneSpan : 0);
              return (
                <li
                  key={index}
                  aria-label={index + 1 + '. ' + message.from + ' → ' + message.to + ': ' + message.label}
                >
                  <div
                    className={'sf-message' + (reverse ? ' reverse' : '') + (self ? ' self' : '')}
                    style={{ marginLeft: left * lane + '%', width: laneSpan * lane + '%' }}
                    aria-hidden="true"
                  >
                    <div className="sf-message-label">
                      <span>{index + 1}</span> {message.label}
                    </div>
                    <div className="sf-message-line" />
                  </div>
                </li>
              );
            })}
          </ol>
        </div>
      </div>
    </section>
  );
}
