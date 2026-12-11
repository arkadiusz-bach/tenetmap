import React, { useLayoutEffect, useRef, useState } from 'react';
import { createPortal } from 'react-dom';
import { Download, ExternalLink, X } from 'lucide-react';
import { t } from './i18n.mjs';
import './imageViewer.css';

// A picture of a text (a pasted screenshot) in full size over the page, as GitHub and Jira open one: the picture
// fits the window, Escape, the close button or a press beside the picture close it, and the focus goes back to the
// thumbnail. The bar offers the picture in a new tab and its download (TEN-132).
export default function ImageViewer({ src, alt, onClose }) {
  const ref = useRef(null);
  const closeButton = useRef(null);
  const [opener] = useState(() => (typeof document === 'undefined' ? null : document.activeElement));
  useLayoutEffect(() => {
    const dialog = ref.current;
    dialog.showModal();
    closeButton.current?.focus();
    return () => {
      if (dialog.open) dialog.close();
      if (opener?.isConnected) opener.focus();
    };
  }, []);
  const download = src + (src.includes('?') ? '&' : '?') + 'download=1';
  const viewer = (
    <dialog ref={ref} className="img-viewer" data-shell-dialog="image" aria-label={alt || t('Picture')}
      onCancel={(e) => {
        e.preventDefault();
        e.stopPropagation();
        onClose();
      }}
      onKeyDown={(e) => {
        e.stopPropagation();
        if (e.key === 'Escape' && !e.nativeEvent.isComposing) {
          e.preventDefault();
          onClose();
        }
      }}
      onClick={(e) => {
        e.stopPropagation();
        if (e.target === ref.current || e.target.classList.contains('img-viewer-stage')) onClose();
      }}>
      <div className="img-viewer-bar">
        <span className="img-viewer-name">{alt}</span>
        <a className="btn small" href={src} target="_blank" rel="noopener noreferrer">
          <ExternalLink size={14} aria-hidden="true" /> {t('Open in a new tab')}
        </a>
        <a className="btn small" href={download}>
          <Download size={14} aria-hidden="true" /> {t('Download')}
        </a>
        <button ref={closeButton} type="button" className="btn small" aria-label={t('Close')} onClick={onClose}>
          <X size={14} aria-hidden="true" />
        </button>
      </div>
      <div className="img-viewer-stage">
        <img src={src} alt={alt || ''} />
      </div>
    </dialog>
  );
  return typeof document === 'undefined' ? viewer : createPortal(viewer, document.body);
}
