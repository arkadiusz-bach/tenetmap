import React, { useMemo, useState } from 'react';
import { Layers, Pencil, UserRound } from 'lucide-react';
import { freePosition } from './MapEditor.jsx';
import { Sequence } from './NodeDetails.jsx';
import { pathTo } from './submaps.mjs';
import { parseTags } from './tags.mjs';
import SequenceEditor, { readSequence } from './SequenceEditor.jsx';
import { t } from './i18n.mjs';
import './projectDiagrams.css';

const kindLabels = {
  flow: t('Flow diagram'),
  assumptions: t('Map of assumptions'),
  sequence: t('Sequence diagram'),
};
const rootDiagram = { id: null, diagram_kind: 'flow', label: t('Main map') };
const activeStatuses = { in_progress: t('In progress'), blocked: t('Blocked'), review: t('To review') };
const named = (node) => node.type === 'diagram';

function locationOf(nodes, parentId) {
  return [rootDiagram.label, ...pathTo(nodes, parentId).map((n) => n.label || n.id)].join(' › ');
}

export function DiagramForm({ project, parentId = null, onSubmit, onClose, busy }) {
  const [label, setLabel] = useState(null);
  const [description, setDescription] = useState('');
  const [kind, setKind] = useState('flow');
  const [tags, setTags] = useState('');
  const [actors, setActors] = useState('');
  const [sequence, setSequence] = useState(null);
  const [error, setError] = useState('');

  function submit(e) {
    e.preventDefault();
    if (busy) return;
    const name = label?.trim() || (kind === 'assumptions' ? t('Assumptions') : '');
    if (!name) return setError(t('Enter the name of the diagram.'));
    try {
      const values = {
        type: 'diagram',
        diagram_kind: kind,
        label: name,
        description: description.trim(),
        parent: parentId,
        ...freePosition(project.nodes.filter((node) => (node.parent ?? null) === parentId)),
      };
      const labels = parseTags(tags);
      if (labels.length) values.tags = labels;
      const participants = parseTags(actors);
      if (participants.length) values.actors = participants;
      if (kind === 'sequence' && sequence) values.sequence = readSequence(sequence);
      const id = 'diagram-' + crypto.randomUUID();
      setError('');
      const shortName = name.length > 160 ? name.slice(0, 159) + '…' : name;
      onSubmit([{ op: 'add', kind: 'node', id, values }], t('Add the subdiagram “{name}”', { name: shortName }));
    } catch (err) {
      setError(err.message);
    }
  }
  return (
    <form className="diagram-form" onSubmit={submit}>
      <p className="diagram-location">{t('Location')} · {locationOf(project.nodes, parentId)}</p>
      <label className="field">
        {t('Name of the diagram')}
        <input
          autoFocus
          required={kind !== 'assumptions'}
          maxLength={16000}
          value={label ?? (kind === 'assumptions' ? t('Assumptions') : '')}
          onChange={(e) => setLabel(e.target.value)}
        />
      </label>
      <label className="field">
        {t('Type of the diagram')}
        <select
          value={kind}
          onChange={(e) => {
            setKind(e.target.value);
            if (!label?.trim()) setLabel(null);
          }}
        >
          {Object.entries(kindLabels).map(([id, label]) => (
            <option value={id} key={id}>
              {label}
            </option>
          ))}
        </select>
      </label>
      <label className="field">
        {t('Description')}
        <textarea
          rows={2}
          maxLength={16000}
          value={description}
          onChange={(e) => setDescription(e.target.value)}
        />
      </label>
      <label className="field">
        {t('Actors')}
        <input value={actors} onChange={(e) => setActors(e.target.value)} placeholder={t('e.g. Customer, Shop')} />
      </label>
      <label className="field">
        {t('Tags')}
        <input
          value={tags}
          onChange={(e) => setTags(e.target.value)}
          placeholder={t('Tags separated by commas')}
        />
      </label>
      {kind === 'sequence' && <SequenceEditor draft={sequence} onChange={setSequence} />}
      {error && (
        <p className="alert" role="alert">
          {error}
        </p>
      )}
      <div className="form-actions">
        <button className="btn" type="button" onClick={onClose}>
          {t('Cancel')}
        </button>
        <button className="btn primary" type="submit" disabled={busy}>
          {t('Create the subdiagram')}
        </button>
      </div>
    </form>
  );
}

function activeTasks(project) {
  const active = project.tasks.filter((task) => Object.hasOwn(activeStatuses, task.status));
  if (!active.length) return [];
  const nodes = new Map(project.nodes.map((node) => [node.id, node]));
  const edges = new Map(project.edges.map((edge) => [edge.id, edge]));
  const diagramByNode = new Map();
  function diagramFor(id) {
    let node = nodes.get(id);
    if (!node) return;
    const path = [];
    while (node && !named(node) && !diagramByNode.has(node.id)) {
      path.push(node.id);
      // A local edit may temporarily form a cycle before proposal validation.
      diagramByNode.set(node.id, rootDiagram);
      node = nodes.get(node.parent);
    }
    const diagram = node && named(node) ? node : diagramByNode.get(node?.id) || rootDiagram;
    for (const step of path) diagramByNode.set(step, diagram);
    return diagram;
  }
  return active.map((task) => {
    const diagrams = new Set();
    for (const id of task.anchors || []) {
      const edge = edges.get(id);
      for (const endpoint of edge ? [edge.source, edge.target] : [id]) {
        const diagram = diagramFor(endpoint);
        if (diagram) diagrams.add(diagram);
      }
    }
    return { task, diagrams: [...diagrams] };
  });
}

export function DiagramActivity({ project, onTask }) {
  const rows = useMemo(() => activeTasks(project), [project.nodes, project.edges, project.tasks]);
  return (
    <section className="diagram-activity" aria-label={t('Active tasks')}>
      <h3>{t('Active tasks')}</h3>
      {rows.length ? (
        <ul>
          {rows.map(({ task, diagrams }) => (
            <li key={task.id}>
              <button type="button" onClick={() => onTask(task)}>
                <strong>{task.label}</strong>
                <span className="diagram-task-state">
                  <span className={'status ' + task.status}>
                    <i />
                    {activeStatuses[task.status]}
                  </span>
                  <span>
                    <UserRound size={12} /> {task.owner || t('No assignee')}
                  </span>
                </span>
                <small>
                  <Layers size={12} />{' '}
                  {diagrams.length ? diagrams.map((d) => d.label).join(' · ') : t('Not pinned')}
                </small>
              </button>
            </li>
          ))}
        </ul>
      ) : (
        <p>{t('No active tasks.')}</p>
      )}
    </section>
  );
}

export function SequenceDiagram({ diagram, onEdit, editable }) {
  const filled = Boolean(diagram.sequence?.messages?.length);
  return (
    <section className="diagram-sequence" aria-label={t('Sequence · {label}', { label: diagram.label })}>
      <header className="diagram-sequence-header">
        <div>
          <h2>{diagram.label}</h2>
          {diagram.description && <p>{diagram.description}</p>}
        </div>
        {editable && (
          <button className="btn small" type="button" onClick={() => onEdit(diagram)}>
            <Pencil size={14} /> {filled ? t('Edit the sequence') : t('Add a sequence')}
          </button>
        )}
      </header>
      {filled ? (
        <Sequence sequence={diagram.sequence} title={diagram.label} />
      ) : (
        <p className="diagram-empty">{t('No participants or messages.')}</p>
      )}
    </section>
  );
}
