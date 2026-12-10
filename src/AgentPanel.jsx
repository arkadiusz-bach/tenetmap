import React, { useEffect, useRef, useState } from 'react';
import {
  ChevronRight,
  GitPullRequest,
  LoaderCircle,
  Send,
  Sparkles,
  Square,
  SquarePen,
  X,
} from 'lucide-react';
import AssistantChat from './AssistantChat.jsx';
import useAssistant from './useAssistant.js';
import { t } from './i18n.mjs';
import '../web/agent.css';

// The agent of the local demo. Drafts saved before the English interface carry its Polish name.
export const DEMO_AGENTS = ['Local demo', 'Demo lokalne'];
// Agents that revise their own drafts from the panel.
export const DRAFT_AGENTS = [...DEMO_AGENTS, 'Codex', 'Claude'];
// Agents offered in the picker; the local demo only lives on for revising its old drafts.
const AGENTS = ['Claude', 'Codex'];
// The agent that continues a draft by this author, and the name the interface shows for an agent.
export const draftAgent = (author) => (DEMO_AGENTS.includes(author) ? DEMO_AGENTS[0] : author);
export const agentLabel = (name) => (DEMO_AGENTS.includes(name) ? t('Local demo') : name);
// Examples of commands for the local demo; it understands them in English and in Polish.
const ADD_STEP = t('Add step Send a notification');
const CREATE_FLOW = t('Intake → Verification → Completion');

const MIN_WIDTH = 295;
const WIDE_SCREEN = '(min-width: 901px)';

function savedWidth() {
  try {
    return Number(localStorage.getItem('agentrail.width')) || null;
  } catch {
    return null;
  }
}

function clampWidth(value) {
  return Math.round(Math.min(Math.max(value, MIN_WIDTH), Math.max(MIN_WIDTH, window.innerWidth * 0.7)));
}

// The panel keeps its default width until the owner drags its left edge; double click resets it.
function useResizableWidth() {
  const [width, setWidth] = useState(savedWidth);
  const [wide, setWide] = useState(() => window.matchMedia?.(WIDE_SCREEN).matches ?? true);
  useEffect(() => {
    const query = window.matchMedia?.(WIDE_SCREEN);
    if (!query) return undefined;
    const update = () => setWide(query.matches);
    query.addEventListener('change', update);
    return () => query.removeEventListener('change', update);
  }, []);
  function store(value) {
    setWidth(value);
    try {
      if (value) localStorage.setItem('agentrail.width', String(value));
      else localStorage.removeItem('agentrail.width');
    } catch {
      // Without storage the width lasts until the page reloads.
    }
  }
  function startDrag(event) {
    event.preventDefault();
    const handle = event.currentTarget;
    handle.setPointerCapture?.(event.pointerId);
    document.body.classList.add('agentrail-resizing');
    const move = (e) => setWidth(clampWidth(window.innerWidth - e.clientX));
    const stop = (e) => {
      handle.removeEventListener('pointermove', move);
      handle.removeEventListener('pointerup', stop);
      handle.removeEventListener('pointercancel', stop);
      document.body.classList.remove('agentrail-resizing');
      store(clampWidth(window.innerWidth - e.clientX));
    };
    handle.addEventListener('pointermove', move);
    handle.addEventListener('pointerup', stop);
    handle.addEventListener('pointercancel', stop);
  }
  function nudge(event) {
    const current = width || event.currentTarget.parentElement.getBoundingClientRect().width;
    if (event.key === 'ArrowLeft') store(clampWidth(current + 40));
    else if (event.key === 'ArrowRight') store(clampWidth(current - 40));
    else return;
    event.preventDefault();
  }
  const style = wide && width ? { flexBasis: clampWidth(width) + 'px', width: clampWidth(width) + 'px' } : undefined;
  return { style, wide, startDrag, nudge, reset: () => store(null) };
}

// Windows that stay open beside the panel (a task) move left by its width: --agentrail-w.
function useRailWidthVariable(ref) {
  useEffect(() => {
    const el = ref.current;
    const root = document.documentElement;
    if (!el) return undefined;
    const set = () => root.style.setProperty('--agentrail-w', Math.round(el.getBoundingClientRect().width) + 'px');
    set();
    const observer = typeof ResizeObserver === 'function' ? new ResizeObserver(set) : null;
    observer?.observe(el);
    return () => {
      observer?.disconnect();
      root.style.removeProperty('--agentrail-w');
    };
  }, [ref]);
}

function savedProvider() {
  try {
    return localStorage.getItem('agent.provider') || '';
  } catch {
    return '';
  }
}

function savedModel(provider) {
  try {
    return localStorage.getItem('agent.model.' + provider) || '';
  } catch {
    return '';
  }
}

