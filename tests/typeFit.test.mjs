import assert from 'node:assert/strict';
import test from 'node:test';
import { estimateWidth, fitType } from '../src/typeFit.mjs';

test('a short name takes one line, as large as the width of the box lets it', () => {
  // By the estimate "Agenci i MCP" is 6.6 sizes of type wide: 188 / 6.6, less the margin of safety.
  assert.equal(fitType('Agenci i MCP', 188, 36, 2), 27.3);
  // The height of the box limits a name of a few letters.
  assert.equal(fitType('Kod', 188, 36, 2), 30);
});

test('a long name wraps to more lines when that lets it be larger', () => {
  const oneLine = fitType('Założenia w pracy agentów', 188, 36, 1);
  const twoLines = fitType('Założenia w pracy agentów', 188, 36, 2);
  assert.equal(oneLine, 12.8);
  assert.equal(twoLines, 15);
  // A tall frame gives the same name three lines.
  assert.ok(fitType('Założenia w pracy agentów', 188, 120, 3) > twoLines);
});

test('lines break between words only, where the widest line comes out shortest', () => {
  // One long word stays on one line, however tall the box is.
  assert.equal(fitType('Internationalization', 100, 100, 3), 8);
  // "Wydanie i" stands above "utrzymanie", so the longer word alone sets the size.
  assert.equal(fitType('Wydanie i utrzymanie', 160, 300, 3), fitType('utrzymanie', 160, 300, 1));
  // Four words in two lines: two and two, not three and one.
  assert.equal(fitType('aaaa bbbb cccc dddd', 100, 1000, 2), fitType('aaaa bbbb', 100, 1000, 1));
});

test('the widths of words can come from the page, and wider letters give smaller type', () => {
  const asked = [];
  const wide = (text) => {
    asked.push(text);
    return estimateWidth(text) * 1.25;
  };
  const name = 'Zadania i praca zespołu';
  assert.ok(fitType(name, 100, 60, 2, wide) < fitType(name, 100, 60, 2));
  // Every word and the space between words are measured.
  assert.deepEqual([...new Set(asked)].sort(), [' ', 'Zadania', 'i', 'praca', 'zespołu']);
});

test('a larger box never gives smaller type, and no room gives none', () => {
  let last = 0;
  for (const width of [40, 80, 160, 320, 640]) {
    const size = fitType('Zadania i praca zespołu', width, width / 2, 3);
    assert.ok(size >= last);
    last = size;
  }
  assert.equal(fitType('', 100, 100), 0);
  assert.equal(fitType('Mapa', 0, 100), 0);
  assert.equal(fitType('Mapa', 100, -4), 0);
});
