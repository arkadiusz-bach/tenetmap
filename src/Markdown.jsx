import React, { lazy, Suspense, useState } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { remarkMentions } from './mentions.mjs';
import { t } from './i18n.mjs';
import './markdown.css';

const ImageViewer = lazy(() => import('./ImageViewer.jsx'));

// A picture of a text, e.g. a pasted screenshot (TEN-132): a thumbnail in the text, which opens in full size. The
// press stays its own, so a description that opens its editor on a press does not open it.
function Picture({ src, alt, title }) {
  const [open, setOpen] = useState(false);
  if (!src) return null;
  return (
    <>
      <button type="button" className="md-img" title={title || t('Open the picture in full size')}
        aria-label={alt ? t('Open the picture {name}', { name: alt }) : t('Open the picture in full size')}
        onClick={(e) => {
          e.stopPropagation();
          e.preventDefault();
          setOpen(true);
        }}>
        <img src={src} alt={alt || ''} loading="lazy" />
      </button>
      {open && (
        <Suspense fallback={null}>
          <ImageViewer src={src} alt={alt} onClose={() => setOpen(false)} />
        </Suspense>
      )}
    </>
  );
}

// Text from agents and people in Markdown (GFM: lists, tables, code, task lists).
// Raw HTML is skipped, and links open in a new tab without access to this page. Pictures are thumbnails that open in
// full size. mentions: the names of the members the text mentions (a comment's mentions from the server), whose
// @Name is highlighted.
const components = {
  a: ({ node, ...props }) => <a {...props} target="_blank" rel="noopener noreferrer" />,
  img: ({ node, src, alt, title }) => <Picture src={src} alt={alt} title={title} />,
};

export default function Markdown({ children, className = '', mentions }) {
  if (!children) return null;
  const plugins = mentions?.length ? [remarkGfm, [remarkMentions, { names: mentions }]] : [remarkGfm];
  return (
    <div className={'md ' + className}>
      <ReactMarkdown remarkPlugins={plugins} skipHtml components={components}>
        {String(children)}
      </ReactMarkdown>
    </div>
  );
}
