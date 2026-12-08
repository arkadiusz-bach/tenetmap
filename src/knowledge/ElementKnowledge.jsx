import React from 'react';
import { usePage } from '../shell/PageContext.jsx';
import { t } from '../i18n.mjs';
import KnowledgeCard from './KnowledgeCard.jsx';

// What the next agent will get with a map element (the notes, wiki pages and artifacts the server hands with
// get_element_context), shown in the element panel next to the code anchors, with a form to add a note about this
// part of the system and a link to all the element's notes on the memory page. An element of a draft that is not on
// the published map has no knowledge yet: the card is left out.
// project is the project document of /api/state, element a node or an edge of it.
export default function ElementKnowledge({ project, element }) {
  const { pid } = usePage();
  const projectId = project?.id || pid;
  const onMap = [...(project?.nodes || []), ...(project?.edges || [])].some((item) => item.id === element?.id);
  if (!projectId || !element?.id || !onMap) return null;
  // A fact about this part of the system: architecture is the server's category for how the system is built (and its
  // default one).
  return (
    <KnowledgeCard key={element.id} variant="element" projectId={projectId} project={project} subject={{ element: element.id }}
      newNote={{ category: 'architecture', elementId: element.id }}
      emptyText={t('Nothing yet: notes about this part of the system show up here.')}
      allLabel={t('All notes for this element')} allParams={{ for_element: element.id }} refreshKey={project?.revision ?? ''} />
  );
}
