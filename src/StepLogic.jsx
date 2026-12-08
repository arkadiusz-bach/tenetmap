import React, { useId, useLayoutEffect, useRef, useState } from 'react';
import { ArrowLeft, GitBranch } from 'lucide-react';
import { t } from './i18n.mjs';
import StepDecisionFlow from './StepDecisionFlow.jsx';

export default function StepLogic({ step }) {
  const [open, setOpen] = useState(false);
  const opener = useRef(null);
  const dialog = useRef(null);
  const titleId = useId();
  useLayoutEffect(() => {
    if (!open) return;
    const element = dialog.current;
    element.showModal();
    return () => { if (element.open) element.close(); };
  }, [open]);
  const close = () => {
    dialog.current.close();
    setOpen(false);
    opener.current?.focus({ preventScroll: true });
  };
  return (
    <>
      <button ref={opener} className="btn small ex-step-logic" type="button" aria-haspopup="dialog" onClick={() => setOpen(true)}>
        <GitBranch size={15} aria-hidden="true" /> {t('Open step logic')}
      </button>
      {open && <dialog ref={dialog} className="ex-step-dialog" aria-labelledby={titleId}
        onCancel={(event) => { event.preventDefault(); event.stopPropagation(); close(); }}
        onKeyDown={(event) => event.stopPropagation()}>
        <header className="ex-step-dialog-head">
          <h2 id={titleId}>{step.n}</h2>
          <button className="btn small" type="button" onClick={close}>
            <ArrowLeft size={15} aria-hidden="true" /> {t('Back to the step')}
          </button>
        </header>
        <div className="ex-step-dialog-body">
          <StepDecisionFlow flow={step.flow} title={step.n} />
        </div>
      </dialog>}
    </>
  );
}
