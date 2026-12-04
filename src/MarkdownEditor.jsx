import React, { useEffect, useRef, useState } from 'react';
import { EditorContent, useEditor, useEditorState } from '@tiptap/react';
import StarterKit from '@tiptap/starter-kit';
import { Markdown as MarkdownExtension } from '@tiptap/markdown';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { TableKit } from '@tiptap/extension-table';
import { Placeholder } from '@tiptap/extensions';
import {
  Bold, Code, FileCode, Heading2, Italic, Link, List, ListChecks, ListOrdered, Quote, Redo2, SquareCode,
  Strikethrough, Table, Undo2,
} from 'lucide-react';
import { t } from './i18n.mjs';
import './markdownEditor.css';

// A WYSIWYG editor as in Jira or Azure DevOps (Tiptap/ProseMirror). The text is saved as Markdown,
// because agents read the same text over MCP. The “Markdown” switch shows the source and lets the owner edit it.
const LINK_LABEL = t('Link (Ctrl+K)');
const extensions = (placeholder) => [
  StarterKit.configure({
    heading: { levels: [2, 3] },
    link: { openOnClick: false, autolink: true, defaultProtocol: 'https', protocols: ['http', 'https', 'mailto'] },
  }),
  TaskList,
  TaskItem.configure({ nested: true }),
  TableKit.configure({ table: { resizable: false } }),
  Placeholder.configure({ placeholder }),
  MarkdownExtension,
];

function Tool({ icon: Icon, label, active, disabled, onClick }) {
  return (
    <button type="button" title={label} aria-label={label} aria-pressed={active ? 'true' : 'false'}
      className={active ? 'on' : ''} disabled={disabled}
      onMouseDown={(e) => e.preventDefault()} onClick={onClick}>
      <Icon size={15} aria-hidden="true" />
    </button>
  );
}

function Toolbar({ editor, disabled }) {
  const state = useEditorState({
    editor,
    selector: ({ editor: e }) => ({
      bold: e.isActive('bold'), italic: e.isActive('italic'), strike: e.isActive('strike'),
      code: e.isActive('code'), heading: e.isActive('heading'), quote: e.isActive('blockquote'),
      bullet: e.isActive('bulletList'), ordered: e.isActive('orderedList'), task: e.isActive('taskList'),
      block: e.isActive('codeBlock'), link: e.isActive('link'), table: e.isActive('table'),
      undo: e.can().undo(), redo: e.can().redo(),
    }),
  });
  const chain = () => editor.chain().focus();
  function link() {
    const previous = editor.getAttributes('link').href || 'https://';
    const href = window.prompt(t('Link address (empty removes the link)'), previous);
    if (href === null) return;
    if (!href.trim()) chain().extendMarkRange('link').unsetLink().run();
    else chain().extendMarkRange('link').setLink({ href: href.trim() }).run();
  }
  const tools = [
    [Bold, t('Bold (Ctrl+B)'), state.bold, () => chain().toggleBold().run()],
    [Italic, t('Italic (Ctrl+I)'), state.italic, () => chain().toggleItalic().run()],
    [Strikethrough, t('Strikethrough'), state.strike, () => chain().toggleStrike().run()],
    [Heading2, t('Heading'), state.heading, () => chain().toggleHeading({ level: 3 }).run()],
    null,
    [List, t('List'), state.bullet, () => chain().toggleBulletList().run()],
    [ListOrdered, t('Numbered list'), state.ordered, () => chain().toggleOrderedList().run()],
    [ListChecks, t('Task list'), state.task, () => chain().toggleTaskList().run()],
    null,
    [Code, t('Inline code'), state.code, () => chain().toggleCode().run()],
    [SquareCode, t('Code block'), state.block, () => chain().toggleCodeBlock().run()],
    [Quote, t('Quote'), state.quote, () => chain().toggleBlockquote().run()],
    [Link, LINK_LABEL, state.link, link],
    [Table, state.table ? t('Remove the table') : t('Insert a table'), state.table,
      () => (state.table ? chain().deleteTable().run() : chain().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run())],
    null,
    [Undo2, t('Undo (Ctrl+Z)'), false, () => chain().undo().run(), !state.undo],
    [Redo2, t('Redo (Ctrl+Shift+Z)'), false, () => chain().redo().run(), !state.redo],
  ];
  return (
    <div className="md-editor-tools" role="toolbar" aria-label={t('Formatting')}>
      {tools.map((tool, i) =>
        tool ? <Tool key={i} icon={tool[0]} label={tool[1]} active={tool[2]} onClick={tool[3]} disabled={disabled || tool[4]} />
          : <span key={i} className="md-sep" aria-hidden="true" />,
      )}
    </div>
  );
}

export default function MarkdownEditor({ value, onChange, onSubmit, placeholder, disabled, label }) {
  const [source, setSource] = useState(false);
  const emitted = useRef(value);
  const submit = useRef(onSubmit);
  submit.current = onSubmit;
  const editor = useEditor({
    extensions: extensions(placeholder || ''),
    content: value,
    contentType: 'markdown',
    editable: !disabled,
    editorProps: {
      attributes: { 'aria-label': label || t('Text editor'), role: 'textbox', 'aria-multiline': 'true' },
      handleKeyDown: (view, event) => {
        if (event.key === 'Enter' && (event.ctrlKey || event.metaKey) && submit.current) {
          event.preventDefault();
          submit.current();
          return true;
        }
        if (event.key.toLowerCase() === 'k' && (event.ctrlKey || event.metaKey)) {
          event.preventDefault();
          view.dom.closest('.md-editor')?.querySelector(`[aria-label="${LINK_LABEL}"]`)?.click();
          return true;
        }
        return false;
      },
    },
    onUpdate: ({ editor: e }) => {
      const md = e.isEmpty ? '' : e.getMarkdown();
      emitted.current = md;
      onChange(md);
    },
  });
  // A change from outside (e.g. clearing after sending, or an edit of the source) reaches the editor.
  useEffect(() => {
    if (!editor || value === emitted.current) return;
    emitted.current = value;
    editor.commands.setContent(value || '', { contentType: 'markdown', emitUpdate: false });
  }, [editor, value]);
  useEffect(() => {
    editor?.setEditable(!disabled);
  }, [editor, disabled]);
  if (!editor) return null;
  return (
    <div className={'md-editor' + (disabled ? ' disabled' : '')}>
      <div className="md-editor-bar">
        {source ? <span className="md-editor-mode">{t('Markdown source')}</span> : <Toolbar editor={editor} disabled={disabled} />}
        <button type="button" className={'md-source-toggle' + (source ? ' on' : '')} aria-pressed={source}
          title={source ? t('Back to the editor') : t('Edit the Markdown source')} onClick={() => setSource((v) => !v)}>
          <FileCode size={14} aria-hidden="true" /> Markdown
        </button>
      </div>
      {source ? (
        <textarea className="md-editor-source" aria-label={(label || t('Text editor')) + ' (Markdown)'} value={value}
          disabled={disabled} onChange={(e) => onChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && onSubmit) {
              e.preventDefault();
              onSubmit();
            }
          }} />
      ) : (
        <EditorContent editor={editor} className="md-editor-content md" />
      )}
      {onSubmit && <div className="md-editor-foot">{t('Ctrl+Enter sends. You can also write Markdown, e.g. **text**, - [ ] task.')}</div>}
    </div>
  );
}
