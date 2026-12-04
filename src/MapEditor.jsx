import React, { useMemo, useState } from 'react';
import SequenceEditor, { editSequence, readSequence } from './SequenceEditor.jsx';
import { projectAssumptionFilter } from './assumptions.mjs';
import { nodeTypeLabels } from './nodeTypes.js';
import { parseTags } from './tags.mjs';
import { t, tn } from './i18n.mjs';

const editableTypes = ['note', 'assumption', 'start', 'action', 'decision', 'end', 'blocked_end', 'group'];

export function freePosition(nodes) {
  for (let i = 0; ; i++) {
    const x = 30 + (i % 3) * 270;
    const y = 20 + Math.floor(i / 3) * 164;
    // Leave room between the 212 px cards for arrows when adding to an existing row.
    if (nodes.every((node) => Math.abs(node.x - x) >= 238 || Math.abs(node.y - y) >= 95)) {
      return { x, y };
    }
  }
}

function collectDescendants(id, nodes) {
  const children = new Map();
  for (const n of nodes) {
    if (!children.has(n.parent)) children.set(n.parent, []);
    children.get(n.parent).push(n.id);
  }
  const queue = [id];
  const result = new Set(queue);
  while (queue.length) {
    for (const child of children.get(queue.pop()) || []) {
      if (!result.has(child)) {
        queue.push(child);
        result.add(child);
      }
    }
  }
  return result;
}

function removedIds(element, project) {
  if (!element) return new Set();
  if (element.source) return new Set([element.id]);
  const ids = collectDescendants(element.id, project.nodes);
  for (const edge of project.edges) {
    if (ids.has(edge.source) || ids.has(edge.target)) ids.add(edge.id);
  }
  return ids;
}

function ElementOptions({ items }) {
  return items.map((item) => (
    <option key={item.id} value={item.id}>
      {item.label || item.id}
    </option>
  ));
}

