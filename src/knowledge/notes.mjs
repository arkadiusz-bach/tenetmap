// The pure parts of the agents' memory: the names of the categories and filters, the query a filter asks the server
// for, the order of a list of notes, the fold of long content, the line of who wrote a note and when, and the parts
// of the knowledge an agent is handed with a task (the digest). Tested in tests/notes.test.mjs.
//
// The server (internal/atlas/store.go) knows the categories below and the scopes long_term and short_term, and still
// accepts any other category: a word the interface does not know is shown as it is, never dropped.
import { t, tn } from '../i18n.mjs';
import { anchorAddress } from '../system.mjs';
import { isClosed } from '../tasks/status.mjs';
import { elementName, sinceText } from '../team.mjs';

// The categories of a note, handoffs first: a handoff is the note an agent leaves for the next one on a task.
export const NOTE_CATEGORIES = ['handoff', 'architecture', 'invariant', 'pitfall', 'decision', 'workflow', 'session_context', 'hypothesis'];

const CATEGORY_NAMES = {
  handoff: t('Handoff'),
  architecture: t('Architecture'),
  invariant: t('Invariant'),
  pitfall: t('Pitfall'),
  decision: t('Decision'),
  workflow: t('Workflow'),
  session_context: t('Session context'),
  hypothesis: t('Hypothesis'),
};

// The same categories as the filter of the list names them: what the list then shows.
const CATEGORY_FILTER_NAMES = {
  handoff: t('Handoffs'),
  architecture: t('Architecture'),
  invariant: t('Invariants'),
  pitfall: t('Pitfalls'),
  decision: t('Decisions'),
  workflow: t('Workflows'),
  session_context: t('Session context'),
  hypothesis: t('Hypotheses'),
};

// A name from a table, or the word itself when the table does not hold it (an own key only: a category from an agent
// may be any text, "constructor" too).
const named = (names, key) => (Object.hasOwn(names, key) ? names[key] : String(key ?? ''));

// The name of a note's category.
export function categoryName(category) {
  return named(CATEGORY_NAMES, category);
}

// The name of a category in the filter of the list; '' is every category.
export function categoryFilterName(category) {
  return category === '' ? t('All categories') : named(CATEGORY_FILTER_NAMES, category);
}

export function isHandoff(note) {
  return note?.category === 'handoff';
}

// The status filter: active notes (the default, what agents are handed), resolved ones (kept for the record) or all.
export const STATUS_FILTERS = ['active', 'resolved', 'all'];
const STATUS_FILTER_NAMES = { active: t('Active'), resolved: t('Resolved'), all: t('All') };
export function statusFilterName(status) {
  return named(STATUS_FILTER_NAMES, status);
}

// The scope filter; '' is both scopes. A short-term note expires (the server leaves it out of lists after that).
export const SCOPE_FILTERS = ['', 'long_term', 'short_term'];
const SCOPE_FILTER_NAMES = { '': t('All'), long_term: t('Long-term'), short_term: t('Short-term') };
export function scopeFilterName(scope) {
  return named(SCOPE_FILTER_NAMES, scope);
}

// How sure the author is. The server keeps any text; these are the words agents and people use.
const CONFIDENCE_NAMES = { verified: t('verified'), inferred: t('inferred'), high: t('high'), medium: t('medium'), low: t('low') };
export function confidenceName(level) {
  return named(CONFIDENCE_NAMES, level);
}

const PAGE_KIND_NAMES = { wiki: t('Wiki'), doc: t('Documentation') };
export function pageKindName(kind) {
  return named(PAGE_KIND_NAMES, kind);
}

// React Flow and Mermaid are the names of their tools.
const ARTIFACT_KIND_NAMES = {
  html: t('HTML page'),
  reactflow: 'React Flow',
  class_diagram: t('Class diagram'),
  mermaid: 'Mermaid',
  markdown: t('Report'),
  code_report: t('Code analysis'),
};
export function artifactKindName(kind) {
  return named(ARTIFACT_KIND_NAMES, kind);
}

// The filter of the memory page. task and element come from the page's address (for_task, for_element), the rest is
// chosen on the page.
export const DEFAULT_FILTER = Object.freeze({ status: 'active', category: '', scope: '', q: '', task: '', element: '' });

