import React, { createContext, useContext } from 'react';

// The props every page receives (pageProps of src/app.jsx), for every component under the app without passing them
// down: the task window, the knowledge slots, the older pages that get only a few props of their own. The app wraps
// everything it renders in one <PageProvider value={pageProps}>; a component reads the object with usePage():
//
//   {snapshot, project, projects, members, me, pid, request, teamRequest, navigate, openPage, openTask, openElement,
//    openProject, newProject, busy, params}
//
// Outside a provider (a component rendered alone in a test) usePage() returns a frozen default: no data
// (snapshot, project and me null, projects and members [], pid '', params {}, busy false) and functions that do
// nothing, the two request helpers resolving to null.
const nothing = () => {};
const none = () => Promise.resolve(null);

const EMPTY = Object.freeze({
  snapshot: null,
  project: null,
  projects: Object.freeze([]),
  members: Object.freeze([]),
  me: null,
  pid: '',
  request: none,
  teamRequest: none,
  navigate: nothing,
  openPage: nothing,
  openTask: nothing,
  openElement: nothing,
  openProject: nothing,
  newProject: nothing,
  busy: false,
  params: Object.freeze({}),
});

const PageContext = createContext(EMPTY);

// <PageProvider value>: value is the app's pageProps.
export function PageProvider({ value, children }) {
  return <PageContext.Provider value={value}>{children}</PageContext.Provider>;
}

// The page props of the provider above, or the frozen default.
export function usePage() {
  return useContext(PageContext);
}
