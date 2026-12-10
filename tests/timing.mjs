// Timing tests against a reference measured at the same moment, instead of fixed milliseconds.
//
// A fixed bound such as "under 100 ms" fails on a busy machine (several agents and image builds at once) although the
// code is fine, and stops the image build. Here each test measures a fixed piece of reference work right beside the
// code under test, in turns (reference, code, reference, code, …), and compares the two. A loaded machine slows both
// alike, so their ratio stays put; a change that makes the code slower (twice as slow, or quadratic) moves the ratio.
// The fastest round of each is kept, because noise only ever adds time.

let sink = 0;

// The reference work: the same kinds of work the measured code does (strings in a Map, a table of numbers over typed
// arrays, objects sorted by a key), sized to take a few milliseconds. It is fixed; changing it changes every budget.
export function referenceWork() {
  const ids = new Map();
  const words = [];
  for (let i = 0; i < 6000; i++) {
    const word = `line ${i % 1500} of the reference page`;
    let id = ids.get(word);
    if (id === undefined) {
      id = ids.size;
      ids.set(word, id);
    }
    words.push({ word, id, rank: (i * 7919) % 6000 });
  }
  words.sort((x, y) => x.rank - y.rank || (x.word < y.word ? -1 : x.word > y.word ? 1 : 0));
  const size = 400;
  const a = Int32Array.from({ length: size }, (_, i) => words[i].id);
  const b = Int32Array.from({ length: size }, (_, i) => words[size + i].id % 1500);
  const row = new Int32Array(size + 1);
  for (let i = 1; i <= size; i++) {
    let diagonal = 0;
    for (let j = 1; j <= size; j++) {
      const above = row[j];
      row[j] = a[i - 1] === b[j - 1] ? diagonal + 1 : Math.max(row[j], row[j - 1]);
      diagonal = above;
    }
  }
  sink += row[size] + words.length;
  return sink;
}

const now = () => performance.now();

// measureAgainstReference runs the reference and `run` in turns, `rounds` times each after one warm-up of both, and
// returns the fastest time of each, their ratio and the last result of `run`. `previous` continues an earlier
// measurement, keeping its fastest times.
export function measureAgainstReference(run, { rounds = 15, previous } = {}) {
  let result = previous ? previous.result : (referenceWork(), run());
  let reference = previous ? previous.reference : Infinity;
  let elapsed = previous ? previous.elapsed : Infinity;
  for (let round = 0; round < rounds; round++) {
    let start = now();
    referenceWork();
    reference = Math.min(reference, now() - start);
    start = now();
    result = run();
    elapsed = Math.min(elapsed, now() - start);
  }
  // A reference below the timer's resolution would make any ratio meaningless.
  reference = Math.max(reference, 0.05);
  return { result, elapsed, reference, ratio: elapsed / reference };
}

// assertWithinReference fails when `run` takes more than `budget` times the reference work. The budget is set from
// the ratio measured on a quiet machine with a margin below 2, so code made twice as slow fails the test. A ratio over
// the budget is measured on, up to `attempts` times in all: on a busy machine more rounds find the quiet moments of
// both, while code that really got slower stays over the budget however long it is measured.
export function assertWithinReference(assert, run, budget, label, { attempts = 3, ...options } = {}) {
  let measured = measureAgainstReference(run, options);
  for (let attempt = 1; attempt < attempts && measured.ratio > budget; attempt++) {
    measured = measureAgainstReference(run, { ...options, previous: measured });
  }
  // TIMING_REPORT=1 prints every ratio, to set a budget again after a deliberate change of the code.
  if (process.env.TIMING_REPORT) console.error(`timing ${label}: ${measured.ratio.toFixed(2)}× (${measured.elapsed.toFixed(2)} ms)`);
  assert.ok(
    measured.ratio <= budget,
    `${label}: ${measured.elapsed.toFixed(1)} ms, ${measured.ratio.toFixed(2)}× the reference work ` +
      `(${measured.reference.toFixed(2)} ms); the budget is ${budget}×`,
  );
  return measured;
}
