// The requests of the project pages. Every change of the plan goes to POST /api/project/meta through the app's
// teamRequest (the page prop), which shows the server's message when it refuses, answers undefined then, and reloads
// the snapshot after a save, so a page never changes its data itself. A save answers the saved item; a delete
// answers {deleted, tasks?}. The shapes are those of internal/server/server.go (projectMeta) and
// internal/team/planning.go.
import { t } from '../i18n.mjs';

const META = '/api/project/meta';

const meta = (teamRequest, pid, action, rest) => teamRequest(META, { project_id: pid, action, ...rest });

// values: the keys of the about card to change ({summary, description, lead, status, start, target, icon, color});
// null or '' removes a key, the others stay as they are.
export const saveAbout = (teamRequest, pid, values) => meta(teamRequest, pid, 'about_save', { values });

// {health: 'on_track' | 'at_risk' | 'off_track', text} (Markdown).
export const postUpdate = (teamRequest, pid, values) => meta(teamRequest, pid, 'update_post', { values });
export const deleteUpdate = (teamRequest, pid, id) => meta(teamRequest, pid, 'update_delete', { update_id: id });

// {id?, name, target?, description?}: with id it changes that milestone, and '' clears target or description.
export const saveMilestone = (teamRequest, pid, values) => meta(teamRequest, pid, 'milestone_save', { values });
export const deleteMilestone = (teamRequest, pid, id) =>
  meta(teamRequest, pid, 'milestone_delete', { milestone_id: id });

// {id?, name?, start, end}: with id it changes that cycle (its number stays), and '' clears the name.
export const saveCycle = (teamRequest, pid, values) => meta(teamRequest, pid, 'cycle_save', { values });
export const deleteCycle = (teamRequest, pid, id) => meta(teamRequest, pid, 'cycle_delete', { cycle_id: id });

// Completes an iteration (cycle_complete, internal/team/iterations.go): its unfinished tasks go to to (an iteration's
// ID, or null for none; left out, the server picks the next iteration, else none), each task named in moves ({task
// ID: an iteration's ID or null}) to its own. The answer: {cycle, moved, update}.
export function completeCycle(teamRequest, pid, id, to, moves) {
  const rest = { cycle_id: id };
  if (to !== undefined) rest.to = to;
  if (moves && Object.keys(moves).length) rest.moves = moves;
  return meta(teamRequest, pid, 'cycle_complete', rest);
}

// The workspace list of projects (GET /api/projects, the owner's): [{id, name, key, revision, about?, counts, open,
// waiting, latest_update?, next_milestone?, current_cycle?}]. It only reads, so it needs no reload; a refusal
// throws an Error with the server's message and the status, a server that cannot be reached "Connection error." (in
// the reader's language, not the browser's English) with the status 0.
export async function fetchProjects(fetcher = globalThis.fetch) {
  let response;
  try {
    response = await fetcher('/api/projects');
  } catch {
    throw Object.assign(new Error(t('Connection error.')), { status: 0 });
  }
  let data = null;
  try {
    data = await response.json();
  } catch {
    data = null;
  }
  if (!response.ok || !data) {
    throw Object.assign(new Error(data?.error || t('Connection error.')), { status: response.status });
  }
  return Array.isArray(data.items) ? data.items : [];
}