// Models each CLI offers, read once from GET /api/agents.
function useModels() {
  const [models, setModels] = useState({});
  useEffect(() => {
    let live = true;
    fetch('/api/agents')
      .then((res) => (res.ok ? res.json() : null))
      .then((data) => {
        if (live && data) setModels(Object.fromEntries(data.providers.map((p) => [p.panel, p.models || []])));
      })
      .catch(() => {});
    return () => {
      live = false;
    };
  }, []);
  return models;
}

export default function AgentPanel({
  provider,
  setProvider,
  providers = [],
  scope,
  setScope,
  project,
  item,
  task = null,
  hasManualDraft = false,
  prompt,
  setPrompt,
  pending = false,
  onSubmit,
  onClose,
  onSelectDefault,
  review,
  onReview,
  onConfigure,
  parentId = null,
  onOpenDraft,
  onOpenTask,
  onChanged,
}) {
  const input = useRef(null);
  const assistant = useAssistant(project.id, onChanged);
  const models = useModels();
  const resize = useResizableWidth();
  const rail = useRef(null);
  useRailWidthVariable(rail);
  const [model, setModelState] = useState(() => savedModel(provider));
  const continuing =
    review && ['changes_requested', 'pending'].includes(review.status) && DRAFT_AGENTS.includes(review.author);
  const currentProvider = continuing ? draftAgent(review.author) : provider;
  const available = providers.includes(currentProvider);
  const chatMode = ['Claude', 'Codex'].includes(currentProvider) && !continuing;
  const busy = pending || (chatMode && assistant.running);
  // Come back to the agent chosen last time, so its conversation shows again.
  const providerKey = providers.join('|');
  useEffect(() => {
    if (continuing) return;
    const saved = savedProvider();
    const usable = AGENTS.filter((name) => providers.includes(name));
    const next = AGENTS.includes(saved) && usable.includes(saved) ? saved : usable[0] || 'Claude';
    if (next !== provider && (!AGENTS.includes(provider) || saved === next)) setProvider(next);
  }, [providerKey]);
  function chooseProvider(value) {
    try {
      localStorage.setItem('agent.provider', value);
    } catch {
      // The choice then lasts until the page reloads.
    }
    setProvider(value);
  }
  const modelList = models[currentProvider] || [];
  const chosenModel = modelList.some((m) => m.id === model) ? model : '';
  useEffect(() => setModelState(savedModel(currentProvider)), [currentProvider]);
  function setModel(value) {
    setModelState(value);
    try {
      localStorage.setItem('agent.model.' + currentProvider, value);
    } catch {
      // The choice then lasts until the page reloads.
    }
  }
  function submit(e) {
    if (busy || !prompt.trim() || !available) {
      e.preventDefault();
      return;
    }
    if (!chatMode) {
      onSubmit(e);
      return;
    }
    e.preventDefault();
    assistant
      .send({
        provider: currentProvider,
        message: prompt.trim(),
        selected: item && scope === 'selected' ? item.id : null,
        parentId,
        model: chosenModel || null,
        task: task?.id || null,
      })
      .then(() => setPrompt(''))
      .catch(() => {});
  }
  return (
    <aside ref={rail} className="agentrail" aria-label={t('Assistant')} style={resize.style}>
      {resize.wide && (
        <div
          className="agentrail-resize"
          role="separator"
          aria-orientation="vertical"
          aria-label={t('Change the width of the assistant')}
          title={t('Drag to change the width. A double click restores the default.')}
          tabIndex={0}
          onPointerDown={resize.startDrag}
          onDoubleClick={resize.reset}
          onKeyDown={resize.nudge}
        />
      )}
      <header className="agentrail-head">
        <span className="agentrail-mark">
          <Sparkles size={20} aria-hidden="true" />
        </span>
        <h2>{t('Assistant')}</h2>
        {chatMode && assistant.turns.length > 0 && !assistant.running && (
          <button
            type="button"
            className="iconbtn agentrail-new"
            aria-label={t('New conversation')}
            title={t('New conversation')}
            onClick={assistant.clear}
          >
            <SquarePen size={17} />
          </button>
        )}
        <button
          type="button"
          className="iconbtn agentrail-close"
          aria-label={t('Close the assistant')}
          onClick={onClose}
        >
          <X size={18} />
        </button>
      </header>
      <form className="agentform agentrail-form" onSubmit={submit} aria-busy={pending}>
        <div className="agentrail-scroll">
          {/* What the agent will work on, in one line: the open task, the element chosen on the map, or the whole project. */}
          <div className={'agentrail-focus' + (task || (item && scope === 'selected') ? '' : ' all')}>
            <span className="agentrail-ctx">
              <span className="agentrail-ctx-label">{t('Context')}</span>
              {task ? (
                <>
                  <span className="agentrail-ctx-kind">{t('Task')}</span>
                  <strong>{task.label || task.title || task.id}</strong>
                </>
              ) : item && scope === 'selected' ? (
                <>
                  <span className="agentrail-ctx-kind">{t('System element')}</span>
                  <strong>{item.label || item.id}</strong>
                </>
              ) : (
                <>
                  <span className="agentrail-ctx-kind">{t('Whole project')}</span>
                  <strong>{project.name}</strong>
                </>
              )}
            </span>
            {!task && item && scope === 'selected' && (
              <button
                type="button"
                className="iconbtn"
                aria-label={t('A command for the whole System')}
                title={t('A command for the whole System')}
                disabled={pending}
                onClick={() => setScope('project')}
              >
                <X size={14} />
              </button>
            )}
          </div>
          {hasManualDraft && <small className="agentrail-help">{t('The agent uses the last approved version of the System.')}</small>}

          {review && (
            <section className="agentrail-review">
              <button type="button" onClick={onReview}>
                <GitPullRequest size={16} /> <strong>{t('Draft v{version}', { version: review.version })}</strong>
                <ChevronRight size={15} />
              </button>
              <p>{review.reason}</p>
              {review.feedback && (
                <p>
                  <strong>{t('Comments on the draft')}</strong>
                  {review.feedback}
                </p>
              )}
            </section>
          )}

          {chatMode && (
            <AssistantChat turns={assistant.turns} onOpenDraft={onOpenDraft} onOpenTask={onOpenTask} />
          )}
        </div>

        <div className="agentrail-composer">
          {continuing && <p className="composer-note">{t('Changes to draft v{version}', { version: review.version })}</p>}
          {!available && (
            <p className="composer-note">
              {t('{agent} is not set up.', { agent: agentLabel(currentProvider) })}{' '}
              {onConfigure && (
                <button type="button" className="link-button" onClick={onConfigure}>
                  {t('Set up access')}
                </button>
              )}
            </p>
          )}
          {chatMode && assistant.error && <p className="chat-error">{assistant.error}</p>}
          <div className={'composer-box' + (busy ? ' busy' : '')}>
            <textarea
              id="agentrail-prompt"
              ref={input}
              required
              rows={3}
              maxLength={8000}
              value={prompt}
              disabled={busy}
              aria-label={continuing ? t('Changes to the draft') : chatMode ? t('Message to the assistant') : t('Command')}
              onChange={(event) => setPrompt(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) submit(event);
              }}
              placeholder={
                chatMode
                  ? t('Ask about the project, ask for tasks or a change of the System…')
                  : t('E.g. {command}', { command: project.nodes.length ? ADD_STEP : CREATE_FLOW })
              }
            />
            <div className="composer-bar">
              <select
                className="composer-pick"
                aria-label={t('Agent')}
                title={t('Agent')}
                value={currentProvider}
                disabled={busy || Boolean(continuing)}
                onChange={(event) => chooseProvider(event.target.value)}
              >
                {(AGENTS.includes(currentProvider) ? AGENTS : [...AGENTS, currentProvider]).map((name) => (
                  <option key={name} value={name} disabled={!providers.includes(name)}>
                    {agentLabel(name)}
                    {providers.includes(name) ? '' : ' · ' + t('unavailable')}
                  </option>
                ))}
              </select>
              {chatMode && (
                <select
                  className="composer-pick"
                  aria-label={t('Model')}
                  title={t('Model')}
                  value={chosenModel}
                  disabled={busy}
                  onChange={(event) => setModel(event.target.value)}
                >
                  <option value="">{t('Default model')}</option>
                  {modelList.map((m) => (
                    <option key={m.id} value={m.id}>
                      {m.name}
                    </option>
                  ))}
                </select>
              )}
              {chatMode && assistant.running ? (
                <button
                  className="composer-send stop"
                  type="button"
                  aria-label={t('Stop the agent')}
                  title={t('Stop the agent')}
                  onClick={assistant.cancel}
                >
                  <Square size={13} fill="currentColor" />
                </button>
              ) : (
                <button
                  className="composer-send"
                  type="submit"
                  aria-label={chatMode ? t('Send') : continuing ? t('Prepare a new version') : t('Prepare a draft')}
                  title={chatMode ? t('Send (Enter)') : continuing ? t('Prepare a new version') : t('Prepare a draft')}
                  disabled={busy || !available || !prompt.trim()}
                >
                  {pending ? <LoaderCircle className="agentrail-spin" size={16} /> : <Send size={15} />}
                </button>
              )}
            </div>
          </div>
        </div>
      </form>
    </aside>
  );
}
