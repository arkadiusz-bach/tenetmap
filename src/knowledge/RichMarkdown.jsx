import { AlertCircle, AlertTriangle, Check, Copy, Info, Lightbulb, OctagonAlert } from 'lucide-react';
import React, { memo, useMemo, useRef, useState } from 'react';
import ReactMarkdown, { defaultUrlTransform } from 'react-markdown';
import remarkGfm from 'remark-gfm';
import MermaidViewer from '../atlas/MermaidViewer.jsx';
import { highlightBlockHtml } from '../atlas/syntax.js';
import { t } from '../i18n.mjs';
import { fragmentHeading, remarkHeadingIds, remarkWikiLinks } from './pages.mjs';

// The Markdown of the wiki's pages and of the repository's documents: second and third level headings carry the ids
// of the outline (outline() in pages.mjs), code is highlighted, ```mermaid blocks are drawn, and GitHub's callouts
// (> [!NOTE] …) become boxes. What comes from agents is untrusted: raw HTML is left out of a wiki page (and shows as
// text in a repository document, as it always did), a link or image with an unsafe protocol (javascript:, data:)
// loses its address (react-markdown's defaults), and highlighted code is escaped before it is set as HTML
// (highlightBlockHtml).
//
// Links to other sites open in a new tab and #heading links scroll to the heading; every other link goes to onLink
// ({href, title, children}), which returns the element to show, or undefined for a plain link. With wikiLinks,
// [[slug]], [[slug|label]] and [label](wiki:slug) are links whose href is wiki:slug, handed to onLink like the rest.

const CALLOUTS = {
  NOTE: { label: () => t('Please note'), className: 'note', Icon: Info },
  TIP: { label: () => t('Tip'), className: 'tip', Icon: Lightbulb },
  IMPORTANT: { label: () => t('Important'), className: 'important', Icon: AlertCircle },
  WARNING: { label: () => t('Warning'), className: 'warning', Icon: AlertTriangle },
  CAUTION: { label: () => t('Caution'), className: 'caution', Icon: OctagonAlert },
};

function textOf(node) {
  if (node == null || typeof node === 'boolean') return '';
  if (typeof node === 'string' || typeof node === 'number') return String(node);
  if (Array.isArray(node)) return node.map(textOf).join('');
  if (React.isValidElement(node)) return textOf(node.props?.children);
  return '';
}

// A quote whose first paragraph starts with [!NOTE] (or TIP, IMPORTANT, WARNING, CAUTION): the callout and the
// quote's content without the marker; null for an ordinary quote.
function calloutOf(children) {
  const items = React.Children.toArray(children);
  const first = items.findIndex((item) => React.isValidElement(item));
  if (first === -1) return null;
  const paragraph = items[first];
  const inner = React.Children.toArray(paragraph.props?.children);
  if (!inner.length || typeof inner[0] !== 'string') return null;
  const marker = inner[0].match(/^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\](?:\r?\n|\s+)?/i);
  if (!marker) return null;
  const rest = [inner[0].slice(marker[0].length), ...inner.slice(1)].filter((item) => item !== '');
  const content = [...items.slice(0, first), ...(rest.length ? [React.cloneElement(paragraph, {}, rest)] : []), ...items.slice(first + 1)];
  return { callout: CALLOUTS[marker[1].toUpperCase()], content };
}

function CodeBlock({ children }) {
  const [copied, setCopied] = useState(false);
  const child = React.Children.toArray(children).find((item) => React.isValidElement(item));
  const language = /language-([\w+-]+)/i.exec(child?.props?.className || '')?.[1]?.toLowerCase() || '';
  if (language === 'mermaid') return <div className="at-mmd-inline">{children}</div>;
  const text = textOf(child?.props?.children).replace(/\n$/, '');
  const copy = () => {
    navigator.clipboard?.writeText(text).then(() => {
      setCopied(true);
      setTimeout(() => setCopied(false), 1500);
    });
  };
  return (
    <div className="at-codeblock">
      <div className="at-codeblock-head">
        <span>{language || t('code')}</span>
        <button type="button" className="at-codeblock-copy" onClick={copy}>
          {copied ? <Check size={12} /> : <Copy size={12} />}
          {copied ? t('Copied') : t('Copy')}
        </button>
      </div>
      <pre>{children}</pre>
    </div>
  );
}

