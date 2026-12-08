// Pure helpers for people, agent connections and the owner's view of work. Tested in tests/team.test.mjs.
import { language, t } from './i18n.mjs';
import { isClosed } from './tasks/status.mjs';

// An address from server data becomes a link only when it is a plain http(s) address.
export const safeUrl = (url) => (/^https?:\/\//.test(String(url || '')) ? url : undefined);

// The owner's name until they give theirs.
export const LOCAL_REVIEWER = 'Local reviewer';
// Drafts and decisions saved under the name from before the translation still count as the owner's.
const LOCAL_REVIEWER_NAMES = new Set([LOCAL_REVIEWER, 'Recenzent lokalny']);
export const isLocalReviewer = (name) => LOCAL_REVIEWER_NAMES.has(name);

export const WORK_FILTERS = [
  ['all', t('All')],
  ['waiting', t('Waiting for me')],
  ['mine', t('Mine')],
  ['agents', t('Agents')],
];

// A result waits for the owner unless the task names another reviewer.
export function waitsFor(task, me) {
  return task.status === 'review' && (!task.reviewer || task.reviewer === me);
}

// Where each mention of a comment stands, as team.mention_state on the server: comment_id -> [[name, state]].
// answered: the member replied in the comment's thread; seen or done: they marked it; otherwise open.
export function mentionStates(events) {
  const result = new Map();
  (events || []).forEach((event, index) => {
    if (event.event !== 'task_comment' || !event.mentions?.length || !event.comment_id || event.deleted_at) return;
    const root = event.reply_to || event.comment_id;
    const later = events.slice(index + 1);
    result.set(
      event.comment_id,
      event.mentions.map((name) => {
        const replied = later.some((e) => e.event === 'task_comment' && e.actor === name && !e.deleted_at &&
          e.task_id === event.task_id && e.reply_to === root);
        return [name, replied ? 'answered' : event.mention_states?.[name]?.state || 'open'];
      }),
    );
  });
  return result;
}

// Tasks with mentions of agents still waiting for them: task_id -> names.
export function openAgentMentions(events, members) {
  const agents = new Set((members || []).filter((m) => m.kind === 'agent' && !m.revoked).map((m) => m.name));
  const byTask = new Map();
  const states = mentionStates(events);
  for (const event of events || []) {
    for (const [name, state] of states.get(event.comment_id) || []) {
      if (!agents.has(name) || !['open', 'seen'].includes(state)) continue;
      if (!byTask.has(event.task_id)) byTask.set(event.task_id, []);
      byTask.get(event.task_id).push(name);
    }
  }
  return byTask;
}

export function waitingCount(tasks, me) {
  return (tasks || []).filter((task) => waitsFor(task, me)).length;
}

export function openQuestions(questions) {
  return (questions || []).filter((q) => q.status === 'open');
}

// What waits for the owner in a project: results to accept and questions from agents.
export function waitingTotal(project, me) {
  return waitingCount(project?.tasks, me) + openQuestions(project?.questions).length;
}

// Questions about one map element or task: open ones first, then the newest.
export function questionsFor(questions, { elementId, taskId } = {}) {
  return (questions || [])
    .filter((q) => (elementId && q.element_id === elementId) || (taskId && q.task_id === taskId))
    .sort((a, b) => (b.status === 'open') - (a.status === 'open') || b.asked_at.localeCompare(a.asked_at));
}

// A map element as people read it. An arrow without its own label is named by the steps it joins.
export function elementName(element, labelOf = (id) => id) {
  if (element.label) return element.label;
  return element.source ? labelOf(element.source) + ' → ' + labelOf(element.target) : element.id;
}

export function memberByName(members, name) {
  if (!name) return null;
  const key = name.toLocaleLowerCase('pl');
  return (members || []).find((m) => m.name.toLocaleLowerCase('pl') === key) || null;
}

// The tasks of a view of the Team work page. Mine and Agents hold open work only: a done or a canceled task is closed.
export function filterTasks(tasks, filter, { me, members } = {}) {
  if (filter === 'waiting') return tasks.filter((task) => waitsFor(task, me));
  if (filter === 'mine') return tasks.filter((task) => task.owner === me && !isClosed(task.status));
  if (filter === 'agents')
    return tasks.filter((task) => memberByName(members, task.owner)?.kind === 'agent' && !isClosed(task.status));
  return tasks;
}

// Work grouped by assignee: the owner first, then people and agents by name, unassigned work last.
export function groupByOwner(tasks, me) {
  const groups = new Map();
  for (const task of tasks) {
    const key = task.owner || '';
    if (!groups.has(key)) groups.set(key, []);
    groups.get(key).push(task);
  }
  const rank = (name) => (name === me ? 0 : name ? 1 : 2);
  return [...groups].sort(([a], [b]) => rank(a) - rank(b) || a.localeCompare(b, language));
}

export function initials(name) {
  const words = (name || '').trim().split(/\s+/).filter(Boolean);
  if (!words.length) return '?';
  return (words.length > 1 ? words[0][0] + words.at(-1)[0] : words[0].slice(0, 2)).toLocaleUpperCase('pl');
}

export function sinceText(time, now = Date.now()) {
  if (!time) return t('has not connected yet');
  const seconds = Math.max(0, (now - new Date(time).getTime()) / 1000);
  if (seconds < 120) return t('a moment ago');
  if (seconds < 3600) return t('{minutes} min ago', { minutes: Math.floor(seconds / 60) });
  if (seconds < 86400) return t('{hours} h ago', { hours: Math.floor(seconds / 3600) });
  const days = Math.floor(seconds / 86400);
  if (days === 1) return t('yesterday');
  if (days < 7) return t('{days} days ago', { days });
  return new Date(time).toLocaleDateString(language);
}

// How to connect a client to a new agent connection. Claude Code keeps the header in its own
// configuration of the current directory; Codex reads the token from an environment variable.
export function connectionSnippets(origin, token) {
  const url = origin + '/mcp';
  return {
    claude: `claude mcp add --transport http tenetmap ${url} --header "Authorization: Bearer ${token}"`,
    codex: `[mcp_servers.tenetmap]\nurl = "${url}"\nbearer_token_env_var = "TENETMAP_TOKEN"`,
    env: `export TENETMAP_TOKEN="${token}"`,
  };
}

export function taskHistory(history, taskId) {
  return (history || []).filter((event) => event.task_id === taskId);
}

// The approved draft that produced a revision, to show what changed in a rule.
export function proposalForRevision(history, revision) {
  return (history || []).find((event) => event.event === 'approved' && event.revision === revision)?.proposal_id || null;
}

export const TASK_EVENTS = {
  task_created: t('Task created'),
  task_claimed: t('Task claimed'),
  task_updated: t('State changed'),
  task_result: t('Result reported'),
  task_changes_requested: t('Changes requested'),
  task_accepted: t('Result accepted'),
  task_comment: t('Comment'),
  task_edited: t('Task edited'),
  task_reopened: t('Task reopened'),
  task_canceled: t('Task canceled'),
  task_deleted: t('Task deleted'),
  task_restored: t('Task restored from the trash'),
  task_checked: t('Checklist item'),
  task_checklist_added: t('Checklist items added'),
  task_agent_review: t('Agent review'),
  task_change_proposed: t('Change proposed'),
  task_change_accepted: t('Proposed change accepted'),
  task_change_rejected: t('Proposed change rejected'),
  question_asked: t('Question from the agent'),
  question_answered: t('Answer to the question'),
  question_dismissed: t('Question closed without an answer'),
};

export const VERDICTS = {
  ok: t('OK'),
  concerns: t('Concerns'),
  blocking: t('Blocking'),
};
export const REVIEW_STAGES = { plan: t('Plan'), result: t('Result') };

// The agent's review that speaks about the task as it is now: of its result in To review, else of its plan.
export function currentReview(task) {
  const reviews = task.agent_reviews || [];
  const stage = task.status === 'review' ? 'result' : task.status === 'todo' ? 'plan' : null;
  if (!stage) return null;
  for (let i = reviews.length - 1; i >= 0; i--) {
    const review = reviews[i];
    if (review.stage !== stage) continue;
    if (stage === 'result') return review.request_id === task.result_request_id ? review : null;
    return review.time >= (task.planned_at || '') ? review : null;
  }
  return null;
}
