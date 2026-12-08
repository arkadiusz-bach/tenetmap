import React, { useEffect, useRef } from 'react';
import { RotateCcw, TriangleAlert, X } from 'lucide-react';
import { t } from '../i18n.mjs';
import './shell.css';

// What shows in place of a page, or of a window when onClose is given, that stopped working. A page offers a reload.
// A window offers Close, which gets the focus: the window's address (?task=) would bring the same failure back after
// a reload, and closing the window drops it.
export function CrashNotice({ onClose }) {
  const close = useRef(null);
  useEffect(() => {
    close.current?.focus();
  }, []);
  if (onClose) {
    return (
      <section className="sh-crash" role="alert">
        <TriangleAlert size={22} aria-hidden="true" />
        <h2>{t('This window stopped working')}</h2>
        <p>{t('The rest of the app still works. Close the window, then open it again or open another page from the menu.')}</p>
        <button ref={close} type="button" className="btn" onClick={onClose}>
          <X size={15} aria-hidden="true" /> {t('Close')}
        </button>
      </section>
    );
  }
  return (
    <section className="sh-crash" role="alert">
      <TriangleAlert size={22} aria-hidden="true" />
      <h2>{t('This page stopped working')}</h2>
      <p>{t('The rest of the app still works. Reload the page, or open another page from the menu.')}</p>
      <button type="button" className="btn" onClick={() => location.reload()}>
        <RotateCcw size={15} aria-hidden="true" /> {t('Reload')}
      </button>
    </section>
  );
}

// A page or a window that throws while it renders would otherwise blank the whole app. The boundary keeps the menu
// and the rest of the window working and says what happened (CrashNotice). Another page, project, window or task (a
// new resetKey) gets a fresh try. React 19 logs a caught error with its component stack itself (onCaughtError of the
// root), so the boundary does not log it again.
export default class ErrorBoundary extends React.Component {
  constructor(props) {
    super(props);
    this.state = { error: null, resetKey: props.resetKey };
  }

  static getDerivedStateFromError(error) {
    return { error };
  }

  static getDerivedStateFromProps(props, state) {
    return props.resetKey === state.resetKey ? null : { error: null, resetKey: props.resetKey };
  }

  render() {
    if (!this.state.error) return this.props.children;
    return <CrashNotice onClose={this.props.onClose} />;
  }
}
