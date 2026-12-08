// The requests of the agents' memory and of the knowledge handed with a task or a map element (the owner's routes
// /api/atlas/memories… and /api/atlas/knowledge of internal/server/atlas.go; camelCase JSON). Every write names the
// note's project (projectId): the server refuses a note of a project the map does not have. A refusal reaches the
// caller as an Error with the server's own, translated text and the HTTP status. Tested in tests/notes.test.mjs.
import { t } from '../i18n.mjs';
import { noteBody, noteQuery } from './notes.mjs';

async function call(url, body) {
  let response;
  try {
    response = await fetch(
      url,
      body === undefined ? {} : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
    );
  } catch {
    throw new Error(t('Connection error.'));
  }
  let data = null;
  try {
    data = await response.json();
  } catch {
    // An answer that is not JSON (a server without the route) leaves only its status.
  }
  if (!response.ok) {
    const message = typeof data?.error === 'string' && data.error ? data.error : t('Connection error.');
    throw Object.assign(new Error(message), { status: response.status });
  }
  return data;
}

// The notes of a project that match a filter of the memory page (noteQuery), newest first as the server keeps them.
export async function listNotes(projectId, filter) {
  const notes = await call('/api/atlas/memories?' + noteQuery(projectId, filter));
  return Array.isArray(notes) ? notes : [];
}

// What an agent is handed with a task ({task}) or a map element ({element}): {notes?, pages?, artifacts?}, the object
// get_task, claim_task and get_element_context add under knowledge. Nothing known is {}.
export async function readKnowledge(projectId, { task, element } = {}) {
  const query = new URLSearchParams({ project: projectId });
  if (task) query.set('task', task);
  else if (element) query.set('element', element);
  const knowledge = await call('/api/atlas/knowledge?' + query);
  return knowledge && typeof knowledge === 'object' && !Array.isArray(knowledge) ? knowledge : {};
}

// values: {category, title, content, taskId?, elementId?, tags?} (see noteBody). The answer is the saved note.
export const createNote = (projectId, values) => call('/api/atlas/memories', noteBody(projectId, values));
// A change of the fields values has. updatedAt: the updatedAt of the note the change was made on; the server then
// refuses the change (409) when someone changed the note meanwhile, instead of writing over what they wrote.
export const updateNote = (projectId, id, values, updatedAt) =>
  call('/api/atlas/memories', { ...noteBody(projectId, values, id), ...(typeof updatedAt === 'string' ? { expectedUpdatedAt: updatedAt } : {}) });

// A pinned note is handed to every agent of the project, whatever task it works on.
export const pinNote = (projectId, id, pinned) => call('/api/atlas/memories', { id, projectId, pinned: Boolean(pinned) });

// A resolved note stays for the record, but agents are no longer handed it and search leaves it out; reopening makes
// it active again.
export const resolveNote = (projectId, id) => call('/api/atlas/memories/resolve', { projectId, id });
export const reopenNote = (projectId, id) => call('/api/atlas/memories', { id, projectId, status: 'active' });

export const deleteNote = (projectId, id) => call('/api/atlas/memories/delete', { projectId, id });
