import { t } from './i18n.mjs';

let unauthorizedListener = null;
let refreshPromise = null;

export function onUnauthorized(listener) {
  unauthorizedListener = listener;
}

async function tryRefresh(fetcher) {
  if (!refreshPromise) {
    refreshPromise = fetcher('/oauth/token', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ grant_type: 'refresh_token' }),
    })
      .then((res) => res.ok)
      .catch(() => false)
      .finally(() => {
        refreshPromise = null;
      });
  }
  return refreshPromise;
}

// A request of the app (src/app.jsx): GET without a body, a JSON POST with one. It answers the server's JSON, or
// throws an Error with the server's message and the status. A server that cannot be reached (the browser's own words,
// in English: "Failed to fetch") throws "Connection error." in the reader's language with the status 0, and so does
// an answer that is not JSON (a proxy's page) with its status.
export async function api(url, body, fetcher = globalThis.fetch) {
  const send = () =>
    fetcher(
      url,
      body === undefined
        ? {}
        : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
    );
  let res;
  try {
    res = await send();
  } catch {
    throw Object.assign(new Error(t('Connection error.')), { status: 0 });
  }
  const canRefresh =
    res.status === 401 &&
    fetcher === globalThis.fetch &&
    !String(url).startsWith('/oauth/') &&
    !String(url).startsWith('/api/auth/login') &&
    !String(url).startsWith('/api/auth/setup') &&
    !String(url).startsWith('/api/auth/register') &&
    !String(url).startsWith('/api/auth/ldap/');
  if (canRefresh) {
    const refreshed = await tryRefresh(fetcher);
    if (refreshed) {
      try {
        res = await send();
      } catch {
        throw Object.assign(new Error(t('Connection error.')), { status: 0 });
      }
    } else if (unauthorizedListener) {
      unauthorizedListener();
    }
  }
  let data;
  try {
    data = await res.json();
  } catch {
    throw Object.assign(new Error(t('Connection error.')), { status: res.status });
  }
  if (!res.ok) throw Object.assign(new Error(data?.error || t('Connection error.')), { status: res.status });
  return data;
}
