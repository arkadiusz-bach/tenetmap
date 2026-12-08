import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { translator } from '../src/i18n.mjs';
import { pageOf, pageTitle } from '../src/shell/pages.mjs';

// People call the time boxes of a project iterations, in Polish the feminine „iteracja”. The API and MCP field
// cycle, the project's cycles, the page key cycles, the address's cycle and the shortcut g c keep the old name; these
// checks are about what people read.
const catalog = JSON.parse(readFileSync(new URL('../locales/pl.json', import.meta.url), 'utf8'));
const read = (path) => readFileSync(new URL('../src/' + path, import.meta.url), 'utf8');
const pl = translator('pl');

// A cycle of a graph (dependencies that wait for themselves, nodes nested in themselves) is not an iteration.
const GRAPH_CYCLES = [
  'Nesting the nodes makes a cycle at {id}.',
  'The dependencies form a cycle: {tasks}',
  'These prerequisites would make a cycle: the task would wait for itself.',
  'These required tasks do not exist: {tasks}. A task can depend only on existing tasks, ' +
    'so dependencies never make a cycle.',
  'These tasks would make a cycle: the subtask would sit under itself.',
];

test('no text calls an iteration a cycle: only the cycles of a graph keep the word', () => {
  const cycles = Object.keys(catalog).filter((key) => /cycle/i.test(key));
  assert.deepEqual(cycles.sort(), [...GRAPH_CYCLES].sort());
});

// The forms that agreed with the masculine „cykl”, and the old word itself.
const MASCULINE = ['Bieżący', 'Nowy ', 'Ten ', 'jego', 'do niego', 'Straci go', 'Zakończony', 'cykl'];
// Texts about an iteration whose English does not name it: their Polish agrees with „iteracja” all the same.
const ABOUT_AN_ITERATION = ['A week or two of work to finish together; its tasks show how it goes.', 'Ended {date}'];

test('every Polish text about an iteration agrees with the feminine „iteracja”', () => {
  const named = Object.keys(catalog).filter((key) => key.includes('teration'));
  assert.ok(named.length >= 25, 'the texts of iterations name them: ' + named.length);
  for (const key of [...named, ...ABOUT_AN_ITERATION]) {
    const value = catalog[key];
    assert.ok(value, key);
    for (const form of typeof value === 'string' ? [value] : Object.values(value)) {
      for (const word of MASCULINE) assert.ok(!form.includes(word), `${key} → ${form}: „${word.trim()}”`);
    }
  }
});

test('the Polish words of an iteration, as the design fixes them', () => {
  assert.equal(pl.t('Iterations'), 'Iteracje');
  assert.equal(pl.t('Iteration'), 'Iteracja');
  assert.equal(pl.t('Iteration {number}', { number: 2 }), 'Iteracja 2');
  assert.equal(pl.t('Current iteration'), 'Bieżąca iteracja');
  assert.equal(pl.t('New iteration'), 'Nowa iteracja');
  assert.equal(pl.t('No iteration'), 'Brak iteracji');
  assert.deepEqual([1, 3, 5, 22].map((count) => pl.tn('{count} iteration', '{count} iterations', count)),
    ['1 iteracja', '3 iteracje', '5 iteracji', '22 iteracje']);
  assert.equal(pl.t('This iteration overlaps iteration {number}.', { number: 2 }),
    'Ta iteracja nakłada się na iterację 2.');
  assert.equal(pl.t('Ended {date}', { date: '29 lis' }), 'Minęła 29 lis');
  assert.equal(pl.t('A week or two of work to finish together; its tasks show how it goes.'),
    'Tydzień lub dwa pracy do wspólnego ukończenia; jej zadania pokazują, jak idzie.');
  // The questions before a delete are the iteration's own: a milestone („kamień milowy”) is masculine. The name says
  // which iteration, once; the rest says what its tasks lose.
  const lose = (count) => pl.tn('Delete “{name}”? {count} task loses this iteration.',
    'Delete “{name}”? {count} tasks lose this iteration.', count, { name: 'Iteracja 2' });
  assert.deepEqual([1, 3, 5, 22].map(lose), [
    'Usunąć „Iteracja 2”? 1 zadanie straci tę iterację.',
    'Usunąć „Iteracja 2”? 3 zadania stracą tę iterację.',
    'Usunąć „Iteracja 2”? 5 zadań straci tę iterację.',
    'Usunąć „Iteracja 2”? 22 zadania stracą tę iterację.',
  ]);
  assert.equal(pl.t('Delete “{name}”? No task carries this iteration.', { name: 'Iteracja 2' }),
    'Usunąć „Iteracja 2”? Żadne zadanie nie należy do tej iteracji.');
  // The delete button names what it deletes in a form that needs no case of the name.
  assert.equal(pl.t('Delete {name}', { name: 'Iteracja 2' }), 'Usuń: Iteracja 2');
  assert.equal(pl.t('Edit {name}', { name: 'Iteracja 2' }), 'Edytuj: Iteracja 2');
});

test('the page of iterations has texts of its own where the shared ones speak of something masculine', () => {
  const page = read('projects/CyclesPage.jsx');
  assert.doesNotMatch(page, /t\('Current'\)/, 'the section of the current iteration');
  assert.match(page, /t\('Current iteration'\)/);
  // The questions before a delete, exactly: the milestones' and the iteration's begin alike.
  const milestones = ['Delete “{name}”? {count} task loses it.', 'Delete “{name}”? {count} tasks lose it.',
    'Delete “{name}”? No task carries it.'];
  for (const text of milestones) assert.ok(!page.includes(`'${text}'`), 'a milestone’s question: ' + text);
  const own = ['Delete “{name}”? {count} task loses this iteration.',
    'Delete “{name}”? {count} tasks lose this iteration.', 'Delete “{name}”? No task carries this iteration.'];
  for (const text of own) assert.ok(page.includes(`'${text}'`), 'the iteration’s question: ' + text);
});

test('the page is called Iterations, and keeps its key and its shortcut', () => {
  assert.equal(pageTitle('cycles'), 'Iterations');
  assert.equal(pageOf('cycles').shortcut, 'g c');
});