// Scrolls to the heading a #fragment names, as the outline gives it an id (a malformed fragment as written).
export function scrollToHeading(fragment) {
  document.getElementById(fragmentHeading(fragment))?.scrollIntoView({ behavior: 'smooth', block: 'start' });
}

// Keeps wiki: in the address of a link (onLink reads it); everything else goes through react-markdown's check.
function wikiUrl(url, key) {
  return key === 'href' && /^wiki:/i.test(url) ? url : defaultUrlTransform(url);
}

function RichMarkdown({ body, dark = false, wikiLinks = false, onLink, className = 'at-prose' }) {
  // The components are the types of the elements the Markdown becomes: they keep their identity while only onLink
  // changes (a parent's new callback), so React renders the links again instead of mounting every link, code block
  // and diagram anew (a diagram would be drawn again, its "Source" and a selection in the page lost). A link reads
  // the newest onLink here.
  const link = useRef(onLink);
  link.current = onLink;
  const components = useMemo(
    () => ({
      pre: CodeBlock,
      code({ className: codeClass, children, node, ...rest }) {
        const match = /language-([\w+-]+)/i.exec(codeClass || '');
        const language = match?.[1]?.toLowerCase() || '';
        const raw = String(children).replace(/\n$/, '');
        if (language === 'mermaid') return <MermaidViewer code={raw} dark={dark} caption={t('Mermaid diagram')} />;
        if (match || raw.includes('\n')) {
          return <code className={codeClass} dangerouslySetInnerHTML={{ __html: highlightBlockHtml(raw, language) }} {...rest} />;
        }
        return (
          <code className={codeClass} {...rest}>
            {children}
          </code>
        );
      },
      blockquote({ children }) {
        const found = calloutOf(children);
        if (!found) return <blockquote>{children}</blockquote>;
        const { Icon, className: kind, label } = found.callout;
        return (
          <div className={`at-callout at-callout-${kind}`}>
            <div className="at-callout-title">
              <Icon size={14} />
              <span>{label()}</span>
            </div>
            <div className="at-callout-body">{found.content}</div>
          </div>
        );
      },
      a({ href, title, children }) {
        if (!href) return <a title={title}>{children}</a>;
        if (/^https?:\/\//i.test(href) || /^mailto:/i.test(href)) {
          return (
            <a href={href} title={title} target="_blank" rel="noreferrer">
              {children}
            </a>
          );
        }
        if (href.startsWith('#')) {
          return (
            <a
              href={href}
              title={title}
              onClick={(event) => {
                event.preventDefault();
                scrollToHeading(href.slice(1));
              }}
            >
              {children}
            </a>
          );
        }
        const own = link.current?.({ href, title, children });
        if (own !== undefined) return own;
        return (
          <a href={href} title={title}>
            {children}
          </a>
        );
      },
    }),
    [dark],
  );
  const plugins = useMemo(() => (wikiLinks ? [remarkGfm, remarkWikiLinks, remarkHeadingIds] : [remarkGfm, remarkHeadingIds]), [wikiLinks]);
  return (
    <article className={className}>
      <ReactMarkdown
        remarkPlugins={plugins}
        components={components}
        skipHtml={wikiLinks}
        urlTransform={wikiLinks ? wikiUrl : defaultUrlTransform}
      >
        {body}
      </ReactMarkdown>
    </article>
  );
}

// A body is parsed again only when it or the way it is shown changes.
export default memo(RichMarkdown);
