import React from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import './markdown.css';

// Text from agents and people in Markdown (GFM: lists, tables, code, task lists).
// Raw HTML is skipped, and links open in a new tab without access to this page.
const components = {
  a: ({ node, ...props }) => <a {...props} target="_blank" rel="noopener noreferrer" />,
};

export default function Markdown({ children, className = '' }) {
  if (!children) return null;
  return (
    <div className={'md ' + className}>
      <ReactMarkdown remarkPlugins={[remarkGfm]} skipHtml components={components}>
        {String(children)}
      </ReactMarkdown>
    </div>
  );
}
