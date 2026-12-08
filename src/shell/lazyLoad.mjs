// A heavy part of the app (Mermaid, the file icons) is built into its own chunks and loaded the first time a view
// needs it, so the first page load does not parse it (src/atlas/lazyParts.mjs).
//
//   const part = lazyLoad(() => import('mermaid'));
//   part.load()        a promise of what load gives; every caller gets the same one, and load runs once
//   part.current()     that value once it arrived, undefined before
//   part.subscribe(f)  f() runs when the value arrives; for React's useSyncExternalStore
//
// A load that fails (the server was updated and the old chunk is gone, or the network dropped) is forgotten: every
// caller that waited for it gets the error, and the next call tries again.
export function lazyLoad(load) {
  let pending = null;
  let value;
  const listeners = new Set();
  return {
    load() {
      if (!pending) {
        // A load that throws at once fails like one that rejects.
        const attempt = new Promise((resolve) => resolve(load())).then(
          (loaded) => {
            value = loaded;
            for (const listener of [...listeners]) {
              // A listener's own error must not fail the load for good or keep the others from hearing; it still
              // shows in the console.
              try {
                listener();
              } catch (error) {
                console.error(error);
              }
            }
            return loaded;
          },
          (error) => {
            if (pending === attempt) pending = null;
            throw error;
          },
        );
        pending = attempt;
      }
      return pending;
    },
    current: () => value,
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
}

// The words of the browsers for an import() whose file did not arrive: Chromium "Failed to fetch dynamically
// imported module", Firefox "error loading dynamically imported module", WebKit "Importing a module script failed".
const NOT_ARRIVED = /dynamically imported module|importing a module script failed/i;

// chunkLoadFailed tells a chunk that did not arrive from an error of code that did. Mermaid loads each kind of
// diagram from a chunk of its own, so such a failure reaches the viewer through mermaid.render as well.
export function chunkLoadFailed(error) {
  return error instanceof TypeError && NOT_ARRIVED.test(error.message);
}
