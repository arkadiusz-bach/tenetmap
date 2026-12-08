// The requests of the wiki's stored pages (the server's /api/atlas/pages routes). They have a fetch of their own,
// not the app's teamRequest: a refused save must keep its status, because 409 means someone saved the page
// meanwhile and the editor then offers the newer version instead of an error. The browser sends the page's Origin
// with each POST, as the server requires of the owner's writes.
import { t } from '../i18n.mjs';
import { changedFields, splitList } from './pages.mjs';

// A request the server refused (status: its HTTP status) or that did not reach it (status 0).
export class PageRequestError extends Error {
  constructor(message, status) {
    super(message);
    this.name = 'PageRequestError';
    this.status = status;
  }
}

const query = (params) =>
  new URLSearchParams(Object.entries(params).filter(([, value]) => value !== undefined && value !== null && value !== '')).toString();

// The body of a save of the editor's draft (draftFrom in pages.mjs), trimmed, with the version the draft was read at
// (0 for a new page), which the server checks. Without base every field goes, so emptied ones clear what the page
// had. With base (the fields of the version the draft was read at) only the fields the draft changed go: the server
// keeps a kind, summary, tags, related paths and task left out. It always takes the title and the body, so with newer
// (the page saved meanwhile, when saving over it) a title or body the draft did not change is newer's. That way
// saving over someone else's version writes only what this person changed.
export function saveBody(project, draft, { base = null, newer = null } = {}) {
  const changed = base ? new Set(changedFields(draft, base)) : null;
  const mine = (field) => !changed || changed.has(field);
  const body = { projectId: project, slug: String(draft.slug ?? '').trim() };
  if (mine('kind')) body.kind = draft.kind || 'wiki';
  body.title = mine('title') || !newer ? String(draft.title ?? '').trim() : newer.title;
  if (mine('summary')) body.summary = String(draft.summary ?? '').trim();
  body.body = mine('body') || !newer ? String(draft.body ?? '') : newer.body;
  if (mine('tags')) body.tags = splitList(draft.tags);
  if (mine('relatedPaths')) body.relatedPaths = splitList(draft.relatedPaths);
  if (mine('taskId')) body.taskId = String(draft.taskId ?? '').trim();
  body.baseVersion = draft.baseVersion ?? 0;
  body.note = String(draft.note ?? '').trim();
  return body;
}

// The body of a save that restores an older version of a page: its title, summary and body become the newest
// version, from the version the page is at now; the fields a revision does not keep stay as they are.
export function restoreBody(project, page, revision, note) {
  return {
    projectId: project,
    slug: page.slug,
    title: revision.title,
    summary: revision.summary ?? '',
    body: revision.body,
    baseVersion: page.version,
    note,
  };
}

// A save of the editor's draft from the version it was read at (base: its fields, see saveBody), or, when the user
// chose to save over a newer version, from over (that page): {saved}, the page as written, or {conflict: {message,
// newer}} when the page moved on meanwhile (409), newer being the page as it is now (null when it cannot be read).
// So a second save never writes over the first unseen: writing over it takes another call with over: newer, and
// then writes only what the draft changed. Other refusals throw. A new page (version 0) saved under the slug of an
// archived page brings that page back with its history, so its answer is past the first version: {saved, revived}.
export async function saveDraft(api, project, draft, { base = null, over = null } = {}) {
  try {
    const saved = await api.save(project, over ? { ...draft, baseVersion: over.version } : draft, { base, newer: over });
    const revived = !over && !(draft.baseVersion > 0) && Number(saved?.version) > 1;
    return revived ? { saved, revived } : { saved };
  } catch (error) {
    if (error.status !== 409) throw error;
    let newer = null;
    try {
      newer = await api.get(project, String(draft.slug ?? '').trim());
    } catch {
      // The message of the refusal says what happened.
    }
    return { conflict: { message: error.message, newer } };
  }
}

// The requests, over the given fetch (a test passes its own).
export function createPagesApi(fetcher = (...args) => globalThis.fetch(...args)) {
  async function request(path, body) {
    const init = body === undefined ? {} : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) };
    let response;
    try {
      response = await fetcher(path, init);
    } catch {
      throw new PageRequestError(t('Connection error.'), 0);
    }
    let data = null;
    try {
      data = await response.json();
    } catch {
      // A proxy's error page is not JSON.
    }
    if (!response.ok) throw new PageRequestError(data?.error || t('Connection error.'), response.status);
    return data;
  }
  return {
    // The catalog: the pages that are not archived, without bodies.
    list: (project, { kind = '', q = '' } = {}) => request('/api/atlas/pages?' + query({ project, kind, q })),
    // A page with its links, its newest revisions (all of them with all) and its drift.
    get: (project, slug, { all = false } = {}) => request('/api/atlas/page?' + query({ project, slug, revisions: all ? 'all' : '' })),
    // One saved version of a page, with its title, summary and body.
    version: (project, slug, version) => request('/api/atlas/page?' + query({ project, slug, version })),
    // The change log of the project's pages, newest first.
    log: (project, limit) => request('/api/atlas/pages/log?' + query({ project, limit })),
    save: (project, draft, options) => request('/api/atlas/pages', saveBody(project, draft, options)),
    restore: (project, page, revision, note) => request('/api/atlas/pages', restoreBody(project, page, revision, note)),
    archive: (project, slug) => request('/api/atlas/pages/archive', { projectId: project, slug }),
    // flags: {pinned} or {protected} (or both); a flag left out stays as it is.
    setFlags: (project, slug, flags) => request('/api/atlas/pages/protect', { projectId: project, slug, ...flags }),
    verify: (project, slug) => request('/api/atlas/pages/verify', { projectId: project, slug }),
  };
}

export const pagesApi = createPagesApi();
