import React, { lazy, Suspense, useCallback, useEffect, useRef, useState } from 'react';
import { FileText, Paperclip, Trash2 } from 'lucide-react';
import { api } from './request.mjs';
import { language, t, tn } from './i18n.mjs';
import { ATTACHMENT_URL, filesOf, formatSize, uploadAttachment } from './attachments.mjs';
import { useConfirm } from './shell/ConfirmDialog.jsx';

const ImageViewer = lazy(() => import('./ImageViewer.jsx'));

const when = (time) => (time ? new Date(time).toLocaleString(language, { dateStyle: 'short', timeStyle: 'short' }) : '');

// useAttachments are the files of a task (TEN-132): items as the server lists them, upload(file) that sends one and
// answers it, remove(id). revision reloads the list when the project changes (an agent added a file and wrote about
// it).
export function useAttachments(projectId, taskId, revision) {
  const [items, setItems] = useState([]);
  useEffect(() => {
    let live = true;
    const query = new URLSearchParams({ project_id: projectId, task_id: String(taskId) });
    api('/api/attachments?' + query)
      .then((data) => live && setItems(data.items || []))
      .catch(() => {});
    return () => {
      live = false;
    };
  }, [projectId, taskId, revision]);
  const upload = useCallback(async (file) => {
    const added = await uploadAttachment(projectId, taskId, file);
    setItems((list) => [...list.filter((item) => item.id !== added.id), added]);
    return added;
  }, [projectId, taskId]);
  const remove = useCallback(async (id) => {
    await api('/api/attachments/delete', { project_id: projectId, id });
    setItems((list) => list.filter((item) => item.id !== id));
  }, [projectId]);
  // send uploads files to the list only (a drop on the task window, Attach): how many are on their way and why the
  // last one was refused show under the list.
  const [sending, setSending] = useState(0);
  const [refusal, setRefusal] = useState('');
  const send = useCallback(async (list) => {
    setRefusal('');
    setSending((n) => n + list.length);
    await Promise.all(list.map((file) =>
      upload(file).catch((err) => setRefusal(t('{name} was not attached: {reason}', { name: file.name, reason: err.message })))
        .finally(() => setSending((n) => n - 1))));
  }, [upload]);
  return { items, upload, remove, send, sending, refusal, setRefusal };
}

// The files of a task under its description: a thumbnail of each picture, which opens in full size, and a link to
// download every other file, with its size, author and time. A file dropped on the task window, or picked with
// Attach, comes here; one pasted into a comment or the description is listed here too.
export default function TaskAttachments({ files, canEdit, busy }) {
  const [viewing, setViewing] = useState(null);
  const picker = useRef(null);
  const [confirmDialog, askToConfirm] = useConfirm();
  const { send, sending, refusal, setRefusal } = files;
  async function remove(item) {
    const yes = await askToConfirm({
      title: t('Remove the attachment “{name}”?', { name: item.name }),
      body: t('A comment or the description that shows it will show a missing picture or link.'),
      confirmLabel: t('Remove'),
      danger: true,
    });
    if (!yes) return;
    try {
      await files.remove(item.id);
    } catch (err) {
      setRefusal(err.message);
    }
  }
  if (!files.items.length && !canEdit) return null;
  return (
    <section className="cu-card cu-attachments" aria-label={t('Attachments')}>
      <div className="cu-card-head cu-attachments-head">
        <h4><Paperclip size={13} aria-hidden="true" /> {t('Attachments')} {files.items.length > 0 && <b>{files.items.length}</b>}</h4>
        {canEdit && (
          <button type="button" className="btn small" disabled={busy} onClick={() => picker.current?.click()}>
            <Paperclip size={13} aria-hidden="true" /> {t('Attach')}
          </button>
        )}
        {canEdit && (
          <input ref={picker} type="file" multiple hidden tabIndex={-1} aria-hidden="true"
            accept="image/png,image/jpeg,image/gif,image/webp,application/pdf,.txt,.md,.log,.json,.csv,.yaml,.yml,.diff,.patch"
            onChange={(e) => {
              const list = Array.from(e.target.files || []);
              e.target.value = '';
              if (list.length) send(list);
            }} />
        )}
      </div>
      {files.items.length > 0 ? (
        <ul className="cu-attachments-list">
          {files.items.map((item) => {
            const picture = String(item.mime).startsWith('image/');
            const url = item.url || ATTACHMENT_URL + item.id;
            return (
              <li key={item.id} className="cu-attachment">
                {picture ? (
                  <button type="button" className="cu-attachment-thumb" aria-label={t('Open the picture {name}', { name: item.name })}
                    onClick={() => setViewing(item)}>
                    <img src={url} alt="" loading="lazy" />
                  </button>
                ) : (
                  <a className="cu-attachment-thumb cu-attachment-file" href={url} download={item.name} aria-hidden="true" tabIndex={-1}>
                    <FileText size={22} />
                  </a>
                )}
                <div className="cu-attachment-meta">
                  <a href={url} download={picture ? undefined : item.name} target={picture ? '_blank' : undefined}
                    rel="noopener noreferrer" className="cu-attachment-name" title={item.name}>{item.name}</a>
                  <span className="muted">{formatSize(item.size)} · {item.author} · {when(item.created)}</span>
                </div>
                {canEdit && (
                  <button type="button" className="cu-attachment-remove" disabled={busy}
                    aria-label={t('Remove {name}', { name: item.name })}
                    title={t('Remove')} onClick={() => remove(item)}>
                    <Trash2 size={13} aria-hidden="true" />
                  </button>
                )}
              </li>
            );
          })}
        </ul>
      ) : (
        <p className="cu-attachments-empty muted">{t('Drop files here, or paste a screenshot into a comment or the description.')}</p>
      )}
      {sending > 0 && <p className="cu-attachments-status" role="status">{tn('Uploading {count} file…', 'Uploading {count} files…', sending)}</p>}
      {refusal && <p className="cu-attachments-status cu-attachments-refusal" role="alert">{refusal}</p>}
      {viewing && (
        <Suspense fallback={null}>
          <ImageViewer src={viewing.url || ATTACHMENT_URL + viewing.id} alt={viewing.name} onClose={() => setViewing(null)} />
        </Suspense>
      )}
      {confirmDialog}
    </section>
  );
}

// dropTarget are the handlers that let a file dropped anywhere on the task window come to its attachments; a drop
// that an editor or the comment box took (defaultPrevented) stays theirs.
export function dropTarget(files, enabled) {
  if (!enabled) return {};
  return {
    onDragOver: (e) => {
      if (Array.from(e.dataTransfer?.types || []).includes('Files')) e.preventDefault();
    },
    onDrop: (e) => {
      if (e.defaultPrevented) return;
      const list = filesOf(e.dataTransfer);
      if (!list.length) return;
      e.preventDefault();
      files.send(list);
    },
  };
}