const text = (value) => (typeof value === 'string' ? value.trim() : '');

// The query of GET /api/atlas/memories for a filter: the status unless all are wanted, then each filter that is set.
export function noteQuery(projectId, filter = {}) {
  const query = new URLSearchParams({ project: projectId });
  const status = filter.status || DEFAULT_FILTER.status;
  if (status !== 'all') query.set('status', status);
  for (const name of ['scope', 'category', 'task', 'element', 'q']) {
    const value = text(filter[name]);
    if (value) query.set(name, value);
  }
  return query.toString();
}

// Whether a filter shows less than the default list does.
export function filterChanged(filter) {
  return Object.keys(DEFAULT_FILTER).some((name) => text(filter[name] ?? '') !== DEFAULT_FILTER[name]);
}

// The groups of the list, in order: pinned notes (handed to every agent of the project), handoffs, the other notes,
// and resolved ones (kept for the record, handed to nobody).
const GROUPS = ['pinned', 'handoffs', 'notes', 'resolved'];
const GROUP_TITLES = { pinned: t('Pinned'), handoffs: t('Handoffs'), notes: t('Notes'), resolved: t('Resolved') };
export function groupTitle(key) {
  return named(GROUP_TITLES, key);
}

// When a note last changed, in ms; a note without a readable time sorts after every other.
function changed(note) {
  const time = Date.parse(note.updatedAt || note.createdAt || '');
  return Number.isNaN(time) ? -Infinity : time;
}

// The notes grouped as GROUPS says, each group newest first (notes of the same time keep the server's order); empty
// groups are left out. A status the app does not know counts as active, as the server's lists of all notes show it.
export function groupNotes(notes) {
  const groups = Object.fromEntries(GROUPS.map((key) => [key, []]));
  for (const note of Array.isArray(notes) ? notes : []) {
    if (!note || typeof note !== 'object') continue;
    const key = note.status === 'resolved' ? 'resolved' : note.pinned ? 'pinned' : isHandoff(note) ? 'handoffs' : 'notes';
    groups[key].push(note);
  }
  return GROUPS.filter((key) => groups[key].length).map((key) => ({
    key,
    notes: groups[key]
      .map((note, index) => [note, index])
      .sort(([a, i], [b, j]) => changed(b) - changed(a) || i - j)
      .map(([note]) => note),
  }));
}

