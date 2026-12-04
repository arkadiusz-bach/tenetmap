import { useMemo, useReducer, useRef } from 'react';
import { t, tn } from './i18n.mjs';
import { compileDraft, previewDraft } from './manualDraft.mjs';
import { isLocalReviewer } from './team.mjs';

const empty = { record: null, working: null, operations: [], storageWarning: '' };
const key = (id) => 'tenetmap.manual-draft.v1.' + id;
const allowedFields = {
  node: [
    'label',
    'type',
    'x',
    'y',
    'description',
    'assumptions',
    'parent',
    'owner',
    'sequence',
    'diagram_kind',
    'tags',
    'actors',
    'status',
    'superseded_by',
    'rationale',
    'decided',
  ],
  edge: ['label', 'source', 'target', 'condition', 'description', 'assumptions', 'relation'],
  task: ['anchors'],
};

function checkBase(project, pid) {
  if (
    !project ||
    project.id !== pid ||
    !Number.isInteger(project.revision) ||
    project.revision < 1 ||
    ![project.nodes, project.edges, project.tasks].every(Array.isArray)
  )
    throw Error(t('Wait until the approved map has loaded.'));
}

function checkBatch(operations, reason) {
  if (!Array.isArray(operations) || !operations.length) throw Error(t('No operations to add to the draft.'));
  if (typeof reason !== 'string' || !reason.trim() || reason.length > 16000)
    throw Error(t('Give a short description of the change.'));
  for (const operation of operations) {
    const { kind, id, op, values = {} } = operation || {};
    if (
      typeof id !== 'string' ||
      !/^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,119}$/.test(id) ||
      !Object.hasOwn(allowedFields, kind) ||
      !['add', 'update', 'remove'].includes(op) ||
      !values ||
      typeof values !== 'object' ||
      Array.isArray(values) ||
      Object.keys(values).some((field) => !allowedFields[kind].includes(field)) ||
      (op === 'remove' && Object.keys(values).length)
    )
      throw Error(t('Invalid draft operation.'));
  }
}

function projectSnapshot(project) {
  // History can be much larger than the graph. The history view reads the latest
  // published history independently of the frozen editable fields.
  return structuredClone({ ...project, history: [] });
}

function rebuild(record, pid) {
  checkBase(record.base, pid);
  if (
    !Array.isArray(record.batches) ||
    (record.proposalId === null
      ? record.expectedVersion !== null
      : typeof record.proposalId !== 'string' ||
        !record.proposalId ||
        !Number.isInteger(record.expectedVersion) ||
        record.expectedVersion < 1)
  )
    throw Error(t('The saved draft is damaged.'));
  let working = record.base;
  for (const { operations, reason } of record.batches) {
    checkBatch(operations, reason);
    working = previewDraft(working, operations);
  }
  return { record, working, operations: compileDraft(record.base, working), storageWarning: '' };
}

function restore(pid) {
  try {
    const json = sessionStorage.getItem(key(pid));
    return json ? rebuild(JSON.parse(json), pid) : empty;
  } catch {
    return { ...empty, storageWarning: t('Could not read the draft from the storage of this tab.') };
  }
}

export function useManualDraft(pid, publishedProject) {
  const cache = useRef(new Map());
  const [, refresh] = useReducer((generation) => generation + 1, 0);
  if (!cache.current.has(pid)) cache.current.set(pid, restore(pid));
  const entry = cache.current.get(pid);
  // Reading from the cache inside each event handles multiple edits before React renders again.
  function save(next, projectId = pid) {
    let storageWarning = '';
    try {
      if (next.record) sessionStorage.setItem(key(projectId), JSON.stringify(next.record));
      else sessionStorage.removeItem(key(projectId));
    } catch {
      storageWarning = next.record
        ? t('The storage of this tab is unavailable or full. A reload may lose the latest changes.')
        : t('Could not remove the saved draft from the storage of this tab.');
    }
    cache.current.set(projectId, { ...next, storageWarning });
    refresh();
  }

  function addBatch(record, working, operations, reason) {
    checkBatch(operations, reason);
    const batch = { operations: structuredClone(operations), reason: reason.trim() };
    const next = previewDraft(working, batch.operations);
    const delta = compileDraft(working, next);
    if (!delta.length) throw Error(t('This edit has no changes.'));
    save({
      record: { ...record, batches: [...record.batches, batch] },
      working: next,
      operations: working === record.base ? delta : compileDraft(record.base, next),
    });
  }

  function stage(operations, reason) {
    const current = cache.current.get(pid);
    if (current.record) return addBatch(current.record, current.working, operations, reason);
    checkBase(publishedProject, pid);
    const base = projectSnapshot(publishedProject);
    addBatch({ base, proposalId: null, expectedVersion: null, batches: [] }, base, operations, reason);
  }

  function resume(proposal) {
    if (cache.current.get(pid).record) throw Error(t('First finish or discard the current edit of the map.'));
    checkBase(publishedProject, pid);
    if (
      proposal?.project_id !== pid ||
      !proposal.id ||
      !Number.isInteger(proposal.version) ||
      proposal.version < 1 ||
      !(proposal.source === 'ui' || isLocalReviewer(proposal.author)) ||
      !['pending', 'changes_requested'].includes(proposal.status)
    )
      throw Error(t('You can continue only an active manual proposal of this project.'));
    if (proposal.base_revision !== publishedProject.revision)
      throw Error(t('Before editing, compare the proposal with the current revision of the map.'));
    const base = projectSnapshot(publishedProject);
    const record = { base, proposalId: proposal.id, expectedVersion: proposal.version, batches: [] };
    addBatch(record, base, proposal.operations, proposal.reason);
  }

  function undo() {
    const record = cache.current.get(pid).record;
    if (!record?.batches.length) return;
    const batches = record.batches.slice(0, -1);
    save(batches.length || record.proposalId ? rebuild({ ...record, batches }, pid) : empty);
  }

  const project = useMemo(
    () => (entry.working ? { ...entry.working, history: publishedProject?.history || [] } : publishedProject),
    [entry.working, publishedProject],
  );
  const batches = entry.record?.batches || [];
  return {
    record: entry.record,
    project,
    operations: entry.operations,
    reason: batches.length > 1 ? tn('Map edit in {count} step', 'Map edit in {count} steps', batches.length) : batches[0]?.reason || '',
    storageWarning: entry.storageWarning,
    stage,
    undo,
    clear: (projectId = pid) => save(empty, projectId),
    resume,
  };
}

export default useManualDraft;
