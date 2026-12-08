import React, { useEffect, useId, useRef } from 'react';
import { ArrowRight, ArrowUpRight, X } from 'lucide-react';
import { t } from './i18n.mjs';
import { describe } from './system.mjs';
import { outcomeContext } from './scenarioOutcome.mjs';
import Markdown from './Markdown.jsx';
import StepLogic from './StepLogic.jsx';
import './scenarioMessage.css';

export default function ScenarioMessage({ message, detail, ix, scenario, outcome, atReceiver = false, embedded = false, onOutcome, onOpen, onClose }) {
  const titleId = useId();
  const radioName = useId();
  const title = useRef(null);
  const panel = useRef(null);
  const opener = useRef(null);

  useEffect(() => {
    if (embedded || !title.current) return;
    if (!panel.current.contains(document.activeElement)) opener.current = document.activeElement;
    title.current.focus({ preventScroll: true });
  }, [embedded, scenario?.id, message?.group, message?.from, message?.to, message?.label]);

  if (!message) return null;
  const receiver = describe(ix, message.receiver);
  const serviceName = receiver?.service && ix.service.get(receiver.service)?.n;
  const outcomes = Array.isArray(detail?.outcomes) ? detail.outcomes : [];
  const selected = outcomes.find((item) => item.id === outcome);
  const next = describe(ix, selected?.next);
  const step = describe(ix, message.group);
  const stepDescription = !embedded && !detail ? step : null;
  const { cause, sources, evidence } = outcomeContext(ix, selected);

  const close = () => {
    if (opener.current?.isConnected) opener.current.focus?.({ preventScroll: true });
    onClose();
  };
  return (
    <aside ref={panel} className={embedded ? "scenario-message is-embedded" : "scenario-message"} aria-labelledby={titleId}
      onClick={(event) => event.stopPropagation()}
      onKeyDown={(event) => {
        if (!embedded && event.key === 'Escape') {
          event.preventDefault();
          event.stopPropagation();
          close();
        }
      }}>
      <header className="scenario-message-head">
        <h3 ref={title} tabIndex={embedded ? undefined : -1} id={titleId}>{message.label}</h3>
        {!embedded && (
          <button type="button" className="btn small iconbtn" aria-label={t('Close')} onClick={close}>
            <X size={15} aria-hidden="true" />
          </button>
        )}
      </header>
      <div className="scenario-message-content">
        <p className="scenario-message-participants">
          <span>{ix.participants[message.from]?.n || message.from}</span>
          <span>→</span>
          <span>{ix.participants[message.to]?.n || message.to}</span>
        </p>
        {receiver && !atReceiver && (
          <button type="button" className="scenario-message-receiver" onClick={() => onOpen(receiver.address)}>
            <span>
              <small>{t('Receiving function')}{serviceName && <> · {serviceName}</>}</small>
              <strong>{receiver.title}</strong>
            </span>
            <ArrowUpRight size={17} aria-hidden="true" />
          </button>
        )}
        {outcomes.length > 0 && (
          <fieldset className="scenario-message-outcomes">
            <legend>{t('Possible outcomes')}</legend>
            <div className="scenario-message-options">
              {outcomes.map((item) => (
                <label key={item.id}>
                  <input type="radio" name={radioName} checked={item.id === outcome}
                    onChange={() => onOutcome(item.id)} />
                  <span>{item.label}</span>
                </label>
              ))}
            </div>
          </fieldset>
        )}
        <div className="scenario-message-result" aria-live="polite">
          {selected?.description && <p>{selected.description}</p>}
          {stepDescription?.step?.flow && <StepLogic key={stepDescription.address} step={stepDescription.step} />}
          {stepDescription?.text && <Markdown className="scenario-message-step">{stepDescription.text}</Markdown>}
          {next && (
            <button type="button" className="scenario-message-next" onClick={() => onOpen(next.address)}>
              <ArrowRight size={14} aria-hidden="true" />
              <span>{t('Next step')} · {next.title}</span>
            </button>
          )}
          {cause && (
            <button type="button" className="scenario-message-link" onClick={() => onOpen(cause.address)}>
              <span><small>{t('Why this outcome?')}</small><strong>{cause.title}</strong></span>
              <ArrowUpRight size={15} aria-hidden="true" />
            </button>
          )}
          {sources.map(({ field, producer }, i) => (
            <button type="button" className="scenario-message-link" key={i} onClick={() => onOpen(producer.address)}>
              <span><small>{t('Source of {field}', { field })}</small>
                <strong>{[ix.service.get(producer.service)?.n, producer.title].filter(Boolean).join(' · ')}</strong></span>
              <ArrowUpRight size={15} aria-hidden="true" />
            </button>
          ))}
          {selected && (
            <details className="scenario-message-evidence" key={selected.id}>
              <summary>{t('Test of this outcome')}</summary>
              {evidence ? <dl>
                <dt>{t('Test')}</dt><dd>{evidence.test}</dd>
                <dt>{t('Recorded result')}</dt><dd>{evidence.result || t('No result recorded.')}</dd>
                {evidence.revision && <><dt>{t('Recorded version')}</dt><dd>{evidence.revision}</dd></>}
              </dl> : <p>{t('No test recorded for this outcome.')}</p>}
            </details>
          )}
        </div>
      </div>
      {step && !embedded && (
        <footer>
          <button type="button" className="btn small" onClick={() => onOpen(step.address)}>
            {t('Step details')} <ArrowUpRight size={14} aria-hidden="true" />
          </button>
        </footer>
      )}
    </aside>
  );
}
