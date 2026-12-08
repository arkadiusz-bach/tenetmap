import React from 'react';
import { usePage } from '../shell/PageContext.jsx';
import { t } from '../i18n.mjs';
import KnowledgeCard from './KnowledgeCard.jsx';

// What the next agent will get with a task (its handoffs, the notes, wiki pages and artifacts the server hands with
// get_task and claim_task), shown in the task window under the checklist, with a form to add a note for the next
// person or agent (a handoff by default) and a link to all the task's notes on the memory page.
// project is the project document of /api/state, task one of project.tasks.
export default function TaskKnowledge({ project, task }) {
  const { pid } = usePage();
  const projectId = project?.id || pid;
  if (!projectId || !task?.id) return null;
  // The server reads the knowledge of the task, its parent task and the map elements it is anchored to: read again
  // when the task changes (an agent's handoff comes with its result). Another task is another card (key), so a note
  // being written for one task never ends up on the next.
  const refreshKey = [task.updated_at, task.parent, (task.anchors || []).join(' ')].join('\n');
  return (
    <KnowledgeCard key={task.id} variant="task" projectId={projectId} project={project} subject={{ task: task.id }}
      newNote={{ category: 'handoff', taskId: task.id }}
      emptyText={t('Nothing yet: agents leave their handoffs here when they finish.')}
      allLabel={t('All notes for this task')} allParams={{ for_task: task.id }} refreshKey={refreshKey} />
  );
}
