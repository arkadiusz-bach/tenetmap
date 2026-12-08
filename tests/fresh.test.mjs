import test from 'node:test';
import assert from 'node:assert/strict';
import { NOTES_REFRESH_MS, keepSame, listenForWake, nextCatalog, wokenList } from '../src/knowledge/fresh.mjs';

// The knowledge read again while its page stays open: what agents write meanwhile shows, and a read that brings the
// same keeps the objects the page has.

test('a read that brings the same data keeps the object the page has; a change gives the new one', () => {
  const pages = [{ slug: 'a', title: 'A' }, { slug: 'b', title: 'B' }];
  assert.equal(keepSame(pages, [{ slug: 'a', title: 'A' }, { slug: 'b', title: 'B' }]), pages);
  const renamed = [{ slug: 'a', title: 'A' }, { slug: 'b', title: 'Bee' }];
  assert.equal(keepSame(pages, renamed), renamed);
  const added = [...pages, { slug: 'c', title: 'C' }];
  assert.equal(keepSame(pages, added), added);
  assert.equal(keepSame(null, pages), pages, 'nothing read before: the new data');
  assert.equal(keepSame(pages, null), null);
  assert.equal(keepSame(pages, pages), pages);
});

// A document and a window of the test's own (EventTargets), and a clock and timers it moves by hand.
function world({ visible = true } = {}) {
  const doc = Object.assign(new EventTarget(), { visibilityState: visible ? 'visible' : 'hidden' });
  const win = new EventTarget();
  let time = 10_000;
  const intervals = new Map();
  let ids = 0;
  const timers = {
    setInterval(run, ms) {
      ids += 1;
      intervals.set(ids, { run, ms, next: time + ms });
      return ids;
    },
    clearInterval(id) {
      intervals.delete(id);
    },
  };
  const pass = (ms) => {
    const end = time + ms;
    for (;;) {
      const due = [...intervals.values()].filter((item) => item.next <= end).sort((a, b) => a.next - b.next)[0];
      if (!due) break;
      time = due.next;
      due.next += due.ms;
      due.run();
    }
    time = end;
  };
  const show = (state) => {
    doc.visibilityState = state;
    doc.dispatchEvent(new Event('visibilitychange'));
  };
  return { doc, win, timers, intervals, pass, show, now: () => time };
}

test('the page reads again when the tab comes back or the window gets the focus, once for both, never while hidden', () => {
  const w = world();
  let wakes = 0;
  const stop = listenForWake(() => (wakes += 1), { doc: w.doc, win: w.win, timers: w.timers, now: w.now });
  w.win.dispatchEvent(new Event('focus'));
  assert.equal(wakes, 0, 'a focus right after the first read is part of it');
  w.pass(5_000);
  w.show('hidden');
  w.pass(60_000);
  assert.equal(wakes, 0, 'leaving the tab reads nothing');
  w.show('visible');
  w.win.dispatchEvent(new Event('focus'));
  assert.equal(wakes, 1, 'coming back reads once, though both events fire');
  w.pass(2_000);
  w.win.dispatchEvent(new Event('focus'));
  assert.equal(wakes, 2, 'a later focus reads again');
  assert.equal(w.intervals.size, 0, 'without every there is no timer');
  stop();
  w.pass(5_000);
  w.show('hidden');
  w.show('visible');
  w.win.dispatchEvent(new Event('focus'));
  assert.equal(wakes, 2, 'stopped, nothing wakes the page');
});

test('the memory list is read every half minute while the tab is in view, and the timer stops with the page', () => {
  assert.equal(NOTES_REFRESH_MS, 30_000);
  const w = world();
  let wakes = 0;
  const stop = listenForWake(() => (wakes += 1), { every: NOTES_REFRESH_MS, doc: w.doc, win: w.win, timers: w.timers, now: w.now });
  w.pass(29_000);
  assert.equal(wakes, 0);
  w.pass(1_000);
  assert.equal(wakes, 1);
  w.pass(60_000);
  assert.equal(wakes, 3);
  w.show('hidden');
  w.pass(90_000);
  assert.equal(wakes, 3, 'a hidden tab is not read');
  stop();
  assert.equal(w.intervals.size, 0);
});

test('the catalog keeps its pages when a read brings the same, and keeps them beside the error of a failed read', () => {
  const pages = [{ slug: 'a', title: 'A' }];
  const shown = { pid: 'orders', pages, error: '' };
  assert.equal(nextCatalog(shown, 'orders', { pages: [{ slug: 'a', title: 'A' }] }), shown, 'nothing changed: the same catalog');
  const added = [{ slug: 'a', title: 'A' }, { slug: 'b', title: 'B' }];
  assert.deepEqual(nextCatalog(shown, 'orders', { pages: added }), { pid: 'orders', pages: added, error: '' });
  const failed = nextCatalog(shown, 'orders', { error: 'Connection error.' });
  assert.deepEqual(failed, { pid: 'orders', pages, error: 'Connection error.' });
  assert.equal(failed.pages, pages);
  assert.equal(nextCatalog(failed, 'orders', { pages: [{ slug: 'a', title: 'A' }] }).pages, pages, 'the next read clears the error');
  assert.equal(nextCatalog(failed, 'orders', { pages: [{ slug: 'a', title: 'A' }] }).error, '');
  // Another project starts from nothing.
  assert.deepEqual(nextCatalog(shown, 'shop', { error: 'Connection error.' }), { pid: 'shop', pages: null, error: 'Connection error.' });
  assert.deepEqual(nextCatalog({ pid: '', pages: null, error: '' }, 'shop', { pages: [] }), { pid: 'shop', pages: [], error: '' });
});

test('the memory list read on a wake keeps its notes when nothing changed, and a read of another filter is dropped', () => {
  const notes = [{ id: 'm1', title: 'One', updatedAt: '2026-12-01T10:00:00Z' }];
  const shown = { key: 'project=orders&status=active', notes, error: '' };
  assert.equal(wokenList(shown, shown.key, [{ id: 'm1', title: 'One', updatedAt: '2026-12-01T10:00:00Z' }]), shown);
  const newer = [{ id: 'm2', title: 'Two' }, ...notes];
  assert.deepEqual(wokenList(shown, shown.key, newer), { key: shown.key, notes: newer, error: '' });
  assert.equal(wokenList(shown, 'project=orders&status=resolved', newer), shown, 'the filter changed meanwhile');
  const failed = { key: shown.key, notes: null, error: 'Connection error.' };
  assert.deepEqual(wokenList(failed, shown.key, notes), { key: shown.key, notes, error: '' }, 'a list that could not be read comes back');
});
