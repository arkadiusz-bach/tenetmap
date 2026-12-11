import React, { useEffect, useId, useLayoutEffect, useRef, useState } from 'react';
import { EditorContent, useEditor, useEditorState } from '@tiptap/react';
import StarterKit from '@tiptap/starter-kit';
import { Markdown as MarkdownExtension } from '@tiptap/markdown';
import { TaskItem, TaskList } from '@tiptap/extension-list';
import { TableKit } from '@tiptap/extension-table';
import { Placeholder } from '@tiptap/extensions';
import Image from '@tiptap/extension-image';
import {
  Bold, Code, FileCode, Heading2, Italic, Link, List, ListChecks, ListOrdered, Paperclip, Quote, Redo2, SquareCode,
  Strikethrough, Table, Undo2,
} from 'lucide-react';
import { t, tn } from './i18n.mjs';
import { LINK_START, isLinkChord, linkAddress, wrapLink } from './textEdits.mjs';
import { attachFiles, filesOf, fileName } from './attachments.mjs';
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
  // Pictures of the text: a pasted screenshot is an attachment of the task (TEN-132), saved as ![name](address).
  Image.configure({ inline: true, allowBase64: false }),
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

// onLink opens the form of the link's address under the toolbar (LinkForm).
function Toolbar({ editor, disabled, onLink, onAttach }) {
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
    [Link, LINK_LABEL, state.link, onLink],
    ...(onAttach ? [[Paperclip, t('Attach a file or a screenshot (you can also paste or drop one)'), false, onAttach]] : []),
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

// The address of a link, asked in place under the toolbar. The field starts with the link's address, or with the
// start of one, selected to type over. Enter applies it and an empty address removes the link; Escape (or Cancel)
// leaves the link as it was, and the Escape stops here: the window around the editor stays open. An address that
// cannot be a link (onApply answers false) keeps the form open and says so under the field. No <form>: the editor
// often sits in a form of its own (the Edit form of a task), and Enter here sends nothing of it.
function LinkForm({ address, linked, onApply, onClose }) {
  const [href, setHref] = useState(address);
  const [refused, setRefused] = useState(false);
  const field = useRef(null);
  const problem = useId();
  useEffect(() => {
    field.current?.focus();
    field.current?.select();
  }, []);
  function apply(value) {
    if (onApply(value) === false) {
      setRefused(true);
      field.current?.focus();
    }
  }
  return (
    <div className="md-link-form"
      onKeyDown={(e) => {
        if (e.key !== 'Escape' || e.nativeEvent.isComposing) return;
        e.preventDefault();
        e.stopPropagation();
        onClose();
      }}>
      <input ref={field} type="text" inputMode="url" value={href}
        onChange={(e) => {
          setHref(e.target.value);
          setRefused(false);
        }}
        aria-label={t('Link address')} placeholder={LINK_START} spellCheck={false} autoComplete="off"
        aria-invalid={refused || undefined} aria-describedby={refused ? problem : undefined}
        onKeyDown={(e) => {
          if (e.key !== 'Enter' || e.nativeEvent.isComposing) return;
          e.preventDefault();
          e.stopPropagation();
          apply(href.trim());
        }} />
      <button type="button" className="btn small primary" onClick={() => apply(href.trim())}>{t('Apply')}</button>
      {linked && <button type="button" className="btn small" onClick={() => apply('')}>{t('Remove link')}</button>}
      <button type="button" className="btn small" onClick={onClose}>{t('Cancel')}</button>
      {refused && (
        <p id={problem} className="md-link-problem" role="alert">
          {t('This address cannot be a link. Use a web address, an e-mail address or a place in the app.')}
        </p>
      )}
    </div>
  );
}

// onAttach(file) sends a file and answers the attachment (src/attachments.mjs): with it, a screenshot pasted (Ctrl+V)
// or a file dropped into the text, or picked with the paper clip, is attached to the task and shows in the text, a
// picture in place and another file as a link (TEN-132).
export default function MarkdownEditor({ value, onChange, onSubmit, placeholder, disabled, label, onAttach }) {
  const [source, setSource] = useState(false);
  // Files being sent and the refusal of the last one, under the editor.
  const [sending, setSending] = useState(0);
  const [refusal, setRefusal] = useState('');
  const attach = useRef(null);
  const picker = useRef(null);
  const latest = useRef(value);
  latest.current = value;
  // The link whose address is asked (LinkForm): its address, whether there is a link already, and a number that
  // opens the form anew when it is asked for again.
  const [linking, setLinking] = useState(null);
  const emitted = useRef(value);
  const submit = useRef(onSubmit);
  submit.current = onSubmit;
  const openLink = useRef(null);
  // The selection the source takes once its new text is on the page (Ctrl/Cmd+K there).
  const sourceArea = useRef(null);
  const sourceSelection = useRef(null);
  const editor = useEditor({
    extensions: extensions(placeholder || ''),
    content: value,
    contentType: 'markdown',
    editable: !disabled,
    editorProps: {
      attributes: { 'aria-label': label || t('Text editor'), role: 'textbox', 'aria-multiline': 'true' },
      // A pasted or dropped file goes to the task; pasted text stays the editor's own.
      handlePaste: (view, event) => {
        const files = filesOf(event.clipboardData);
        if (!files.length || !attach.current) return false;
        event.preventDefault();
        attach.current(files, null);
        return true;
      },
      handleDrop: (view, event, slice, moved) => {
        const files = moved ? [] : filesOf(event.dataTransfer);
        if (!files.length || !attach.current) return false;
        event.preventDefault();
        attach.current(files, view.posAtCoords({ left: event.clientX, top: event.clientY })?.pos ?? null);
        return true;
      },
      handleKeyDown: (view, event) => {
        if (event.key === 'Enter' && (event.ctrlKey || event.metaKey) && submit.current) {
          event.preventDefault();
          submit.current();
          return true;
        }
        if (isLinkChord(event)) {
          event.preventDefault();
          openLink.current?.();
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
  openLink.current = () => {
    if (!editor || disabled) return;
    const href = editor.getAttributes('link').href;
    setLinking((open) => ({ address: href || LINK_START, linked: Boolean(href), asked: (open?.asked || 0) + 1 }));
  };
  // Sends files and puts them into the text: at pos (a drop) or at the selection. In the source, as a place holder at
  // once and the Markdown when the file is in (attachFiles).
  attach.current = onAttach && !disabled ? (files, pos) => {
    setRefusal('');
    setSending((n) => n + files.length);
    const done = () => setSending((n) => n - 1);
    if (source || !editor) {
      const area = sourceArea.current;
      attachFiles(files, {
        upload: (file) => onAttach(file).finally(done),
        update: (change) => {
          latest.current = change(latest.current || '');
          onChange(latest.current);
        },
        selection: () => (area ? { start: area.selectionStart, end: area.selectionEnd } : {}),
        onCaret: (caret) => {
          sourceSelection.current = null;
          requestAnimationFrame(() => area?.setSelectionRange(caret, caret));
        },
        onError: (err, file) => setRefusal(t('{name} was not attached: {reason}', { name: fileName(file), reason: err.message })),
      });
      return;
    }
    let at = pos ?? editor.state.selection.to;
    for (const file of files) {
      const name = fileName(file);
      onAttach(file).then((attachment) => {
        const size = editor.state.doc.content.size;
        const where = Math.max(0, Math.min(at, size));
        const node = String(attachment.mime || '').startsWith('image/')
          ? { type: 'image', attrs: { src: attachment.url, alt: attachment.name } }
          : { type: 'text', text: attachment.name, marks: [{ type: 'link', attrs: { href: attachment.url } }] };
        // A space on each side keeps the file apart from the words around it.
        const lead = /\S/.test(editor.state.doc.textBetween(Math.max(0, where - 1), where)) ? [{ type: 'text', text: ' ' }] : [];
        editor.chain().focus().insertContentAt(where, [...lead, node, { type: 'text', text: ' ' }]).run();
        at = Math.min(where + lead.length + 2, editor.state.doc.content.size);
      }, (err) => setRefusal(t('{name} was not attached: {reason}', { name, reason: err.message }))).finally(done);
    }
  } : null;
  function pickFiles() {
    picker.current?.click();
  }
  // A change from outside (e.g. clearing after sending, or an edit of the source) reaches the editor.
  useEffect(() => {
    if (!editor || value === emitted.current) return;
    emitted.current = value;
    editor.commands.setContent(value || '', { contentType: 'markdown', emitUpdate: false });
  }, [editor, value]);
  useEffect(() => {
    editor?.setEditable(!disabled);
  }, [editor, disabled]);
  useLayoutEffect(() => {
    const area = sourceArea.current;
    const next = sourceSelection.current;
    if (!area || !next || area.value !== next.text) return;
    sourceSelection.current = null;
    area.setSelectionRange(next.start, next.end);
  }, [value, source]);
  if (!editor) return null;

  // LinkForm goes and the focus comes back to the text, at its selection. The focus moves first, while the form is
  // still on the page, so it never falls to the page's body in between: tiptap's focus command would only move it
  // at the next frame.
  function leaveLinkForm() {
    editor.view.focus();
    setLinking(null);
  }
  // The address typed in LinkForm, made a link's address by linkAddress (src/textEdits.mjs): on the link the caret is
  // in or on the selected text; with nothing selected the typed address goes in as the link's text. An empty address
  // removes the link. The focus goes back to the editor, at the link; an address that cannot be a link answers false
  // and the form stays.
  function applyLink(typed) {
    const href = typed ? linkAddress(typed) : '';
    if (href === null) return false;
    leaveLinkForm();
    const chain = editor.chain().focus().extendMarkRange('link');
    if (!href) chain.unsetLink().run();
    else if (editor.state.selection.empty && !editor.isActive('link')) {
      chain.insertContent({ type: 'text', text: typed, marks: [{ type: 'link', attrs: { href } }] }).run();
    } else chain.setLink({ href }).run();
    return true;
  }
  // Ctrl/Cmd+K in the source: the selection becomes a link's text, or the link under it gets its address selected.
  function linkInSource(area) {
    const done = wrapLink(area.value, area.selectionStart, area.selectionEnd);
    if (done.text === area.value) {
      area.setSelectionRange(done.start, done.end);
      return;
    }
    sourceSelection.current = done;
    onChange(done.text);
  }

  return (
    <div className={'md-editor' + (disabled ? ' disabled' : '')}>
      <div className="md-editor-bar">
        {source ? <span className="md-editor-mode">{t('Markdown source')}</span>
          : <Toolbar editor={editor} disabled={disabled} onLink={() => openLink.current?.()} onAttach={onAttach ? pickFiles : null} />}
        <button type="button" className={'md-source-toggle' + (source ? ' on' : '')} aria-pressed={source}
          title={source ? t('Back to the editor') : t('Edit the Markdown source')}
          onClick={() => {
            setLinking(null);
            setSource((v) => !v);
          }}>
          <FileCode size={14} aria-hidden="true" /> Markdown
        </button>
      </div>
      {linking && !source && (
        <LinkForm key={linking.asked} address={linking.address} linked={linking.linked} onApply={applyLink} onClose={leaveLinkForm} />
      )}
      {source ? (
        <textarea ref={sourceArea} data-own-keys="mod+k" className="md-editor-source" value={value}
          onPaste={(e) => {
            const files = filesOf(e.clipboardData);
            if (!files.length || !attach.current) return;
            e.preventDefault();
            attach.current(files, null);
          }}
          onDrop={(e) => {
            const files = filesOf(e.dataTransfer);
            if (!files.length || !attach.current) return;
            e.preventDefault();
            attach.current(files, null);
          }}
          aria-label={(label || t('Text editor')) + ' (Markdown)'} disabled={disabled} onChange={(e) => onChange(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' && (e.ctrlKey || e.metaKey) && onSubmit) {
              e.preventDefault();
              onSubmit();
            } else if (isLinkChord(e.nativeEvent)) {
              e.preventDefault();
              linkInSource(e.currentTarget);
            }
          }} />
      ) : (
        <EditorContent editor={editor} className="md-editor-content md" data-own-keys="mod+k" />
      )}
      {onAttach && (
        <input ref={picker} type="file" multiple hidden tabIndex={-1} aria-hidden="true"
          accept="image/png,image/jpeg,image/gif,image/webp,application/pdf,.txt,.md,.log,.json,.csv,.yaml,.yml,.diff,.patch"
          onChange={(e) => {
            const files = Array.from(e.target.files || []);
            e.target.value = '';
            if (files.length) attach.current?.(files, null);
          }} />
      )}
      {sending > 0 && <div className="md-editor-attach" role="status">{tn('Uploading {count} file…', 'Uploading {count} files…', sending)}</div>}
      {refusal && <div className="md-editor-attach md-editor-refusal" role="alert">{refusal}</div>}
      {onSubmit && <div className="md-editor-foot">{t('Ctrl+Enter sends. You can also write Markdown, e.g. **text**, - [ ] task.')}</div>}
    </div>
  );
}
