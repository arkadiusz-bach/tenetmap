// Turns the event stream of a panel assistant run (GET /api/assistant) into what the
// panel shows: steps the agent took, its answer, and the drafts and tasks it created.
import { t } from './i18n.mjs';

export const TOOL_LABELS = {
  list_projects: t('Looks through the projects'),
  list_project_diagrams: t('Looks through the diagrams'),
  get_project: t('Reads the project'),
  get_project_map: t('Reads the project'),
  get_project_level: t('Reads a level of the System'),
  get_submap: t('Reads a level of the System'),
  get_rules: t('Reads the assumptions'),
  check_change: t('Checks the change against the assumptions'),
  get_element_context: t('Reads an element'),
  list_work: t('Looks through the tasks'),
  get_task: t('Reads a task'),
  create_task: t('Creates a task'),
  claim_task: t('Claims a task'),
  update_task: t('Changes a task'),
  comment_task: t('Comments on a task'),
  record_result: t('Reports a result'),
  ask_owner: t('Asks you a question'),
  get_question: t('Reads a question'),
  list_questions: t('Looks through the questions'),
  propose_change: t('Prepares a draft change'),
  propose_map_change: t('Prepares a draft change'),
  get_change_proposal: t('Reads a draft'),
  list_change_proposals: t('Looks through the drafts'),
};

export function toolLabel(tool) {
  return TOOL_LABELS[tool] || tool || t('Tool');
}

export function summarizeRun(events = [], state = 'running') {
  const steps = [];
  const texts = [];
  const drafts = [];
  const tasks = [];
  let done = null;
  for (const event of events) {
    if (event.kind === 'tool') {
      steps.push({ tool: event.tool, label: toolLabel(event.tool), state: 'running' });
    } else if (event.kind === 'tool_result') {
      const step = [...steps].reverse().find((s) => s.tool === event.tool && s.state === 'running');
      if (step) {
        step.state = event.ok ? 'ok' : 'error';
        if (event.error) step.error = event.error;
      }
      if (event.draft && !drafts.some((d) => d.id === event.draft))
        drafts.push({ id: event.draft, version: event.version });
      if (event.task && !tasks.some((task) => task.id === event.task)) tasks.push({ id: event.task, title: event.title || '' });
    } else if (event.kind === 'text' && event.text?.trim()) {
      texts.push(event.text.trim());
    } else if (event.kind === 'done') {
      done = event;
    }
  }
  if (state !== 'running') for (const step of steps) if (step.state === 'running') step.state = 'stopped';
  let answer = texts.at(-1) || '';
  if (!answer && done?.ok && done.text) answer = done.text;
  const error = done && !done.ok ? done.text || t('The agent stopped working.') : '';
  return { steps, answer, drafts, tasks, error, running: state === 'running' };
}

// What the agent remembers of earlier turns: the user's words and the agent's answers.
export function conversationFor(turns, limit = 12) {
  return turns
    .filter((turn) => turn.text)
    .slice(-limit)
    .map((turn) => ({ role: turn.role, text: turn.text }));
}

// Rebuild the panel turns from a stored conversation (GET /api/assistant/conversation).
export function turnsFromRuns(runs = []) {
  const turns = [];
  for (const run of runs) {
    turns.push({ role: 'user', text: run.message || '' });
    const events = run.events || [];
    turns.push({
      role: 'assistant',
      provider: run.provider,
      run: run.id,
      events,
      state: run.state,
      text: summarizeRun(events, run.state).answer,
    });
  }
  return turns;
}