const FENCE = /^ {0,3}(`{3,}|~{3,})/;

// The start of a long line that fits in chars, cut after a whole word when there is one near the end.
function cutLine(line, chars) {
  const start = line.slice(0, chars);
  const space = start.lastIndexOf(' ');
  return (line[chars] !== ' ' && space > chars * 0.6 ? start.slice(0, space) : start).trimEnd() + '…';
}

// The content of a note folded to its first lines: {text, folded}. A line longer than width counts as the lines it
// wraps to, and when it does not fit it is cut after a word with an ellipsis. Blank lines at the end do not count. A
// cut inside a fenced block of code closes the block, so the Markdown after it does not turn into code.
export function foldContent(content, lines = 8, width = 96) {
  const whole = String(content ?? '');
  const rows = whole.replace(/\r\n?/g, '\n').trimEnd().split('\n');
  let left = lines;
  const kept = [];
  for (const row of rows) {
    const need = Math.max(1, Math.ceil(row.length / width));
    if (need <= left) {
      kept.push(row);
      left -= need;
      continue;
    }
    if (left > 0) kept.push(cutLine(row, left * width));
    const fences = kept.map((line) => line.match(FENCE)?.[1]).filter(Boolean);
    if (fences.length % 2) kept.push(fences.at(-1));
    return { text: kept.join('\n'), folded: true };
  }
  return { text: whole, folded: false };
}

// Who wrote a note, who changed it since (when it was someone else) and when it last changed:
// {author, editor, at, when, line}. A note handed to an agent names only who changed it last (updatedBy), which is
// then the author. Every missing or unreadable field leaves its part out.
export function noteByline(note, now = Date.now()) {
  const created = text(note?.createdBy);
  const updated = text(note?.updatedBy);
  const author = created || updated;
  const editor = created && updated && updated !== created ? updated : '';
  const time = note?.updatedAt || note?.createdAt || '';
  const at = typeof time === 'string' && !Number.isNaN(Date.parse(time)) ? time : '';
  const when = at ? sinceText(at, now) : '';
  const line = [author, editor && t('edited by {name}', { name: editor }), when].filter(Boolean).join(' · ');
  return { author, editor, at, when, line };
}

// The mark of a note whose code moved on since it was written (drift of the server: the commits since the note's
// source SHA that touch its related paths), or null: fresh, unknown or without a repository.
export function driftMark(drift) {
  if (drift?.status !== 'drifted') return null;
  const commits = Math.max(0, Math.floor(Number(drift.commitsBehind) || 0));
  return {
    commits,
    text: commits ? tn('{count} commit since the note', '{count} commits since the note', commits) : t('The code changed since the note'),
  };
}

const objects = (list) => (Array.isArray(list) ? list.filter((item) => item && typeof item === 'object') : []);

// The code a note cites, to open: [{label, ref}], its citations first (path:line, the symbol kept for the code view),
// then its related paths that no citation names already, without repeats. ref is what the code view opens
// ({path, startLine, symbol?}).
export function noteCode(note) {
  const shown = new Set();
  const cited = new Set();
  const code = [];
  const add = (label, ref) => {
    if (shown.has(label)) return;
    shown.add(label);
    code.push({ label, ref });
  };
  for (const cite of objects(note?.citations)) {
    const path = text(cite.path);
    if (!path) continue;
    const line = Math.max(0, Math.floor(Number(cite.startLine) || 0));
    const symbol = text(cite.symbol);
    cited.add(path);
    add(line ? path + ':' + line : path, { path, startLine: line || 1, ...(symbol ? { symbol } : {}) });
  }
  for (const value of Array.isArray(note?.relatedPaths) ? note.relatedPaths : []) {
    const path = text(value);
    if (path && !cited.has(path)) add(path, { path, startLine: 1 });
  }
  return code;
}

// The parts of the knowledge an agent is handed (GET /api/atlas/knowledge, the knowledge key of get_task): the
// handoffs and the other notes, each in the server's order, then the pages and the artifacts, and how many there are
// in all. The server chose and bounded every item; nothing is chosen again here, only handoffs are put apart.
export function digestParts(knowledge) {
  const notes = objects(knowledge?.notes);
  const pages = objects(knowledge?.pages);
  const artifacts = objects(knowledge?.artifacts);
  return {
    handoffs: notes.filter(isHandoff),
    notes: notes.filter((note) => !isHandoff(note)),
    pages,
    artifacts,
    count: notes.length + pages.length + artifacts.length,
  };
}

// The params of the memory page that list a note, to correct it there: its task, else its map element, else the
// whole memory (a pinned note of the project).
export function notePageParams(note) {
  if (text(note?.taskId)) return { for_task: text(note.taskId) };
  if (text(note?.elementId)) return { for_element: text(note.elementId) };
  return {};
}

// The tags of a line separated by commas (or lines), without a leading # and without repeats.
export function parseTags(line) {
  const tags = String(line ?? '')
    .split(/[,\n]/)
    .map((tag) => tag.trim().replace(/^#+/, '').trim())
    .filter(Boolean);
  return [...new Set(tags)];
}

// The body of POST /api/atlas/memories. Without an id a new note: long-term, of the project, its optional links and
// tags only when set (the server writes the owner as its author). With an id a change: the fields given replace the
// stored ones, and an empty task or element unlinks the note.
export function noteBody(projectId, values, id) {
  if (!id) {
    const body = { projectId, scope: 'long_term', category: values.category || 'architecture', title: text(values.title), content: text(values.content) };
    if (values.tags?.length) body.tags = values.tags;
    if (text(values.taskId)) body.taskId = text(values.taskId);
    if (text(values.elementId)) body.elementId = text(values.elementId);
    return body;
  }
  const body = { id, projectId };
  if (typeof values.category === 'string' && values.category) body.category = values.category;
  if (typeof values.title === 'string') body.title = text(values.title);
  if (typeof values.content === 'string') body.content = text(values.content);
  if (Array.isArray(values.tags)) body.tags = values.tags;
  if (typeof values.taskId === 'string') body.taskId = text(values.taskId);
  if (typeof values.elementId === 'string') body.elementId = text(values.elementId);
  return body;
}

// How many tasks a task menu of the knowledge pages draws at once (the shared Menu's limit, as the task pickers of the
// Tasks pages have it): every other task is a search away, and the menu says how many more match.
export const TASK_CHOICES = 100;

// The tasks the task picker of the note form offers: every open one (not done, not canceled; a status the app does
// not know counts as open), newest first (the project keeps its tasks in the order they were made), and the task
// already chosen first whatever its status or age. The menu draws the first TASK_CHOICES of what matches its search.
export function taskChoices(tasks, chosen) {
  const list = objects(tasks);
  const current = text(chosen) ? list.find((task) => task.id === chosen) : null;
  const open = [];
  for (let i = list.length - 1; i >= 0; i--) {
    const task = list[i];
    if (task !== current && !isClosed(task.status)) open.push(task);
  }
  return current ? [current, ...open] : open;
}

// The fields an edit of a note changed against the values its form opened with (initial; values as the form gives
// them, see NoteForm): only these are sent, so a field an agent changed meanwhile and the person left alone stays the
// agent's. A field the note did not have counts as empty; spaces around a text are no change.
export function noteChanges(initial, values) {
  const changes = {};
  for (const field of ['category', 'title', 'content', 'taskId', 'elementId']) {
    if (typeof values[field] === 'string' && text(values[field]) !== text(initial?.[field])) changes[field] = values[field];
  }
  const tags = (list) => JSON.stringify(Array.isArray(list) ? list : []);
  if (Array.isArray(values.tags) && tags(values.tags) !== tags(initial?.tags)) changes.tags = values.tags;
  return changes;
}

// What a note card reads of the project's tasks and map elements (their IDs and names, the two ends of an arrow) as
// one text: the memory page builds its indexes again only when it changes. The project document is new on every
// poll, and its revision moves only with a published map, not when a task is added or renamed.
export function linksKey(project) {
  const tasks = objects(project?.tasks).map((task) => [task.id, task.label ?? ''].join('\t'));
  const elements = [...objects(project?.nodes), ...objects(project?.edges)].map((element) =>
    [element.id, element.label ?? '', element.source ?? '', element.target ?? ''].join('\t'),
  );
  return tasks.join('\n') + '\n\n' + elements.join('\n');
}

// A value handed on once it stops changing for ms: push(value) starts the wait again, cancel() drops the value that
// waits. The search of the memory page asks the server once typing pauses. timers: {setTimeout, clearTimeout}.
export function debounced(hand, ms, timers = globalThis) {
  let timer = null;
  const cancel = () => {
    if (timer !== null) timers.clearTimeout(timer);
    timer = null;
  };
  return {
    push(value) {
      cancel();
      timer = timers.setTimeout(() => {
        timer = null;
        hand(value);
      }, ms);
    },
    cancel,
  };
}

// The project's tasks and map elements (nodes and edges) by id, for the links of many notes at once.
export function taskIndex(project) {
  return new Map((project?.tasks || []).map((task) => [task.id, task]));
}
export function elementIndex(project) {
  return new Map([...(project?.nodes || []), ...(project?.edges || [])].map((element) => [element.id, element]));
}

// The task a note is linked to: {id, label, found}, or null without a link. A task that is gone is shown by its ID.
export function linkedTask(tasks, id) {
  if (!text(id)) return null;
  const task = tasks.get(id);
  return { id, label: task?.label || '', found: Boolean(task) };
}

// The map element a note is linked to: {id, name, found}, or null without a link. An arrow without a label is named
// by its two ends; an element that is not on the map is shown by its id. A link kept as the anchor of an element of
// the System (unit:<address>) is the element whose id is the address (anchorAddress).
export function linkedElement(elements, id) {
  if (!text(id)) return null;
  const element = elements.get(anchorAddress(id));
  if (!element) return { id, name: id, found: false };
  return { id, name: elementName(element, (end) => elements.get(end)?.label || end), found: true };
}
