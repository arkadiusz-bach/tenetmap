import { t } from './i18n.mjs';

export function parseTags(text) {
  const tags = [];
  const seen = new Set();
  for (const entry of text.split(',')) {
    const tag = entry.trim();
    const key = tag.toLocaleLowerCase('pl');
    if (!tag || seen.has(key)) continue;
    if (Array.from(tag).length > 48) throw Error(t('A tag can have at most 48 characters.'));
    tags.push(tag);
    if (tags.length > 32) throw Error(t('You can add at most 32 tags.'));
    seen.add(key);
  }
  return tags;
}
