// The comment typed in the task window, kept as a draft of its project and task in the tab's storage until it is
// sent. The app's menu, Back and another task lead away from the window without asking (drafts are kept rather than
// guarded, as the wiki editor keeps its own), so the text waits for the task it was typed for, and a window of
// another task never shows it. Tested in tests/commentDraft.test.mjs.

// The key of a task's draft: the project and the task, each encoded, so no two pairs share one.
export function commentDraftKey(projectId, taskId) {
  return 'tenetmap.comment.' + encodeURIComponent(projectId ?? '') + '/' + encodeURIComponent(taskId ?? '');
}

// The draft of one task in storage (the tab's sessionStorage, or null where the browser refuses it): read() gives its
// text, '' when there is none; keep(text) writes what the comment box holds, and a box with nothing but spaces keeps
// nothing; clear() drops it once the comment is sent. Storage that fails leaves the draft to the open window only.
export function commentDraft(storage, projectId, taskId) {
  const key = commentDraftKey(projectId, taskId);
  function clear() {
    try {
      storage?.removeItem(key);
    } catch {
      // Nothing was kept where nothing can be.
    }
  }
  return {
    read() {
      try {
        const text = storage?.getItem(key);
        return typeof text === 'string' ? text : '';
      } catch {
        return '';
      }
    },
    keep(text) {
      if (!String(text ?? '').trim()) {
        clear();
        return;
      }
      try {
        storage?.setItem(key, text);
      } catch {
        // The draft lasts as long as the window.
      }
    },
    clear,
  };
}
