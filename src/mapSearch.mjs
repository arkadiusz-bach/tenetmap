import { pathTo } from './submaps.mjs';
import { t } from './i18n.mjs';

// Matches in these fields come first, in this order.
const fieldRank = { [t('Name')]: 0, [t('Actor')]: 1, [t('Tag')]: 2 };

function findField(element, term) {
  const fields = [
    [t('Name'), element.label],
    ...(element.actors || []).map((value) => [t('Actor'), value]),
    ...(element.tags || []).map((value) => [t('Tag'), value]),
    [t('Description'), element.description],
    [t('Condition'), element.condition],
    ...(element.assumptions || []).map((value) => [t('Assumption'), value]),
    ...(element.sequence?.participants || []).map((name) => [t('Participant'), name]),
    ...(element.sequence?.messages || []).map((m) => [t('Message'), m.from + ' → ' + m.to + ' · ' + m.label]),
    [t('Owner'), element.owner],
    ['ID', element.id],
  ];
  for (const [field, value] of fields) {
    if (!value) continue;
    const text = value.replace(/\s+/gu, ' ').trim();
    const at = text.toLocaleLowerCase('pl').indexOf(term);
    if (at !== -1) return { field, text, at };
  }
  return null;
}

export function searchMap(elements, nodes, projectName, query) {
  const term = query.trim().replace(/\s+/gu, ' ').toLocaleLowerCase('pl');
  if (!term) return { results: [], matchingIds: null };
  const results = [];
  const matchingIds = new Set();
  for (const element of elements) {
    const found = findField(element, term);
    if (!found) continue;
    matchingIds.add(element.id);
    let parents;
    if (element.source) {
      const source = pathTo(nodes, element.source);
      const target = pathTo(nodes, element.target);
      for (const node of [...source, ...target]) matchingIds.add(node.id);
      parents = source.slice(0, -1).filter((node, i) => node.id === target[i]?.id && i < target.length - 1);
    } else {
      parents = pathTo(nodes, element.parent);
      for (const node of parents) matchingIds.add(node.id);
    }
    const { field, text, at } = found;
    const start = Math.max(0, at - 38);
    const end = Math.min(text.length, at + term.length + 62);
    results.push({
      id: element.id,
      label: element.label || (element.source
        ? (nodes.get(element.source)?.label || element.source) + ' → ' + (nodes.get(element.target)?.label || element.target)
        : element.id),
      path: [projectName, ...parents.map((node) => node.label || node.id)].join(' › '),
      field,
      before: (start ? '…' : '') + text.slice(start, at),
      hit: text.slice(at, at + term.length),
      after: text.slice(at + term.length, end) + (end < text.length ? '…' : ''),
    });
  }
  results.sort((a, b) => (fieldRank[a.field] ?? 3) - (fieldRank[b.field] ?? 3));
  return { results, matchingIds };
}
