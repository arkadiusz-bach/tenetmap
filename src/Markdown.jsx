import React from 'react';
import ReactMarkdown from 'react-markdown';
import remarkGfm from 'remark-gfm';
import MermaidBlock from './MermaidBlock.jsx';
import './markdown.css';

// The text of a code block in the syntax tree, when the block is ```mermaid.
function mermaidCode(node) {
  const code = node?.children?.[0];
  const classes = code?.tagName === 'code' ? [].concat(code.properties?.className || []) : [];
  if (!classes.includes('language-mermaid')) return null;
  return (code.children || []).map((c) => c.value || '').join('').replace(/\n$/, '');
}

// Text from agents and people in Markdown (GFM: lists, tables, code, task lists).
// Raw HTML is skipped, and links open in a new tab without access to this page.
const components = {
  a: ({ node, ...props }) => <a {...props} target="_blank" rel="noopener noreferrer" />,
  pre: ({ node, ...props }) => {
    const code = mermaidCode(node);
    return code != null ? <MermaidBlock code={code} /> : <pre {...props} />;
  },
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
