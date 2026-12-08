import { t } from './i18n.mjs';

// A request of the app (src/app.jsx): GET without a body, a JSON POST with one. It answers the server's JSON, or
// throws an Error with the server's message and the status. A server that cannot be reached (the browser's own words,
// in English: "Failed to fetch") throws "Connection error." in the reader's language with the status 0, and so does
// an answer that is not JSON (a proxy's page) with its status.
export async function api(url, body, fetcher = globalThis.fetch) {
  let res;
  try {
    res = await fetcher(
      url,
      body === undefined
        ? {}
        : { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) },
    );
  } catch {
    throw Object.assign(new Error(t('Connection error.')), { status: 0 });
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
