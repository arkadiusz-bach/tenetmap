import test from 'node:test';
import assert from 'node:assert/strict';
import {
  attachFiles, attachmentMarkdown, fileName, filesOf, formatSize, insertBlock, isAttachment, MAX_FILE_BYTES,
  replacePlaceholder, uploadAttachment, uploadingInto, uploadingText,
} from '../src/attachments.mjs';

// Files pasted or dropped into a text (TEN-132): each rule here has its own test.

test('a pasted screenshot gets a name with its time; a file keeps its own', () => {
  const at = new Date(2026, 11, 11, 18, 5, 9);
  assert.equal(fileName({ name: 'image.png', type: 'image/png' }, at), 'Screenshot 2026-12-11 18.05.09.png');
  assert.equal(fileName({ name: '', type: 'image/jpeg' }, at), 'Screenshot 2026-12-11 18.05.09.jpg');
  assert.equal(fileName({ name: 'board.png', type: 'image/png' }, at), 'board.png');
  assert.equal(fileName({ name: 'server.log', type: 'text/plain' }, at), 'server.log');
});

test('only files of a paste or a drop are taken; pasted text is left to the editor', () => {
  const file = { name: 'a.png' };
  assert.deepEqual(filesOf({ items: [{ kind: 'string' }, { kind: 'file', getAsFile: () => file }] }), [file]);
  assert.deepEqual(filesOf({ items: [{ kind: 'string' }], files: [] }), []);
  assert.deepEqual(filesOf({ files: [file] }), [file]);
  assert.deepEqual(filesOf(null), []);
});

test('a picture shows in place and another file is a link', () => {
  assert.equal(attachmentMarkdown({ id: 'x', name: 'a.png', mime: 'image/png' }), '![a.png](/api/attachments/x)');
  assert.equal(attachmentMarkdown({ id: 'x', name: 'log [1].txt', mime: 'text/plain' }), '[log \\[1\\].txt](/api/attachments/x)');
  assert.equal(attachmentMarkdown({ id: 'x', name: 'a', mime: 'image/png', markdown: 'server' }), 'server');
  assert.ok(isAttachment('/api/attachments/x'));
  assert.ok(!isAttachment('https://example.com/a.png'));
});

test('a file goes in on a line of its own at the selection', () => {
  assert.deepEqual(insertBlock('', 0, 0, 'B'), { text: 'B\n', caret: 2 });
  assert.deepEqual(insertBlock('see this', 8, 8, 'B'), { text: 'see this\nB\n', caret: 11 });
  assert.deepEqual(insertBlock('one\ntwo', 4, 4, 'B'), { text: 'one\nB\ntwo', caret: 6 });
  assert.deepEqual(insertBlock('replace ME here', 8, 10, 'B'), { text: 'replace \nB\n here', caret: 11 });
});

test('a place holder gives way to the file, or goes when the file is refused', () => {
  const holder = uploadingText('a.png', 7);
  assert.match(holder, /^\[Uploading a\.png…\]\(#uploading-7\)$/);
  assert.ok(uploadingInto('text\n' + holder));
  assert.ok(!uploadingInto('text [x](#uploading-)'));
  assert.equal(replacePlaceholder(`a\n${holder}\nb`, holder, '![a](/api/attachments/1)'), 'a\n![a](/api/attachments/1)\nb');
  assert.equal(replacePlaceholder(`a\n${holder}\nb`, holder, ''), 'a\nb');
  assert.equal(replacePlaceholder('edited away', holder, 'X'), 'edited away');
});

test('attachFiles puts place holders in at once and the Markdown when each file is in', async () => {
  let text = 'Bug:';
  const update = (change) => {
    text = change(text);
  };
  let caret = null;
  const errors = [];
  const done = attachFiles([{ name: 'image.png', type: 'image/png' }, { name: 'x.svg', type: 'image/svg+xml' }], {
    update,
    selection: () => ({ start: 4, end: 4 }),
    onCaret: (c) => (caret = c),
    onError: (err, file) => errors.push(`${file.name}: ${err.message}`),
    upload: (file) => (file.name === 'x.svg'
      ? Promise.reject(new Error('This type of file cannot be attached.'))
      : Promise.resolve({ id: 'id1', name: 'shot.png', mime: 'image/png' })),
  });
  assert.ok(uploadingInto(text), 'the place holders are in before the files are sent');
  assert.equal(caret, text.length);
  await done;
  assert.equal(text, 'Bug:\n![shot.png](/api/attachments/id1)\n');
  assert.deepEqual(errors, ['x.svg: This type of file cannot be attached.']);
});

test('the upload sends the bytes with the task and answers the server, or its refusal', async () => {
  const calls = [];
  const fetcher = async (url, init) => {
    calls.push({ url, init });
    return { ok: true, status: 200, json: async () => ({ id: 'id1' }) };
  };
  const file = { name: 'board.png', type: 'image/png', size: 10 };
  assert.deepEqual(await uploadAttachment('tenetmap', 'TEN-1', file, fetcher), { id: 'id1' });
  assert.equal(calls[0].url, '/api/attachments?project_id=tenetmap&task_id=TEN-1&name=board.png');
  assert.equal(calls[0].init.method, 'POST');
  assert.equal(calls[0].init.body, file);
  const refusing = async () => ({ ok: false, status: 400, json: async () => ({ error: 'The file is empty.' }) });
  await assert.rejects(uploadAttachment('p', 't', file, refusing), /The file is empty\./);
  let sent = false;
  await assert.rejects(uploadAttachment('p', 't', { name: 'big.png', size: MAX_FILE_BYTES + 1 }, async () => {
    sent = true;
  }), /larger than 10 MB/);
  assert.equal(sent, false, 'a file over the limit is not sent');
});

test('sizes read as people say them', () => {
  assert.equal(formatSize(512), '512 B');
  assert.equal(formatSize(12 * 1024), '12 KB');
  assert.equal(formatSize(3.4 * 1024 * 1024), '3.4 MB');
});
