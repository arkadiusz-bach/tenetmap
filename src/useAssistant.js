import { useCallback, useEffect, useRef, useState, useSyncExternalStore } from 'react';
import { conversationFor, summarizeRun, turnsFromRuns } from './assistantEvents.mjs';
import { t } from './i18n.mjs';

// One conversation per project. The server stores every run under the conversation id kept in
// localStorage, so the chat comes back after a reload; this cache only spares the refetch.
const chats = new Map();
const listeners = new Set();
const emit = () => listeners.forEach((fn) => fn());

function chat(projectId) {
  if (!chats.has(projectId)) chats.set(projectId, { turns: [] });
  return chats.get(projectId);
}

function newId() {
  return (crypto.randomUUID?.() || Math.random().toString(36).slice(2) + Date.now().toString(36)).replace(/[^A-Za-z0-9-]/g, '');
}

function conversationId(projectId, fresh = false) {
  const key = 'assistant.conversation.' + projectId;
  try {
    let id = fresh ? '' : localStorage.getItem(key);
    if (!id) {
      id = newId();
      localStorage.setItem(key, id);
    }
    return id;
  } catch {
    const current = chat(projectId);
    if (fresh || !current.id) chats.set(projectId, { ...current, id: newId() });
    return chats.get(projectId).id;
  }
}

function update(projectId, change) {
  const current = chat(projectId);
  chats.set(projectId, { ...current, turns: change(current.turns) });
  emit();
}

async function call(path, body) {
  const res = await fetch(
    path,
    body === undefined
      ? undefined
      : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
  );
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || t('The agent did not answer.'));
  return data;
}

export default function useAssistant(projectId, onChanged) {
  const turns = useSyncExternalStore(
    (fn) => {
      listeners.add(fn);
      return () => listeners.delete(fn);
    },
    () => chat(projectId).turns,
  );
  const [error, setError] = useState('');

  // Bring back the stored conversation the first time this project's panel opens.
  useEffect(() => {
    const current = chat(projectId);
    if (current.loaded || current.loading) return;
    chats.set(projectId, { ...current, loading: true });
    call('/api/assistant/conversation?id=' + encodeURIComponent(conversationId(projectId)))
      .then((data) => {
        const latest = chat(projectId);
        chats.set(projectId, {
          ...latest,
          loaded: true,
          loading: false,
          turns: latest.turns.length ? latest.turns : turnsFromRuns(data.runs),
        });
        emit();
      })
      .catch(() => chats.set(projectId, { ...chat(projectId), loading: false }));
  }, [projectId]);
  const changed = useRef(onChanged);
  changed.current = onChanged;
  const active = turns.find((turn) => turn.role === 'assistant' && turn.state === 'running');

  // Follow the running turn until the agent finishes.
  useEffect(() => {
    if (!active) return undefined;
    let stop = false;
    const timer = setInterval(async () => {
      try {
        const run = await call(`/api/assistant?id=${encodeURIComponent(active.run)}&after=${active.events.length}`);
        if (stop || (!run.events.length && run.state === active.state)) return;
        const events = [...active.events, ...run.events];
        const view = summarizeRun(events, run.state);
        update(projectId, (list) =>
          list.map((turn) =>
            turn.run === active.run ? { ...turn, events, state: run.state, text: view.answer || turn.text } : turn,
          ),
        );
        const created = run.events.some((e) => e.kind === 'tool_result' && (e.draft || e.task));
        if (created || run.state !== 'running') changed.current?.();
      } catch (e) {
        if (!stop) {
          update(projectId, (list) =>
            list.map((turn) => (turn.run === active.run ? { ...turn, state: 'failed', lost: e.message } : turn)),
          );
        }
      }
    }, 1000);
    return () => {
      stop = true;
      clearInterval(timer);
    };
  }, [projectId, active?.run, active?.events.length]);

  const send = useCallback(
    async ({ provider, message, selected, parentId, model, task }) => {
      setError('');
      const history = conversationFor(chat(projectId).turns);
      update(projectId, (list) => [...list, { role: 'user', text: message }]);
      try {
        const run = await call('/api/assistant', {
          provider,
          project_id: projectId,
          message,
          selected,
          parent_id: parentId,
          model,
          task: task || null,
          conversation: history,
          conversation_id: conversationId(projectId),
        });
        update(projectId, (list) => [
          ...list,
          { role: 'assistant', provider, run: run.id, events: run.events, state: run.state, text: '' },
        ]);
      } catch (e) {
        setError(e.message);
        update(projectId, (list) => list.slice(0, -1));
        throw e;
      }
    },
    [projectId],
  );

  const cancel = useCallback(async () => {
    if (!active) return;
    try {
      await call('/api/assistant/cancel', { id: active.run });
    } catch (e) {
      setError(e.message);
    }
  }, [active?.run]);

  const clear = useCallback(() => {
    conversationId(projectId, true);
    update(projectId, () => []);
  }, [projectId]);

  return { turns, running: Boolean(active), error, send, cancel, clear };
}
