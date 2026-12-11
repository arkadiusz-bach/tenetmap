import { t } from './i18n.mjs';

// Files attached to a task (TEN-132), as GitHub, Jira and Linear take them: a screenshot pasted (Ctrl+V) or a file
// dropped into the text of a comment or a description is sent at once, and the text gets the Markdown that shows it,
// a picture in place for an image and a link for another file. Kept apart from the components so it can be tested.

// The address of an attachment without its id; the server links an attachment as ATTACHMENT_URL + id.
export const ATTACHMENT_URL = '/api/attachments/';

// The largest file the server takes (internal/attachments MaxFileBytes): a larger one is refused here at once.
export const MAX_FILE_BYTES = 10 * 1024 * 1024;

// isAttachment tells whether an address is a file attached in this app.
export function isAttachment(src) {
  return typeof src === 'string' && src.startsWith(ATTACHMENT_URL);
}

// The files of a paste or a drop (a ClipboardEvent's clipboardData or a DragEvent's dataTransfer). Text that is
// pasted or dropped gives none, so the editor handles it as before.
export function filesOf(transfer) {
  if (!transfer) return [];
  const files = [];
  for (const item of Array.from(transfer.items || [])) {
    if (item.kind === 'file') {
      const file = item.getAsFile?.();
      if (file) files.push(file);
    }
  }
  if (!files.length) files.push(...Array.from(transfer.files || []));
  return files;
}

const pad = (n) => String(n).padStart(2, '0');

// The name a file is sent under. A screenshot from the clipboard has no name of its own (browsers call it image.png),
// so it becomes "Screenshot YYYY-MM-DD HH.MM.SS.png" in the reader's language, which tells one from another.
export function fileName(file, now = new Date()) {
  const name = String(file?.name || '').trim();
  const type = String(file?.type || '');
  if (name && !/^image\.(png|jpe?g|gif|webp)$/i.test(name)) return name;
  const ext = { 'image/png': 'png', 'image/jpeg': 'jpg', 'image/gif': 'gif', 'image/webp': 'webp' }[type]
    || (name.split('.').pop() || 'png');
  const stamp = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())} ` +
    `${pad(now.getHours())}.${pad(now.getMinutes())}.${pad(now.getSeconds())}`;
  return `${t('Screenshot {time}', { time: stamp })}.${ext}`;
}

// The text of a link that Markdown would end early.
function label(name) {
  return String(name).replace(/([\\[\]])/g, '\\$1');
}

// The Markdown of an attachment: the server's own, or one made like it.
export function attachmentMarkdown(attachment) {
  if (attachment?.markdown) return attachment.markdown;
  const link = `[${label(attachment.name)}](${ATTACHMENT_URL}${attachment.id})`;
  return String(attachment.mime || '').startsWith('image/') ? '!' + link : link;
}

// The text that holds the place of a file while it is sent; number makes it unique in the text.
export function uploadingText(name, number) {
  return `[${label(t('Uploading {name}…', { name }))}](#uploading-${number})`;
}

// insertBlock puts a block of text (an attachment's Markdown) at the selection of a plain text field, on a line of its
// own, and answers the new text with the caret after the block.
export function insertBlock(text, start, end, block) {
  const value = String(text ?? '');
  const from = Math.max(0, Math.min(start ?? value.length, value.length));
  const to = Math.max(from, Math.min(end ?? from, value.length));
  const before = value.slice(0, from);
  const after = value.slice(to);
  const lead = before && !before.endsWith('\n') ? '\n' : '';
  const trail = after.startsWith('\n') ? '' : '\n';
  const next = before + lead + block + trail + after;
  return { text: next, caret: before.length + lead.length + block.length + trail.length };
}

// replacePlaceholder swaps the place holder of a file for its Markdown when it has been sent, or takes it away when
// sending failed (block ''). A text in which the person removed the place holder meanwhile stays as it is.
export function replacePlaceholder(text, placeholder, block) {
  const value = String(text ?? '');
  const at = value.indexOf(placeholder);
  if (at < 0) return value;
  if (block) return value.slice(0, at) + block + value.slice(at + placeholder.length);
  let after = value.slice(at + placeholder.length);
  if (after.startsWith('\n')) after = after.slice(1);
  return value.slice(0, at) + after;
}

// formatSize is a size in bytes for people: 512 B, 12 KB, 3.4 MB.
export function formatSize(bytes) {
  const n = Number(bytes) || 0;
  if (n < 1024) return `${n} B`;
  if (n < 1024 * 1024) return `${Math.round(n / 1024)} KB`;
  return `${(n / (1024 * 1024)).toFixed(1)} MB`;
}

// uploadAttachment sends a file to a task and answers the attachment as the server stored it. A file over the limit
// is refused before it is sent; the server's refusal (a type it does not take, the limit of the project) comes as an
// Error with its message.
export async function uploadAttachment(projectId, taskId, file, fetcher = globalThis.fetch) {
  if (file.size > MAX_FILE_BYTES) {
    throw new Error(t('The file is larger than {limit} MB.', { limit: MAX_FILE_BYTES / (1024 * 1024) }));
  }
  const query = new URLSearchParams({ project_id: projectId, task_id: String(taskId), name: fileName(file) });
  let res;
  try {
    res = await fetcher('/api/attachments?' + query, {
      method: 'POST',
      headers: { 'Content-Type': 'application/octet-stream' },
      body: file,
    });
  } catch {
    throw Object.assign(new Error(t('Connection error.')), { status: 0 });
  }
  let data;
  try {
    data = await res.json();
  } catch {
    throw Object.assign(new Error(t('Connection error.')), { status: res.status });
  }
  if (!res.ok) throw Object.assign(new Error(data?.error || t('Connection error.')), { status: res.status });
  return data;
}

// attachFiles sends files into a plain text field as GitHub does: a place holder at the selection at once, then the
// Markdown of the file in its place. update(change) changes the field's text with change(text) → text (a React state
// setter takes it as it is); selection() is the field's selection { start, end } when the files came; onCaret(caret)
// hears where the caret goes after the place holders, onError(err, file) a refusal. It answers when every file is done.
let uploads = 0;
export async function attachFiles(files, { upload, update, selection, onCaret, onError }) {
  if (!files.length) return;
  const sel = selection?.() || {};
  const placeholders = files.map((file) => uploadingText(fileName(file), ++uploads));
  // One change puts every place holder in, each on its own line, so the change stays the same however often React
  // runs it.
  update((text) => {
    const placed = insertBlock(text, sel.start, sel.end, placeholders.join('\n'));
    onCaret?.(placed.caret);
    return placed.text;
  });
  const jobs = files.map((file, i) => {
    const placeholder = placeholders[i];
    return (
      upload(file).then(
        (attachment) => update((text) => replacePlaceholder(text, placeholder, attachmentMarkdown(attachment))),
        (err) => {
          update((text) => replacePlaceholder(text, placeholder, ''));
          onError?.(err, file);
        },
      )
    );
  });
  await Promise.all(jobs);
}

// uploadingInto tells whether a text still holds the place of a file on its way: such a text is not sent yet.
export function uploadingInto(text) {
  return /\]\(#uploading-\d+\)/.test(String(text ?? ''));
}
