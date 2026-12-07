import { Boxes, Check, Cpu, Diamond, Folder, Layers, Lightbulb, OctagonX, Play, Square, SquareFunction, StickyNote, Waypoints } from 'lucide-react';
import { t } from './i18n.mjs';

export const nodeTypes = {
  start: { label: t('Start'), icon: Play },
  action: { label: t('Action'), icon: Square },
  decision: { label: t('Decision'), icon: Diamond },
  end: { label: t('End'), icon: Check },
  blocked_end: { label: t('Blocked end'), icon: OctagonX },
  assumption: { label: t('Assumption'), icon: Lightbulb },
  note: { label: t('Note'), icon: StickyNote },
  group: { label: t('Group'), icon: Folder },
  diagram: { label: t('Project diagram'), icon: Layers },
  // The System: services, their processes and threads, and functions; steps are actions.
  service: { label: t('Service'), icon: Boxes },
  process: { label: t('Process'), icon: Cpu },
  thread: { label: t('Thread'), icon: Waypoints },
  function: { label: t('Function'), icon: SquareFunction },
};

export const nodeTypeLabels = Object.fromEntries(
  Object.entries(nodeTypes).map(([type, definition]) => [type, definition.label]),
);

export const nodeAppearances = {
  ...nodeTypes,
  assumption_hub: { label: t('Assumption collection'), icon: nodeTypes.assumption.icon },
};
