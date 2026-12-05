import assert from 'node:assert/strict';
import test from 'node:test';
import { COOKIE, pickLanguage, pluralForm, translator } from '../src/i18n.mjs';

test('the cookie of the language switch wins over the browser languages', () => {
  assert.equal(pickLanguage(`theme=dark; ${COOKIE}=pl`, ['en-US']), 'pl');
  assert.equal(pickLanguage(`${COOKIE}=de`, ['de-DE', 'pl-PL', 'en']), 'pl');
  assert.equal(pickLanguage('', ['fr-FR', 'EN-gb']), 'en');
  assert.equal(pickLanguage('', []), 'en');
});

test('plural categories follow CLDR for whole numbers', () => {
  // The same table as internal/i18n/catalog_test.go.
  const polish = { 0: 'many', 1: 'one', 2: 'few', 4: 'few', 5: 'many', 11: 'many', 12: 'many', 14: 'many',
    21: 'many', 22: 'few', 104: 'few', 112: 'many', 1000: 'many' };
  for (const [count, form] of Object.entries(polish)) assert.equal(pluralForm('pl', Number(count)), form, count);
  assert.deepEqual([0, 1, 2].map((count) => pluralForm('en', count)), ['other', 'one', 'other']);
});

test('English text stays as written and fills its placeholders', () => {
  const { t, tn } = translator('en');
  assert.equal(t('Delete {name}?', { name: 'orders' }), 'Delete orders?');
  assert.equal(t('Missing {name} stays visible.'), 'Missing {name} stays visible.');
  assert.equal(tn('{count} draft', '{count} drafts', 1), '1 draft');
  assert.equal(tn('{count} draft', '{count} drafts', 3), '3 drafts');
});

test('a language without a translation falls back to the English text', () => {
  const { t, tn } = translator('pl');
  assert.equal(t('A text that pl.json does not translate {x}.', { x: 1 }), 'A text that pl.json does not translate 1.');
  assert.equal(tn('{count} thing nobody translated', '{count} things nobody translated', 5),
    '5 things nobody translated');
});