export default function MapEditor({
  project,
  element,
  parentId = null,
  initialType = 'note',
  initialKind = 'node',
  initialRelation = '',
  onSubmit,
  onClose,
  busy = false,
}) {
  const [kind, setKind] = useState(() => {
    if (element) return element.source ? 'edge' : 'node';
    return initialKind === 'edge' && project.nodes.length ? 'edge' : 'node';
  });
  const [removing, setRemoving] = useState(false);
  const [sequence, setSequence] = useState(() => editSequence(element?.sequence));
  const [sequenceChanged, setSequenceChanged] = useState(false);
  const siblings = project.nodes.filter((node) => (node.parent ?? null) === parentId);
  const endpoints = siblings.length ? siblings : project.nodes;
  const [form, setForm] = useState(() => ({
    type: initialType,
    parent: parentId || '',
    label: '',
    description: '',
    owner: '',
    source: endpoints[0]?.id || '',
    target: endpoints[1]?.id || endpoints[0]?.id || '',
    condition: '',
    relation: initialRelation,
    ...element,
    // A draft can hold null here after a rule became binding again.
    status: element?.status || 'accepted',
    superseded_by: element?.superseded_by || '',
    rationale: element?.rationale || '',
    decided: element?.decided || '',
    assumptions: (element?.assumptions || []).join('\n'),
    tags: (element?.tags || []).join(', '),
    actors: (element?.actors || []).join(', '),
  }));
  const [id] = useState(() => element?.id || crypto.randomUUID());
  const [anchors, setAnchors] = useState(
    () => new Set(project.tasks.filter((task) => task.anchors.includes(id)).map((task) => task.id)),
  );
  const [replacements, setReplacements] = useState({});
  const [message, setMessage] = useState('');
  const isNode = kind === 'node';
  const isDiagram = element?.type === 'diagram';
  const rulesDiagram = project.nodes.some((n) => n.id === form.parent && n.diagram_kind === 'assumptions');
  const isProjectAssumption = useMemo(() => projectAssumptionFilter(project), [project]);
  const rulesOnly =
    initialType === 'assumption' &&
    project.nodes.some((n) => n.id === parentId && n.diagram_kind === 'assumptions');
  const excluded = element ? removedIds(element, project) : new Set();
  const availableParents = project.nodes.filter(
    (n) =>
      !excluded.has(n.id) &&
      n.diagram_kind !== 'sequence' &&
      (n.diagram_kind !== 'assumptions' || form.type === 'assumption' || isDiagram),
  );
  const affected = removing
    ? project.tasks.filter((task) => task.anchors.some((anchor) => excluded.has(anchor)))
    : [];
  const survivors = removing ? [...project.nodes, ...project.edges].filter((i) => !excluded.has(i.id)) : [];

  function field(key) {
    return {
      value: form[key] ?? '',
      onChange: (event) => {
        setMessage('');
        const value = event.target.value;
        setForm((prev) => ({ ...prev, [key]: value }));
      },
    };
  }

  function toggleTask(taskId) {
    setMessage('');
    setAnchors((previous) => {
      const next = new Set(previous);
      if (next.has(taskId)) next.delete(taskId);
      else next.add(taskId);
      return next;
    });
  }

  function submit(event) {
    event.preventDefault();
    if (removing) {
      const operations = [{ op: 'remove', kind, id }];
      for (const task of affected) {
        const keep = task.anchors.filter((anchor) => !excluded.has(anchor));
        const replacement = replacements[task.id];
        if (replacement && !keep.includes(replacement)) keep.push(replacement);
        operations.push({ op: 'update', kind: 'task', id: task.id, values: { anchors: keep } });
      }
      const label = element.label || id;
      onSubmit(
        operations,
        isNode ? t('Delete the node “{label}”', { label }) : t('Delete the transition “{label}”', { label }),
      );
      return;
    }
    const values = {
      label: form.label.trim(),
      description: form.description.trim(),
      assumptions: form.assumptions
        .split('\n')
        .map((s) => s.trim())
        .filter(Boolean),
    };
    if (isNode) {
      if (!values.label) {
        setMessage(t('Enter the name of the node.'));
        return;
      }
      Object.assign(values, {
        type: form.type,
        parent: form.parent || null,
        owner: (form.owner || '').trim() || null,
      });
      // Status fields belong to assumptions. Send only real changes, so an untouched rule stays out of the diff.
      const rule = form.type === 'assumption';
      const decision = {
        status: rule && form.status !== 'accepted' ? form.status : null,
        superseded_by: rule && form.status === 'superseded' && form.superseded_by ? form.superseded_by : null,
        rationale: rule ? (form.rationale || '').trim() || null : (element?.rationale ?? null),
        decided: rule ? form.decided || null : (element?.decided ?? null),
      };
      for (const [key, value] of Object.entries(decision)) {
        if ((element?.[key] ?? null) !== value) values[key] = value;
      }
      try {
        for (const key of ['actors', 'tags']) {
          if (form[key].trim() || element?.[key]?.length) values[key] = parseTags(form[key]);
        }
      } catch (error) {
        setMessage(error.message);
        return;
      }
      if (!element) {
        const peers = project.nodes.filter((node) => (node.parent ?? null) === values.parent);
        Object.assign(values, freePosition(peers));
      }
      if (sequenceChanged && (sequence || element?.sequence)) {
        try {
          values.sequence = readSequence(sequence);
        } catch (error) {
          setMessage(error.message);
          return;
        }
      }
    } else {
      Object.assign(values, { source: form.source, target: form.target, condition: form.condition.trim() });
      if (form.relation || element?.relation) values.relation = form.relation || null;
    }

    const operations = [];
    if (element) {
      const patch = Object.fromEntries(
        Object.entries(values).filter(
          ([key, value]) => JSON.stringify(element[key]) !== JSON.stringify(value),
        ),
      );
      if (Object.keys(patch).length) operations.push({ op: 'update', kind, id, values: patch });
    } else {
      operations.push({ op: 'add', kind, id, values });
    }
    for (const task of project.tasks) {
      const attached = task.anchors.includes(id);
      if (anchors.has(task.id) === attached) continue;
      const updated = attached ? task.anchors.filter((anchor) => anchor !== id) : [...task.anchors, id];
      operations.push({ op: 'update', kind: 'task', id: task.id, values: { anchors: updated } });
    }
    if (!operations.length) {
      setMessage(t('There are no changes to save.'));
      return;
    }
    const label = values.label || form.source + ' → ' + form.target;
    const reason = element
      ? isNode
        ? t('Edit the node “{label}”', { label })
        : t('Edit the transition “{label}”', { label })
      : isNode
        ? t('Add the node “{label}”', { label })
        : t('Add the transition “{label}”', { label });
    onSubmit(operations, reason);
  }

  return (
    <form className="map-editor" onSubmit={submit}>
      {removing ? (
        <>
          <h3>{t('Deleting the element “{label}”', { label: element.label || id })}</h3>
          <p>
            {tn(
              'The draft will delete one element of the map. Tasks keep their history.',
              'The draft will delete {count} elements of the map. Tasks keep their history.',
              excluded.size,
            )}
          </p>
          {affected.map((task) => (
            <label className="field" key={task.id}>
              {task.label}
              <select
                value={replacements[task.id] || ''}
                onChange={(event) => {
                  const value = event.target.value;
                  setReplacements((prev) => ({ ...prev, [task.id]: value }));
                }}
              >
                <option value="">{t('Unpin from the deleted elements')}</option>
                <ElementOptions items={survivors} />
              </select>
            </label>
          ))}
        </>
      ) : (
        <>
          {!element && !rulesOnly && (
            <label className="field">
              {t('Element to add')}
              <select
                aria-label={t('Element to add')}
                value={kind}
                onChange={(event) => {
                  setMessage('');
                  setKind(event.target.value);
                }}
              >
                <option value="node">{t('Node')}</option>
                <option value="edge" disabled={!project.nodes.length}>
                  {t('Arrow')}
                </option>
              </select>
            </label>
          )}
          <label className="field">
            {isNode ? t('Node name') : t('Arrow label')}
            <input autoFocus required={isNode} maxLength={16000} {...field('label')} />
          </label>
          {isNode && !element && (
            <p className="editor-hint">{t('A name is enough. You can add connections later.')}</p>
          )}
          {isNode ? (
            <label className="field">
              {t('Node type')}
              <select {...field('type')} disabled={isDiagram || rulesDiagram}>
                {(isDiagram ? ['diagram'] : editableTypes).map((type) => (
                  <option key={type} value={type}>
                    {nodeTypeLabels[type]}
                  </option>
                ))}
              </select>
            </label>
          ) : (
            <>
              <label className="field">
                {t('Connection kind')}
                <select {...field('relation')}>
                  <option value="">{t('Ordinary transition')}</option>
                  <option value="assumption">{t('Assumption')}</option>
                </select>
              </label>
              <div className="form-row">
                <label className="field">
                  {t('Arrow start')}
                  <select aria-label={t('Arrow start')} {...field('source')} required>
                    <ElementOptions items={project.nodes} />
                  </select>
                </label>
                <label className="field">
                  {t('Arrow end')}
                  <select aria-label={t('Arrow end')} {...field('target')} required>
                    <ElementOptions items={project.nodes} />
                  </select>
                </label>
              </div>
              <label className="field">
                {t('Transition condition')}
                <input {...field('condition')} maxLength={16000} />
              </label>
            </>
          )}
          <label className="field">
            {t('Description')}
            <textarea rows="2" maxLength={16000} {...field('description')} />
          </label>
          {isNode && (
            <label className="field">
              {t('Actors')}
              <input placeholder={t('e.g. Customer, Shop')} {...field('actors')} />
            </label>
          )}
          {isNode && (
            <label className="field">
              {t('Tags')}
              <input placeholder={t('e.g. payment, logic')} {...field('tags')} />
            </label>
          )}
          {isNode && form.type === 'assumption' && (
            <p className="editor-hint">
              {!isProjectAssumption({ id, type: form.type, parent: form.parent })
                ? t('This assumption belongs to the selected subdiagram.')
                : form.status === 'accepted'
                  ? t('This assumption is binding in the whole project.')
                  : t('With this status, this project assumption is not binding. Agents see it with a mark.')}
            </p>
          )}
          {isNode && form.type === 'assumption' && (
            <>
              <div className="form-row">
                <label className="field">
                  {t('Assumption status')}
                  <select {...field('status')}>
                    <option value="accepted">{t('Binding')}</option>
                    <option value="proposed">{t('Proposal (not binding)')}</option>
                    <option value="superseded">{t('Superseded')}</option>
                  </select>
                </label>
                <label className="field">
                  {t('Decision date')}
                  <input type="date" {...field('decided')} />
                </label>
              </div>
              {form.status === 'superseded' && (
                <label className="field">
                  {t('Superseded by')}
                  <select aria-label={t('Superseded by')} {...field('superseded_by')}>
                    <option value="">{t('No successor')}</option>
                    <ElementOptions
                      items={project.nodes.filter((node) => node.type === 'assumption' && node.id !== id)}
                    />
                  </select>
                </label>
              )}
              <label className="field">
                {t('Rationale')}
                <textarea
                  rows="2"
                  maxLength={16000}
                  placeholder={t('Why it was decided this way and what the alternatives were')}
                  {...field('rationale')}
                />
              </label>
            </>
          )}
          <details className="editor-options" key={kind} open={element ? true : undefined}>
            <summary>{t('More settings')}</summary>
            {isNode && (
              <div className="form-row">
                <label className="field">
                  {t('Parent node')}
                  <select aria-label={t('Parent node')} {...field('parent')}>
                    <option value="">{t('Top level')}</option>
                    <ElementOptions items={availableParents} />
                  </select>
                </label>
                <label className="field">
                  {t('Owner')}
                  <input {...field('owner')} maxLength={16000} placeholder={t('A person or an agent')} />
                </label>
              </div>
            )}
            <label className="field">
              {t('Assumptions')}
              <textarea rows="2" {...field('assumptions')} placeholder={t('One assumption per line')} />
            </label>
            {isNode && (!isDiagram || element.diagram_kind === 'sequence') && (
              <SequenceEditor
                draft={sequence}
                onChange={(value) => {
                  setSequence(value);
                  setSequenceChanged(true);
                  setMessage('');
                }}
              />
            )}
            {project.tasks.length > 0 && (
              <details>
                <summary>{t('Pinned tasks ({count})', { count: anchors.size })}</summary>
                <div style={{ display: 'grid', gap: 7, margin: '10px 0' }}>
                  {project.tasks.map((task) => (
                    <label key={task.id} style={{ display: 'flex', alignItems: 'center', gap: 8 }}>
                      <input
                        type="checkbox"
                        style={{ width: 'auto' }}
                        checked={anchors.has(task.id)}
                        onChange={() => toggleTask(task.id)}
                      />
                      {task.label}
                    </label>
                  ))}
                </div>
              </details>
            )}
          </details>
        </>
      )}
      {message && <p role="status">{message}</p>}
      <div className="form-actions">
        {element && !removing && (
          <button
            className="btn danger"
            type="button"
            onClick={() => {
              setMessage('');
              setRemoving(true);
            }}
          >
            {t('Delete the element')}
          </button>
        )}
        <button className="btn" type="button" onClick={() => (removing ? setRemoving(false) : onClose())}>
          {removing ? t('Back') : t('Cancel')}
        </button>
        <button className={'btn ' + (removing ? 'danger' : 'primary')} type="submit" disabled={busy}>
          {removing ? t('Add the deletion to the draft') : element ? t('Save in the draft') : t('Add to the draft')}
        </button>
      </div>
    </form>
  );
}
