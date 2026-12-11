import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';

// The whole document of a project is called the project, not the map (assumption z-jedna-mapa). "Map" stays only for
// the views that are maps: the Mapa view of the System and its scenario map (zs-system, zs-widoki), the C4 map, and the
// map of the repository and of its docs in the Atlas. Each text below names one of those; a new text that says "map"
// must name one of them too, and then joins this list.
const VIEW_TEXTS = new Set([
  'Add {headings} headings or the {related} frontmatter to tie this document to the code and to the map of the repository docs.',
  'Building the map of relations of the repository docs…',
  'C4 map',
  'Choose a scenario above (S) to see its steps on the map. Double-click a container to open it in place; point at an element to see its connections.',
  'Computing the PageRank of the repository map…',
  'Copy the map',
  'Expand to see them on the map',
  'Highlight on the map: {label}',
  'Highlight work on the map',
  'Map',
  'Map of relations',
  'No data of the repository map.',
  'No places: send no x, y, w or h; the map lays everything out (layout: manual only on purpose).',
  'No scenario map yet',
  'Not on the map',
  'Nothing on this level of the map',
  'On the map',
  'Read get_rules: the assumptions zs-* of the group Mapa scenariuszy (System) bind the diagrams.',
  'Repository map',
  'Repository map (PageRank)',
  'Show the whole map',
  'The scenario map draws scenarios whose steps name the containers and components they pass. An agent writes them into the model with put_units: services with c4, sys and parts, scenarios with steps and frames.',
  'The scenario map lays the elements out by itself, so {field} is ignored; leave it out, or set layout: manual at the root to keep stored places.',
  'Type a phrase or press “{map}”, “{dependencies}”, “{classes}” or “{calls}”.',
]);

// Words of a text, without placeholders and code: {map_url}, `propose_map_change` and get_project_map are names.
function words(text) {
  return text.replace(/\{[^}]*\}/g, ' ').replace(/`[^`]*`/g, ' ').replace(/\b\w*_\w*\b/g, ' ');
}

const ENGLISH = /\bmaps?\b/i;
const POLISH = /\bmap(a|y|ie|ę|ą|om|ami|ach)?\b/i;

test('a text says "map" only for a view that is a map, in English and in Polish', () => {
  const catalog = JSON.parse(readFileSync(new URL('../locales/pl.json', import.meta.url), 'utf8'));
  const stray = [];
  for (const [text, translation] of Object.entries(catalog)) {
    const forms = typeof translation === 'string' ? [translation] : Object.values(translation);
    const says = ENGLISH.test(words(text)) || forms.some((form) => POLISH.test(words(form)));
    if (says && !VIEW_TEXTS.has(text)) stray.push(text);
  }
  assert.deepEqual(stray, [], 'say "project" (or "System", "diagram") for the whole document of a project');
});

test('every allowed text still exists, so the list does not keep stale entries', () => {
  const catalog = JSON.parse(readFileSync(new URL('../locales/pl.json', import.meta.url), 'utf8'));
  assert.deepEqual([...VIEW_TEXTS].filter((text) => !(text in catalog)), []);
});

test('the words of a text leave out placeholders, code and identifiers', () => {
  assert.equal(ENGLISH.test(words('Open it in the app: {map_url}')), false);
  assert.equal(ENGLISH.test(words('change it with `propose_map_change` or get_project_map')), false);
  assert.equal(ENGLISH.test(words('The map is at revision {revision}.')), true);
  assert.equal(POLISH.test(words('Projekt ma rewizję {revision}.')), false);
  assert.equal(POLISH.test(words('Mapa ma rewizję {revision}.')), true);
  assert.equal(POLISH.test(words('Szkice mapy: {count}')), true);
});
