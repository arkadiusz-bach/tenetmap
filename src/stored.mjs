// Settings the interface keeps in the browser's storage, written as JSON. Older versions wrote plain text ("true",
// "false", a word, and "[object Object]" for a list), and the storage holds whatever another version or tab left
// there, so reading never fails: a value that cannot be read, or that is of another kind than the default, gives
// the default.

const kindOf = (value) => (value === null ? 'null' : Array.isArray(value) ? 'array' : typeof value);

export function encodeStored(value) {
  return JSON.stringify(value ?? null);
}

export function decodeStored(raw, initial) {
  if (typeof raw !== 'string') return initial;
  let value;
  try {
    value = JSON.parse(raw);
  } catch {
    // A plain word of an older version.
    value = raw;
  }
  if (initial == null || kindOf(value) === kindOf(initial)) return value;
  // Older versions saved a text setting as it was, so a word that also reads as JSON ("true", "12") stays a word.
  if (typeof initial === 'string' && kindOf(value) !== 'object' && kindOf(value) !== 'array') return raw;
  return initial;
}

// The storage is the browser's unless a test passes its own. A browser can refuse access to it altogether (a private
// window, blocked site data); the setting then holds only until the page reloads.
export function loadStored(key, initial, storage) {
  try {
    return decodeStored((storage ?? globalThis.localStorage).getItem(key), initial);
  } catch {
    return initial;
  }
}

export function saveStored(key, value, storage) {
  try {
    (storage ?? globalThis.localStorage).setItem(key, encodeStored(value));
  } catch {
    // As above: without storage the value lasts until the page reloads.
  }
}

// The tab's storage (sessionStorage), or null where the browser refuses it: a draft that was not saved waits there
// while the tab lives, when the app's menu, Back or another task leads away from the form it was typed in.
export function tabStorage() {
  try {
    return globalThis.sessionStorage ?? null;
  } catch {
    return null;
  }
}
