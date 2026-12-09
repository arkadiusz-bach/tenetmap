import React, { useEffect, useLayoutEffect, useState } from 'react';
import ScenarioMapPage from './ScenarioMapPage.jsx';
import SystemPage, { useUnits } from './SystemPage.jsx';
import { routeOf } from './system.mjs';
import { hasScenarioMap } from './scenarioMap.mjs';
import { mapAddress, mapTarget } from './systemSection.mjs';

// The hash of the address, read again when it moves.
function useHash() {
  const [hash, setHash] = useState(() => location.hash);
  useEffect(() => {
    const on = () => setHash(location.hash);
    addEventListener('hashchange', on);
    addEventListener('popstate', on);
    return () => {
      removeEventListener('hashchange', on);
      removeEventListener('popstate', on);
    };
  }, []);
  return hash;
}

// The section System (src/systemSection.mjs): the System map for a project whose model draws it, the kept pages of
// the old System view (assumptions, drafts, history, product functions) by their routes, and the old view whole for
// a project without the new model. An old address of Architecture (#overview, #u-…, #f-…, #w-…) opens the map at the
// element or scenario it named, and the hash goes. onMode tells the app whether the map shows (it then takes the
// whole area).
export default function SystemSection({ systemProps, mapProps, onMode }) {
  const { data, loading } = useUnits(systemProps.pid);
  // The route from the same hash this reads (not useSystemRoute's own listener, which can run a render later).
  const hash = useHash();
  const route = routeOf(hash);
  const [visit, setVisit] = useState(0); // a new address of the map remounts it, so it reads its state again
  const target = data && hasScenarioMap(data.units) ? mapTarget(route, data.units) : null;
  const map = target !== null;
  useLayoutEffect(() => {
    if (!map || !location.hash) return;
    history.replaceState(history.state, '', mapAddress(location.search, target));
    setVisit((n) => n + 1);
  }, [map, hash]); // eslint-disable-line react-hooks/exhaustive-deps
  useEffect(() => onMode?.(map), [map, onMode]);
  if (!data && loading) return null;
  if (map) return <ScenarioMapPage key={visit} {...mapProps} />;
  return <SystemPage {...systemProps} />;
}
