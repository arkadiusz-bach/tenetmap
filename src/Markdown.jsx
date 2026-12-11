import React from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import { remarkMentions } from './mentions.mjs';
import './markdown.css';

// Text from agents and people in Markdown (GFM: lists, tables, code, task lists).
// Raw HTML is skipped, and links open in a new tab without access to this page. mentions: the names of the members
// the text mentions (a comment's mentions from the server), whose @Name is highlighted.
const components = {
  a: ({ node, ...props }) => <a {...props} target="_blank" rel="noopener noreferrer" />,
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
