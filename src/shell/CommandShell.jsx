import React, { useEffect, useRef, useState } from 'react';
import { loadStored, saveStored } from '../stored.mjs';
import { bindingsFor, buildBindings, buildCommands } from './buildCommands.mjs';
import { deferredRun, rememberCommand } from './commands.mjs';
import { focusPlace, keepFocus } from './focus.mjs';
import { usePage } from './PageContext.jsx';
import { taskLink } from './pages.mjs';
import { shortcutHelpRequests } from './requests.mjs';
import { createShortcuts, openDialogName } from './shortcuts.mjs';
import { menuTarget, taskCommands } from './taskCommands.mjs';
import CommandPalette from './CommandPalette.jsx';
import ShortcutsHelp from './ShortcutsHelp.jsx';

const RECENT_KEY = 'commands.recent';

// The shell's shortcuts on the whole window. They are read in the capture phase, before the handlers of the page,
// so G then H goes to History even when the board would take H for itself; the board skips a key press the shell
// has handled.
function useShortcuts(bindings) {
  const latest = useRef(bindings);
  latest.current = bindings;
  useEffect(() => {
    const shortcuts = createShortcuts();
    function onKey(event) {
      const binding = shortcuts.match(event, latest.current, { now: Date.now(), dialog: openDialogName(document) });
      if (!binding) return;
      event.preventDefault();
      binding.run();
    }
    window.addEventListener('keydown', onKey, true);
    return () => window.removeEventListener('keydown', onKey, true);
  }, []);
}

// The command menu with the task it acts on (menuTarget), read once as the menu opens: the row or card with the
// focus is known only before the menu takes the focus for its field. project is the current project's ID.
function CommandMenu({ page, taskWindow, project, commandsFor, ...props }) {
  const [target] = useState(() => menuTarget({ windowTask: taskWindow, page, focused: document.activeElement, project }));
  return <CommandPalette build={commandsFor(target)} {...props} />;
}

// The command menu, the keyboard shortcuts and their help. dialog is '', 'commands' or 'shortcuts'; App holds it so
// the search button of the menu at the side opens the command menu too. page is the page that is open, taskWindow the
// ID of the task whose window is open (null for none). actions are App's: navigate(page), switchProject(id),
// openTask(task), newTask(), setTheme(value), openMcp(), toggleSidebar(), searchKnowledge(text), openSystem(route) and
// copy(text, message). The task the menu acts on is changed through the page props (usePage: request posts to
// /api/task in the current project), whose tasks the commands are built from; they offer that project's iterations.
export default function CommandShell({ dialog, onDialog, page, theme, projects, currentProject, tasks, repositoryBound, taskWindow = null, actions }) {
  const { members, me, project, request, openTask } = usePage();
  const [recent, setRecent] = useState(() => loadStored(RECENT_KEY, []));
  const toggle = (name) => onDialog((open) => (open === name ? '' : name));
  const bindings = buildBindings({ ...actions, openCommands: () => toggle('commands'), toggleShortcuts: () => toggle('shortcuts') });
  useShortcuts(bindingsFor(bindings, page));
  // The board's own help button asks for this help.
  useEffect(() => shortcutHelpRequests.receive(() => onDialog('shortcuts')), [onDialog]);
  const close = () => onDialog('');

  // A command chosen in the menu runs once the menu has closed and its focus went back to where the menu came from
  // (CommandPalette gives it back as it leaves the page, before this effect runs; deferredRun): a window the command
  // opens finds its opener there and gives the focus back to it in turn.
  const [later] = useState(deferredRun);
  useEffect(() => {
    later.release(dialog === 'commands');
  }, [dialog]);
  function run(command) {
    if (command.remember !== false) {
      const next = rememberCommand(recent, command.id);
      setRecent(next);
      saveStored(RECENT_KEY, next);
    }
    later.hold(command);
    close();
  }

  // A change to the task: the menu has closed by then, so a refusal shows as every failed save of the app does. Where
  // the focus was before it (focusPlace) is where a focus the page lost goes back to once it shows the change, also a
  // moment later (keepFocus, src/shell/focus.mjs): its element, the task's row where the change moved it, the row now
  // at its place when the task left the list, the task window, or the page around it. Another page ends that.
  const [changed, setChanged] = useState(null);
  const watch = useRef(null);
  useEffect(() => {
    if (!changed) return undefined;
    watch.current = keepFocus(document, changed);
    return watch.current;
  }, [changed]);
  useEffect(() => () => watch.current?.(), [page]);
  async function changeTask(body) {
    const place = focusPlace(document);
    await request(body);
    setChanged(place);
  }
  const taskActions = { request: changeTask, copy: actions.copy, open: (id) => openTask(id) };

  const commandsFor = (target) => (query) => [
    ...taskCommands({
      task: target,
      tasks,
      project,
      members,
      me,
      isOpen: !target?.fromRow,
      link: target ? location.origin + taskLink(currentProject, target.id) : '',
      actions: taskActions,
    }),
    ...buildCommands({
      query, theme, projects, currentProject, tasks, repositoryBound,
      actions: { ...actions, showShortcuts: () => onDialog('shortcuts') },
    }),
  ];
  return (
    <>
      {dialog === 'commands' && (
        <CommandMenu page={page} taskWindow={taskWindow} project={currentProject} commandsFor={commandsFor} recentIds={recent}
          onRun={run} onClose={close} />
      )}
      {dialog === 'shortcuts' && <ShortcutsHelp bindings={bindings} onClose={close} />}
    </>
  );
}
